// Command drydock is a terminal UI for managing a local Docker engine.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"os/user"
	"runtime/debug"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/alexnakagama/drydock/internal/docker"
	"github.com/alexnakagama/drydock/internal/docker/dockerctx"
	"github.com/alexnakagama/drydock/internal/prefs"
	"github.com/alexnakagama/drydock/internal/store"
	"github.com/alexnakagama/drydock/internal/ui"
	"github.com/alexnakagama/drydock/internal/ui/views"
)

// Exit statuses returned by run.
const (
	exitOK          = 0
	exitError       = 1
	exitUsage       = 2
	exitInterrupted = 130 // 128 + SIGINT; main reports the signal actually caught
)

const (
	// pingTimeout bounds the startup connection check.
	pingTimeout = 5 * time.Second
	// sshPingTimeout is the startup check for an ssh endpoint: key
	// exchange and authentication (a hardware key touch, a ProxyJump) often
	// take longer than pingTimeout.
	sshPingTimeout = 30 * time.Second
)

// deps holds what run needs from the outside world, so tests can replace it.
type deps struct {
	// resolve selects the active Docker context from the -context flag
	// value ("" when not given), the environment and the CLI config. It
	// must not connect.
	resolve func(flag string) (dockerctx.Endpoint, error)
	// newService creates the engine service for ep. It must not connect.
	newService func(ep dockerctx.Endpoint) (docker.Service, error)
	// pingTimeout bounds the startup check, except for ssh endpoints, which
	// use sshPingTimeout.
	pingTimeout time.Duration
	// sshPingTimeout is the startup check's bound for an ssh endpoint.
	sshPingTimeout time.Duration
	// programOptions are appended to the TUI program's options; tests use
	// them to replace the terminal.
	programOptions []tea.ProgramOption
	// prefsEnv locates the saved settings file. It is used only once the
	// TUI is about to start.
	prefsEnv prefs.Env
}

func defaultDeps() deps {
	return deps{
		resolve: func(flag string) (dockerctx.Endpoint, error) {
			return dockerctx.Resolve(dockerctx.Inputs{Flag: flag})
		},
		newService: func(ep dockerctx.Endpoint) (docker.Service, error) {
			return docker.NewSDKService(userAgent(), ep)
		},
		pingTimeout:    pingTimeout,
		sshPingTimeout: sshPingTimeout,
		prefsEnv:       prefs.Env{Getenv: os.Getenv, LookupHome: lookupHome},
	}
}

// lookupHome returns the current user's home directory from the user
// database, or "" when it is unknown, as the Docker context resolution
// does, so both find the same home directory when HOME is unset.
func lookupHome() string {
	u, err := user.Current()
	if err != nil {
		return ""
	}
	return u.HomeDir
}

func main() {
	// A signal cancels the context, so a slow startup check can be aborted
	// with Ctrl+C before the TUI owns the terminal.
	ctx, cancel := context.WithCancel(context.Background())
	sigc := make(chan os.Signal, 1)
	signal.Notify(sigc, os.Interrupt, syscall.SIGTERM)
	var caught atomic.Value // os.Signal
	go func() {
		if sig, ok := <-sigc; ok {
			caught.Store(sig)
			cancel()
		}
	}()

	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr, defaultDeps())

	signal.Stop(sigc)
	close(sigc)
	cancel()
	if code == exitInterrupted {
		sig, _ := caught.Load().(os.Signal)
		code = signalExitCode(sig)
	}
	os.Exit(code)
}

// signalExitCode returns the conventional exit status for a process ended
// by sig (128 + the signal number), as shells report it.
func signalExitCode(sig os.Signal) int {
	if s, ok := sig.(syscall.Signal); ok && s > 0 {
		return 128 + int(s)
	}
	return exitInterrupted
}

// run parses args and runs the program, writing to stdout and stderr, and
// returns the process exit status. It never calls os.Exit so that deferred
// cleanup runs and so it can be tested.
func run(ctx context.Context, args []string, stdout, stderr io.Writer, d deps) int {
	fs := flag.NewFlagSet("drydock", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		_, _ = fmt.Fprint(fs.Output(), "Usage: drydock [flags]\n\n"+
			"A terminal UI for managing a Docker engine.\n"+
			"The engine is that of the active Docker context, selected as the docker\n"+
			"CLI does: -context, then DOCKER_CONTEXT, then the default context when\n"+
			"DOCKER_HOST is set, then the current context in the CLI config\n"+
			"($DOCKER_CONFIG/config.json, default ~/.docker/config.json), then the\n"+
			"default context. The default context uses DOCKER_HOST, DOCKER_TLS_VERIFY\n"+
			"and DOCKER_CERT_PATH, or the default local socket.\n\nFlags:\n")
		fs.PrintDefaults()
	}
	showVersion := fs.Bool("version", false, "print version information and exit")
	contextName := fs.String("context", "", "name of the Docker `context` to use (overrides DOCKER_CONTEXT, DOCKER_HOST and the CLI config)")

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return exitOK
		}
		return exitUsage
	}
	if fs.NArg() > 0 {
		_, _ = fmt.Fprintf(stderr, "drydock: unexpected argument %q\n", docker.SanitizeText(fs.Arg(0)))
		fs.Usage()
		return exitUsage
	}

	if *showVersion {
		if _, err := fmt.Fprintf(stdout, "drydock %s\n", version()); err != nil {
			// stdout is the requested output; failing to write it (for
			// example a closed pipe or a full disk) is an error.
			_, _ = fmt.Fprintf(stderr, "drydock: write version: %s\n", docker.SanitizeText(err.Error()))
			return exitError
		}
		return exitOK
	}

	// The context store is read only now, so -version and -h work even
	// when the CLI config or the store is broken.
	ep, err := d.resolve(*contextName)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "drydock: %s\n", docker.ContextErrorMessage(err))
		return exitError
	}

	svc, err := d.newService(ep)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "drydock: %s\n", docker.SanitizeText(err.Error()))
		return exitError
	}
	// Closing only releases idle connections on the way out; there is
	// nothing useful to do with a failure at that point.
	defer func() { _ = svc.Close() }()

	timeout := d.pingTimeout
	if !ep.SSH.IsZero() {
		timeout = d.sshPingTimeout
	}
	if code, ok := checkConnection(ctx, svc, stderr, timeout); !ok {
		return code
	}

	// The settings are read only now, so -version, -h, flag errors, context
	// errors and an unreachable engine never touch the file.
	err = runTUI(ctx, svc, loadStartup(d.prefsEnv), d.programOptions)
	switch {
	case err == nil:
		return exitOK
	case ctx.Err() != nil:
		return exitInterrupted
	default:
		_, _ = fmt.Fprintf(stderr, "drydock: %s\n", docker.ErrorText(svc.Host(), err))
		return exitError
	}
}

// initialResource is the view drydock starts on.
const initialResource = "containers"

// flushTimeout bounds how long drydock waits at exit for the last settings
// change to be saved.
const flushTimeout = 2 * time.Second

// startup is what the TUI starts from: the saved settings, the saver that
// writes later changes (nil never saves), and a warning for the status area
// when the saved settings were ignored ("" for none).
type startup struct {
	settings prefs.Settings
	saver    *prefs.Saver
	warning  string
}

// loadStartup locates and reads the saved settings. It never fails: with no
// location, the defaults are used and nothing is saved; an unusable file or
// one written by a newer drydock gives the defaults and a warning naming
// the file.
func loadStartup(env prefs.Env) startup {
	path, ok := prefs.Path(env)
	if !ok {
		return startup{settings: prefs.Defaults()}
	}
	s, res := prefs.Load(path)
	st := startup{settings: s, saver: prefs.NewSaver(path, res)}
	if res.Status != prefs.LoadOK {
		reason := "unknown error"
		if res.Err != nil {
			reason = res.Err.Error()
		}
		st.warning = fmt.Sprintf("saved settings ignored (%s): %s",
			docker.SanitizeText(path), docker.SanitizeText(reason))
	}
	return st
}

// runTUI runs the terminal UI until the user quits or ctx is cancelled,
// starting from start. The store runs alongside the program; its goroutine
// is stopped, and waited for, before runTUI returns. Once the program has
// exited, the newest settings change is saved if it was not yet, waiting at
// most flushTimeout. Other commands still in flight when the program exits
// (for example an engine action) are not waited for: they are bounded by
// their own timeouts, and the service tolerates concurrent use while it is
// being closed.
func runTUI(ctx context.Context, svc docker.Service, start startup, opts []tea.ProgramOption) error {
	// The store delivers messages through the program. p is assigned before
	// the store starts, and Send returns once the program has exited, so
	// the store never blocks shutdown.
	var p *tea.Program
	st := store.New(svc, func(msg tea.Msg) { p.Send(msg) })
	model := newModel(st, svc, start)
	defer model.Close()

	// main handles SIGINT and SIGTERM by cancelling ctx, which kills the
	// program and restores the terminal; Ctrl+C typed in the terminal is
	// a key press and quits normally.
	opts = append([]tea.ProgramOption{tea.WithContext(ctx), tea.WithoutSignalHandler()}, opts...)
	p = tea.NewProgram(model, opts...)

	storeCtx, stopStore := context.WithCancel(ctx)
	storeDone := make(chan struct{})
	go func() {
		defer close(storeDone)
		_ = st.Run(storeCtx) // returns nil once storeCtx is cancelled
	}()

	_, err := p.Run()
	// A save started just before quitting may not have run, or may still be
	// running; the program no longer waits for its commands.
	start.saver.Flush(flushTimeout)
	stopStore()
	<-storeDone
	return err
}

// newModel returns the root model on the initial resource, with views
// backed by st and starting from start's settings, the header naming the
// context svc was built for, and start's warning, if any, in the status area.
// A zero start uses the defaults and never saves.
func newModel(st *store.Store, svc docker.Service, start startup) *ui.Model {
	res, prefOpts := views.Resources(st, start.settings, start.saver)
	opts := append([]ui.Option{
		ui.WithContext(svc.Endpoint().Context), ui.WithStartupError(start.warning),
	}, prefOpts...)
	return ui.New(res, initialResource, opts...)
}

// checkConnection pings the engine before the TUI takes over the terminal,
// so that failures are reported as plain text on stderr. It returns the exit
// status to use and false if the engine is unreachable.
func checkConnection(ctx context.Context, svc docker.Service, stderr io.Writer, timeout time.Duration) (int, bool) {
	pctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	_, err := svc.Ping(pctx)
	if err == nil {
		return exitOK, true
	}
	if ctx.Err() != nil {
		// Interrupted by the user, not a connection problem.
		_, _ = fmt.Fprintln(stderr, "drydock: interrupted")
		return exitInterrupted, false
	}
	var sshErr *docker.SSHError
	if (errors.Is(err, context.DeadlineExceeded) || pctx.Err() != nil) && !errors.As(err, &sshErr) {
		err = context.DeadlineExceeded
	}
	_, _ = fmt.Fprintf(stderr, "drydock: %s\n", docker.ConnectErrorMessage(svc.Endpoint(), svc.Host(), err, timeout))
	return exitError, false
}

// version reports the module version embedded by the Go toolchain: a tagged
// version for `go install ...@vX.Y.Z`, a pseudo-version derived from VCS
// information for `go build` inside a checkout, or "(devel)" for `go run` and
// builds without VCS stamping.
func version() string {
	info, ok := debug.ReadBuildInfo()
	if !ok || info.Main.Version == "" {
		return "(unknown)"
	}
	return info.Main.Version
}

// userAgent identifies drydock to the engine, for example "drydock/v0.1.0".
func userAgent() string {
	v := version()
	if strings.HasPrefix(v, "(") {
		return "drydock"
	}
	return "drydock/" + v
}

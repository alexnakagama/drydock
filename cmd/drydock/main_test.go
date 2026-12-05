package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/alexnakagama/drydock/internal/docker"
	"github.com/alexnakagama/drydock/internal/docker/dockerctx"
	"github.com/alexnakagama/drydock/internal/docker/dockerfake"
	"github.com/alexnakagama/drydock/internal/prefs"
	"github.com/alexnakagama/drydock/internal/store"
	"github.com/alexnakagama/drydock/internal/ui/uitest"
)

// fakeDeps returns deps backed by f, resolving every run to the default
// context. If f is nil, creating the service fails the test, for cases that
// must not reach the engine.
func fakeDeps(t *testing.T, f docker.Service) deps {
	t.Helper()
	return deps{
		resolve: func(string) (dockerctx.Endpoint, error) { return dockerctx.DefaultEndpoint(), nil },
		newService: func(dockerctx.Endpoint) (docker.Service, error) {
			if f == nil {
				t.Error("service created unexpectedly")
				return nil, errors.New("unexpected")
			}
			return f, nil
		},
		pingTimeout: 200 * time.Millisecond,
		// The TUI reads a single "q" (quit) instead of the terminal.
		programOptions: tuiOptions(strings.NewReader("q")),
		// Saved settings live in a fresh temporary directory, never the
		// real home directory.
		prefsEnv: stateEnv(t, t.TempDir()),
	}
}

// stateEnv is a prefs.Env with XDG_STATE_HOME set to dir and nothing else,
// whose user-database lookup fails the test, so the settings file is always
// dir/drydock/state.json.
func stateEnv(t *testing.T, dir string) prefs.Env {
	t.Helper()
	return prefs.Env{
		Getenv: func(k string) string {
			if k == "XDG_STATE_HOME" {
				return dir
			}
			return ""
		},
		LookupHome: func() string {
			t.Error("user database read")
			return ""
		},
	}
}

// tuiOptions replaces the program's terminal with input and a discarded
// output of a fixed size.
func tuiOptions(input io.Reader) []tea.ProgramOption {
	return []tea.ProgramOption{
		tea.WithInput(input),
		tea.WithOutput(io.Discard),
		tea.WithWindowSize(100, 30),
		tea.WithEnvironment([]string{"TERM=xterm-256color"}),
	}
}

func TestRun(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		args       []string
		svc        func() docker.Service // nil: the engine must not be contacted
		wantCode   int
		wantStdout string // substring; "" means stdout must be empty
		wantStderr string // substring; "" means stderr must be empty
	}{
		{name: "version", args: []string{"-version"}, wantCode: exitOK, wantStdout: "drydock "},
		{name: "version double dash", args: []string{"--version"}, wantCode: exitOK, wantStdout: "drydock "},
		{name: "help", args: []string{"-h"}, wantCode: exitOK, wantStderr: "Usage: drydock"},
		{name: "help long", args: []string{"-help"}, wantCode: exitOK, wantStderr: "Usage: drydock"},
		{name: "unknown flag", args: []string{"-nope"}, wantCode: exitUsage, wantStderr: "flag provided but not defined"},
		{name: "positional argument", args: []string{"extra"}, wantCode: exitUsage, wantStderr: `unexpected argument "extra"`},
		{name: "version with positional argument", args: []string{"-version", "extra"}, wantCode: exitUsage, wantStderr: `unexpected argument "extra"`},
		{
			name:     "engine reachable",
			svc:      func() docker.Service { return dockerfake.New() },
			wantCode: exitOK,
		},
		{
			name: "engine not running",
			svc: func() docker.Service {
				f := dockerfake.New()
				f.SetHost("unix:///nonexistent.sock")
				f.SetError(dockerfake.MethodPing, errors.New(
					"failed to connect to the docker API at unix:///nonexistent.sock; check if the path is correct "+
						"and if the daemon is running: dial unix /nonexistent.sock: connect: no such file or directory"))
				return f
			},
			wantCode:   exitError,
			wantStderr: "cannot connect to the Docker engine at unix:///nonexistent.sock: the engine may not be running",
		},
		{
			name: "connection refused",
			svc: func() docker.Service {
				f := dockerfake.New()
				f.SetHost("tcp://127.0.0.1:2375")
				f.SetError(dockerfake.MethodPing, syscall.ECONNREFUSED)
				return f
			},
			wantCode:   exitError,
			wantStderr: "at tcp://127.0.0.1:2375: the engine may not be running",
		},
		{
			name: "permission denied",
			svc: func() docker.Service {
				f := dockerfake.New()
				f.SetError(dockerfake.MethodPing, errors.New(
					"permission denied while trying to connect to the docker API at unix:///var/run/docker.sock"))
				return f
			},
			wantCode:   exitError,
			wantStderr: "permission denied for the Docker engine at unix:///var/run/docker.sock",
		},
		{
			name:       "ping timeout",
			svc:        func() docker.Service { return hangingPing{dockerfake.New()} },
			wantCode:   exitError,
			wantStderr: "did not respond within 200ms",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var svc docker.Service
			if tt.svc != nil {
				svc = tt.svc()
			}
			var stdout, stderr bytes.Buffer
			code := run(t.Context(), tt.args, &stdout, &stderr, fakeDeps(t, svc))
			if code != tt.wantCode {
				t.Errorf("exit code = %d, want %d (stderr: %q)", code, tt.wantCode, stderr.String())
			}
			checkOutput(t, "stdout", stdout.String(), tt.wantStdout)
			checkOutput(t, "stderr", stderr.String(), tt.wantStderr)
		})
	}
}

func TestRunServiceCreationFails(t *testing.T) {
	t.Parallel()
	d := deps{
		resolve: func(string) (dockerctx.Endpoint, error) { return dockerctx.DefaultEndpoint(), nil },
		newService: func(dockerctx.Endpoint) (docker.Service, error) {
			return nil, errors.New("unable to parse docker host `bogus`")
		},
		pingTimeout: time.Second,
	}
	var stdout, stderr bytes.Buffer
	if code := run(t.Context(), nil, &stdout, &stderr, d); code != exitError {
		t.Errorf("exit code = %d, want %d", code, exitError)
	}
	checkOutput(t, "stderr", stderr.String(), "unable to parse docker host")
}

// failingWriter fails every write, like stdout redirected to a full disk or
// a closed pipe.
type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, syscall.ENOSPC }

func TestRunVersionWriteFails(t *testing.T) {
	t.Parallel()
	var stderr bytes.Buffer
	if code := run(t.Context(), []string{"-version"}, failingWriter{}, &stderr, fakeDeps(t, nil)); code != exitError {
		t.Errorf("exit code = %d, want %d", code, exitError)
	}
	checkOutput(t, "stderr", stderr.String(), "drydock: write version: no space left on device")
}

func TestRunInterrupted(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	var stdout, stderr bytes.Buffer
	d := fakeDeps(t, hangingPing{dockerfake.New()})
	d.pingTimeout = time.Minute
	if code := run(ctx, nil, &stdout, &stderr, d); code != exitInterrupted {
		t.Errorf("exit code = %d, want %d", code, exitInterrupted)
	}
	checkOutput(t, "stderr", stderr.String(), "interrupted")
}

func TestRunTUIInterrupted(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	// The input never delivers a key, so only cancellation (a signal in
	// main) can end the program.
	pr, pw := io.Pipe()
	defer func() { _ = pw.Close() }()
	d := fakeDeps(t, dockerfake.New())
	d.programOptions = tuiOptions(pr)
	time.AfterFunc(200*time.Millisecond, cancel)

	done := make(chan int, 1)
	var stdout, stderr bytes.Buffer
	go func() { done <- run(ctx, nil, &stdout, &stderr, d) }()
	select {
	case code := <-done:
		if code != exitInterrupted {
			t.Errorf("exit code = %d, want %d (stderr %q)", code, exitInterrupted, stderr.String())
		}
	case <-time.After(10 * time.Second):
		t.Fatal("run did not return after its context was cancelled")
	}
}

func TestRunClosesService(t *testing.T) {
	t.Parallel()
	c := &closeRecorder{Service: dockerfake.New()}
	var stdout, stderr bytes.Buffer
	run(t.Context(), nil, &stdout, &stderr, fakeDeps(t, c))
	if !c.closed {
		t.Error("service was not closed")
	}
}

// storeResolver resolves contexts the way drydock does, but against the
// config directory dir and an environment holding only HOME=dir, so the
// tests never read the real ~/.docker or the process environment.
func storeResolver(dir string) func(string) (dockerctx.Endpoint, error) {
	getenv := func(k string) string {
		if k == "HOME" {
			return dir
		}
		return ""
	}
	return func(flag string) (dockerctx.Endpoint, error) {
		return dockerctx.Resolve(dockerctx.Inputs{Flag: flag, Getenv: getenv, ConfigDir: dir})
	}
}

// writeContext stores a context named name with docker endpoint host in the
// context store under dir, as `docker context create` does.
func writeContext(t *testing.T, dir, name, host string) {
	t.Helper()
	sum := sha256.Sum256([]byte(name))
	meta := filepath.Join(dir, "contexts", "meta", hex.EncodeToString(sum[:]))
	if err := os.MkdirAll(meta, 0o700); err != nil {
		t.Fatal(err)
	}
	body := `{"Name":` + strconv.Quote(name) + `,"Metadata":{},"Endpoints":{"docker":{"Host":` +
		strconv.Quote(host) + `,"SkipTLSVerify":false}}}`
	if err := os.WriteFile(filepath.Join(meta, "meta.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestRunContextNotFound(t *testing.T) {
	t.Parallel()
	d := fakeDeps(t, nil) // the service must not be created
	d.resolve = storeResolver(t.TempDir())
	var stdout, stderr bytes.Buffer
	if code := run(t.Context(), []string{"-context", "nope"}, &stdout, &stderr, d); code != exitError {
		t.Errorf("exit code = %d, want %d", code, exitError)
	}
	checkOutput(t, "stdout", stdout.String(), "")
	checkOutput(t, "stderr", stderr.String(),
		`drydock: Docker context "nope" was not found; run "docker context ls" to list the available contexts`)
}

func TestRunContextSSHInvalid(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeContext(t, dir, "box", "ssh://me:secret@build-box")
	d := fakeDeps(t, nil)
	d.resolve = storeResolver(dir)
	var stdout, stderr bytes.Buffer
	if code := run(t.Context(), []string{"-context", "box"}, &stdout, &stderr, d); code != exitError {
		t.Errorf("exit code = %d, want %d", code, exitError)
	}
	checkOutput(t, "stderr", stderr.String(),
		`drydock: context "box" has an invalid ssh endpoint: it must not contain a password`)
}

func TestRunContextMalformedConfig(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	cfg := filepath.Join(dir, "config.json")
	if err := os.WriteFile(cfg, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	d := fakeDeps(t, nil)
	d.resolve = storeResolver(dir)
	var stdout, stderr bytes.Buffer
	if code := run(t.Context(), nil, &stdout, &stderr, d); code != exitError {
		t.Errorf("exit code = %d, want %d", code, exitError)
	}
	checkOutput(t, "stderr", stderr.String(), "cannot read the Docker CLI config "+cfg)
}

func TestRunContextErrorSanitized(t *testing.T) {
	t.Parallel()
	d := fakeDeps(t, nil)
	d.resolve = storeResolver(t.TempDir())
	var stdout, stderr bytes.Buffer
	run(t.Context(), []string{"-context", "evil\x1b]0;pwned\x07"}, &stdout, &stderr, d)
	if strings.ContainsAny(stderr.String(), "\x1b\x07") {
		t.Errorf("stderr contains control characters: %q", stderr.String())
	}
	checkOutput(t, "stderr", stderr.String(), "was not found")
}

// TestRunInformationalFlagsSkipResolve checks that -version and -h never
// read the context store, so they work with a broken CLI config.
func TestRunInformationalFlagsSkipResolve(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"-version"}, {"-h"}, {"-context", "nope", "-version"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			t.Parallel()
			d := fakeDeps(t, nil)
			d.resolve = func(string) (dockerctx.Endpoint, error) {
				t.Error("resolve called")
				return dockerctx.Endpoint{}, &dockerctx.FileError{Path: "/broken/config.json", Err: errors.New("bad")}
			}
			var stdout, stderr bytes.Buffer
			if code := run(t.Context(), args, &stdout, &stderr, d); code != exitOK {
				t.Errorf("exit code = %d, want %d (stderr %q)", code, exitOK, stderr.String())
			}
		})
	}
}

// TestRunNamedContextUnreachable checks that the resolved endpoint reaches
// the service, and that the connection error names the context.
func TestRunNamedContextUnreachable(t *testing.T) {
	t.Parallel()
	const host = "unix:///nonexistent/colima.sock"
	dir := t.TempDir()
	writeContext(t, dir, "colima", host)
	var got dockerctx.Endpoint
	d := fakeDeps(t, nil)
	d.resolve = storeResolver(dir)
	d.newService = func(ep dockerctx.Endpoint) (docker.Service, error) {
		got = ep
		f := dockerfake.New()
		f.SetEndpoint(ep)
		f.SetHost(ep.Host)
		f.SetError(dockerfake.MethodPing, syscall.ECONNREFUSED)
		return f, nil
	}
	var stdout, stderr bytes.Buffer
	if code := run(t.Context(), []string{"-context", "colima"}, &stdout, &stderr, d); code != exitError {
		t.Errorf("exit code = %d, want %d", code, exitError)
	}
	if got.Context != "colima" || got.Host != host {
		t.Errorf("newService got %+v, want context colima at %s", got, host)
	}
	checkOutput(t, "stderr", stderr.String(),
		`cannot connect to the Docker engine for context "colima" (`+host+`): the engine may not be running`)
}

// TestRunPassesFlagToResolve checks that the -context value, and "" when
// the flag is absent, is what resolve receives.
func TestRunPassesFlagToResolve(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		args []string
		want string
	}{
		{nil, ""},
		{[]string{"-context", "remote"}, "remote"},
		{[]string{"-context="}, ""},
	} {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			t.Parallel()
			var got []string
			d := fakeDeps(t, dockerfake.New())
			d.resolve = func(flag string) (dockerctx.Endpoint, error) {
				got = append(got, flag)
				return dockerctx.DefaultEndpoint(), nil
			}
			var stdout, stderr bytes.Buffer
			if code := run(t.Context(), tt.args, &stdout, &stderr, d); code != exitOK {
				t.Errorf("exit code = %d, want %d (stderr %q)", code, exitOK, stderr.String())
			}
			if len(got) != 1 || got[0] != tt.want {
				t.Errorf("resolve called with %q, want [%q]", got, tt.want)
			}
		})
	}
}

// TestRunEmptyContextFlagFallsThrough checks that -context "" is treated
// as not given: the current context from the CLI config is used.
func TestRunEmptyContextFlagFallsThrough(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeContext(t, dir, "colima", "unix:///nonexistent/colima.sock")
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(`{"currentContext":"colima"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	var got dockerctx.Endpoint
	d := fakeDeps(t, nil)
	d.resolve = storeResolver(dir)
	d.newService = func(ep dockerctx.Endpoint) (docker.Service, error) {
		got = ep
		return nil, errors.New("stop here")
	}
	var stdout, stderr bytes.Buffer
	run(t.Context(), []string{"-context="}, &stdout, &stderr, d)
	if got.Context != "colima" {
		t.Errorf("newService got context %q, want colima", got.Context)
	}
}

func TestRunContextMalformedMeta(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeContext(t, dir, "broken", "unix:///x.sock")
	sum := sha256.Sum256([]byte("broken"))
	meta := filepath.Join(dir, "contexts", "meta", hex.EncodeToString(sum[:]), "meta.json")
	if err := os.WriteFile(meta, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	d := fakeDeps(t, nil)
	d.resolve = storeResolver(dir)
	var stdout, stderr bytes.Buffer
	if code := run(t.Context(), []string{"-context", "broken"}, &stdout, &stderr, d); code != exitError {
		t.Errorf("exit code = %d, want %d", code, exitError)
	}
	checkOutput(t, "stderr", stderr.String(), `cannot read Docker context "broken": `+meta)
}

func TestUserAgent(t *testing.T) {
	t.Parallel()
	if ua := userAgent(); !strings.HasPrefix(ua, "drydock") || strings.ContainsAny(ua, "() ") {
		t.Errorf("userAgent() = %q", ua)
	}
}

// hangingPing is a service whose Ping blocks until its context ends, like
// an engine that accepts connections but never answers.
type hangingPing struct{ *dockerfake.Service }

func (h hangingPing) Ping(ctx context.Context) (docker.PingResult, error) {
	<-ctx.Done()
	return docker.PingResult{}, ctx.Err()
}

type closeRecorder struct {
	docker.Service
	closed bool
}

func (c *closeRecorder) Close() error {
	c.closed = true
	return c.Service.Close()
}

// checkOutput asserts that got contains want, or that got is empty when want
// is empty.
func checkOutput(t *testing.T, stream, got, want string) {
	t.Helper()
	if want == "" {
		if got != "" {
			t.Errorf("unexpected %s: %q", stream, got)
		}
		return
	}
	if !strings.Contains(got, want) {
		t.Errorf("%s = %q, want it to contain %q", stream, got, want)
	}
}

func TestSignalExitCode(t *testing.T) {
	t.Parallel()
	tests := []struct {
		sig  os.Signal
		want int
	}{
		{os.Interrupt, 130},
		{syscall.SIGTERM, 143},
		{nil, exitInterrupted},
	}
	for _, tt := range tests {
		if got := signalExitCode(tt.sig); got != tt.want {
			t.Errorf("signalExitCode(%v) = %d, want %d", tt.sig, got, tt.want)
		}
	}
}

// TestNewModelShowsContext checks that the TUI's header names the context
// the service was built for, and shows nothing for the default context.
func TestNewModelShowsContext(t *testing.T) {
	for _, tc := range []struct {
		ep   dockerctx.Endpoint
		want bool
	}{
		{dockerctx.Endpoint{Context: "colima", Host: "unix:///tmp/colima.sock"}, true},
		{dockerctx.DefaultEndpoint(), false},
	} {
		svc := dockerfake.New()
		svc.SetEndpoint(tc.ep)
		st := store.New(svc, func(tea.Msg) {})
		m := newModel(st, svc, startup{})
		m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
		header := strings.SplitN(ansi.Strip(m.View().Content), "\n", 2)[0]
		m.Close()
		if got := strings.Contains(header, "ctx:colima"); got != tc.want {
			t.Errorf("context %q: header %q, want indicator %v", tc.ep.Context, header, tc.want)
		}
		if !tc.want && strings.Contains(header, "ctx:") {
			t.Errorf("context %q: header %q shows a context indicator", tc.ep.Context, header)
		}
	}
}

// TestNewModelDetailPane checks that newModel wires the detail pane to the
// saved settings: shown by default on a wide terminal, hidden when the
// settings say so. Without the option the root would start with it off.
func TestNewModelDetailPane(t *testing.T) {
	for _, tc := range []struct {
		name  string
		start startup
		want  bool
	}{
		{"defaults", startup{}, true},
		{"hidden", startup{settings: prefs.Settings{Sort: prefs.SortName, HideDetail: true}}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := dockerfake.New()
			st := store.New(svc, func(tea.Msg) {})
			m := newModel(st, svc, tc.start)
			t.Cleanup(m.Close)
			m.Update(tea.WindowSizeMsg{Width: 160, Height: 30})
			lines := strings.Split(ansi.Strip(m.View().Content), "\n")
			if len(lines) < 3 {
				t.Fatalf("screen has %d lines", len(lines))
			}
			if got := strings.Contains(lines[2], "┬"); got != tc.want {
				t.Errorf("frame top %q: pane drawn %v, want %v", lines[2], got, tc.want)
			}
		})
	}
}

// TestNewModelMouse checks that newModel wires the mouse to the saved
// settings: on by default, off when the settings say so. Without the option
// the root would start with it off.
func TestNewModelMouse(t *testing.T) {
	for _, tc := range []struct {
		name  string
		start startup
		want  tea.MouseMode
	}{
		{"defaults", startup{}, tea.MouseModeCellMotion},
		{"off", startup{settings: prefs.Settings{Sort: prefs.SortName, NoMouse: true}}, tea.MouseModeNone},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := dockerfake.New()
			st := store.New(svc, func(tea.Msg) {})
			m := newModel(st, svc, tc.start)
			t.Cleanup(m.Close)
			m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
			if got := m.View().MouseMode; got != tc.want {
				t.Errorf("MouseMode = %v, want %v", got, tc.want)
			}
		})
	}
}

// --- saved settings ---

// writeStateFile writes data as the settings file under the XDG state
// directory dir and returns its path.
func writeStateFile(t *testing.T, dir, data string) string {
	t.Helper()
	path := filepath.Join(dir, "drydock", "state.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// startModel builds the TUI model from start against an empty fake engine,
// sized and, when init is true, initialized, and returns its rendered screen
// without styling. The store is not run, so no engine data arrives; init
// must be false when stats are on, since their command waits for the store.
func startModel(t *testing.T, start startup, init bool) string {
	t.Helper()
	svc := dockerfake.New()
	st := store.New(svc, func(tea.Msg) {})
	m := newModel(st, svc, start)
	t.Cleanup(m.Close)
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	if init {
		for _, msg := range uitest.Run(t, m.Init()) {
			m.Update(msg)
		}
	}
	return ansi.Strip(m.View().Content)
}

// TestRunSettingsNotReadBeforeUI covers spec "Settings read only when the UI
// starts": every early exit leaves the settings file alone.
func TestRunSettingsNotReadBeforeUI(t *testing.T) {
	t.Parallel()
	unreachable := func() docker.Service {
		f := dockerfake.New()
		f.SetError(dockerfake.MethodPing, syscall.ECONNREFUSED)
		return f
	}
	for _, tc := range []struct {
		name       string
		args       []string
		svc        func() docker.Service
		resolveErr error
		wantCode   int
	}{
		{name: "version", args: []string{"-version"}, wantCode: exitOK},
		{name: "help", args: []string{"-h"}, wantCode: exitOK},
		{name: "invalid flag", args: []string{"-nope"}, wantCode: exitUsage},
		{name: "context error", resolveErr: &dockerctx.FileError{Path: "/broken/config.json", Err: errors.New("bad")}, wantCode: exitError},
		{name: "unreachable engine", svc: unreachable, wantCode: exitError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var svc docker.Service
			if tc.svc != nil {
				svc = tc.svc()
			}
			d := fakeDeps(t, svc)
			if tc.resolveErr != nil {
				d.resolve = func(string) (dockerctx.Endpoint, error) { return dockerctx.Endpoint{}, tc.resolveErr }
			}
			d.prefsEnv = prefs.Env{
				Getenv: func(k string) string {
					t.Errorf("environment read for the settings file (%s)", k)
					return ""
				},
				LookupHome: func() string {
					t.Error("user database read for the settings file")
					return ""
				},
			}
			var stdout, stderr bytes.Buffer
			if code := run(t.Context(), tc.args, &stdout, &stderr, d); code != tc.wantCode {
				t.Errorf("exit code = %d, want %d (stderr %q)", code, tc.wantCode, stderr.String())
			}
		})
	}
}

// TestRunVersionWithBrokenSettings covers spec "Version with a broken
// settings file": -version succeeds and says nothing about the file.
func TestRunVersionWithBrokenSettings(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := writeStateFile(t, dir, "not json")
	d := fakeDeps(t, nil)
	d.prefsEnv = stateEnv(t, dir)
	var stdout, stderr bytes.Buffer
	if code := run(t.Context(), []string{"-version"}, &stdout, &stderr, d); code != exitOK {
		t.Errorf("exit code = %d, want %d", code, exitOK)
	}
	checkOutput(t, "stderr", stderr.String(), "")
	if got := readFile(t, path); got != "not json" {
		t.Errorf("settings file changed to %q", got)
	}
}

func TestLoadStartup(t *testing.T) {
	t.Parallel()
	t.Run("no location", func(t *testing.T) {
		t.Parallel()
		st := loadStartup(prefs.Env{
			Getenv:     func(string) string { return "" },
			LookupHome: func() string { return "" },
		})
		if st.settings != prefs.Defaults() || st.warning != "" {
			t.Errorf("startup = %+v, want defaults and no warning", st)
		}
		if st.saver.Prepare(prefs.Settings{Stats: true}) != nil {
			t.Error("a saver with no location would save")
		}
	})
	t.Run("missing file", func(t *testing.T) {
		t.Parallel()
		st := loadStartup(stateEnv(t, t.TempDir()))
		if st.settings != prefs.Defaults() || st.warning != "" || st.saver == nil {
			t.Errorf("startup = %+v, want defaults, a saver and no warning", st)
		}
	})
	t.Run("saved settings", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		writeStateFile(t, dir, `{"version":1,"containers":{"stats":true,"sort":"mem","all":true},"images":{"all":true}}`)
		st := loadStartup(stateEnv(t, dir))
		want := prefs.Settings{Stats: true, Sort: prefs.SortMEM, ContainersAll: true, ImagesAll: true}
		if st.settings != want || st.warning != "" {
			t.Errorf("startup = %+v, want %+v and no warning", st, want)
		}
	})
	t.Run("malformed file", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		path := writeStateFile(t, dir, `{"version":1,`)
		st := loadStartup(stateEnv(t, dir))
		want := "saved settings ignored (" + path + "): invalid JSON"
		if st.settings != prefs.Defaults() || !strings.HasPrefix(st.warning, want) {
			t.Errorf("startup = %+v, want defaults and a warning starting %q", st, want)
		}
	})
	t.Run("newer file", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		path := writeStateFile(t, dir, `{"version":2}`)
		st := loadStartup(stateEnv(t, dir))
		want := "saved settings ignored (" + path + "): written by a newer drydock"
		if st.settings != prefs.Defaults() || st.warning != want {
			t.Errorf("startup = %+v, want defaults and warning %q", st, want)
		}
		if st.saver.Prepare(prefs.Settings{Stats: true}) != nil {
			t.Error("a saver for a newer file would save")
		}
	})
	t.Run("warning sanitized", func(t *testing.T) {
		t.Parallel()
		dir := filepath.Join(t.TempDir(), "evil\x1b]0;pwned\x07")
		writeStateFile(t, dir, "nope")
		st := loadStartup(stateEnv(t, dir))
		if st.warning == "" || strings.ContainsAny(st.warning, "\x1b\x07") {
			t.Errorf("warning %q is missing or holds control characters", st.warning)
		}
	})
}

// TestStartWithSavedStats covers container-management "On at startup when
// saved" and "Saved order at startup" from the command's side.
func TestStartWithSavedStats(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeStateFile(t, dir, `{"version":1,"containers":{"stats":false,"sort":"cpu"}}`)
	screen := startModel(t, loadStartup(stateEnv(t, dir)), false)
	header := strings.SplitN(screen, "\n", 2)[0]
	if !strings.Contains(header, "stats") {
		t.Errorf("header %q does not indicate stats", header)
	}
	if strings.Contains(header, "sort") {
		t.Errorf("header %q has a sort pill, which the title marker replaced", header)
	}
	if !strings.Contains(screen, "CPU ▼") {
		t.Errorf("screen has no CPU ▼ title:\n%s", screen)
	}
	if strings.Contains(screen, "saved settings ignored") {
		t.Error("warning shown for a usable file")
	}
}

// TestStartWithMalformedSettings covers spec "Malformed file": defaults and
// a warning naming the file in the status area.
func TestStartWithMalformedSettings(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := writeStateFile(t, dir, "stats=on")
	screen := startModel(t, loadStartup(stateEnv(t, dir)), true)
	header := strings.SplitN(screen, "\n", 2)[0]
	if strings.Contains(header, "stats") || !strings.Contains(header, "running") {
		t.Errorf("header %q, want the defaults (running, no stats)", header)
	}
	// The status area is cut to the terminal width, and temporary paths can
	// be long (macOS), so only the start of the path is checked here;
	// TestLoadStartup checks the full warning text.
	want := "✗ saved settings ignored (" + path[:min(len(path), 20)]
	if !strings.Contains(screen, want) {
		t.Errorf("screen does not show %q:\n%s", want, screen)
	}
}

// TestRunMalformedSettingsReplacedOnChange covers spec "Malformed file
// replaced" through run: drydock starts, the change is saved over the bad file.
func TestRunMalformedSettingsReplacedOnChange(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := writeStateFile(t, dir, "stats=on")
	d := fakeDeps(t, dockerfake.New())
	d.prefsEnv = stateEnv(t, dir)
	d.programOptions = tuiOptions(strings.NewReader("tq"))
	var stdout, stderr bytes.Buffer
	if code := run(t.Context(), nil, &stdout, &stderr, d); code != exitOK {
		t.Fatalf("exit code = %d, want %d (stderr %q)", code, exitOK, stderr.String())
	}
	if s, res := prefs.Load(path); res.Status != prefs.LoadOK || !s.Stats {
		t.Errorf("settings file = %+v (%+v), want stats on", s, res)
	}
}

// TestRunNewerFileKept covers spec "Newer file kept": a toggle does not
// touch a file written by a newer drydock.
func TestRunNewerFileKept(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	const data = `{"version":2,"containers":{"stats":false},"future":true}`
	path := writeStateFile(t, dir, data)
	d := fakeDeps(t, dockerfake.New())
	d.prefsEnv = stateEnv(t, dir)
	d.programOptions = tuiOptions(strings.NewReader("tq"))
	var stdout, stderr bytes.Buffer
	if code := run(t.Context(), nil, &stdout, &stderr, d); code != exitOK {
		t.Fatalf("exit code = %d, want %d (stderr %q)", code, exitOK, stderr.String())
	}
	if got := readFile(t, path); got != data {
		t.Errorf("settings file changed to %q", got)
	}
}

// TestRunQuitRightAfterChange covers spec "Quit right after a change": the
// change made by the key before q is saved by the time run returns.
func TestRunQuitRightAfterChange(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	d := fakeDeps(t, dockerfake.New())
	d.prefsEnv = stateEnv(t, dir)
	d.programOptions = tuiOptions(strings.NewReader("oq"))
	var stdout, stderr bytes.Buffer
	if code := run(t.Context(), nil, &stdout, &stderr, d); code != exitOK {
		t.Fatalf("exit code = %d, want %d (stderr %q)", code, exitOK, stderr.String())
	}
	path := filepath.Join(dir, "drydock", "state.json")
	s, res := prefs.Load(path)
	if res.Status != prefs.LoadOK || s.Sort != prefs.SortCPU || !s.Stats {
		t.Errorf("settings file = %+v (%+v), want sorted by CPU with stats on", s, res)
	}
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if mode := fi.Mode().Perm(); mode != 0o600 {
		t.Errorf("settings file mode %o, want 600", mode)
	}
}

// TestRunNoChangeWritesNothing checks that quitting without changing a
// remembered setting creates no settings file.
func TestRunNoChangeWritesNothing(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	d := fakeDeps(t, dockerfake.New())
	d.prefsEnv = stateEnv(t, dir)
	var stdout, stderr bytes.Buffer
	if code := run(t.Context(), nil, &stdout, &stderr, d); code != exitOK {
		t.Fatalf("exit code = %d, want %d (stderr %q)", code, exitOK, stderr.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "drydock")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("settings directory exists after a run with no change (err %v)", err)
	}
}

// pingRecorder records the deadline of the ping and returns err.
type pingRecorder struct {
	*dockerfake.Service
	deadline time.Duration
	err      error
}

func (p *pingRecorder) Ping(ctx context.Context) (docker.PingResult, error) {
	if dl, ok := ctx.Deadline(); ok {
		p.deadline = time.Until(dl)
	}
	return docker.PingResult{}, p.err
}

// sshRunDeps resolves to ep, with distinct local and ssh startup timeouts.
func sshRunDeps(t *testing.T, svc docker.Service, ep dockerctx.Endpoint) deps {
	t.Helper()
	d := fakeDeps(t, svc)
	d.resolve = func(string) (dockerctx.Endpoint, error) { return ep, nil }
	d.pingTimeout = 5 * time.Second
	d.sshPingTimeout = 30 * time.Second
	return d
}

// withTUIOutput makes the program draw into out instead of discarding it, so
// a test can assert that nothing reached the terminal.
func withTUIOutput(d deps, out io.Writer) deps {
	d.programOptions = []tea.ProgramOption{
		tea.WithInput(strings.NewReader("q")),
		tea.WithOutput(out),
		tea.WithWindowSize(100, 30),
		tea.WithEnvironment([]string{"TERM=xterm-256color"}),
	}
	return d
}

func TestRunStartupTimeoutDependsOnEndpoint(t *testing.T) {
	t.Parallel()
	ssh := dockerctx.Endpoint{Context: "remote", SSH: dockerctx.SSHTarget{User: "me", Host: "build-box"}}
	for _, tt := range []struct {
		name     string
		ep       dockerctx.Endpoint
		min, max time.Duration
	}{
		{"ssh", ssh, 25 * time.Second, 30 * time.Second},
		{"local", dockerctx.DefaultEndpoint(), 0, 5 * time.Second},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			p := &pingRecorder{Service: dockerfake.New(), err: errors.New("stop here")}
			var stdout, stderr bytes.Buffer
			run(t.Context(), nil, &stdout, &stderr, sshRunDeps(t, p, tt.ep))
			if p.deadline <= tt.min || p.deadline > tt.max {
				t.Errorf("ping deadline = %v, want in (%v, %v]", p.deadline, tt.min, tt.max)
			}
		})
	}
}

func TestRunSSHFailures(t *testing.T) {
	t.Parallel()
	ep := dockerctx.Endpoint{Context: "remote", SSH: dockerctx.SSHTarget{User: "me", Host: "build-box", Port: "2222"}}
	tests := []struct {
		name string
		err  error
		want string
	}{
		{"auth", &docker.SSHError{Kind: docker.SSHFailureAuth, ExitCode: 255, Stderr: "me@build-box: Permission denied (publickey).", Endpoint: "ssh://build-box:2222"},
			`ssh authentication to the Docker engine for context "remote" (ssh://build-box:2222) failed`},
		{"not found", &docker.SSHError{Kind: docker.SSHFailureNotFound, ExitCode: -1, Endpoint: "ssh://build-box:2222"},
			"the ssh program was not found"},
		{"timeout with ssh output", &docker.SSHError{Kind: docker.SSHFailureTimeout, ExitCode: -1,
			Stderr: "Authenticating to build-box\x1b[2J", Endpoint: "ssh://build-box:2222"},
			"did not respond within 30s; ssh reported: Authenticating to build-box"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			p := &pingRecorder{Service: dockerfake.New(), err: tt.err}
			p.SetHost("ssh://me@build-box:2222")
			p.SetEndpoint(ep)
			var stdout, stderr, tui bytes.Buffer
			code := run(t.Context(), nil, &stdout, &stderr, withTUIOutput(sshRunDeps(t, p, ep), &tui))
			if code != exitError {
				t.Errorf("exit code = %d, want %d", code, exitError)
			}
			checkOutput(t, "stdout", stdout.String(), "")
			checkOutput(t, "stderr", stderr.String(), tt.want)
			if strings.ContainsAny(stderr.String(), "\x1b") ||
				strings.Contains(stderr.String(), "me@") {
				t.Errorf("stderr is not clean: %q", stderr.String())
			}
			if tui.Len() != 0 {
				t.Errorf("the terminal was written to before the failure: %q", tui.String())
			}
		})
	}
}

// A ping that times out against a service that reports ssh output keeps
// that output instead of the bare deadline error.
func TestRunSSHTimeoutKeepsSSHOutput(t *testing.T) {
	t.Parallel()
	ep := dockerctx.Endpoint{Context: "remote", SSH: dockerctx.SSHTarget{Host: "build-box"}}
	p := &sshHang{Service: dockerfake.New()}
	p.SetHost("ssh://build-box")
	p.SetEndpoint(ep)
	d := sshRunDeps(t, p, ep)
	d.sshPingTimeout = 100 * time.Millisecond
	var stdout, stderr, tui bytes.Buffer
	if code := run(t.Context(), nil, &stdout, &stderr, withTUIOutput(d, &tui)); code != exitError {
		t.Errorf("exit code = %d, want %d", code, exitError)
	}
	checkOutput(t, "stderr", stderr.String(), "did not respond within 100ms; ssh reported: banner text")
	if tui.Len() != 0 {
		t.Errorf("the terminal was written to before the failure: %q", tui.String())
	}
}

type sshHang struct{ *dockerfake.Service }

func (h *sshHang) Ping(ctx context.Context) (docker.PingResult, error) {
	<-ctx.Done()
	return docker.PingResult{}, &docker.SSHError{Kind: docker.SSHFailureTimeout, ExitCode: -1, Stderr: "banner text", Endpoint: "ssh://build-box"}
}

// An ssh endpoint, from a context or from DOCKER_HOST, reaches the service
// as the resolved target and starts the program: exit 0 and nothing written
// to the terminal's stdout or stderr.
func TestRunSSHEndpointSucceeds(t *testing.T) {
	t.Parallel()
	named := t.TempDir()
	writeContext(t, named, "box", "ssh://me@build-box:2222")
	emptyDir := t.TempDir()
	want := dockerctx.SSHTarget{User: "me", Host: "build-box", Port: "2222"}

	tests := []struct {
		name    string
		args    []string
		resolve func(string) (dockerctx.Endpoint, error)
	}{
		{"named context", []string{"-context", "box"}, storeResolver(named)},
		{"DOCKER_HOST", nil, func(flag string) (dockerctx.Endpoint, error) {
			return dockerctx.Resolve(dockerctx.Inputs{Flag: flag, ConfigDir: emptyDir, Getenv: func(k string) string {
				if k == "DOCKER_HOST" {
					return "ssh://me@build-box:2222"
				}
				return ""
			}})
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var got dockerctx.Endpoint
			svc := &pingRecorder{Service: dockerfake.New()}
			svc.SetHost("ssh://me@build-box:2222")
			var tui bytes.Buffer
			d := withTUIOutput(sshRunDeps(t, svc, dockerctx.Endpoint{}), &tui)
			d.resolve = tt.resolve
			d.newService = func(ep dockerctx.Endpoint) (docker.Service, error) {
				got = ep
				return svc, nil
			}
			var stdout, stderr bytes.Buffer
			if code := run(t.Context(), tt.args, &stdout, &stderr, d); code != exitOK {
				t.Fatalf("exit code = %d, want %d (stderr: %q)", code, exitOK, stderr.String())
			}
			if got.SSH != want {
				t.Errorf("service got SSH %+v, want %+v", got.SSH, want)
			}
			// The startup timeout is pinned by TestRunStartupTimeoutDependsOnEndpoint
			// (the store pings again later and overwrites the recorded deadline).
			if svc.deadline == 0 {
				t.Error("the engine was never pinged")
			}
			if tui.Len() == 0 {
				t.Error("the TUI never started")
			}
			checkOutput(t, "stdout", stdout.String(), "")
			checkOutput(t, "stderr", stderr.String(), "")
		})
	}
}

// An invalid ssh DOCKER_HOST fails before any service is created and names
// the variable, without echoing a password.
func TestRunDockerHostSSHInvalid(t *testing.T) {
	t.Parallel()
	d := fakeDeps(t, nil) // the service must not be created
	dir := t.TempDir()
	d.resolve = func(flag string) (dockerctx.Endpoint, error) {
		return dockerctx.Resolve(dockerctx.Inputs{Flag: flag, ConfigDir: dir, Getenv: func(k string) string {
			if k == "DOCKER_HOST" {
				return "ssh://me:secret@build-box"
			}
			return ""
		}})
	}
	var stdout, stderr bytes.Buffer
	if code := run(t.Context(), nil, &stdout, &stderr, d); code != exitError {
		t.Errorf("exit code = %d, want %d", code, exitError)
	}
	checkOutput(t, "stdout", stdout.String(), "")
	checkOutput(t, "stderr", stderr.String(), "DOCKER_HOST is an invalid ssh endpoint: it must not contain a password")
	if strings.Contains(stderr.String(), "secret") {
		t.Errorf("stderr echoes the password: %q", stderr.String())
	}
}

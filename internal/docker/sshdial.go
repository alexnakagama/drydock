package docker

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/alexnakagama/drydock/internal/docker/dockerctx"
)

// sshProgram is the ssh client started for ssh:// endpoints. It is a
// variable so tests can point it at a fake script.
var sshProgram = "ssh"

const (
	// sshConnectTimeout bounds ssh's TCP connect, in seconds.
	sshConnectTimeout = 10
	// sshAliveInterval and sshAliveCountMax make ssh exit after about
	// 45 seconds without a reply, so a silent network loss ends the stream.
	sshAliveInterval = 15
	sshAliveCountMax = 3
	// sshWaitDelay bounds how long a finished ssh may keep its pipes (a
	// ControlPersist master inherits stderr) before they are closed.
	sshWaitDelay = 2 * time.Second
	// sshStderrTail is how much of ssh's stderr is kept: the last line is
	// the useful one.
	sshStderrTail = 4096
)

// SSHErrorKind says why an ssh connection failed, as far as ssh's
// well-known messages tell.
type SSHErrorKind int

const (
	// SSHFailureOther is any failure not covered by a more specific kind.
	SSHFailureOther SSHErrorKind = iota
	// SSHFailureNotFound means the ssh program is not installed.
	SSHFailureNotFound
	// SSHFailureAuth means the host refused our authentication.
	SSHFailureAuth
	// SSHFailureHostKey means the host key is unknown or has changed.
	SSHFailureHostKey
	// SSHFailureRemoteDocker means `docker system dial-stdio` could not run
	// on the remote host.
	SSHFailureRemoteDocker
	// SSHFailureUnreachable means the host could not be resolved or reached.
	SSHFailureUnreachable
	// SSHFailureTimeout means the engine did not answer in time; Stderr
	// holds what ssh had reported until then.
	SSHFailureTimeout
)

// SSHError is returned by the ssh dialer when the ssh process fails before
// the engine answers, or cannot be started. It deliberately is not a
// net.Error and wraps neither os.ErrPermission nor os.ErrNotExist, so the
// SDK passes it through (as "error during connect: %w") instead of
// replacing it with a message built from its own placeholder host.
type SSHError struct {
	Kind SSHErrorKind
	// ExitCode is ssh's exit status, or -1 if it did not exit normally.
	ExitCode int
	// Stderr is the tail of what ssh wrote to standard error. It is raw
	// process output: sanitize it before display.
	Stderr string
	// Endpoint is the ssh endpoint with its user removed.
	Endpoint string
}

func (e *SSHError) Error() string {
	var b strings.Builder
	switch e.Kind {
	case SSHFailureNotFound:
		fmt.Fprintf(&b, "the ssh program was not found, needed to reach %s", e.Endpoint)
	case SSHFailureTimeout:
		fmt.Fprintf(&b, "ssh to %s did not answer in time", e.Endpoint)
	default:
		fmt.Fprintf(&b, "ssh to %s failed", e.Endpoint)
		if e.ExitCode >= 0 {
			fmt.Fprintf(&b, " (exit status %d)", e.ExitCode)
		}
	}
	if s := strings.TrimSpace(e.Stderr); s != "" {
		b.WriteString(": ")
		b.WriteString(SanitizeText(s))
	}
	return b.String()
}

// Unwrap makes a timeout *SSHError match context.DeadlineExceeded, as the
// plain error it replaces did. No other kind wraps anything.
func (e *SSHError) Unwrap() error {
	if e.Kind == SSHFailureTimeout {
		return context.DeadlineExceeded
	}
	return nil
}

var (
	remoteDockerMissing = regexp.MustCompile(`(?i)docker: (command )?not found|'dial-stdio' is not a docker command`)
	// OpenSSH's own wording is capitalized; the remote docker CLI's
	// ("permission denied while trying to connect to the Docker daemon",
	// "connection refused") is lowercase and must not be taken for it, so
	// these are matched case-sensitively.
	unreachableMarkers = []string{
		"Could not resolve hostname", "Connection refused", "No route to host",
		"Connection timed out", "Network is unreachable", "Operation timed out",
	}
)

// classifySSHFailure maps an ssh exit status and stderr to a kind. The
// wording is OpenSSH's; anything unknown is SSHFailureOther, never a wrong
// specific kind.
func classifySSHFailure(exitCode int, stderr string) SSHErrorKind {
	// ssh exits 255 for its own errors and otherwise returns the remote
	// command's status, so OpenSSH wording is trusted only with 255 (or no
	// normal exit): remote output such as "bash: docker: Permission denied"
	// (status 126) must not be taken for an ssh failure.
	own := exitCode == 255 || exitCode < 0
	switch {
	case own && (strings.Contains(stderr, "Host key verification failed") ||
		strings.Contains(stderr, "REMOTE HOST IDENTIFICATION HAS CHANGED")):
		return SSHFailureHostKey
	case own && strings.Contains(stderr, "Permission denied"):
		return SSHFailureAuth
	case exitCode == 127, remoteDockerMissing.MatchString(stderr):
		return SSHFailureRemoteDocker
	}
	if own {
		for _, m := range unreachableMarkers {
			if strings.Contains(stderr, m) {
				return SSHFailureUnreachable
			}
		}
	}
	return SSHFailureOther
}

// errSSHDialerClosed is returned for a dial after the service was closed.
var errSSHDialerClosed = errors.New("docker: ssh connection refused: the service is closed")

// sshDialer starts one `ssh ... docker system dial-stdio` process per
// connection and tracks the live ones, so closing it reaps every ssh
// process it ever started.
type sshDialer struct {
	program  string
	target   dockerctx.SSHTarget
	endpoint string // target without its user, for errors

	aliveInterval int
	aliveCountMax int
	waitDelay     time.Duration
	// grace is how long Close waits for ssh to exit on its own, after
	// closing its stdin, before killing it.
	grace time.Duration

	mu      sync.Mutex
	closed  bool
	conns   map[*sshConn]struct{}
	lastErr *SSHError // the latest failure of any connection
	errSeq  uint64    // counts recorded failures

	connSeq        uint64 // counts connections started
	lastClosedID   uint64 // id of the latest closed connection with stderr
	lastClosedTail string // that connection's stderr
}

func newSSHDialer(program string, target dockerctx.SSHTarget) *sshDialer {
	return &sshDialer{
		program:       program,
		target:        target,
		endpoint:      RedactHost(target.String()),
		aliveInterval: sshAliveInterval,
		aliveCountMax: sshAliveCountMax,
		waitDelay:     sshWaitDelay,
		grace:         sshWaitDelay,
		conns:         make(map[*sshConn]struct{}),
	}
}

// args returns ssh's argument vector. User, port and host are separate
// arguments and the host follows "--", so no endpoint text is read as an
// option; -T keeps a RequestTTY setting from corrupting the byte stream.
func (d *sshDialer) args() []string {
	a := []string{
		"-T",
		"-o", "BatchMode=yes",
		"-o", "ConnectTimeout=" + strconv.Itoa(sshConnectTimeout),
		"-o", "ServerAliveInterval=" + strconv.Itoa(d.aliveInterval),
		"-o", "ServerAliveCountMax=" + strconv.Itoa(d.aliveCountMax),
	}
	if d.target.User != "" {
		a = append(a, "-l", d.target.User)
	}
	if d.target.Port != "" {
		a = append(a, "-p", d.target.Port)
	}
	return append(a, "--", d.target.Host, "docker", "system", "dial-stdio")
}

// environ returns the child's environment: the parent's, with the askpass
// helpers disabled so no graphical prompt is launched.
func sshEnviron(parent []string) []string {
	env := make([]string, 0, len(parent)+2)
	for _, kv := range parent {
		if strings.HasPrefix(kv, "SSH_ASKPASS_REQUIRE=") || strings.HasPrefix(kv, "DISPLAY=") {
			continue
		}
		env = append(env, kv)
	}
	return append(env, "SSH_ASKPASS_REQUIRE=never", "DISPLAY=")
}

// DialContext is a net dialer: the network and address are ignored, the
// connection always goes to the endpoint. ctx bounds only the start of the
// process; once it is running the connection lives until Close.
func (d *sshDialer) DialContext(ctx context.Context, _, _ string) (net.Conn, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if d.isClosed() {
		return nil, errSSHDialerClosed
	}
	path, err := exec.LookPath(d.program)
	if err != nil {
		e := &SSHError{Kind: SSHFailureNotFound, ExitCode: -1, Endpoint: d.endpoint}
		d.recordError(e)
		return nil, e
	}

	// The child's stdin and stdout are our own pipes rather than
	// cmd.StdinPipe/StdoutPipe, so reading never races with Wait.
	inR, inW, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	outR, outW, err := os.Pipe()
	if err != nil {
		_ = inR.Close()
		_ = inW.Close()
		return nil, err
	}

	c := &sshConn{
		d:      d,
		stdin:  inW,
		stdout: outR,
		stderr: &tailBuffer{max: sshStderrTail},
		done:   make(chan struct{}),
	}
	cmd := exec.Command(path, d.args()...)
	cmd.Stdin = inR
	cmd.Stdout = outW
	cmd.Stderr = c.stderr
	cmd.Env = sshEnviron(os.Environ())
	cmd.WaitDelay = d.waitDelay
	detachFromTerminal(cmd)
	c.cmd = cmd

	started := make(chan error, 1)
	go func() {
		// Start and Wait share one OS thread, kept locked until the
		// process is gone: Pdeathsig is tied to the thread that started it.
		runtime.LockOSThread()
		err := cmd.Start()
		started <- err
		if err != nil {
			return
		}
		c.waitErr = cmd.Wait()
		close(c.done)
	}()
	err = <-started
	// The child holds its own copies now.
	_ = inR.Close()
	_ = outW.Close()
	if err != nil {
		_ = inW.Close()
		_ = outR.Close()
		return nil, d.startError(err)
	}

	if !d.register(c) {
		_ = c.Close()
		return nil, errSSHDialerClosed
	}
	if err := ctx.Err(); err != nil {
		_ = c.Close()
		return nil, err
	}
	return c, nil
}

// startError converts a failure to start the process into an *SSHError.
func (d *sshDialer) startError(err error) error {
	kind := SSHFailureOther
	if errors.Is(err, exec.ErrNotFound) || errors.Is(err, os.ErrNotExist) {
		kind = SSHFailureNotFound
	}
	e := &SSHError{Kind: kind, ExitCode: -1, Endpoint: d.endpoint}
	if kind == SSHFailureOther {
		e.Stderr = err.Error()
	}
	d.recordError(e)
	return e
}

func (d *sshDialer) isClosed() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.closed
}

// register adds c to the live connections. It reports false if the dialer
// was closed while c was starting; the caller must then close c.
func (d *sshDialer) register(c *sshConn) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return false
	}
	d.connSeq++
	c.id = d.connSeq
	d.conns[c] = struct{}{}
	return true
}

// unregister removes c from the live connections, remembering its stderr so
// a failure that outlives the connection can still be explained.
func (d *sshDialer) unregister(c *sshConn) {
	tail := c.stderr.String()
	d.mu.Lock()
	delete(d.conns, c)
	if tail != "" && c.id > d.lastClosedID {
		d.lastClosedID, d.lastClosedTail = c.id, tail
	}
	d.mu.Unlock()
}

// connMark returns a marker for stderrSince: connections started later
// have a higher id.
func (d *sshDialer) connMark() uint64 {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.connSeq
}

// stderrSince returns what ssh wrote to stderr, as far as the newest
// connection started after mark is concerned (live or already closed), or
// "". It is raw process output: sanitize it before display.
func (d *sshDialer) stderrSince(mark uint64) string {
	d.mu.Lock()
	var newest *sshConn
	for c := range d.conns {
		if c.id > mark && (newest == nil || c.id > newest.id) {
			newest = c
		}
	}
	closedID, closedTail := d.lastClosedID, d.lastClosedTail
	d.mu.Unlock()
	if newest != nil && closedID <= newest.id {
		if s := newest.stderr.String(); s != "" {
			return s
		}
	}
	if closedID > mark {
		return closedTail
	}
	return ""
}

// recordError remembers e as the latest failure.
func (d *sshDialer) recordError(e *SSHError) {
	d.mu.Lock()
	d.lastErr = e
	d.errSeq++
	d.mu.Unlock()
}

// failureSeq returns a marker for failureSince.
func (d *sshDialer) failureSeq() uint64 {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.errSeq
}

// failureSince returns the latest failure recorded after seq was taken, or
// nil. The SDK may replace a dial error with its own text, so callers use
// this to recover the cause.
func (d *sshDialer) failureSince(seq uint64) *SSHError {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.errSeq == seq {
		return nil
	}
	return d.lastErr
}

// liveConns returns the number of connections not yet closed.
func (d *sshDialer) liveConns() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(d.conns)
}

// Close closes every live connection and refuses later dials. It returns
// once every ssh process has been reaped.
func (d *sshDialer) Close() error {
	d.mu.Lock()
	d.closed = true
	conns := make([]*sshConn, 0, len(d.conns))
	for c := range d.conns {
		conns = append(conns, c)
	}
	d.mu.Unlock()

	var wg sync.WaitGroup
	for _, c := range conns {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = c.Close()
		}()
	}
	wg.Wait()
	return nil
}

// sshConn is a net.Conn over the stdin and stdout of an ssh process.
type sshConn struct {
	d      *sshDialer
	cmd    *exec.Cmd
	stdin  *os.File
	stdout *os.File
	stderr *tailBuffer

	id      uint64        // 1 + the number of connections started before it
	done    chan struct{} // closed once the process has been waited for
	waitErr error         // valid after done is closed

	gotData   atomic.Bool
	closed    atomic.Bool
	closeOnce sync.Once
}

var _ net.Conn = (*sshConn)(nil)

// Read implements net.Conn. If the process ends before sending anything,
// the error is an *SSHError describing why.
func (c *sshConn) Read(p []byte) (int, error) {
	n, err := c.stdout.Read(p)
	if n > 0 {
		c.gotData.Store(true)
	}
	if err == nil || n > 0 {
		return n, err
	}
	return n, c.translate(err)
}

// Write implements net.Conn.
func (c *sshConn) Write(p []byte) (int, error) {
	n, err := c.stdin.Write(p)
	if err == nil {
		return n, nil
	}
	return n, c.translate(err)
}

// translate maps a pipe error to what the caller should see: net.ErrClosed
// after Close, the deadline error unchanged, an *SSHError when ssh failed
// before the engine answered, and err otherwise.
func (c *sshConn) translate(err error) error {
	if c.closed.Load() || errors.Is(err, os.ErrClosed) {
		return net.ErrClosed
	}
	if errors.Is(err, os.ErrDeadlineExceeded) || c.gotData.Load() {
		return err
	}
	// ssh closed its end before the engine said anything: wait (bounded)
	// for the exit status and report it. Wait itself may take up to
	// waitDelay after the exit when a ControlPersist master holds stderr,
	// so this must wait longer than that.
	select {
	case <-c.done:
	case <-time.After(2*c.d.waitDelay + time.Second):
	}
	return c.exitError()
}

// exitError builds the *SSHError for a process that ended early. If the
// process has not been reaped it reports an unknown exit status.
func (c *sshConn) exitError() error {
	code := -1
	select {
	case <-c.done:
		var ee *exec.ExitError
		if errors.As(c.waitErr, &ee) {
			code = ee.ExitCode()
		} else if c.waitErr == nil {
			code = 0
		}
	default:
	}
	stderr := c.stderr.String()
	e := &SSHError{
		Kind:     classifySSHFailure(code, stderr),
		ExitCode: code,
		Stderr:   stderr,
		Endpoint: c.d.endpoint,
	}
	c.d.recordError(e)
	return e
}

// Close implements net.Conn. It closes the pipes, gives ssh the grace
// period to exit, kills it if it does not, and returns once it is reaped.
func (c *sshConn) Close() error {
	c.closeOnce.Do(func() {
		c.closed.Store(true)
		// Closing stdout unblocks a pending Read; closing stdin tells the
		// remote dial-stdio to end.
		_ = c.stdin.Close()
		_ = c.stdout.Close()
		select {
		case <-c.done:
		case <-time.After(c.d.grace):
			_ = c.cmd.Process.Kill()
			<-c.done
		}
		c.d.unregister(c)
	})
	return nil
}

type sshAddr string

func (sshAddr) Network() string  { return "ssh" }
func (a sshAddr) String() string { return string(a) }

// LocalAddr implements net.Conn.
func (c *sshConn) LocalAddr() net.Addr { return sshAddr("drydock") }

// RemoteAddr implements net.Conn.
func (c *sshConn) RemoteAddr() net.Addr { return sshAddr(c.d.endpoint) }

// SetDeadline implements net.Conn.
func (c *sshConn) SetDeadline(t time.Time) error {
	return errors.Join(c.stdout.SetReadDeadline(t), c.stdin.SetWriteDeadline(t))
}

// SetReadDeadline implements net.Conn.
func (c *sshConn) SetReadDeadline(t time.Time) error { return c.stdout.SetReadDeadline(t) }

// SetWriteDeadline implements net.Conn.
func (c *sshConn) SetWriteDeadline(t time.Time) error { return c.stdin.SetWriteDeadline(t) }

// tailBuffer is an io.Writer that keeps only the last max bytes written.
type tailBuffer struct {
	mu  sync.Mutex
	max int
	buf []byte
}

func (t *tailBuffer) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, p...)
	if over := len(t.buf) - t.max; over > 0 {
		n := copy(t.buf, t.buf[over:])
		t.buf = t.buf[:n]
	}
	return len(p), nil
}

// String returns the kept tail, trimmed to valid UTF-8.
func (t *tailBuffer) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return strings.TrimSpace(strings.ToValidUTF8(string(t.buf), "�"))
}

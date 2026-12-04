//go:build unix

package docker

import (
	"context"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/alexnakagama/drydock/internal/docker/dockerctx"
)

// fakeSSH writes an executable shell script that stands in for ssh and
// returns its path.
func fakeSSH(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "ssh")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

// testDialer returns a dialer for target that runs the fake ssh script and
// has short timeouts.
func testDialer(t *testing.T, script string, target dockerctx.SSHTarget) *sshDialer {
	t.Helper()
	d := newSSHDialer(fakeSSH(t, script), target)
	d.waitDelay = 300 * time.Millisecond
	d.grace = 300 * time.Millisecond
	t.Cleanup(func() { _ = d.Close() })
	return d
}

var buildBox = dockerctx.SSHTarget{User: "me", Host: "build-box", Port: "2222"}

func readPID(t *testing.T, path string) int {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		b, err := os.ReadFile(path)
		if err == nil {
			if pid, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil {
				return pid
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("pid file %s never written: %v", path, err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// requireGone fails unless the process no longer exists (it was reaped).
func requireGone(t *testing.T, pid int) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		if err := syscall.Kill(pid, 0); errors.Is(err, syscall.ESRCH) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("process %d is still alive", pid)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestSSHDialerArgvAndRoundTrip(t *testing.T) {
	argsFile := filepath.Join(t.TempDir(), "args")
	t.Setenv("FAKE_SSH_ARGS", argsFile)
	d := testDialer(t, `printf '%s\n' "$@" > "$FAKE_SSH_ARGS"; exec cat`, buildBox)

	conn, err := d.DialContext(context.Background(), "tcp", "ignored:1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Write([]byte("hello\n")); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 6)
	if _, err := io.ReadFull(conn, buf); err != nil || string(buf) != "hello\n" {
		t.Fatalf("round trip = %q, %v", buf, err)
	}
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}

	got, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"-T",
		"-o", "BatchMode=yes",
		"-o", "ConnectTimeout=10",
		"-o", "ServerAliveInterval=15",
		"-o", "ServerAliveCountMax=3",
		"-l", "me",
		"-p", "2222",
		"--", "build-box", "docker", "system", "dial-stdio",
	}
	if g := strings.Split(strings.TrimSuffix(string(got), "\n"), "\n"); strings.Join(g, "\x00") != strings.Join(want, "\x00") {
		t.Errorf("argv = %q, want %q", g, want)
	}
}

func TestSSHDialerArgvWithoutUserAndPort(t *testing.T) {
	d := newSSHDialer("ssh", dockerctx.SSHTarget{Host: "-oProxyCommand=x"})
	args := d.args()
	i := -1
	for n, a := range args {
		if a == "--" {
			i = n
		}
		if a == "-l" || a == "-p" {
			t.Errorf("unexpected %s in %q", a, args)
		}
	}
	if i < 0 || args[i+1] != "-oProxyCommand=x" {
		t.Errorf("host must follow --, got %q", args)
	}
}

func TestSSHDialerNoTerminalNoAskpass(t *testing.T) {
	// Even when the test runs from a terminal, the child has none.
	d := testDialer(t, `
if (exec 3</dev/tty) 2>/dev/null; then echo TTY; else echo NOTTY; fi
echo "askpass=$SSH_ASKPASS_REQUIRE display=[$DISPLAY]"
exec cat`, buildBox)
	t.Setenv("SSH_ASKPASS_REQUIRE", "force")
	t.Setenv("DISPLAY", ":0")

	conn, err := d.DialContext(context.Background(), "tcp", "x")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	want := "NOTTY\naskpass=never display=[]\n"
	buf := make([]byte, len(want))
	if _, err := io.ReadFull(conn, buf); err != nil || string(buf) != want {
		t.Errorf("child saw %q, %v; want %q", buf, err, want)
	}
}

func TestSSHDialerErrorsBeforeFirstRead(t *testing.T) {
	tests := []struct {
		name   string
		script string
		code   int
		kind   SSHErrorKind
		stderr string
	}{
		{"authentication", `echo 'me@build-box: Permission denied (publickey).' >&2; exit 255`, 255, SSHFailureAuth, "Permission denied"},
		{"host key", `echo 'Host key verification failed.' >&2; exit 255`, 255, SSHFailureHostKey, "Host key"},
		{"docker missing", `echo 'bash: docker: command not found' >&2; exit 127`, 127, SSHFailureRemoteDocker, "not found"},
		{"exit 127 alone", `exit 127`, 127, SSHFailureRemoteDocker, ""},
		{"old docker", `echo "docker: 'dial-stdio' is not a docker command." >&2; exit 1`, 1, SSHFailureRemoteDocker, "dial-stdio"},
		{"unreachable", `echo 'ssh: Could not resolve hostname build-box: Name or service not known' >&2; exit 255`, 255, SSHFailureUnreachable, "resolve"},
		// The remote docker's own lowercase wording is not ssh's.
		{"remote docker permission", `echo 'permission denied while trying to connect to the Docker daemon socket' >&2; exit 1`, 1, SSHFailureOther, "permission denied"},
		{"remote docker down", `echo 'dial unix /var/run/docker.sock: connect: connection refused' >&2; exit 1`, 1, SSHFailureOther, "connection refused"},
		{"ssh refused", `echo 'ssh: connect to host build-box port 22: Connection refused' >&2; exit 255`, 255, SSHFailureUnreachable, "Connection refused"},
		{"unknown wording", `echo 'something new' >&2; exit 255`, 255, SSHFailureOther, "something new"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			d := testDialer(t, tc.script, buildBox)
			conn, err := d.DialContext(context.Background(), "tcp", "x")
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = conn.Close() }()
			_, err = conn.Read(make([]byte, 1))
			var se *SSHError
			if !errors.As(err, &se) {
				t.Fatalf("Read error = %v (%T), want *SSHError", err, err)
			}
			if se.Kind != tc.kind || se.ExitCode != tc.code || !strings.Contains(se.Stderr, tc.stderr) {
				t.Errorf("SSHError = %+v, want kind %d exit %d stderr containing %q", se, tc.kind, tc.code, tc.stderr)
			}
			if se.Endpoint != "ssh://build-box:2222" {
				t.Errorf("Endpoint = %q, want it without the user", se.Endpoint)
			}
			if strings.Contains(se.Error(), "me@") && !strings.Contains(se.Stderr, "me@") {
				t.Errorf("Error() leaks the user: %q", se.Error())
			}
			// The SDK must not rewrite it: not a net.Error, not a
			// permission or not-exist error.
			var ne net.Error
			if errors.As(err, &ne) || errors.Is(err, os.ErrPermission) || errors.Is(err, os.ErrNotExist) {
				t.Errorf("SSHError must not be a net.Error, ErrPermission or ErrNotExist")
			}
		})
	}
}

func TestSSHDialerWriteBeforeFirstReadReportsSSHError(t *testing.T) {
	d := testDialer(t, `echo 'Permission denied (publickey).' >&2; exit 255`, buildBox)
	conn, err := d.DialContext(context.Background(), "tcp", "x")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	var err2 error
	for range 50 { // the first writes may still land in the pipe buffer
		if _, err2 = conn.Write([]byte("GET /_ping HTTP/1.1\r\n\r\n")); err2 != nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	var se *SSHError
	if !errors.As(err2, &se) || se.Kind != SSHFailureAuth {
		t.Fatalf("Write error = %v, want an authentication *SSHError", err2)
	}
}

func TestSSHDialerMissingBinary(t *testing.T) {
	d := newSSHDialer(filepath.Join(t.TempDir(), "no-such-ssh"), buildBox)
	_, err := d.DialContext(context.Background(), "tcp", "x")
	var se *SSHError
	if !errors.As(err, &se) || se.Kind != SSHFailureNotFound || se.ExitCode != -1 {
		t.Fatalf("error = %v, want an ssh-not-found *SSHError", err)
	}
	if errors.Is(err, os.ErrNotExist) || errors.Is(err, os.ErrPermission) {
		t.Errorf("must not wrap os.ErrNotExist or os.ErrPermission: %v", err)
	}
	if strings.Contains(se.Error(), "me@") {
		t.Errorf("Error() leaks the user: %q", se.Error())
	}
}

func TestSSHDialerNotExecutable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ssh")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := newSSHDialer(path, buildBox).DialContext(context.Background(), "tcp", "x")
	var se *SSHError
	if !errors.As(err, &se) {
		t.Fatalf("error = %v, want *SSHError", err)
	}
	if errors.Is(err, os.ErrPermission) {
		t.Errorf("must not wrap os.ErrPermission: %v", err)
	}
}

func TestSSHDialerCancelledContextStartsNothing(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "pid")
	t.Setenv("FAKE_SSH_PID", pidFile)
	d := testDialer(t, `echo $$ > "$FAKE_SSH_PID"; exec cat`, buildBox)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := d.DialContext(ctx, "tcp", "x"); !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
	if _, err := os.Stat(pidFile); err == nil {
		t.Error("ssh was started for a cancelled context")
	}
	if n := d.liveConns(); n != 0 {
		t.Errorf("%d live connections", n)
	}
}

func TestSSHConnCloseKillsHungProcess(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "pid")
	t.Setenv("FAKE_SSH_PID", pidFile)
	// Ignores stdin, so closing it does not end the process.
	d := testDialer(t, `echo $$ > "$FAKE_SSH_PID"; exec sleep 60`, buildBox)
	conn, err := d.DialContext(context.Background(), "tcp", "x")
	if err != nil {
		t.Fatal(err)
	}
	pid := readPID(t, pidFile)

	start := time.Now()
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(start); took > 3*time.Second {
		t.Errorf("Close took %v", took)
	}
	requireGone(t, pid)
	if n := d.liveConns(); n != 0 {
		t.Errorf("%d live connections after Close", n)
	}
	// Close is idempotent and Read/Write report a closed connection.
	if err := conn.Close(); err != nil {
		t.Errorf("second Close = %v", err)
	}
	if _, err := conn.Read(make([]byte, 1)); !errors.Is(err, net.ErrClosed) {
		t.Errorf("Read after Close = %v, want net.ErrClosed", err)
	}
	if _, err := conn.Write([]byte("x")); !errors.Is(err, net.ErrClosed) {
		t.Errorf("Write after Close = %v, want net.ErrClosed", err)
	}
}

func TestSSHConnCloseUnblocksRead(t *testing.T) {
	d := testDialer(t, `exec sleep 60`, buildBox)
	conn, err := d.DialContext(context.Background(), "tcp", "x")
	if err != nil {
		t.Fatal(err)
	}
	errc := make(chan error, 1)
	go func() {
		_, err := conn.Read(make([]byte, 1))
		errc <- err
	}()
	time.Sleep(50 * time.Millisecond)
	_ = conn.Close()
	select {
	case err := <-errc:
		if !errors.Is(err, net.ErrClosed) {
			t.Errorf("Read = %v, want net.ErrClosed", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Read still blocked after Close")
	}
}

// A ControlPersist master is a backgrounded ssh that inherits stderr: Wait
// would block until it exits, so Close must be bounded by the WaitDelay.
func TestSSHConnCloseWithBackgroundChildHoldingStderr(t *testing.T) {
	bgPID := filepath.Join(t.TempDir(), "bgpid")
	t.Setenv("FAKE_SSH_BGPID", bgPID)
	d := testDialer(t, `
sleep 30 </dev/null >/dev/null &
echo $! > "$FAKE_SSH_BGPID"
exit 0`, buildBox)
	t.Cleanup(func() {
		if b, err := os.ReadFile(bgPID); err == nil {
			if pid, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil {
				_ = syscall.Kill(pid, syscall.SIGKILL)
			}
		}
	})
	conn, err := d.DialContext(context.Background(), "tcp", "x")
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(start); took > 2*time.Second {
		t.Errorf("Close took %v, want about the %v WaitDelay", took, d.waitDelay)
	}
}

func goroutinesSettle(t *testing.T, base int) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for runtime.NumGoroutine() > base {
		if time.Now().After(deadline) {
			buf := make([]byte, 1<<16)
			t.Fatalf("goroutines: %d, started with %d\n%s", runtime.NumGoroutine(), base, buf[:runtime.Stack(buf, true)])
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestSSHDialerNoGoroutineLeak(t *testing.T) {
	d := testDialer(t, `exec cat`, buildBox)
	base := runtime.NumGoroutine()
	for range 5 {
		conn, err := d.DialContext(context.Background(), "tcp", "x")
		if err != nil {
			t.Fatal(err)
		}
		_, _ = conn.Write([]byte("x"))
		_, _ = conn.Read(make([]byte, 1))
		_ = conn.Close()
	}
	// And connections that failed early.
	bad := testDialer(t, `echo nope >&2; exit 255`, buildBox)
	for range 5 {
		conn, err := bad.DialContext(context.Background(), "tcp", "x")
		if err != nil {
			t.Fatal(err)
		}
		_, _ = conn.Read(make([]byte, 1))
		_ = conn.Close()
	}
	goroutinesSettle(t, base)
}

func TestSSHDialerCloseReapsEveryConnection(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("FAKE_SSH_PIDS", dir)
	d := testDialer(t, `echo $$ > "$FAKE_SSH_PIDS/$$"; exec cat`, buildBox)

	var conns []net.Conn
	for range 4 {
		c, err := d.DialContext(context.Background(), "tcp", "x")
		if err != nil {
			t.Fatal(err)
		}
		conns = append(conns, c)
	}
	// A reader in flight on one of them.
	errc := make(chan error, 1)
	go func() { _, err := conns[0].Read(make([]byte, 1)); errc <- err }()
	if n := d.liveConns(); n != 4 {
		t.Fatalf("liveConns = %d, want 4", n)
	}
	// One closed by the transport on its own is unregistered.
	_ = conns[3].Close()
	if n := d.liveConns(); n != 3 {
		t.Fatalf("liveConns = %d after one Close, want 3", n)
	}

	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	if n := d.liveConns(); n != 0 {
		t.Errorf("liveConns = %d after Close", n)
	}
	select {
	case err := <-errc:
		if err == nil {
			t.Error("in-flight Read returned nil error after Close")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("in-flight Read not released by Close")
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 4 {
		t.Fatalf("%d pid files, want 4", len(entries))
	}
	for _, e := range entries {
		pid, _ := strconv.Atoi(e.Name())
		requireGone(t, pid)
	}

	// A dial after Close is refused and starts nothing.
	if _, err := d.DialContext(context.Background(), "tcp", "x"); !errors.Is(err, errSSHDialerClosed) {
		t.Errorf("dial after Close = %v, want errSSHDialerClosed", err)
	}
	if after, _ := os.ReadDir(dir); len(after) != 4 {
		t.Errorf("a dial after Close started a process (%d pid files)", len(after))
	}
}

// A dial that finishes after the dialer was closed must not leave a process.
func TestSSHDialerDialRacingClose(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("FAKE_SSH_PIDS", dir)
	d := testDialer(t, `echo $$ > "$FAKE_SSH_PIDS/$$"; exec cat`, buildBox)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for range 20 {
			if c, err := d.DialContext(context.Background(), "tcp", "x"); err == nil {
				_ = c.Close()
			}
		}
	}()
	time.Sleep(20 * time.Millisecond)
	_ = d.Close()
	<-done
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		pid, _ := strconv.Atoi(e.Name())
		requireGone(t, pid)
	}
	if n := d.liveConns(); n != 0 {
		t.Errorf("liveConns = %d", n)
	}
}

// ssh enforces ServerAliveInterval and ServerAliveCountMax itself: the
// fake does the same, so the test shows the options reach it and that a
// silent peer ends the stream within a bounded time.
func TestSSHDialerSilentPeerEndsStream(t *testing.T) {
	d := testDialer(t, `
for a in "$@"; do
  case "$a" in
    ServerAliveInterval=*) interval=${a#*=} ;;
    ServerAliveCountMax=*) count=${a#*=} ;;
  esac
done
sleep $((interval * count))
echo 'Timeout, server not responding.' >&2
exit 255`, buildBox)
	d.aliveInterval, d.aliveCountMax = 1, 1

	conn, err := d.DialContext(context.Background(), "tcp", "x")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	start := time.Now()
	_, err = conn.Read(make([]byte, 1))
	if err == nil {
		t.Fatal("Read of a dead connection succeeded")
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("stream ended after %v, want about 1s", took)
	}
}

func TestSSHDialerReadDeadline(t *testing.T) {
	d := testDialer(t, `exec sleep 60`, buildBox)
	conn, err := d.DialContext(context.Background(), "tcp", "x")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	_ = conn.SetReadDeadline(time.Now().Add(50 * time.Millisecond))
	_, err = conn.Read(make([]byte, 1))
	var ne net.Error
	if !errors.As(err, &ne) || !ne.Timeout() {
		t.Errorf("Read = %v, want a timeout", err)
	}
}

func TestTailBufferKeepsTheEnd(t *testing.T) {
	b := &tailBuffer{max: 10}
	_, _ = b.Write([]byte("0123456789"))
	_, _ = b.Write([]byte("abc\n"))
	if got := b.String(); got != "456789abc" {
		t.Errorf("tail = %q", got)
	}
	_, _ = b.Write([]byte(strings.Repeat("x", 100)))
	if got := b.String(); got != "xxxxxxxxxx" {
		t.Errorf("tail = %q", got)
	}
}

func TestSSHEnvironDisablesAskpass(t *testing.T) {
	env := sshEnviron([]string{"A=1", "DISPLAY=:0", "SSH_ASKPASS_REQUIRE=force", "B=2"})
	want := []string{"A=1", "B=2", "SSH_ASKPASS_REQUIRE=never", "DISPLAY="}
	if strings.Join(env, "\x00") != strings.Join(want, "\x00") {
		t.Errorf("env = %q, want %q", env, want)
	}
}

// With a ControlPersist master holding stderr, Wait returns only about
// waitDelay after the exit; the exit status must still be reported.
func TestSSHConnExitStatusWithBackgroundMaster(t *testing.T) {
	bgPID := filepath.Join(t.TempDir(), "bgpid")
	t.Setenv("FAKE_SSH_BGPID", bgPID)
	d := testDialer(t, `
sleep 30 </dev/null >/dev/null &
echo $! > "$FAKE_SSH_BGPID"
exit 127`, buildBox)
	t.Cleanup(func() {
		if b, err := os.ReadFile(bgPID); err == nil {
			if pid, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil {
				_ = syscall.Kill(pid, syscall.SIGKILL)
			}
		}
	})
	conn, err := d.DialContext(context.Background(), "tcp", "x")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	_, err = conn.Read(make([]byte, 1))
	var se *SSHError
	if !errors.As(err, &se) || se.ExitCode != 127 || se.Kind != SSHFailureRemoteDocker {
		t.Fatalf("error = %v, want exit 127 / remote docker missing", err)
	}
}

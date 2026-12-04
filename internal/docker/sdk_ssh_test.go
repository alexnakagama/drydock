//go:build unix

package docker

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alexnakagama/drydock/internal/docker/dockerctx"
)

// fakeEngineSSH is a fake ssh that answers every HTTP request with an empty
// 200 response carrying the headers of a ping, as a remote engine would.
const fakeEngineSSH = `
echo $$ > "$FAKE_SSH_PIDS/$$"
cr=$(printf '\r')
while :; do
  got=
  while IFS= read -r line; do
    got=1
    [ "$line" = "$cr" ] && break
  done
  [ -z "$got" ] && exit 0
  printf 'HTTP/1.1 200 OK\r\nApi-Version: 1.45\r\nOstype: linux\r\nContent-Length: 0\r\n\r\n'
done`

// useFakeSSH points the service at a fake ssh script and returns the
// directory where each started process records its pid.
func useFakeSSH(t *testing.T, script string) (pidDir string) {
	t.Helper()
	old := sshProgram
	sshProgram = fakeSSH(t, script)
	t.Cleanup(func() { sshProgram = old })
	pidDir = t.TempDir()
	t.Setenv("FAKE_SSH_PIDS", pidDir)
	return pidDir
}

func sshEndpoint(t *testing.T, raw string) dockerctx.Endpoint {
	t.Helper()
	target, err := dockerctx.ParseSSHEndpoint(raw)
	if err != nil {
		t.Fatal(err)
	}
	return dockerctx.Endpoint{Context: "remote", SSH: target}
}

func startedPIDs(t *testing.T, dir string) []int {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var pids []int
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			t.Fatal(err)
		}
		pids = append(pids, pid)
	}
	return pids
}

func TestSSHServicePingThroughSSH(t *testing.T) {
	useFakeSSH(t, fakeEngineSSH)
	svc := newTestService(t, sshEndpoint(t, "ssh://me@build-box:2222"))

	res, err := svc.Ping(context.Background())
	if err != nil {
		t.Fatalf("Ping: %v", err)
	}
	if res.APIVersion != "1.45" || res.OSType != "linux" {
		t.Errorf("Ping = %+v", res)
	}
	if got, want := svc.Host(), "ssh://me@build-box:2222"; got != want {
		t.Errorf("Host() = %q, want %q", got, want)
	}
	if svc.Endpoint().SSH.Host != "build-box" {
		t.Errorf("Endpoint().SSH = %+v", svc.Endpoint().SSH)
	}
}

func TestSSHServiceDefaultContextWithSSHDockerHost(t *testing.T) {
	useFakeSSH(t, fakeEngineSSH)
	// DOCKER_HOST is already parsed into ep.SSH by Resolve; the client must
	// not read the environment (a stray TLS setting would break it).
	setStrayDockerEnv(t)
	ep := dockerctx.DefaultEndpoint()
	ep.SSH = dockerctx.SSHTarget{User: "me", Host: "build-box"}
	svc := newTestService(t, ep)
	if _, err := svc.Ping(context.Background()); err != nil {
		t.Fatalf("Ping: %v", err)
	}
	if got := svc.Host(); got != "ssh://me@build-box" {
		t.Errorf("Host() = %q", got)
	}
}

func TestSSHServiceIgnoresTLSSettings(t *testing.T) {
	useFakeSSH(t, fakeEngineSSH)
	ep := sshEndpoint(t, "ssh://me@build-box")
	ep.TLS, ep.CertDir, ep.SkipTLSVerify = true, filepath.Join(t.TempDir(), "missing"), true
	svc := newTestService(t, ep)
	if _, err := svc.Ping(context.Background()); err != nil {
		t.Fatalf("Ping with TLS settings on an ssh endpoint: %v", err)
	}
}

func TestSSHServiceNonSSHEndpointUnchanged(t *testing.T) {
	setStrayDockerEnv(t)
	svc := newTestService(t, dockerctx.Endpoint{Context: "local", Host: "unix:///run/some.sock"})
	if svc.ssh != nil {
		t.Error("a unix endpoint got an ssh dialer")
	}
	if got := svc.Host(); got != "unix:///run/some.sock" {
		t.Errorf("Host() = %q", got)
	}
}

// The placeholder host must not be sent through HTTP_PROXY: the request has
// to reach ssh.
func TestSSHServiceIgnoresHTTPProxy(t *testing.T) {
	var proxied atomic.Int32
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			proxied.Add(1)
			_ = c.Close()
		}
	}()
	proxy := "http://" + ln.Addr().String()
	for _, k := range []string{"HTTP_PROXY", "HTTPS_PROXY", "http_proxy", "https_proxy", "ALL_PROXY"} {
		t.Setenv(k, proxy)
	}
	t.Setenv("NO_PROXY", "")
	t.Setenv("no_proxy", "")

	useFakeSSH(t, fakeEngineSSH)
	svc := newTestService(t, sshEndpoint(t, "ssh://build-box"))
	if _, err := svc.Ping(context.Background()); err != nil {
		t.Fatalf("Ping with proxy variables set: %v", err)
	}
	if n := proxied.Load(); n != 0 {
		t.Errorf("%d connection(s) went to the proxy", n)
	}
}

func TestSSHServiceErrorSurvivesSDK(t *testing.T) {
	useFakeSSH(t, `echo 'me@build-box: Permission denied (publickey).' >&2; exit 255`)
	svc := newTestService(t, sshEndpoint(t, "ssh://me@build-box"))

	_, err := svc.Ping(context.Background())
	var se *SSHError
	if !errors.As(err, &se) {
		t.Fatalf("Ping error = %v (%T), want it to carry an *SSHError", err, err)
	}
	if se.Kind != SSHFailureAuth || se.ExitCode != 255 {
		t.Errorf("SSHError = %+v", se)
	}
}

func TestSSHServiceMissingSSHProgram(t *testing.T) {
	old := sshProgram
	sshProgram = filepath.Join(t.TempDir(), "no-ssh")
	t.Cleanup(func() { sshProgram = old })
	svc := newTestService(t, sshEndpoint(t, "ssh://me@build-box"))

	_, err := svc.Ping(context.Background())
	var se *SSHError
	if !errors.As(err, &se) || se.Kind != SSHFailureNotFound {
		t.Fatalf("Ping error = %v, want an ssh-not-found *SSHError", err)
	}
}

// Closing the service ends every ssh process: normally, after a request
// was cancelled, and with a stream still in flight.
func TestSSHServiceCloseLeavesNoProcesses(t *testing.T) {
	pidDir := useFakeSSH(t, fakeEngineSSH)
	svc, err := NewSDKService("drydock-test", sshEndpoint(t, "ssh://me@build-box"))
	if err != nil {
		t.Fatal(err)
	}

	// A normal request, its connection kept idle by the transport.
	if _, err := svc.Ping(context.Background()); err != nil {
		t.Fatal(err)
	}
	// A cancelled request.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, _ = svc.Ping(ctx)
	// Requests racing their own cancellation.
	for range 10 {
		ctx, cancel := context.WithTimeout(context.Background(), time.Duration(1+len(pidDir)%3)*time.Millisecond)
		_, _ = svc.ContainerList(ctx, ContainerListOptions{})
		cancel()
	}
	// A stream in flight: the fake never answers /events.
	evCtx, evCancel := context.WithCancel(context.Background())
	defer evCancel()
	_ = svc.Events(evCtx)
	time.Sleep(100 * time.Millisecond)

	if err := svc.Close(); err != nil {
		t.Fatal(err)
	}
	if n := svc.ssh.liveConns(); n != 0 {
		t.Errorf("%d live ssh connections after Close", n)
	}
	pids := startedPIDs(t, pidDir)
	if len(pids) == 0 {
		t.Fatal("no ssh process was started")
	}
	for _, pid := range pids {
		requireGone(t, pid)
	}
	// Nothing can be started once the service is closed.
	if _, err := svc.Ping(context.Background()); err == nil {
		t.Error("Ping after Close succeeded")
	}
	if left := len(startedPIDs(t, pidDir)); left != len(pids) {
		t.Errorf("a request after Close started %d new ssh process(es)", left-len(pids))
	}
}

// A lost connection is retried on a fresh process.
func TestSSHServiceRecoversAfterDeadConnection(t *testing.T) {
	pidDir := useFakeSSH(t, `
echo $$ > "$FAKE_SSH_PIDS/$$"
cr=$(printf '\r')
n=0
for f in "$FAKE_SSH_PIDS"/*; do n=$((n+1)); done
# the first process answers one request and dies; later ones keep serving
while IFS= read -r line; do [ "$line" = "$cr" ] && break; done
printf 'HTTP/1.1 200 OK\r\nApi-Version: 1.45\r\nOstype: linux\r\nContent-Length: 0\r\nConnection: keep-alive\r\n\r\n'
if [ "$n" -le 1 ]; then exit 255; fi
exec cat >/dev/null`)
	svc := newTestService(t, sshEndpoint(t, "ssh://me@build-box"))

	if _, err := svc.Ping(context.Background()); err != nil {
		t.Fatalf("first Ping: %v", err)
	}
	// The first process is gone; wait until it has been reaped.
	first := startedPIDs(t, pidDir)
	if len(first) != 1 {
		t.Fatalf("started %d processes, want 1", len(first))
	}
	requireGone(t, first[0])

	// The transport may still hold the dead connection, so allow it one
	// failed attempt before the retry succeeds, as the store's does.
	var err error
	for range 3 {
		if _, err = svc.Ping(context.Background()); err == nil {
			break
		}
	}
	if err != nil {
		t.Fatalf("Ping after the connection died: %v", err)
	}
	if got := len(startedPIDs(t, pidDir)); got < 2 {
		t.Errorf("%d ssh process(es) started in total, want a new one for the retry", got)
	}
}

func TestSSHServiceErrorsNeverShowPlaceholder(t *testing.T) {
	useFakeSSH(t, `echo 'Connection refused' >&2; exit 255`)
	svc := newTestService(t, sshEndpoint(t, "ssh://me@build-box"))
	_, err := svc.Ping(context.Background())
	if err == nil {
		t.Fatal("Ping succeeded")
	}
	var se *SSHError
	if !errors.As(err, &se) {
		t.Fatalf("no *SSHError in %v", err)
	}
	// What is shown to the user is the *SSHError's text (see the
	// classification of connect errors), never the SDK's.
	for _, bad := range []string{"docker.example.com", "placeholder", "me@"} {
		if strings.Contains(se.Error(), bad) {
			t.Errorf("SSHError text %q contains %q", se.Error(), bad)
		}
	}
}

// The SDK replaces an error whose text has "connection refused" or "dial
// unix" with its own message that names the placeholder host. The cause
// must still reach the caller of Ping.
func TestSSHServicePingKeepsCauseWhenSDKRewritesError(t *testing.T) {
	useFakeSSH(t, `echo 'error during connect: dial unix /var/run/docker.sock: connect: connection refused' >&2; exit 1`)
	svc := newTestService(t, sshEndpoint(t, "ssh://me@build-box"))
	_, err := svc.Ping(context.Background())
	var se *SSHError
	if !errors.As(err, &se) {
		t.Fatalf("Ping error = %v, want an *SSHError", err)
	}
	if !strings.Contains(se.Stderr, "connection refused") || se.ExitCode != 1 {
		t.Errorf("SSHError = %+v", se)
	}
	if strings.Contains(err.Error(), "placeholder") {
		t.Errorf("error names the placeholder host: %v", err)
	}
}

func TestSSHServicePingCancelledKeepsContextError(t *testing.T) {
	useFakeSSH(t, `exec sleep 60`)
	svc := newTestService(t, sshEndpoint(t, "ssh://me@build-box"))
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	_, err := svc.Ping(ctx)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Ping error = %v, want context.DeadlineExceeded", err)
	}
}

// The whole path, from a real SDK service and a fake ssh to the message
// printed at startup: whatever the SDK does with the error, the output names
// the real endpoint (without its user) and never the client's placeholder.
func TestSSHServiceConnectErrorMessageNeverShowsPlaceholder(t *testing.T) {
	cases := []struct {
		name, script, want string
	}{
		{"auth", `echo 'me@build-box: Permission denied (publickey).' >&2; exit 255`, "authentication"},
		{"host key", `echo 'Host key verification failed.' >&2; exit 255`, "host key"},
		{"refused", `echo 'ssh: connect to host build-box port 22: Connection refused' >&2; exit 255`, "cannot reach the host"},
		{"remote docker", `echo 'bash: docker: command not found' >&2; exit 127`, "dial-stdio"},
		{"sdk rewritten", `echo 'dial unix /var/run/docker.sock: connect: connection refused' >&2; exit 1`, "exit status 1"},
		{"escapes", "printf 'Permission denied \\033[2J\\033]0;x\\007\\n' >&2; exit 255", "authentication"},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			useFakeSSH(t, tt.script)
			ep := sshEndpoint(t, "ssh://me@build-box:2222")
			svc := newTestService(t, ep)
			_, err := svc.Ping(context.Background())
			if err == nil {
				t.Fatal("Ping succeeded")
			}
			msg := ConnectErrorMessage(ep, svc.Host(), err, 30*time.Second)
			if !strings.Contains(msg, tt.want) || !strings.Contains(msg, "ssh://build-box:2222") {
				t.Errorf("message = %q, want %q and the endpoint", msg, tt.want)
			}
			for _, bad := range []string{"docker.example.com", "placeholder", "ssh://me@", "docker group"} {
				if strings.Contains(msg, bad) {
					t.Errorf("message contains %q: %q", bad, msg)
				}
			}
			if strings.ContainsAny(msg, "\x1b\a") {
				t.Errorf("message has control characters: %q", msg)
			}
		})
	}
}

// A ping that runs out of time carries what ssh had printed by then.
func TestSSHServicePingTimeoutCarriesSSHStderr(t *testing.T) {
	useFakeSSH(t, `echo "Warning: Permanently added 'build-box' to the list of known hosts." >&2; exec sleep 60`)
	ep := sshEndpoint(t, "ssh://me@build-box")
	svc := newTestService(t, ep)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, err := svc.Ping(ctx)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Ping error = %v, want context.DeadlineExceeded", err)
	}
	var se *SSHError
	if !errors.As(err, &se) || se.Kind != SSHFailureTimeout {
		t.Fatalf("Ping error = %v (%T), want a timeout *SSHError", err, err)
	}
	if !strings.Contains(se.Stderr, "Permanently added") {
		t.Errorf("stderr = %q, want what ssh printed", se.Stderr)
	}
	msg := ConnectErrorMessage(ep, svc.Host(), err, 30*time.Second)
	if !strings.Contains(msg, "did not respond within 30s") || !strings.Contains(msg, "Permanently added") {
		t.Errorf("message = %q", msg)
	}
}

// A cancellation (the user interrupting) is not turned into a timeout.
func TestSSHServicePingCancelIsNotATimeout(t *testing.T) {
	useFakeSSH(t, `exec sleep 60`)
	svc := newTestService(t, sshEndpoint(t, "ssh://me@build-box"))
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(100*time.Millisecond, cancel)
	_, err := svc.Ping(ctx)
	var se *SSHError
	if errors.As(err, &se) {
		t.Errorf("Ping error = %v, want no *SSHError for a cancellation", err)
	}
	if !errors.Is(err, context.Canceled) {
		t.Errorf("Ping error = %v, want context.Canceled", err)
	}
}

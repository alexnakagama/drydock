package docker

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/alexnakagama/drydock/internal/docker/dockerctx"
)

// sshOpenSSHCases are ssh failures as OpenSSH words them, with the kind and
// the text each must produce.
var sshOpenSSHCases = []struct {
	name     string
	exit     int
	stderr   string
	kind     SSHErrorKind
	failure  ConnectFailure
	contains string
}{
	{"auth", 255, "me@build-box: Permission denied (publickey,password).", SSHFailureAuth, FailureSSHAuth, "authentication"},
	{"host key", 255, "Host key verification failed.", SSHFailureHostKey, FailureSSHHostKey, "host key"},
	{"host key changed", 255, "@@@ WARNING: REMOTE HOST IDENTIFICATION HAS CHANGED! @@@", SSHFailureHostKey, FailureSSHHostKey, "known_hosts"},
	{"docker 127", 127, "", SSHFailureRemoteDocker, FailureSSHRemoteDocker, "docker system dial-stdio"},
	{"docker not found", 255, "bash: docker: command not found", SSHFailureRemoteDocker, FailureSSHRemoteDocker, "18.09"},
	{"sh docker not found", 1, "sh: 1: docker: not found", SSHFailureRemoteDocker, FailureSSHRemoteDocker, "18.09"},
	{"old docker", 1, "docker: 'dial-stdio' is not a docker command.", SSHFailureRemoteDocker, FailureSSHRemoteDocker, "18.09"},
	{"resolve", 255, "ssh: Could not resolve hostname build-box: Name or service not known", SSHFailureUnreachable, FailureSSHUnreachable, "Could not resolve hostname"},
	{"refused", 255, "ssh: connect to host build-box port 22: Connection refused", SSHFailureUnreachable, FailureSSHUnreachable, "Connection refused"},
	{"no route", 255, "ssh: connect to host build-box port 22: No route to host", SSHFailureUnreachable, FailureSSHUnreachable, "No route to host"},
	{"timed out", 255, "ssh: connect to host build-box port 22: Connection timed out", SSHFailureUnreachable, FailureSSHUnreachable, "Connection timed out"},
	{"network", 255, "ssh: connect to host build-box port 22: Network is unreachable", SSHFailureUnreachable, FailureSSHUnreachable, "Network is unreachable"},
	// The remote docker's own lowercase wording must not be taken for ssh's.
	{"remote docker permission", 1, "permission denied while trying to connect to the Docker daemon socket", SSHFailureOther, FailureOther, "permission denied while"},
	{"remote docker refused", 1, "Cannot connect to the Docker daemon at unix:///var/run/docker.sock: connection refused", SSHFailureOther, FailureOther, "connection refused"},
	// Unknown wording degrades to the generic message, never a wrong specific one.
	{"unknown", 255, "kex_exchange_identification: read: Connection reset by peer", SSHFailureOther, FailureOther, "Connection reset by peer"},
	{"no stderr", 3, "", SSHFailureOther, FailureOther, "exit status 3"},
}

func TestClassifyConnectErrorSSH(t *testing.T) {
	t.Parallel()
	for _, tt := range sshOpenSSHCases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			se := &SSHError{Kind: classifySSHFailure(tt.exit, tt.stderr), ExitCode: tt.exit, Stderr: tt.stderr, Endpoint: "ssh://build-box"}
			if se.Kind != tt.kind {
				t.Fatalf("kind = %d, want %d", se.Kind, tt.kind)
			}
			// As the SDK delivers it: wrapped.
			err := fmt.Errorf("error during connect: %w", se)
			if got := ClassifyConnectError(err); got != tt.failure {
				t.Errorf("ClassifyConnectError = %d, want %d", got, tt.failure)
			}
		})
	}
	other := map[string]struct {
		kind SSHErrorKind
		want ConnectFailure
	}{
		"not found": {SSHFailureNotFound, FailureSSHNotFound},
		"timeout":   {SSHFailureTimeout, FailureTimeout},
	}
	for name, tt := range other {
		if got := ClassifyConnectError(&SSHError{Kind: tt.kind}); got != tt.want {
			t.Errorf("%s: ClassifyConnectError = %d, want %d", name, got, tt.want)
		}
	}
	// The SSHError wins over text matching of its own stderr.
	err := &SSHError{Kind: SSHFailureOther, Stderr: "permission denied", Endpoint: "ssh://h"}
	if got := ClassifyConnectError(err); got != FailureOther {
		t.Errorf("ssh stderr text was matched: got %d", got)
	}
}

func sshEP() dockerctx.Endpoint {
	return dockerctx.Endpoint{Context: "remote", SSH: dockerctx.SSHTarget{User: "me", Host: "build-box", Port: "2222"}}
}

func TestConnectErrorMessageSSH(t *testing.T) {
	t.Parallel()
	ep := sshEP()
	host := ep.SSH.String() // ssh://me@build-box:2222
	for _, tt := range sshOpenSSHCases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			se := &SSHError{Kind: classifySSHFailure(tt.exit, tt.stderr), ExitCode: tt.exit, Stderr: tt.stderr, Endpoint: "ssh://build-box:2222"}
			msg := ConnectErrorMessage(ep, host, fmt.Errorf("error during connect: %w", se), 30*time.Second)
			for _, want := range []string{`context "remote"`, "ssh://build-box:2222", tt.contains} {
				if !strings.Contains(msg, want) {
					t.Errorf("message %q does not contain %q", msg, want)
				}
			}
			if strings.Contains(msg, "me@build-box") && !strings.Contains(tt.stderr, "me@build-box") {
				t.Errorf("message shows the user: %q", msg)
			}
			for _, bad := range []string{"docker group", "local socket", "DOCKER_HOST", "docker.example.com", "placeholder", "may not be running"} {
				if strings.Contains(msg, bad) {
					t.Errorf("message %q contains %q", msg, bad)
				}
			}
		})
	}
}

func TestConnectErrorMessageSSHNotFound(t *testing.T) {
	t.Parallel()
	ep := sshEP()
	msg := ConnectErrorMessage(ep, ep.SSH.String(),
		&SSHError{Kind: SSHFailureNotFound, ExitCode: -1, Endpoint: "ssh://build-box:2222"}, time.Second)
	for _, want := range []string{"ssh program was not found", "required", "ssh://build-box:2222", "PATH"} {
		if !strings.Contains(msg, want) {
			t.Errorf("message %q does not contain %q", msg, want)
		}
	}
	if strings.Contains(msg, "me@") {
		t.Errorf("message shows the user: %q", msg)
	}
}

func TestConnectErrorMessageSSHTimeout(t *testing.T) {
	t.Parallel()
	ep := sshEP()
	host := ep.SSH.String()
	se := &SSHError{Kind: SSHFailureTimeout, ExitCode: -1, Stderr: "Warning: Permanently added 'build-box' to the list of known hosts.", Endpoint: "ssh://build-box:2222"}
	msg := ConnectErrorMessage(ep, host, se, 30*time.Second)
	for _, want := range []string{"ssh://build-box:2222", "did not respond within 30s", "Permanently added"} {
		if !strings.Contains(msg, want) {
			t.Errorf("message %q does not contain %q", msg, want)
		}
	}
	// Without anything from ssh the message is the plain timeout.
	msg = ConnectErrorMessage(ep, host, context.DeadlineExceeded, 30*time.Second)
	if strings.Contains(msg, "ssh reported") || !strings.Contains(msg, "did not respond within 30s") {
		t.Errorf("plain timeout message = %q", msg)
	}
}

func TestConnectErrorMessageSSHSanitizesAndBoundsStderr(t *testing.T) {
	t.Parallel()
	ep := sshEP()
	host := ep.SSH.String()
	evil := "\x1b[2J\x1b]0;pwned\x07\u009b31m\u202eWarning: x\r"
	for _, kind := range []SSHErrorKind{
		SSHFailureOther, SSHFailureAuth, SSHFailureHostKey, SSHFailureRemoteDocker, SSHFailureUnreachable, SSHFailureTimeout,
	} {
		se := &SSHError{Kind: kind, ExitCode: 255, Stderr: evil, Endpoint: "ssh://build-box:2222"}
		for _, err := range []error{se, fmt.Errorf("error during connect: %w", se)} {
			msg := ConnectErrorMessage(ep, host, err, time.Second)
			if strings.ContainsAny(msg, "\x1b\a\u009b\u202e\r") {
				t.Errorf("kind %d: message is not sanitized: %q", kind, msg)
			}
			if !strings.Contains(msg, "Warning: x") {
				t.Errorf("kind %d: message lost the ssh text: %q", kind, msg)
			}
		}
	}

	// Only the tail of a long stderr is quoted, cut at a character boundary.
	long := strings.Repeat("é", 4000) + "THE-END"
	se := &SSHError{Kind: SSHFailureAuth, ExitCode: 255, Stderr: "Permission denied " + long, Endpoint: "ssh://build-box:2222"}
	msg := ConnectErrorMessage(ep, host, se, time.Second)
	if len(msg) > 2*sshMessageTail || !strings.Contains(msg, "THE-END") {
		t.Errorf("stderr not bounded to its tail: %d bytes", len(msg))
	}
	if !strings.Contains(strings.ToValidUTF8(msg, ""), "é") || strings.Contains(msg, "�") {
		t.Errorf("tail cut inside a character: %q", msg[:80])
	}
}

func TestConnectErrorMessageSSHRedactsCredentialsInStderr(t *testing.T) {
	t.Parallel()
	ep := dockerctx.Endpoint{Context: "remote", SSH: dockerctx.SSHTarget{User: "me", Host: "build-box"}}
	se := &SSHError{Kind: SSHFailureOther, ExitCode: 1, Stderr: "bad thing at ssh://me@build-box", Endpoint: "ssh://build-box"}
	msg := ConnectErrorMessage(ep, ep.SSH.String(), se, time.Second)
	if strings.Contains(msg, "me@") {
		t.Errorf("message shows the user: %q", msg)
	}
}

// Non-ssh errors keep their existing classification and advice.
func TestClassifyConnectErrorNonSSHUnchanged(t *testing.T) {
	t.Parallel()
	if got := ClassifyConnectError(fmt.Errorf("x: %w", syscall.EACCES)); got != FailurePermission {
		t.Errorf("EACCES = %d", got)
	}
	if got := ClassifyConnectError(errors.New("boom")); got != FailureOther {
		t.Errorf("other = %d", got)
	}
}

func TestConnectErrorMessageSSHRedactsRawUser(t *testing.T) {
	t.Parallel()
	ep := dockerctx.Endpoint{SSH: dockerctx.SSHTarget{User: `dom\alice`, Host: "build-box"}}
	se := &SSHError{Kind: SSHFailureAuth, ExitCode: 255, Stderr: `dom\alice@build-box: Permission denied (publickey).`, Endpoint: "ssh://build-box"}
	msg := ConnectErrorMessage(ep, ep.SSH.String(), se, time.Second)
	if strings.Contains(msg, "alice") {
		t.Errorf("message shows the user: %q", msg)
	}
	if !strings.Contains(msg, "build-box: Permission denied") {
		t.Errorf("message lost the ssh text: %q", msg)
	}
}

func TestClassifySSHFailureIgnoresRemoteOutput(t *testing.T) {
	cases := []struct {
		name   string
		exit   int
		stderr string
		want   SSHErrorKind
	}{
		{"remote permission denied", 126, "bash: /usr/bin/docker: Permission denied", SSHFailureOther},
		{"remote connection refused", 1, "dial tcp: Connection refused", SSHFailureOther},
		{"ssh auth", 255, "me@h: Permission denied (publickey).", SSHFailureAuth},
		{"ssh unreachable", 255, "ssh: connect to host h port 22: Connection refused", SSHFailureUnreachable},
		{"no normal exit", -1, "Permission denied (publickey)", SSHFailureAuth},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := classifySSHFailure(c.exit, c.stderr); got != c.want {
				t.Errorf("classifySSHFailure(%d, %q) = %v, want %v", c.exit, c.stderr, got, c.want)
			}
		})
	}
}

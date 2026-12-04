package docker

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"

	cerrdefs "github.com/containerd/errdefs"

	"github.com/alexnakagama/drydock/internal/docker/dockerctx"
)

// IsNotFound reports whether err means the requested object does not exist.
func IsNotFound(err error) bool { return cerrdefs.IsNotFound(err) }

// IsConflict reports whether err means the engine refused the operation
// because of the object's state (for example, removing an in-use volume).
func IsConflict(err error) bool { return cerrdefs.IsConflict(err) }

// IsInvalidArgument reports whether err means a request was malformed, for
// example an identifier rejected by validation.
func IsInvalidArgument(err error) bool { return cerrdefs.IsInvalidArgument(err) }

// IsRemovedOrRemoving reports whether err, returned by ContainerRemove,
// means that the container is already gone or that the engine is already
// removing it. The engine removes a container created with AutoRemove by
// itself when its start fails, so a caller cleaning up after such a start
// can count both as success. The engine reports a removal in progress as a
// conflict (older engines: a bad request) whose text is the only marker.
func IsRemovedOrRemoving(err error) bool {
	if err == nil {
		return false
	}
	if IsNotFound(err) {
		return true
	}
	msg := err.Error()
	return strings.Contains(msg, "removal of container") && strings.Contains(msg, "already in progress")
}

// ConnectFailure classifies why the engine could not be reached.
type ConnectFailure int

const (
	// FailureOther is any failure not covered by a more specific kind.
	FailureOther ConnectFailure = iota
	// FailureNotRunning means nothing is listening on the endpoint: the
	// connection was refused or the socket does not exist.
	FailureNotRunning
	// FailurePermission means the user may not access the endpoint.
	FailurePermission
	// FailureTimeout means the engine did not answer in time.
	FailureTimeout
	// FailureSSHNotFound means the ssh program is not installed.
	FailureSSHNotFound
	// FailureSSHAuth means the ssh host refused our authentication.
	FailureSSHAuth
	// FailureSSHHostKey means the ssh host key is unknown or has changed.
	FailureSSHHostKey
	// FailureSSHRemoteDocker means `docker system dial-stdio` could not run
	// on the ssh host.
	FailureSSHRemoteDocker
	// FailureSSHUnreachable means the ssh host could not be resolved or
	// reached.
	FailureSSHUnreachable
)

// ClassifyConnectError classifies an error returned by Ping.
//
// The SDK does not always wrap the underlying syscall error (a refused
// connection and a permission error are both reported with a fresh message),
// so matching on the wrapped error is complemented by matching the SDK's
// message text.
//
// An *SSHError is classified first and by its own kind: its stderr is ssh's
// or the remote docker's output, so text matching on it would suggest local
// remedies (the docker group, a local socket) that do not apply.
func ClassifyConnectError(err error) ConnectFailure {
	if err == nil {
		return FailureOther
	}
	var se *SSHError
	if errors.As(err, &se) {
		switch se.Kind {
		case SSHFailureNotFound:
			return FailureSSHNotFound
		case SSHFailureAuth:
			return FailureSSHAuth
		case SSHFailureHostKey:
			return FailureSSHHostKey
		case SSHFailureRemoteDocker:
			return FailureSSHRemoteDocker
		case SSHFailureUnreachable:
			return FailureSSHUnreachable
		case SSHFailureTimeout:
			return FailureTimeout
		default:
			return FailureOther
		}
	}
	msg := strings.ToLower(err.Error())
	switch {
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, os.ErrDeadlineExceeded):
		return FailureTimeout
	case errors.Is(err, os.ErrPermission), errors.Is(err, syscall.EACCES), errors.Is(err, syscall.EPERM),
		strings.Contains(msg, "permission denied"):
		return FailurePermission
	case errors.Is(err, syscall.ECONNREFUSED), errors.Is(err, os.ErrNotExist), errors.Is(err, syscall.ENOENT),
		strings.Contains(msg, "connection refused"),
		strings.Contains(msg, "no such file or directory"),
		strings.Contains(msg, "cannot connect to the docker daemon"):
		return FailureNotRunning
	default:
		return FailureOther
	}
}

// ConnectErrorMessage builds the human-readable message printed when the
// engine at host cannot be reached at startup. ep is the resolved context,
// named in the message unless it is the default one, and timeout is the ping
// timeout that was used. The result is safe to print to a terminal.
func ConnectErrorMessage(ep dockerctx.Endpoint, host string, err error, timeout time.Duration) string {
	where := "at " + RedactHost(host)
	if !ep.IsDefault() {
		where = fmt.Sprintf("for context %s (%s)", quoteName(ep.Context), RedactHost(host))
	}
	// SDK errors embed the endpoint verbatim, so credentials in it must be
	// scrubbed from the error text too.
	errText := ""
	if err != nil {
		errText = redactCredentials(err.Error(), host)
	}
	var se *SSHError
	errors.As(err, &se)
	// What ssh reported, if anything. It is raw process output, bounded
	// and sanitized with the rest of the message.
	tail, detail := "", ""
	if se != nil {
		tail = lastBytes(strings.TrimSpace(redactSSHUser(redactCredentials(se.Stderr, host), ep.SSH.User)), sshMessageTail)
		if tail != "" {
			detail = " (ssh said: " + tail + ")"
		}
	}
	var msg string
	switch ClassifyConnectError(err) {
	case FailureSSHNotFound:
		msg = fmt.Sprintf("the ssh program was not found: it is required to reach the Docker engine %s; "+
			"install an OpenSSH client and make sure it is on your PATH", where)
	case FailureSSHAuth:
		msg = fmt.Sprintf("ssh authentication to the Docker engine %s failed%s; load your key into ssh-agent, "+
			"or check that ssh to the host works without any prompt (drydock runs ssh non-interactively)", where, detail)
	case FailureSSHHostKey:
		msg = fmt.Sprintf("the ssh host key of the Docker engine %s could not be verified%s; run ssh to the host "+
			"once to check and accept its key, or fix known_hosts if the key changed", where, detail)
	case FailureSSHRemoteDocker:
		msg = fmt.Sprintf("\"docker system dial-stdio\" could not run on the remote host of the Docker engine %s%s; "+
			"the host needs a docker CLI of version 18.09 or newer on the PATH of non-interactive ssh sessions", where, detail)
	case FailureSSHUnreachable:
		msg = fmt.Sprintf("cannot reach the host of the Docker engine %s%s; check the host name, the port and "+
			"your network", where, detail)
	case FailureTimeout:
		msg = fmt.Sprintf("the Docker engine %s did not respond within %s", where, timeout)
		if tail != "" {
			msg += "; ssh reported: " + tail
		}
	case FailureNotRunning:
		msg = fmt.Sprintf("cannot connect to the Docker engine %s: the engine may not be running (%s)", where, errText)
	case FailurePermission:
		msg = fmt.Sprintf("permission denied for the Docker engine %s: your user cannot access it; "+
			"add your user to the docker group, or point DOCKER_HOST or a Docker context "+
			"at a socket you can access (%s)", where, errText)
	default:
		if se != nil {
			// Not the raw SSHError text: it carries unredacted, unbounded stderr.
			status := ""
			if se.ExitCode >= 0 {
				status = fmt.Sprintf(" (exit status %d)", se.ExitCode)
			}
			msg = fmt.Sprintf("cannot connect to the Docker engine %s: ssh failed%s%s", where, status, detail)
		} else {
			msg = fmt.Sprintf("cannot connect to the Docker engine %s: %s", where, errText)
		}
	}
	return SanitizeText(msg)
}

// sshMessageTail is how much of ssh's stderr a message quotes.
const sshMessageTail = 1024

// lastBytes returns the last n bytes of s, cut at a character boundary.
func lastBytes(s string, n int) string {
	if len(s) <= n {
		return s
	}
	s = s[len(s)-n:]
	for len(s) > 0 && !utf8.RuneStart(s[0]) {
		s = s[1:]
	}
	return "..." + s
}

// ContextErrorMessage builds the human-readable message printed when the
// active Docker context cannot be resolved (an error from dockerctx.Resolve):
// an unknown context, an unreadable or malformed file, or a malformed ssh://
// endpoint (never echoed, since it may carry a password). Context names and
// paths come from files and the environment, so the result is sanitized and
// safe to print to a terminal.
func ContextErrorMessage(err error) string {
	if err == nil {
		return ""
	}
	name := ""
	var ce *dockerctx.ContextError
	if errors.As(err, &ce) {
		name = quoteName(ce.Name)
	}
	var fe *dockerctx.FileError
	var se *dockerctx.SSHEndpointError
	var msg string
	switch {
	case errors.Is(err, dockerctx.ErrNotFound):
		msg = fmt.Sprintf("Docker context %s was not found; run \"docker context ls\" to list the available contexts", name)
	case errors.As(err, &se) && name != "":
		msg = fmt.Sprintf("context %s has an invalid ssh endpoint: %s", name, se.Reason)
	case errors.As(err, &se):
		msg = "DOCKER_HOST is an invalid ssh endpoint: " + se.Reason
	case errors.As(err, &fe) && name != "":
		msg = fmt.Sprintf("cannot read Docker context %s: %s: %s", name, fe.Path, fileErrorReason(fe))
	case errors.As(err, &fe):
		msg = fmt.Sprintf("cannot read the Docker CLI config %s: %s", fe.Path, fileErrorReason(fe))
	default:
		msg = "cannot resolve the Docker context: " + err.Error()
	}
	return SanitizeText(msg)
}

// fileErrorReason returns why fe's file failed, without repeating the path
// that an *fs.PathError would add.
func fileErrorReason(fe *dockerctx.FileError) string {
	var pe *fs.PathError
	if errors.As(fe.Err, &pe) && pe.Path == fe.Path {
		return pe.Err.Error()
	}
	return fe.Err.Error()
}

// quoteName quotes a context name for a message. Names come from files and
// the environment, so control characters are replaced before quoting.
func quoteName(name string) string {
	return strconv.Quote(SanitizeText(name))
}

// ErrorText returns err's message made safe for display: the credentials of
// host (the endpoint the error may embed) are removed and terminal control
// characters are replaced. It returns "" for a nil err.
func ErrorText(host string, err error) string {
	if err == nil {
		return ""
	}
	return SanitizeText(redactCredentials(err.Error(), host))
}

// RedactHost removes any user credentials ("user:password@") from an
// endpoint URL so that it can be displayed. It does not rely on URL parsing,
// so malformed endpoints are redacted too.
func RedactHost(host string) string {
	if userinfo := hostUserinfo(host); userinfo != "" {
		return strings.Replace(host, userinfo+"@", "", 1)
	}
	return host
}

// hostUserinfo returns the userinfo part of an endpoint URL (between "://"
// and the last "@" of the authority), or "" if there is none.
func hostUserinfo(host string) string {
	_, rest, ok := strings.Cut(host, "://")
	if !ok {
		return ""
	}
	authority, _, _ := strings.Cut(rest, "/")
	i := strings.LastIndex(authority, "@")
	if i < 0 {
		return ""
	}
	return authority[:i]
}

// redactSSHUser removes "user@" from text where it starts a word. ssh prints
// the raw user name, which the URL-escaped userinfo of the endpoint does not
// always match.
func redactSSHUser(text, user string) string {
	if user == "" {
		return text
	}
	re := regexp.MustCompile(`(^|[^\w.-])` + regexp.QuoteMeta(user) + `@`)
	return re.ReplaceAllString(text, "$1")
}

// redactCredentials removes host's credentials from text, wherever they
// appear.
func redactCredentials(text, host string) string {
	userinfo := hostUserinfo(host)
	if userinfo == "" {
		return text
	}
	text = strings.ReplaceAll(text, host, RedactHost(host))
	return strings.ReplaceAll(text, userinfo+"@", "")
}

// SanitizeText replaces control characters (including ANSI escape
// introducers) with U+FFFD, except newlines and tabs, so that text that came
// from the engine or the environment cannot inject terminal escape
// sequences when printed.
func SanitizeText(s string) string {
	clean := true
	for _, r := range s {
		if isUnsafeRune(r) {
			clean = false
			break
		}
	}
	if clean {
		return s
	}
	return strings.Map(func(r rune) rune {
		if isUnsafeRune(r) {
			return unicode.ReplacementChar
		}
		return r
	}, s)
}

func isUnsafeRune(r rune) bool {
	if r == '\n' || r == '\t' {
		return false
	}
	// unicode.IsControl covers C0, DEL and C1 (which includes the 8-bit CSI).
	// Bidi controls can make displayed text read differently from its bytes.
	return unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r)
}

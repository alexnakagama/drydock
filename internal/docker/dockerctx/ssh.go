package dockerctx

import (
	"net"
	"net/url"
	"strconv"
	"strings"
	"unicode"
)

// SSHTarget is the parsed destination of an ssh:// docker endpoint. It is
// comparable, so an Endpoint holding one can still be compared with ==.
//
// The values are decoded (no percent-encoding) and validated by
// ParseSSHEndpoint: Host is never empty, neither User nor Host starts with
// "-", and none of the three holds whitespace or control characters. Port is
// "" when the endpoint names none.
type SSHTarget struct {
	User string
	Host string
	Port string
}

// IsZero reports whether t is the zero target, i.e. the endpoint is not an
// ssh one.
func (t SSHTarget) IsZero() bool { return t == SSHTarget{} }

// String rebuilds the endpoint as ssh://[user@]host[:port]. An IPv6 host is
// bracketed. The user is escaped, so the result parses back to t.
func (t SSHTarget) String() string {
	u := url.URL{Scheme: "ssh", Host: t.Host}
	if strings.Contains(t.Host, ":") {
		u.Host = "[" + t.Host + "]"
	}
	if t.Port != "" {
		u.Host = net.JoinHostPort(t.Host, t.Port)
	}
	if t.User != "" {
		u.User = url.User(t.User)
	}
	return u.String()
}

// SSHEndpointError means an ssh:// endpoint is malformed. Reason says why
// and never repeats the endpoint, which may carry a password.
type SSHEndpointError struct {
	Reason string
}

func (e *SSHEndpointError) Error() string { return "invalid ssh endpoint: " + e.Reason }

func invalidSSH(reason string) error { return &SSHEndpointError{Reason: reason} }

// ParseSSHEndpoint parses and validates an ssh:// docker endpoint, the way
// the docker CLI reads one, and returns its target. It rejects everything
// that could make ssh read part of the endpoint as an option or run
// something else: a missing host, a password, a path other than "" or "/",
// a query, a fragment, a port that is not a number in 1-65535, whitespace or
// control characters anywhere, and a user or host starting with "-".
//
// Errors are *SSHEndpointError and never contain the endpoint text.
func ParseSSHEndpoint(raw string) (SSHTarget, error) {
	if !hasScheme(raw, "ssh") {
		return SSHTarget{}, invalidSSH("the scheme is not ssh://")
	}
	if hasSpaceOrControl(raw) {
		return SSHTarget{}, invalidSSH("it contains whitespace or control characters")
	}
	// '#' must be looked for in the raw text: url.Parse drops an empty
	// fragment, and "ssh://host#" is still not a plain endpoint.
	if strings.Contains(raw, "#") {
		return SSHTarget{}, invalidSSH("it must not contain a fragment")
	}
	u, err := url.Parse(raw)
	if err != nil {
		// url.Error text repeats the URL, so it is not passed on.
		if strings.Contains(err.Error(), "invalid port") {
			return SSHTarget{}, invalidSSH("the port is not a number")
		}
		return SSHTarget{}, invalidSSH("it is not a valid URL")
	}

	host := u.Hostname()
	if host == "" {
		return SSHTarget{}, invalidSSH("the host is missing")
	}
	if u.User != nil {
		if _, hasPassword := u.User.Password(); hasPassword {
			return SSHTarget{}, invalidSSH("it must not contain a password")
		}
	}
	if u.Path != "" && u.Path != "/" {
		return SSHTarget{}, invalidSSH("it must not contain a path")
	}
	if u.RawQuery != "" || u.ForceQuery {
		return SSHTarget{}, invalidSSH("it must not contain a query")
	}

	// url.Parse validates only the text after the last ':' as a port, so
	// "host:22:33" would come out as host "host:22". A ':' in the host is
	// only valid inside an IPv6 literal, which must be bracketed.
	if strings.Contains(host, ":") && !strings.HasPrefix(u.Host, "[") {
		return SSHTarget{}, invalidSSH("the host is invalid")
	}
	if strings.HasSuffix(u.Host, ":") {
		return SSHTarget{}, invalidSSH("the port is empty")
	}

	t := SSHTarget{Host: host, Port: u.Port()}
	if u.User != nil {
		t.User = u.User.Username()
	}
	if t.Port != "" {
		n, err := strconv.Atoi(t.Port)
		if err != nil || n < 1 || n > 65535 {
			return SSHTarget{}, invalidSSH("the port must be a number from 1 to 65535")
		}
	}
	// Percent-escapes were decoded above, so check the decoded values too.
	for _, v := range []string{t.User, t.Host} {
		if hasSpaceOrControl(v) {
			return SSHTarget{}, invalidSSH("it contains whitespace or control characters")
		}
	}
	if strings.HasPrefix(t.User, "-") {
		return SSHTarget{}, invalidSSH("the user must not start with \"-\"")
	}
	if strings.HasPrefix(t.Host, "-") {
		return SSHTarget{}, invalidSSH("the host must not start with \"-\"")
	}
	return t, nil
}

// hasSpaceOrControl reports whether s holds a Unicode space or a control
// character.
func hasSpaceOrControl(s string) bool {
	for _, r := range s {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return true
		}
	}
	return false
}

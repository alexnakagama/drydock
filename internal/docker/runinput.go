package docker

import (
	"fmt"
	"net/netip"
	"path"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/network"
)

// Field identifies a field of the run form. The values follow the form's
// order, from NAME to REMOVE.
type Field int

const (
	FieldName Field = iota
	FieldPorts
	FieldEnv
	FieldVolumes
	FieldRestart
	FieldRemove
)

// String returns the field's label as the run form shows it.
func (f Field) String() string {
	switch f {
	case FieldName:
		return "NAME"
	case FieldPorts:
		return "PORTS"
	case FieldEnv:
		return "ENV"
	case FieldVolumes:
		return "VOLUMES"
	case FieldRestart:
		return "RESTART"
	case FieldRemove:
		return "REMOVE"
	default:
		return "Field(" + strconv.Itoa(int(f)) + ")"
	}
}

// RunInput is the raw content of the run form.
type RunInput struct {
	// Name, Ports, Env and Volumes are the text fields as typed.
	Name, Ports, Env, Volumes string
	// Restart is the restart policy. Empty means "no".
	Restart container.RestartPolicyMode
	// Remove removes the container when it exits.
	Remove bool
}

// RunInputError reports a run form field that does not follow the run input
// syntax. Its message names the field and quotes the offending entry. It is
// an invalid-argument error (IsInvalidArgument).
type RunInputError struct {
	Field Field
	Msg   string
}

func (e *RunInputError) Error() string { return e.Msg }

// InvalidParameter marks the error as an invalid argument for errdefs.
func (*RunInputError) InvalidParameter() {}

func inputErr(f Field, format string, args ...any) *RunInputError {
	return &RunInputError{Field: f, Msg: f.String() + ": " + fmt.Sprintf(format, args...)}
}

// maxQuotedEntry bounds the display width, in runes and without the quotes,
// of an entry quoted in an error message, so that the message fits on one
// line of the form.
const maxQuotedEntry = 40

// quoteEntry quotes s for an error message as strconv.Quote does, escaping
// control characters and invalid UTF-8 so that the result is safe to show.
// When the quoted text would be wider than maxQuotedEntry runes, it is cut
// after a whole character (or escape) and ends with "…".
func quoteEntry(s string) string {
	q := strconv.Quote(s)
	if utf8.RuneCountInString(q)-2 <= maxQuotedEntry {
		return q
	}
	var b strings.Builder
	b.WriteByte('"')
	width := 0
	for i := 0; i < len(s); {
		_, size := utf8.DecodeRuneInString(s[i:])
		piece := strconv.Quote(s[i : i+size])
		piece = piece[1 : len(piece)-1]
		w := utf8.RuneCountInString(piece)
		if width+w > maxQuotedEntry-1 {
			break
		}
		b.WriteString(piece)
		width += w
		i += size
	}
	b.WriteString(`…"`)
	return b.String()
}

// ParseRunInput checks the run form's fields and turns them into create
// options. Image is left empty for the caller to fill in. On failure it
// returns a *RunInputError naming the first field in form order that is
// wrong; the returned pointer is nil on success, and callers must compare it
// with nil before storing it in an error variable.
func ParseRunInput(in RunInput) (ContainerCreateOptions, *RunInputError) {
	var opts ContainerCreateOptions

	opts.Name = strings.TrimSpace(in.Name)
	if opts.Name != "" && ValidateContainerName(opts.Name) != nil {
		return ContainerCreateOptions{}, inputErr(FieldName,
			"%s: use 2 to %d letters, digits, _ . -; start with a letter or digit",
			quoteEntry(opts.Name), maxObjectNameLen)
	}

	var err *RunInputError
	if opts.ExposedPorts, opts.PortBindings, err = parsePorts(in.Ports); err != nil {
		return ContainerCreateOptions{}, err
	}
	if opts.Env, err = parseEnv(in.Env); err != nil {
		return ContainerCreateOptions{}, err
	}
	if opts.Binds, err = parseVolumes(in.Volumes); err != nil {
		return ContainerCreateOptions{}, err
	}

	switch in.Restart {
	case "", container.RestartPolicyDisabled:
		opts.Restart = container.RestartPolicyDisabled
	case container.RestartPolicyOnFailure, container.RestartPolicyUnlessStopped, container.RestartPolicyAlways:
		opts.Restart = in.Restart
	default:
		return ContainerCreateOptions{}, inputErr(FieldRestart, "unknown restart policy %s", quoteEntry(string(in.Restart)))
	}
	if in.Remove && opts.Restart != container.RestartPolicyDisabled {
		return ContainerCreateOptions{}, inputErr(FieldRemove,
			"cannot be combined with RESTART %s; set RESTART to \"no\"", quoteEntry(string(opts.Restart)))
	}
	opts.AutoRemove = in.Remove
	return opts, nil
}

// splitField splits a list field into entries and reports an unclosed quote
// as an error on that field.
func splitField(f Field, s string) ([]string, *RunInputError) {
	entries, err := splitEntries(s)
	if err != nil {
		return nil, inputErr(f, "%v", err)
	}
	return entries, nil
}

// unclosedQuoteError reports a quote that is never closed.
type unclosedQuoteError struct {
	quote byte
	entry string // the raw text of the entry, from its start to the end of the input
}

func (e *unclosedQuoteError) Error() string {
	return fmt.Sprintf("unclosed %c quote in %s", e.quote, quoteEntry(e.entry))
}

// splitEntries splits s into entries separated by Unicode whitespace. A pair
// of single quotes groups its text literally. A pair of double quotes groups
// its text, in which \" stands for " and \\ for \; any other backslash is
// literal. Quotes may appear anywhere in an entry (a"b c"d is the entry
// "ab cd") and are not part of it; an empty pair ("") is an empty entry.
// Bytes that are not valid UTF-8 are kept as they are.
func splitEntries(s string) ([]string, error) {
	var (
		entries []string
		cur     strings.Builder
		inEntry bool // an entry has started, even if it is still empty
		start   int  // byte offset where the current entry started
	)
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		switch {
		case r == '\'' || r == '"':
			if !inEntry {
				inEntry, start = true, i
			}
			q := s[i]
			i++
			closed := false
			for i < len(s) {
				c := s[i]
				if c == q {
					i++
					closed = true
					break
				}
				if q == '"' && c == '\\' && i+1 < len(s) && (s[i+1] == '"' || s[i+1] == '\\') {
					cur.WriteByte(s[i+1])
					i += 2
					continue
				}
				cur.WriteByte(c)
				i++
			}
			if !closed {
				return nil, &unclosedQuoteError{quote: q, entry: s[start:]}
			}
		case unicode.IsSpace(r):
			if inEntry {
				entries = append(entries, cur.String())
				cur.Reset()
				inEntry = false
			}
			i += size
		default:
			if !inEntry {
				inEntry, start = true, i
			}
			cur.WriteString(s[i : i+size])
			i += size
		}
	}
	if inEntry {
		entries = append(entries, cur.String())
	}
	return entries, nil
}

// parsePorts parses the PORTS field. Both results are nil when it has no
// entries.
func parsePorts(s string) (network.PortSet, network.PortMap, *RunInputError) {
	entries, err := splitField(FieldPorts, s)
	if err != nil || len(entries) == 0 {
		return nil, nil, err
	}
	exposed := make(network.PortSet, len(entries))
	bindings := make(network.PortMap, len(entries))
	for _, e := range entries {
		port, binding, err := parsePortEntry(e)
		if err != nil {
			return nil, nil, err
		}
		exposed[port] = struct{}{}
		// A repeated binding to a fixed host port could only fail on the
		// engine, as the port is then already allocated; keep one. Repeated
		// engine-chosen bindings each get their own host port, so they stay.
		if binding.HostPort != "" && binding.HostPort != "0" && slices.Contains(bindings[port], binding) {
			continue
		}
		bindings[port] = append(bindings[port], binding)
	}
	return exposed, bindings, nil
}

const portSyntax = "use [ip:]host-port:container-port[/proto] or container-port[/proto]"

// parsePortEntry parses one PORTS entry:
// [host-ip:]host-port:container-port[/proto] or container-port[/proto].
// The protocol is matched without regard to case, as `docker run -p` does,
// and normalized to lower case.
func parsePortEntry(e string) (network.Port, network.PortBinding, *RunInputError) {
	fail := func(format string, args ...any) (network.Port, network.PortBinding, *RunInputError) {
		return network.Port{}, network.PortBinding{}, inputErr(FieldPorts, "%s: "+format, append([]any{quoteEntry(e)}, args...)...)
	}
	if e == "" {
		return fail("empty entry; %s", portSyntax)
	}

	addr, proto, hasProto := strings.Cut(e, "/")
	proto = strings.ToLower(proto)
	if !hasProto {
		proto = string(network.TCP)
	}
	switch network.IPProtocol(proto) {
	case network.TCP, network.UDP, network.SCTP:
	default:
		return fail("unknown protocol; use tcp, udp or sctp")
	}

	var hostIP netip.Addr
	if strings.HasPrefix(addr, "[") {
		end := strings.IndexByte(addr, ']')
		if end < 0 {
			return fail("missing ] after the IPv6 address")
		}
		ip, err := netip.ParseAddr(addr[1:end])
		if err != nil || !ip.Is6() {
			return fail("the host IP in brackets is not an IPv6 address")
		}
		if ip.Zone() != "" {
			return fail("the host IP cannot have a zone")
		}
		rest, ok := strings.CutPrefix(addr[end+1:], ":")
		if !ok || strings.Count(rest, ":") > 1 {
			return fail(portSyntax)
		}
		if !strings.Contains(rest, ":") {
			return fail("add a host port: ip:host-port:container-port")
		}
		hostIP, addr = ip, rest
	}

	parts := strings.Split(addr, ":")
	var hostPart, containerPart string
	switch len(parts) {
	case 1:
		containerPart = parts[0]
	case 2:
		if _, err := netip.ParseAddr(parts[0]); err == nil {
			return fail("add a host port: ip:host-port:container-port")
		}
		hostPart, containerPart = parts[0], parts[1]
	case 3:
		ip, err := netip.ParseAddr(parts[0])
		if err != nil || !ip.Is4() {
			return fail("the host IP is not an IPv4 address; write IPv6 in brackets")
		}
		hostIP, hostPart, containerPart = ip, parts[1], parts[2]
	default:
		return fail("%s; write an IPv6 address in brackets", portSyntax)
	}

	if strings.Contains(hostPart, "-") || strings.Contains(containerPart, "-") {
		return fail("port ranges are not supported")
	}
	containerNum, ok := parsePortNumber(containerPart)
	if !ok || containerNum == 0 {
		return fail("the container port must be a number from 1 to 65535")
	}
	binding := network.PortBinding{HostIP: hostIP}
	if len(parts) > 1 {
		hostNum, ok := parsePortNumber(hostPart)
		if !ok {
			return fail("the host port must be a number from 0 to 65535")
		}
		binding.HostPort = strconv.Itoa(int(hostNum))
	}
	port, ok := network.PortFrom(containerNum, network.IPProtocol(proto))
	if !ok {
		return fail(portSyntax)
	}
	return port, binding, nil
}

// parsePortNumber parses a decimal port number from 0 to 65535.
func parsePortNumber(s string) (uint16, bool) {
	if s == "" || strings.TrimLeft(s, "0123456789") != "" {
		return 0, false
	}
	n, err := strconv.ParseUint(s, 10, 16)
	if err != nil {
		return 0, false
	}
	return uint16(n), true
}

// parseEnv parses the ENV field into KEY=value entries. When a KEY repeats,
// the last value wins and the entry keeps the position where KEY first
// appeared. The result is nil when the field has no entries.
func parseEnv(s string) ([]string, *RunInputError) {
	entries, err := splitField(FieldEnv, s)
	if err != nil || len(entries) == 0 {
		return nil, err
	}
	env := make([]string, 0, len(entries))
	index := make(map[string]int, len(entries))
	for _, e := range entries {
		if !utf8.ValidString(e) {
			return nil, inputErr(FieldEnv, "%s: entries must be valid UTF-8", quoteEntry(e))
		}
		if strings.IndexByte(e, 0) >= 0 {
			return nil, inputErr(FieldEnv, "%s: entries cannot contain a NUL character", quoteEntry(e))
		}
		key, _, ok := strings.Cut(e, "=")
		if !ok || key == "" {
			return nil, inputErr(FieldEnv, "%s: use KEY=value", quoteEntry(e))
		}
		if i, seen := index[key]; seen {
			env[i] = e
			continue
		}
		index[key] = len(env)
		env = append(env, e)
	}
	return env, nil
}

const volumeSyntax = "use source:target or source:target:ro"

// parseVolumes parses the VOLUMES field into `docker run -v` bind strings.
// The result is nil when the field has no entries.
func parseVolumes(s string) ([]string, *RunInputError) {
	entries, err := splitField(FieldVolumes, s)
	if err != nil || len(entries) == 0 {
		return nil, err
	}
	binds := make([]string, 0, len(entries))
	for _, e := range entries {
		fail := func(format string, args ...any) ([]string, *RunInputError) {
			return nil, inputErr(FieldVolumes, "%s: "+format, append([]any{quoteEntry(e)}, args...)...)
		}
		if !utf8.ValidString(e) {
			return fail("entries must be valid UTF-8")
		}
		if strings.ContainsFunc(e, unicode.IsControl) {
			return fail("entries cannot contain control characters")
		}
		parts := strings.Split(e, ":")
		if len(parts) != 2 && len(parts) != 3 {
			return fail(volumeSyntax)
		}
		source, target := parts[0], parts[1]
		if len(parts) == 3 && parts[2] != "ro" && parts[2] != "rw" {
			return fail("unknown mode; use ro or rw")
		}
		if source == "" || target == "" {
			return fail(volumeSyntax)
		}
		if !path.IsAbs(target) {
			return fail("the target must be an absolute path")
		}
		if !path.IsAbs(source) && (strings.Contains(source, "/") || ValidateVolumeName(source) != nil) {
			return fail("the source must be an absolute host path or a volume name")
		}
		binds = append(binds, e)
	}
	return binds, nil
}

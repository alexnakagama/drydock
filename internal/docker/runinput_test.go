package docker

import (
	"errors"
	"net/netip"
	"reflect"
	"slices"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/network"
)

func TestSplitEntries(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		in   string
		want []string
	}{
		{"empty", "", nil},
		{"only spaces", "  \t ", nil},
		{"single", "a", []string{"a"}},
		{"runs of spaces", "  a   b\t\tc  ", []string{"a", "b", "c"}},
		{"unicode whitespace", "a\u00a0b\u3000c\nd", []string{"a", "b", "c", "d"}},
		{"single quotes", `'a b' c`, []string{"a b", "c"}},
		{"double quotes", `"a b" c`, []string{"a b", "c"}},
		{"quote inside a word", `a"b c"d`, []string{"ab cd"}},
		{"adjacent quotes", `'a'"b"c`, []string{"abc"}},
		{"value quoted after key", `JAVA_OPTS="-Xmx1g -Xms256m" DEBUG=1`, []string{"JAVA_OPTS=-Xmx1g -Xms256m", "DEBUG=1"}},
		{"escaped double quote", `"a\"b"`, []string{`a"b`}},
		{"escaped backslash", `"a\\b"`, []string{`a\b`}},
		{"other backslash literal in double quotes", `"a\nb"`, []string{`a\nb`}},
		{"no escapes in single quotes", `'a\'`, []string{`a\`}},
		{"double quote in single quotes", `'a"b'`, []string{`a"b`}},
		{"single quote in double quotes", `"a'b"`, []string{`a'b`}},
		{"backslash outside quotes is literal", `a\ b`, []string{`a\`, "b"}},
		{"empty quotes are an empty entry", `a "" b`, []string{"a", "", "b"}},
		{"empty single quotes", `''`, []string{""}},
		{"invalid UTF-8 kept", "a\xffb c", []string{"a\xffb", "c"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := splitEntries(tt.in)
			if err != nil {
				t.Fatalf("splitEntries(%q) error = %v", tt.in, err)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("splitEntries(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestSplitEntriesUnclosedQuote(t *testing.T) {
	t.Parallel()
	tests := []struct {
		in, wantMsg string
	}{
		{`a 'b c`, `unclosed ' quote in "'b c"`},
		{`a "b c`, `unclosed " quote in "\"b c"`},
		{`x=1 KEY="v`, `unclosed " quote in "KEY=\"v"`},
		{`"a\"`, `unclosed " quote in "\"a\\\""`},
		{`'`, `unclosed ' quote in "'"`},
	}
	for _, tt := range tests {
		got, err := splitEntries(tt.in)
		if err == nil {
			t.Errorf("splitEntries(%q) = %q, want an error", tt.in, got)
			continue
		}
		if err.Error() != tt.wantMsg {
			t.Errorf("splitEntries(%q) error = %q, want %q", tt.in, err, tt.wantMsg)
		}
	}
}

func mustPort(t *testing.T, s string) network.Port {
	t.Helper()
	p, err := network.ParsePort(s)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestParseRunInputSpecExamples(t *testing.T) {
	t.Parallel()
	p80, p5432, p53udp := mustPort(t, "80/tcp"), mustPort(t, "5432/tcp"), mustPort(t, "53/udp")
	tests := []struct {
		name string
		in   RunInput
		want ContainerCreateOptions
	}{
		{
			name: "defaults",
			in:   RunInput{},
			want: ContainerCreateOptions{Restart: container.RestartPolicyDisabled},
		},
		{
			name: "quoted environment value",
			in:   RunInput{Env: `JAVA_OPTS="-Xmx1g -Xms256m" DEBUG=1`},
			want: ContainerCreateOptions{
				Env:     []string{"JAVA_OPTS=-Xmx1g -Xms256m", "DEBUG=1"},
				Restart: container.RestartPolicyDisabled,
			},
		},
		{
			name: "published ports",
			in:   RunInput{Ports: "8080:80 127.0.0.1:5432:5432 53/udp"},
			want: ContainerCreateOptions{
				ExposedPorts: network.PortSet{p80: {}, p5432: {}, p53udp: {}},
				PortBindings: network.PortMap{
					p80:    {{HostPort: "8080"}},
					p5432:  {{HostIP: netip.MustParseAddr("127.0.0.1"), HostPort: "5432"}},
					p53udp: {{HostPort: ""}},
				},
				Restart: container.RestartPolicyDisabled,
			},
		},
		{
			name: "volume and bind mount",
			in:   RunInput{Volumes: "pgdata:/var/lib/postgresql/data /srv/conf:/etc/app:ro"},
			want: ContainerCreateOptions{
				Binds:   []string{"pgdata:/var/lib/postgresql/data", "/srv/conf:/etc/app:ro"},
				Restart: container.RestartPolicyDisabled,
			},
		},
		{
			name: "every field",
			in: RunInput{
				Name: "  web  ", Ports: "8080:80", Env: "A=1", Volumes: "v1:/data",
				Restart: container.RestartPolicyUnlessStopped,
			},
			want: ContainerCreateOptions{
				Name:         "web",
				Env:          []string{"A=1"},
				ExposedPorts: network.PortSet{p80: {}},
				PortBindings: network.PortMap{p80: {{HostPort: "8080"}}},
				Binds:        []string{"v1:/data"},
				Restart:      container.RestartPolicyUnlessStopped,
			},
		},
		{
			name: "remove with no restart",
			in:   RunInput{Restart: container.RestartPolicyDisabled, Remove: true},
			want: ContainerCreateOptions{Restart: container.RestartPolicyDisabled, AutoRemove: true},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseRunInput(tt.in)
			if err != nil {
				t.Fatalf("ParseRunInput(%+v) error = %v", tt.in, err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("ParseRunInput(%+v)\n got  %+v\n want %+v", tt.in, got, tt.want)
			}
		})
	}
}

// TestParseRunInputRules has, for each rule, inputs that pass and inputs that
// fail. Each failure must name the expected field and quote the offending
// entry.
func TestParseRunInputRules(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		in    RunInput
		fail  bool   // the input must be rejected
		field Field  // the field a failing case reports
		quote string // the raw entry the message must quote
		want  string // a further substring the message must contain
	}{
		// NAME
		{name: "name two chars", in: RunInput{Name: "ab"}},
		{name: "name with punctuation", in: RunInput{Name: "my_app-1.2"}},
		{name: "name one char", in: RunInput{Name: "a"}, fail: true, field: FieldName, quote: "a"},
		{name: "name leading dash", in: RunInput{Name: "-web"}, fail: true, field: FieldName, quote: "-web"},
		{name: "name slash", in: RunInput{Name: "a/b"}, fail: true, field: FieldName, quote: "a/b"},
		{name: "name blank is engine-generated", in: RunInput{Name: " \u00a0\t "}},
		{name: "name inner space", in: RunInput{Name: "a b"}, fail: true, field: FieldName, quote: "a b"},
		{name: "name too long", in: RunInput{Name: strings.Repeat("a", 256)}, fail: true, field: FieldName, quote: strings.Repeat("a", 256)},

		// PORTS: syntax and host IP
		{name: "port bare", in: RunInput{Ports: "80"}},
		{name: "port host and container", in: RunInput{Ports: "8080:80"}},
		{name: "port IPv4", in: RunInput{Ports: "127.0.0.1:8080:80/udp"}},
		{name: "port IPv6 bracketed", in: RunInput{Ports: "[::1]:8080:80"}},
		{name: "port IPv6 bracketed with proto", in: RunInput{Ports: "[2001:db8::1]:53:53/udp"}},
		{name: "port unbracketed IPv6", in: RunInput{Ports: "::1:8080:80"}, fail: true, field: FieldPorts, quote: "::1:8080:80", want: "brackets"},
		{name: "port bracketed IPv4", in: RunInput{Ports: "[127.0.0.1]:8080:80"}, fail: true, field: FieldPorts, quote: "[127.0.0.1]:8080:80", want: "not an IPv6 address"},
		{name: "port IPv6 zone", in: RunInput{Ports: "[fe80::1%eth0]:8080:80"}, fail: true, field: FieldPorts, quote: "[fe80::1%eth0]:8080:80", want: "zone"},
		{name: "port IPv6 missing bracket", in: RunInput{Ports: "[::1:8080:80"}, fail: true, field: FieldPorts, quote: "[::1:8080:80", want: "]"},
		{name: "port IPv4-mapped IPv6", in: RunInput{Ports: "[::ffff:1.2.3.4]:8080:80"}},
		{name: "port IPv6 no host port", in: RunInput{Ports: "[::1]:80"}, fail: true, field: FieldPorts, quote: "[::1]:80", want: "add a host port"},
		{name: "port IPv4 no host port", in: RunInput{Ports: "127.0.0.1:80"}, fail: true, field: FieldPorts, quote: "127.0.0.1:80", want: "add a host port"},
		{name: "port bad IPv4", in: RunInput{Ports: "300.0.0.1:8080:80"}, fail: true, field: FieldPorts, quote: "300.0.0.1:8080:80", want: "not an IPv4 address"},
		{name: "port host name", in: RunInput{Ports: "localhost:8080:80"}, fail: true, field: FieldPorts, quote: "localhost:8080:80"},
		{name: "port empty host IP", in: RunInput{Ports: ":8080:80"}, fail: true, field: FieldPorts, quote: ":8080:80"},
		{name: "port empty quoted entry", in: RunInput{Ports: `""`}, fail: true, field: FieldPorts, quote: "", want: "empty entry"},
		{name: "port unclosed quote", in: RunInput{Ports: `80 "81`}, fail: true, field: FieldPorts, quote: `"81`, want: "unclosed"},

		// PORTS: numbers
		{name: "host port 0", in: RunInput{Ports: "0:80"}},
		{name: "port max", in: RunInput{Ports: "65535:65535"}},
		{name: "container port 0", in: RunInput{Ports: "0/tcp"}, fail: true, field: FieldPorts, quote: "0/tcp", want: "1 to 65535"},
		{name: "container port too big", in: RunInput{Ports: "8080:65536"}, fail: true, field: FieldPorts, quote: "8080:65536", want: "1 to 65535"},
		{name: "host port too big", in: RunInput{Ports: "65536:80"}, fail: true, field: FieldPorts, quote: "65536:80", want: "0 to 65535"},
		{name: "host port empty", in: RunInput{Ports: "127.0.0.1::80"}, fail: true, field: FieldPorts, quote: "127.0.0.1::80", want: "host port"},
		{name: "container port not a number", in: RunInput{Ports: "http"}, fail: true, field: FieldPorts, quote: "http"},
		{name: "port with sign", in: RunInput{Ports: "+80"}, fail: true, field: FieldPorts, quote: "+80"},
		{name: "port range", in: RunInput{Ports: "8000-8010:8000-8010"}, fail: true, field: FieldPorts, quote: "8000-8010:8000-8010", want: "port ranges are not supported"},
		{name: "port range container only", in: RunInput{Ports: "8000-8010"}, fail: true, field: FieldPorts, quote: "8000-8010", want: "port ranges are not supported"},

		// PORTS: protocol
		{name: "proto sctp", in: RunInput{Ports: "132/sctp"}},
		{name: "proto upper case", in: RunInput{Ports: "53/UDP"}},
		{name: "proto unknown", in: RunInput{Ports: "80/foo"}, fail: true, field: FieldPorts, quote: "80/foo", want: "tcp, udp or sctp"},
		{name: "proto empty", in: RunInput{Ports: "80/"}, fail: true, field: FieldPorts, quote: "80/", want: "tcp, udp or sctp"},

		// ENV
		{name: "env empty value", in: RunInput{Env: "A="}},
		{name: "env value with equals", in: RunInput{Env: "A=b=c"}},
		{name: "env value with control character", in: RunInput{Env: "'A=x\ty'"}},
		{name: "env no equals", in: RunInput{Env: "HOME"}, fail: true, field: FieldEnv, quote: "HOME", want: "KEY=value"},
		{name: "env empty key", in: RunInput{Env: "=x"}, fail: true, field: FieldEnv, quote: "=x", want: "KEY=value"},
		{name: "env NUL", in: RunInput{Env: "A=b\x00c"}, fail: true, field: FieldEnv, quote: "A=b\x00c", want: "NUL"},
		{name: "env invalid UTF-8", in: RunInput{Env: "A=b\xffc"}, fail: true, field: FieldEnv, quote: "A=b\xffc", want: "UTF-8"},
		{name: "env duplicate key with NUL", in: RunInput{Env: "A=1 A=b\x00"}, fail: true, field: FieldEnv, quote: "A=b\x00", want: "NUL"},
		{name: "env unclosed quote", in: RunInput{Env: `A='x`}, fail: true, field: FieldEnv, quote: `A='x`, want: "unclosed"},

		// VOLUMES
		{name: "volume named", in: RunInput{Volumes: "data:/data"}},
		{name: "volume bind rw", in: RunInput{Volumes: "/srv:/srv:rw"}},
		{name: "volume quoted path with space", in: RunInput{Volumes: `"/my dir:/data"`}},
		{name: "volume one part", in: RunInput{Volumes: "/data"}, fail: true, field: FieldVolumes, quote: "/data"},
		{name: "volume four parts", in: RunInput{Volumes: "/a:/b:ro:x"}, fail: true, field: FieldVolumes, quote: "/a:/b:ro:x"},
		{name: "volume bad mode", in: RunInput{Volumes: "/a:/b:z"}, fail: true, field: FieldVolumes, quote: "/a:/b:z", want: "ro or rw"},
		{name: "volume relative target", in: RunInput{Volumes: "data:data"}, fail: true, field: FieldVolumes, quote: "data:data", want: "absolute"},
		{name: "volume relative source", in: RunInput{Volumes: "./conf:/etc/app"}, fail: true, field: FieldVolumes, quote: "./conf:/etc/app", want: "volume name"},
		{name: "volume dot-dot source", in: RunInput{Volumes: "..:/x"}, fail: true, field: FieldVolumes, quote: "..:/x", want: "volume name"},
		{name: "volume empty source", in: RunInput{Volumes: ":/x"}, fail: true, field: FieldVolumes, quote: ":/x"},
		{name: "volume control character", in: RunInput{Volumes: "/a\x1bb:/x"}, fail: true, field: FieldVolumes, quote: "/a\x1bb:/x", want: "control"},
		{name: "volume quoted tab", in: RunInput{Volumes: "'/a\tb:/x'"}, fail: true, field: FieldVolumes, quote: "/a\tb:/x", want: "control"},
		{name: "volume invalid UTF-8", in: RunInput{Volumes: "/a\xff:/x"}, fail: true, field: FieldVolumes, quote: "/a\xff:/x", want: "UTF-8"},

		// RESTART and REMOVE
		{name: "restart on-failure", in: RunInput{Restart: container.RestartPolicyOnFailure}},
		{name: "restart unknown", in: RunInput{Restart: "sometimes"}, fail: true, field: FieldRestart, quote: "sometimes"},
		{name: "remove with empty restart", in: RunInput{Remove: true}},
		{name: "remove with restart", in: RunInput{Remove: true, Restart: container.RestartPolicyAlways}, fail: true, field: FieldRemove, quote: "always", want: "cannot be combined"},
		{name: "remove with on-failure", in: RunInput{Remove: true, Restart: container.RestartPolicyOnFailure}, fail: true, field: FieldRemove, quote: "on-failure"},

		// The first wrong field in form order is reported.
		{name: "first field wins", in: RunInput{Name: "a", Ports: "x", Env: "y"}, fail: true, field: FieldName, quote: "a"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseRunInput(tt.in)
			if !tt.fail {
				if err != nil {
					t.Fatalf("ParseRunInput(%+v) error = %v, want nil", tt.in, err)
				}
				return
			}
			if err == nil {
				t.Fatalf("ParseRunInput(%+v) succeeded, want a %v error", tt.in, tt.field)
			}
			if err.Field != tt.field {
				t.Errorf("Field = %v, want %v (message %q)", err.Field, tt.field, err.Msg)
			}
			if !strings.HasPrefix(err.Msg, tt.field.String()+": ") {
				t.Errorf("message %q does not name the field %v", err.Msg, tt.field)
			}
			if q := quoteEntry(tt.quote); !strings.Contains(err.Msg, q) {
				t.Errorf("message %q does not quote %s", err.Msg, q)
			}
			if !strings.Contains(err.Msg, tt.want) {
				t.Errorf("message %q does not contain %q", err.Msg, tt.want)
			}
			if !IsInvalidArgument(err) {
				t.Errorf("IsInvalidArgument(%v) = false", err)
			}
			var target *RunInputError
			if !errors.As(error(err), &target) {
				t.Errorf("errors.As(%v, *RunInputError) = false", err)
			}
		})
	}
}

func TestParseRunInputPorts(t *testing.T) {
	t.Parallel()
	p80, p80udp := mustPort(t, "80/tcp"), mustPort(t, "80/udp")
	got, err := ParseRunInput(RunInput{Ports: "8080:80 [::1]:8081:80 0:80 080 80/UDP"})
	if err != nil {
		t.Fatal(err)
	}
	wantExposed := network.PortSet{p80: {}, p80udp: {}}
	wantBindings := network.PortMap{
		p80: {
			{HostPort: "8080"},
			{HostIP: netip.MustParseAddr("::1"), HostPort: "8081"},
			{HostPort: "0"},
			{HostPort: ""},
		},
		p80udp: {{HostPort: ""}},
	}
	if !reflect.DeepEqual(got.ExposedPorts, wantExposed) {
		t.Errorf("ExposedPorts = %v, want %v", got.ExposedPorts, wantExposed)
	}
	if !reflect.DeepEqual(got.PortBindings, wantBindings) {
		t.Errorf("PortBindings = %v, want %v", got.PortBindings, wantBindings)
	}
}

func TestParseRunInputEnvDuplicates(t *testing.T) {
	t.Parallel()
	got, err := ParseRunInput(RunInput{Env: "A=1 B=2 A=3 C= B=4"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"A=3", "B=4", "C="}
	if !slices.Equal(got.Env, want) {
		t.Errorf("Env = %q, want %q", got.Env, want)
	}
}

func TestQuoteEntry(t *testing.T) {
	t.Parallel()
	tests := []struct{ in, want string }{
		{"a\x1bb", `"a\x1bb"`},
		{"a\xffb", `"a\xffb"`},
		{strings.Repeat("a", maxQuotedEntry), `"` + strings.Repeat("a", maxQuotedEntry) + `"`},
		{strings.Repeat("é", 50), `"` + strings.Repeat("é", maxQuotedEntry-1) + `…"`},
		// Escapes count at their displayed width and are never cut in half.
		{strings.Repeat("\x1b", 40), `"` + strings.Repeat(`\x1b`, 9) + `…"`},
		{"a\xff" + strings.Repeat("b", 60), `"a\xff` + strings.Repeat("b", maxQuotedEntry-1-5) + `…"`},
	}
	for _, tt := range tests {
		if got := quoteEntry(tt.in); got != tt.want {
			t.Errorf("quoteEntry(%q) = %s, want %s", tt.in, got, tt.want)
		}
	}
}

// TestParseRunInputMessagesDisplaySafe checks that error messages, which the
// form shows on one line, never carry raw control characters or invalid
// UTF-8 and stay short, whatever the entry holds. (An ENV value may hold
// control characters: only the KEY=value shape and NUL are checked.)
func TestParseRunInputMessagesDisplaySafe(t *testing.T) {
	t.Parallel()
	const maxMsg = 120
	hostile := []string{
		strings.Repeat("\x1b", 200), "\x1b[31mred\x1b[0m", "a\x00b", "\u2028x", "\xff\xfe",
		strings.Repeat("é", 500), "\x7f\u0085",
	}
	for _, h := range hostile {
		inputs := []RunInput{
			{Name: h},
			{Ports: "'" + h + "'"}, {Ports: "'" + h + ":80'"}, {Ports: "'80/" + h + "'"},
			{Env: "'" + h + "'"},
			{Volumes: "'" + h + "'"}, {Volumes: "'" + h + ":/x'"}, {Volumes: "'/x:" + h + "'"},
			{Restart: container.RestartPolicyMode(h)},
			{Ports: `'` + h},
		}
		for _, in := range inputs {
			_, err := ParseRunInput(in)
			if err == nil {
				t.Errorf("ParseRunInput(%+v) succeeded, want an error", in)
				continue
			}
			if !utf8.ValidString(err.Msg) || strings.ContainsFunc(err.Msg, unicode.IsControl) ||
				strings.ContainsRune(err.Msg, '\u2028') {
				t.Errorf("message %q is not display-safe", err.Msg)
			}
			if n := utf8.RuneCountInString(err.Msg); n > maxMsg {
				t.Errorf("message %q is %d runes, want at most %d", err.Msg, n, maxMsg)
			}
		}
	}
}

func TestParseRunInputDuplicatePorts(t *testing.T) {
	t.Parallel()
	p80 := mustPort(t, "80/tcp")
	got, err := ParseRunInput(RunInput{Ports: "8080:80 8080:80 80 80 0:80 0:80"})
	if err != nil {
		t.Fatal(err)
	}
	want := network.PortMap{p80: {{HostPort: "8080"}, {HostPort: ""}, {HostPort: ""}, {HostPort: "0"}, {HostPort: "0"}}}
	if !reflect.DeepEqual(got.PortBindings, want) {
		t.Errorf("PortBindings = %v, want %v", got.PortBindings, want)
	}
}

func TestFieldString(t *testing.T) {
	t.Parallel()
	want := []string{"NAME", "PORTS", "ENV", "VOLUMES", "RESTART", "REMOVE"}
	for f := FieldName; f <= FieldRemove; f++ {
		if got := f.String(); got != want[f] {
			t.Errorf("Field(%d).String() = %q, want %q", f, got, want[f])
		}
	}
	if got := Field(99).String(); got != "Field(99)" {
		t.Errorf("Field(99).String() = %q", got)
	}
}

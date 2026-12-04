package dockerctx

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseSSHEndpoint(t *testing.T) {
	t.Parallel()
	tests := []struct {
		raw  string
		want SSHTarget
	}{
		{"ssh://host", SSHTarget{Host: "host"}},
		{"ssh://host/", SSHTarget{Host: "host"}},
		{"ssh://me@host", SSHTarget{User: "me", Host: "host"}},
		{"ssh://me@host:2222", SSHTarget{User: "me", Host: "host", Port: "2222"}},
		{"SSH://Me@Host:22", SSHTarget{User: "Me", Host: "Host", Port: "22"}},
		{"ssh://host:65535", SSHTarget{Host: "host", Port: "65535"}},
		{"ssh://[::1]", SSHTarget{Host: "::1"}},
		{"ssh://me@[fe80::1]:2200", SSHTarget{User: "me", Host: "fe80::1", Port: "2200"}},
		{"ssh://me%40corp@host", SSHTarget{User: "me@corp", Host: "host"}},
		{"ssh://[fe80::1%25eth0]", SSHTarget{Host: "fe80::1%eth0"}},
		{"ssh://[::1]:22", SSHTarget{Host: "::1", Port: "22"}},
		{"ssh://a-b@c-d", SSHTarget{User: "a-b", Host: "c-d"}},
	}
	for _, tt := range tests {
		got, err := ParseSSHEndpoint(tt.raw)
		if err != nil || got != tt.want {
			t.Errorf("ParseSSHEndpoint(%q) = %+v, %v; want %+v", tt.raw, got, err, tt.want)
		}
	}
}

func TestParseSSHEndpointRejects(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, raw string
	}{
		{"not ssh", "tcp://host"},
		{"empty", ""},
		{"no host", "ssh://"},
		{"user but no host", "ssh://me@"},
		{"opaque", "ssh:host"},
		{"password", "ssh://me:secret@host"},
		{"empty password", "ssh://me:@host"},
		{"path", "ssh://host/var/run/docker.sock"},
		{"query", "ssh://host?x=1"},
		{"empty query", "ssh://host?"},
		{"fragment", "ssh://host#frag"},
		{"empty fragment", "ssh://host#"},
		{"unbracketed colon host", "ssh://host:22:33"},
		{"unbracketed colon host no port", "ssh://host:22:"},
		{"empty port", "ssh://host:"},
		{"empty port with user", "ssh://me@host:"},
		{"empty port ipv6", "ssh://[::1]:"},
		{"ipv6 port too large", "ssh://[::1]:70000"},
		{"shell-free encoded host", "ssh://%2doProxyCommand=x"},
		{"non numeric port", "ssh://host:notaport"},
		{"port zero", "ssh://host:0"},
		{"port too large", "ssh://host:65536"},
		{"port huge", "ssh://host:99999999999999999999"},
		{"negative port", "ssh://host:-1"},
		{"space", "ssh://ho st"},
		{"space in user", "ssh://m e@host"},
		{"tab", "ssh://host\t"},
		{"newline", "ssh://host\n"},
		{"NUL", "ssh://ho\x00st"},
		{"escape", "ssh://host\x1b[2J"},
		{"unicode space", "ssh://host x"},
		{"encoded newline in user", "ssh://me%0a@host"},
		{"encoded space in user", "ssh://me%20x@host"},
		{"option host", "ssh://-oProxyCommand=x"},
		{"option host with user", "ssh://-oProxyCommand=x@host"},
		{"option user", "ssh://me@-ohost"},
		{"option user and host", "ssh://-ouser@-ohost"},
		{"option host with port", "ssh://-oProxyCommand=x:22"},
		{"encoded option user", "ssh://%2doProxyCommand=x@host"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := ParseSSHEndpoint(tt.raw)
			var se *SSHEndpointError
			if !errors.As(err, &se) {
				t.Fatalf("ParseSSHEndpoint(%q) = %+v, %v; want *SSHEndpointError", tt.raw, got, err)
			}
			if !got.IsZero() {
				t.Errorf("target = %+v on error, want zero", got)
			}
			if se.Reason == "" {
				t.Error("empty Reason")
			}
		})
	}
}

func TestParseSSHEndpointNeverEchoes(t *testing.T) {
	t.Parallel()
	for _, raw := range []string{
		"ssh://me:hunter2@host",
		"ssh://me:hunter2@host:notaport",
		"ssh://me:hunter2@host/path",
		"ssh://me:hunter2@ho st",
		"ssh://me:hunter2@host:99999",
		"ssh://me:hunter2@-ohost",
		"ssh://me:hunter2@%zz",
	} {
		_, err := ParseSSHEndpoint(raw)
		if err == nil {
			t.Fatalf("ParseSSHEndpoint(%q) succeeded", raw)
		}
		if strings.Contains(err.Error(), "hunter2") {
			t.Errorf("error for %q echoes the password: %v", raw, err)
		}
	}
}

func TestSSHTargetString(t *testing.T) {
	t.Parallel()
	for _, raw := range []string{
		"ssh://host",
		"ssh://me@host",
		"ssh://me@host:2222",
		"ssh://[::1]",
		"ssh://me@[fe80::1]:2200",
		"ssh://me%40corp@host",
	} {
		target, err := ParseSSHEndpoint(raw)
		if err != nil {
			t.Fatal(err)
		}
		if got := target.String(); got != raw {
			t.Errorf("String() = %q, want %q", got, raw)
		}
		again, err := ParseSSHEndpoint(target.String())
		if err != nil || again != target {
			t.Errorf("round trip of %q = %+v, %v; want %+v", raw, again, err, target)
		}
	}
}

func TestEndpointStaysComparable(t *testing.T) {
	t.Parallel()
	a := Endpoint{Context: "box", SSH: SSHTarget{User: "me", Host: "h", Port: "22"}}
	b := a
	if a != b {
		t.Error("equal endpoints compare unequal")
	}
	b.SSH.Port = "2222"
	if a == b {
		t.Error("endpoints with different ssh targets compare equal")
	}
}

func TestResolveSSHContext(t *testing.T) {
	t.Parallel()
	t.Run("valid, TLS ignored", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		// Unreadable TLS material must not matter: ssh does not use it.
		writeContext(t, dir, "box", "ssh://me@build-box:2222", true, "ca.pem", "cert.pem")
		got, err := Resolve(Inputs{Flag: "box", ConfigDir: dir, Getenv: env(nil)})
		if err != nil {
			t.Fatal(err)
		}
		want := Endpoint{
			Context:   "box",
			Host:      "ssh://me@build-box:2222",
			SSH:       SSHTarget{User: "me", Host: "build-box", Port: "2222"},
			ConfigDir: dir,
		}
		if got != want {
			t.Errorf("got %+v\nwant %+v", got, want)
		}
	})

	t.Run("scheme is case-insensitive", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		writeContext(t, dir, "box", "SSH://me@build-box", false)
		got, err := Resolve(Inputs{Flag: "box", ConfigDir: dir, Getenv: env(nil)})
		if err != nil || got.SSH != (SSHTarget{User: "me", Host: "build-box"}) {
			t.Errorf("got %+v, %v", got, err)
		}
	})

	for _, host := range []string{
		"ssh://",
		"ssh://me:secret@build-box",
		"ssh://build-box/var/run/docker.sock",
		"ssh://build-box:notaport",
		"ssh://build-box?x=1",
		"ssh://build-box#f",
		"ssh://build\x01box",
		"ssh://-oProxyCommand=x",
		"ssh://-oProxyCommand=x@host",
		"ssh://me@-ohost",
	} {
		t.Run("malformed "+host, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			writeContext(t, dir, "box", host, false)
			got, err := Resolve(Inputs{Flag: "box", ConfigDir: dir, Getenv: env(nil)})
			var se *SSHEndpointError
			if !errors.As(err, &se) {
				t.Fatalf("err = %v, want *SSHEndpointError", err)
			}
			if got != (Endpoint{}) {
				t.Errorf("endpoint = %+v on error, want zero", got)
			}
			assertContextName(t, err, "box")
		})
	}

	t.Run("current context from config.json", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		writeConfig(t, dir, "box")
		writeContext(t, dir, "box", "ssh://me@build-box", false)
		got, err := Resolve(Inputs{ConfigDir: dir, Getenv: env(nil)})
		if err != nil || got.SSH.Host != "build-box" {
			t.Errorf("got %+v, %v", got, err)
		}
	})
}

func TestResolveDockerHostSSH(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	sshHost := map[string]string{"DOCKER_HOST": "ssh://me@build-box:2222"}

	t.Run("default context from DOCKER_HOST", func(t *testing.T) {
		t.Parallel()
		got, err := Resolve(Inputs{ConfigDir: dir, Getenv: env(sshHost)})
		want := Endpoint{Context: DefaultName, SSH: SSHTarget{User: "me", Host: "build-box", Port: "2222"}}
		if err != nil || got != want {
			t.Errorf("got %+v, %v; want %+v", got, err, want)
		}
		if got.Host != "" {
			t.Errorf("Host = %q, want empty for the default context", got.Host)
		}
	})

	t.Run("-context default honors DOCKER_HOST", func(t *testing.T) {
		t.Parallel()
		got, err := Resolve(Inputs{Flag: "default", ConfigDir: dir, Getenv: env(sshHost)})
		if err != nil || got.SSH.Host != "build-box" {
			t.Errorf("got %+v, %v", got, err)
		}
	})

	t.Run("DOCKER_CONTEXT=default honors DOCKER_HOST", func(t *testing.T) {
		t.Parallel()
		m := map[string]string{"DOCKER_HOST": sshHost["DOCKER_HOST"], "DOCKER_CONTEXT": "default"}
		got, err := Resolve(Inputs{ConfigDir: dir, Getenv: env(m)})
		if err != nil || got.SSH.Host != "build-box" {
			t.Errorf("got %+v, %v", got, err)
		}
	})

	t.Run("a named context wins over DOCKER_HOST", func(t *testing.T) {
		t.Parallel()
		d := t.TempDir()
		writeContext(t, d, "other", "unix:///o.sock", false)
		got, err := Resolve(Inputs{Flag: "other", ConfigDir: d, Getenv: env(sshHost)})
		if err != nil || got.SSH != (SSHTarget{}) || got.Host != "unix:///o.sock" {
			t.Errorf("got %+v, %v", got, err)
		}
	})

	t.Run("non-ssh DOCKER_HOST leaves SSH empty", func(t *testing.T) {
		t.Parallel()
		got, err := Resolve(Inputs{ConfigDir: dir, Getenv: env(map[string]string{"DOCKER_HOST": "tcp://h:2375"})})
		if err != nil || got != DefaultEndpoint() {
			t.Errorf("got %+v, %v; want default", got, err)
		}
	})

	t.Run("invalid DOCKER_HOST names the variable", func(t *testing.T) {
		t.Parallel()
		for _, v := range []string{"ssh://me:secret@h", "ssh://-oProxyCommand=x", "ssh://", "ssh://h/p", "ssh://h:x"} {
			got, err := Resolve(Inputs{ConfigDir: dir, Getenv: env(map[string]string{"DOCKER_HOST": v})})
			var se *SSHEndpointError
			if !errors.As(err, &se) {
				t.Fatalf("DOCKER_HOST=%q: err = %v, want *SSHEndpointError", v, err)
			}
			if !strings.HasPrefix(err.Error(), "DOCKER_HOST: ") || strings.Contains(err.Error(), "secret") {
				t.Errorf("DOCKER_HOST=%q: error = %q", v, err)
			}
			var ce *ContextError
			if errors.As(err, &ce) {
				t.Errorf("DOCKER_HOST error must be bare, got *ContextError %v", ce)
			}
			if got != (Endpoint{}) {
				t.Errorf("endpoint = %+v on error", got)
			}
		}
	})

	t.Run("never reads the store", func(t *testing.T) {
		t.Parallel()
		d := filepath.Join(t.TempDir(), "missing")
		if _, err := Resolve(Inputs{ConfigDir: d, Getenv: env(sshHost)}); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(d); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("config dir touched: %v", err)
		}
	})
}

//go:build unix

package store

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/alexnakagama/drydock/internal/docker"
	"github.com/alexnakagama/drydock/internal/docker/dockerctx"
)

// fakeEngineSSH is a fake ssh that serves a remote engine with nothing in it.
// The first event stream it is asked for is held open until the test creates
// the "cut" file, then dies as ssh does when the network drops (exit 255);
// every later one stays open.
const fakeEngineSSH = `#!/bin/sh
record() { echo $$ > "$FAKE_SSH_DIR/.tmp.$$" && mv "$FAKE_SSH_DIR/.tmp.$$" "$FAKE_SSH_DIR/$1.$$"; }
record pid
cr=$(printf '\r')
reply() { printf 'HTTP/1.1 200 OK\r\nApi-Version: 1.45\r\nOstype: linux\r\nContent-Type: application/json\r\nContent-Length: %s\r\n\r\n%s' "${#1}" "$1"; }
while :; do
  req=
  while IFS= read -r line; do
    [ -z "$req" ] && req=$line
    [ "$line" = "$cr" ] && break
  done
  [ -z "$req" ] && exit 0
  case "$req" in
    *"/events"*)
      printf 'HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nTransfer-Encoding: chunked\r\n\r\n'
      if mkdir "$FAKE_SSH_DIR/events-first" 2>/dev/null; then
        # Hold the first stream until the test cuts it.
        while [ ! -e "$FAKE_SSH_DIR/cut" ]; do sleep 0.05; done
        echo 'Connection to build-box closed by remote host.' >&2
        exit 255
      fi
      record events
      exec cat >/dev/null ;;
    *"/volumes"*) reply '{"Volumes":[],"Warnings":null}' ;;
    *"/_ping"*) reply '' ;;
    *) reply '[]' ;;
  esac
done
`

func fakeSSHPIDs(t *testing.T, dir, prefix string) []int {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(dir, prefix+".*"))
	if err != nil {
		t.Fatal(err)
	}
	var pids []int
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
		if err != nil {
			t.Fatalf("%s: %v", f, err) // files appear atomically, so this is a bug
		}
		pids = append(pids, pid)
	}
	return pids
}

func requireProcessGone(t *testing.T, pid int) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	// EPERM means the pid now belongs to someone else's process: ours is gone.
	for err := syscall.Kill(pid, 0); !errors.Is(err, syscall.ESRCH) && !errors.Is(err, syscall.EPERM); err = syscall.Kill(pid, 0) {
		if time.Now().After(deadline) {
			t.Fatalf("ssh process %d is still alive", pid)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// A store on the real SDK service, over a fake ssh whose event stream dies,
// reports the connection as lost, reconnects through a new ssh process, and
// leaves no process behind when the service closes.
func TestStoreRecoversFromDeadSSHConnection(t *testing.T) {
	dir := t.TempDir()
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "ssh"), []byte(fakeEngineSSH), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FAKE_SSH_DIR", dir)

	target, err := dockerctx.ParseSSHEndpoint("ssh://me@build-box")
	if err != nil {
		t.Fatal(err)
	}
	svc, err := docker.NewSDKService("drydock-test", dockerctx.Endpoint{Context: "remote", SSH: target})
	if err != nil {
		t.Fatal(err)
	}
	closed := false
	t.Cleanup(func() {
		if !closed {
			_ = svc.Close()
		}
	})

	_, rec := start(t, svc, testConfig())
	rec.state(t, StateConnected)
	// Only now does the network "drop".
	if err := os.WriteFile(filepath.Join(dir, "cut"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	dc := rec.state(t, StateDisconnected)
	if dc.Err == nil || dc.Reason == "" || dc.RetryIn <= 0 {
		t.Errorf("disconnected without a reason or a retry: %+v", dc)
	}
	if _, err := os.Stat(filepath.Join(dir, "events-first")); err != nil {
		t.Errorf("the first event stream was never requested: %v", err)
	}
	rec.state(t, StateConnected)

	// The retry runs on a new ssh process that keeps its event stream open.
	var live []int
	deadline := time.Now().Add(3 * time.Second)
	for len(live) == 0 && time.Now().Before(deadline) {
		live = fakeSSHPIDs(t, dir, "events")
		time.Sleep(10 * time.Millisecond)
	}
	if len(live) == 0 {
		t.Fatal("the reconnection did not start a new event stream")
	}
	all := fakeSSHPIDs(t, dir, "pid")
	if len(all) < 2 {
		t.Errorf("%d ssh process(es) started, want a new one for the retry", len(all))
	}

	if err := svc.Close(); err != nil {
		t.Fatal(err)
	}
	closed = true
	for _, pid := range all {
		requireProcessGone(t, pid)
	}
}

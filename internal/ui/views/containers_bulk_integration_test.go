//go:build integration

package views

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"os/exec"
	"strings"
	"testing"

	cerrdefs "github.com/containerd/errdefs"
	"github.com/moby/moby/api/types/container"

	"github.com/alexnakagama/drydock/internal/docker"
	"github.com/alexnakagama/drydock/internal/docker/dockerctx"
)

// dockerRunNamed runs a long-lived alpine container called name, labeled
// drydock-it=1, and returns its ID. Unlike dockerRun it does not pass --rm,
// so a stopped container stays on the engine until it is deleted; --init
// makes it exit promptly on SIGTERM, so a stop does not wait out the stop
// timeout. The container is removed by name when the test ends, if the
// test did not remove it; the cleanup is registered before the run, so a
// container that was created but failed to start is removed too.
func dockerRunNamed(t *testing.T, name string) string {
	t.Helper()
	if _, err := exec.LookPath("docker"); err != nil {
		t.Skip("docker CLI not found")
	}
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", name).Run() })
	cmd := exec.Command("docker", "run", "-d", "--init", "--name", name,
		"--label", "drydock-it=1", "alpine:latest", "sleep", "300")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("docker run %s: %v: %s", name, err, stderr.Bytes())
	}
	id := strings.TrimSpace(string(out))
	if err := docker.ValidateContainerID(id); err != nil {
		t.Fatalf("docker run printed %q, want a container ID: %v", out, err)
	}
	return id
}

// TestIntegrationBulkStopDelete creates three containers on the real engine,
// marks two of them in the root containers view, stops them with `s` and
// deletes them with `d`, through the root model, and checks that the third
// container is left running.
func TestIntegrationBulkStopDelete(t *testing.T) {
	// Names no developer container uses, so that the filter lists only this
	// test's containers and parallel runs do not share them.
	suffix := make([]byte, 6)
	if _, err := rand.Read(suffix); err != nil {
		t.Fatal(err)
	}
	run := "drydock-it-bulk-" + hex.EncodeToString(suffix)
	names := map[string]string{}
	for _, n := range []string{"a", "b", "c"} {
		names[n] = run + "-" + n
	}
	ids := map[string]string{}
	for n, name := range names {
		ids[n] = dockerRunNamed(t, name)
	}

	svc, err := docker.NewSDKService("drydock-integration-test", dockerctx.DefaultEndpoint())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = svc.Close() })
	// Wide enough for the outcome report on the status line.
	e := newEnvOn(t, svc, nil, 200, 30)

	state := func(n string) (container.ContainerState, bool) {
		c, ok := findContainer(e.root().snap, ids[n])
		return c.State, ok
	}
	e.until("the three containers running", func() bool {
		for n := range ids {
			if s, ok := state(n); !ok || s != container.StateRunning {
				return false
			}
		}
		return true
	})

	// List stopped containers too, so the stopped ones stay listed (and
	// so acted on) for the delete; then list only this test's containers.
	e.press("a", "/")
	e.typeText(run)
	e.press("enter")
	e.until("only the test's containers listed", func() bool { return e.root().table.Len() == 3 })

	for _, n := range []string{"a", "b"} {
		e.selectRow(names[n])
		e.press("space")
	}
	if m, hidden := e.root().Marks(); m != 2 || hidden != 0 {
		t.Fatalf("marks = %d (%d hidden), want 2 (0 hidden)", m, hidden)
	}
	// The selection is on an unmarked row, which must not be acted on.
	e.selectRow(names["c"])

	e.press("s")
	e.waitStatus("stop 2 containers: stopped 2 containers")
	e.until("the marked containers exited", func() bool {
		a, okA := state("a")
		b, okB := state("b")
		return okA && okB && a == container.StateExited && b == container.StateExited
	})
	// Check exactly which rows are marked before a destructive delete on
	// the real engine.
	for n, want := range map[string]bool{"a": true, "b": true, "c": false} {
		if got := e.root().table.IsMarked(ids[n]); got != want {
			t.Fatalf("%s marked = %v before the delete, want %v", names[n], got, want)
		}
	}

	e.press("d")
	e.until("delete dialog", func() bool { return strings.Contains(e.screen(), "Delete 2 containers?") })
	s := e.dialogJoined()
	for _, n := range []string{"a", "b"} {
		if !strings.Contains(s, names[n]) {
			t.Fatalf("dialog does not list %s:\n%s", names[n], s)
		}
	}
	if strings.Contains(s, names["c"]) {
		t.Fatalf("dialog lists the unmarked container %s:\n%s", names["c"], s)
	}
	e.press("y")
	e.waitStatus("delete 2 containers: removed 2 containers")

	for _, n := range []string{"a", "b"} {
		if _, err := svc.ContainerInspect(t.Context(), ids[n]); !cerrdefs.IsNotFound(err) {
			t.Errorf("inspect of deleted container %s: %v, want not found", names[n], err)
		}
	}
	res, err := svc.ContainerInspect(t.Context(), ids["c"])
	if err != nil {
		t.Fatalf("inspect of the unmarked container: %v", err)
	}
	if res.Container.State == nil || !res.Container.State.Running {
		t.Errorf("unmarked container state = %+v, want running", res.Container.State)
	}
	e.until("marks dropped with the containers", func() bool { m, _ := e.root().Marks(); return m == 0 })
}

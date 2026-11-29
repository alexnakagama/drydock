package views

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"charm.land/bubbles/v2/key"
	cerrdefs "github.com/containerd/errdefs"
	"github.com/moby/moby/api/types/container"

	"github.com/alexnakagama/drydock/internal/docker"
	"github.com/alexnakagama/drydock/internal/docker/dockerfake"
)

// Tests of the container bulk actions (spec "Bulk start and stop
// containers", "Bulk pause and unpause containers", "Bulk restart
// containers", "Bulk delete containers", "Bulk action outcome", "Marks kept
// after an action" and "Bulk footer hints").

// planCtrs builds one container per state, named after its index.
func planCtrs(states ...container.ContainerState) []container.Summary {
	cs := make([]container.Summary, len(states))
	for i, s := range states {
		cs[i] = ctr(cid(i), fmt.Sprintf("c%d", i), "alpine", s, string(s))
	}
	return cs
}

// targetNames returns the names of p's targets, in order.
func targetNames(p bulkPlan) []string {
	var out []string
	for _, c := range p.targets {
		out = append(out, c.Names[0][1:])
	}
	return out
}

const (
	stRunning    = container.StateRunning
	stPaused     = container.StatePaused
	stExited     = container.StateExited
	stCreated    = container.StateCreated
	stDead       = container.StateDead
	stRestarting = container.StateRestarting
)

func TestBulkPlans(t *testing.T) {
	type want struct {
		verb    string
		targets []string
		skipped int
	}
	for _, tc := range []struct {
		name   string
		states []container.ContainerState
		plan   func([]container.Summary) bulkPlan
		want   want
	}{
		// Bulk start and stop.
		{"s: mixed states stop", []container.ContainerState{stRunning, stRunning, stExited}, startStopPlan,
			want{"stop", []string{"c0", "c1"}, 1}},
		{"s: all stopped start", []container.ContainerState{stExited, stCreated}, startStopPlan,
			want{"start", []string{"c0", "c1"}, 0}},
		{"s: paused never stopped", []container.ContainerState{stRunning, stPaused}, startStopPlan,
			want{"stop", []string{"c0"}, 1}},
		{"s: restarting never stopped", []container.ContainerState{stRunning, stRestarting}, startStopPlan,
			want{"stop", []string{"c0"}, 1}},
		{"s: start skips paused and dead", []container.ContainerState{stExited, stPaused, stDead}, startStopPlan,
			want{"start", []string{"c0"}, 2}},
		{"s: nothing applies", []container.ContainerState{stPaused, stDead}, startStopPlan,
			want{"start", nil, 2}},
		// Bulk pause and unpause.
		{"p: pause the running ones", []container.ContainerState{stRunning, stPaused, stExited}, pausePlan,
			want{"pause", []string{"c0"}, 2}},
		{"p: unpause", []container.ContainerState{stPaused, stPaused}, pausePlan,
			want{"unpause", []string{"c0", "c1"}, 0}},
		{"p: unpause skips stopped", []container.ContainerState{stPaused, stExited}, pausePlan,
			want{"unpause", []string{"c0"}, 1}},
		{"p: nothing applies", []container.ContainerState{stExited, stCreated, stDead}, pausePlan,
			want{"unpause", nil, 3}},
		// Bulk restart.
		{"r: restart skips paused", []container.ContainerState{stRunning, stExited, stPaused}, restartPlan,
			want{"restart", []string{"c0", "c1"}, 1}},
		{"r: every state but paused", []container.ContainerState{stCreated, stDead, stRestarting}, restartPlan,
			want{"restart", []string{"c0", "c1", "c2"}, 0}},
		{"r: nothing applies", []container.ContainerState{stPaused, stPaused}, restartPlan,
			want{"restart", nil, 2}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := tc.plan(planCtrs(tc.states...))
			got := want{p.verb, targetNames(p), p.skipped}
			if got.verb != tc.want.verb || !slices.Equal(got.targets, tc.want.targets) || got.skipped != tc.want.skipped {
				t.Errorf("plan = %+v, want %+v", got, tc.want)
			}
			if p.call == nil {
				t.Error("plan has no engine call")
			}
			if len(p.targets) == 0 && p.unavailable == "" {
				t.Error("an empty plan has no error to show")
			}
		})
	}
}

// bulkEnv starts the root containers view, wide enough for the longest
// outcome report, listing every container of f, with names marked.
func bulkEnv(t *testing.T, f *dockerfake.Service, height int, names ...string) *env {
	t.Helper()
	e := newEnv(t, f, 200, height)
	e.press("a")
	for _, n := range names {
		e.selectRow(n)
		e.press("space")
	}
	if m, _ := e.root().Marks(); m != len(names) {
		t.Fatalf("%d marks, want %d", m, len(names))
	}
	f.ResetCalls()
	return e
}

func TestBulkStopMixedStates(t *testing.T) {
	f, ids := sample()
	e := bulkEnv(t, f, 14, "web", "db", "old")
	e.selectRow("frozen") // selected and unmarked: never acted on
	e.press("s")
	e.waitStatus("stop 2 containers: stopped 2 containers, 1 skipped")
	checkCalls(t, f, map[dockerfake.Method][]string{
		dockerfake.MethodContainerStop: sortedIDs(ids["web"], ids["db"]),
	})
}

func TestBulkStartAllStopped(t *testing.T) {
	f, ids := sample()
	ids["fresh"] = f.AddContainer(ctr(cid(5), "fresh", "app", stCreated, "Created"))
	e := bulkEnv(t, f, 14, "old", "fresh")
	e.press("s")
	e.waitStatus("start 2 containers: started 2 containers")
	checkCalls(t, f, map[dockerfake.Method][]string{
		dockerfake.MethodContainerStart: sortedIDs(ids["old"], ids["fresh"]),
	})
}

func TestBulkPauseAndUnpause(t *testing.T) {
	f, ids := sample()
	e := bulkEnv(t, f, 14, "web", "frozen", "old")
	e.press("p")
	e.waitStatus("pause 1 container: paused 1 container, 2 skipped")
	checkCalls(t, f, map[dockerfake.Method][]string{dockerfake.MethodContainerPause: {ids["web"]}})

	// web is paused now, like frozen: p unpauses both, and skips old.
	e.until("web paused", func() bool { return e.root().shown[ids["web"]].State == stPaused })
	f.ResetCalls()
	e.press("p")
	e.waitStatus("unpause 2 containers: unpaused 2 containers, 1 skipped")
	checkCalls(t, f, map[dockerfake.Method][]string{
		dockerfake.MethodContainerUnpause: sortedIDs(ids["web"], ids["frozen"]),
	})
}

// Spec "Selected row not marked" and "Restart skips paused".
func TestBulkRestart(t *testing.T) {
	f, ids := sample()
	e := bulkEnv(t, f, 14, "web", "old", "frozen")
	e.selectRow("db")
	e.press("r")
	e.waitStatus("restart 2 containers: restarted 2 containers, 1 skipped")
	checkCalls(t, f, map[dockerfake.Method][]string{
		dockerfake.MethodContainerRestart: sortedIDs(ids["web"], ids["old"]),
	})
}

// Spec "Nothing applies": no engine call, an error, the marks untouched.
func TestBulkNothingApplies(t *testing.T) {
	for _, tc := range []struct {
		key, want string
	}{
		{"s", "start/stop is unavailable for the marked containers: none is running, created or exited"},
		{"r", "restart is unavailable for the marked containers: every one is paused"},
	} {
		t.Run(tc.key, func(t *testing.T) {
			f, _ := sample()
			e := bulkEnv(t, f, 14, "frozen")
			e.press(tc.key)
			e.waitStatus(tc.want)
			e.settle()
			wantNoActions(t, tc.key, f)
			wantMarks(t, "after "+tc.key, e.root(), 1, 0)
		})
	}
	t.Run("p", func(t *testing.T) {
		f, _ := sample()
		e := bulkEnv(t, f, 14, "old")
		e.press("p")
		e.waitStatus("pause/unpause is unavailable for the marked containers: none is running or paused")
		e.settle()
		wantNoActions(t, "p", f)
	})
}

// Spec "Some fail": the other containers are still acted on, and the
// error counts the outcomes, names the failed one and shows its error.
func TestBulkStopPartialFailure(t *testing.T) {
	f, ids := sample()
	e := bulkEnv(t, f, 14, "web", "db")
	f.FailFor(dockerfake.MethodContainerStop, ids["db"], cerrdefs.ErrConflict.WithMessage("cannot stop container: permission denied"))
	e.press("s")
	e.waitStatus("✗ stop 2 containers: 1 stopped, 1 failed (db): db: cannot stop container: permission denied")
	checkCalls(t, f, map[dockerfake.Method][]string{
		dockerfake.MethodContainerStop: sortedIDs(ids["web"], ids["db"]),
	})
	wantMarks(t, "after failure", e.root(), 2, 0)
}

// Spec "Stop then delete": the marks survive the stop and the delete
// dialog lists the same containers.
func TestBulkStopThenDelete(t *testing.T) {
	f, ids := sample()
	e := bulkEnv(t, f, 24, "web", "db")
	e.press("s")
	e.waitStatus("stop 2 containers: stopped 2 containers")
	e.until("both stopped", func() bool {
		return e.root().shown[ids["web"]].State == stExited && e.root().shown[ids["db"]].State == stExited
	})
	wantMarks(t, "after stop", e.root(), 2, 0)
	e.press("d")
	e.until("dialog", func() bool { return strings.Contains(e.screen(), "Delete 2 containers?") })
	s := e.dialogJoined()
	for _, want := range []string{"db exited", "web exited", "Their volumes are kept."} {
		if !strings.Contains(s, want) {
			t.Errorf("dialog lacks %q:\n%s", want, s)
		}
	}
	if strings.Contains(s, "force-removed") {
		t.Errorf("dialog warns of force removal for stopped containers:\n%s", s)
	}
	e.press("y")
	e.waitStatus("delete 2 containers: removed 2 containers")
	opts := docker.ContainerRemoveOptions{Force: false, RemoveVolumes: false}
	for _, c := range f.CallsTo(dockerfake.MethodContainerRemove) {
		if got := c.Args[1].(docker.ContainerRemoveOptions); got != opts {
			t.Errorf("remove %s with %+v, want %+v", c.Args[0], got, opts)
		}
	}
	checkCalls(t, f, map[dockerfake.Method][]string{
		dockerfake.MethodContainerStop:   sortedIDs(ids["web"], ids["db"]),
		dockerfake.MethodContainerRemove: sortedIDs(ids["web"], ids["db"]),
	})
	e.until("marks dropped with the containers", func() bool { m, _ := e.root().Marks(); return m == 0 })
}

// Spec "Delete marked containers": force per container, from its state.
func TestBulkDeleteForcePerState(t *testing.T) {
	f, ids := sample()
	ids["flaky"] = f.AddContainer(ctr(cid(4), "flaky", "app", stRestarting, "Restarting (1) 2 seconds ago"))
	ids["fresh"] = f.AddContainer(ctr(cid(5), "fresh", "app", stCreated, "Created"))
	e := bulkEnv(t, f, 30, "web", "old", "frozen", "flaky", "fresh")
	e.press("d")
	e.until("dialog", func() bool { return strings.Contains(e.screen(), "Delete 5 containers?") })
	s := e.dialogJoined()
	if want := "3 are running, paused or restarting and will be force-removed (killed, then removed): flaky, frozen, web."; !strings.Contains(s, want) {
		t.Errorf("dialog lacks %q:\n%s", want, s)
	}
	e.press("y")
	e.waitStatus("delete 5 containers: removed 5 containers")
	wantForce := map[string]bool{ids["web"]: true, ids["frozen"]: true, ids["flaky"]: true, ids["old"]: false, ids["fresh"]: false}
	calls := f.CallsTo(dockerfake.MethodContainerRemove)
	if len(calls) != len(wantForce) {
		t.Fatalf("%d ContainerRemove calls, want %d", len(calls), len(wantForce))
	}
	for _, c := range calls {
		id := c.Args[0].(string)
		want := docker.ContainerRemoveOptions{Force: wantForce[id], RemoveVolumes: false}
		if got := c.Args[1].(docker.ContainerRemoveOptions); got != want {
			t.Errorf("remove %s with %+v, want %+v", id, got, want)
		}
	}
}

// Spec "One marked row": the dialog is about the marked container, not
// the selected one.
func TestBulkDeleteOneMarked(t *testing.T) {
	f, ids := sample()
	e := bulkEnv(t, f, 16, "web")
	e.selectRow("old")
	e.press("d")
	e.until("dialog", func() bool { return strings.Contains(e.screen(), "Delete 1 container?") })
	s := e.dialogJoined()
	for _, want := range []string{"web running", "web is running and will be force-removed (killed, then removed).", "Its volumes are kept."} {
		if !strings.Contains(s, want) {
			t.Errorf("dialog lacks %q:\n%s", want, s)
		}
	}
	e.press("y")
	e.waitStatus("delete 1 container: removed 1 container")
	checkCalls(t, f, map[dockerfake.Method][]string{dockerfake.MethodContainerRemove: {ids["web"]}})
}

// Spec "Long list".
func TestBulkDeleteLongList(t *testing.T) {
	f := dockerfake.New()
	for i := range 25 {
		f.AddContainer(ctr(fmt.Sprintf("%064x", i+1), fmt.Sprintf("c%02d", i), "alpine", stExited, "Exited (0)"))
	}
	e := newEnv(t, f, 100, 30)
	e.press("a", "ctrl+a")
	wantMarks(t, "ctrl+a", e.root(), 25, 0)
	e.press("d")
	e.until("dialog", func() bool { return strings.Contains(e.screen(), "Delete 25 containers?") })
	s := e.dialogJoined()
	for i := range 10 {
		if want := fmt.Sprintf("c%02d exited", i); !strings.Contains(s, want) {
			t.Errorf("dialog lacks %q", want)
		}
	}
	if strings.Contains(s, "c10 exited") {
		t.Error("dialog lists an 11th container")
	}
	if !strings.Contains(s, "… and 15 more") || !strings.Contains(s, "Their volumes are kept.") {
		t.Errorf("dialog:\n%s", s)
	}
	e.press("y")
	e.waitStatus("delete 25 containers: removed 25 containers")
	if n := len(f.CallsTo(dockerfake.MethodContainerRemove)); n != 25 {
		t.Errorf("%d ContainerRemove calls, want 25", n)
	}
}

// Spec "Cancelled".
func TestBulkDeleteCancelled(t *testing.T) {
	f, _ := sample()
	e := bulkEnv(t, f, 16, "web", "db", "old")
	e.press("d")
	e.until("dialog", func() bool { return strings.Contains(e.screen(), "Delete 3 containers?") })
	e.press("n")
	e.settle()
	wantNoActions(t, "cancelled", f)
	wantMarks(t, "cancelled", e.root(), 3, 0)
}

// Spec "Already gone": a container removed by another client after the
// dialog opened is counted as already gone, not as failed.
func TestBulkDeleteAlreadyGone(t *testing.T) {
	f, ids := sample()
	e := bulkEnv(t, f, 16, "web", "old")
	e.press("d")
	e.until("dialog", func() bool { return strings.Contains(e.screen(), "Delete 2 containers?") })
	if !f.RemoveContainer(ids["old"]) {
		t.Fatal("old not removed")
	}
	e.settle()
	e.press("y")
	e.waitStatus("delete 2 containers: removed 1 container, 1 already gone")
	checkCalls(t, f, map[dockerfake.Method][]string{
		dockerfake.MethodContainerRemove: sortedIDs(ids["web"], ids["old"]),
	})
}

// A removal the engine refuses is reported as failed, naming it, while the
// others are still removed.
func TestBulkDeletePartialFailure(t *testing.T) {
	f, ids := sample()
	e := bulkEnv(t, f, 16, "web", "old")
	f.FailFor(dockerfake.MethodContainerRemove, ids["old"], cerrdefs.ErrConflict.WithMessage("removal in progress"))
	e.press("d")
	e.until("dialog", func() bool { return strings.Contains(e.screen(), "Delete 2 containers?") })
	e.press("y")
	e.waitStatus("✗ delete 2 containers: 1 removed, 1 failed (old): old: removal in progress")
}

// Spec "Bulk footer hints".
func TestBulkFooterHints(t *testing.T) {
	for _, tc := range []struct {
		name  string
		marks []string
		want  []string // the s, p, r and d hints, "-" prefixed when hidden
	}{
		// Scenario "Stop count": web and db running, old exited.
		{"stop count", []string{"web", "db", "old"}, []string{"s stop 2", "p pause 2", "r restart 3", "d delete 3"}},
		{"start count", []string{"old"}, []string{"s start 1", "-p unpause 1", "r restart 1", "d delete 1"}},
		// Scenario "Paused only".
		{"paused only", []string{"frozen"}, []string{"-s start 1", "p unpause 1", "-r restart 1", "d delete 1"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, _ := sample()
			e := bulkEnv(t, f, 14, tc.marks...)
			e.selectRow("web") // a running selected row must not drive the hints
			kh := e.root().KeyHelp()
			var got []string
			for _, k := range []string{"s", "p", "r", "d"} {
				got = append(got, helpEntries([]key.Binding{findHelp(t, kh, k)})[0])
			}
			// Disabled hints keep whatever label they had; only their state
			// matters, so compare those by key.
			for i := range got {
				if strings.HasPrefix(tc.want[i], "-") {
					if !strings.HasPrefix(got[i], "-") {
						t.Errorf("hint %q enabled, want hidden", got[i])
					}
					continue
				}
				if got[i] != tc.want[i] {
					t.Errorf("hint %q, want %q", got[i], tc.want[i])
				}
			}
			// Keys that ignore marks follow the selected row.
			if b := findHelp(t, kh, "x"); !b.Enabled() {
				t.Error("x shell hidden with web selected")
			}
		})
	}
}

// Spec "Footer without marks", and every mark hidden: the hints follow the
// selected row exactly as before.
func TestBulkFooterWithoutListedMarks(t *testing.T) {
	f, _ := sample()
	e := newEnv(t, f, 100, 14)
	e.selectRow("web")
	before := helpEntries(e.root().KeyHelp())
	footer := e.footer()

	e.selectRow("db")
	e.press("space")
	e.applyFilter("web")
	wantMarks(t, "hidden", e.root(), 1, 1)
	e.selectRow("web")
	if got := helpEntries(e.root().KeyHelp()); !slices.Equal(got, before) {
		t.Errorf("with every mark hidden, KeyHelp =\n  %q\nwant\n  %q", got, before)
	}
	e.press("esc", "esc") // clear the filter, then the marks
	wantMarks(t, "cleared", e.root(), 0, 0)
	e.selectRow("web")
	if got := helpEntries(e.root().KeyHelp()); !slices.Equal(got, before) {
		t.Errorf("after clearing, KeyHelp =\n  %q\nwant\n  %q", got, before)
	}
	if got := e.footer(); got != footer {
		t.Errorf("footer = %q, want %q", got, footer)
	}
}

func TestBulkContainersGolden(t *testing.T) {
	f, _ := sample()
	e := newEnv(t, f, 100, 10)
	for _, n := range []string{"db", "frozen", "web"} {
		e.selectRow(n)
		e.press("space")
	}
	e.selectRow("frozen")
	checkGolden(t, "containers_marked_100x10.golden", e.screen())

	e.applyFilter("web")
	checkGolden(t, "containers_marked_filtered_100x10.golden", e.screen())
}

// dialogJoined is dialogText with a line wrapped after a hyphen joined
// back without a space, so checks do not depend on where text wraps.
func (e *env) dialogJoined() string { return strings.ReplaceAll(e.dialogText(), "- ", "-") }

// sortedIDs returns ids sorted, as calledIDs reports them.
func sortedIDs(ids ...string) []string {
	slices.Sort(ids)
	return ids
}

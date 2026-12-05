package views

import (
	"slices"
	"strings"
	"testing"

	"github.com/moby/moby/api/types/container"

	"github.com/alexnakagama/drydock/internal/docker/dockerfake"
	settings "github.com/alexnakagama/drydock/internal/prefs"
	"github.com/alexnakagama/drydock/internal/store"
	"github.com/alexnakagama/drydock/internal/ui/uitest"
)

// rowNames returns the names of the rows on screen, top to bottom.
func (e *env) rowNames() []string {
	var names []string
	content := e.content()
	if len(content) < 2 {
		return nil
	}
	for _, l := range content[1:] { // the first line holds the column titles
		if f := rowFields(l); len(f) > 0 {
			names = append(names, f[0])
		}
	}
	return names
}

// waitOrder waits until the rows on screen are listed as want.
func (e *env) waitOrder(what string, want ...string) {
	e.t.Helper()
	e.until(what, func() bool { return slices.Equal(e.rowNames(), want) })
}

// selectedName returns the name of the top containers view's selected
// container, or "".
func (e *env) selectedName() string {
	c, ok := e.topContainers().selected()
	if !ok {
		return ""
	}
	return store.ContainerName(c)
}

func checkIndicators(t *testing.T, what string, v *containersView, want ...string) {
	t.Helper()
	if got := v.Indicators(); !slices.Equal(got, want) {
		t.Errorf("%s: indicators %q, want %q", what, got, want)
	}
}

// Spec "Live re-sorting": the rows re-sort when a stats batch changes the
// order, and the selection stays on the container that moved.
func TestContainersSortLiveResort(t *testing.T) {
	f := dockerfake.New()
	api := f.AddContainer(ctr(cid(0), "api", "app", container.StateRunning, "Up"))
	worker := f.AddContainer(ctr(cid(1), "worker", "app", container.StateRunning, "Up"))
	e := newEnv(t, f, 120, 12)
	e.press("o")
	e.waitStreams(2)

	f.SetStats(api, statsSample(41.2, 100*mib, gib))
	f.SetStats(worker, statsSample(38, 100*mib, gib))
	// The name order is api, worker too, so wait for the values themselves.
	e.until("first samples", func() bool {
		a, _ := e.statsCellsOf("api")
		w, _ := e.statsCellsOf("worker")
		return a == "41.2%" && w == "38.0%"
	})
	if got, want := e.rowNames(), []string{"api", "worker"}; !slices.Equal(got, want) {
		t.Fatalf("rows %q, want %q", got, want)
	}
	e.selectRow("api")

	f.SetStats(worker, statsSample(60, 100*mib, gib))
	e.waitOrder("worker above api", "worker", "api")
	if got := e.selectedName(); got != "api" {
		t.Errorf("selected %q after api moved, want api", got)
	}
	if r, ok := e.root().table.Selected(); !ok || r.Key != api {
		t.Errorf("selected row %+v, want api's", r)
	}
}

// A snapshot puts a new container in its sorted place at once, without
// waiting for a stats batch.
func TestContainersSortSnapshotKeepsOrder(t *testing.T) {
	f := dockerfake.New()
	busy := f.AddContainer(ctr(cid(0), "zeta", "app", container.StateRunning, "Up"))
	e := newEnv(t, f, 120, 12)
	e.press("o")
	e.waitStreams(1)
	f.SetStats(busy, statsSample(50, 100*mib, gib))
	e.until("zeta value", func() bool { cpu, _ := e.statsCellsOf("zeta"); return cpu == "50.0%" })

	// alpha has no sample yet, so it is listed after zeta despite its name.
	f.AddContainer(ctr(cid(1), "alpha", "app", container.StateRunning, "Up"))
	e.until("alpha listed", func() bool { return e.rowOf("alpha") != "" })
	if got, want := e.rowNames(), []string{"zeta", "alpha"}; !slices.Equal(got, want) {
		t.Errorf("rows %q, want %q", got, want)
	}
}

// Spec "Stats sort cycle": o cycles name → CPU → MEM → name, turning stats
// on when it leaves name, and the hint names the next order.
func TestContainersSortCycle(t *testing.T) {
	f, ids := sample()
	e := newEnv(t, f, 200, 30)
	e.settle()
	v := e.root()
	if ft := e.footer(); !strings.Contains(ft, " t  stats   o  sort cpu") {
		t.Errorf("startup footer %q, want t stats then o sort cpu", ft)
	}
	checkIndicators(t, "startup", v, "running")
	e.wantMarker("startup", "NAME", markerAsc)
	if f.StatsStreams() != 0 {
		t.Fatal("stats read at startup")
	}

	// name → CPU: stats turn on and the subscription starts.
	e.press("o")
	if !e.prefs.Stats || !v.statsCols || e.prefs.ContainersSort != sortByCPU || v.sortApplied != sortByCPU {
		t.Fatalf("after o: stats %v/%v, sort %v/%v, want stats on and CPU", e.prefs.Stats, v.statsCols, e.prefs.ContainersSort, v.sortApplied)
	}
	e.waitStreams(2)
	if got, want := e.headerTitles(), []string{"NAME", "IMAGE", "STATUS", "CPU", "MEM"}; !slices.Equal(got, want) {
		t.Errorf("columns %q, want %q", got, want)
	}
	if ft := e.footer(); !strings.Contains(ft, " t  ports   o  sort mem") {
		t.Errorf("CPU footer %q, want t ports then o sort mem", ft)
	}
	if p := e.pills(); !uitest.HasPills(p, "stats") || slices.ContainsFunc(p, func(s string) bool { return strings.HasPrefix(s, "sort") }) {
		t.Errorf("CPU pills %q, want stats and no sort pill", p)
	}
	e.wantMarker("CPU", "CPU", markerDesc)
	// web uses less CPU but more memory than db.
	f.SetStats(ids["web"], statsSample(1, 900*mib, 2*gib))
	f.SetStats(ids["db"], statsSample(30, 10*mib, 2*gib))
	e.waitOrder("CPU order", "db", "web", "frozen")

	// CPU → MEM.
	e.press("o")
	if e.prefs.ContainersSort != sortByMem || !e.prefs.Stats {
		t.Fatalf("after o o: sort %v stats %v, want MEM with stats on", e.prefs.ContainersSort, e.prefs.Stats)
	}
	e.waitOrder("MEM order", "web", "db", "frozen")
	if ft := e.footer(); !strings.Contains(ft, " o  sort name") {
		t.Errorf("MEM footer %q, want o sort name", ft)
	}
	checkIndicators(t, "MEM", v, "running", "stats")
	e.wantMarker("MEM", "MEM", markerDesc)

	// MEM → name: stats stay on and the subscription stays open.
	e.press("o")
	if e.prefs.ContainersSort != sortByName || !e.prefs.Stats || !v.statsCols {
		t.Fatalf("after o o o: sort %v stats %v/%v, want name with stats on", e.prefs.ContainersSort, e.prefs.Stats, v.statsCols)
	}
	e.waitOrder("name order", "db", "frozen", "web")
	if ft := e.footer(); !strings.Contains(ft, " t  ports   o  sort cpu") {
		t.Errorf("name footer %q, want t ports then o sort cpu", ft)
	}
	checkIndicators(t, "name with stats", v, "running", "stats")
	e.wantMarker("name with stats", "NAME", markerAsc)
	e.settle()
	if n := f.StatsStreams(); n != 2 {
		t.Errorf("%d stats streams after cycling back to name, want 2", n)
	}

	// Help lists o.
	e.press("?")
	if s := e.screen(); !hasHelpEntry(s, "o", "sort cpu") {
		t.Errorf("help lacks o:\n%s", s)
	}
}

// The sort is not a pill: the header shows stats and the filter only, and
// the sorted title carries the marker.
func TestContainersSortIndicatorBeforeFilter(t *testing.T) {
	f, _ := sample()
	e := newEnv(t, f, 200, 12)
	e.press("o", "/")
	e.typeText("web")
	e.press("enter")
	checkIndicators(t, "CPU with a filter", e.root(), "running", "stats", "/web")
	if p := e.pills(); !uitest.HasPills(p, "stats", "/web") {
		t.Errorf("pills %q, want stats, /web", p)
	}
	e.wantMarker("CPU with a filter", "CPU", markerDesc)
}

// Spec "Turn stats off while sorted by CPU".
func TestContainersSortResetByStatsOff(t *testing.T) {
	f, ids := sample()
	e := newEnv(t, f, 200, 12)
	e.press("o")
	e.waitStreams(2)
	f.SetStats(ids["web"], statsSample(50, mib, gib))
	f.SetStats(ids["db"], statsSample(10, mib, gib))
	e.waitOrder("CPU order", "web", "db", "frozen")

	e.press("t")
	if e.prefs.Stats || e.prefs.ContainersSort != sortByName || e.root().sortApplied != sortByName {
		t.Fatalf("after t: stats %v sort %v/%v, want stats off and name", e.prefs.Stats, e.prefs.ContainersSort, e.root().sortApplied)
	}
	if got, want := e.rowNames(), []string{"db", "frozen", "web"}; !slices.Equal(got, want) {
		t.Errorf("rows %q after t, want name order %q", got, want)
	}
	checkIndicators(t, "stats off", e.root(), "running")
	if ft := e.footer(); !strings.Contains(ft, " t  stats   o  sort cpu") {
		t.Errorf("footer %q, want t stats then o sort cpu", ft)
	}
	e.waitStreams(0)

	// Turning stats back on keeps the name order.
	e.press("t")
	if e.prefs.ContainersSort != sortByName {
		t.Errorf("t turned the sort back to %v", e.prefs.ContainersSort)
	}
}

// With the filter input focused, o is typed into the filter.
func TestContainersSortKeyTypedInFilter(t *testing.T) {
	f, _ := sample()
	e := newEnv(t, f, 120, 12)
	e.press("/", "o")
	if e.prefs.Stats || e.prefs.ContainersSort != sortByName {
		t.Error("o changed the sort while typing a filter")
	}
	if got := e.root().table.Filter(); got != "o" {
		t.Errorf("filter %q, want o", got)
	}
}

// Spec "Drill-down keeps the sort": an image's containers open sorted by
// CPU, with stats.
func TestContainersSortImageDrillDown(t *testing.T) {
	f := imageSample()
	e := newEnv(t, f, 200, 14)
	e.press("o")
	e.command("images")
	e.selectImage("nginx:1.27")
	e.press("enter")
	e.until("drill-down", func() bool { return strings.Contains(e.location(), "nginx:1.27 > containers") })
	e.wantMarker("drill-down", "CPU", markerDesc)
	if got := e.headerTitles(); !slices.Contains(got, "CPU") {
		t.Errorf("drill-down columns %q, want stats", got)
	}
	// Before web's first sample both rows show -, in name order; then web
	// has a value and old, which has exited, still shows - and comes last.
	if got, want := e.rowNames(), []string{"old", "web"}; !slices.Equal(got, want) {
		t.Errorf("drill-down rows %q before any sample, want %q", got, want)
	}
	e.waitStreams(1)
	f.SetStats(cid(0), statsSample(5, mib, gib)) // web
	e.waitOrder("web first", "web", "old")
}

// A sort changed in a drill-down applies to the root view revealed by Esc,
// which re-sorts though its layout did not change.
func TestContainersSortChangedInDrillDown(t *testing.T) {
	f, ids := sample()
	e := newEnv(t, f, 200, 12)
	e.press("o") // CPU, stats on
	e.waitStreams(2)

	dv := NewFilteredContainers(e.st, e.root().snap, e.prefs, []string{"x", "containers"}, "none",
		func(container.Summary) bool { return true }).(*containersView)
	e.pushed = append(e.pushed, dv)
	e.push(dv)
	if dv.sortApplied != sortByCPU {
		t.Fatalf("drill-down sort %v, want CPU", dv.sortApplied)
	}
	e.press("o") // MEM
	if e.prefs.ContainersSort != sortByMem || dv.sortApplied != sortByMem {
		t.Fatalf("drill-down o: sort %v/%v, want MEM", e.prefs.ContainersSort, dv.sortApplied)
	}
	if root := e.root(); root.sortApplied != sortByCPU {
		t.Errorf("hidden root re-sorted to %v before it was shown", root.sortApplied)
	}

	e.press("esc")
	e.pushed = nil
	e.until("root shown", func() bool { return e.location() == "drydock > containers" })
	root := e.root()
	if root.sortApplied != sortByMem {
		t.Errorf("root sort %v after Esc, want MEM", root.sortApplied)
	}
	e.wantMarker("root", "MEM", markerDesc)
	e.waitStreams(2)
	f.SetStats(ids["web"], statsSample(1, 900*mib, 2*gib))
	f.SetStats(ids["db"], statsSample(30, 10*mib, 2*gib))
	e.waitOrder("MEM order in the root", "web", "db", "frozen")
}

// Turning stats on with o in a drill-down applies the layout and the sort
// to the root view revealed by Esc.
func TestContainersSortDrillDownTurnsStatsOn(t *testing.T) {
	f, _ := sample()
	e := newEnv(t, f, 200, 12)
	dv := NewFilteredContainers(e.st, e.root().snap, e.prefs, []string{"x", "containers"}, "none",
		func(container.Summary) bool { return true }).(*containersView)
	e.pushed = append(e.pushed, dv)
	e.push(dv)
	e.press("o")
	e.press("esc")
	e.pushed = nil
	e.until("root shown", func() bool { return e.location() == "drydock > containers" })
	if root := e.root(); !root.statsCols || root.sortApplied != sortByCPU {
		t.Errorf("root stats %v sort %v, want stats on and CPU", root.statsCols, root.sortApplied)
	}
	e.waitStreams(2)
}

// Spec "Reopening keeps the sort".
func TestContainersSortReopened(t *testing.T) {
	f, _ := sample()
	e := newEnv(t, f, 200, 12)
	first := e.root()
	e.press("o", "o")
	e.command("images")
	e.command("containers")
	v := e.root()
	if v == first {
		t.Fatal(":containers did not open a new view")
	}
	if !v.statsCols || v.sortApplied != sortByMem {
		t.Errorf("reopened view stats %v sort %v, want stats on and MEM", v.statsCols, v.sortApplied)
	}
	e.wantMarker("reopened", "MEM", markerDesc)
}

// A view whose layout lags behind prefs never sorts on columns it does
// not show.
func TestContainersEffectiveSortFollowsLayout(t *testing.T) {
	v := &containersView{prefs: &Prefs{Stats: true, ContainersSort: sortByMem}}
	if got := v.effectiveSort(); got != sortByName {
		t.Errorf("ports layout: effective sort %v, want name", got)
	}
	v.statsCols = true
	if got := v.effectiveSort(); got != sortByMem {
		t.Errorf("stats layout: effective sort %v, want MEM", got)
	}
}

func TestContainersSortNextAndLabel(t *testing.T) {
	t.Parallel()
	n := len(containerSortSettings)
	for _, tt := range []struct {
		o     sortState
		next  sortState
		label string
	}{
		{sortByName, sortByCPU, "name"},
		{sortByCPU, sortByMem, "cpu"},
		{sortByMem, sortByName, "mem"},
		{sortState{col: 99}, sortByCPU, "name"},
		{sortState{col: -1}, sortByCPU, "name"},
		{sortState{col: containerColCPU, reverse: true}, sortByMem, "cpu"},
	} {
		if got := tt.o.next(n); got != tt.next {
			t.Errorf("%+v.next() = %+v, want %+v", tt.o, got, tt.next)
		}
		if got := containerSortSettings[tt.o.valid(n).col]; got != tt.label {
			t.Errorf("%+v label = %q, want %q", tt.o, got, tt.label)
		}
	}
}

// The CPU-sorted stats layout at 100 columns: the rows with a value first,
// largest first, then the paused and exited rows in name order.
func TestContainersSortGolden(t *testing.T) {
	f, ids := sample()
	e := newEnv(t, f, 100, 10)
	e.press("a", "o")
	e.waitStreams(2)
	f.SetStats(ids["web"], statsSample(1600, mibs(999.9), 15*gib+532*mib))
	f.SetStats(ids["db"], statsSample(12.5, mibs(512.3), 2*gib))
	e.waitOrder("CPU order", "web", "db", "frozen", "old")
	// The order alone does not prove db's sample has arrived: without a
	// value db still sorts second, by name, ahead of frozen and old. Wait
	// for both samples to be shown (CPU and MEM come in the same sample).
	e.until("both samples shown", func() bool {
		return strings.Contains(e.rowOf("web"), "1600.0%") && strings.Contains(e.rowOf("db"), "12.5%")
	})
	checkGolden(t, "containers_stats_sort_cpu_100x10.golden", e.screen())
}

// wantMarker checks that the table's header marks title as the sorted
// column, with marker.
func (e *env) wantMarker(what, title, marker string) {
	e.t.Helper()
	hd := e.content()[0]
	if n := strings.Count(hd, markerAsc) + strings.Count(hd, markerDesc); n != 1 || !strings.Contains(hd, " "+title+" "+marker) {
		e.t.Errorf("%s: want exactly one sort marker, on %q: %q; header %q", what, title, marker, hd)
	}
}

// Spec "Reversing the order" for containers: O flips the direction, shows it
// in the marker, saves it, and `o` then starts the next column again in its
// natural direction.
func TestContainersReverseKey(t *testing.T) {
	path := stateFile(t)
	f, _ := sample()
	e, saver := startSaved(t, f, 220, 12, path)
	e.waitOrder("name order", "db", "frozen", "web")

	e.press("O")
	e.waitOrder("name Z to A", "web", "frozen", "db")
	e.wantMarker("reversed name", "NAME", markerDesc)
	e.waitSaved(path, settings.Settings{Sort: settings.SortName, SortReverse: true})
	if ft := e.footer(); !strings.Contains(ft, "o  sort cpu   O  reverse") {
		t.Errorf("footer %q, want o sort cpu then O reverse", ft)
	}
	if e.prefs.Stats {
		t.Error("O turned stats on")
	}

	e.press("O")
	e.waitOrder("name A to Z again", "db", "frozen", "web")
	e.wantMarker("reversed twice", "NAME", markerAsc)

	// o starts the next column in its natural direction, from a reversed one.
	e.press("O", "o")
	if want := (sortState{col: containerColCPU}); e.prefs.ContainersSort != want {
		t.Errorf("sort after O o = %+v, want %+v", e.prefs.ContainersSort, want)
	}
	e.wantMarker("CPU after a reversed name", "CPU", markerDesc)
	e.press("O")
	e.wantMarker("reversed CPU", "CPU", markerAsc)
	e.waitSaved(path, settings.Settings{Stats: true, Sort: settings.SortCPU, SortReverse: true})
	e.quitSaved(saver)

	// Spec "Reversed MEM back to name": the cycle resets the direction.
	e2, _ := startSaved(t, f, 220, 12, path)
	e2.wantMarker("restored", "CPU", markerAsc)
	e2.press("o")
	e2.wantMarker("reversed CPU to MEM", "MEM", markerDesc)
	e2.press("O", "o")
	if want := (sortState{col: containerColName}); e2.prefs.ContainersSort != want {
		t.Errorf("reversed MEM then o = %+v, want name A to Z", e2.prefs.ContainersSort)
	}
	e2.wantMarker("reversed MEM back to name", "NAME", markerAsc)
}

// Spec "Turn stats off while sorted by name reversed": t leaves a name
// order alone, whatever its direction.
func TestContainersStatsOffKeepsReversedName(t *testing.T) {
	f, _ := sample()
	e := newEnv(t, f, 200, 12)
	e.press("t", "O")
	e.waitOrder("name Z to A", "web", "frozen", "db")
	e.press("t")
	if e.prefs.Stats || e.prefs.ContainersSort != (sortState{reverse: true}) {
		t.Fatalf("after t: stats %v sort %+v, want stats off and name Z to A", e.prefs.Stats, e.prefs.ContainersSort)
	}
	e.waitOrder("still Z to A", "web", "frozen", "db")
	e.wantMarker("stats off", "NAME", markerDesc)
}

// Turning stats off while sorted by CPU, reversed, goes back to name A→Z,
// not Z→A (the reverse flag belongs to the CPU order).
func TestContainersStatsOffResetsReversedCPU(t *testing.T) {
	f, _ := sample()
	e := newEnv(t, f, 200, 12)
	e.press("o", "O", "t")
	if e.prefs.Stats || e.prefs.ContainersSort != (sortState{}) {
		t.Fatalf("after t: stats %v sort %+v, want stats off and name A to Z", e.prefs.Stats, e.prefs.ContainersSort)
	}
	e.waitOrder("name order", "db", "frozen", "web")
	e.wantMarker("stats off", "NAME", markerAsc)
}

// Spec "Direction kept": a project's drill-down opens in the direction
// chosen in the root view.
func TestContainersDirectionKeptInProjectDrillDown(t *testing.T) {
	e := newEnv(t, projectSample(), 200, 14)
	e.press("O")
	e.command("projects")
	e.selectProject("myapp")
	e.press("enter")
	e.until("drill-down", func() bool { return strings.Contains(e.location(), "myapp > containers") })
	if got := e.topContainers().prefs.ContainersSort; got != (sortState{reverse: true}) {
		t.Fatalf("drill-down sort %+v, want name Z to A", got)
	}
	e.wantMarker("drill-down", "NAME", markerDesc)
	names := e.rowNames()
	if !slices.IsSortedFunc(names, func(a, b string) int { return strings.Compare(b, a) }) {
		t.Errorf("drill-down rows %q are not in Z to A order", names)
	}
	if len(names) < 2 {
		t.Errorf("drill-down rows %q, want several", names)
	}
}

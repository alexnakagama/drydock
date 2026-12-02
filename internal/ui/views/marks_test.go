package views

import (
	"slices"
	"strings"
	"testing"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/network"
	"github.com/moby/moby/api/types/volume"

	"github.com/alexnakagama/drydock/internal/docker/dockerfake"
	"github.com/alexnakagama/drydock/internal/store"
	"github.com/alexnakagama/drydock/internal/ui"
	"github.com/alexnakagama/drydock/internal/ui/components"
)

// Tests of marking rows in the containers, images, volumes and networks
// views (spec bulk-selection), driven through the real root model.

// markedRowNames returns the first cell of every listed row that shows the
// mark glyph, top to bottom.
func (e *env) markedRowNames() []string {
	var out []string
	for _, l := range e.content() {
		if !strings.HasPrefix(l, "▌✓") && !strings.HasPrefix(l, " ✓") {
			continue
		}
		if f := rowFields(l); len(f) > 0 {
			out = append(out, f[0])
		}
	}
	return out
}

// wantMarked checks the rows on screen that show the mark glyph.
func (e *env) wantMarked(what string, want ...string) {
	e.t.Helper()
	if got := e.markedRowNames(); !slices.Equal(got, want) {
		e.t.Errorf("%s: marked rows %q, want %q; screen:\n%s", what, got, want, e.screen())
	}
}

// wantMarks checks a view's marked and hidden counts.
func wantMarks(t *testing.T, what string, v ui.Marker, marked, hidden int) {
	t.Helper()
	if m, h := v.Marks(); m != marked || h != hidden {
		t.Errorf("%s: Marks() = (%d, %d), want (%d, %d)", what, m, h, marked, hidden)
	}
}

// applyFilter types a filter and applies it, leaving the input.
func (e *env) applyFilter(text string) {
	e.t.Helper()
	e.press("/")
	e.typeText(text)
	e.press("enter")
}

// nginxImageID is the image ID ctr gives containers of an nginx image.
var nginxImageID = "sha256:" + strings.Repeat("n", 64)

// usesNginx is a drill-down predicate: the containers of the nginx image.
func usesNginx(c container.Summary) bool { return c.ImageID == nginxImageID }

// Spec "Mark and move down", "Unmark", "Last row", "Mark all", "Unmark
// all" and "Partly marked" in the root containers view, which lists db,
// frozen and web while running-only.
func TestContainersMarkRoot(t *testing.T) {
	f, _ := sample()
	e := newEnv(t, f, 100, 12)
	e.selectRow("db")

	e.press("space")
	e.wantMarked("space on db", "db")
	if got := e.selectedName(); got != "frozen" {
		t.Errorf("selected %q after space, want frozen", got)
	}
	if pos := e.positionLine(); !strings.HasSuffix(pos, "2/3 · 1 marked") {
		t.Errorf("position: %q", pos)
	}

	e.press("space", "space")
	e.wantMarked("space on frozen and web", "db", "frozen", "web")
	if got := e.selectedName(); got != "web" {
		t.Errorf("selected %q after space on the last row, want web", got)
	}

	e.press("space")
	e.wantMarked("space on marked web", "db", "frozen")

	e.press("ctrl+a")
	e.wantMarked("ctrl+a partly marked", "db", "frozen", "web")
	e.press("ctrl+a")
	e.wantMarked("ctrl+a all marked")
	wantMarks(t, "after unmark all", e.root(), 0, 0)
	if pos := e.positionLine(); strings.Contains(pos, "marked") {
		t.Errorf("position %q still shows a marked count", pos)
	}
}

// Spec "Mark all" under a filter: only the listed rows are marked.
func TestContainersMarkAllListedOnly(t *testing.T) {
	f, _ := sample()
	e := newEnv(t, f, 100, 12)
	e.press("a")
	e.applyFilter("re") // frozen (redis) and db (postgres)
	e.press("ctrl+a")
	wantMarks(t, "ctrl+a under filter", e.root(), 2, 0)
	e.wantMarked("ctrl+a under filter", "db", "frozen")
	e.press("esc")
	wantMarks(t, "filter cleared", e.root(), 2, 0)
	e.wantMarked("filter cleared", "db", "frozen")
}

// Spec "Marking in a drill-down", "Drill-down does not share marks", "Esc
// with filter and marks" and "Back from a drill-down".
func TestContainersMarkDrillDownAndEsc(t *testing.T) {
	f := dockerfake.New()
	f.AddContainer(ctr(cid(0), "web", "nginx:1.27", container.StateRunning, "Up"))
	f.AddContainer(ctr(cid(1), "web-old", "nginx:1.27", container.StateExited, "Exited (0)"))
	f.AddContainer(ctr(cid(2), "db", "postgres:16", container.StateRunning, "Up"))
	e := newEnv(t, f, 100, 12)
	e.selectRow("web")
	e.press("space")
	e.wantMarked("root", "web")

	dd := newContainersView(e.st, e.root().snap, e.prefs, []string{"nginx:1.27", "containers"}, "none", usesNginx, e.execEnv)
	e.pushed = append(e.pushed, dd)
	e.push(dd)
	e.wantMarked("drill-down opened")
	wantMarks(t, "drill-down opened", dd, 0, 0)

	// The drill-down lists web and web-old; mark both, then filter to one.
	e.press("ctrl+a")
	e.wantMarked("drill-down ctrl+a", "web", "web-old")
	e.applyFilter("old")
	wantMarks(t, "filtered", dd, 2, 1)
	if pos := e.positionLine(); !strings.HasSuffix(pos, "1/1 of 2 · 2 marked, 1 hidden") {
		t.Errorf("position: %q", pos)
	}

	e.press("esc")
	if dd.table.Filter() != "" {
		t.Errorf("first esc left filter %q", dd.table.Filter())
	}
	wantMarks(t, "first esc", dd, 2, 0)

	e.press("esc")
	wantMarks(t, "second esc", dd, 0, 0)
	if h := e.location(); !strings.Contains(h, "nginx:1.27 > containers") {
		t.Errorf("second esc left the drill-down: location %q", h)
	}

	e.press("esc")
	if h := e.location(); strings.Contains(h, "nginx:1.27") {
		t.Errorf("third esc stayed in the drill-down: location %q", h)
	}
	wantMarks(t, "root revealed", e.root(), 1, 0)
	e.wantMarked("root revealed", "web")

	// At the root, Esc clears the marks and then does nothing.
	e.press("esc")
	wantMarks(t, "esc at the root", e.root(), 0, 0)
	e.press("esc")
	if h := e.location(); !strings.HasPrefix(h, "drydock > containers") {
		t.Errorf("esc at the root: location %q", h)
	}
}

// Spec "Survives a state change", the `a` toggle, the stats toggle and
// "Resource removed".
func TestContainersMarksFollowContainer(t *testing.T) {
	f := dockerfake.New()
	f.AddContainer(ctr(cid(0), "api", "app", container.StateRunning, "Up"))
	web := f.AddContainer(ctr(cid(1), "web", "nginx", container.StateRunning, "Up"))
	e := newEnv(t, f, 100, 12)
	e.selectRow("web")
	e.press("space")
	e.wantMarked("marked", "web")

	// web stops: the running-only mode hides it, but it stays marked.
	f.AddContainer(ctr(web, "web", "nginx", container.StateExited, "Exited (0)"))
	e.until("web hidden", func() bool { return e.rowOf("web") == "" })
	wantMarks(t, "web stopped and hidden", e.root(), 1, 1)
	if pos := e.positionLine(); !strings.HasSuffix(pos, "· 1 marked, 1 hidden") {
		t.Errorf("position: %q", pos)
	}

	e.press("a")
	e.wantMarked("shown by a", "web")
	e.press("t")
	e.wantMarked("stats on", "web")
	e.press("t")
	e.wantMarked("stats off", "web")

	// Removed: the mark goes, and a container recreated under the same name
	// has a new ID and is not marked.
	f.RemoveContainer(web)
	e.until("web gone", func() bool { return e.rowOf("web") == "" })
	wantMarks(t, "web removed", e.root(), 0, 0)
	f.AddContainer(ctr(cid(5), "web", "nginx", container.StateExited, "Exited (0)"))
	e.until("web recreated", func() bool { return e.rowOf("web") != "" })
	e.wantMarked("web recreated")
	wantMarks(t, "web recreated", e.root(), 0, 0)
}

// Spec "Survives re-sorting": a stats refresh moves a marked row under the
// CPU order, and its mark moves with it.
func TestContainersMarkSurvivesResort(t *testing.T) {
	f := dockerfake.New()
	api := f.AddContainer(ctr(cid(0), "api", "app", container.StateRunning, "Up"))
	worker := f.AddContainer(ctr(cid(1), "worker", "app", container.StateRunning, "Up"))
	e := newEnv(t, f, 120, 12)
	e.press("o")
	e.waitStreams(2)
	f.SetStats(api, statsSample(41.2, 100*mib, gib))
	f.SetStats(worker, statsSample(38, 100*mib, gib))
	e.until("first samples", func() bool {
		a, _ := e.statsCellsOf("api")
		w, _ := e.statsCellsOf("worker")
		return a == "41.2%" && w == "38.0%"
	})
	e.selectRow("worker")
	e.press("space")
	e.wantMarked("worker marked", "worker")

	f.SetStats(worker, statsSample(60, 100*mib, gib))
	e.waitOrder("worker above api", "worker", "api")
	e.wantMarked("after re-sort", "worker")
	if !e.root().table.IsMarked(worker) || e.root().table.IsMarked(api) {
		t.Error("the mark did not follow worker's ID")
	}
}

// Spec "Container leaves a drill-down's scope": the mark is dropped even
// though the container still exists.
func TestContainersMarkDroppedOutOfScope(t *testing.T) {
	f := dockerfake.New()
	web := f.AddContainer(ctr(cid(0), "web", "nginx", container.StateRunning, "Up"))
	f.AddContainer(ctr(cid(1), "proxy", "nginx", container.StateRunning, "Up"))
	e := newEnv(t, f, 100, 12)
	dd := newContainersView(e.st, e.root().snap, e.prefs, []string{"nginx", "containers"}, "none", usesNginx, e.execEnv)
	e.pushed = append(e.pushed, dd)
	e.push(dd)
	e.press("ctrl+a")
	wantMarks(t, "both marked", dd, 2, 0)

	// web now runs another image: it leaves the drill-down and its mark.
	f.AddContainer(ctr(web, "web", "alpine", container.StateRunning, "Up"))
	e.until("web left the drill-down", func() bool { return e.rowOf("web") == "" })
	wantMarks(t, "web out of scope", dd, 1, 0)
	if dd.table.IsMarked(web) {
		t.Error("web still marked out of scope")
	}

	// Back in scope, it is not marked again.
	f.AddContainer(ctr(web, "web", "nginx", container.StateRunning, "Up"))
	e.until("web back", func() bool { return e.rowOf("web") != "" })
	e.wantMarked("web back", "proxy")
}

// Spec "Space in the filter" and Ctrl+A typed while the filter is focused.
func TestContainersMarkKeysTypedInFilter(t *testing.T) {
	f, _ := sample()
	e := newEnv(t, f, 100, 12)
	e.press("/")
	e.typeText("we")
	e.press("space", "ctrl+a")
	if got := e.root().table.Filter(); got != "we " {
		t.Errorf("filter %q, want %q", got, "we ")
	}
	wantMarks(t, "typing", e.root(), 0, 0)
}

// Images: marking, the dangling toggle, removal, Esc, and spec "Back from a
// drill-down".
func TestImagesMarking(t *testing.T) {
	f := imageSample()
	e := imagesEnv(t, f, 100, 14)
	v := e.imagesView()

	e.selectImage("app:1.0")
	e.press("space")
	e.wantMarked("space", "app:1.0")
	e.press("ctrl+a")
	e.wantMarked("ctrl+a", "alpine:3.20", "app:1.0", "app:latest", "nginx:1.27", "nginx:latest")
	e.press("esc")
	wantMarks(t, "esc", v, 0, 0)
	if !strings.HasPrefix(e.location(), "drydock > images") {
		t.Errorf("esc left the images view: location %q", e.location())
	}

	// A dangling row marked while shown stays marked while `a` hides it, and
	// loses its mark when the image is removed.
	dangling := imageRow{img: img(imgID('d'), 0, 0), ref: imgID('d')}.key()
	e.press("a")
	if !v.table.Select(dangling) {
		t.Fatalf("no dangling row; screen:\n%s", e.screen())
	}
	e.press("space")
	e.press("a")
	wantMarks(t, "dangling hidden", v, 1, 1)
	f.RemoveImage(imgID('d'))
	e.until("mark dropped", func() bool { m, _ := v.Marks(); return m == 0 })

	// Marks survive a drill-down opened from the view.
	e.selectImage("app:latest")
	e.press("space")
	e.selectImage("nginx:1.27")
	e.press("space")
	e.selectImage("nginx:1.27")
	e.press("enter")
	e.until("drill-down", func() bool { return strings.Contains(e.location(), "nginx:1.27 > containers") })
	e.wantMarked("drill-down")
	e.press("esc")
	e.until("images again", func() bool { return strings.HasPrefix(e.location(), "drydock > images") })
	wantMarks(t, "back from drill-down", v, 2, 0)
	e.wantMarked("back from drill-down", "app:latest", "nginx:1.27")
}

// Volumes: marking, Esc after a filter, removal, and spec "Switching
// resources".
func TestVolumesMarking(t *testing.T) {
	f := volumeSample()
	e := volumesEnv(t, f, 120, 12)
	v := e.volumesView()

	e.press("ctrl+a")
	wantMarks(t, "ctrl+a", v, 5, 0)
	e.applyFilter("tmp")
	wantMarks(t, "filtered", v, 5, 4)
	if pos := e.positionLine(); !strings.HasSuffix(pos, "1/1 of 5 · 5 marked, 4 hidden") {
		t.Errorf("position: %q", pos)
	}
	e.press("esc")
	wantMarks(t, "filter cleared", v, 5, 0)
	e.press("esc")
	wantMarks(t, "marks cleared", v, 0, 0)

	e.selectVolume("tmp1")
	e.press("space")
	e.selectVolume("cache-data")
	e.press("space")
	wantMarks(t, "two marked", v, 2, 0)
	f.RemoveVolume("tmp1")
	e.until("tmp1 gone", func() bool { return !slices.Contains(e.volumeNames(), "tmp1") })
	wantMarks(t, "tmp1 removed", v, 1, 0)
	e.wantMarked("tmp1 removed", "cache-data")

	e.press("1")
	e.until("containers", func() bool { return strings.HasPrefix(e.location(), "drydock > containers") })
	e.press("3")
	e.until("volumes", func() bool { return strings.HasPrefix(e.location(), "drydock > volumes") })
	if e.volumesView() == v {
		t.Fatal("switching resources reused the volumes view")
	}
	wantMarks(t, "after 1 then 3", e.volumesView(), 0, 0)
	e.wantMarked("after 1 then 3")
}

// Spec "Space on bridge".
func TestNetworksSpaceOnBuiltin(t *testing.T) {
	e := networksEnv(t, networkSample(t), 100, 14)
	v := e.networksView()
	e.selectNetwork("bridge")
	e.press("space")
	e.waitStatus("built-in networks cannot be marked (bridge)")
	wantMarks(t, "space on bridge", v, 0, 0)
	if n, _ := v.selected(); n.Name != "dual" {
		t.Errorf("selected %q after space on bridge, want dual", n.Name)
	}

	// A run of Space presses goes past the built-in rows.
	e.selectNetwork("host")
	// host (refused), myapp_default, none (refused), old-net.
	e.press("space", "space", "space", "space")
	e.waitStatus("built-in networks cannot be marked (none)")
	e.wantMarked("space from host", "myapp_default", "old-net")
}

// Spec "Mark all networks", unmarking with Ctrl+A, Esc and removal.
func TestNetworksMarkAllSkipsBuiltin(t *testing.T) {
	f := dockerfake.New()
	id := addNetwork(t, f, network.Network{Name: "app_net"})
	e := networksEnv(t, f, 100, 12)
	v := e.networksView()
	if got := e.networkNames(); len(got) != 4 {
		t.Fatalf("networks %q, want bridge, host, none and app_net", got)
	}

	e.press("ctrl+a")
	e.wantMarked("ctrl+a", "app_net")
	e.press("ctrl+a")
	wantMarks(t, "ctrl+a again", v, 0, 0)

	e.press("ctrl+a")
	e.press("esc")
	wantMarks(t, "esc", v, 0, 0)

	e.press("ctrl+a")
	f.RemoveNetwork(id)
	e.until("app_net gone", func() bool { return !slices.Contains(e.networkNames(), "app_net") })
	wantMarks(t, "app_net removed", v, 0, 0)
}

// Spec "No marking in the projects view": Space and Ctrl+A change nothing.
// The projects, logs and inspect views do not report marks at all.
func TestProjectsIgnoreMarkKeys(t *testing.T) {
	e := projectsEnv(t, projectSample(), 120, 14)
	before := e.screen()
	e.press("space", "ctrl+a")
	e.settle()
	if after := e.screen(); after != before {
		t.Errorf("screen changed:\n--- before ---\n%s\n--- after ---\n%s", before, after)
	}
	for name, v := range map[string]any{
		"projects": (*projectsView)(nil),
		"logs":     (*logsView)(nil),
		"inspect":  (*inspectView)(nil),
	} {
		if _, ok := v.(ui.Marker); ok {
			t.Errorf("%s view implements ui.Marker", name)
		}
	}
}

// A volume replaced under the same name between two snapshots (one
// "create" event, no snapshot without it) loses its mark: names are reused,
// and the mark belongs to the volume the user marked.
func TestVolumesMarkDroppedWhenReplaced(t *testing.T) {
	f := dockerfake.New()
	f.AddVolume(volume.Volume{Name: "data", CreatedAt: "2026-11-01T10:00:00Z"})
	f.AddVolume(volume.Volume{Name: "keep", CreatedAt: "2026-11-01T10:00:00Z"})
	e := volumesEnv(t, f, 120, 10)
	v := e.volumesView()
	e.press("ctrl+a")
	wantMarks(t, "both marked", v, 2, 0)

	f.AddVolume(volume.Volume{Name: "data", CreatedAt: "2026-11-29T09:00:00Z"})
	e.until("replacement seen", func() bool { return v.shown["data"].CreatedAt == "2026-11-29T09:00:00Z" })
	wantMarks(t, "data replaced", v, 1, 0)
	e.wantMarked("data replaced", "keep")
}

// keepMarksIn drops nothing for a snapshot that holds no engine data yet.
func TestKeepMarksInUnloadedSnapshot(t *testing.T) {
	tbl := components.NewTable([]components.Column{{Title: "NAME", Width: 10}})
	tbl.SetRows([]components.Row{{Key: "a", Cells: []string{"a"}}})
	tbl.ToggleMark(nil)
	keepMarksIn(&tbl, store.Snapshot{}, nil)
	if !tbl.IsMarked("a") {
		t.Error("an unloaded snapshot dropped a mark")
	}
	loaded := newEnv(t, dockerfake.New(), 80, 10).root().snap
	keepMarksIn(&tbl, loaded, nil)
	if tbl.IsMarked("a") {
		t.Error("a loaded snapshot without the row kept its mark")
	}
}

package views

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/moby/moby/api/types/container"

	settings "github.com/alexnakagama/drydock/internal/prefs"
	"github.com/alexnakagama/drydock/internal/ui"
)

// headerView is what the header click tests need of a list view.
type headerView interface {
	ui.View
	ui.HeaderClicker
}

// headerLine returns the title line v draws, without styling.
func headerLine(v headerView) string {
	return strings.SplitN(ansi.Strip(v.View()), "\n", 2)[0]
}

// titleX returns the cell of the first character of the title in v's title
// line, failing if it is not drawn.
func titleX(t *testing.T, v headerView, title string) int {
	t.Helper()
	line := headerLine(v)
	i := strings.Index(line, title)
	if i < 0 {
		t.Fatalf("no title %q in %q", title, line)
	}
	return ansi.StringWidth(line[:i])
}

// clickHeader presses the title line of v at cell x as the root does, then
// runs the command it returns.
func (e *env) clickHeader(v headerView, x int) tea.Cmd {
	e.t.Helper()
	cmd := v.ClickHeader(x)
	e.run(cmd)
	return cmd
}

// Spec "Click to sort by size" and "Click the sorted title".
func TestImagesClickTitleSorts(t *testing.T) {
	e := imagesEnv(t, imageSample(), 140, 16)
	v := e.imagesView()
	e.wantOrder("name", "alpine:3.20", "app:1.0", "app:latest", "nginx:1.27", "nginx:latest")

	e.clickHeader(v, titleX(t, v, "SIZE"))
	e.wantOrder("size, largest first", "nginx:1.27", "nginx:latest", "app:1.0", "app:latest", "alpine:3.20")
	e.wantMarker("size", "SIZE", markerDesc)

	e.clickHeader(v, titleX(t, v, "SIZE"))
	e.wantOrder("size, smallest first", "alpine:3.20", "app:1.0", "app:latest", "nginx:1.27", "nginx:latest")
	e.wantMarker("reversed size", "SIZE", markerAsc)

	// Another title starts in its own natural direction, whatever the
	// direction was; the first title is the name.
	e.clickHeader(v, titleX(t, v, "CREATED"))
	e.wantOrder("created, newest first", "app:1.0", "app:latest", "nginx:1.27", "nginx:latest", "alpine:3.20")
	e.wantMarker("created", "CREATED", markerDesc)
	e.clickHeader(v, titleX(t, v, "REPOSITORY:TAG"))
	e.wantMarker("name", "REPOSITORY:TAG", markerAsc)
	e.clickHeader(v, titleX(t, v, "IN USE"))
	e.wantMarker("in use", "IN USE", markerDesc)
}

// Spec "Click beside a right-aligned title", "Click the gap between titles",
// "Click an unsortable title": presses off a sortable title do nothing and
// return no command, and the selection and marks stay.
func TestHeaderClickElsewhereDoesNothing(t *testing.T) {
	e := imagesEnv(t, imageSample(), 140, 16)
	v := e.imagesView()
	e.selectImage("nginx:1.27")
	e.press("space") // mark it, which moves down
	e.selectImage("app:1.0")
	selected, _ := v.table.Selected()
	marked := v.table.Marked()
	order := e.labels()

	size := titleX(t, v, "SIZE")
	nameEnd := titleX(t, v, "REPOSITORY:TAG") + len("REPOSITORY:TAG ▲")
	for name, x := range map[string]int{
		"left of the right-aligned SIZE": size - 1,
		"blank cells after the name":     nameEnd + 1,
		"the gutter":                     0,
		"the marker column":              1,
		"past the last cell":             300,
		"before the area":                -1,
	} {
		if cmd := v.ClickHeader(x); cmd != nil {
			t.Errorf("%s (x=%d): returned a command", name, x)
		}
	}
	e.wantMarker("unchanged", "REPOSITORY:TAG", markerAsc)
	if got := e.labels(); !slices.Equal(got, order) {
		t.Errorf("order %q after presses off the titles, want %q", got, order)
	}
	if r, _ := v.table.Selected(); r.Key != selected.Key {
		t.Errorf("selection moved to %q, want %q", r.Key, selected.Key)
	}
	if got := v.table.Marked(); len(got) != len(marked) {
		t.Errorf("%d rows marked, want %d", len(got), len(marked))
	}
}

func TestVolumesClickUnsortableTitle(t *testing.T) {
	e := volumesEnv(t, volumeSample(), 100, 14)
	v := e.volumesView()
	for _, title := range []string{"DRIVER", "MOUNTPOINT"} {
		if cmd := v.ClickHeader(titleX(t, v, title)); cmd != nil {
			t.Errorf("clicking %s returned a command", title)
		}
	}
	e.wantMarker("unchanged", "NAME", markerAsc)

	e.clickHeader(v, titleX(t, v, "IN USE"))
	e.wantOrder("in use, most first", "shared", "pgdata", anonShown, "cache-data", "tmp1")
	e.wantMarker("in use", "IN USE", markerDesc)
	e.clickHeader(v, titleX(t, v, "IN USE"))
	e.wantOrder("unused first", anonShown, "cache-data", "tmp1", "pgdata", "shared")
	e.wantMarker("reversed", "IN USE", markerAsc)
	e.clickHeader(v, titleX(t, v, "NAME"))
	e.wantMarker("name", "NAME", markerAsc)
	e.clickHeader(v, titleX(t, v, "NAME"))
	e.wantMarker("name reversed", "NAME", markerDesc)
}

func TestNetworksClickTitle(t *testing.T) {
	e := networksEnv(t, networkSample(t), 140, 14)
	v := e.networksView()
	e.clickHeader(v, titleX(t, v, "IN USE"))
	e.wantOrder("in use", "myapp_default", "batch_net", "dual", "bridge", "host", "none", "old-net", "tmp-net")
	e.wantMarker("in use", "IN USE", markerDesc)
	e.clickHeader(v, titleX(t, v, "NAME"))
	e.wantOrder("name", "batch_net", "bridge", "dual", "host", "myapp_default", "none", "old-net", "tmp-net")
	e.clickHeader(v, titleX(t, v, "NAME"))
	e.wantMarker("reversed names", "NAME", markerDesc)
}

func TestProjectsClickTitle(t *testing.T) {
	e := projectsEnv(t, projectSample(), 120, 12)
	v := e.projectsView()
	e.clickHeader(v, titleX(t, v, "STATE"))
	e.wantOrder("most active first", "myapp", "shop", "blog", "tools")
	e.wantMarker("state", "STATE", markerDesc)
	e.clickHeader(v, titleX(t, v, "STATE"))
	e.wantOrder("exited first", "blog", "tools", "myapp", "shop")
	e.wantMarker("reversed", "STATE", markerAsc)
	if cmd := v.ClickHeader(titleX(t, v, "WORKING DIR")); cmd != nil {
		t.Error("clicking the unsortable WORKING DIR returned a command")
	}
}

// Containers: NAME, CPU and MEM sort; the view's own order is what a click
// starts from, and the CPU and MEM titles exist only with stats on.
func TestContainersClickTitle(t *testing.T) {
	f, _ := sample()
	e := newEnv(t, f, 220, 14)
	e.settle()
	v := e.root()
	if cmd := v.ClickHeader(titleX(t, v, "STATUS")); cmd != nil {
		t.Error("clicking the unsortable STATUS returned a command")
	}
	e.wantMarker("unchanged", "NAME", markerAsc)

	e.clickHeader(v, titleX(t, v, "NAME"))
	e.wantOrder("name Z to A", "web", "frozen", "db")
	e.wantMarker("reversed name", "NAME", markerDesc)
	if e.prefs.Stats {
		t.Error("clicking NAME turned stats on")
	}

	e.press("t")
	e.clickHeader(v, titleX(t, v, "CPU"))
	e.wantMarker("cpu", "CPU", markerDesc)
	if want := (sortState{col: containerColCPU}); e.prefs.ContainersSort != want {
		t.Errorf("sort %+v after clicking CPU, want %+v (natural direction)", e.prefs.ContainersSort, want)
	}
	e.clickHeader(v, titleX(t, v, "CPU"))
	e.wantMarker("cpu reversed", "CPU", markerAsc)
	e.clickHeader(v, titleX(t, v, "MEM"))
	e.wantMarker("mem", "MEM", markerDesc)
}

// Spec "Click while filtering": the order does not change and the filter
// stays focused.
func TestHeaderClickWhileFiltering(t *testing.T) {
	e := imagesEnv(t, imageSample(), 140, 16)
	v := e.imagesView()
	e.press("/")
	if cmd := v.ClickHeader(titleX(t, v, "SIZE")); cmd != nil {
		t.Error("ClickHeader returned a command while filtering")
	}
	if !v.InputFocused() {
		t.Error("the filter lost focus")
	}
	e.press("esc")
	e.wantMarker("unchanged", "REPOSITORY:TAG", markerAsc)
}

// Spec "Click saves the order" and "Selection follows the image".
func TestImagesClickTitleSaved(t *testing.T) {
	path := stateFile(t)
	e, saver := startSaved(t, imageSample(), 140, 16, path)
	e.command("images")
	v := e.imagesView()
	e.selectImage("app:1.0")
	want, _ := v.table.Selected()

	e.clickHeader(v, titleX(t, v, "SIZE"))
	got := settings.Defaults()
	got.ImagesSort = settings.ViewSort{Sort: settings.SortSize}
	e.waitSaved(path, got)
	if r, _ := v.table.Selected(); r.Key != want.Key {
		t.Errorf("selection moved to %q, want %q", r.Key, want.Key)
	}

	e.clickHeader(v, titleX(t, v, "SIZE"))
	got.ImagesSort.Reverse = true
	e.waitSaved(path, got)
	e.quitSaved(saver)
}

// With a Compose column the sortable columns sit after it, and a click maps
// through the table's own columns: in the root (PROJECT) and in a project's
// drill-down (SERVICE).
func TestContainersClickTitleWithComposeColumn(t *testing.T) {
	e := newEnv(t, composeSample(), 220, 14)
	e.settle()
	e.press("t")
	e.settle()
	check := func(what string, v *containersView, compose string) {
		t.Helper()
		line := headerLine(v)
		if !strings.Contains(line, compose) {
			t.Fatalf("%s: no %s column in %q", what, compose, line)
		}
		e.clickHeader(v, titleX(t, v, "MEM"))
		e.wantMarker(what+" MEM", "MEM", markerDesc)
		e.clickHeader(v, titleX(t, v, "CPU"))
		e.wantMarker(what+" CPU", "CPU", markerDesc)
		e.clickHeader(v, titleX(t, v, "CPU"))
		e.wantMarker(what+" CPU reversed", "CPU", markerAsc)
		e.clickHeader(v, titleX(t, v, "NAME"))
		e.wantMarker(what+" NAME", "NAME", markerAsc)
		if cmd := v.ClickHeader(titleX(t, v, compose)); cmd != nil {
			t.Errorf("%s: clicking the unsortable %s returned a command", what, compose)
		}
		e.wantMarker(what+" unchanged", "NAME", markerAsc)
	}
	check("root", e.root(), "PROJECT")

	dv := NewFilteredContainers(e.st, e.root().snap, e.prefs, []string{"shop", "containers"}, "none",
		func(c container.Summary) bool { return c.Labels["com.docker.compose.project"] == "shop" },
		WithServiceColumn()).(*containersView)
	e.pushed = append(e.pushed, dv)
	e.push(dv)
	e.settle()
	check("drill-down", e.topContainers(), "SERVICE")
}

// Spec "Click while filtering" for containers, and "Click the gap between
// titles": the gap cells between two columns do nothing.
func TestContainersClickTitleFilteringAndGap(t *testing.T) {
	f, _ := sample()
	e := newEnv(t, f, 220, 14)
	e.settle()
	v := e.root()
	gap := titleX(t, v, "IMAGE") - 1 // the second cell of the gap before IMAGE
	if cmd := v.ClickHeader(gap); cmd != nil {
		t.Error("clicking the gap returned a command")
	}
	e.wantMarker("after the gap click", "NAME", markerAsc)

	e.press("/")
	if cmd := v.ClickHeader(titleX(t, v, "IMAGE")); cmd != nil || !v.InputFocused() {
		t.Errorf("click while filtering: command %v, focused %v", cmd != nil, v.InputFocused())
	}
	e.press("esc")
	e.wantMarker("after filtering", "NAME", markerAsc)
}

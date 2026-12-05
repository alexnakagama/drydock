package views

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/alexnakagama/drydock/internal/docker/dockerfake"
	"github.com/alexnakagama/drydock/internal/ui"
	"github.com/alexnakagama/drydock/internal/ui/components"
	"github.com/alexnakagama/drydock/internal/ui/uitest"
)

// mouseList is what the root needs of a list view for the mouse.
type mouseList interface {
	ui.View
	ui.Wheeler
	ui.LineClicker
	ui.Seeker
	ui.Positioner
	ui.Detailer
}

// listMouseCases are the five list views, each on its sample engine and
// tall enough that every row fits the body.
var listMouseCases = []struct {
	name string
	open func(t *testing.T) (*env, mouseList)
}{
	{"containers", func(t *testing.T) (*env, mouseList) {
		f, _ := sample()
		e := newEnv(t, f, 100, 30)
		e.press("a") // list every container, not only the running ones
		e.settle()
		return e, e.root()
	}},
	{"images", func(t *testing.T) (*env, mouseList) {
		e := imagesEnv(t, imageSample(), 100, 30)
		return e, e.imagesView()
	}},
	{"volumes", func(t *testing.T) (*env, mouseList) {
		e := volumesEnv(t, volumeSample(), 100, 30)
		return e, e.volumesView()
	}},
	{"projects", func(t *testing.T) (*env, mouseList) {
		e := projectsEnv(t, projectSample(), 100, 30)
		return e, e.projectsView()
	}},
	{"networks", func(t *testing.T) (*env, mouseList) {
		e := networksEnv(t, networkSample(t), 100, 30)
		return e, e.networksView()
	}},
}

func selectedIndex(v ui.Positioner) int {
	sel, _, _, _ := v.Position()
	return sel
}

// Spec "Click selects a row", "Wheel moves the selection in lists" and
// "Click on the scrollbar": each list view selects through its table.
func TestListViewsMouse(t *testing.T) {
	for _, tc := range listMouseCases {
		t.Run(tc.name, func(t *testing.T) {
			e, v := tc.open(t)
			_, listed, _, _ := v.Position()
			if listed < 4 {
				t.Fatalf("sample lists %d rows, want at least 4; screen:\n%s", listed, e.screen())
			}
			if got := selectedIndex(v); got != 1 {
				t.Fatalf("selected row %d at start, want 1", got)
			}

			// The column header and the lines below the last row show none.
			for _, y := range []int{0, listed + 1, listed + 5, -1} {
				if v.ClickLine(y) || selectedIndex(v) != 1 {
					t.Errorf("ClickLine(%d) changed the selection to row %d", y, selectedIndex(v))
				}
			}

			// Body line 3 shows the third row; the detail reports it.
			if !v.ClickLine(3) {
				t.Fatal("ClickLine(3) reported no change")
			}
			if got := selectedIndex(v); got != 3 {
				t.Fatalf("ClickLine(3) selected row %d, want 3", got)
			}
			title, _, ok := v.Detail()
			if !ok {
				t.Fatal("Detail reports no selection after a click")
			}
			if c := e.content(); len(c) < 4 || !strings.Contains(c[3], title) {
				t.Errorf("Detail title %q is not on the clicked line; content:\n%s", title, strings.Join(c, "\n"))
			}
			if v.ClickLine(3) {
				t.Error("ClickLine on the selected row reported a change")
			}

			v.Wheel(1, 0)
			if got := selectedIndex(v); got != 4 {
				t.Errorf("Wheel(1, 0) from row 3 selected row %d, want 4", got)
			}
			v.Wheel(-1, 0)
			if got := selectedIndex(v); got != 3 {
				t.Errorf("Wheel(-1, 0) from row 4 selected row %d, want 3", got)
			}
			v.Wheel(0, 1)
			v.Wheel(0, -1)
			if got := selectedIndex(v); got != 3 {
				t.Errorf("horizontal wheel steps moved the selection to row %d", got)
			}

			v.Seek(1)
			if got := selectedIndex(v); got != listed {
				t.Errorf("Seek(1) selected row %d, want the last, %d", got, listed)
			}
			v.Wheel(1, 0)
			if got := selectedIndex(v); got != listed {
				t.Errorf("Wheel(1, 0) on the last row selected row %d, want it to stay on %d", got, listed)
			}
			v.Seek(0)
			v.Wheel(-1, 0)
			if got := selectedIndex(v); got != 1 {
				t.Errorf("Wheel(-1, 0) on the first row selected row %d, want it to stay on 1", got)
			}
			v.Seek(0)
			if got := selectedIndex(v); got != 1 {
				t.Errorf("Seek(0) selected row %d, want 1", got)
			}

			// While the filter input is focused, nothing changes.
			e.press("/")
			if !v.InputFocused() {
				t.Fatal("filter input not focused after /")
			}
			if v.ClickLine(2) {
				t.Error("ClickLine reported a change while filtering")
			}
			v.Wheel(1, 0)
			v.Seek(1)
			if got := selectedIndex(v); got != 1 {
				t.Errorf("selection moved to row %d while filtering", got)
			}
			if !v.InputFocused() {
				t.Error("the filter input lost the keyboard")
			}
		})
	}
}

// Spec "Right click": RowAt tells a line that shows a row from one that does
// not, in every list view, and changes nothing, not even on a row other than
// the selected one.
func TestListViewsRowAt(t *testing.T) {
	for _, tc := range listMouseCases {
		t.Run(tc.name, func(t *testing.T) {
			e, v := tc.open(t)
			_, listed, _, _ := v.Position()
			sel := selectedIndex(v)
			for y, want := range map[int]bool{
				0: false, 1: true, 2: true, listed: true,
				listed + 1: false, listed + 5: false, -1: false,
			} {
				if got := v.RowAt(y); got != want {
					t.Errorf("RowAt(%d) = %v, want %v; screen:\n%s", y, got, want, e.screen())
				}
				if got := selectedIndex(v); got != sel {
					t.Fatalf("RowAt(%d) moved the selection from row %d to %d", y, sel, got)
				}
			}

			e.press("/")
			if !v.InputFocused() {
				t.Fatal("filter input not focused after /")
			}
			for _, y := range []int{0, 1, 2, listed} {
				if v.RowAt(y) {
					t.Errorf("RowAt(%d) = true while filtering", y)
				}
			}
			if got := selectedIndex(v); got != sel {
				t.Errorf("selection moved to row %d while filtering", got)
			}
		})
	}
}

// Spec "Click keeps marks": selecting with the mouse leaves marks as they
// are in every list view that marks rows.
func TestListViewsClickKeepsMarks(t *testing.T) {
	for _, tc := range listMouseCases {
		t.Run(tc.name, func(t *testing.T) {
			e, v := tc.open(t)
			mk, ok := v.(ui.Marker)
			if !ok {
				t.Skip("the view does not mark rows")
			}
			// Marks rows 1 and 2, moving down; a row the view cannot act on
			// (a built-in network) is refused.
			e.press("space", "space")
			if n, _ := mk.Marks(); n == 0 {
				t.Fatalf("no row marked; screen:\n%s", e.screen())
			}
			before := markedKeys(tableOf(t, v))
			if !v.ClickLine(4) {
				t.Fatal("ClickLine(4) reported no change")
			}
			v.Wheel(-1, 0)
			v.Seek(1)
			if after := markedKeys(tableOf(t, v)); !slices.Equal(after, before) {
				t.Errorf("marked rows went from %q to %q", before, after)
			}
		})
	}
}

// A click in a list scrolled down selects the row on that body line, not
// the row at that index.
func TestListViewClickInScrolledList(t *testing.T) {
	f := dockerfake.New()
	for i := range 40 {
		f.AddVolume(volumeNamed(fmt.Sprintf("vol%02d", i), nil))
	}
	e := volumesEnv(t, f, 100, 16)
	v := e.volumesView()
	v.Seek(1)
	first, shown, listed := v.Window()
	if first <= 1 || shown == 0 || listed != 40 {
		t.Fatalf("window %d+%d of %d, want a scrolled list of 40", first, shown, listed)
	}
	if !v.ClickLine(1) {
		t.Fatal("ClickLine(1) reported no change")
	}
	if got := selectedIndex(v); got != first {
		t.Errorf("ClickLine(1) selected row %d, want the first shown, %d", got, first)
	}
}

// Spec "Wheel scrolls a long list": a step down from the last shown row
// selects the next one and scrolls the body by one row.
func TestListViewWheelScrollsLongList(t *testing.T) {
	f := dockerfake.New()
	for i := range 40 {
		f.AddVolume(volumeNamed(fmt.Sprintf("vol%02d", i), nil))
	}
	e := volumesEnv(t, f, 100, 16)
	v := e.volumesView()
	first, shown, listed := v.Window()
	if first != 1 || shown < 2 || shown >= listed {
		t.Fatalf("window %d+%d of %d, want the top of a list longer than its body", first, shown, listed)
	}
	if !tableOf(t, v).SelectIndex(shown - 1) {
		t.Fatal("could not select the last shown row")
	}
	v.Wheel(1, 0)
	if got := selectedIndex(v); got != shown+1 {
		t.Errorf("selected row %d, want %d", got, shown+1)
	}
	if f2, s2, _ := v.Window(); f2 != 2 || s2 != shown {
		t.Errorf("window %d+%d after the step, want 2+%d", f2, s2, shown)
	}
	if !strings.Contains(e.screen(), fmt.Sprintf("vol%02d", shown)) || strings.Contains(e.screen(), "vol00") {
		t.Errorf("screen does not show rows 2 to %d:\n%s", shown+1, e.screen())
	}
}

// Spec "Wheel in inspect": one step down from the top shows lines 4 to 23.
func TestInspectWheel(t *testing.T) {
	t.Parallel()
	v := loadedInspect(t, 100, 20)
	v.Wheel(1, 0)
	if got := scrollPos(v.ScrollPosition()); got != "4-23/100" {
		t.Errorf("after Wheel(1, 0): position %s, want 4-23/100", got)
	}
	v.Wheel(-1, 0)
	if got := scrollPos(v.ScrollPosition()); got != "1-20/100" {
		t.Errorf("after Wheel(-1, 0): position %s, want 1-20/100", got)
	}
	v.Seek(1)
	if got := scrollPos(v.ScrollPosition()); got != "81-100/100" {
		t.Errorf("after Seek(1): position %s, want 81-100/100", got)
	}
	v.Seek(0)
	if got := scrollPos(v.ScrollPosition()); got != "1-20/100" {
		t.Errorf("after Seek(0): position %s, want 1-20/100", got)
	}
}

// Spec "Wheel near the top": the window stops at the first line.
func TestInspectWheelNearTop(t *testing.T) {
	t.Parallel()
	v := loadedInspect(t, 100, 20)
	v.pager.ScrollBy(1)
	if got := scrollPos(v.ScrollPosition()); got != "2-21/100" {
		t.Fatalf("position %s, want 2-21/100", got)
	}
	v.Wheel(-1, 0)
	if got := scrollPos(v.ScrollPosition()); got != "1-20/100" {
		t.Errorf("after Wheel(-1, 0): position %s, want 1-20/100", got)
	}
	v.Seek(1)
	v.Wheel(1, 0)
	if got := scrollPos(v.ScrollPosition()); got != "81-100/100" {
		t.Errorf("Wheel(1, 0) at the bottom: position %s, want 81-100/100", got)
	}
}

// Spec "Horizontal wheel": a step sideways scrolls as one press of the left
// or right key does.
func TestInspectHorizontalWheel(t *testing.T) {
	t.Parallel()
	doc := `["` + strings.Repeat("x", 300) + `"]`
	wheeled, pressed := loadedDoc(t, doc, 80, 10), loadedDoc(t, doc, 80, 10)

	wheeled.Wheel(0, 1)
	pressed.Update(uitest.KeyPress("right"))
	if wheeled.View() != pressed.View() {
		t.Errorf("Wheel(0, 1) shows\n%s\nwant, as after right,\n%s", wheeled.View(), pressed.View())
	}
	if wheeled.View() == loadedDoc(t, doc, 80, 10).View() {
		t.Error("Wheel(0, 1) did not scroll")
	}
	wheeled.Wheel(0, -1)
	pressed.Update(uitest.KeyPress("left"))
	if wheeled.View() != pressed.View() {
		t.Errorf("Wheel(0, -1) shows\n%s\nwant, as after left,\n%s", wheeled.View(), pressed.View())
	}
}

// Before the inspection loads, and after it fails, the view keeps showing
// its message: the mouse has nothing to scroll.
func TestInspectMouseWithoutLines(t *testing.T) {
	t.Parallel()
	loading := newInspectView(nil, "doc", rawInspect(inspectLines(100)))
	t.Cleanup(loading.Close)
	loading.SetSize(80, 20)

	failed := newInspectView(nil, "doc", rawInspect("{}"))
	t.Cleanup(failed.Close)
	failed.SetSize(80, 20)
	failed.Update(inspectLoadedMsg{view: failed.id, err: errors.New("boom"), reason: "boom"})

	for name, v := range map[string]*inspectView{"loading": loading, "failed": failed} {
		before := v.View()
		v.Wheel(1, 1)
		v.Seek(1)
		if got := scrollPos(v.ScrollPosition()); got != "none" {
			t.Errorf("%s: position %s after the mouse, want none", name, got)
		}
		if v.View() != before {
			t.Errorf("%s: view changed after the mouse:\n%s", name, v.View())
		}
	}
}

// Spec "Wheel pauses following", "Wheel resumes following" and "Seek
// pauses following".
func TestLogsWheelAndSeekFollow(t *testing.T) {
	e, f, id := logEnv(t, 50, nil)
	lv := e.openLogs()
	e.until("backlog", func() bool { return e.lastContentLine() == "line 49" })
	if !lv.follow || !containsPill(e, "following") {
		t.Fatalf("not following at start; pills %q", e.pills())
	}

	lv.Wheel(-1, 0)
	if lv.follow || containsPill(e, "following") || !containsPill(e, "paused") {
		t.Errorf("after a wheel step up: follow %v, pills %q; want paused", lv.follow, e.pills())
	}
	if first, last, _, _ := lv.ScrollPosition(); last != 47 {
		t.Errorf("after a wheel step up: lines %d-%d, want the window three lines up, ending on 47", first, last)
	}

	// Paused three lines above the newest line, one step down resumes.
	lv.Wheel(1, 0)
	if !lv.follow || !containsPill(e, "following") || e.lastContentLine() != "line 49" {
		t.Errorf("after a wheel step down: follow %v, pills %q, last line %q; want following at line 49",
			lv.follow, e.pills(), e.lastContentLine())
	}

	// New lines do not move a paused view; coming back to them resumes.
	lv.Wheel(-1, 0)
	top := e.content()[0]
	f.WriteLog(id, false, "while paused\n")
	e.until("line received", func() bool { return lv.lines.Len() == 51 })
	if e.content()[0] != top {
		t.Errorf("view moved while paused:\n%s", e.screen())
	}
	lv.Wheel(1, 0) // one line above the newest still
	if lv.follow {
		t.Error("following resumed one line above the newest line")
	}
	lv.Wheel(1, 0)
	if !lv.follow || !containsPill(e, "following") {
		t.Errorf("after wheeling back down: follow %v, pills %q; want following", lv.follow, e.pills())
	}
	if got := e.lastContentLine(); got != "while paused" {
		t.Errorf("last line %q, want the newest", got)
	}

	lv.Seek(0)
	if lv.follow || !containsPill(e, "paused") {
		t.Errorf("after Seek(0): follow %v, pills %q; want paused", lv.follow, e.pills())
	}
	if first, _, _, _ := lv.ScrollPosition(); first != 1 {
		t.Errorf("after Seek(0): first line %d, want 1", first)
	}
	lv.Seek(1)
	if !lv.follow || !containsPill(e, "following") {
		t.Errorf("after Seek(1): follow %v, pills %q; want following", lv.follow, e.pills())
	}
	f.WriteLog(id, false, "following again\n")
	e.until("followed", func() bool { return e.lastContentLine() == "following again" })
}

// With a search applied in matches-only mode (its input closed), the wheel
// scrolls the matching lines and follows by them, as the scrolling keys do.
func TestLogsWheelWithAppliedSearch(t *testing.T) {
	e, _, _ := logEnv(t, 50, nil)
	lv := e.openLogs()
	e.until("backlog", func() bool { return e.lastContentLine() == "line 49" })
	e.press("/")
	e.typeText("1")
	e.press("enter", "f")
	if lv.InputFocused() || lv.search != "1" || !lv.matchesOnly {
		t.Fatalf("search %q applied, input focused %v; want 1 applied and closed", lv.search, lv.InputFocused())
	}
	_, _, total, ok := lv.ScrollPosition()
	if !ok || total != 14 || lv.pager.Height() >= total {
		t.Fatalf("%d matching lines in a window of %d, want 14 that do not fit", total, lv.pager.Height())
	}
	if !lv.follow || e.lastContentLine() != "line 41" {
		t.Fatalf("follow %v, last line %q; want following at line 41", lv.follow, e.lastContentLine())
	}
	lv.Wheel(-1, 0)
	if lv.follow || !containsPill(e, "paused") {
		t.Errorf("after a wheel step up: follow %v, pills %q; want paused", lv.follow, e.pills())
	}
	lv.Wheel(1, 0)
	if !lv.follow || !containsPill(e, "following") || e.lastContentLine() != "line 41" {
		t.Errorf("after a wheel step down: follow %v, pills %q, last line %q; want following at line 41",
			lv.follow, e.pills(), e.lastContentLine())
	}
}

// The logs view ignores the mouse while its search input is focused.
func TestLogsWheelWhileSearching(t *testing.T) {
	e, _, _ := logEnv(t, 50, nil)
	lv := e.openLogs()
	e.until("backlog", func() bool { return e.lastContentLine() == "line 49" })
	e.press("/")
	if !lv.InputFocused() {
		t.Fatal("search input not focused after /")
	}
	top := lv.pager.Top()
	lv.Wheel(-1, 0)
	lv.Seek(0)
	if lv.pager.Top() != top || !lv.follow {
		t.Errorf("pager top %d (was %d), follow %v while searching; want unchanged", lv.pager.Top(), top, lv.follow)
	}
}

func containsPill(e *env, p string) bool { return slices.Contains(e.pills(), p) }

// loadedInspect returns an inspect view of a document of n lines, loaded,
// in an area of 80 columns and h lines.
func loadedInspect(t *testing.T, n, h int) *inspectView {
	t.Helper()
	v := loadedDoc(t, inspectLines(n), 80, h)
	if got := scrollPos(v.ScrollPosition()); got != fmt.Sprintf("1-%d/%d", h, n) {
		t.Fatalf("loaded inspection at %s, want 1-%d/%d", got, h, n)
	}
	return v
}

// loadedDoc returns an inspect view of the JSON document doc, loaded, in an
// area of w columns and h lines.
func loadedDoc(t *testing.T, doc string, w, h int) *inspectView {
	t.Helper()
	v := newInspectView(nil, "doc", rawInspect(doc))
	t.Cleanup(v.Close)
	v.SetSize(w, h)
	lines, spans, err := prettyJSON(json.RawMessage(doc), false)
	if err != nil {
		t.Fatal(err)
	}
	v.Update(inspectLoadedMsg{view: v.id, lines: lines, spans: spans})
	return v
}

// tableOf returns the table behind a list view.
func tableOf(t *testing.T, v ui.View) *components.Table {
	t.Helper()
	switch v := v.(type) {
	case *containersView:
		return &v.table
	case *imagesView:
		return &v.table
	case *volumesView:
		return &v.table
	case *projectsView:
		return &v.table
	case *networksView:
		return &v.table
	}
	t.Fatalf("no table behind %T", v)
	return nil
}

// markedKeys returns the keys of t's marked rows, sorted.
func markedKeys(t *components.Table) []string {
	var out []string
	for _, r := range t.Marked() {
		out = append(out, r.Key)
	}
	slices.Sort(out)
	return out
}

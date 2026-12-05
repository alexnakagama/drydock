package ui

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/alexnakagama/drydock/internal/store"
	"github.com/alexnakagama/drydock/internal/ui/components"
)

// mouseList is a list view that takes the mouse as the real list views do
// (see views/mouse.go): wheel, click and seek move its table's selection,
// and change nothing while its filter input is focused.
type mouseList struct {
	*listView
	clicks []int // the lines ClickLine was called with
	// headers are the x coordinates ClickHeader was called with, and
	// titleCols the table column under each (-1 for none).
	headers   []int
	titleCols []int
}

// ClickHeader records the press, as the real views do when the filter is not
// focused (see views/mouse.go).
func (v *mouseList) ClickHeader(x int) tea.Cmd {
	v.headers = append(v.headers, x)
	if v.table.InputFocused() {
		v.titleCols = append(v.titleCols, -1)
		return nil
	}
	col, ok := v.table.TitleAt(x)
	if !ok {
		col = -1
	}
	v.titleCols = append(v.titleCols, col)
	return nil
}

func (v *mouseList) Wheel(dy, _ int) {
	if !v.table.InputFocused() {
		v.table.Wheel(dy)
	}
}

func (v *mouseList) ClickLine(y int) bool {
	v.clicks = append(v.clicks, y)
	if v.table.InputFocused() {
		return false
	}
	i, ok := v.table.RowAtLine(y)
	return ok && v.table.SelectIndex(i)
}

func (v *mouseList) RowAt(y int) bool {
	if v.table.InputFocused() {
		return false
	}
	_, ok := v.table.RowAtLine(y)
	return ok
}

func (v *mouseList) Seek(f float64) {
	if !v.table.InputFocused() {
		v.table.Seek(f)
	}
}

func (v *mouseList) Window() (first, shown, listed int) { return v.table.Window() }

// mousePaneList is a mouseList that describes its selected row in the
// detail pane.
type mousePaneList struct{ *mouseList }

func (v mousePaneList) Detail() (string, []components.DetailSection, bool) {
	r, ok := v.table.Selected()
	if !ok {
		return "", nil, false
	}
	return r.Cells[0], []components.DetailSection{{Title: "Row", Fields: []components.DetailField{
		{Label: "IMAGE", Values: []components.DetailValue{components.PlainValue(r.Cells[1])}},
	}}}, true
}

// pagerView is a window of numbered lines that takes the mouse as the
// inspect view does: three lines per wheel step, sideways steps, seeking.
type pagerView struct {
	detailView
	pager  components.Pager
	lines  int
	wheels [][2]int // every Wheel call's dy and dx
}

func (v *pagerView) SetSize(w, h int) {
	v.detailView.SetSize(w, h)
	v.pager.SetSize(w, h)
	v.pager.SetTotal(v.lines)
	v.pager.SetContentWidth(w * 2)
}

func (v *pagerView) View() string {
	return v.pager.View(func(i int) string { return fmt.Sprintf("line %d", i+1) })
}

func (v *pagerView) ScrollPosition() (first, last, total int, ok bool) {
	first, last, total = v.pager.Visible()
	return first, last, total, last >= first
}

func (v *pagerView) Wheel(dy, dx int) {
	v.wheels = append(v.wheels, [2]int{dy, dx})
	v.pager.Wheel(dy, dx)
}

func (v *pagerView) Seek(f float64) { v.pager.Seek(f) }

var (
	_ Wheeler       = (*mouseList)(nil)
	_ LineClicker   = (*mouseList)(nil)
	_ HeaderClicker = (*mouseList)(nil)
	_ Seeker        = (*mouseList)(nil)
	_ Windower      = (*mouseList)(nil)
	_ Detailer      = mousePaneList{}
	_ Wheeler       = (*pagerView)(nil)
	_ Seeker        = (*pagerView)(nil)
	_ Scroller      = (*pagerView)(nil)
)

// mouseHarness is a harness whose resource views are mouseLists (Detailers
// too when the pane is on): containers with the given rows, images with one
// row and volumes with none. The mouse starts on, and toggles records every
// call of the WithMouse callback.
type mouseHarness struct {
	*harness
	lists   map[string][]*mouseList
	toggles []bool
}

// mouseRows returns n rows keyed r1..rn, named row001 and so on.
func mouseRows(n int) []components.Row {
	rows := make([]components.Row, n)
	for i := range rows {
		rows[i] = row(fmt.Sprintf("r%d", i+1), fmt.Sprintf("row%03d", i+1), "alpine", "Up")
	}
	return rows
}

func newMouseHarness(t *testing.T, width, height int, rows []components.Row, pane bool) *mouseHarness {
	t.Helper()
	mh := &mouseHarness{harness: &harness{t: t, views: map[string][]*listView{}}, lists: map[string][]*mouseList{}}
	h := mh.harness
	mk := func(name string, rows ...components.Row) func(store.Snapshot) View {
		return func(store.Snapshot) View {
			v := &mouseList{listView: newListView(name, rows...)}
			h.views[name] = append(h.views[name], v.listView)
			mh.lists[name] = append(mh.lists[name], v)
			if pane {
				return mousePaneList{v}
			}
			return v
		}
	}
	h.m = New([]Resource{
		{Name: "containers", Aliases: []string{"co"}, New: mk("containers", rows...)},
		{Name: "images", Aliases: []string{"im"}, New: mk("images", row("i1", "nginx:1.27", "sha256:abc", "180MB"))},
		{Name: "volumes", Aliases: []string{"vol"}, New: mk("volumes")},
	}, "containers",
		WithDetailPane(pane, nil),
		WithMouse(true, func(on bool) tea.Cmd {
			mh.toggles = append(mh.toggles, on)
			return nil
		}))
	h.m.after = func(d time.Duration, fn func(time.Time) tea.Msg) tea.Cmd {
		h.timers = append(h.timers, timer{d: d, fn: fn})
		return nil
	}
	h.send(h.m.Init())
	h.update(tea.WindowSizeMsg{Width: width, Height: height})
	h.update(store.ConnectionMsg{State: store.StateConnected})
	return mh
}

func (h *mouseHarness) list() *mouseList { return h.lists["containers"][0] }

func (h *harness) click(x, y int) {
	h.t.Helper()
	h.update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
}

func (h *harness) clickButton(x, y int, b tea.MouseButton) {
	h.t.Helper()
	h.update(tea.MouseClickMsg{X: x, Y: y, Button: b})
}

func (h *harness) wheel(x, y int, b tea.MouseButton) {
	h.t.Helper()
	h.update(tea.MouseWheelMsg{X: x, Y: y, Button: b})
}

func (h *harness) motion(x, y int, b tea.MouseButton) {
	h.t.Helper()
	h.update(tea.MouseMotionMsg{X: x, Y: y, Button: b})
}

func (h *harness) release(x, y int) {
	h.t.Helper()
	h.update(tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft})
}

// clickFooterHint clicks the middle of the footer hit for k, failing if the
// footer draws no hint for it.
func (h *harness) clickFooterHint(k string) {
	h.t.Helper()
	s := h.m.screen()
	_, hits := h.m.footerLayout()
	for _, hit := range hits {
		if hit.key == k {
			h.click((hit.x0+hit.x1)/2, s.footer)
			return
		}
	}
	h.t.Fatalf("no footer hint for %q in %q (hits %v)", k, h.footerLine(), hits)
}

// clickTab clicks the middle of the tab of resource idx, failing if it is
// not shown.
func (h *harness) clickTab(idx int) {
	h.t.Helper()
	for _, hit := range h.m.tabHits() {
		if hit.idx == idx {
			h.click((hit.x0+hit.x1)/2, h.m.screen().tabs)
			return
		}
	}
	h.t.Fatalf("no tab for resource %d in %v", idx, h.m.tabHits())
}

// noMouseMsgs fails if any view of h received a mouse message through
// Update (they reach views only through the mouse interfaces).
func noMouseMsgs(t *testing.T, h *harness) {
	t.Helper()
	for name, vs := range h.views {
		for _, v := range vs {
			for _, msg := range v.got {
				if _, ok := msg.(tea.MouseMsg); ok {
					t.Errorf("%s view received %T", name, msg)
				}
			}
		}
	}
}

// --- 6.1 WithMouse and the mouse mode ---

// Spec "Mouse reporting": the terminal is asked for cell motion (presses,
// releases, wheel and motion with a button held) only while the mouse is
// on; without the option it is off.
func TestMouseModeOption(t *testing.T) {
	for _, tc := range []struct {
		name string
		opts []Option
		want tea.MouseMode
	}{
		{"absent", nil, tea.MouseModeNone},
		{"off", []Option{WithMouse(false, nil)}, tea.MouseModeNone},
		{"on", []Option{WithMouse(true, nil)}, tea.MouseModeCellMotion},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarnessAt(t, "containers", tc.opts...)
			if got := h.m.View().MouseMode; got != tc.want {
				t.Errorf("MouseMode %v, want %v", got, tc.want)
			}
			if !h.m.View().AltScreen {
				t.Error("AltScreen lost")
			}
		})
	}
}

// Once quitting, the screen is blank and no mouse events are asked for.
func TestMouseModeOffWhenQuitting(t *testing.T) {
	h := newHarnessAt(t, "containers", WithMouse(true, nil))
	h.press("q")
	if got := h.m.View().MouseMode; got != tea.MouseModeNone {
		t.Errorf("MouseMode %v after quitting, want none", got)
	}
}

// --- 6.2 handleMouse: wheel, clicks on rows, tabs and footer hints ---

// Spec "Wheel moves the selection in lists" and "Wheel outside the content
// area".
func TestMouseWheelList(t *testing.T) {
	h := newMouseHarness(t, 100, 30, mouseRows(3), false)
	s := h.m.screen()
	mid := s.content.x + s.content.w/2
	h.wheel(mid, s.content.y+1, tea.MouseWheelDown)
	if got := h.list().selected(); got != "r2" {
		t.Fatalf("after wheel down selected %q, want r2", got)
	}
	h.wheel(mid, s.content.y+1, tea.MouseWheelDown)
	h.wheel(mid, s.content.y+1, tea.MouseWheelDown)
	if got := h.list().selected(); got != "r3" {
		t.Errorf("wheel past the end selected %q, want r3", got)
	}
	h.wheel(mid, s.content.y+s.content.h-1, tea.MouseWheelUp)
	if got := h.list().selected(); got != "r2" {
		t.Errorf("after wheel up selected %q, want r2", got)
	}
	for _, b := range []tea.MouseButton{tea.MouseWheelLeft, tea.MouseWheelRight} {
		h.wheel(mid, s.content.y+1, b)
	}
	if got := h.list().selected(); got != "r2" {
		t.Errorf("horizontal wheel selected %q, want r2", got)
	}

	outside := map[string][2]int{
		"header":          {mid, 0},
		"tab line":        {mid, s.tabs},
		"frame top edge":  {mid, s.content.y - 1},
		"frame left side": {0, s.content.y + 1},
		"track":           {s.track.x, s.content.y + 1},
		"frame bottom":    {mid, s.content.y + s.content.h},
		"footer":          {mid, s.footer},
		"beyond":          {mid, h.m.height + 3},
	}
	for name, at := range outside {
		for _, b := range []tea.MouseButton{tea.MouseWheelDown, tea.MouseWheelUp} {
			h.wheel(at[0], at[1], b)
		}
		if got := h.list().selected(); got != "r2" {
			t.Errorf("wheel over the %s: selected %q, want r2", name, got)
		}
	}
	noMouseMsgs(t, h.harness)
}

// Spec "Wheel over the detail pane": the pane is outside the content area.
func TestMouseWheelOverPane(t *testing.T) {
	h := newMouseHarness(t, 160, 30, mouseRows(3), true)
	s := h.m.screen()
	if s.pane.empty() {
		t.Fatal("setup: no pane")
	}
	h.wheel(s.pane.x+s.pane.w/2, s.pane.y+1, tea.MouseWheelDown)
	h.click(s.pane.x+s.pane.w/2, s.pane.y+1)
	if got := h.list().selected(); got != "r1" {
		t.Errorf("wheel and click over the pane selected %q, want r1", got)
	}
	// The list beside it still takes the wheel.
	h.wheel(s.content.x+1, s.content.y+1, tea.MouseWheelDown)
	if got := h.list().selected(); got != "r2" {
		t.Errorf("wheel over the list selected %q, want r2", got)
	}
}

// Spec "Wheel scrolls logs and inspect": wheel steps reach a pager view as
// vertical and horizontal steps.
func TestMouseWheelPager(t *testing.T) {
	h := newMouseHarness(t, 100, 30, mouseRows(3), false)
	v := &pagerView{detailView: detailView{crumbs: []string{"web", "inspect"}}, lines: 100}
	h.update(pushMsg{view: v})
	s := h.m.screen()
	x, y := s.content.x+2, s.content.y+2
	for _, b := range []tea.MouseButton{tea.MouseWheelDown, tea.MouseWheelUp, tea.MouseWheelRight, tea.MouseWheelLeft} {
		h.wheel(x, y, b)
	}
	want := [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}}
	if !slices.Equal(v.wheels, want) {
		t.Errorf("Wheel calls %v, want %v", v.wheels, want)
	}
	h.wheel(x, y, tea.MouseWheelDown)
	if first, last, _ := v.pager.Visible(); first != 4 || last != 4+s.content.h-1 {
		t.Errorf("after one step down showing %d-%d, want from 4", first, last)
	}
}

// Spec "Click selects a row".
func TestMouseClickRow(t *testing.T) {
	h := newMouseHarness(t, 100, 30, mouseRows(3), false)
	s := h.m.screen()
	x := s.content.x + 5
	h.click(x, s.content.y+3) // line 0 is the column header
	if got := h.list().selected(); got != "r3" {
		t.Fatalf("click on the third row selected %q, want r3", got)
	}
	h.click(x, s.content.y) // the column header
	if got := h.list().selected(); got != "r3" {
		t.Errorf("click on the header selected %q, want r3", got)
	}
	h.click(x, s.content.y+10) // below the rows
	if got := h.list().selected(); got != "r3" {
		t.Errorf("click below the rows selected %q, want r3", got)
	}
	h.click(x, s.content.y+1)
	if got := h.list().selected(); got != "r1" {
		t.Errorf("click on the first row selected %q, want r1", got)
	}
	if want := []int{3, 10, 1}; !slices.Equal(h.list().clicks, want) {
		t.Errorf("ClickLine lines %v, want %v (relative to the content area; the header press goes to ClickHeader)", h.list().clicks, want)
	}
	if want := []int{5}; !slices.Equal(h.list().headers, want) {
		t.Errorf("ClickHeader x %v, want %v", h.list().headers, want)
	}
	// The frame's edges and the header are not the content.
	for _, at := range [][2]int{{0, s.content.y + 2}, {x, s.content.y - 1}, {x, 0}} {
		h.click(at[0], at[1])
	}
	if got := len(h.list().clicks); got != 3 {
		t.Errorf("ClickLine called %d times, want 3: clicks outside the content reached it", got)
	}
	noMouseMsgs(t, h.harness)
}

// Spec "Click selects a row" in a scrolled list, and "Click keeps marks".
func TestMouseClickScrolledKeepsMarks(t *testing.T) {
	h := newMouseHarness(t, 100, 26, mouseRows(40), false) // a 21-line content area: 20 rows
	all := func(components.Row) bool { return true }
	h.list().table.ToggleMark(all) // r1, then r2 is selected
	h.list().table.ToggleMark(all) // r2
	if m, _ := h.list().table.MarkCounts(); m != 2 {
		t.Fatalf("setup: %d marked", m)
	}
	for range 30 {
		h.press("down")
	}
	s := h.m.screen()
	first, _, _ := h.list().table.Window()
	h.click(s.content.x+5, s.content.y+1)
	if got, want := h.list().selected(), fmt.Sprintf("r%d", first); got != want {
		t.Errorf("click on the body's first line selected %q, want %q", got, want)
	}
	if !h.list().table.IsMarked("r1") || !h.list().table.IsMarked("r2") {
		t.Error("click changed the marks")
	}
}

// Spec "Click switches resources".
func TestMouseClickTab(t *testing.T) {
	h := newMouseHarness(t, 100, 30, mouseRows(3), false)
	h.clickTab(1)
	if h.m.rootIdx != 1 || h.location() != "drydock > images" {
		t.Fatalf("after clicking images: root %d, location %q", h.m.rootIdx, h.location())
	}
	h.clickTab(0)
	if h.m.rootIdx != 0 || len(h.lists["containers"]) != 2 {
		t.Fatalf("after clicking containers: root %d, %d containers views", h.m.rootIdx, len(h.lists["containers"]))
	}

	// The active sole tab: nothing changes, the filter is kept.
	h.press("/")
	h.typeText("row002")
	h.press("enter")
	h.clickTab(0)
	if n := len(h.lists["containers"]); n != 2 {
		t.Errorf("clicking the active tab built a new view (%d views)", n)
	}
	if f := h.lists["containers"][1].table.Filter(); f != "row002" {
		t.Errorf("filter %q after clicking the active tab, want row002", f)
	}

	// From a drill-down, the active tab replaces the stack, as `1` does.
	h.press("l")
	if len(h.m.stack) != 2 {
		t.Fatal("setup: no drill-down")
	}
	h.clickTab(0)
	if len(h.m.stack) != 1 || len(h.lists["containers"]) != 3 {
		t.Errorf("clicking the tab from a drill-down: stack %d, %d containers views", len(h.m.stack), len(h.lists["containers"]))
	}

	// Between two tabs and beside them: nothing.
	hits := h.m.tabHits()
	y := h.m.screen().tabs
	for _, x := range []int{0, hits[0].x1, hits[1].x1, hits[len(hits)-1].x1 + 2} {
		h.click(x, y)
	}
	if h.m.rootIdx != 0 || len(h.lists["containers"]) != 3 {
		t.Errorf("a click beside the tabs switched: root %d", h.m.rootIdx)
	}
	noMouseMsgs(t, h.harness)
}

// Spec "Short tab labels": every tab is clickable at every width, whatever
// labels the strip shows, while it shows that tab's cells.
func TestMouseClickTabsSweep(t *testing.T) {
	for _, width := range []int{40, 60, 80, 100, 160} {
		h := newHarnessAt(t, "containers", WithMouse(true, nil))
		h.update(tea.WindowSizeMsg{Width: width, Height: 24})
		h.loaded()
		for _, hit := range h.m.tabHits() {
			for _, x := range []int{hit.x0, hit.x1 - 1} {
				h.click(x, h.m.screen().tabs)
				if h.m.rootIdx != hit.idx {
					t.Errorf("width %d: click at %d on tab %d left root %d", width, x, hit.idx, h.m.rootIdx)
				}
			}
		}
	}
	h := newHarnessAt(t, "containers", WithMouse(true, nil))
	h.update(tea.WindowSizeMsg{Width: 80, Height: 24})
	h.loaded()
	if !strings.Contains(h.plainLines()[1], "2 im (34)") {
		t.Fatalf("setup: tab line %q has no short labels", h.plainLines()[1])
	}
	h.clickTab(1)
	if h.m.rootIdx != 1 {
		t.Errorf("clicking `2 im (34)` left root %d", h.m.rootIdx)
	}
}

// Spec "Click runs a footer hint".
func TestMouseClickFooter(t *testing.T) {
	h := newMouseHarness(t, 100, 30, mouseRows(3), false)

	h.clickFooterHint("d")
	if h.m.overlay != overlayConfirm {
		t.Fatalf("clicking d delete: overlay %v, want the confirmation", h.m.overlay)
	}
	// With the confirmation open, a row click does nothing.
	s := h.m.screen()
	h.click(s.content.x+5, s.content.y+2)
	if got := h.list().selected(); got != "r1" || h.m.overlay != overlayConfirm {
		t.Errorf("row click behind the confirmation: selected %q, overlay %v", got, h.m.overlay)
	}
	// A footer hint click goes to the confirmation as its key would: any key
	// but y cancels it, so the hint neither runs nor confirms.
	h.clickFooterHint("l")
	if h.m.overlay != overlayNone || len(h.m.stack) != 1 || h.m.quitting {
		t.Errorf("clicking l logs with the confirmation open: overlay %v, stack %d, quitting %v", h.m.overlay, len(h.m.stack), h.m.quitting)
	}
	if len(h.containers().deleted) != 0 {
		t.Fatal("a footer click confirmed the delete")
	}
	h.clickFooterHint("d")
	if h.m.overlay != overlayConfirm {
		t.Fatalf("clicking d delete again: overlay %v, want the confirmation", h.m.overlay)
	}
	h.clickFooterHint("q")
	if h.m.overlay != overlayNone || h.m.quitting {
		t.Errorf("clicking q quit with the confirmation open: overlay %v, quitting %v", h.m.overlay, h.m.quitting)
	}
	if len(h.containers().deleted) != 0 {
		t.Fatal("deleted without confirming")
	}

	h.clickFooterHint("?")
	if h.m.overlay != overlayHelp {
		t.Fatalf("clicking ? help: overlay %v, want help", h.m.overlay)
	}
	h.clickFooterHint("esc")
	if h.m.overlay != overlayNone {
		t.Fatalf("clicking esc close: overlay %v, want none", h.m.overlay)
	}

	h.clickFooterHint("l")
	if got := h.location(); got != "drydock > containers > row001 > logs" {
		t.Errorf("clicking l logs: location %q", got)
	}
	noMouseMsgs(t, h.harness)
}

// Spec "Status shown" and the cells between hints: no action.
func TestMouseClickFooterOutsideHints(t *testing.T) {
	h := newMouseHarness(t, 100, 30, mouseRows(3), false)
	h.send(Error("boom"))
	s := h.m.screen()
	for x := range h.m.width {
		if _, hits := h.m.footerLayout(); slices.ContainsFunc(hits, func(hit footerHit) bool { return x >= hit.x0 && x < hit.x1 }) {
			continue
		}
		h.click(x, s.footer)
		if h.m.overlay != overlayNone || len(h.m.stack) != 1 || h.m.quitting {
			t.Fatalf("click at %d outside every hint of %q acted", x, h.footerLine())
		}
	}
}

// With the command bar open, its input in the footer has no hint, and the
// input keys' hints act as the keys do.
func TestMouseClickFooterCommandBar(t *testing.T) {
	h := newMouseHarness(t, 100, 30, mouseRows(3), false)
	h.press(":")
	h.typeText("im")
	h.click(3, h.m.screen().footer) // the input
	if h.m.overlay != overlayCommand || h.m.command.Value() != "im" {
		t.Fatalf("click on the input: overlay %v, value %q", h.m.overlay, h.m.command.Value())
	}
	h.clickFooterHint("enter")
	if h.m.overlay != overlayNone || h.m.rootIdx != 1 {
		t.Errorf("clicking enter: overlay %v, root %d, want images", h.m.overlay, h.m.rootIdx)
	}
}

// Spec "Filtering": while the filter has the keyboard, the wheel and
// clicks on the list do nothing, and the filter keeps the keyboard.
func TestMouseWhileFiltering(t *testing.T) {
	h := newMouseHarness(t, 100, 30, mouseRows(40), false)
	h.press("/")
	s := h.m.screen()
	h.wheel(s.content.x+5, s.content.y+3, tea.MouseWheelDown)
	h.click(s.content.x+5, s.content.y+3)
	h.click(s.track.x, s.track.y+s.track.h-1)
	h.clickTab(1)
	if got := h.list().selected(); got != "r1" {
		t.Errorf("selected %q while filtering, want r1", got)
	}
	if !h.m.top().InputFocused() || h.m.rootIdx != 0 || h.m.dragging {
		t.Errorf("filter focused %v, root %d, dragging %v", h.m.top().InputFocused(), h.m.rootIdx, h.m.dragging)
	}
	if len(h.list().clicks) != 0 {
		t.Errorf("ClickLine called while filtering: %v", h.list().clicks)
	}
	// The footer's input keys still act.
	h.clickFooterHint("esc")
	if h.m.top().InputFocused() {
		t.Error("clicking esc left the filter focused")
	}
}

// Spec "Mouse follows the keyboard's focus rules": while the help overlay,
// the command bar or a prompt is open, the wheel and presses on rows, tabs
// and the track do nothing, and the overlay stays open. None of these
// focuses the top view's input, so only the overlay check guards them.
func TestMouseWhileOverlayOpen(t *testing.T) {
	cases := []struct {
		name string
		open func(h *mouseHarness)
		want overlay
	}{
		{"help", func(h *mouseHarness) { h.press("?") }, overlayHelp},
		{"command bar", func(h *mouseHarness) { h.press(":") }, overlayCommand},
		{"prompt", func(h *mouseHarness) { h.update(promptMsg{title: "name?"}) }, overlayPrompt},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newMouseHarness(t, 100, 26, mouseRows(101), false)
			tc.open(h)
			if h.m.overlay != tc.want {
				t.Fatalf("setup: overlay %v, want %v", h.m.overlay, tc.want)
			}
			s := h.m.screen()
			h.wheel(s.content.x+5, s.content.y+3, tea.MouseWheelDown)
			h.click(s.content.x+5, s.content.y+3)
			h.clickTab(1)
			h.click(s.track.x, s.track.y+s.track.h-1)
			h.motion(s.track.x, s.track.y+5, tea.MouseLeft)
			if got := h.list().selected(); got != "r1" {
				t.Errorf("selected %q behind the overlay, want r1", got)
			}
			if h.m.overlay != tc.want || h.m.rootIdx != 0 || h.m.dragging {
				t.Errorf("overlay %v, root %d, dragging %v", h.m.overlay, h.m.rootIdx, h.m.dragging)
			}
			if len(h.list().clicks) != 0 {
				t.Errorf("ClickLine called behind the overlay: %v", h.list().clicks)
			}
			noMouseMsgs(t, h.harness)
		})
	}
}

// Spec "Middle click": buttons other than the left and the right do nothing
// anywhere (the right button is TestMouseRightClick's).
func TestMouseOtherButtons(t *testing.T) {
	h := newMouseHarness(t, 100, 26, mouseRows(40), false)
	s := h.m.screen()
	at := [][2]int{
		{s.content.x + 5, s.content.y + 3},
		{s.track.x, s.track.y + s.track.h - 1},
	}
	for _, hit := range h.m.tabHits() {
		at = append(at, [2]int{hit.x0, s.tabs})
	}
	_, fhits := h.m.footerLayout()
	for _, hit := range fhits {
		at = append(at, [2]int{hit.x0, s.footer})
	}
	for _, b := range []tea.MouseButton{tea.MouseMiddle, tea.MouseBackward, tea.MouseForward} {
		for _, p := range at {
			h.clickButton(p[0], p[1], b)
		}
	}
	if got := h.list().selected(); got != "r1" || h.m.rootIdx != 0 || h.m.overlay != overlayNone || h.m.quitting || h.m.dragging {
		t.Errorf("other buttons acted: selected %q, root %d, overlay %v, quitting %v, dragging %v",
			got, h.m.rootIdx, h.m.overlay, h.m.quitting, h.m.dragging)
	}
	noMouseMsgs(t, h.harness)
}

// --- 6.3 scrollbar press and drag ---

// Spec "Click the middle of a list's track".
func TestMouseTrackClick(t *testing.T) {
	h := newMouseHarness(t, 100, 26, mouseRows(101), false)
	s := h.m.screen()
	if s.track.h != 21 {
		t.Fatalf("setup: track of %d lines, want 21", s.track.h)
	}
	h.click(s.track.x, s.track.y+10) // its 11th line
	if got := h.list().selected(); got != "r51" {
		t.Errorf("click on the track's 11th line selected %q, want r51", got)
	}
	if first, shown, _ := h.list().table.Window(); 51 < first || 51 >= first+shown {
		t.Errorf("row 51 not shown: window from %d, %d rows", first, shown)
	}
	h.release(s.track.x, s.track.y+10)
	h.click(s.track.x, s.track.y+s.track.h-1)
	if got := h.list().selected(); got != "r101" {
		t.Errorf("click on the track's last line selected %q, want r101", got)
	}
	h.release(s.track.x, s.track.y+s.track.h-1)
	h.click(s.track.x, s.track.y)
	if got := h.list().selected(); got != "r1" {
		t.Errorf("click on the track's first line selected %q, want r1", got)
	}
}

// Spec "Drag the thumb", "Drag beyond the track" and "Release ends the
// drag".
func TestMouseTrackDrag(t *testing.T) {
	h := newMouseHarness(t, 100, 26, mouseRows(101), false)
	s := h.m.screen()
	h.click(s.track.x, s.track.y)
	if !h.m.dragging {
		t.Fatal("a press on the track started no drag")
	}
	h.motion(s.track.x, s.track.y+10, tea.MouseLeft)
	if got := h.list().selected(); got != "r51" {
		t.Errorf("drag to the 11th line selected %q, want r51", got)
	}
	h.motion(s.track.x+7, h.m.height+5, tea.MouseLeft) // below the frame, off the column
	if got := h.list().selected(); got != "r101" {
		t.Errorf("drag below the frame selected %q, want r101", got)
	}
	h.motion(s.track.x, -3, tea.MouseLeft) // above the track
	if got := h.list().selected(); got != "r1" {
		t.Errorf("drag above the track selected %q, want r1", got)
	}
	h.motion(s.track.x, s.track.y+s.track.h-1, tea.MouseLeft)
	h.release(s.track.x, s.track.y+s.track.h-1)
	if h.m.dragging {
		t.Fatal("release left the drag on")
	}
	h.motion(s.track.x, s.track.y, tea.MouseLeft)
	h.motion(s.track.x, s.track.y, tea.MouseNone)
	if got := h.list().selected(); got != "r101" {
		t.Errorf("motion after the release selected %q, want r101", got)
	}
}

// A drag ends on motion with no button held (its release was lost), on a
// new press, and when the view it scrolls is no longer on top.
func TestMouseTrackDragEnds(t *testing.T) {
	h := newMouseHarness(t, 100, 26, mouseRows(101), false)
	s := h.m.screen()

	h.click(s.track.x, s.track.y)
	h.motion(s.track.x, s.track.y+5, tea.MouseNone)
	if h.m.dragging {
		t.Error("motion with no button left the drag on")
	}

	h.click(s.track.x, s.track.y)
	h.click(s.content.x+5, s.content.y+2) // a press elsewhere
	if h.m.dragging {
		t.Error("a press off the track left the drag on")
	}

	h.click(s.track.x, s.track.y)
	h.press("l") // a pushed view takes the top
	h.motion(s.track.x, s.track.y+10, tea.MouseLeft)
	if h.m.dragging {
		t.Error("the drag survived its view leaving the top")
	}
	h.press("esc")
	if got := h.list().selected(); got != "r1" {
		t.Errorf("the drag moved the list after it left the top: %q", got)
	}

	h.click(s.track.x, s.track.y)
	h.update(confirmMsg{title: "x?", onYes: nil})
	h.motion(s.track.x, s.track.y+10, tea.MouseLeft)
	if h.m.dragging || h.list().selected() != "r1" {
		t.Errorf("the drag went on behind a confirmation: dragging %v, selected %q", h.m.dragging, h.list().selected())
	}
	h.press("esc")

	// An input taking the keyboard mid-drag ends it.
	h.click(s.track.x, s.track.y)
	h.press("/")
	h.motion(s.track.x, s.track.y+10, tea.MouseLeft)
	if h.m.dragging || h.list().selected() != "r1" {
		t.Errorf("the drag went on while the filter had the keyboard: dragging %v, selected %q", h.m.dragging, h.list().selected())
	}
	h.press("esc")
	if h.m.top().InputFocused() {
		t.Fatal("setup: esc left the filter focused")
	}

	// The terminal shrinking below the frame mid-drag removes the track
	// and ends the drag.
	h.click(s.track.x, s.track.y)
	h.update(tea.WindowSizeMsg{Width: 30, Height: 26})
	if !h.m.screen().track.empty() {
		t.Fatalf("setup: a track is still drawn at 30 columns: %+v", h.m.screen().track)
	}
	h.motion(s.track.x, s.track.y+10, tea.MouseLeft)
	if h.m.dragging || h.list().selected() != "r1" {
		t.Errorf("the drag went on with no track: dragging %v, selected %q", h.m.dragging, h.list().selected())
	}
}

// Spec "Track beside the detail pane": the divider is the list's track.
func TestMouseTrackBesidePane(t *testing.T) {
	h := newMouseHarness(t, 160, 26, mouseRows(101), true)
	s := h.m.screen()
	if s.body != bodyPane {
		t.Fatal("setup: no pane")
	}
	h.press("G")
	h.click(s.track.x, s.track.y)
	if got := h.list().selected(); got != "r1" {
		t.Errorf("click on the divider's first line selected %q, want r1", got)
	}
	// The frame's right side, beside the pane, is not a track.
	h.release(s.track.x, s.track.y)
	h.click(h.m.width-1, s.track.y+s.track.h-1)
	if got := h.list().selected(); got != "r1" || h.m.dragging {
		t.Errorf("click on the right side: selected %q, dragging %v", got, h.m.dragging)
	}
}

// Spec "No thumb": with every row shown, a track press does nothing.
func TestMouseTrackNoThumb(t *testing.T) {
	h := newMouseHarness(t, 100, 26, mouseRows(3), false)
	h.press("down")
	s := h.m.screen()
	h.click(s.track.x, s.track.y)
	h.click(s.track.x, s.track.y+s.track.h-1)
	if got := h.list().selected(); got != "r2" || h.m.dragging {
		t.Errorf("track press with no thumb: selected %q, dragging %v", got, h.m.dragging)
	}
}

// Spec "Click the bottom of the track" for a window of lines, and the
// one-line seek of a pager.
func TestMouseTrackPager(t *testing.T) {
	// 25 lines: a 20-line content area under the 5 lines of chrome.
	h := newMouseHarness(t, 100, 25, mouseRows(3), false)
	v := &pagerView{detailView: detailView{crumbs: []string{"web", "inspect"}}, lines: 100}
	h.update(pushMsg{view: v})
	s := h.m.screen()
	if s.content.h != 20 {
		t.Fatalf("setup: content of %d lines, want 20", s.content.h)
	}
	h.click(s.track.x, s.track.y+s.track.h-1)
	if first, last, _ := v.pager.Visible(); first != 81 || last != 100 {
		t.Errorf("click on the track's last line shows %d-%d, want 81-100", first, last)
	}
	h.motion(s.track.x, s.track.y, tea.MouseLeft)
	if first, last, _ := v.pager.Visible(); first != 1 || last != 20 {
		t.Errorf("drag to the track's first line shows %d-%d, want 1-20", first, last)
	}
}

func TestSeekTrack(t *testing.T) {
	var got []float64
	sk := seekFunc(func(f float64) { got = append(got, f) })
	track := rect{9, 3, 1, 5}
	for _, y := range []int{-10, 3, 4, 5, 7, 8, 50} {
		seekTrack(sk, track, y)
	}
	if want := []float64{0, 0, 0.25, 0.5, 1, 1, 1}; !slices.Equal(got, want) {
		t.Errorf("fractions %v, want %v", got, want)
	}
	got = nil
	seekTrack(sk, rect{0, 0, 1, 1}, 0)
	seekTrack(sk, rect{0, 0, 1, 0}, 0)
	if want := []float64{0}; !slices.Equal(got, want) {
		t.Errorf("one-line and empty tracks: %v, want %v", got, want)
	}
}

type seekFunc func(float64)

func (f seekFunc) Seek(x float64) { f(x) }

// --- 6.4 the `m` toggle ---

// Spec "Toggling the mouse": `m` turns the mouse off and on, saves the
// setting and names the new state in the status area, without a glyph.
func TestMouseToggle(t *testing.T) {
	h := newMouseHarness(t, 100, 30, mouseRows(3), false)
	h.press("m")
	if got := h.m.View().MouseMode; got != tea.MouseModeNone {
		t.Errorf("after m: MouseMode %v, want none", got)
	}
	if got := h.statusLine(); got != mouseOffText {
		t.Errorf("after m: status %q, want %q", got, mouseOffText)
	}
	h.press("m")
	if got := h.m.View().MouseMode; got != tea.MouseModeCellMotion {
		t.Errorf("after m m: MouseMode %v, want cell motion", got)
	}
	if got := h.statusLine(); got != mouseOnText {
		t.Errorf("after m m: status %q, want %q", got, mouseOnText)
	}
	for _, g := range []string{"✓", "✗"} {
		if strings.Contains(h.footerLine(), g) {
			t.Errorf("status %q shows %s", h.footerLine(), g)
		}
	}
	if h.m.status.kind != statusInfo {
		t.Errorf("status kind %v, want info", h.m.status.kind)
	}
	if want := []bool{false, true}; !slices.Equal(h.toggles, want) {
		t.Errorf("callback calls %v, want %v", h.toggles, want)
	}
	if len(h.statusTimers()) == 0 {
		t.Error("the toggle's status never expires")
	}
}

// Without a callback the toggle still works for the session.
func TestMouseToggleNoCallback(t *testing.T) {
	h := newHarnessAt(t, "containers")
	h.press("m")
	if got := h.m.View().MouseMode; got != tea.MouseModeCellMotion {
		t.Errorf("MouseMode %v, want cell motion", got)
	}
}

// Spec "Typing in a filter": a focused input types `m`.
func TestMouseToggleTypedInFilter(t *testing.T) {
	h := newMouseHarness(t, 100, 30, mouseRows(3), false)
	h.press("/", "m")
	if f := h.list().table.Filter(); f != "m" {
		t.Errorf("filter %q, want m", f)
	}
	if !h.m.mouse || len(h.toggles) != 0 {
		t.Errorf("m in the filter toggled the mouse: on %v, calls %v", h.m.mouse, h.toggles)
	}
	h.press("esc", ":", "m")
	if h.m.command.Value() != "m" || !h.m.mouse {
		t.Errorf("m in the command bar: value %q, mouse %v", h.m.command.Value(), h.m.mouse)
	}
}

// With help open, `m` does not toggle (the help overlay takes every key).
func TestMouseToggleHelpOpen(t *testing.T) {
	h := newMouseHarness(t, 100, 30, mouseRows(3), false)
	h.press("?", "m")
	if !h.m.mouse || len(h.toggles) != 0 || h.m.overlay != overlayHelp {
		t.Errorf("m with help open: mouse %v, calls %v, overlay %v", h.m.mouse, h.toggles, h.m.overlay)
	}
}

// Spec "In the logs view": `m` toggles in a pushed view too, and never
// reaches the view.
func TestMouseToggleInLogs(t *testing.T) {
	h := newMouseHarness(t, 100, 30, mouseRows(3), false)
	rec := &recordingView{detailView: detailView{crumbs: []string{"web", "logs"}}}
	h.update(pushMsg{view: rec})
	h.press("m")
	if h.m.mouse || len(h.toggles) != 1 {
		t.Errorf("m in logs: mouse %v, calls %v", h.m.mouse, h.toggles)
	}
	if len(rec.keys) != 0 {
		t.Errorf("logs view got %v", rec.keys)
	}
}

// recordingView is a detail view that records the keys it receives.
type recordingView struct {
	detailView
	keys []string
}

func (v *recordingView) Update(msg tea.Msg) tea.Cmd {
	if k, ok := msg.(tea.KeyPressMsg); ok {
		v.keys = append(v.keys, k.String())
	}
	return nil
}

// Spec "Turn the mouse off": mouse messages already queued are ignored, and
// the toggle ends a drag.
func TestMouseIgnoredWhileOff(t *testing.T) {
	h := newMouseHarness(t, 100, 26, mouseRows(101), false)
	s := h.m.screen()
	h.click(s.track.x, s.track.y)
	h.press("m")
	if h.m.dragging {
		t.Error("the toggle left the drag on")
	}
	h.motion(s.track.x, s.track.y+10, tea.MouseLeft)
	h.wheel(s.content.x+5, s.content.y+3, tea.MouseWheelDown)
	h.click(s.content.x+5, s.content.y+3)
	h.click(s.track.x, s.track.y+10)
	h.clickTab(1)
	h.clickFooterHint("?")
	if got := h.list().selected(); got != "r1" || h.m.rootIdx != 0 || h.m.overlay != overlayNone || h.m.dragging {
		t.Errorf("mouse off, yet: selected %q, root %d, overlay %v, dragging %v", got, h.m.rootIdx, h.m.overlay, h.m.dragging)
	}
	noMouseMsgs(t, h.harness)
}

// Mouse messages before the first size, or on a blank screen, do nothing
// and do not panic.
func TestMouseBeforeSize(t *testing.T) {
	m := New([]Resource{{Name: "containers", New: func(store.Snapshot) View { return newListView("containers") }}},
		"containers", WithMouse(true, nil))
	for _, msg := range []tea.Msg{
		tea.MouseClickMsg{X: 0, Y: 0, Button: tea.MouseLeft},
		tea.MouseWheelMsg{X: 0, Y: 0, Button: tea.MouseWheelDown},
		tea.MouseMotionMsg{X: 0, Y: 0, Button: tea.MouseLeft},
		tea.MouseReleaseMsg{X: 0, Y: 0, Button: tea.MouseLeft},
	} {
		if _, cmd := m.Update(msg); cmd != nil {
			t.Errorf("%T before the first size returned a command", msg)
		}
	}
	if m.dragging {
		t.Error("dragging on a blank screen")
	}
}

// Spec "Clicking a column title": a left press on line 0 of the content
// area reaches the view as ClickHeader with the x of the press relative to
// the content area, with the detail pane shown too, and does not reach
// ClickLine. Any other line still does.
func TestMouseClickHeader(t *testing.T) {
	for _, pane := range []bool{false, true} {
		t.Run(fmt.Sprintf("pane=%v", pane), func(t *testing.T) {
			h := newMouseHarness(t, 160, 30, mouseRows(3), pane)
			s := h.m.screen()
			// NAME is drawn after the table's two gutter cells.
			h.click(s.content.x+2, s.content.y)
			h.click(s.content.x+40, s.content.y) // blank cell past the titles' text
			h.click(s.content.x+2, s.content.y+1)
			l := h.list()
			if want := []int{2, 40}; !slices.Equal(l.headers, want) {
				t.Errorf("ClickHeader x = %v, want %v (relative to the content area)", l.headers, want)
			}
			if l.titleCols[0] != 0 {
				t.Errorf("the NAME title is column %d for the table, want 0", l.titleCols[0])
			}
			if want := []int{1}; !slices.Equal(l.clicks, want) {
				t.Errorf("ClickLine lines %v, want %v: the header press reached it", l.clicks, want)
			}
			// Outside the content area the header line is not a title line.
			h.click(s.content.x-1, s.content.y)
			h.click(s.content.x+2, s.content.y-1)
			if len(l.headers) != 2 {
				t.Errorf("ClickHeader called %d times, want 2: a press outside the content reached it", len(l.headers))
			}
			noMouseMsgs(t, h.harness)
		})
	}
}

// Spec "Clicking a column title": other buttons, a click while filtering,
// an open overlay or the mouse turned off never reach ClickHeader.
func TestMouseClickHeaderBlocked(t *testing.T) {
	h := newMouseHarness(t, 100, 30, mouseRows(3), false)
	s := h.m.screen()
	x, y := s.content.x+2, s.content.y
	h.clickButton(x, y, tea.MouseRight)
	h.clickButton(x, y, tea.MouseMiddle)
	if n := len(h.list().headers); n != 0 {
		t.Fatalf("ClickHeader called %d times by other buttons", n)
	}

	h.press("/")
	h.click(x, y)
	if n := len(h.list().headers); n != 0 {
		t.Errorf("ClickHeader called %d times while filtering", n)
	}
	if !h.m.top().InputFocused() {
		t.Error("a header click took the filter's focus")
	}
	h.press("esc")

	h.press("?")
	h.click(x, y)
	if n := len(h.list().headers); n != 0 {
		t.Errorf("ClickHeader called %d times with the help open", n)
	}
	h.press("esc")

	h.press("m") // mouse off
	h.click(x, y)
	if n := len(h.list().headers); n != 0 {
		t.Errorf("ClickHeader called %d times with the mouse off", n)
	}
	noMouseMsgs(t, h.harness)
}

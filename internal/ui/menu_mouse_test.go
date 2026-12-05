package ui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/alexnakagama/drydock/internal/store"
)

// rowPoint returns a cell on the list's body line y (0 is the column header).
func (h *mouseHarness) rowPoint(y int) (int, int) {
	s := h.m.screen()
	return s.content.x + 2, s.content.y + y
}

func (h *mouseHarness) rightClickRow(y int) {
	h.t.Helper()
	x, py := h.rowPoint(y)
	h.clickButton(x, py, tea.MouseRight)
}

// openMenuByKey opens the menu on a mouseHarness with the keyboard.
func (h *mouseHarness) openMenuByKey() {
	h.t.Helper()
	h.press(".")
	if h.m.overlay != overlayMenu {
		h.t.Fatalf("overlay = %v, want the menu", h.m.overlay)
	}
}

// entryPoint returns a cell on the line of menu entry i, inside the menu.
func entryPoint(t *testing.T, m *Model, i int) (int, int) {
	t.Helper()
	r := m.menuRect()
	y := r.y + 1 + i - m.menuFirst
	if r.empty() || y <= r.y || y >= r.y+r.h {
		t.Fatalf("entry %d is not drawn in menu %+v (first %d)", i, r, m.menuFirst)
	}
	return r.x + 3, y
}

// Spec "Right-click opens the menu for a row": a right press on a row selects
// it and opens the menu, on the selected row too.
func TestMouseRightClick(t *testing.T) {
	t.Run("another row", func(t *testing.T) {
		h := newMouseHarness(t, 100, 26, mouseRows(40), false)
		h.rightClickRow(3)
		if got := h.list().selected(); got != "r3" {
			t.Errorf("selected %q, want r3", got)
		}
		if h.m.overlay != overlayMenu || h.m.menuOf != h.m.topID() || h.m.menuCursor != 0 {
			t.Errorf("overlay %v, menuOf %d, cursor %d; want the menu on the top view at entry 0", h.m.overlay, h.m.menuOf, h.m.menuCursor)
		}
		if got := h.m.menuTitle(); got != "Containers" {
			t.Errorf("menuTitle() = %q", got)
		}
	})
	t.Run("selected row", func(t *testing.T) {
		h := newMouseHarness(t, 100, 26, mouseRows(40), false)
		h.rightClickRow(1)
		if got := h.list().selected(); got != "r1" || h.m.overlay != overlayMenu {
			t.Errorf("selected %q, overlay %v; want r1 and the menu", got, h.m.overlay)
		}
	})
	t.Run("column header", func(t *testing.T) {
		h := newMouseHarness(t, 100, 26, mouseRows(40), false)
		h.rightClickRow(0)
		if got := h.list().selected(); got != "r1" || h.m.overlay != overlayNone {
			t.Errorf("selected %q, overlay %v; want r1 and no menu", got, h.m.overlay)
		}
	})
	t.Run("below the rows", func(t *testing.T) {
		h := newMouseHarness(t, 100, 26, mouseRows(3), false)
		h.rightClickRow(4)
		if got := h.list().selected(); got != "r1" || h.m.overlay != overlayNone {
			t.Errorf("selected %q, overlay %v; want r1 and no menu", got, h.m.overlay)
		}
	})
	t.Run("outside the content", func(t *testing.T) {
		h := newMouseHarness(t, 100, 26, mouseRows(40), false)
		s := h.m.screen()
		h.clickButton(s.track.x, s.track.y+3, tea.MouseRight)
		h.clickButton(0, 0, tea.MouseRight)
		if h.m.overlay != overlayNone {
			t.Errorf("overlay %v, want none", h.m.overlay)
		}
	})
	t.Run("filtering", func(t *testing.T) {
		h := newMouseHarness(t, 100, 26, mouseRows(40), false)
		h.press("/")
		if !h.list().InputFocused() {
			t.Fatal("filter not focused")
		}
		h.rightClickRow(3)
		if got := h.list().selected(); got != "r1" || h.m.overlay != overlayNone || !h.list().InputFocused() {
			t.Errorf("selected %q, overlay %v, focused %v; want nothing changed", got, h.m.overlay, h.list().InputFocused())
		}
	})
	t.Run("overlay open", func(t *testing.T) {
		h := newMouseHarness(t, 100, 26, mouseRows(40), false)
		h.press("?")
		h.rightClickRow(3)
		if got := h.list().selected(); got != "r1" || h.m.overlay != overlayHelp {
			t.Errorf("selected %q, overlay %v; want r1 and help", got, h.m.overlay)
		}
	})
	t.Run("no actions", func(t *testing.T) {
		// A row view that offers no action: the row is selected, no menu
		// opens, and the status says so.
		h := newMouseHarness(t, 100, 26, mouseRows(5), false)
		h.list().table.SetRows(nil)
		h.rightClickRow(1)
		if h.m.overlay != overlayNone {
			t.Errorf("overlay %v with no row, want none", h.m.overlay)
		}
		h2 := newMouseHarness(t, 100, 26, mouseRows(5), false)
		h2.list().table.SetRows(mouseRows(5))
		hl := &mouseListNoHelp{h2.list()}
		if len(hl.KeyHelp()) != 0 {
			t.Fatal("stub has help")
		}
		h2.m.stack[len(h2.m.stack)-1].view = hl
		h2.rightClickRow(2)
		if h2.m.overlay != overlayNone || h2.m.status.text != noActionsStatus {
			t.Errorf("overlay %v, status %q; want no menu and %q", h2.m.overlay, h2.m.status.text, noActionsStatus)
		}
	})
	t.Run("mouse off", func(t *testing.T) {
		h := newMouseHarness(t, 100, 26, mouseRows(40), false)
		h.press("m")
		if h.m.mouse {
			t.Fatal("the mouse is still on")
		}
		h.rightClickRow(3)
		if got := h.list().selected(); got != "r1" || h.m.overlay != overlayNone {
			t.Errorf("selected %q, overlay %v; want r1 and no menu", got, h.m.overlay)
		}
	})
	t.Run("with the pane", func(t *testing.T) {
		h := newMouseHarness(t, 160, 30, mouseRows(40), true)
		h.rightClickRow(2)
		if got := h.list().selected(); got != "r2" || h.m.overlay != overlayMenu {
			t.Errorf("selected %q, overlay %v; want r2 and the menu", got, h.m.overlay)
		}
	})
	noMouseMsgsAfter := newMouseHarness(t, 100, 26, mouseRows(40), false)
	noMouseMsgsAfter.rightClickRow(2)
	noMouseMsgs(t, noMouseMsgsAfter.harness)
}

// Spec "Mouse on an open menu".
func TestMouseOnMenu(t *testing.T) {
	open := func(t *testing.T) *mouseHarness {
		t.Helper()
		h := newMouseHarness(t, 100, 26, mouseRows(40), false)
		h.rightClickRow(2)
		if h.m.overlay != overlayMenu {
			t.Fatalf("overlay %v, want the menu", h.m.overlay)
		}
		return h
	}
	t.Run("click an entry", func(t *testing.T) {
		h := open(t)
		entries := h.m.menuEntries()
		i := slices.IndexFunc(entries, func(e menuEntry) bool { return e.key == "d" })
		if i < 0 {
			t.Fatalf("no delete entry in %v", menuKeys(entries))
		}
		x, y := entryPoint(t, h.m, i)
		h.click(x, y)
		if h.m.overlay != overlayConfirm {
			t.Errorf("overlay %v, want the delete confirmation", h.m.overlay)
		}
		if got := h.list().selected(); got != "r2" {
			t.Errorf("selected %q, want r2", got)
		}
	})
	t.Run("click the last entry", func(t *testing.T) {
		h := open(t)
		n := len(h.m.menuEntries())
		x, y := entryPoint(t, h.m, n-1)
		h.click(x, y)
		if h.m.overlay == overlayMenu {
			t.Error("the menu is still open after running an entry")
		}
	})
	t.Run("click the border", func(t *testing.T) {
		h := open(t)
		r := h.m.menuRect()
		for _, p := range [][2]int{{r.x + 3, r.y}, {r.x + 3, r.y + r.h - 1}, {r.x, r.y + 1}, {r.x + r.w - 1, r.y + 1}} {
			h.click(p[0], p[1])
			if h.m.overlay != overlayMenu || h.m.menuCursor != 0 {
				t.Fatalf("a click on the border at %v left overlay %v, cursor %d", p, h.m.overlay, h.m.menuCursor)
			}
		}
	})
	t.Run("click a row behind", func(t *testing.T) {
		h := open(t)
		x, y := h.rowPoint(4)
		if h.m.menuRect().contains(x, y) {
			t.Fatal("the test point is inside the menu")
		}
		h.click(x, y)
		if got := h.list().selected(); got != "r2" || h.m.overlay != overlayNone {
			t.Errorf("selected %q, overlay %v; want r2 and the menu closed", got, h.m.overlay)
		}
		if len(h.list().clicks) != 1 { // only the right click's ClickLine
			t.Errorf("ClickLine calls %v, want only the right click's", h.list().clicks)
		}
	})
	t.Run("right click outside", func(t *testing.T) {
		h := open(t)
		x, y := h.rowPoint(4)
		h.clickButton(x, y, tea.MouseRight)
		if got := h.list().selected(); got != "r2" || h.m.overlay != overlayNone {
			t.Errorf("selected %q, overlay %v; want r2 and the menu closed", got, h.m.overlay)
		}
	})
	t.Run("right click inside", func(t *testing.T) {
		h := open(t)
		x, y := entryPoint(t, h.m, 0)
		h.clickButton(x, y, tea.MouseRight)
		if h.m.overlay != overlayNone {
			t.Errorf("overlay %v, want the menu closed", h.m.overlay)
		}
	})
	t.Run("footer hint", func(t *testing.T) {
		h := open(t)
		h.clickFooterHint("esc")
		if h.m.overlay != overlayNone {
			t.Errorf("overlay %v after clicking esc close", h.m.overlay)
		}
	})
	t.Run("footer enter runs the cursor's entry", func(t *testing.T) {
		h := open(t)
		top := h.m.topID()
		h.clickFooterHint("enter")
		// The first entry is logs: it pushes a view, as Enter would.
		if h.m.overlay == overlayMenu || h.m.topID() == top {
			t.Errorf("overlay %v, top changed %v; want the menu closed and logs opened", h.m.overlay, h.m.topID() != top)
		}
	})
	t.Run("footer gap", func(t *testing.T) {
		h := open(t)
		h.click(0, h.m.screen().footer)
		if h.m.overlay != overlayNone {
			t.Errorf("overlay %v after clicking the footer's blank part", h.m.overlay)
		}
	})
	t.Run("right click footer hint", func(t *testing.T) {
		h := open(t)
		top := h.m.topID()
		s := h.m.screen()
		_, hits := h.m.footerLayout()
		x := -1
		for _, hit := range hits {
			if hit.key == "enter" {
				x = hit.x0
			}
		}
		if x < 0 {
			t.Fatalf("no enter hint in the footer %q", h.footerLine())
		}
		h.clickButton(x, s.footer, tea.MouseRight)
		if h.m.overlay != overlayNone || h.m.topID() != top {
			t.Errorf("overlay %v; want the menu closed and nothing run", h.m.overlay)
		}
	})
	t.Run("middle click", func(t *testing.T) {
		h := open(t)
		x, y := h.rowPoint(4)
		h.clickButton(x, y, tea.MouseMiddle)
		if got := h.list().selected(); got != "r2" || h.m.overlay != overlayNone {
			t.Errorf("selected %q, overlay %v; want r2 and the menu closed", got, h.m.overlay)
		}
	})
	t.Run("tabs and track stay inert", func(t *testing.T) {
		h := open(t)
		sel := h.list().selected()
		tr := h.m.screen().track
		h.clickTab(1)
		if h.m.rootIdx != 0 || h.list().selected() != sel {
			t.Errorf("a tab click under the menu switched to resource %d", h.m.rootIdx)
		}
		if h.m.overlay != overlayNone {
			t.Errorf("overlay %v, want the menu closed by the press", h.m.overlay)
		}
		h = open(t)
		h.click(tr.x, tr.y+tr.h-1)
		if h.m.dragging || h.m.overlay != overlayNone || h.list().selected() != sel {
			t.Errorf("a track click under the menu: dragging %v, overlay %v, selected %q", h.m.dragging, h.m.overlay, h.list().selected())
		}
	})
	t.Run("wheel", func(t *testing.T) {
		h := open(t)
		x, y := entryPoint(t, h.m, 0)
		h.wheel(x, y, tea.MouseWheelUp)
		if h.m.menuCursor != 0 {
			t.Errorf("cursor %d after wheeling up at the first entry", h.m.menuCursor)
		}
		n := len(h.m.menuEntries())
		for range n + 2 {
			h.wheel(x, y, tea.MouseWheelDown)
		}
		if h.m.menuCursor != n-1 || h.m.menuKey != h.m.menuEntries()[n-1].key {
			t.Errorf("cursor %d key %q after wheeling down past the end, want entry %d", h.m.menuCursor, h.m.menuKey, n-1)
		}
		h.wheel(x, y, tea.MouseWheelUp)
		if h.m.menuCursor != n-2 {
			t.Errorf("cursor %d after one wheel step up, want %d", h.m.menuCursor, n-2)
		}
		h.wheel(0, 0, tea.MouseWheelUp)
		if h.m.menuCursor != n-2 {
			t.Errorf("a wheel step outside the menu moved the cursor to %d", h.m.menuCursor)
		}
		if got := h.list().selected(); got != "r2" || h.m.overlay != overlayMenu {
			t.Errorf("selected %q, overlay %v; want r2 and the menu open", got, h.m.overlay)
		}
	})
	t.Run("sideways wheel", func(t *testing.T) {
		h := open(t)
		x, y := entryPoint(t, h.m, 0)
		h.wheel(x, y, tea.MouseWheelRight)
		h.wheel(x, y, tea.MouseWheelLeft)
		if h.m.menuCursor != 0 || h.m.overlay != overlayMenu {
			t.Errorf("cursor %d, overlay %v after sideways steps", h.m.menuCursor, h.m.overlay)
		}
	})
	t.Run("wheel outside leaves the list alone", func(t *testing.T) {
		h := open(t)
		x, y := h.rowPoint(4)
		h.wheel(x, y, tea.MouseWheelDown)
		if got := h.list().selected(); got != "r2" || h.m.overlay != overlayMenu {
			t.Errorf("selected %q, overlay %v; want r2 and the menu open", got, h.m.overlay)
		}
	})
}

// manyHelp is n actions keyed a..; a stub with them draws a menu taller than
// a short body.
func manyStub(n int) *menuStub {
	var bs []key.Binding
	for i := range n {
		k := string(rune('a' + i))
		bs = append(bs, key.NewBinding(key.WithKeys(k), key.WithHelp(k, "action "+k)))
	}
	return &menuStub{crumbs: []string{"web"}, help: fixedHelp(bs...)}
}

func newMenuMouseHarness(t *testing.T, v View, w, h int) *harness {
	t.Helper()
	hh := &harness{t: t, views: map[string][]*listView{}}
	hh.m = New([]Resource{{Name: "stub", New: func(store.Snapshot) View { return v }}}, "stub", WithMouse(true, nil))
	hh.send(hh.m.Init())
	hh.update(tea.WindowSizeMsg{Width: w, Height: h})
	return hh
}

// Spec "Mouse on an open menu": the window follows the cursor and the next
// click hits the entry drawn on the line.
func TestMouseMenuScrolls(t *testing.T) {
	stub := manyStub(12)
	h := newMenuMouseHarness(t, stub, 80, 9)
	h.press(".")
	if h.m.overlay != overlayMenu {
		t.Fatalf("overlay %v, want the menu", h.m.overlay)
	}
	r := h.m.menuRect()
	rows := h.m.bodyHeight() - 2
	if rows >= 12 {
		t.Fatalf("the body shows all %d entries; test needs a short one", rows)
	}
	x, y := r.x+3, r.y+1
	for range rows + 2 {
		h.wheel(x, y, tea.MouseWheelDown)
	}
	if h.m.menuCursor != rows+2 || h.m.menuFirst == 0 {
		t.Fatalf("cursor %d, first %d after %d wheel steps; want the window scrolled", h.m.menuCursor, h.m.menuFirst, rows+2)
	}
	// The line the cursor's entry is drawn on holds its description.
	cy := h.m.menuRect().y + 1 + h.m.menuCursor - h.m.menuFirst
	if line := cells(h.plainLines()[cy], r.x, r.w); !strings.Contains(line, fmt.Sprintf("action %c", 'a'+h.m.menuCursor)) {
		t.Fatalf("line %d is %q, want the cursor's entry", cy, line)
	}
	h.click(x, cy)
	want := string(rune('a' + rows + 2))
	if !slices.Equal(stub.got, []string{want}) || h.m.overlay != overlayNone {
		t.Errorf("the view got %q, overlay %v; want %q and the menu closed", stub.got, h.m.overlay, want)
	}
}

// A click on the first drawn line of a scrolled menu runs the entry at
// menuFirst, and a click below the last drawn entry does nothing.
func TestMouseMenuClickScrolled(t *testing.T) {
	stub := manyStub(12)
	h := newMenuMouseHarness(t, stub, 80, 9)
	h.press(".", "G")
	if h.m.menuFirst == 0 {
		t.Fatal("the window did not scroll")
	}
	first := h.m.menuFirst
	x, y := entryPoint(t, h.m, first)
	h.click(x, y)
	want := string(rune('a' + first))
	if !slices.Equal(stub.got, []string{want}) {
		t.Errorf("the view got %q, want %q", stub.got, want)
	}
}

// A body shorter than the menu clips its bottom border: clicks on the lines
// that are drawn run their entries, and the rest of the rect is not an entry.
func TestMouseMenuClipped(t *testing.T) {
	stub := manyStub(3)
	h := newMenuMouseHarness(t, stub, 80, 3)
	h.press(".")
	if h.m.bodyHeight() != 1 {
		t.Fatalf("body is %d lines, want 1 so that the menu is clipped", h.m.bodyHeight())
	}
	r := h.m.menuRect()
	if r.h >= 3 {
		t.Fatalf("menuRect() = %+v, want a menu clipped below its full 3 lines", r)
	}
	if _, ok := h.m.menuEntryAt(r.x+3, r.y+r.h); ok {
		t.Errorf("a line below the clipped menu is an entry")
	}
	if _, ok := h.m.menuEntryAt(r.x+3, r.y); ok {
		t.Errorf("the top edge is an entry")
	}
	// The first entry's line lies past the clipped rect: it is not clickable
	// there, and a click on the visible line closes nothing it should not.
	if i, ok := h.m.menuEntryAt(r.x+3, r.y+1); ok && r.y+1 >= r.y+r.h {
		t.Errorf("entry %d reported on a clipped line", i)
	}
}

// With a 2-line body the cursor's entry is the one drawn, and it is clickable.
func TestMouseMenuClippedBottom(t *testing.T) {
	stub := manyStub(3)
	h := newMenuMouseHarness(t, stub, 80, 5)
	h.press(".")
	r := h.m.menuRect()
	if r.h >= 3 {
		t.Fatalf("menuRect() = %+v, want a clipped menu", r)
	}
	if i, ok := h.m.menuEntryAt(r.x+3, r.y+1); !ok || i != h.m.menuFirst {
		t.Errorf("the first drawn line is entry %d, %v; want %d", i, ok, h.m.menuFirst)
	}
	if _, ok := h.m.menuEntryAt(r.x+3, r.y+2); ok {
		t.Errorf("line below the single shown entry is an entry")
	}
}

// mouseListNoHelp is a mouseList that offers no action.
type mouseListNoHelp struct{ *mouseList }

func (v *mouseListNoHelp) KeyHelp() []key.Binding { return nil }

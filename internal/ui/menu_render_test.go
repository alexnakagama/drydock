package ui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/alexnakagama/drydock/internal/ui/components"
	"github.com/alexnakagama/drydock/internal/ui/keys"
)

// menuSizes are the terminal sizes the menu's placement is checked at: the
// usual ones, one with the detail pane shown, and one whose body is shorter
// than a three-entry menu.
var menuSizes = []struct {
	w, h int
	pane bool
}{
	{80, 24, false},
	{100, 30, false},
	{160, 30, true},
	{80, 6, false},
	{80, 5, false}, // a 2-line body: the menu is clipped to its top edge and one entry
}

// paneActionStub is an actionStub that is also a Detailer, so the pane is
// drawn at wide sizes.
func paneActionStub() *menuDetailStub {
	return &menuDetailStub{menuStub: actionStub(), title: "web", ok: true}
}

func openMenuAt(t *testing.T, w, h int, pane bool) *harness {
	t.Helper()
	var v View = actionStub()
	if pane {
		v = paneActionStub()
	}
	hh := newMenuHarness(t, v)
	hh.update(tea.WindowSizeMsg{Width: w, Height: h})
	if pane {
		hh.m.detail = true
	}
	hh.press(".")
	if hh.m.overlay != overlayMenu {
		t.Fatalf("%dx%d: overlay = %v, want the menu", w, h, hh.m.overlay)
	}
	return hh
}

// Spec "Menu hit area": the menu's rect is where the menu is drawn, and each
// shown entry's line holds that entry.
func TestMenuRectMatchesDrawing(t *testing.T) {
	for _, sz := range menuSizes {
		t.Run(fmt.Sprintf("%dx%d", sz.w, sz.h), func(t *testing.T) {
			h := openMenuAt(t, sz.w, sz.h, sz.pane)
			if sz.pane && !h.m.paneShown() {
				t.Fatal("the detail pane is not shown")
			}
			if sz.h < 10 {
				h.press("j", "j") // scroll the window: menuFirst > 0 in a short body
				if h.m.menuFirst == 0 {
					t.Fatalf("menuFirst = 0 after moving the cursor to entry %d", h.m.menuCursor)
				}
			}
			lines := h.plainLines()
			r := h.m.menuRect()
			if r.empty() {
				t.Fatalf("menuRect() = %+v, want a menu", r)
			}
			if c := cells(lines[r.y], r.x, 1); c != "╭" {
				t.Errorf("cell at the menu's top-left (%d,%d) is %q, want ╭\n%s", r.x, r.y, c, strings.Join(lines, "\n"))
			}
			entries := h.m.menuEntries()
			rows := components.MenuRows(h.m.bodyHeight())
			for i := h.m.menuFirst; i < min(len(entries), h.m.menuFirst+rows); i++ {
				y := r.y + 1 + i - h.m.menuFirst
				if y >= r.y+r.h {
					break // clipped by the body: the cursor's own line is checked below
				}
				if line := cells(lines[y], r.x, r.w); !strings.Contains(line, entries[i].desc) {
					t.Errorf("entry %d's line %d is %q, want %q on it", i, y, line, entries[i].desc)
				}
			}
			cur := entries[h.m.menuCursor]
			y := r.y + 1 + h.m.menuCursor - h.m.menuFirst
			if !strings.Contains(cells(lines[y], r.x, r.w), cur.desc) {
				t.Errorf("the cursor's entry %q is not drawn on line %d: %q", cur.desc, y, lines[y])
			}
			// The rect stays inside the body.
			b := h.m.screen().bodyRect
			if r.x < b.x || r.y < b.y || r.x+r.w > b.x+b.w || r.y+r.h > b.y+b.h {
				t.Errorf("menuRect() %+v leaves the body %+v", r, b)
			}
		})
	}
}

// Drawing the menu reads the cursor and window and changes nothing.
func TestMenuViewDoesNotChangeState(t *testing.T) {
	h := openMenuAt(t, 80, 6, false)
	h.press("j")
	before := [4]any{h.m.menuCursor, h.m.menuKey, h.m.menuFirst, h.m.overlay}
	h.m.render()
	h.m.menuRect()
	h.m.View()
	if after := [4]any{h.m.menuCursor, h.m.menuKey, h.m.menuFirst, h.m.overlay}; after != before {
		t.Errorf("state after drawing = %v, want %v", after, before)
	}
}

func TestMenuRectClosed(t *testing.T) {
	h := newMenuHarness(t, actionStub())
	if r := h.m.menuRect(); !r.empty() {
		t.Errorf("menuRect() = %+v with the menu closed, want empty", r)
	}
}

func TestScreenBodyRect(t *testing.T) {
	for _, sz := range []struct{ w, h int }{{80, 24}, {100, 30}, {160, 30}, {50, 24}, {80, 6}, {80, 4}, {80, 3}, {30, 2}, {80, 1}} {
		h := newMenuHarness(t, paneActionStub())
		h.m.detail = true
		h.update(tea.WindowSizeMsg{Width: sz.w, Height: sz.h})
		s := h.m.screen()
		if want := h.m.bodyHeight(); s.bodyRect.h != want || s.bodyRect.w != sz.w || s.bodyRect.x != 0 {
			t.Errorf("%dx%d: bodyRect %+v, want %d wide and %d tall at x 0", sz.w, sz.h, s.bodyRect, sz.w, want)
		}
		lines := h.plainLines()
		if s.bodyRect.h > 0 && s.body == bodyBare && s.bodyRect.y != s.content.y {
			t.Errorf("%dx%d: bare body starts at %d, want the content's line %d", sz.w, sz.h, s.bodyRect.y, s.content.y)
		}
		if s.bodyRect.h > 0 && s.body == bodyRule && lines[s.bodyRect.y] != strings.Repeat("─", sz.w) {
			t.Errorf("%dx%d: line %d is %q, want the rule", sz.w, sz.h, s.bodyRect.y, lines[s.bodyRect.y])
		}
		if s.bodyRect.h > 0 && (s.body == bodyFrame || s.body == bodyPane) {
			if top, bot := lines[s.bodyRect.y], lines[s.bodyRect.y+s.bodyRect.h-1]; !strings.HasPrefix(top, "╭") || !strings.HasPrefix(bot, "╰") {
				t.Errorf("%dx%d: body edges %q / %q, want the frame's", sz.w, sz.h, top, bot)
			}
		}
		if s.bodyRect.h > 0 && !s.content.empty() {
			if !s.bodyRect.contains(s.content.x, s.content.y) {
				t.Errorf("%dx%d: bodyRect %+v does not hold the content %+v", sz.w, sz.h, s.bodyRect, s.content)
			}
		}
	}
	blank := &Model{}
	if r := blank.screen().bodyRect; !r.empty() {
		t.Errorf("blank screen's bodyRect = %+v, want empty", r)
	}
}

func TestPlaceOffset(t *testing.T) {
	for _, tc := range []struct{ w, h, dw, dh, x, y int }{
		{80, 24, 30, 5, 25, 9},
		{80, 24, 80, 24, 0, 0},
		{10, 4, 30, 9, 0, 0}, // larger than the area: the corner
		{81, 25, 30, 5, 25, 10},
	} {
		if x, y := placeOffset(tc.w, tc.h, tc.dw, tc.dh); x != tc.x || y != tc.y {
			t.Errorf("placeOffset(%d,%d,%d,%d) = %d,%d, want %d,%d", tc.w, tc.h, tc.dw, tc.dh, x, y, tc.x, tc.y)
		}
	}
}

func TestGoldenMenu(t *testing.T) {
	h := openMenuAt(t, 80, 24, false)
	h.press("j")
	got := h.screen()
	if n := len(strings.Split(got, "\n")); n != 24 {
		t.Fatalf("screen has %d lines, want 24", n)
	}
	checkGolden(t, "menu_80x24.golden", got)
}

// Spec "Footer while the menu is open": the right group is `enter run` and
// `esc close`, with no view hints, and a status still shows at the left.
func TestFooterWithMenuOpen(t *testing.T) {
	h := openMenuAt(t, 100, 30, false)
	f := strings.TrimRight(h.footerLine(), " ")
	if !strings.HasSuffix(f, " enter  run   esc  close") {
		t.Errorf("footer %q, want enter run and esc close at the right", f)
	}
	for _, s := range []string{"restart", "stop", "delete", ":  command", "?  help", "q  quit", ".  actions"} {
		if strings.Contains(f, s) {
			t.Errorf("footer %q shows %q with the menu open", f, s)
		}
	}
	if strings.TrimSpace(strings.TrimSuffix(f, " enter  run   esc  close")) != "" {
		t.Errorf("footer %q has something at the left, want none", f)
	}

	h.send(Success("stop web: done"))
	f = strings.TrimRight(h.footerLine(), " ")
	if !strings.HasPrefix(f, " ✓ stop web: done") || !strings.HasSuffix(f, " enter  run   esc  close") {
		t.Errorf("footer %q, want the status at the left and enter run, esc close at the right", f)
	}

	line, hits := h.m.footerLayout()
	if got := hitKeys(hits); !slices.Equal(got, []string{"enter", "esc"}) {
		t.Errorf("hit keys %q, want enter and esc (line %q)", got, ansi.Strip(line))
	}
}

// The menu's keys are shown even when the top view has an input focused.
func TestFooterMenuBeforeFocusedInput(t *testing.T) {
	stub := actionStub()
	h := openMenuOver(t, stub)
	stub.focused = true
	if f := h.footerLine(); !strings.Contains(f, "enter  run") || !strings.Contains(f, "esc  close") {
		t.Errorf("footer %q, want the menu's keys", f)
	}
}

// Spec "Drop order": `: command`, `q quit`, `. actions`, then `? help`.
func TestFooterGlobalDropOrder(t *testing.T) {
	var order []string
	seen := map[string]bool{}
	for w := 120; w >= 1; w-- {
		line, _ := layoutFooter(w, leftSlot{}, globalGroup())
		plain := ansi.Strip(line)
		for _, name := range []string{":  command", "q  quit", ".  actions", "?  help"} {
			if !strings.Contains(plain, name) && !seen[name] {
				seen[name] = true
				order = append(order, name)
			}
		}
	}
	want := []string{":  command", "q  quit", ".  actions", "?  help"}
	if !slices.Equal(order, want) {
		t.Errorf("drop order %q, want %q", order, want)
	}
}

// Spec "Footer hint for the menu": its hit carries `.`, and it responds to a
// click as the key does.
func TestFooterActionsHitKey(t *testing.T) {
	stub := actionStub()
	h := newMenuHarness(t, stub)
	_, hits := h.m.footerLayout()
	var found bool
	for _, hit := range hits {
		if hit.key == keys.Global.Menu.Keys()[0] {
			found = true
		}
	}
	if !found {
		t.Fatalf("no footer hit for the menu key in %q", hitKeys(hits))
	}
	h.m.clickFooter(footerKeyOf(hits, ".").x0)
	if h.m.overlay != overlayMenu {
		t.Errorf("overlay = %v after clicking `. actions`, want the menu", h.m.overlay)
	}
}

func footerKeyOf(hits []footerHit, k string) footerHit {
	for _, h := range hits {
		if h.key == k {
			return h
		}
	}
	return footerHit{}
}

// A body of one line has no room for an entry: the menu is clipped to its
// top edge, and menuRect says so.
func TestMenuRectOneLineBody(t *testing.T) {
	h := newMenuHarness(t, actionStub())
	h.update(tea.WindowSizeMsg{Width: 80, Height: 3})
	h.press(".")
	if h.m.overlay != overlayMenu {
		t.Fatalf("overlay = %v, want the menu", h.m.overlay)
	}
	if r := h.m.menuRect(); r.h != 1 {
		t.Errorf("menuRect() = %+v, want one clipped line", r)
	}
	if got := h.m.render(); strings.Count(got, "\n")+1 != 3 {
		t.Errorf("render has %d lines, want 3", strings.Count(got, "\n")+1)
	}
}

package components

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/alexnakagama/drydock/internal/ui/keys"
)

func menuEntries3() []MenuEntry {
	return []MenuEntry{
		{Key: "l", Keycap: "l", Desc: "logs"},
		{Key: "s", Keycap: "s", Desc: "stop"},
		{Key: "enter", Keycap: "enter", Desc: "open"},
	}
}

// squash collapses runs of spaces, so a keycap's padding does not matter.
func squash(s string) string { return strings.Join(strings.Fields(s), " ") }

func menuLines(s string) []string { return strings.Split(ansi.Strip(s), "\n") }

func TestMenuViewWidths(t *testing.T) {
	// Three short entries are as wide as the bottom-edge keys need.
	lines := menuLines(MenuView("web", menuEntries3(), 0, 0, 80, 6))
	if len(lines) != 5 {
		t.Fatalf("got %d lines, want 5:\n%s", len(lines), strings.Join(lines, "\n"))
	}
	for _, l := range lines {
		if n := ansi.StringWidth(l); n != 30 {
			t.Errorf("line %q is %d cells, want 30", l, n)
		}
	}
	if e := squash(lines[4]); !strings.Contains(e, "enter run") || !strings.Contains(e, "esc close") {
		t.Errorf("bottom edge %q lacks its keys", lines[4])
	}

	// A long entry is capped at 60 and at maxW, and every line agrees.
	long := []MenuEntry{{Key: "x", Keycap: "x", Desc: strings.Repeat("d", 100)}}
	for _, maxW := range []int{80, 60, 45, 24, 16} {
		got := menuLines(MenuView("t", long, 0, 0, maxW, 6))
		want := min(60, maxW)
		for _, l := range got {
			if n := ansi.StringWidth(l); n != want {
				t.Errorf("maxW %d: line %q is %d cells, want %d", maxW, l, n, want)
			}
		}
	}
}

func TestMenuViewKeycapColumn(t *testing.T) {
	es := []MenuEntry{
		{Key: "l", Keycap: "l", Desc: "logs"},
		{Key: "enter", Keycap: "enter", Desc: "open a long description"},
		{Key: "ctrl+d", Keycap: "ctrl+d", Desc: "x"},
	}
	lines := menuLines(MenuView("t", es, 1, 0, 80, 6))
	cols := []int{}
	for i, l := range lines[1:4] {
		body := strings.ReplaceAll(strings.TrimSuffix(strings.TrimPrefix(l, "│ "), " │"), selectionMarker, " ")
		idx := strings.LastIndex(body, " "+strings.TrimSpace(es[i].Keycap)+" ")
		if idx < 0 {
			t.Fatalf("line %q lacks keycap %q", l, es[i].Keycap)
		}
		cols = append(cols, idx)
	}
	if cols[0] != cols[1] || cols[1] != cols[2] {
		t.Errorf("keycaps start in columns %v, want one column", cols)
	}
}

func TestMenuViewCursorMarker(t *testing.T) {
	for cursor := range 3 {
		lines := menuLines(MenuView("t", menuEntries3(), cursor, 0, 80, 6))
		for i, l := range lines[1:4] {
			cell0 := string([]rune(strings.TrimPrefix(l, "│ "))[0])
			want := " "
			if i == cursor {
				want = selectionMarker
			}
			if cell0 != want {
				t.Errorf("cursor %d line %d: gutter %q, want %q", cursor, i, cell0, want)
			}
		}
	}
}

func TestMenuRowsAndWindow(t *testing.T) {
	for _, c := range []struct{ in, want int }{{8, 6}, {2, 1}, {0, 1}, {3, 1}, {4, 2}} {
		if got := MenuRows(c.in); got != c.want {
			t.Errorf("MenuRows(%d) = %d, want %d", c.in, got, c.want)
		}
	}
	for _, c := range []struct{ n, cursor, first, rows, want int }{
		{12, 6, 0, 6, 1},
		{12, 0, 1, 6, 0},
		{12, 3, 1, 6, 1},
		{12, 11, 0, 6, 6},
		{12, 5, 99, 6, 5}, // first past the end is clamped, cursor stays shown
		{3, 2, 0, 6, 0},
		{0, 0, 0, 6, 0},
		{12, 4, 0, 0, 4}, // rows below 1 count as 1
	} {
		if got := MenuWindow(c.n, c.cursor, c.first, c.rows); got != c.want {
			t.Errorf("MenuWindow(%d,%d,%d,%d) = %d, want %d", c.n, c.cursor, c.first, c.rows, got, c.want)
		}
	}
}

func TestMenuViewWindowShowsCursor(t *testing.T) {
	var es []MenuEntry
	for _, d := range []string{"a0", "a1", "a2", "a3", "a4", "a5", "a6", "a7"} {
		es = append(es, MenuEntry{Key: d, Keycap: d, Desc: d})
	}
	lines := menuLines(MenuView("t", es, 6, 0, 80, 3))
	if len(lines) != 5 {
		t.Fatalf("got %d lines, want 5", len(lines))
	}
	if !strings.Contains(lines[3], "a6") || !strings.Contains(lines[1], "a4") {
		t.Errorf("window does not end on the cursor:\n%s", strings.Join(lines, "\n"))
	}
	// Width fits the whole list, so scrolling never resizes the menu.
	wide := append(es, MenuEntry{Key: "w", Keycap: "w", Desc: strings.Repeat("w", 40)})
	a := ansi.StringWidth(menuLines(MenuView("t", wide, 0, 0, 80, 3))[0])
	b := ansi.StringWidth(menuLines(MenuView("t", wide, 8, 0, 80, 3))[0])
	if a != b {
		t.Errorf("width changed while scrolling: %d then %d", a, b)
	}
}

func TestMenuViewEmpty(t *testing.T) {
	lines := menuLines(MenuView("t", nil, 0, 0, 80, 6))
	if len(lines) != 3 || !strings.Contains(lines[1], "no actions") {
		t.Fatalf("empty menu:\n%s", strings.Join(lines, "\n"))
	}
	for _, l := range lines {
		if n := ansi.StringWidth(l); n != 30 {
			t.Errorf("line %q is %d cells, want 30", l, n)
		}
	}
}

func TestMenuViewNarrow(t *testing.T) {
	es := []MenuEntry{{Key: "x", Keycap: "x", Desc: "a very long description indeed"}}

	got := menuLines(MenuView("t", es, 0, 0, 24, 6))
	if !strings.Contains(got[1], "…") || !strings.Contains(got[1], " x ") {
		t.Errorf("maxW 24: entry %q should be shortened and keep its keycap", got[1])
	}
	if e := squash(got[2]); !strings.Contains(e, "enter run") || strings.Contains(e, "esc close") {
		t.Errorf("maxW 24: bottom edge %q should keep only enter run", got[2])
	}

	got = menuLines(MenuView("t", es, 0, 0, 30, 6))
	if e := squash(got[2]); !strings.Contains(e, "enter run") || !strings.Contains(e, "esc close") {
		t.Errorf("maxW 30: bottom edge %q should keep both keys", got[2])
	}

	got = menuLines(MenuView("t", es, 0, 0, 16, 6))
	if strings.Contains(got[2], "enter") || strings.Contains(got[2], "esc") {
		t.Errorf("maxW 16: bottom edge %q should show no keys", got[2])
	}
}

func TestMenuViewTitle(t *testing.T) {
	got := MenuView("we\x1b[31mb\nx", menuEntries3(), 0, 0, 80, 6)
	if strings.Contains(strings.SplitN(got, "\n", 2)[0], "\x1b[31m") {
		t.Errorf("control sequence reached the top edge: %q", got)
	}
	if n := len(menuLines(got)); n != 5 {
		t.Errorf("title newline split the menu into %d lines", n)
	}

	long := menuLines(MenuView(strings.Repeat("t", 200), menuEntries3(), 0, 0, 80, 6))
	if n := ansi.StringWidth(long[0]); n != 30 {
		t.Errorf("long title widened the menu to %d", n)
	}
	if !strings.Contains(long[0], "…") {
		t.Errorf("long title %q not shortened", long[0])
	}
}

func TestMenuViewCleansEntries(t *testing.T) {
	dirty := []MenuEntry{{Key: "x", Keycap: "x\x1b[0m", Desc: "de\x07sc\nr"}}
	got := MenuView("t", dirty, 0, 0, 80, 6)
	// ansi.Strip would hide an injected escape sequence, so compare the raw
	// output with that of the entry as Clean leaves it.
	clean := []MenuEntry{{Key: "x", Keycap: Clean(dirty[0].Keycap), Desc: Clean(dirty[0].Desc)}}
	if want := MenuView("t", clean, 0, 0, 80, 6); got != want {
		t.Errorf("uncleaned text reached the output:\n got %q\nwant %q", got, want)
	}
	if strings.Contains(got, "\x07") {
		t.Errorf("BEL reached the output: %q", got)
	}
	if n := len(menuLines(got)); n != 3 {
		t.Errorf("entry newline split the menu into %d lines", n)
	}
}

// No size or position makes MenuView panic, and from 4 cells up every line
// has the width of the box.
func TestMenuViewEdgeInputs(t *testing.T) {
	es := append(menuEntries3(), MenuEntry{Key: "j", Keycap: "j", Desc: "日本語日本語…"})
	for _, maxW := range []int{-5, 0, 1, 3, 4, 5, 12, 80} {
		for _, rows := range []int{-1, 0, 1, 9} {
			for _, cursor := range []int{-9, 0, 3, 99} {
				for _, first := range []int{-9, 0, 99} {
					got := menuLines(MenuView("t", es, cursor, first, maxW, rows))
					if maxW < 4 {
						continue
					}
					for _, l := range got {
						if n := ansi.StringWidth(l); n != maxW && n != ansi.StringWidth(got[0]) {
							t.Fatalf("maxW %d rows %d: line %q is %d cells", maxW, rows, l, n)
						}
					}
				}
			}
		}
	}
}

func TestMenuViewPalettes(t *testing.T) {
	saved := Styles
	t.Cleanup(func() { Styles = saved })
	var plain []string
	for _, dark := range []bool{true, false} {
		Styles = NewStyles(dark)
		plain = append(plain, ansi.Strip(MenuView("web", menuEntries3(), 1, 0, 80, 6)))
	}
	if plain[0] != plain[1] {
		t.Errorf("palettes differ once ANSI is stripped:\n%s\n---\n%s", plain[0], plain[1])
	}
}

func TestMenuKeysDoNotChangeBindings(t *testing.T) {
	run, closeKey := MenuKeys()
	if h := run.Help(); h.Key != "enter" || h.Desc != "run" {
		t.Errorf("run key help = %+v", h)
	}
	if h := closeKey.Help(); h.Key != "esc" || h.Desc != "close" {
		t.Errorf("close key help = %+v", h)
	}
	if got := menuKeysSharedHelp(); got != "apply cancel" {
		t.Errorf("shared bindings relabelled: %q", got)
	}
}

func menuKeysSharedHelp() string {
	return keys.Input.Submit.Help().Desc + " " + keys.Input.Cancel.Help().Desc
}

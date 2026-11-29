package components

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
)

// markedKeys returns the keys of the listed marked rows, in listed order.
func markedKeys(tb *Table) []string {
	var ks []string
	for _, r := range tb.Marked() {
		ks = append(ks, r.Key)
	}
	return ks
}

func markTestTable() Table {
	return newTestTable(
		row("a", "api", "node", "up"),
		row("b", "db", "postgres", "up"),
		row("c", "web", "nginx", "up"),
		row("d", "worker", "busybox", "up"),
	)
}

// checkMarks fails unless the listed marked rows, the counts and the
// selection are the expected ones.
func checkMarks(t *testing.T, tb *Table, listed []string, marked, hidden int, sel string) {
	t.Helper()
	if got := markedKeys(tb); !slices.Equal(got, listed) {
		t.Errorf("Marked() = %q, want %q", got, listed)
	}
	if m, h := tb.MarkCounts(); m != marked || h != hidden {
		t.Errorf("MarkCounts() = %d, %d, want %d, %d", m, h, marked, hidden)
	}
	if got := selectedKey(tb); got != sel {
		t.Errorf("selected %q, want %q", got, sel)
	}
}

func TestTableToggleMark(t *testing.T) {
	notC := func(r Row) bool { return r.Key != "c" }
	cases := []struct {
		name    string
		setup   func(tb *Table)
		can     func(Row) bool
		refused bool
		listed  []string
		sel     string
	}{
		{
			name:   "marks and moves down",
			listed: []string{"a"},
			sel:    "b",
		},
		{
			name:   "unmarks",
			setup:  func(tb *Table) { tb.ToggleMark(nil); press(t, tb, "k") },
			listed: nil,
			sel:    "b",
		},
		{
			name:   "last row stays put",
			setup:  func(tb *Table) { press(t, tb, "G") },
			listed: []string{"d"},
			sel:    "d",
		},
		{
			name:    "refused row is not marked but the selection moves",
			setup:   func(tb *Table) { press(t, tb, "j", "j") },
			can:     notC,
			refused: true,
			listed:  nil,
			sel:     "d",
		},
		{
			name:   "allowed row with a can func",
			can:    notC,
			listed: []string{"a"},
			sel:    "b",
		},
		{
			name:   "only the listed selected row",
			setup:  func(tb *Table) { press(t, tb, "/"); typeText(tb, "web"); press(t, tb, "enter") },
			listed: []string{"c"},
			sel:    "c",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tb := markTestTable()
			if tc.setup != nil {
				tc.setup(&tb)
			}
			if got := tb.ToggleMark(tc.can); got != tc.refused {
				t.Errorf("ToggleMark() refused = %v, want %v", got, tc.refused)
			}
			checkMarks(t, &tb, tc.listed, len(tc.listed), 0, tc.sel)
		})
	}
}

func TestTableToggleMarkEmpty(t *testing.T) {
	tb := newTestTable()
	if tb.ToggleMark(nil) {
		t.Error("ToggleMark refused on an empty table")
	}
	if tb.ToggleMark(func(Row) bool { return false }) {
		t.Error("ToggleMark refused on an empty table, with no row to refuse")
	}
	checkMarks(t, &tb, nil, 0, 0, "")

	// A filter that lists nothing is empty too: hidden rows are not marked.
	tb = markTestTable()
	press(t, &tb, "/")
	typeText(&tb, "zzz")
	press(t, &tb, "enter")
	tb.ToggleMark(nil)
	tb.MarkAllListed(nil)
	checkMarks(t, &tb, nil, 0, 0, "")
}

func TestTableMarkAllListed(t *testing.T) {
	cases := []struct {
		name   string
		pre    []string // rows marked first, by key
		filter string
		can    func(Row) bool
		listed []string
		marked int
		hidden int
	}{
		{name: "mark all", listed: []string{"a", "b", "c", "d"}, marked: 4},
		{name: "unmark all", pre: []string{"a", "b", "c", "d"}, listed: nil, marked: 0},
		{name: "partly marked marks the rest", pre: []string{"b", "d"}, listed: []string{"a", "b", "c", "d"}, marked: 4},
		{
			name:   "can excludes rows",
			can:    func(r Row) bool { return r.Key != "b" && r.Key != "d" },
			listed: []string{"a", "c"},
			marked: 2,
		},
		{
			name:   "all markable rows marked unmarks them",
			pre:    []string{"a", "c"},
			can:    func(r Row) bool { return r.Key != "b" && r.Key != "d" },
			listed: nil,
			marked: 0,
		},
		{
			name:   "can refusing every row does nothing",
			pre:    []string{"a"},
			can:    func(Row) bool { return false },
			listed: []string{"a"},
			marked: 1,
		},
		{
			// "w" lists web and worker; api and db are hidden.
			name:   "filter: only listed rows are marked",
			filter: "w",
			listed: []string{"c", "d"},
			marked: 2,
		},
		{
			name:   "filter: hidden marks are kept when marking",
			pre:    []string{"a"},
			filter: "w",
			listed: []string{"c", "d"},
			marked: 3,
			hidden: 1,
		},
		{
			name:   "filter: hidden marks are kept when unmarking",
			pre:    []string{"a", "c", "d"},
			filter: "w",
			listed: nil,
			marked: 1,
			hidden: 1,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tb := markTestTable()
			for _, k := range tc.pre {
				if !tb.Select(k) {
					t.Fatalf("no row %q", k)
				}
				tb.ToggleMark(nil)
			}
			if tc.filter != "" {
				press(t, &tb, "/")
				typeText(&tb, tc.filter)
				press(t, &tb, "enter")
			}
			sel := selectedKey(&tb)
			tb.MarkAllListed(tc.can)
			checkMarks(t, &tb, tc.listed, tc.marked, tc.hidden, sel)
		})
	}
}

func TestTableClearMarks(t *testing.T) {
	tb := markTestTable()
	if tb.ClearMarks() {
		t.Error("ClearMarks reported marks on a table with none")
	}
	tb.MarkAllListed(nil)
	press(t, &tb, "/")
	typeText(&tb, "api")
	press(t, &tb, "enter")
	if !tb.ClearMarks() {
		t.Error("ClearMarks reported no marks")
	}
	// Hidden rows are unmarked too.
	tb.ClearFilter()
	checkMarks(t, &tb, nil, 0, 0, "a")
	if tb.ClearMarks() {
		t.Error("second ClearMarks reported marks")
	}
}

func TestTableMarksSurviveSetRowsAndFilter(t *testing.T) {
	tb := markTestTable()
	tb.Select("b")
	tb.ToggleMark(nil) // b, selection on c
	tb.ToggleMark(nil) // c, selection on d

	// Re-sorted, refreshed rows: marks follow the key, not the position.
	tb.SetRows([]Row{
		row("d", "worker", "busybox", "up"),
		row("c", "web", "nginx", "exited"),
		row("a", "api", "node", "up"),
		row("b", "db", "postgres", "up"),
	})
	checkMarks(t, &tb, []string{"c", "b"}, 2, 0, "d")

	// A row left out of the rows (the a toggle) stays marked and counts as
	// hidden until the view prunes it.
	tb.SetRows([]Row{row("a", "api", "node", "up"), row("b", "db", "postgres", "up"), row("d", "worker", "busybox", "up")})
	checkMarks(t, &tb, []string{"b"}, 2, 1, "d")
	tb.SetRows([]Row{row("a", "api", "node", "up"), row("b", "db", "postgres", "up"), row("c", "web", "nginx", "up"), row("d", "worker", "busybox", "up")})
	checkMarks(t, &tb, []string{"b", "c"}, 2, 0, "d")

	// A filter hides marks without dropping them, while typing too.
	press(t, &tb, "/")
	typeText(&tb, "web")
	checkMarks(t, &tb, []string{"c"}, 2, 1, "c")
	press(t, &tb, "enter")
	checkMarks(t, &tb, []string{"c"}, 2, 1, "c")
	if !tb.Back() {
		t.Fatal("Back did not clear the filter")
	}
	checkMarks(t, &tb, []string{"b", "c"}, 2, 0, "c")

	// SetColumns drops the rows until the next SetRows, not the marks.
	tb.SetColumns(tb.cols)
	if m, h := tb.MarkCounts(); m != 2 || h != 2 {
		t.Errorf("after SetColumns MarkCounts() = %d, %d, want 2, 2", m, h)
	}
	tb.SetRows([]Row{row("a", "api", "node", "up"), row("b", "db", "postgres", "up"), row("c", "web", "nginx", "up")})
	checkMarks(t, &tb, []string{"b", "c"}, 2, 0, "c")
}

func TestTableKeepMarks(t *testing.T) {
	tb := markTestTable()
	tb.MarkAllListed(nil)
	press(t, &tb, "/")
	typeText(&tb, "w") // c and d listed, a and b hidden
	press(t, &tb, "enter")

	exists := map[string]bool{"a": true, "c": true}
	tb.KeepMarks(func(k string) bool { return exists[k] })
	// Pruning reaches hidden rows too: b is gone, a stays.
	checkMarks(t, &tb, []string{"c"}, 2, 1, "c")
	if tb.IsMarked("b") || tb.IsMarked("d") || !tb.IsMarked("a") {
		t.Errorf("after KeepMarks a=%v b=%v d=%v, want true false false", tb.IsMarked("a"), tb.IsMarked("b"), tb.IsMarked("d"))
	}

	// Keeping everything changes nothing; dropping everything leaves none.
	tb.KeepMarks(func(string) bool { return true })
	checkMarks(t, &tb, []string{"c"}, 2, 1, "c")
	tb.KeepMarks(func(string) bool { return false })
	checkMarks(t, &tb, nil, 0, 0, "c")
	if tb.ClearMarks() {
		t.Error("ClearMarks found marks after KeepMarks dropped them all")
	}

	// A recreated row with a new key is not marked.
	tb.ClearFilter()
	tb.Select("a")
	tb.ToggleMark(nil)
	tb.SetRows([]Row{row("a2", "api", "node", "up"), row("b", "db", "postgres", "up")})
	tb.KeepMarks(func(k string) bool { return k == "a2" || k == "b" })
	checkMarks(t, &tb, nil, 0, 0, "b")
}

func TestTableMarkedOrderFollowsListing(t *testing.T) {
	tb := markTestTable()
	for _, k := range []string{"d", "a", "c"} {
		tb.Select(k)
		tb.ToggleMark(nil)
	}
	checkMarks(t, &tb, []string{"a", "c", "d"}, 3, 0, "d")
}

// A copy of the table must not see marks made on the original afterwards,
// as views are copied by value in places (see refilter).
func TestTableCopyDoesNotShareMarks(t *testing.T) {
	tb := markTestTable()
	tb.ToggleMark(nil)
	cp := tb
	tb.Select("c")
	tb.ToggleMark(nil)
	tb.KeepMarks(func(k string) bool { return k != "a" })
	if got := markedKeys(&cp); !slices.Equal(got, []string{"a"}) {
		t.Errorf("copy's marks = %q, want [a]", got)
	}
	cp.MarkAllListed(nil)
	if got := markedKeys(&tb); !slices.Equal(got, []string{"c"}) {
		t.Errorf("original's marks after the copy marked all = %q, want [c]", got)
	}
}

// TestTableMarkGlyph checks the spec scenario "Marked rows": with db and web
// marked and web selected, db starts with a blank and the glyph, web with the
// selection marker and the glyph, and the unmarked row keeps a blank gutter.
func TestTableMarkGlyph(t *testing.T) {
	rows := []Row{
		{Key: "a", Cells: []string{"api", "node", "up"}, Tone: ToneGood},
		{Key: "b", Cells: []string{"db", "postgres", "up"}, Tone: ToneDim},
		{Key: "c", Cells: []string{"web", "nginx", "up"}},
	}
	for _, dark := range []bool{true, false} {
		withStyles(t, NewStyles(dark))
		tb := newTestTable(rows...)
		tb.Select("b")
		tb.ToggleMark(nil) // db, selection on web
		tb.ToggleMark(nil) // web, selection stays on the last row
		ws := tb.widths()
		plain := func(i int) string { l, _ := tb.renderLine(rows[i].Cells, ws); return l }
		lines := strings.Split(tb.View(), "\n")

		want := []string{
			"  " + Styles.RowGood.Render(plain(0)),
			" " + Styles.Mark.Render(markGlyph) + Styles.RowDim.Render(plain(1)),
			Styles.SelectionMarker.Render(selectionMarker) +
				Styles.MarkSelected.Render(markGlyph) +
				Styles.TableSelected.Render(plain(2)),
		}
		for i, w := range want {
			if got := lines[i+1]; got != w {
				t.Errorf("dark=%v: row %q rendered %q, want %q", dark, rows[i].Key, got, w)
			}
		}
		stripped := strings.Split(ansi.Strip(tb.View()), "\n")
		for i, prefix := range []string{"  api", " " + markGlyph + "db", selectionMarker + markGlyph + "web"} {
			if !strings.HasPrefix(stripped[i+1], prefix) {
				t.Errorf("dark=%v: row %d %q does not start with %q", dark, i, stripped[i+1], prefix)
			}
		}
		for i, l := range lines {
			if w := ansi.StringWidth(l); w != 60 {
				t.Errorf("dark=%v: line %d is %d cells wide, want 60", dark, i, w)
			}
		}
		// Columns still line up with the header on the marked rows.
		x := colStarts(&tb)[1]
		for i, img := range []string{"node", "postgres", "nginx"} {
			if got := ansi.Cut(stripped[i+1], x, x+len(img)); got != img {
				t.Errorf("dark=%v: row %d IMAGE at %d reads %q, want %q", dark, i, x, got, img)
			}
		}
	}
	// The glyph's color follows the palette.
	if NewStyles(true).Mark.Render(markGlyph) == NewStyles(false).Mark.Render(markGlyph) {
		t.Error("Mark is the same on both palettes")
	}
}

// Unmarked rows render byte for byte as before marking existed (a blank
// gutter, or the marker then the bar over a space), including rows that were
// marked and unmarked again, so existing goldens hold.
func TestTableUnmarkedRowsUnchanged(t *testing.T) {
	rows := []Row{
		{Key: "a", Cells: []string{"api", "node", "up"}},
		{Key: "b", Cells: []string{"db", "postgres", "up"}, Tone: ToneDim},
		{Key: "c", Cells: []string{"web", "nginx", "up"}},
	}
	tb := newTestTable(rows...)
	tb.ToggleMark(nil) // mark a
	press(t, &tb, "k")
	tb.ToggleMark(nil) // unmark a, selection on b
	ws := tb.widths()
	plain := func(i int) string { l, _ := tb.renderLine(rows[i].Cells, ws); return l }
	want := []string{
		"  " + plain(0),
		Styles.SelectionMarker.Render(selectionMarker) + Styles.TableSelected.Render(" "+plain(1)),
		"  " + plain(2),
	}
	lines := strings.Split(tb.View(), "\n")
	for i, w := range want {
		if got := lines[i+1]; got != w {
			t.Errorf("row %q rendered %q, want %q", rows[i].Key, got, w)
		}
	}
}

func TestTableKeepMarksNil(t *testing.T) {
	tb := markTestTable()
	tb.MarkAllListed(nil)
	tb.KeepMarks(nil)
	if m, _ := tb.MarkCounts(); m != 4 {
		t.Errorf("KeepMarks(nil) left %d marks, want 4", m)
	}
}

func TestTableMarkGlyphNarrowerThanGutter(t *testing.T) {
	tb := newTestTable(row("a", "db", "postgres", "up"), row("b", "web", "nginx", "up"))
	tb.MarkAllListed(nil)
	for _, w := range []int{1, 2, 3} {
		tb.SetSize(w, 3)
		lines := strings.Split(tb.View(), "\n")
		for i, l := range lines {
			if lw := ansi.StringWidth(l); lw != w {
				t.Errorf("width %d: line %d is %d cells wide", w, i, lw)
			}
		}
		sel, other := ansi.Strip(lines[1]), ansi.Strip(lines[2])
		switch w {
		case 1:
			// The selection marker wins over the glyph.
			if sel != selectionMarker || other != " " {
				t.Errorf("width 1: rows %q %q, want %q %q", sel, other, selectionMarker, " ")
			}
		default:
			if !strings.HasPrefix(sel, selectionMarker+markGlyph) || !strings.HasPrefix(other, " "+markGlyph) {
				t.Errorf("width %d: rows %q %q do not start with the marker and glyph", w, sel, other)
			}
		}
	}
}

// TestTableMarkGlyphNoColor checks the spec scenario "No color": with
// NO_COLOR set, the terminal output still shows the glyph, and the marked
// row's gutter is plain text.
func TestTableMarkGlyphNoColor(t *testing.T) {
	env := []string{"NO_COLOR=1", "TERM=xterm-256color"}
	prof := colorprofile.Env(env)
	if prof > colorprofile.Ascii {
		t.Fatalf("NO_COLOR gives profile %v, want Ascii or less", prof)
	}
	tb := newTestTable(row("a", "api", "node", "up"), Row{Key: "b", Cells: []string{"db", "postgres", "up"}, Tone: ToneDim})
	tb.MarkAllListed(nil)
	var buf bytes.Buffer
	w := &colorprofile.Writer{Forward: &buf, Profile: prof}
	if _, err := w.Write([]byte(tb.View())); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(buf.String(), "\n")
	if !strings.HasPrefix(ansi.Strip(lines[1]), selectionMarker+markGlyph+"api") {
		t.Errorf("selected marked row %q lost the marker or glyph", ansi.Strip(lines[1]))
	}
	// The unselected dimmed row loses its color and keeps the glyph as
	// plain text.
	ws := tb.widths()
	plain, _ := tb.renderLine([]string{"db", "postgres", "up"}, ws)
	// Downsampling leaves bare resets; anything else would be styling.
	if got, want := strings.ReplaceAll(lines[2], "\x1b[m", ""), " "+markGlyph+plain; got != want {
		t.Errorf("unselected marked row under NO_COLOR = %q, want %q", lines[2], want)
	}
}

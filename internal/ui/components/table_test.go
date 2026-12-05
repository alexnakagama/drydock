package components

import (
	"fmt"
	"image/color"
	"math"
	"math/rand/v2"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/alexnakagama/drydock/internal/ui/uitest"
)

func press(t *testing.T, tb *Table, keys ...string) {
	t.Helper()
	for _, k := range keys {
		tb.Update(uitest.KeyPress(k))
	}
}

func typeText(tb *Table, s string) {
	for _, r := range s {
		tb.Update(uitest.KeyPress(string(r)))
	}
}

func newTestTable(rows ...Row) Table {
	tb := NewTable([]Column{
		{Title: "NAME", Width: 10, Filter: true},
		{Title: "IMAGE", Width: 10, Flex: true, Filter: true},
		{Title: "STATUS", Width: 8},
	})
	tb.SetSize(60, 10)
	tb.SetRows(rows)
	return tb
}

func row(key, name, image, status string) Row {
	return Row{Key: key, Cells: []string{name, image, status}}
}

func selectedKey(tb *Table) string {
	r, ok := tb.Selected()
	if !ok {
		return ""
	}
	return r.Key
}

func TestTableNavigation(t *testing.T) {
	tb := newTestTable(
		row("a", "alpha", "img", "up"),
		row("b", "bravo", "img", "up"),
		row("c", "charlie", "img", "up"),
	)
	steps := []struct {
		key  string
		want string
	}{
		{"j", "b"}, {"down", "c"}, {"j", "c"}, // stops at the end
		{"k", "b"}, {"up", "a"}, {"k", "a"}, // stops at the start
		{"G", "c"}, {"g", "a"}, {"end", "c"}, {"home", "a"},
	}
	for i, s := range steps {
		handled, _ := tb.Update(uitest.KeyPress(s.key))
		if !handled {
			t.Fatalf("step %d: key %q not handled", i, s.key)
		}
		if got := selectedKey(&tb); got != s.want {
			t.Fatalf("step %d: after %q selected %q, want %q", i, s.key, got, s.want)
		}
	}
	if handled, _ := tb.Update(uitest.KeyPress("x")); handled {
		t.Error("unbound key x was consumed by the table")
	}
}

func TestTableSelectionSurvivesRefresh(t *testing.T) {
	tb := newTestTable(row("id-db", "db", "postgres", "up"), row("id-web", "web", "nginx", "up"))
	if got := selectedKey(&tb); got != "id-db" {
		t.Fatalf("initial selection %q, want id-db", got)
	}
	// A new container sorting above db appears.
	tb.SetRows([]Row{
		row("id-cache", "cache", "redis", "up"),
		row("id-db", "db", "postgres", "up"),
		row("id-web", "web", "nginx", "up"),
	})
	if got := selectedKey(&tb); got != "id-db" {
		t.Errorf("after refresh selected %q, want id-db", got)
	}
}

func TestTableSelectedRowDisappears(t *testing.T) {
	tb := newTestTable(row("a", "a", "", ""), row("b", "b", "", ""), row("c", "c", "", ""))
	press(t, &tb, "j") // b
	tb.SetRows([]Row{row("a", "a", "", ""), row("c", "c", "", "")})
	if got := selectedKey(&tb); got != "c" {
		t.Errorf("after removing b selected %q, want the row now at its position (c)", got)
	}
	press(t, &tb, "G") // c, the last row
	tb.SetRows([]Row{row("a", "a", "", "")})
	if got := selectedKey(&tb); got != "a" {
		t.Errorf("after removing the last row selected %q, want the new last row (a)", got)
	}
	tb.SetRows(nil)
	if _, ok := tb.Selected(); ok {
		t.Error("empty table reports a selection")
	}
	if v := ansi.Strip(tb.View()); !strings.Contains(v, "No items.") {
		t.Errorf("empty table does not show the empty-state message:\n%s", v)
	}
	tb.SetEmptyText("No containers.")
	if v := ansi.Strip(tb.View()); !strings.Contains(v, "No containers.") {
		t.Errorf("custom empty-state message missing:\n%s", v)
	}
}

func TestTableFilter(t *testing.T) {
	tb := newTestTable(
		row("1", "web", "nginx", "up"),
		row("2", "db", "Postgres:16", "up"),
		row("3", "POS-api", "alpine", "up"),
		row("4", "worker", "busybox", "pos"), // STATUS is not a filter column
	)
	press(t, &tb, "/")
	if !tb.InputFocused() {
		t.Fatal("/ did not focus the filter input")
	}
	typeText(&tb, "pos")
	if tb.Filter() != "pos" {
		t.Fatalf("filter %q, want pos", tb.Filter())
	}
	var got []string
	for _, r := range tb.visible {
		got = append(got, r.Key)
	}
	if strings.Join(got, ",") != "2,3" {
		t.Errorf("filter pos lists rows %v, want [2 3] (name or image, case-insensitive)", got)
	}

	// Enter keeps the filter and returns the keys to the view.
	press(t, &tb, "enter")
	if tb.InputFocused() || tb.Filter() != "pos" || tb.Len() != 2 {
		t.Fatalf("after enter: focused=%v filter=%q len=%d", tb.InputFocused(), tb.Filter(), tb.Len())
	}
	// The filter applies to refreshed rows too.
	tb.SetRows(append(tb.all, row("5", "repos", "x", "")))
	if tb.Len() != 3 {
		t.Errorf("refreshed rows not filtered: len=%d, want 3", tb.Len())
	}

	// Esc (Back) clears the filter and lists every row again.
	if !tb.Back() {
		t.Fatal("Back did not consume Esc with a filter applied")
	}
	if tb.Filter() != "" || tb.Len() != 5 {
		t.Errorf("after Back: filter=%q len=%d, want all 5 rows", tb.Filter(), tb.Len())
	}
	if tb.Back() {
		t.Error("Back consumed Esc with no filter to clear")
	}
}

func TestTableFilterEscWhileTyping(t *testing.T) {
	tb := newTestTable(row("1", "web", "nginx", ""), row("2", "db", "postgres", ""))
	press(t, &tb, "/")
	typeText(&tb, "web")
	if tb.Len() != 1 {
		t.Fatalf("len %d, want 1", tb.Len())
	}
	press(t, &tb, "esc")
	if tb.InputFocused() || tb.Filter() != "" || tb.Len() != 2 {
		t.Errorf("esc while typing: focused=%v filter=%q len=%d", tb.InputFocused(), tb.Filter(), tb.Len())
	}
}

func TestTableFilterTypesEveryPrintableKey(t *testing.T) {
	tb := newTestTable(row("1", "quay?", "x", ""))
	press(t, &tb, "/")
	typeText(&tb, "q:?jkgG/")
	if tb.Filter() != "q:?jkgG/" {
		t.Errorf("filter %q: navigation or command keys were not typed as text", tb.Filter())
	}
}

func TestTableNoMatchMessage(t *testing.T) {
	tb := newTestTable(row("1", "web", "nginx", ""))
	press(t, &tb, "/")
	typeText(&tb, "zzz")
	press(t, &tb, "enter")
	if v := ansi.Strip(tb.View()); !strings.Contains(v, `No rows match the filter "zzz".`) {
		t.Errorf("no-match message missing:\n%s", v)
	}
}

func TestTableScrollsToKeepSelectionVisible(t *testing.T) {
	var rows []Row
	for _, n := range []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k", "l"} {
		rows = append(rows, row(n, n, "", ""))
	}
	tb := newTestTable(rows...) // height 10: header + 9 rows
	press(t, &tb, "G")
	lines := strings.Split(ansi.Strip(tb.View()), "\n")
	if len(lines) != 10 {
		t.Fatalf("view has %d lines, want 10", len(lines))
	}
	if !strings.HasPrefix(lines[9], selectionMarker+" l ") {
		t.Errorf("last row not visible after G; last line %q", lines[9])
	}
}

func TestTableViewSizeAndSanitizing(t *testing.T) {
	tb := newTestTable(row("1", "evil\x1b[2Jname\nwith-newline", "a-very-long-image-name-that-does-not-fit-anywhere-at-all", "up"))
	v := tb.View()
	if strings.Contains(v, "\x1b[2J") {
		t.Error("control sequence from a cell reached the output")
	}
	lines := strings.Split(v, "\n")
	if len(lines) != 10 {
		t.Fatalf("view has %d lines, want 10", len(lines))
	}
	for i, l := range lines {
		if w := ansi.StringWidth(l); w != 60 {
			t.Errorf("line %d is %d cells wide, want 60: %q", i, w, ansi.Strip(l))
		}
	}
	if !strings.Contains(ansi.Strip(lines[1]), "…") {
		t.Errorf("long cell not truncated with an ellipsis: %q", ansi.Strip(lines[1]))
	}
}

func TestTableTinySizesDoNotPanic(t *testing.T) {
	tb := newTestTable(row("1", "a", "b", "c"))
	for _, sz := range [][2]int{{0, 0}, {1, 1}, {5, 2}, {3, 0}} {
		tb.SetSize(sz[0], sz[1])
		press(t, &tb, "j", "G", "/")
		_ = tb.View()
		press(t, &tb, "esc")
	}
}

func TestConfirmOnlyYConfirms(t *testing.T) {
	c := NewConfirm("Delete web?", "web (running) will be stopped")
	if c.Update(uitest.KeyPress("y")) != Accepted {
		t.Error("y did not confirm")
	}
	for _, k := range []string{"n", "esc", "Y", "enter", "q", "space", "ctrl+y"} {
		if got := c.Update(uitest.KeyPress(k)); got != Cancelled {
			t.Errorf("key %q gave %v, want Cancelled", k, got)
		}
	}
	if c.Update(tea.WindowSizeMsg{}) != Pending {
		t.Error("a non-key message closed the dialog")
	}
}

func TestPrompt(t *testing.T) {
	p, _ := NewPrompt("Volume name", "empty for a generated name")
	for _, r := range "  data " {
		p, _, _ = p.Update(uitest.KeyPress(string(r)))
	}
	p, out, _ := p.Update(uitest.KeyPress("enter"))
	if out != Accepted || p.Value() != "data" {
		t.Errorf("enter: outcome %v value %q, want Accepted \"data\"", out, p.Value())
	}
	p, _ = NewPrompt("x", "")
	if _, out, _ = p.Update(uitest.KeyPress("esc")); out != Cancelled {
		t.Errorf("esc: outcome %v, want Cancelled", out)
	}
	p, _ = NewPrompt("x", "")
	if _, out, _ = p.Update(uitest.KeyPress("q")); out != Pending {
		t.Errorf("q: outcome %v, want Pending (typed as text)", out)
	}
}

func TestDialogViewsFitWidth(t *testing.T) {
	long := strings.Repeat("x", 200)
	body := make([]string, 30)
	for i := range body {
		body[i] = long
	}
	for _, w := range []int{100, 40, 10} {
		v := NewConfirm(long, body...).View(w)
		for _, l := range strings.Split(v, "\n") {
			if lw := ansi.StringWidth(l); lw > max(w, dialogChrome+1) {
				t.Errorf("width %d: confirm line %d cells wide", w, lw)
			}
		}
		if n := strings.Count(v, "\n") + 1; n > maxConfirmLines+6 {
			t.Errorf("width %d: confirm dialog has %d lines; body not capped", w, n)
		}
		p, _ := NewPrompt(long, "")
		for _, l := range strings.Split(p.View(w), "\n") {
			if lw := ansi.StringWidth(l); lw > max(w, dialogChrome+1) {
				t.Errorf("width %d: prompt line %d cells wide", w, lw)
			}
		}
	}
}

// withStyles sets the package-global Styles to st for the rest of the test.
func withStyles(t *testing.T, st StyleSet) {
	t.Helper()
	old := Styles
	t.Cleanup(func() { Styles = old })
	Styles = st
}

// dialogLines returns the dialog's lines and checks that they all have the
// same width, which it returns.
func dialogLines(t *testing.T, v string) ([]string, int) {
	t.Helper()
	lines := strings.Split(v, "\n")
	w := ansi.StringWidth(lines[0])
	for i, l := range lines {
		if lw := ansi.StringWidth(l); lw != w {
			t.Fatalf("line %d is %d cells wide, line 0 is %d:\n%s", i, lw, w, ansi.Strip(v))
		}
	}
	return lines, w
}

func TestDialogWidth(t *testing.T) {
	cases := []struct{ content, maxWidth, want int }{
		{0, 200, minDialogWidth - dialogChrome},
		{10, 200, minDialogWidth - dialogChrome},
		{45, 200, 45},
		{maxDialogWidth - dialogChrome, 200, maxDialogWidth - dialogChrome},
		{90, 200, maxDialogWidth - dialogChrome},
		{90, 30, 30 - dialogChrome},
		{10, 30, 30 - dialogChrome},
		{10, dialogChrome, 1},
		{10, 0, 1},
		{10, -5, 1},
	}
	for _, c := range cases {
		if got := dialogWidth(c.content, c.maxWidth); got != c.want {
			t.Errorf("dialogWidth(%d, %d) = %d, want %d", c.content, c.maxWidth, got, c.want)
		}
	}
}

func TestConfirmFitsContent(t *testing.T) {
	// Short content: the minimum width, not the terminal's.
	_, w := dialogLines(t, NewConfirm("Delete container?", "web").View(80))
	if w != minDialogWidth {
		t.Errorf("short confirmation is %d cells wide, want %d", w, minDialogWidth)
	}

	// A long body line caps the width and is truncated with an ellipsis.
	ref := "registry.example.com/team/" + strings.Repeat("a", 90-len("registry.example.com/team/"))
	lines, w := dialogLines(t, NewConfirm("Delete image?", ref).View(120))
	if w != maxDialogWidth {
		t.Errorf("long confirmation is %d cells wide, want %d", w, maxDialogWidth)
	}
	var shown string
	for _, l := range lines {
		if s := ansi.Strip(l); strings.Contains(s, "registry.example.com") {
			shown = s
		}
	}
	if !strings.Contains(shown, "…") || strings.Contains(shown, ref) {
		t.Errorf("long reference not truncated with an ellipsis: %q", shown)
	}

	// Content between the bounds sets the width exactly.
	mid := strings.Repeat("m", 45)
	if _, w := dialogLines(t, NewConfirm("Delete?", mid).View(120)); w != 45+dialogChrome {
		t.Errorf("confirmation with a 45-cell line is %d cells wide, want %d", w, 45+dialogChrome)
	}

	// Narrow terminal: fits in it.
	if _, w := dialogLines(t, NewConfirm("Delete image?", ref).View(30)); w > 30 {
		t.Errorf("confirmation on a 30-column terminal is %d cells wide", w)
	}

	// Only the shown body lines are measured: a long line past the cap
	// does not widen the dialog.
	body := make([]string, maxConfirmLines+5)
	for i := range body {
		body[i] = "c" + itoa(i)
	}
	body[len(body)-1] = strings.Repeat("z", 90)
	if _, w := dialogLines(t, NewConfirm("Delete containers?", body...).View(120)); w != minDialogWidth {
		t.Errorf("hidden long body line widened the dialog to %d cells", w)
	}
}

func TestConfirmWrapsProse(t *testing.T) {
	sentence := "Volume cache-data (local driver) and all its data will be removed."
	v := NewConfirm("Delete volume cache-data?", sentence, "Its volumes are kept.").View(80)
	lines, w := dialogLines(t, v)
	if w != maxDialogWidth {
		t.Errorf("dialog is %d cells wide, want %d", w, maxDialogWidth)
	}
	text := ansi.Strip(v)
	if strings.Contains(text, "…") {
		t.Errorf("prose truncated instead of wrapped:\n%s", text)
	}
	// Rejoin the wrapped words: the whole sentence must be there.
	var words []string
	for _, l := range lines {
		words = append(words, strings.Fields(strings.Trim(ansi.Strip(l), "│╭╮╰╯─ "))...)
	}
	if !strings.Contains(strings.Join(words, " "), sentence) {
		t.Errorf("sentence not shown in full:\n%s", text)
	}
}

func TestConfirmBodyCap(t *testing.T) {
	long := strings.Repeat("word ", 30) // wraps to several lines
	tests := []struct {
		name     string
		body     []string
		wantMore string // the last body line, or "" when nothing is left out
	}{
		{"fits", []string{"a", "b", "c"}, ""},
		{"exactly the cap", slices.Repeat([]string{"x"}, maxConfirmLines), ""},
		{"one entry over", slices.Repeat([]string{"x"}, maxConfirmLines+1), "… and 2 more"},
		{"many entries", slices.Repeat([]string{"x"}, 30), "… and 19 more"},
		{"wrapped entries", slices.Repeat([]string{long}, 5), "… and 3 more"},
		{"one huge entry", []string{strings.Repeat(long, 5)}, "… and 1 more"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			shown := tt.body[:min(len(tt.body), maxConfirmLines)]
			got, _ := confirmBodyLines(shown, len(tt.body), 36)
			if len(got) > maxConfirmLines {
				t.Fatalf("%d body lines, want at most %d", len(got), maxConfirmLines)
			}
			for i, l := range got {
				if lw := ansi.StringWidth(l); lw > 36 {
					t.Errorf("line %d is %d cells wide", i, lw)
				}
			}
			last := got[len(got)-1]
			if tt.wantMore == "" {
				if strings.HasPrefix(last, "… and") {
					t.Errorf("unexpected summary %q", last)
				}
				return
			}
			if last != tt.wantMore {
				t.Errorf("last line %q, want %q", last, tt.wantMore)
			}
		})
	}
}

func TestPromptFitsContent(t *testing.T) {
	p, _ := NewPrompt("Volume name", "empty for a generated name")
	p.SetMaxWidth(80)
	if _, w := dialogLines(t, p.View(80)); w != minDialogWidth {
		t.Errorf("short prompt is %d cells wide, want %d", w, minDialogWidth)
	}

	p, _ = NewPrompt("Image to pull", strings.Repeat("p", 90))
	p.SetMaxWidth(120)
	if _, w := dialogLines(t, p.View(120)); w != maxDialogWidth {
		t.Errorf("prompt with a long placeholder is %d cells wide, want %d", w, maxDialogWidth)
	}
	p.SetMaxWidth(30)
	if _, w := dialogLines(t, p.View(30)); w > 30 {
		t.Errorf("prompt on a 30-column terminal is %d cells wide", w)
	}
}

// numbered returns n comma-terminated two-digit numbers, a text in which
// every run of three or more characters occurs once.
func numbered(n int) string {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, "%02d,", i)
	}
	return b.String()
}

// checkPromptWindow checks that the prompt dialog v keeps its typed text on
// one input line that shows a contiguous part of typed around the cursor
// at pos, neither wrapped nor cut with an ellipsis.
func checkPromptWindow(t *testing.T, v, typed string, pos, maxWidth int) {
	t.Helper()
	lines, w := dialogLines(t, v)
	if len(lines) != 3 {
		t.Fatalf("width %d: prompt has %d lines, want 3 (typed text wrapped?):\n%s", maxWidth, len(lines), ansi.Strip(v))
	}
	if w > maxWidth {
		t.Errorf("width %d: prompt is %d cells wide", maxWidth, w)
	}
	in := strings.Trim(ansi.Strip(lines[1]), "│ ")
	shown, ok := strings.CutPrefix(in, "> ")
	start := strings.Index(typed, shown)
	if !ok || shown == "" || start < 0 {
		t.Fatalf("width %d: input line %q is not a part of the typed text", maxWidth, in)
	}
	if pos < start || pos > start+len(shown) {
		t.Errorf("width %d: cursor %d outside the shown text [%d, %d)", maxWidth, pos, start, start+len(shown))
	}
}

func TestPromptScrollsTypedText(t *testing.T) {
	p, _ := NewPrompt("Volume name", "")
	p.SetMaxWidth(80)
	typed := numbered(30)
	for _, r := range typed {
		p, _, _ = p.Update(uitest.KeyPress(string(r)))
	}
	checkPromptWindow(t, p.View(80), typed, len(typed), 80)
	// Move the cursor back into the middle, then shrink and widen the
	// terminal: the text must still scroll, with the cursor in view.
	for range 43 {
		p, _, _ = p.Update(uitest.KeyPress("left"))
	}
	pos := len(typed) - 43
	for _, maxWidth := range []int{80, 30, 100} {
		p.SetMaxWidth(maxWidth)
		checkPromptWindow(t, p.View(maxWidth), typed, pos, maxWidth)
	}
	if p.Value() != typed {
		t.Errorf("value %q, want %q", p.Value(), typed)
	}
}

func TestDialogBorderColors(t *testing.T) {
	for _, dark := range []bool{true, false} {
		withStyles(t, NewStyles(dark))
		pal := lightPalette
		if dark {
			pal = darkPalette
		}
		// The SGR sequence that colors the top-left border corner, followed
		// by the corner itself.
		corner := func(c color.Color) string {
			sgr, _, _ := strings.Cut(lipgloss.NewStyle().Foreground(c).Render("╭"), "╭")
			return sgr + "╭"
		}
		first := func(v string) string { return strings.SplitN(v, "\n", 2)[0] }

		c := first(NewConfirm("Delete web?", "web").View(80))
		if !strings.HasPrefix(c, corner(pal.error)) {
			t.Errorf("dark=%v: confirm border not in the error color: %q", dark, c)
		}
		p, _ := NewPrompt("Image to pull", "nginx:latest")
		pv := first(p.View(80))
		if !strings.HasPrefix(pv, corner(pal.accent)) {
			t.Errorf("dark=%v: prompt border not in the accent color: %q", dark, pv)
		}
	}
}

func TestClean(t *testing.T) {
	cases := map[string]string{
		"a\r\nb":        "a b",
		"a\rb\nc\td":    "a b c d",
		"x\x1b[2Jy":     "x�[2Jy",
		"evil\u202etxt": "evil�txt",
		"plain ünïcödé": "plain ünïcödé",
	}
	for in, want := range cases {
		if got := Clean(in); got != want {
			t.Errorf("Clean(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestInputsDropBidiControls(t *testing.T) {
	tb := newTestTable(row("1", "web", "nginx", ""))
	press(t, &tb, "/")
	tb.Update(tea.PasteMsg{Content: "we\u202eb\u2066"})
	if tb.Filter() != "web" {
		t.Errorf("filter %q, want the bidi controls removed", tb.Filter())
	}
	p, _ := NewPrompt("x", "")
	p, _, _ = p.Update(tea.PasteMsg{Content: "da\u202dta"})
	if p.Value() != "data" {
		t.Errorf("prompt value %q, want the bidi controls removed", p.Value())
	}
}

func TestFilterInputVisibleAtHeightOne(t *testing.T) {
	tb := newTestTable(row("1", "web", "nginx", ""))
	tb.SetSize(30, 1)
	press(t, &tb, "/")
	typeText(&tb, "we")
	if v := ansi.Strip(tb.View()); !strings.HasPrefix(v, "/we") {
		t.Errorf("view %q, want the filter input", v)
	}
}

func TestSetRowsCopiesTheSlice(t *testing.T) {
	rows := []Row{row("1", "web", "nginx", ""), row("2", "db", "postgres", "")}
	tb := newTestTable(rows...)
	rows[0] = row("9", "changed", "x", "")
	if r, _ := tb.Selected(); r.Key != "1" {
		t.Errorf("table follows the caller's slice: selected %q", r.Key)
	}
}

func TestTableRowTones(t *testing.T) {
	rows := []Row{
		{Key: "a", Cells: []string{"alpha", "img", "up"}, Tone: ToneGood},
		{Key: "b", Cells: []string{"bravo", "img", "paused"}, Tone: ToneWarn},
		{Key: "c", Cells: []string{"charlie", "img", "exited"}, Tone: ToneDim},
		{Key: "d", Cells: []string{"delta", "img", "removing"}},
		{Key: "e", Cells: []string{"echo", "img", "?"}, Tone: Tone(99)}, // unknown tone
	}
	tb := newTestTable(rows...)
	press(t, &tb, "j") // select b, so a, c and d are unselected
	ws := tb.widths()
	plain := func(i int) string { l, _ := tb.renderLine(rows[i].Cells, ws); return l }
	selected := func(i int) string {
		return Styles.SelectionMarker.Render(selectionMarker) + Styles.TableSelected.Render(" "+plain(i))
	}
	lines := strings.Split(tb.View(), "\n")

	want := []string{
		"  " + Styles.RowGood.Render(plain(0)),
		selected(1),
		"  " + Styles.RowDim.Render(plain(2)),
		"  " + plain(3),
		"  " + plain(4),
	}
	for i, w := range want {
		if got := lines[i+1]; got != w {
			t.Errorf("row %q rendered %q, want %q", rows[i].Key, got, w)
		}
	}
	// The styles must actually differ, or the comparisons above prove nothing.
	if Styles.RowDim.Render(plain(2)) == plain(2) || Styles.RowGood.Render(plain(0)) == plain(0) {
		t.Fatal("tone styles render rows unchanged")
	}

	// A dimmed row, once selected, is the plain selection of the untoned line.
	press(t, &tb, "j") // select c
	lines = strings.Split(tb.View(), "\n")
	if got, w := lines[3], selected(2); got != w {
		t.Errorf("selected dimmed row rendered %q, want %q", got, w)
	}
	if strings.Contains(lines[3], Styles.RowDim.Render(plain(2))) {
		t.Error("selected dimmed row carries its tone style")
	}
	if got, w := lines[2], "  "+Styles.RowWarn.Render(plain(1)); got != w {
		t.Errorf("unselected warn row rendered %q, want %q", got, w)
	}
	for i, l := range lines {
		if w := ansi.StringWidth(l); w != 60 {
			t.Errorf("line %d is %d cells wide, want 60", i, w)
		}
	}
}

func TestTablePosition(t *testing.T) {
	type pos struct {
		selected, listed, total int
		filtered                bool
	}
	get := func(tb *Table) pos {
		s, l, n, f := tb.Position()
		return pos{s, l, n, f}
	}
	var rows []Row
	for i, n := range []string{"web1", "web2", "web3", "web4", "web5", "db1", "db2", "db3", "db4", "db5", "db6", "db7"} {
		rows = append(rows, row(string(rune('a'+i)), n, "img", ""))
	}
	filtered := func(f string) *Table {
		tb := newTestTable(rows...)
		press(t, &tb, "/")
		typeText(&tb, f)
		press(t, &tb, "enter")
		return &tb
	}

	unfiltered := newTestTable(rows...)
	press(t, &unfiltered, "j", "j")
	empty := newTestTable()

	cases := []struct {
		name string
		tb   *Table
		want pos
	}{
		{"unfiltered", &unfiltered, pos{3, 12, 12, false}},
		{"filtered", filtered("web"), pos{1, 5, 12, true}},
		{"filter matching nothing", filtered("zzz"), pos{0, 0, 12, true}},
		{"filter matching all rows", filtered("img"), pos{1, 12, 12, true}},
		{"empty without a filter", &empty, pos{0, 0, 0, false}},
	}
	for _, c := range cases {
		if got := get(c.tb); got != c.want {
			t.Errorf("%s: Position() = %+v, want %+v", c.name, got, c.want)
		}
	}

	// A whitespace-only filter, still being typed, narrows nothing.
	blank := newTestTable(rows...)
	press(t, &blank, "/", "space")
	if !blank.InputFocused() || blank.Filter() != " " {
		t.Fatalf("setup: focused=%v filter=%q, want the input focused with %q", blank.InputFocused(), blank.Filter(), " ")
	}
	if got, want := get(&blank), (pos{1, 12, 12, false}); got != want {
		t.Errorf("blank filter while typing: Position() = %+v, want %+v", got, want)
	}
	// A filter still being typed counts as applied.
	press(t, &blank, "w", "e", "b")
	if got, want := get(&blank), (pos{1, 5, 12, true}); got != want {
		t.Errorf("filter while typing: Position() = %+v, want %+v", got, want)
	}

	press(t, &unfiltered, "j")
	if got, want := get(&unfiltered), (pos{4, 12, 12, false}); got != want {
		t.Errorf("after moving the selection: Position() = %+v, want %+v", got, want)
	}
	press(t, &unfiltered, "G")
	if got, want := get(&unfiltered), (pos{12, 12, 12, false}); got != want {
		t.Errorf("after G: Position() = %+v, want %+v", got, want)
	}
}

func TestTableWindow(t *testing.T) {
	type win struct{ first, shown, listed int }
	get := func(tb *Table) win {
		f, s, l := tb.Window()
		return win{f, s, l}
	}
	// sized returns a table of the given height listing rows 0..n-1, named
	// "row-<i>" so that a filter can narrow them.
	sized := func(height, n int) *Table {
		rows := make([]Row, n)
		for i := range rows {
			rows[i] = row(fmt.Sprintf("k%d", i), fmt.Sprintf("row-%d", i), "img", "up")
		}
		tb := newTestTable(rows...)
		tb.SetSize(60, height)
		return &tb
	}

	// A 21-line table: one column header line and a body of 20 rows.
	top := sized(21, 100)
	if got, want := get(top), (win{1, 20, 100}); got != want {
		t.Errorf("100 rows at the top: Window() = %+v, want %+v", got, want)
	}
	press(t, top, "G")
	if got, want := get(top), (win{81, 20, 100}); got != want {
		t.Errorf("100 rows after G: Window() = %+v, want %+v", got, want)
	}
	press(t, top, "k")
	if got, want := get(top), (win{81, 20, 100}); got != want {
		t.Errorf("after G then k (the body does not scroll): Window() = %+v, want %+v", got, want)
	}
	press(t, top, "g")
	if got, want := get(top), (win{1, 20, 100}); got != want {
		t.Errorf("after g: Window() = %+v, want %+v", got, want)
	}

	if got, want := get(sized(21, 3)), (win{1, 3, 3}); got != want {
		t.Errorf("3 rows: Window() = %+v, want %+v", got, want)
	}
	if got, want := get(sized(21, 20)), (win{1, 20, 20}); got != want {
		t.Errorf("exactly a body of rows: Window() = %+v, want %+v", got, want)
	}

	// The filter input takes the body's last line.
	filtering := sized(21, 100)
	press(t, filtering, "/")
	if !filtering.InputFocused() {
		t.Fatal("setup: / did not open the filter input")
	}
	if got, want := get(filtering), (win{1, 19, 100}); got != want {
		t.Errorf("filter input open at the top: Window() = %+v, want %+v", got, want)
	}
	atEnd := sized(21, 100)
	press(t, atEnd, "G", "/")
	if got, want := get(atEnd), (win{82, 19, 100}); got != want {
		t.Errorf("filter input open after G: Window() = %+v, want %+v", got, want)
	}
	press(t, atEnd, "esc")
	if got, want := get(atEnd), (win{81, 20, 100}); got != want {
		t.Errorf("filter input closed again: Window() = %+v, want %+v", got, want)
	}

	// listed counts the rows after the filter: row-1 and row-10..row-19.
	narrowed := sized(21, 100)
	press(t, narrowed, "/")
	typeText(narrowed, "row-1")
	press(t, narrowed, "enter")
	if got, want := get(narrowed), (win{1, 11, 11}); got != want {
		t.Errorf("filter narrowing to 11 rows: Window() = %+v, want %+v", got, want)
	}
	// A filter applied at the end of a long list moves the window back to
	// the rows that are left, and Window() agrees with what is drawn.
	scrolled := sized(21, 100)
	press(t, scrolled, "G", "/")
	typeText(scrolled, "row-1")
	press(t, scrolled, "enter")
	if got, want := get(scrolled), (win{1, 11, 11}); got != want {
		t.Errorf("filter narrowing to 11 rows after G: Window() = %+v, want %+v", got, want)
	}
	if lines := strings.Split(ansi.Strip(scrolled.View()), "\n"); len(lines) < 2 || !strings.Contains(lines[1], "row-1 ") {
		t.Errorf("filter narrowing to 11 rows after G: first body line is not row-1:\n%s", strings.Join(lines, "\n"))
	}
	nothing := sized(21, 100)
	press(t, nothing, "/")
	typeText(nothing, "zzz")
	press(t, nothing, "enter")
	if got, want := get(nothing), (win{}); got != want {
		t.Errorf("filter matching nothing: Window() = %+v, want %+v", got, want)
	}

	empty := newTestTable()
	if got, want := get(&empty), (win{}); got != want {
		t.Errorf("empty list: Window() = %+v, want %+v", got, want)
	}

	// SetColumns drops the rows until the next SetRows.
	cleared := sized(21, 100)
	press(t, cleared, "G")
	cleared.SetColumns(cleared.cols)
	if got, want := get(cleared), (win{}); got != want {
		t.Errorf("after SetColumns, before SetRows: Window() = %+v, want %+v", got, want)
	}

	// No room for a row: nothing is shown, and the window stays in range.
	for _, h := range []int{0, 1} {
		tiny := sized(h, 5)
		press(t, tiny, "G")
		f, s, l := tiny.Window()
		if s != 0 || l != 5 || f < 1 || f > l {
			t.Errorf("height %d: Window() = %d, %d, %d, want 0 shown of 5 with first in [1, 5]", h, f, s, l)
		}
	}

	// The window always matches the rows the body draws, with the filter
	// input closed and open: the rows View draws are exactly rows f-1 to
	// f-2+s, and the body shows as many rows as fit.
	rowName := regexp.MustCompile(`\brow-(\d+) `)
	for _, filter := range []bool{false, true} {
		for _, h := range []int{2, 3, 5, 21} {
			tb := sized(h, 30)
			if filter {
				press(t, tb, "/")
			}
			body := h - 1
			if filter {
				body--
			}
			for step := range 40 {
				f, s, l := tb.Window()
				if f < 1 || f > l || s < 0 || f-1+s > l || l != 30 {
					t.Fatalf("filter %v, height %d, step %d: Window() = %d, %d, %d out of range", filter, h, step, f, s, l)
				}
				if want := max(min(body, 30), 0); s != want {
					t.Fatalf("filter %v, height %d, step %d: shown %d, want %d", filter, h, step, s, want)
				}
				var drawn []string
				for _, line := range strings.Split(ansi.Strip(tb.View()), "\n")[1:] {
					if m := rowName.FindStringSubmatch(line); m != nil {
						drawn = append(drawn, m[1])
					}
				}
				var want []string
				for i := f - 1; i < f-1+s; i++ {
					want = append(want, fmt.Sprint(i))
				}
				if !slices.Equal(drawn, want) {
					t.Fatalf("filter %v, height %d, step %d: View draws rows %v, Window() = %d, %d, %d says %v", filter, h, step, drawn, f, s, l, want)
				}
				if filter {
					// While filtering, keys are filter text: move with the
					// table's selection instead.
					tb.cursor = min(tb.cursor+1, l-1)
					tb.clampOffset()
				} else {
					press(t, tb, "j")
				}
			}
		}
	}
}

// colStarts returns the cell offset at which each column starts in a
// rendered line of tb, gutter included.
func colStarts(tb *Table) []int {
	var starts []int
	x := gutterWidth
	for _, w := range tb.widths() {
		starts = append(starts, x)
		x += w + columnGap
	}
	return starts
}

func TestTableWidthsFitContent(t *testing.T) {
	// Like the containers view: NAME, IMAGE and PORTS grow, STATUS doesn't.
	cols := []Column{
		{Title: "NAME", Width: 20, Flex: true, Filter: true},
		{Title: "IMAGE", Width: 24, Flex: true, Filter: true},
		{Title: "STATUS", Width: 22},
		{Title: "PORTS", Width: 24, Flex: true},
	}
	newTable := func(rows ...Row) Table {
		tb := NewTable(cols)
		tb.SetSize(120, 10)
		tb.SetRows(rows)
		return tb
	}
	r := func(key, name, image string) Row {
		return Row{Key: key, Cells: []string{name, image, "Up 2 hours", "80/tcp"}}
	}
	sum := func(ws []int) int {
		n := columnGap * (len(ws) - 1)
		for _, w := range ws {
			n += w
		}
		return n
	}

	t.Run("short names keep their minimum", func(t *testing.T) {
		tb := newTable(r("1", "db", "postgres"), r("2", "web", "nginx"), r("3", "worker", "busybox"))
		ws := tb.widths()
		if ws[0] != 20 || ws[1] != 24 || ws[2] != 22 {
			t.Errorf("widths %v: NAME, IMAGE and STATUS should stay at their minimums 20, 24, 22", ws)
		}
		if want := 120 - gutterWidth - (20 + 24 + 22 + 3*columnGap); ws[3] != want {
			t.Errorf("PORTS width %d, want the remainder %d", ws[3], want)
		}
		if got := sum(ws); got != 120-gutterWidth {
			t.Errorf("columns take %d cells, want %d", got, 120-gutterWidth)
		}
	})

	long := strings.Repeat("i", 40)
	t.Run("long value widens its column", func(t *testing.T) {
		tb := newTable(r("1", "web", "nginx"), r("2", "app", long))
		ws := tb.widths()
		if ws[1] != 40 || ws[0] != 20 {
			t.Errorf("widths %v: want NAME 20 and IMAGE 40", ws)
		}
		lines := strings.Split(ansi.Strip(tb.View()), "\n")
		if !strings.Contains(lines[2], long) {
			t.Errorf("40-cell image truncated: %q", lines[2])
		}
		if strings.Contains(lines[2], "…") {
			t.Errorf("line truncated with room to spare: %q", lines[2])
		}
	})

	t.Run("filtering re-measures", func(t *testing.T) {
		tb := newTable(r("1", "web", "nginx"), r("2", "app", long))
		press(t, &tb, "/")
		typeText(&tb, "web")
		if ws := tb.widths(); ws[1] != 24 {
			t.Errorf("IMAGE width %d after the long row was filtered out, want 24", ws[1])
		}
		press(t, &tb, "esc")
		if ws := tb.widths(); ws[1] != 40 {
			t.Errorf("IMAGE width %d after the filter was cleared, want 40", ws[1])
		}
		tb.SetRows([]Row{r("1", "web", "nginx")})
		if ws := tb.widths(); ws[1] != 24 {
			t.Errorf("IMAGE width %d after the long row was removed, want 24", ws[1])
		}
	})

	t.Run("growth is shared when not everything fits", func(t *testing.T) {
		tb := newTable(r("1", strings.Repeat("n", 60), strings.Repeat("i", 60)))
		ws := tb.widths()
		// 22 spare cells, and both NAME and IMAGE want more than half of
		// them: each grows by 11, and PORTS keeps its minimum.
		if ws[0] != 31 || ws[1] != 35 || ws[3] != 24 {
			t.Errorf("widths %v, want NAME 31, IMAGE 35, PORTS 24", ws)
		}
		if got := sum(ws); got != 120-gutterWidth {
			t.Errorf("columns take %d cells, want %d", got, 120-gutterWidth)
		}
	})

	t.Run("small need is met before sharing", func(t *testing.T) {
		tb := newTable(r("1", strings.Repeat("n", 23), strings.Repeat("i", 80)))
		ws := tb.widths()
		// 22 spare cells: NAME needs 3 and gets them, IMAGE the other 19.
		if ws[0] != 23 || ws[1] != 24+19 {
			t.Errorf("widths %v, want NAME 23 and IMAGE the rest of the spare width", ws)
		}
	})

	t.Run("titles count", func(t *testing.T) {
		tb := NewTable([]Column{{Title: "A-LONG-TITLE", Width: 4, Flex: true}, {Title: "B", Width: 4, Flex: true}})
		tb.SetSize(40, 5)
		tb.SetRows([]Row{{Key: "1", Cells: []string{"x", "y"}}})
		if ws := tb.widths(); ws[0] != 12 || ws[1] != 40-gutterWidth-12-columnGap {
			t.Errorf("widths %v, want the first column as wide as its title", ws)
		}
	})

	t.Run("cut when the minimums do not fit", func(t *testing.T) {
		tb := newTable(r("1", "web", long))
		tb.SetSize(50, 5)
		ws := tb.widths()
		if ws[0] != 20 || ws[1] != 24 || ws[2] != 22 || ws[3] != 24 {
			t.Errorf("widths %v, want the minimums", ws)
		}
		for i, l := range strings.Split(tb.View(), "\n") {
			if w := ansi.StringWidth(l); w != 50 {
				t.Errorf("line %d is %d cells wide, want 50", i, w)
			}
		}
	})
}

func TestTableSelectionGutter(t *testing.T) {
	tb := newTestTable(row("a", "db", "postgres", "up"), row("b", "web", "nginx", "up"), row("c", "worker", "busybox", "up"))
	press(t, &tb, "j") // web
	check := func(want int) {
		t.Helper()
		lines := strings.Split(ansi.Strip(tb.View()), "\n")
		for i, l := range lines {
			marked := strings.HasPrefix(l, selectionMarker+" ")
			if i == want+1 {
				if !marked {
					t.Errorf("selected line %d %q does not start with the marker", i, l)
				}
			} else if !strings.HasPrefix(l, "  ") {
				t.Errorf("line %d %q does not start with a blank gutter", i, l)
			}
			if w := ansi.StringWidth(l); w != 60 {
				t.Errorf("line %d is %d cells wide, want 60", i, w)
			}
		}
		// Columns line up with the header, selected row included.
		header := lines[0]
		for c, x := range colStarts(&tb) {
			title := tb.cols[c].Title
			if got := ansi.Cut(header, x, x+len(title)); got != title {
				t.Errorf("header column %d at %d reads %q, want %q", c, x, got, title)
			}
		}
		x := colStarts(&tb)[1]
		for i, img := range []string{"postgres", "nginx", "busybox"} {
			if got := ansi.Cut(lines[i+1], x, x+len(img)); got != img {
				t.Errorf("row %d IMAGE at %d reads %q, want %q", i, x, got, img)
			}
		}
	}
	check(1)
	press(t, &tb, "j")
	check(2)

	if v := tb.View(); strings.Contains(v, "\x1b[7m") {
		t.Error("the selection still uses reverse video")
	}
}

func TestTableGutterNarrowerThanItself(t *testing.T) {
	tb := newTestTable(row("a", "db", "postgres", "up"))
	tb.SetSize(1, 3)
	for i, l := range strings.Split(tb.View(), "\n") {
		if w := ansi.StringWidth(l); w != 1 {
			t.Errorf("line %d is %d cells wide, want 1", i, w)
		}
	}
}

// messageAt returns the row and column, in cells, at which msg starts in
// the stripped view v, or -1, -1 if it is not shown.
func messageAt(v, msg string) (row, col int) {
	for i, l := range strings.Split(ansi.Strip(v), "\n") {
		if j := strings.Index(l, msg); j >= 0 {
			return i, ansi.StringWidth(l[:j])
		}
	}
	return -1, -1
}

func TestTableEmptyMessageCentered(t *testing.T) {
	const msg = "No running containers (2 stopped; press a to show all)."
	tb := newTestTable()
	tb.SetSize(100, 9) // header + 8 body lines
	tb.SetEmptyText(msg)
	v := tb.View()
	r, c := messageAt(v, msg)
	// 8 body lines, 1 for the message: 3 above it, 4 below. 45 spare cells:
	// 22 to the left, 23 to the right.
	if r != 1+3 || c != (100-len(msg))/2 {
		t.Errorf("message at row %d column %d, want row 4 column %d:\n%s", r, c, (100-len(msg))/2, ansi.Strip(v))
	}
	lines := strings.Split(v, "\n")
	if len(lines) != 9 {
		t.Fatalf("view has %d lines, want 9", len(lines))
	}
	for i, l := range lines {
		if w := ansi.StringWidth(l); w != 100 {
			t.Errorf("line %d is %d cells wide, want 100", i, w)
		}
	}
}

// checkWidths fails t unless v has n lines, each exactly w cells wide.
func checkWidths(t *testing.T, v string, n, w int) {
	t.Helper()
	lines := strings.Split(v, "\n")
	if len(lines) != n {
		t.Fatalf("view has %d lines, want %d", len(lines), n)
	}
	for i, l := range lines {
		if lw := ansi.StringWidth(l); lw != w {
			t.Errorf("line %d is %d cells wide, want %d", i, lw, w)
		}
	}
}

func TestTableEmptyHintKeycap(t *testing.T) {
	const (
		before = "No running containers (2 stopped; press "
		key    = "a"
		after  = " to show all)."
		plain  = before + key + after             // 55 cells
		padded = before + " " + key + " " + after // 57 cells: the keycap's padding
	)
	keycap := Styles.FooterKey.Render(key)
	newHint := func(width int) Table {
		tb := newTestTable()
		tb.SetSize(width, 9) // header + 8 body lines
		tb.SetEmptyHint(before, key, after)
		return tb
	}

	t.Run("fits", func(t *testing.T) {
		for _, w := range []int{100, len(padded)} {
			tb := newHint(w)
			v := tb.View()
			if r, c := messageAt(v, padded); r != 1+3 || c != (w-len(padded))/2 {
				t.Errorf("width %d: message at row %d column %d, want row 4 column %d:\n%s", w, r, c, (w-len(padded))/2, ansi.Strip(v))
			}
			if r, _ := messageAt(v, "press  a  to"); r < 0 {
				t.Errorf("width %d: keycap padding missing:\n%s", w, ansi.Strip(v))
			}
			if !strings.Contains(v, keycap) {
				t.Errorf("width %d: key not drawn as a keycap: %q", w, v)
			}
			if !strings.Contains(v, Styles.Empty.Render(before)) || !strings.Contains(v, Styles.Empty.Render(after)) {
				t.Errorf("width %d: words around the key not drawn in the empty style: %q", w, v)
			}
			checkWidths(t, v, 9, w)
		}
	})

	t.Run("too narrow for the keycap", func(t *testing.T) {
		// One cell short of the keycap version: the plain text still fits
		// whole, without the keycap's padding.
		tb := newHint(len(padded) - 1)
		v := tb.View()
		if r, _ := messageAt(v, plain); r != 1+3 {
			t.Errorf("plain message not shown on row 4:\n%s", ansi.Strip(v))
		}
		if strings.Contains(v, keycap) {
			t.Errorf("keycap drawn although it does not fit: %q", v)
		}
		checkWidths(t, v, 9, len(padded)-1)
	})

	t.Run("truncated", func(t *testing.T) {
		tb := newHint(30)
		v := tb.View()
		want := Truncate(plain, 30)
		if r, c := messageAt(v, want); r != 1+3 || c != 0 {
			t.Errorf("truncated message at row %d column %d, want row 4 column 0:\n%s", r, c, ansi.Strip(v))
		}
		if strings.Contains(v, keycap) {
			t.Errorf("keycap drawn in a truncated message: %q", v)
		}
		checkWidths(t, v, 9, 30)
	})

	t.Run("no-match message has no keycap", func(t *testing.T) {
		tb := newTestTable(row("1", "web", "nginx", ""))
		tb.SetSize(100, 10)
		tb.SetEmptyHint(before, key, after)
		press(t, &tb, "/")
		typeText(&tb, "zzz")
		press(t, &tb, "enter")
		v := tb.View()
		if r, _ := messageAt(v, `No rows match the filter "zzz".`); r < 0 {
			t.Errorf("no-match message not shown:\n%s", ansi.Strip(v))
		}
		if r, _ := messageAt(v, "press"); r >= 0 || strings.Contains(v, keycap) {
			t.Errorf("hint shown under an active filter:\n%s", ansi.Strip(v))
		}
	})

	t.Run("blank key draws no keycap", func(t *testing.T) {
		tb := newTestTable()
		tb.SetSize(100, 9)
		tb.SetEmptyHint("press ", "\t", " to go")
		v := tb.View()
		if strings.Contains(v, Styles.FooterKey.Render(" ")) {
			t.Errorf("blank key drawn as an empty keycap: %q", v)
		}
		if r, _ := messageAt(v, "press   to go"); r < 0 {
			t.Errorf("plain message not shown:\n%s", ansi.Strip(v))
		}
		checkWidths(t, v, 9, 100)
	})

	t.Run("key alone", func(t *testing.T) {
		tb := newTestTable()
		tb.SetSize(20, 3)
		tb.SetEmptyHint("", key, "")
		v := tb.View()
		if !strings.Contains(v, keycap) {
			t.Errorf("lone key not drawn as a keycap: %q", v)
		}
		if strings.Contains(v, Styles.Empty.Render("")) && Styles.Empty.Render("") != "" {
			t.Errorf("empty parts rendered as bare escape sequences: %q", v)
		}
		checkWidths(t, v, 3, 20)
	})

	t.Run("SetEmptyText clears the key", func(t *testing.T) {
		tb := newHint(100)
		tb.SetEmptyText("No containers.")
		v := tb.View()
		if r, _ := messageAt(v, "No containers."); r < 0 || strings.Contains(v, keycap) {
			t.Errorf("SetEmptyText did not replace the hint:\n%s", ansi.Strip(v))
		}
	})
}

func TestTableNoMatchMessageCentered(t *testing.T) {
	tb := newTestTable(row("1", "web", "nginx", ""))
	press(t, &tb, "/")
	typeText(&tb, "zzz")
	const msg = `No rows match the filter "zzz".`
	// While typing, the body is the 8 lines between the header and the
	// input: 3 above the message, 4 below. Of the 29 spare cells, 14 go to
	// the left.
	if r, c := messageAt(tb.View(), msg); r != 1+3 || c != (60-len(msg))/2 {
		t.Errorf("while typing: message at row %d column %d, want row 4 column %d", r, c, (60-len(msg))/2)
	}
	press(t, &tb, "enter")
	// With the input closed the body is 9 lines: 4 above, 4 below.
	v := tb.View()
	if r, c := messageAt(v, msg); r != 1+4 || c != (60-len(msg))/2 {
		t.Errorf("message at row %d column %d, want row 5 column %d:\n%s", r, c, (60-len(msg))/2, ansi.Strip(v))
	}
}

func TestTableEmptyMessageTruncated(t *testing.T) {
	tb := newTestTable()
	tb.SetSize(20, 4)
	tb.SetEmptyText(strings.Repeat("m", 50))
	lines := strings.Split(tb.View(), "\n")
	if len(lines) != 4 {
		t.Fatalf("view has %d lines, want 4", len(lines))
	}
	for i, l := range lines {
		if w := ansi.StringWidth(l); w != 20 {
			t.Errorf("line %d is %d cells wide, want 20", i, w)
		}
	}
	if !strings.Contains(ansi.Strip(tb.View()), "…") {
		t.Error("long empty message not truncated with an ellipsis")
	}
}

// naiveGrow is the definition growToNatural must match: hand out one cell
// at a time, left to right, to the flex columns still below their natural
// width, and return the cells left over.
func naiveGrow(ws, flex, natural []int, extra int) int {
	for extra > 0 {
		gave := false
		for _, i := range flex {
			if extra > 0 && ws[i] < natural[i] {
				ws[i]++
				extra--
				gave = true
			}
		}
		if !gave {
			break
		}
	}
	return extra
}

func TestGrowToNaturalMatchesOneCellAtATime(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	for n := range 5000 {
		cols := 1 + rng.IntN(6)
		ws := make([]int, cols)
		natural := make([]int, cols)
		var flex []int
		for i := range cols {
			ws[i] = 1 + rng.IntN(10)
			natural[i] = ws[i] + rng.IntN(6) // equal needs are common
			if rng.IntN(3) > 0 {
				flex = append(flex, i)
			}
		}
		extra := rng.IntN(30)
		want := slices.Clone(ws)
		wantLeft := naiveGrow(want, flex, natural, extra)

		tb := Table{natural: natural}
		got := slices.Clone(ws)
		gotLeft := tb.growToNatural(got, slices.Clone(flex), extra)
		if !slices.Equal(got, want) || gotLeft != wantLeft {
			t.Fatalf("case %d: ws %v natural %v flex %v extra %d: got %v left %d, want %v left %d",
				n, ws, natural, flex, extra, got, gotLeft, want, wantLeft)
		}
	}
}

func TestTableExactSizeAtTinySizes(t *testing.T) {
	populated := func() Table { return newTestTable(row("a", "db", "postgres", "up"), row("b", "web", "nginx", "up")) }
	empty := func() Table { return newTestTable() }
	noMatch := func(submit bool) func() Table {
		return func() Table {
			tb := newTestTable(row("a", "db", "postgres", "up"))
			press(t, &tb, "/")
			typeText(&tb, "zzz")
			if submit {
				press(t, &tb, "enter")
			}
			return tb
		}
	}
	cases := map[string]func() Table{
		"populated":             populated,
		"empty":                 empty,
		"no match while typing": noMatch(false),
		"no match":              noMatch(true),
	}
	for name, mk := range cases {
		for w := range 5 {
			for h := range 5 {
				tb := mk()
				tb.SetSize(w, h)
				v := tb.View()
				if w == 0 || h == 0 {
					if v != "" {
						t.Errorf("%s %dx%d: view %q, want empty", name, w, h, v)
					}
					continue
				}
				lines := strings.Split(v, "\n")
				if len(lines) != h {
					t.Errorf("%s %dx%d: %d lines, want %d", name, w, h, len(lines), h)
				}
				for i, l := range lines {
					if lw := ansi.StringWidth(l); lw != w {
						t.Errorf("%s %dx%d: line %d is %d cells wide: %q", name, w, h, i, lw, ansi.Strip(l))
					}
				}
			}
		}
	}
}

func TestTableEmptyMessagesSanitized(t *testing.T) {
	const hostile = "evil\x1b]0;pwned\x07\u202etxt\x1b[2J"
	check := func(name string, tb *Table) {
		t.Helper()
		v := tb.View()
		stripped := ansi.Strip(v)
		for _, bad := range []string{"\x1b", "\u202e", "\x07"} {
			if strings.Contains(stripped, bad) {
				t.Errorf("%s: %q reached the output: %q", name, bad, stripped)
			}
		}
		if strings.Contains(v, "\x1b[2J") || strings.Contains(v, "\x1b]0;") {
			t.Errorf("%s: control sequence from untrusted text reached the output", name)
		}
		if !strings.Contains(stripped, "evil") {
			t.Errorf("%s: message not shown: %q", name, stripped)
		}
		for i, l := range strings.Split(v, "\n") {
			if w := ansi.StringWidth(l); w != 60 {
				t.Errorf("%s: line %d is %d cells wide, want 60", name, i, w)
			}
		}
	}

	tb := newTestTable()
	tb.SetEmptyText(hostile)
	check("empty text", &tb)

	// Short enough that the keycap fits in 60 cells, so the keycap path is
	// the one sanitizing all three parts.
	const short = "evil\x1b]0;p\x07\u202e\x1b[2J"
	tb = newTestTable()
	tb.SetEmptyHint(short, short, short)
	if v := tb.View(); !strings.Contains(v, Styles.FooterKey.Render(Clean(short))) {
		t.Errorf("empty hint: keycap path not taken: %q", ansi.Strip(v))
	}
	check("empty hint", &tb)

	tb = newTestTable()
	tb.SetEmptyHint(hostile, hostile, hostile)
	check("empty hint, too wide for the keycap", &tb)

	tb = newTestTable()
	tb.SetEmptyHint("", "evil\x1b[2J", "")
	check("empty hint key", &tb)

	tb = newTestTable(row("a", "db", "postgres", "up"))
	press(t, &tb, "/")
	tb.Update(tea.PasteMsg{Content: hostile})
	check("no-match while typing", &tb)
	press(t, &tb, "enter")
	check("no-match", &tb)
}

// TestDialogsSanitizeUntrustedText checks that text from the engine (names
// in titles and bodies) cannot inject escape sequences, bidi overrides or
// line breaks through a dialog, and that the dialog stays rectangular.
func TestDialogsSanitizeUntrustedText(t *testing.T) {
	hostile := "x\x1b]0;pwned\x07y\x1b[31mz\u202eevil\r\nnext\tcol\x9b2J"
	check := func(t *testing.T, name, v string, maxWidth int) {
		t.Helper()
		for _, bad := range []string{"\x1b]", "\x07", "\u202e", "\x1b[31m", "\x1b[2J", "\x9b", "\r", "\t", "pwned\x07"} {
			if strings.Contains(v, bad) {
				t.Errorf("%s: output contains %q", name, bad)
			}
		}
		if _, w := dialogLines(t, v); w > maxWidth {
			t.Errorf("%s: %d cells wide on a %d-column terminal", name, w, maxWidth)
		}
	}
	for _, w := range []int{80, 30} {
		long := strings.Repeat(hostile+" ", 10)
		check(t, "confirm", NewConfirm("Delete "+hostile+"?", hostile, long).View(w), w)
		p, _ := NewPrompt("Pull "+hostile, hostile)
		p.SetMaxWidth(w)
		check(t, "prompt", p.View(w), w)
	}
}

// TestDialogsWideRunes checks the width math with double-width runes: every
// line has the same width, within the limits.
func TestDialogsWideRunes(t *testing.T) {
	for _, w := range []int{80, 31, 30} {
		v := NewConfirm("削除しますか 日本語のコンテナ名?", strings.Repeat("日本", 40), "ボリューム は 保持 されます "+strings.Repeat("語", 50)).View(w)
		if _, dw := dialogLines(t, v); dw > min(w, maxDialogWidth) {
			t.Errorf("width %d: confirm is %d cells wide", w, dw)
		}
		p, _ := NewPrompt("イメージ名", "例 nginx")
		p.SetMaxWidth(w)
		for _, r := range strings.Repeat("日本語", 20) {
			p, _, _ = p.Update(uitest.KeyPress(string(r)))
		}
		lines, dw := dialogLines(t, p.View(w))
		if len(lines) != 3 || dw > w {
			t.Errorf("width %d: prompt has %d lines, %d cells wide:\n%s", w, len(lines), dw, ansi.Strip(p.View(w)))
		}
	}
}

func TestTruncateMiddle(t *testing.T) {
	cases := []struct {
		s     string
		width int
		want  string
	}{
		{"short", 10, "short"},
		{"exactly10!", 10, "exactly10!"},
		{"abcdefghijkl", 7, "abc…jkl"},
		{"abcdefghijkl", 8, "abcd…jkl"},
		{"abcdefghijkl", 2, "a…"},
		{"abcdefghijkl", 0, ""},
	}
	for _, c := range cases {
		if got := TruncateMiddle(c.s, c.width); got != c.want {
			t.Errorf("TruncateMiddle(%q, %d) = %q, want %q", c.s, c.width, got, c.want)
		}
	}
	for w := 3; w < 20; w++ {
		if got := TruncateMiddle(strings.Repeat("日本", 20), w); ansi.StringWidth(got) > w {
			t.Errorf("wide runes at width %d: %q is %d cells", w, got, ansi.StringWidth(got))
		}
	}
}

// TestConfirmKeepsDistinguishingEnds checks that two long names differing
// only at the end stay distinguishable in their confirmation dialogs.
func TestConfirmKeepsDistinguishingEnds(t *testing.T) {
	prefix := strings.Repeat("shared_prefix_", 6) // no spaces or hyphens to wrap at
	a, b := prefix+"alpha", prefix+"bravo"
	va := ansi.Strip(NewConfirm("Delete volume "+a+"?", a).View(80))
	vb := ansi.Strip(NewConfirm("Delete volume "+b+"?", b).View(80))
	if va == vb {
		t.Fatalf("dialogs for %q and %q render the same:\n%s", a, b, va)
	}
	if !strings.Contains(va, "alpha") || !strings.Contains(vb, "bravo") {
		t.Errorf("name ends not shown:\n%s\n%s", va, vb)
	}
}

func TestConfirmTitleWraps(t *testing.T) {
	v := NewConfirm("Delete image registry.example.com/team/service:1.2.3 now?", "x").View(80)
	lines, _ := dialogLines(t, v)
	title := strings.TrimSpace(strings.Trim(ansi.Strip(lines[1]), "│")) + " " +
		strings.TrimSpace(strings.Trim(ansi.Strip(lines[2]), "│"))
	if title != "Delete image registry.example.com/team/service:1.2.3 now?" {
		t.Errorf("title not wrapped in full over two lines:\n%s", ansi.Strip(v))
	}

	// Past two lines, the title is cut with an ellipsis.
	long := strings.TrimSpace(strings.Repeat("word ", 40))
	got := confirmTitle(long, 36)
	if len(got) != maxConfirmTitleLines || !strings.HasSuffix(got[1], "…") {
		t.Errorf("long title gave %q, want %d lines ending in …", got, maxConfirmTitleLines)
	}
	for _, l := range got {
		if ansi.StringWidth(l) > 36 {
			t.Errorf("title line %q wider than 36", l)
		}
	}
}

// TestConfirmViewCapsWrappedBody checks the line cap through View, where
// the width comes from the content: long wrapped entries end in the count
// of what is left out, with the keys still shown on the bottom edge.
func TestConfirmViewCapsWrappedBody(t *testing.T) {
	entry := strings.TrimSpace(strings.Repeat("container-name ", 10)) // 149 cells, 3 lines at 56
	v := NewConfirm("Delete containers?", slices.Repeat([]string{entry}, 8)...).View(80)
	lines, w := dialogLines(t, v)
	if w != maxDialogWidth {
		t.Errorf("dialog is %d cells wide, want %d", w, maxDialogWidth)
	}
	// top edge + title + blank + body + bottom edge
	if body := len(lines) - 4; body != maxConfirmLines {
		t.Errorf("%d body lines, want %d:\n%s", body, maxConfirmLines, ansi.Strip(v))
	}
	strip := func(i int) string { return strings.TrimSpace(strings.Trim(ansi.Strip(lines[i]), "│")) }
	if got := strip(len(lines) - 2); got != "… and 5 more" {
		t.Errorf("last body line %q, want %q", got, "… and 5 more")
	}
	if got := ansi.Strip(lines[len(lines)-1]); !strings.HasSuffix(got, " y  confirm   esc  cancel ─╯") {
		t.Errorf("bottom edge %q does not end with the y and esc keys", got)
	}
}

// TestConfirmEdges checks the confirmation's edges at several widths: the
// label on the top edge, the keys on the bottom edge (the cancel key left
// out when they do not both fit), no key hint inside, and every line
// exactly the dialog's width.
func TestConfirmEdges(t *testing.T) {
	for _, tt := range []struct {
		maxWidth, want int
		cancel         bool
	}{
		{30, 30, false},
		{40, 40, true},
		{80, 40, true},
		{120, 40, true},
	} {
		v := NewConfirm("Delete container web?", "web is running.", "  web  running").View(tt.maxWidth)
		lines, w := dialogLines(t, v)
		if w != tt.want {
			t.Errorf("maxWidth %d: dialog is %d cells wide, want %d", tt.maxWidth, w, tt.want)
		}
		top, bottom := ansi.Strip(lines[0]), ansi.Strip(lines[len(lines)-1])
		if !strings.HasPrefix(top, "╭─ ⚠ confirm ─") || !strings.HasSuffix(top, "─╮") {
			t.Errorf("maxWidth %d: top edge %q, want the ⚠ confirm label", tt.maxWidth, top)
		}
		if strings.Trim(ansi.Strip(lines[1]), "│ ") != "Delete container web?" {
			t.Errorf("maxWidth %d: first content line %q, want the question", tt.maxWidth, ansi.Strip(lines[1]))
		}
		if !strings.HasPrefix(bottom, "╰─") || !strings.Contains(bottom, " y  confirm") {
			t.Errorf("maxWidth %d: bottom edge %q has no y confirm key", tt.maxWidth, bottom)
		}
		if got := strings.Contains(bottom, "esc  cancel"); got != tt.cancel {
			t.Errorf("maxWidth %d: bottom edge %q shows esc cancel: %v, want %v", tt.maxWidth, bottom, got, tt.cancel)
		}
		for i, l := range lines[1 : len(lines)-1] {
			if s := ansi.Strip(l); strings.Contains(s, "confirm") || strings.Contains(s, "cancel") {
				t.Errorf("maxWidth %d: content line %d %q shows a key hint", tt.maxWidth, i+1, s)
			}
		}
		// Title, blank, two body entries.
		if len(lines) != 6 {
			t.Errorf("maxWidth %d: %d lines, want 6:\n%s", tt.maxWidth, len(lines), ansi.Strip(v))
		}
	}

	// Every line keeps the same width down to the narrowest terminals.
	for w := -1; w <= 12; w++ {
		dialogLines(t, NewConfirm("Delete container web?", "web is running.", "  web  running").View(w))
	}

	// Without a body there is no blank line after the question.
	if lines, _ := dialogLines(t, NewConfirm("Delete?").View(80)); len(lines) != 3 {
		t.Errorf("confirmation without a body has %d lines, want 3", len(lines))
	}
}

func TestPromptEdges(t *testing.T) {
	p, _ := NewPrompt("Pull image (anonymous)", "e.g. redis:7")
	p.SetMaxWidth(80)
	lines, w := dialogLines(t, p.View(80))
	if len(lines) != 3 {
		t.Fatalf("prompt has %d lines, want 3:\n%s", len(lines), ansi.Strip(p.View(80)))
	}
	top, bottom := ansi.Strip(lines[0]), ansi.Strip(lines[2])
	if !strings.HasPrefix(top, "╭─ Pull image (anonymous) ─") || !strings.HasSuffix(top, "─╮") {
		t.Errorf("top edge %q, want the title", top)
	}
	if got := strings.Trim(ansi.Strip(lines[1]), "│ "); got != "> e.g. redis:7" {
		t.Errorf("content line %q, want only the input", got)
	}
	if !strings.HasPrefix(bottom, "╰─") || !strings.HasSuffix(bottom, " enter  apply   esc  cancel ─╯") {
		t.Errorf("bottom edge %q, want the enter apply and esc cancel keys", bottom)
	}
	if w != minDialogWidth {
		t.Errorf("prompt is %d cells wide, want %d", w, minDialogWidth)
	}

	// On a 30-column terminal the pull title (22 cells) still fits: the
	// edge leaves a title 30 - 7 cells.
	p.SetMaxWidth(30)
	lines, w = dialogLines(t, p.View(30))
	if top := ansi.Strip(lines[0]); w != 30 || !strings.HasPrefix(top, "╭─ Pull image (anonymous) ─") {
		t.Errorf("prompt on a 30-column terminal is %d cells wide with top edge %q", w, top)
	}

	// A title wider than the edge allows is cut with an ellipsis, and every
	// line stays exactly as wide as the terminal.
	p, _ = NewPrompt("Create volume with a rather long name", "")
	p.SetMaxWidth(30)
	lines, w = dialogLines(t, p.View(30))
	if w != 30 {
		t.Errorf("prompt on a 30-column terminal is %d cells wide, want 30", w)
	}
	top = ansi.Strip(lines[0])
	if want := "╭─ Create volume with a r… ──╮"; top != want {
		t.Errorf("top edge %q, want %q", top, want)
	}

	// The prompt is wide enough for its title on the edge, within bounds.
	for _, title := range []string{strings.Repeat("t", 34), strings.Repeat("t", 50), strings.Repeat("t", 70)} {
		p, _ := NewPrompt(title, "")
		lines, w := dialogLines(t, p.View(120))
		want := min(max(len(title)+7, minDialogWidth), maxDialogWidth)
		if w != want {
			t.Errorf("title of %d cells: prompt %d cells wide, want %d", len(title), w, want)
		}
		if top := ansi.Strip(lines[0]); len(title)+7 <= maxDialogWidth && !strings.Contains(top, " "+title+" ") {
			t.Errorf("title of %d cells cut on the edge %q", len(title), top)
		}
	}

	// Every line keeps the same width down to the narrowest terminals. The
	// dialog fits the terminal, except below dialogChrome+1 columns, where
	// it keeps one content cell and the compositor clips it.
	for mw := -1; mw <= 12; mw++ {
		p, _ := NewPrompt("Pull image (anonymous)", "e.g. redis:7")
		p.SetMaxWidth(mw)
		lines, w := dialogLines(t, p.View(mw))
		if len(lines) != 3 || w > max(mw, dialogChrome+1) {
			t.Errorf("maxWidth %d: prompt has %d lines, %d cells wide", mw, len(lines), w)
		}
	}
}

// A title is untrusted: on the top edge it is cleaned like the body, and a
// double-width placeholder leaves no NUL padding in the output.
func TestPromptTitleAndPlaceholderSafe(t *testing.T) {
	for _, w := range []int{12, 30, 80} {
		p, _ := NewPrompt("a\x1b]0;x\x07b\u202ec\x1b[2Jd", "日本語")
		p.SetMaxWidth(w)
		v := p.View(w)
		for _, bad := range []string{"\x1b]", "\x07", "\u202e", "\x1b[2J", "\x00"} {
			if strings.Contains(v, bad) {
				t.Errorf("width %d: output contains %q", w, bad)
			}
		}
		if _, dw := dialogLines(t, v); dw > w {
			t.Errorf("width %d: prompt is %d cells wide", w, dw)
		}
	}
}

// The input line is a field: every cell between the side paddings is on the
// keycap background, including the padding after a short text, apart from
// the focused cursor block; the sides and their padding are not.
func TestPromptFieldBackground(t *testing.T) {
	for _, dark := range []bool{true, false} {
		withStyles(t, NewStyles(dark))
		want := fieldBg(t)
		for _, typed := range []string{"", "web"} {
			p, _ := NewPrompt("Pull image (anonymous)", "e.g. redis:7")
			p.SetMaxWidth(80)
			for _, r := range typed {
				p, _, _ = p.Update(uitest.KeyPress(string(r)))
			}
			lines, w := dialogLines(t, p.View(80))
			cs := cells(t, lines[1])
			if len(cs) != w {
				t.Fatalf("dark=%v typed %q: %d cells, want %d", dark, typed, len(cs), w)
			}
			reversed := 0
			for i, c := range cs {
				inField := i >= 2 && i < w-2
				switch {
				case inField && c.reverse:
					reversed++
				case inField && c.bg != want:
					t.Errorf("dark=%v typed %q: field cell %d %q has background %q, want %q", dark, typed, i, c.r, c.bg, want)
				case !inField && c.bg != "":
					t.Errorf("dark=%v typed %q: chrome cell %d %q has background %q, want none", dark, typed, i, c.r, c.bg)
				}
			}
			if reversed != 1 {
				t.Errorf("dark=%v typed %q: %d cursor cells, want 1", dark, typed, reversed)
			}
		}
	}
}

func TestPromptPlaceholderCleaned(t *testing.T) {
	p, _ := NewPrompt("t", "a\x1b[31mb\u202ec")
	if v := p.View(80); strings.Contains(v, "\x1b[31m") || strings.Contains(v, "\u202e") {
		t.Errorf("placeholder rendered raw: %q", v)
	}
}

func TestTableWhitespaceFilterShowsEmptyText(t *testing.T) {
	const msg = "No containers."
	tb := newTestTable()
	tb.SetEmptyText(msg)
	press(t, &tb, "/")
	// While typing: Enter trims the filter, but the open input does not.
	typeText(&tb, " ")
	v := ansi.Strip(tb.View())
	if !strings.Contains(v, msg) || strings.Contains(v, "No rows match") {
		t.Errorf("a whitespace-only filter is not applied, want the empty-list message:\n%s", v)
	}
}

// Column sets for the SetColumns tests: four columns, and five where a new
// column takes the last one's place and NAME is no longer filtered.
var (
	fourCols = []Column{
		{Title: "NAME", Width: 8, Flex: true, Filter: true},
		{Title: "IMAGE", Width: 8, Flex: true, Filter: true},
		{Title: "STATUS", Width: 8},
		{Title: "PORTS", Width: 8, Flex: true},
	}
	fiveCols = []Column{
		{Title: "NAME", Width: 8, Flex: true},
		{Title: "IMAGE", Width: 8, Flex: true, Filter: true},
		{Title: "STATUS", Width: 8},
		{Title: "CPU", Width: 6},
		{Title: "MEM", Width: 10, Flex: true, Filter: true},
	}
)

func rowsFor(cols []Column, n int) []Row {
	rows := make([]Row, n)
	for i := range rows {
		cells := make([]string, len(cols))
		for c, col := range cols {
			cells[c] = fmt.Sprintf("%s-%d", strings.ToLower(col.Title), i)
		}
		rows[i] = Row{Key: fmt.Sprintf("k%d", i), Cells: cells}
	}
	return rows
}

func checkTableLines(t *testing.T, tb *Table, width, height int) {
	t.Helper()
	lines := strings.Split(tb.View(), "\n")
	if len(lines) != height {
		t.Fatalf("view has %d lines, want %d", len(lines), height)
	}
	for i, l := range lines {
		if w := ansi.StringWidth(l); w != width {
			t.Errorf("line %d is %d cells wide, want %d: %q", i, w, width, ansi.Strip(l))
		}
	}
}

func TestTableSetColumns(t *testing.T) {
	for _, tc := range []struct {
		name     string
		from, to []Column
	}{
		{"4 to 5", fourCols, fiveCols},
		{"5 to 4", fiveCols, fourCols},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const width, height = 70, 6
			tb := NewTable(tc.from)
			tb.SetSize(width, height)
			tb.SetRows(rowsFor(tc.from, 20))
			press(t, &tb, "G", "k", "k") // k17, scrolled down
			wantOffset := tb.offset
			if wantOffset == 0 {
				t.Fatal("test setup: table did not scroll")
			}

			tb.SetColumns(tc.to)
			// Between SetColumns and SetRows: the new header over an empty
			// body, no panic, and no stale row data.
			v := ansi.Strip(tb.View())
			if !strings.Contains(v, tc.to[3].Title) {
				t.Errorf("header before SetRows lacks %s:\n%s", tc.to[3].Title, v)
			}
			checkTableLines(t, &tb, width, height)
			if _, ok := tb.Selected(); ok || tb.Len() != 0 {
				t.Errorf("rows of the old columns still listed: len=%d", tb.Len())
			}
			_, _, total, _ := tb.Position()
			if total != 0 {
				t.Errorf("Position total %d before SetRows, want 0", total)
			}

			tb.SetRows(rowsFor(tc.to, 20))
			if got := selectedKey(&tb); got != "k17" {
				t.Errorf("selected %q after SetRows, want k17", got)
			}
			if tb.offset != wantOffset {
				t.Errorf("offset %d after SetRows, want %d", tb.offset, wantOffset)
			}
			header := ansi.Strip(strings.Split(tb.View(), "\n")[0])
			for _, c := range tc.to {
				if !strings.Contains(header, c.Title) {
					t.Errorf("header %q lacks %s", header, c.Title)
				}
			}
			for _, c := range tc.from {
				if !slices.ContainsFunc(tc.to, func(n Column) bool { return n.Title == c.Title }) &&
					strings.Contains(header, c.Title) {
					t.Errorf("header %q still shows the old column %s", header, c.Title)
				}
			}
			checkTableLines(t, &tb, width, height)
		})
	}
}

func TestTableSetColumnsKeepsFilter(t *testing.T) {
	tb := NewTable(fourCols)
	tb.SetSize(80, 10)
	tb.SetRows([]Row{
		{Key: "a", Cells: []string{"web", "nginx", "up", "80/tcp"}},
		{Key: "b", Cells: []string{"db", "postgres", "up", ""}},
		{Key: "c", Cells: []string{"cache", "redis", "up", ""}},
	})
	press(t, &tb, "/")
	typeText(&tb, "web")
	press(t, &tb, "enter")
	if tb.Len() != 1 {
		t.Fatalf("test setup: filter web lists %d rows, want 1", tb.Len())
	}

	tb.SetColumns(fiveCols)
	if tb.Filter() != "web" {
		t.Errorf("filter %q after SetColumns, want web", tb.Filter())
	}
	// NAME is not a filter column of the new set, but MEM is.
	tb.SetRows([]Row{
		{Key: "a", Cells: []string{"web", "nginx", "up", "1.0%", "1MiB"}},
		{Key: "b", Cells: []string{"db", "postgres", "up", "1.0%", "web-mem"}},
		{Key: "c", Cells: []string{"cache", "redis", "up", "1.0%", "1MiB"}},
	})
	if got := selectedKey(&tb); tb.Len() != 1 || got != "b" {
		t.Errorf("filter web on the new columns lists %d rows, selected %q; want only b (MEM matches, NAME no longer searched)", tb.Len(), got)
	}
	_, _, _, filtered := tb.Position()
	if !filtered {
		t.Error("filter no longer reported as applied")
	}
	checkTableLines(t, &tb, 80, 10)
}

func TestTableSetColumnsKeepsFilterFiveToFour(t *testing.T) {
	tb := NewTable(fiveCols)
	tb.SetSize(80, 10)
	tb.SetRows([]Row{
		{Key: "a", Cells: []string{"web", "nginx", "up", "1.0%", "1MiB"}},
		{Key: "b", Cells: []string{"db", "postgres", "up", "1.0%", "2MiB"}},
	})
	press(t, &tb, "/")
	typeText(&tb, "web")
	press(t, &tb, "enter")
	if tb.Len() != 0 {
		t.Fatalf("test setup: NAME is not filtered in the 5-column set, but web lists %d rows", tb.Len())
	}
	tb.SetColumns(fourCols)
	tb.SetRows([]Row{
		{Key: "a", Cells: []string{"web", "nginx", "up", ""}},
		{Key: "b", Cells: []string{"db", "postgres", "up", ""}},
	})
	if got := selectedKey(&tb); tb.Filter() != "web" || tb.Len() != 1 || got != "a" {
		t.Errorf("filter %q lists %d rows, selected %q; want web, only a (NAME searched again)", tb.Filter(), tb.Len(), got)
	}
	checkTableLines(t, &tb, 80, 10)
}

func TestTableSetColumnsWhileFiltering(t *testing.T) {
	tb := NewTable(fourCols)
	tb.SetSize(60, 8)
	tb.SetRows(rowsFor(fourCols, 5))
	press(t, &tb, "/")
	typeText(&tb, "image")
	tb.SetColumns(fiveCols)
	checkTableLines(t, &tb, 60, 8)
	typeText(&tb, "-3") // edits the filter with no rows set
	tb.SetRows(rowsFor(fiveCols, 5))
	if !tb.InputFocused() || tb.Filter() != "image-3" {
		t.Errorf("filter input focused=%v filter=%q, want focused with image-3", tb.InputFocused(), tb.Filter())
	}
	if got := selectedKey(&tb); tb.Len() != 1 || got != "k3" {
		t.Errorf("lists %d rows, selected %q; want only k3", tb.Len(), got)
	}
	checkTableLines(t, &tb, 60, 8)
}

func TestTableSetColumnsTwiceBeforeSetRows(t *testing.T) {
	tb := NewTable(fourCols)
	tb.SetSize(60, 8)
	tb.SetRows(rowsFor(fourCols, 5))
	press(t, &tb, "j", "j") // k2
	tb.SetColumns(fiveCols)
	tb.SetColumns(fourCols)
	tb.SetRows(rowsFor(fourCols, 5))
	if got := selectedKey(&tb); got != "k2" {
		t.Errorf("selected %q, want k2", got)
	}
	// The kept key is used once: a later refresh without it falls back as
	// usual instead of reviving it.
	tb.SetRows(rowsFor(fourCols, 2))
	tb.SetRows(rowsFor(fourCols, 5))
	if got := selectedKey(&tb); got != "k1" {
		t.Errorf("selected %q after the key left and came back, want k1", got)
	}
}

func TestTableSetColumnsSelectedKeyGone(t *testing.T) {
	tb := NewTable(fourCols)
	tb.SetSize(60, 8)
	tb.SetRows(rowsFor(fourCols, 5))
	press(t, &tb, "G") // k4
	tb.SetColumns(fiveCols)
	tb.SetRows(rowsFor(fiveCols, 3))
	if got := selectedKey(&tb); got != "k2" {
		t.Errorf("selected %q, want the nearest row k2", got)
	}
}

func TestTableColumnsCopiesTheSlice(t *testing.T) {
	for name, set := range map[string]func(cols []Column) Table{
		"NewTable": func(cols []Column) Table { return NewTable(cols) },
		"SetColumns": func(cols []Column) Table {
			tb := NewTable(fourCols)
			tb.SetColumns(cols)
			return tb
		},
	} {
		t.Run(name, func(t *testing.T) {
			cols := slices.Clone(fourCols)
			tb := set(cols)
			cols[0].Title = "CHANGED"
			tb.SetSize(60, 4)
			tb.SetRows(rowsFor(fourCols, 1))
			if v := ansi.Strip(tb.View()); strings.Contains(v, "CHANGED") {
				t.Errorf("table shares the caller's column slice:\n%s", v)
			}
		})
	}
}

// Anything that clamps the cursor or the offset while SetColumns has left
// the table without rows must not lose the selection or the scroll offset.
func TestTableSetColumnsStateSurvivesEventsBeforeSetRows(t *testing.T) {
	for name, between := range map[string]func(t *testing.T, tb *Table){
		"nothing": func(*testing.T, *Table) {},
		"resize":  func(_ *testing.T, tb *Table) { tb.SetSize(70, 6) },
		"tiny sizes": func(t *testing.T, tb *Table) {
			for _, sz := range [][2]int{{0, 0}, {1, 1}, {5, 2}} {
				tb.SetSize(sz[0], sz[1])
				_ = tb.View()
				checkTableLines(t, tb, sz[0], max(sz[1], 1)) // a 0x0 view is ""
			}
			tb.SetSize(70, 6)
		},
		"keys": func(t *testing.T, tb *Table) { press(t, tb, "j", "G", "g") },
		"filter edited and cleared": func(t *testing.T, tb *Table) {
			press(t, tb, "/")
			typeText(tb, "x")
			press(t, tb, "backspace", "enter")
		},
	} {
		t.Run(name, func(t *testing.T) {
			for _, gone := range []bool{false, true} {
				tb := NewTable(fourCols)
				tb.SetSize(70, 6)
				tb.SetRows(rowsFor(fourCols, 20))
				press(t, &tb, "G", "k", "k") // k17, scrolled down
				wantOffset := tb.offset

				tb.SetColumns(fiveCols)
				between(t, &tb)
				rows := rowsFor(fiveCols, 20)
				if gone {
					rows = slices.Delete(rows, 17, 18)
				}
				tb.SetRows(rows)
				switch got := selectedKey(&tb); {
				case !gone && got != "k17":
					t.Errorf("selected %q, want k17", got)
				case gone && got != "k18":
					t.Errorf("k17 gone: selected %q, want the row now at its position (k18)", got)
				}
				if !gone && tb.offset != wantOffset {
					t.Errorf("offset %d, want %d", tb.offset, wantOffset)
				}
				checkTableLines(t, &tb, 70, 6)
			}
		})
	}
}

// cellRangeOf returns the line renderLine builds for cells and the byte
// range of column c's cell in it, clamped to the line.
func cellRangeOf(tb *Table, cells []string, c int) (line string, start, end int) {
	line, ranges := tb.renderLine(cells, tb.widths())
	return line, ranges[c].start, min(ranges[c].end, len(line))
}

func TestTableCellTones(t *testing.T) {
	rows := []Row{
		{Key: "a", Cells: []string{"alpha", "img", "up"}, Tone: ToneGood, CellTones: []Tone{ToneDefault, ToneBad}},
		{Key: "b", Cells: []string{"bravo", "img", "up"}, CellTones: []Tone{ToneDefault, ToneDefault, ToneWarn}},
		{Key: "c", Cells: []string{"charlie", "img", "up"}, Tone: ToneDim, CellTones: []Tone{Tone(99), ToneDefault}},
		{Key: "d", Cells: []string{"delta", "img", "up"}, Tone: ToneGood, CellTones: []Tone{ToneBad, ToneBad, ToneBad, ToneWarn}},
		{Key: "e", Cells: []string{"echo", "img", "up"}, Tone: ToneWarn, CellTones: []Tone{ToneBad}},
	}
	tb := newTestTable(rows...)
	press(t, &tb, "G") // select e, so a to d are unselected
	lines := strings.Split(tb.View(), "\n")
	// render is st.Render, except that empty text renders as nothing, as
	// RenderSpans leaves it.
	render := func(st lipgloss.Style, s string) string {
		if s == "" {
			return ""
		}
		return st.Render(s)
	}

	line, s, e := cellRangeOf(&tb, rows[0].Cells, 1)
	want := map[string]string{
		// Only the IMAGE cell is in the error color; the rest of the row,
		// gaps included, keeps the row's color.
		"a": "  " + render(Styles.RowGood, line[:s]) + render(Styles.RowBad, line[s:e]) + render(Styles.RowGood, line[e:]),
	}
	line, s, e = cellRangeOf(&tb, rows[1].Cells, 2)
	// An untoned row: only the toned cell is styled.
	want["b"] = "  " + line[:s] + render(Styles.RowWarn, line[s:e]) + line[e:]
	line, _, _ = cellRangeOf(&tb, rows[2].Cells, 0)
	// Unknown and default cell tones fall back to the row's tone.
	want["c"] = "  " + Styles.RowDim.Render(line)
	line, _, e = cellRangeOf(&tb, rows[3].Cells, 2)
	// Every cell in its own tone, the gaps between them in the row's tone;
	// entries past the last column are ignored.
	_, s0, e0 := cellRangeOf(&tb, rows[3].Cells, 0)
	_, s1, e1 := cellRangeOf(&tb, rows[3].Cells, 1)
	_, s2, _ := cellRangeOf(&tb, rows[3].Cells, 2)
	want["d"] = "  " + render(Styles.RowBad, line[s0:e0]) + render(Styles.RowGood, line[e0:s1]) +
		render(Styles.RowBad, line[s1:e1]) + render(Styles.RowGood, line[e1:s2]) + render(Styles.RowBad, line[s2:e]) +
		render(Styles.RowGood, line[e:])

	for i, r := range rows[:4] {
		got := lines[i+1]
		if got != want[r.Key] {
			t.Errorf("row %q rendered %q, want %q", r.Key, got, want[r.Key])
		}
		plain, _ := tb.renderLine(r.Cells, tb.widths())
		if s := ansi.Strip(got); s != "  "+plain {
			t.Errorf("row %q stripped %q, want the plain line %q", r.Key, s, "  "+plain)
		}
	}
	// The styles must differ, or the comparisons above prove nothing.
	if Styles.RowBad.Render("x") == Styles.RowGood.Render("x") || Styles.RowBad.Render("x") == "x" {
		t.Fatal("RowBad does not stand out")
	}

	// The selected row is the plain selection of the untoned line: neither
	// its row tone nor its cell tones are drawn.
	plain, _ := tb.renderLine(rows[4].Cells, tb.widths())
	wantSel := Styles.SelectionMarker.Render(selectionMarker) + Styles.TableSelected.Render(" "+plain)
	if got := lines[5]; got != wantSel {
		t.Errorf("selected row rendered %q, want %q", got, wantSel)
	}
	open, _, _ := strings.Cut(Styles.RowBad.Render("x"), "x")
	if strings.Contains(lines[5], open) {
		t.Error("selected row carries a cell tone")
	}
	// Moving the selection away shows the cell tone again.
	press(t, &tb, "k")
	_, s, e = cellRangeOf(&tb, rows[4].Cells, 0)
	if got := strings.Split(tb.View(), "\n")[5]; !strings.Contains(got, Styles.RowBad.Render(plain[s:e])) {
		t.Errorf("unselected row e %q does not show its bad cell", got)
	}
	for i, l := range lines {
		if w := ansi.StringWidth(l); w != 60 {
			t.Errorf("line %d is %d cells wide, want 60", i, w)
		}
	}
}

// A line cut by the table width keeps every cell's bytes and closes every
// style it opens, whichever cell the cut falls in.
func TestTableCellTonesTruncated(t *testing.T) {
	cells := []string{"alpha", "a-very-long-image-name-é中-that-is-cut", "running"}
	for width := 1; width <= 60; width++ {
		for _, tones := range [][]Tone{
			{ToneDefault, ToneBad},
			{ToneDefault, ToneDefault, ToneBad},
			{ToneBad, ToneWarn, ToneBad},
		} {
			tb := NewTable([]Column{
				{Title: "NAME", Width: 10},
				{Title: "IMAGE", Width: 12},
				{Title: "STATUS", Width: 8},
			})
			tb.SetSize(width, 3)
			tb.SetRows([]Row{
				{Key: "sel", Cells: []string{"x"}},
				{Key: "a", Cells: cells, Tone: ToneGood, CellTones: tones},
			})
			lines := strings.Split(tb.View(), "\n")
			got := lines[2]
			plain, _ := tb.renderLine(cells, tb.widths())
			wantPlain := Fit(strings.Repeat(" ", gutterWidth)+plain, width)
			if width < gutterWidth {
				wantPlain = strings.Repeat(" ", width)
			}
			if s := ansi.Strip(got); s != wantPlain {
				t.Errorf("width %d tones %v: stripped %q, want %q", width, tones, s, wantPlain)
			}
			if w := ansi.StringWidth(got); w != width {
				t.Errorf("width %d tones %v: line is %d cells wide", width, tones, w)
			}
			// Every style opened is closed: the line ends unstyled.
			if strings.Contains(got, "\x1b[") && !strings.HasSuffix(strings.TrimRight(got, " "), "\x1b[m") {
				t.Errorf("width %d tones %v: line %q does not end with a reset", width, tones, got)
			}
			if n := strings.Count(got, "\x1b[m"); n != strings.Count(got, "\x1b[")-n {
				t.Errorf("width %d tones %v: %q opens and closes unevenly", width, tones, got)
			}
			if width < gutterWidth {
				continue
			}
			// Each bad cell still visible after the cut is drawn in the error
			// color, cut and ellipsis included; a fully cut one leaves no
			// trace of it.
			_, ranges := tb.renderLine(cells, tb.widths())
			badOpen, _, _ := strings.Cut(Styles.RowBad.Render("x"), "x")
			anyBad := false
			for c, tn := range tones {
				// RenderSpans moves an offset inside a character (here the
				// ellipsis) to that character's end.
				start, end := runeBoundary(plain, ranges[c].start), runeBoundary(plain, ranges[c].end)
				if tn != ToneBad || start >= end {
					continue
				}
				anyBad = true
				part := plain[start:end]
				if !strings.Contains(got, Styles.RowBad.Render(part)) {
					t.Errorf("width %d tones %v: bad cell %d %q not in the error color in %q", width, tones, c, part, got)
				}
			}
			if !anyBad && strings.Contains(got, badOpen) {
				t.Errorf("width %d tones %v: fully cut bad cells still color %q", width, tones, got)
			}
		}
	}
	// A cut inside a bad cell draws the ellipsis in that cell's color.
	tb := NewTable([]Column{{Title: "NAME", Width: 10}, {Title: "IMAGE", Width: 12}})
	tb.SetSize(2+10+2+6, 3) // the IMAGE cell is cut to 6 cells
	tb.SetRows([]Row{
		{Key: "sel", Cells: []string{"x"}},
		{Key: "a", Cells: []string{"alpha", "postgres-database"}, Tone: ToneGood, CellTones: []Tone{0, ToneBad}},
	})
	got := strings.Split(tb.View(), "\n")[2]
	if !strings.HasSuffix(got, Styles.RowBad.Render("postg…")) {
		t.Errorf("cut bad cell %q does not end with its text and ellipsis in the error color", got)
	}
}

func TestRowSpans(t *testing.T) {
	ranges := []cellRange{{start: 0, end: 3}, {start: 5, end: 8, text: 5}, {start: 10, end: 14, text: 10}}
	var tb Table // no columns: no cell is muted
	for _, tc := range []struct {
		name    string
		r       Row
		lineLen int
		want    []Span
	}{
		{"no tones", Row{}, 14, []Span{{0, 14, KindNone}}},
		{"row tone only", Row{Tone: ToneGood}, 14, []Span{{0, 14, KindStateGood}}},
		{"one cell", Row{Tone: ToneGood, CellTones: []Tone{0, ToneBad}}, 14,
			[]Span{{0, 5, KindStateGood}, {5, 8, KindStateBad}, {8, 14, KindStateGood}}},
		{"last cell, padded line", Row{CellTones: []Tone{0, 0, ToneWarn}}, 20,
			[]Span{{0, 10, KindNone}, {10, 14, KindStateWarn}, {14, 20, KindNone}}},
		{"cut inside a cell", Row{Tone: ToneDim, CellTones: []Tone{0, ToneBad}}, 6,
			[]Span{{0, 5, KindStateDim}, {5, 6, KindStateBad}}},
		{"cut before a toned cell", Row{Tone: ToneDim, CellTones: []Tone{0, 0, ToneBad}}, 7,
			[]Span{{0, 7, KindStateDim}}},
		{"empty line", Row{Tone: ToneGood, CellTones: []Tone{ToneBad}}, 0, []Span{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			line := strings.Repeat("x", tc.lineLen)
			if got := tb.rowSpans(tc.r, line, ranges, nil); !slices.Equal(got, tc.want) {
				t.Errorf("rowSpans = %v, want %v", got, tc.want)
			}
		})
	}
}

// newMutedTable returns a table of fixed columns NAME (6), PORTS (8,
// Muted), MEM (15, MuteUnits) and SIZE (7, right-aligned, MuteUnits), 42
// cells wide less the gutter, so the cells start at bytes 0, 8, 18 and 35
// of an ASCII line.
func newMutedTable(rows ...Row) Table {
	tb := NewTable([]Column{
		{Title: "NAME", Width: 6, Filter: true},
		{Title: "PORTS", Width: 8, Muted: true, Filter: true},
		{Title: "MEM", Width: 15, MuteUnits: true},
		{Title: "SIZE", Width: 7, Align: AlignRight, MuteUnits: true},
	})
	tb.SetSize(gutterWidth+42, 10)
	tb.SetRows(rows)
	return tb
}

func TestRowSpansMuted(t *testing.T) {
	const (
		good = KindStateGood
		dim  = KindStateDim
		bad  = KindStateBad
	)
	for _, tc := range []struct {
		name string
		r    Row
		want []Span
	}{
		{
			// PORTS muted whole; in MEM 512.3 and 2 stay in the row's color
			// while "MiB / " and "GiB" are muted; SIZE's leading padding and
			// 187 keep the row's color and MB is muted.
			"running row", Row{Cells: []string{"web", "80/tcp", "512.3MiB / 2GiB", "187MB"}, Tone: ToneGood},
			[]Span{{0, 8, good}, {8, 16, dim}, {16, 23, good}, {23, 29, dim}, {29, 30, good}, {30, 33, dim}, {33, 40, good}, {40, 42, dim}},
		},
		{
			"default row", Row{Cells: []string{"web", "80/tcp", "1.5GiB", "9B"}},
			[]Span{{0, 8, KindNone}, {8, 16, dim}, {16, 21, KindNone}, {21, 33, dim}, {33, 41, KindNone}, {41, 42, dim}},
		},
		{
			"placeholders keep the row's color", Row{Cells: []string{"old", "", "-", "-"}, Tone: ToneGood},
			[]Span{{0, 8, good}, {8, 16, dim}, {16, 42, good}},
		},
		{
			"a cell tone wins over MuteUnits", Row{Cells: []string{"db", "", "950MiB / 1GiB", "187MB"}, Tone: ToneGood, CellTones: []Tone{0, 0, ToneBad}},
			[]Span{{0, 8, good}, {8, 16, dim}, {16, 18, good}, {18, 33, bad}, {33, 40, good}, {40, 42, dim}},
		},
		{
			"a cell tone wins over Muted", Row{Cells: []string{"db", "80/tcp", "-", "-"}, Tone: ToneGood, CellTones: []Tone{0, ToneWarn}},
			[]Span{{0, 8, good}, {8, 16, KindStateWarn}, {16, 42, good}},
		},
		{
			"a dimmed row is one span", Row{Cells: []string{"old", "80/tcp", "512.3MiB / 2GiB", "187MB"}, Tone: ToneDim},
			[]Span{{0, 42, dim}},
		},
		{
			// One cell over the column: Fit keeps 14 bytes and adds the
			// 3-byte ellipsis, which is muted whole with the G before it.
			"truncated MuteUnits cell", Row{Cells: []string{"web", "", "512.3MiB / 12GiB", "187MB"}, Tone: ToneGood},
			[]Span{{0, 8, good}, {8, 16, dim}, {16, 23, good}, {23, 29, dim}, {29, 31, good}, {31, 35, dim}, {35, 42, good}, {42, 44, dim}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tb := newMutedTable()
			line, ranges := tb.renderLine(tc.r.Cells, tb.widths())
			got := tb.rowSpans(tc.r, line, ranges, nil)
			if !slices.Equal(got, tc.want) {
				t.Errorf("rowSpans = %v, want %v (line %q)", got, tc.want, line)
			}
		})
	}
}

// Whatever the width the line is cut to, the spans cover the whole line, in
// order and without gaps, and never start or end inside a character.
func TestRowSpansMutedCoverCutLines(t *testing.T) {
	r := Row{Cells: []string{"wéb", "80/tcp→443", "512.3MiB / 12GiB", "187MB"}, Tone: ToneGood, CellTones: []Tone{0, 0, 0, ToneDefault}}
	for width := 0; width <= gutterWidth+50; width++ {
		tb := newMutedTable()
		tb.SetSize(width, 10)
		line, ranges := tb.renderLine(r.Cells, tb.widths())
		spans := tb.rowSpans(r, line, ranges, nil)
		pos := 0
		for _, sp := range spans {
			if sp.Start != pos || sp.End <= sp.Start {
				t.Fatalf("width %d: spans %v do not tile line %q", width, spans, line)
			}
			if !utf8.RuneStart(line[sp.Start]) || (sp.End < len(line) && !utf8.RuneStart(line[sp.End])) {
				t.Errorf("width %d: span %v splits a character of %q", width, sp, line)
			}
			pos = sp.End
		}
		if pos != len(line) {
			t.Errorf("width %d: spans %v end at %d, line %q is %d bytes", width, spans, pos, line, len(line))
		}
	}
}

// In a MuteUnits meter column, whatever the width, the spans tile the line
// without splitting a character, and nothing after a row's own value (the
// padding, the gap and the bar) is ever muted. Rows without a meter, and
// rows with fewer cells than columns, are scanned like any other cell.
func TestRowSpansMuteUnitsMeterCoverCutLines(t *testing.T) {
	rows := []Row{
		{Key: "a", Cells: []string{"web", "512.3MiB / 2GiB"}, Tone: ToneGood, Meter: 0.25, HasMeter: true},
		{Key: "b", Cells: []string{"db", "1B / 1GiB"}, Tone: ToneGood, Meter: 1, HasMeter: true},
		{Key: "c", Cells: []string{"old", "-"}, Tone: ToneGood, Meter: 0.5, HasMeter: true},
		{Key: "d", Cells: []string{"api", "8MiB / 1GiB"}, Tone: ToneGood}, // no meter
		{Key: "e", Cells: []string{"short"}, Tone: ToneGood, HasMeter: true},
	}
	for _, align := range []Align{AlignLeft, AlignRight} {
		barsSeen := false
		for width := 0; width <= 70; width++ {
			tb := NewTable([]Column{
				{Title: "NAME", Width: 6},
				{Title: "MEM", Width: 19, Flex: true, Meter: true, MuteUnits: true, Align: align},
			})
			tb.SetSize(width, 10)
			tb.SetRows(rows)
			ws := tb.widths()
			bars := tb.meterWidths(ws)
			for _, r := range rows {
				line, ranges := tb.renderLine(tb.meterCells(r, bars), ws)
				spans := tb.rowSpans(r, line, ranges, bars)
				pos := 0
				for _, sp := range spans {
					if sp.Start != pos || sp.End <= sp.Start {
						t.Fatalf("align %d width %d row %s: spans %v do not tile line %q", align, width, r.Key, spans, line)
					}
					if !utf8.RuneStart(line[sp.Start]) || (sp.End < len(line) && !utf8.RuneStart(line[sp.End])) {
						t.Errorf("align %d width %d row %s: span %v splits a character of %q", align, width, r.Key, sp, line)
					}
					pos = sp.End
				}
				if pos != len(line) {
					t.Errorf("align %d width %d row %s: spans %v end at %d of %d bytes", align, width, r.Key, spans, pos, len(line))
				}
				if bars == nil || bars[1] == 0 || !r.HasMeter || len(r.Cells) < 2 {
					continue
				}
				barsSeen = true
				valueEnd := ranges[1].text + len(Clean(r.Cells[1]))
				for _, sp := range spans {
					if sp.Kind == KindStateDim && sp.End > valueEnd {
						t.Errorf("align %d width %d row %s: muted span %v runs past the value (ends at %d) in %q", align, width, r.Key, sp, valueEnd, line)
					}
				}
				if !strings.Contains(line[valueEnd:], Bar(r.Meter, bars[1])) {
					t.Errorf("align %d width %d row %s: no bar after the value in %q", align, width, r.Key, line)
				}
			}
		}
		if !barsSeen {
			t.Errorf("align %d: no width drew a bar, so the bar checks prove nothing", align)
		}
	}
}

func TestRenderLineTextOffset(t *testing.T) {
	tb := newMutedTable()
	line, ranges := tb.renderLine([]string{"web", "80/tcp", "1GiB", "187MB"}, tb.widths())
	for c, want := range []int{0, 8, 18, 35 + 2} { // SIZE: 7 - len("187MB") = 2 cells of padding
		if rg := ranges[c]; rg.text != want {
			t.Errorf("cell %d: text at %d, want %d (range %+v, line %q)", c, rg.text, want, rg, line)
		}
	}
	if got := line[ranges[3].text:ranges[3].end]; got != "187MB" {
		t.Errorf("right-aligned cell text = %q, want %q", got, "187MB")
	}
	// A right-aligned cell wider than its column is cut, not padded.
	_, ranges = tb.renderLine([]string{"", "", "", "123456789MB"}, tb.widths())
	if rg := ranges[3]; rg.text != rg.start {
		t.Errorf("cut right-aligned cell: text at %d, want its start %d", rg.text, rg.start)
	}
}

// A MuteUnits meter column mutes the units of its row's own value only: the
// padding to the widest value, the gap and the bar keep the row's color.
func TestTableMuteUnitsMeterBar(t *testing.T) {
	tb := NewTable([]Column{
		{Title: "NAME", Width: 6, Filter: true},
		{Title: "MEM", Width: 19, Flex: true, Filter: true, Meter: true, MuteUnits: true},
	})
	tb.SetSize(60, 10)
	web := meterRow("web", "512.3MiB / 2GiB", 0.25) // 15 cells, the widest
	web.Tone = ToneGood
	short := meterRow("db", "1B / 1GiB", 0.5) // shorter than the widest value
	short.Tone = ToneGood
	tb.SetRows([]Row{meterRow("sel", "8.1MiB / 1GiB", 1), web, short})
	lines := strings.Split(tb.View(), "\n")

	bar := Bar(0.25, 10)
	cell := Fit("512.3MiB / 2GiB"+"  "+bar, 50)
	want := "  " + Styles.RowGood.Render("web     512.3") + Styles.RowDim.Render("MiB / ") +
		Styles.RowGood.Render("2") + Styles.RowDim.Render("GiB") +
		Styles.RowGood.Render(cell[len("512.3MiB / 2GiB"):])
	if lines[2] != want {
		t.Errorf("meter row rendered\n%q, want\n%q", lines[2], want)
	}
	if !strings.Contains(lines[2], bar) {
		t.Fatalf("meter row %q has no bar", lines[2])
	}
	// The padding up to the widest value is not part of the value, so it
	// keeps the row's color with the gap and the bar.
	cell = Fit(Fit("1B / 1GiB", 15)+"  "+Bar(0.5, 10), 50)
	want = "  " + Styles.RowGood.Render("db      1") + Styles.RowDim.Render("B / ") +
		Styles.RowGood.Render("1") + Styles.RowDim.Render("GiB") +
		Styles.RowGood.Render(cell[len("1B / 1GiB"):])
	if lines[3] != want {
		t.Errorf("short meter row rendered\n%q, want\n%q", lines[3], want)
	}
}

// A Muted cell is muted whole on an unselected row, a truncation ellipsis
// included, and the selected row shows the selection style alone.
func TestTableMutedCellView(t *testing.T) {
	tb := NewTable([]Column{
		{Title: "NAME", Width: 6, Filter: true},
		{Title: "MOUNTPOINT", Width: 10, Muted: true},
		{Title: "MEM", Width: 8, MuteUnits: true},
	})
	tb.SetSize(gutterWidth+6+2+10+2+8, 10)
	rows := []Row{
		{Key: "sel", Cells: []string{"sel", "/var/lib/docker/volumes/sel", "1.5GiB"}, Tone: ToneGood},
		{Key: "data", Cells: []string{"data", "/var/lib/docker/volumes/data", "2GiB"}, Tone: ToneGood},
	}
	tb.SetRows(rows)
	lines := strings.Split(tb.View(), "\n")

	want := "  " + Styles.RowGood.Render("data    ") + Styles.RowDim.Render("/var/lib/…") +
		Styles.RowGood.Render("  2") + Styles.RowDim.Render("GiB    ")
	if lines[2] != want {
		t.Errorf("muted row rendered\n%q, want\n%q", lines[2], want)
	}
	plain, _ := tb.renderLine(rows[0].Cells, tb.widths())
	if want := Styles.SelectionMarker.Render(selectionMarker) + Styles.TableSelected.Render(" "+plain); lines[1] != want {
		t.Errorf("selected row rendered\n%q, want\n%q", lines[1], want)
	}
	dimOpen, _, _ := strings.Cut(Styles.RowDim.Render("x"), "x")
	if dimOpen == "" || strings.Contains(lines[1], dimOpen) {
		t.Errorf("selected row %q carries the muted color (open %q)", lines[1], dimOpen)
	}
}

// Muted and MuteUnits only add styling: stripped of it, every view is the
// one the same table draws without them, and the filter lists the same rows.
func TestTableMutingKeepsTextUnchanged(t *testing.T) {
	cols := func(mute bool) []Column {
		return []Column{
			{Title: "NAME", Width: 6, Filter: true},
			{Title: "PORTS", Width: 8, Flex: true, Filter: true, Muted: mute},
			{Title: "CPU", Width: 6, Align: AlignRight, MuteUnits: mute},
			{Title: "MEM", Width: 15, Flex: true, Filter: true, Meter: true, MuteUnits: mute},
		}
	}
	rows := []Row{
		{Key: "web", Cells: []string{"web", "0.0.0.0:8080->80/tcp", "12.5%", "512.3MiB / 2GiB"}, Tone: ToneGood, Meter: 0.25, HasMeter: true},
		{Key: "db", Cells: []string{"db", "5432/tcp", "95.0%", "1.9GiB / 2GiB"}, Tone: ToneGood, CellTones: []Tone{0, 0, ToneBad, ToneBad}, Meter: 0.95, HasMeter: true},
		{Key: "old", Cells: []string{"old", "", "-", "-"}, Tone: ToneDim},
		{Key: "wide", Cells: []string{"wïde-名前", "80/tcp→443/tcp, 9000/udp", "1234.5%", "999.9MiB / 12GiB"}, Tone: ToneWarn},
	}
	styled := false // whether muting changed the styling of any view
	for _, filter := range []string{"", "tcp", "gib", "名"} {
		for width := 0; width <= 90; width += 3 {
			var views, raw [2]string
			var listed [2][]string
			for i, mute := range []bool{false, true} {
				tb := NewTable(cols(mute))
				tb.SetSize(width, 8)
				tb.SetRows(rows)
				press(t, &tb, "j") // select db, so web is drawn with its spans
				if filter != "" {
					press(t, &tb, "/")
					typeText(&tb, filter)
					press(t, &tb, "enter")
				}
				raw[i] = tb.View()
				views[i] = ansi.Strip(raw[i])
				for _, r := range tb.visible {
					listed[i] = append(listed[i], r.Key)
				}
			}
			if views[0] != views[1] {
				t.Errorf("filter %q width %d: muted view\n%s\ndiffers from\n%s", filter, width, views[1], views[0])
			}
			if !slices.Equal(listed[0], listed[1]) {
				t.Errorf("filter %q width %d: muted table lists %v, want %v", filter, width, listed[1], listed[0])
			}
			styled = styled || raw[0] != raw[1]
			// Every style the muted spans open is closed, on every line.
			for _, l := range strings.Split(raw[1], "\n") {
				if n := strings.Count(l, "\x1b[m"); n != strings.Count(l, "\x1b[")-n {
					t.Errorf("filter %q width %d: %q opens and closes unevenly", filter, width, l)
				}
				if strings.Contains(l, "\x1b[") && !strings.HasSuffix(strings.TrimRight(l, " "), "\x1b[m") {
					t.Errorf("filter %q width %d: line %q does not end with a reset", filter, width, l)
				}
			}
		}
	}
	if !styled {
		t.Error("muted columns never changed the styling, so the comparison proves nothing")
	}
}

// newMeterTable returns a table with a NAME column and a flex MEM meter
// column of minimum width 19, whose rendered width is width-10 (the gutter,
// NAME and the gap take the rest), with the first row selected.
func newMeterTable(width int, rows ...Row) Table {
	tb := NewTable([]Column{
		{Title: "NAME", Width: 6, Filter: true},
		{Title: "MEM", Width: 19, Flex: true, Filter: true, Meter: true},
	})
	tb.SetSize(width, 10)
	tb.SetRows(rows)
	return tb
}

func meterRow(key, mem string, level float64) Row {
	return Row{Key: key, Cells: []string{key, mem}, Meter: level, HasMeter: true}
}

// memCells returns the stripped MEM cell of every body line, trailing
// blanks removed.
func memCells(t *testing.T, tb *Table) []string {
	t.Helper()
	lines := strings.Split(ansi.Strip(tb.View()), "\n")[1:]
	var cells []string
	for _, l := range lines {
		if strings.TrimSpace(l) == "" {
			continue
		}
		cells = append(cells, strings.TrimRight(ansi.Cut(l, gutterWidth+6+columnGap, ansi.StringWidth(l)), " "))
	}
	return cells
}

func TestTableMeter(t *testing.T) {
	rows := []Row{
		meterRow("db", "999.9MiB / 2GiB", 0.25), // 15 cells, the widest
		meterRow("redis", "8.1MiB / 1GiB", 1),
		{Key: "old", Cells: []string{"old", "-"}},
		meterRow("short", "1B / 1GiB", 0),
	}
	for _, tc := range []struct {
		name  string
		width int
		want  []string
	}{
		{"ample width draws 10-cell bars", 60, []string{
			"999.9MiB / 2GiB  ██▌░░░░░░░",
			"8.1MiB / 1GiB    ██████████",
			"-",
			"1B / 1GiB        ░░░░░░░░░░",
		}},
		{"5 cells left draws 5-cell bars", 32, []string{
			"999.9MiB / 2GiB  █▎░░░",
			"8.1MiB / 1GiB    █████",
			"-",
			"1B / 1GiB        ░░░░░",
		}},
		{"4 cells left draws no bar", 31, []string{"999.9MiB / 2GiB", "8.1MiB / 1GiB", "-", "1B / 1GiB"}},
		{"bars in between are as wide as the spare width", 35, []string{
			"999.9MiB / 2GiB  ██░░░░░░",
			"8.1MiB / 1GiB    ████████",
			"-",
			"1B / 1GiB        ░░░░░░░░",
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tb := newMeterTable(tc.width, rows...)
			if got := memCells(t, &tb); !slices.Equal(got, tc.want) {
				t.Errorf("MEM cells = %q, want %q", got, tc.want)
			}
			for i, l := range strings.Split(tb.View(), "\n") {
				if w := ansi.StringWidth(l); w != tc.width {
					t.Errorf("line %d is %d cells wide, want %d", i, w, tc.width)
				}
			}
		})
	}
}

// At its minimum width a meter column draws no bar, however much blank the
// text leaves.
func TestTableMeterAtMinimumWidth(t *testing.T) {
	// The widest text is 9 cells, in a 19-cell column.
	tb := newMeterTable(29, meterRow("a", "52KiB/1Gi", 0.5), meterRow("b", "9KiB / 1G", 0.9))
	if ws := tb.widths(); ws[1] != 19 {
		t.Fatalf("MEM is %d cells wide, want its minimum 19", ws[1])
	}
	if got, want := memCells(t, &tb), []string{"52KiB/1Gi", "9KiB / 1G"}; !slices.Equal(got, want) {
		t.Errorf("MEM cells = %q, want %q", got, want)
	}
	// One cell wider and the same text has room for a 20-9-2 = 9-cell bar.
	tb.SetSize(30, 10)
	if got, want := memCells(t, &tb)[0], "52KiB/1Gi  "+Bar(0.5, 9); got != want {
		t.Errorf("MEM cell at column width 20 = %q, want %q", got, want)
	}
}

func TestTableMeterRowsWithoutMeter(t *testing.T) {
	plain := []Row{
		{Key: "a", Cells: []string{"a", "1MiB / 1GiB"}, Tone: ToneGood},
		{Key: "b", Cells: []string{"b", "-"}, Meter: 0.5}, // Meter without HasMeter
		{Key: "c", Cells: []string{"c"}, HasMeter: true, Meter: 1},
	}
	tb := newMeterTable(60, plain...)
	// The same rows in a table without a meter column render identically.
	ref := NewTable([]Column{
		{Title: "NAME", Width: 6, Filter: true},
		{Title: "MEM", Width: 19, Flex: true, Filter: true},
	})
	ref.SetSize(60, 10)
	ref.SetRows(plain)
	if got, want := tb.View(), ref.View(); got != want {
		t.Errorf("rows without a meter changed:\n%q\nwant\n%q", got, want)
	}
	// A row that has no cell in the meter column gets no bar.
	if strings.Contains(ansi.Strip(tb.View()), barEmpty) || strings.Contains(ansi.Strip(tb.View()), barFull) {
		t.Error("a bar was drawn for a row without HasMeter or without a MEM cell")
	}
}

func TestTableMeterAlignmentFollowsFilter(t *testing.T) {
	tb := newMeterTable(60,
		meterRow("db", "999.9MiB / 2GiB", 0.25),
		meterRow("redis", "8.1MiB / 1GiB", 0.5),
		meterRow("rabbit", "12MiB / 1GiB", 0.5),
	)
	press(t, &tb, "/")
	typeText(&tb, "r")
	press(t, &tb, "enter")
	want := []string{
		"8.1MiB / 1GiB  █████░░░░░",
		"12MiB / 1GiB   █████░░░░░",
	}
	if got := memCells(t, &tb); !slices.Equal(got, want) {
		t.Errorf("filtered MEM cells = %q, want %q", got, want)
	}
	tb.ClearFilter()
	if got := memCells(t, &tb); got[1] != "8.1MiB / 1GiB    █████░░░░░" {
		t.Errorf("unfiltered MEM cell = %q, want the bar after the widest text again", got[1])
	}
}

func TestTableMeterToneAndSelection(t *testing.T) {
	warn := meterRow("api", "800MiB / 1GiB", 0.8)
	warn.Tone, warn.CellTones = ToneGood, []Tone{ToneDefault, ToneWarn}
	sel := meterRow("db", "999.9MiB / 2GiB", 0.95)
	sel.Tone, sel.CellTones = ToneGood, []Tone{ToneDefault, ToneBad}
	tb := newMeterTable(60, sel, warn)
	lines := strings.Split(tb.View(), "\n")

	// The bar is part of the cell, so it is drawn in the cell's tone.
	cell := Fit("800MiB / 1GiB", 15) + "  " + Bar(0.8, 10)
	if !strings.Contains(lines[2], Styles.RowWarn.Render(Fit(cell, 50))) {
		t.Errorf("warn row %q does not draw its text and bar in the warning color", lines[2])
	}
	// The selected row shows its bar, in the selection style alone.
	if !strings.Contains(ansi.Strip(lines[1]), Bar(0.95, 10)) {
		t.Errorf("selected row %q has no bar", ansi.Strip(lines[1]))
	}
	plain, _ := tb.renderLine(tb.meterCells(sel, tb.meterWidths(tb.widths())), tb.widths())
	if want := Styles.SelectionMarker.Render(selectionMarker) + Styles.TableSelected.Render(" "+plain); lines[1] != want {
		t.Errorf("selected row rendered %q, want %q", lines[1], want)
	}
	badOpen, _, _ := strings.Cut(Styles.RowBad.Render("x"), "x")
	if strings.Contains(lines[1], badOpen) {
		t.Error("selected row carries its cell tone")
	}
}

// The bar is added at render time: it changes neither the natural widths
// nor what the filter matches, and the caller's cells are left untouched.
func TestTableMeterLeavesWidthsAndFilterAlone(t *testing.T) {
	rows := []Row{meterRow("db", "999.9MiB / 2GiB", 1), meterRow("redis", "8.1MiB / 1GiB", 0.5)}
	cols := func(meter bool) []Column {
		return []Column{
			{Title: "NAME", Width: 6, Flex: true, Filter: true},
			{Title: "MEM", Width: 10, Flex: true, Filter: true, Meter: meter},
		}
	}
	with, without := NewTable(cols(true)), NewTable(cols(false))
	for _, tb := range []*Table{&with, &without} {
		tb.SetSize(80, 10)
		tb.SetRows(rows)
	}
	if !slices.Equal(with.natural, without.natural) || !slices.Equal(with.widths(), without.widths()) {
		t.Errorf("meter changed the widths: natural %v / %v, widths %v / %v",
			with.natural, without.natural, with.widths(), without.widths())
	}
	if !strings.Contains(with.View(), barFull) {
		t.Fatal("no bar drawn, so the checks below prove nothing")
	}
	if rows[0].Cells[1] != "999.9MiB / 2GiB" {
		t.Errorf("caller's cell modified to %q", rows[0].Cells[1])
	}
	for _, needle := range []string{barFull, barEmpty, "▌", "  █"} {
		with.ClearFilter()
		press(t, &with, "/")
		typeText(&with, needle)
		if _, listed, _, _ := with.Position(); listed != 0 {
			t.Errorf("filter %q matched %d rows through the bar", needle, listed)
		}
	}
}

// Replacing the columns or the rows recomputes where bars go, and untrusted
// MEM text stays cleaned when a bar is drawn after it.
func TestTableMeterAfterReplacingColumnsAndRows(t *testing.T) {
	tb := newMeterTable(60, meterRow("db", "999.9MiB / 2GiB", 0.5))
	tb.SetColumns([]Column{
		{Title: "NAME", Width: 6, Filter: true},
		{Title: "MEM", Width: 19, Flex: true, Meter: true},
	})
	if v := ansi.Strip(tb.View()); strings.Contains(v, barEmpty) || strings.Contains(v, barFull) {
		t.Errorf("bar drawn before SetRows: %q", v)
	}
	// Shorter text moves the bar left; wide runes count by cells.
	tb.SetRows([]Row{meterRow("db", "1MiB / 2GiB", 0.5), meterRow("cn", "中中", 0.5)})
	if got, want := memCells(t, &tb), []string{
		"1MiB / 2GiB  █████░░░░░",
		"中中         █████░░░░░",
	}; !slices.Equal(got, want) {
		t.Errorf("MEM cells = %q, want %q", got, want)
	}
	// Escape bytes in a cell are replaced, not passed to the terminal.
	tb.SetRows([]Row{meterRow("sel", "x", 0), meterRow("evil", "\x1b[31mX\x07", 0.5)})
	line := strings.Split(tb.View(), "\n")[2]
	if strings.ContainsAny(line, "\x1b\x07") {
		t.Errorf("unselected untoned row %q holds raw control bytes", line)
	}
	if !strings.Contains(line, Bar(0.5, 10)) {
		t.Errorf("row %q has no bar", line)
	}
}

func TestConfirmLines(t *testing.T) {
	long := strings.Repeat("word ", 20) // 100 cells: two lines at 56
	if got := ConfirmLines(nil); got != 0 {
		t.Errorf("ConfirmLines(nil) = %d", got)
	}
	if got := ConfirmLines([]string{"short", long}); got != 3 {
		t.Errorf("ConfirmLines = %d, want 3", got)
	}
	// It counts the lines the dialog renders at its widest.
	body := []string{long, "short"}
	v := ansi.Strip(NewConfirm("t", body...).View(200))
	n := 0
	for _, l := range strings.Split(v, "\n") {
		if strings.Contains(l, "word") {
			n++
		}
	}
	if n != ConfirmLines(body[:1]) {
		t.Errorf("dialog renders the long entry on %d lines, ConfirmLines says %d:\n%s", n, ConfirmLines(body[:1]), v)
	}
}

func TestTableRightAlign(t *testing.T) {
	cols := []Column{
		{Title: "NAME", Width: 8, Filter: true},
		{Title: "SIZE", Width: 8, Align: AlignRight, Filter: true},
		{Title: "TAG", Width: 6},
	}
	rows := []Row{
		{Key: "a", Cells: []string{"alpha", "7.8MB", "x"}},
		{Key: "b", Cells: []string{"bravo", "52.3MB", "y"}, CellTones: []Tone{ToneDefault, ToneBad}},
		{Key: "c", Cells: []string{"charlie", "187MB", "z"}},
		{Key: "d", Cells: []string{"delta", "123456789MB", "w"}},
	}
	tb := NewTable(cols)
	tb.SetSize(40, 10)
	tb.SetRows(rows)
	ws := tb.widths()
	sizeEnd := colStarts(&tb)[1] + ws[1] // first cell after the SIZE column
	lines := strings.Split(ansi.Strip(tb.View()), "\n")

	t.Run("cells and header end at the right edge", func(t *testing.T) {
		for i, want := range []string{"SIZE", "7.8MB", "52.3MB", "187MB"} {
			l := lines[i]
			if got := ansi.Cut(l, sizeEnd-len(want), sizeEnd); got != want {
				t.Errorf("line %d: cells [%d,%d) = %q, want %q (line %q)", i, sizeEnd-len(want), sizeEnd, got, want, l)
			}
			if c := ansi.Cut(l, sizeEnd-len(want)-1, sizeEnd-len(want)); c != " " {
				t.Errorf("line %d: %q not padded on its left (line %q)", i, want, l)
			}
		}
	})

	t.Run("left-aligned columns unchanged", func(t *testing.T) {
		start := colStarts(&tb)[2]
		if got := ansi.Cut(lines[0], start, start+3); got != "TAG" {
			t.Errorf("TAG header at %d reads %q", start, got)
		}
		if got := ansi.Cut(lines[1], colStarts(&tb)[0], colStarts(&tb)[0]+5); got != "alpha" {
			t.Errorf("NAME cell reads %q", got)
		}
	})

	t.Run("too wide is cut at its end", func(t *testing.T) {
		got := ansi.Cut(lines[4], colStarts(&tb)[1], sizeEnd)
		if want := "1234567…"; got != want {
			t.Errorf("wide SIZE cell = %q, want %q", got, want)
		}
	})

	t.Run("cell tone covers the padded cell", func(t *testing.T) {
		line, s, e := cellRangeOf(&tb, rows[1].Cells, 1)
		if got, want := line[s:e], "  52.3MB"; got != want {
			t.Fatalf("SIZE cell range %q, want %q", got, want)
		}
		v := strings.Split(tb.View(), "\n")[2] // row b, unselected
		if want := Styles.RowBad.Render("  52.3MB"); !strings.Contains(v, want) {
			t.Errorf("row %q does not tone the whole padded cell %q", v, want)
		}
	})

	t.Run("filter does not match the padding", func(t *testing.T) {
		// The filter reads the cleaned cells, never the padded ones.
		for i, r := range rows {
			if got, want := tb.lowered[i][1], strings.ToLower(r.Cells[1]); got != want {
				t.Errorf("row %q filter cell %q, want %q", r.Key, got, want)
			}
		}
		tb := tb
		press(t, &tb, "/")
		typeText(&tb, "a 7")
		if n := tb.Len(); n != 0 {
			t.Errorf("filter %q matched %d rows across a cell boundary", "a 7", n)
		}
		press(t, &tb, "esc", "/")
		typeText(&tb, "7.8")
		if n := tb.Len(); n != 1 {
			t.Errorf("filter %q matched %d rows, want 1", "7.8", n)
		}
	})

	t.Run("double-width cells", func(t *testing.T) {
		tb := NewTable(cols)
		tb.SetSize(40, 10)
		tb.SetRows([]Row{
			{Key: "a", Cells: []string{"alpha", "日本語", "x"}},    // 6 cells: padded by 2
			{Key: "b", Cells: []string{"bravo", "日本語日本語", "y"}}, // 12 cells: cut
		})
		ws := tb.widths()
		start := colStarts(&tb)[1]
		end := start + ws[1]
		lines := strings.Split(ansi.Strip(tb.View()), "\n")
		if got := ansi.Cut(lines[1], end-6, end); got != "日本語" {
			t.Errorf("wide cell [%d,%d) = %q, want it to end at the right edge (line %q)", end-6, end, got, lines[1])
		}
		if got := ansi.Cut(lines[2], start, end); ansi.StringWidth(got) != ws[1] || !strings.HasSuffix(strings.TrimRight(got, " "), "…") {
			t.Errorf("too-wide wide cell = %q, want %d cells ending in …", got, ws[1])
		}
		for i, l := range lines {
			if w := ansi.StringWidth(l); w != 40 {
				t.Errorf("line %d is %d cells wide, want 40: %q", i, w, l)
			}
		}
	})

	for i, l := range strings.Split(tb.View(), "\n") {
		if w := ansi.StringWidth(l); w != 40 {
			t.Errorf("line %d is %d cells wide, want 40", i, w)
		}
	}
}

func TestTableLeftoverWidth(t *testing.T) {
	r := Row{Key: "1", Cells: []string{"nginx:1.27", "aaaa", "187MB", "0"}}

	t.Run("fixed last column leaves trailing blanks", func(t *testing.T) {
		tb := NewTable([]Column{
			{Title: "REPOSITORY:TAG", Width: 20, Flex: true, Filter: true},
			{Title: "ID", Width: 12},
			{Title: "SIZE", Width: 9, Align: AlignRight},
			{Title: "IN USE", Width: 6, Align: AlignRight},
		})
		tb.SetSize(120, 5)
		tb.SetRows([]Row{r})
		ws := tb.widths()
		if want := []int{20, 12, 9, 6}; !slices.Equal(ws, want) {
			t.Fatalf("widths %v, want the minimums %v with no leftover", ws, want)
		}
		lines := strings.Split(ansi.Strip(tb.View()), "\n")
		used := gutterWidth + 20 + 12 + 9 + 6 + 3*columnGap
		for i, l := range lines[:2] {
			if w := ansi.StringWidth(l); w != 120 {
				t.Errorf("line %d is %d cells wide, want 120", i, w)
			}
			if tail := ansi.Cut(l, used, 120); strings.TrimSpace(tail) != "" {
				t.Errorf("line %d: %q after the last column, want blanks", i, tail)
			}
		}
		if !strings.HasSuffix(ansi.Cut(lines[0], 0, used), "IN USE") {
			t.Errorf("header %q: IN USE does not end the columns", lines[0])
		}
		// The selection bar still spans the whole width.
		sel := strings.Split(tb.View(), "\n")[1]
		if w := ansi.StringWidth(sel); w != 120 {
			t.Errorf("selected line is %d cells wide, want 120", w)
		}
	})

	t.Run("flex last column takes the leftover", func(t *testing.T) {
		tb := NewTable([]Column{
			{Title: "NAME", Width: 20, Flex: true},
			{Title: "STATUS", Width: 12},
			{Title: "PORTS", Width: 10, Flex: true},
		})
		tb.SetSize(120, 5)
		tb.SetRows([]Row{{Key: "1", Cells: []string{"web", "up", "80/tcp"}}})
		ws := tb.widths()
		if want := 120 - gutterWidth - 20 - 12 - 2*columnGap; ws[2] != want || ws[0] != 20 {
			t.Errorf("widths %v, want NAME 20 and PORTS the remainder %d", ws, want)
		}
	})

	t.Run("right-aligned cells keep their place in trailing spare width", func(t *testing.T) {
		tb := NewTable([]Column{{Title: "A", Width: 4}, {Title: "N", Width: 4, Align: AlignRight}})
		tb.SetSize(30, 3)
		tb.SetRows([]Row{{Key: "1", Cells: []string{"x", "7"}}})
		lines := strings.Split(ansi.Strip(tb.View()), "\n")
		if want := "▌ x        7" + strings.Repeat(" ", 30-12); lines[1] != want { // the only row is selected
			t.Errorf("row %q, want %q", lines[1], want)
		}
	})

	t.Run("no flex column", func(t *testing.T) {
		tb := NewTable([]Column{{Title: "A", Width: 4}, {Title: "B", Width: 4}})
		tb.SetSize(30, 3)
		tb.SetRows([]Row{{Key: "1", Cells: []string{"x", "y"}}})
		if ws := tb.widths(); !slices.Equal(ws, []int{4, 4}) {
			t.Errorf("widths %v, want [4 4]", ws)
		}
	})
}

// mouseTable returns a newTestTable-shaped table of n rows named row-0,
// row-1, ..., keyed k0, k1, ..., whose area is height lines: the column
// header and height-1 body lines.
func mouseTable(n, height int) Table {
	rows := make([]Row, n)
	for i := range rows {
		rows[i] = row(fmt.Sprintf("k%d", i), fmt.Sprintf("row-%d", i), "img", "up")
	}
	tb := newTestTable(rows...)
	tb.SetSize(60, height)
	return tb
}

// checkWindow fails unless the selection is the row at index sel and the
// body shows the rows from index first on.
func checkWindow(t *testing.T, tb *Table, sel, first int) {
	t.Helper()
	if got, want := selectedKey(tb), fmt.Sprintf("k%d", sel); got != want {
		t.Errorf("selected %q, want %q", got, want)
	}
	if f, _, _ := tb.Window(); f != first+1 {
		t.Errorf("body starts at index %d, want %d", f-1, first)
	}
}

func TestTableWheel(t *testing.T) {
	tb := mouseTable(40, 21) // a 20-row body
	tb.Wheel(-1)
	checkWindow(t, &tb, 0, 0) // clamped at the top
	tb.Wheel(1)
	checkWindow(t, &tb, 1, 0)
	tb.Wheel(-1)
	checkWindow(t, &tb, 0, 0)

	tb.SelectIndex(19) // the body's last line
	checkWindow(t, &tb, 19, 0)
	tb.Wheel(1) // scrolls one row to keep the selection shown
	checkWindow(t, &tb, 20, 1)
	tb.Wheel(-1) // still shown: no scroll
	checkWindow(t, &tb, 19, 1)

	tb.Wheel(100)
	checkWindow(t, &tb, 39, 20) // clamped at the bottom
	tb.Wheel(1)
	checkWindow(t, &tb, 39, 20)
	tb.Wheel(-100)
	checkWindow(t, &tb, 0, 0)

	tb.Wheel(0)
	checkWindow(t, &tb, 0, 0)
}

func TestTableRowAtLine(t *testing.T) {
	// checkLines fails unless RowAtLine maps every line of the area, and a
	// few outside it, to want (index, or -1 for none), and every line it maps
	// to a row is the line View draws that row on.
	checkLines := func(t *testing.T, tb *Table, want func(y int) int) {
		t.Helper()
		height := tb.height
		lines := strings.Split(ansi.Strip(tb.View()), "\n")
		for y := -2; y < height+3; y++ {
			got, ok := tb.RowAtLine(y)
			w := want(y)
			switch {
			case w < 0 && ok:
				t.Errorf("RowAtLine(%d) = %d, want none", y, got)
			case w >= 0 && (!ok || got != w):
				t.Errorf("RowAtLine(%d) = %d, %v; want %d", y, got, ok, w)
			case ok && (y < 0 || y >= len(lines)):
				t.Errorf("RowAtLine(%d) = %d, but View draws %d lines", y, got, len(lines))
			case ok && !strings.Contains(lines[y], fmt.Sprintf("row-%d ", got)):
				t.Errorf("RowAtLine(%d) = %d, but the line shows %q", y, got, lines[y])
			}
		}
	}

	t.Run("scrolled", func(t *testing.T) {
		tb := mouseTable(40, 21)
		tb.SelectIndex(39)
		tb.SelectIndex(10) // scrolls up to offset 10
		checkWindow(t, &tb, 10, 10)
		checkLines(t, &tb, func(y int) int {
			if y >= 1 && y <= 20 {
				return 10 + y - 1
			}
			return -1
		})
	})

	t.Run("below the last row", func(t *testing.T) {
		tb := mouseTable(3, 21)
		checkLines(t, &tb, func(y int) int {
			if y >= 1 && y <= 3 {
				return y - 1
			}
			return -1
		})
	})

	t.Run("filter input line", func(t *testing.T) {
		tb := mouseTable(40, 21)
		press(t, &tb, "/") // 19 body lines, the input on line 20
		if !tb.InputFocused() {
			t.Fatal("filter input not focused")
		}
		checkLines(t, &tb, func(y int) int {
			if y >= 1 && y <= 19 {
				return y - 1
			}
			return -1
		})
	})

	t.Run("filter input alone", func(t *testing.T) {
		tb := mouseTable(40, 1)
		press(t, &tb, "/")
		for y := -1; y <= 2; y++ {
			if got, ok := tb.RowAtLine(y); ok {
				t.Errorf("RowAtLine(%d) = %d with only the input shown, want none", y, got)
			}
		}
	})

	t.Run("filtered rows", func(t *testing.T) {
		tb := mouseTable(40, 21)
		press(t, &tb, "/")
		typeText(&tb, "row-3") // row-3 and row-30..row-39
		press(t, &tb, "enter")
		if got, ok := tb.RowAtLine(2); !ok || got != 1 || tb.visible[got].Key != "k30" {
			t.Errorf("RowAtLine(2) = %d, %v; want index 1 (k30)", got, ok)
		}
		if _, ok := tb.RowAtLine(12); ok {
			t.Error("RowAtLine(12) found a row below the 11 listed")
		}
	})
}

func TestTableSelectIndex(t *testing.T) {
	tb := markTestTable()
	tb.ToggleMark(nil) // marks a, selects b
	tb.ToggleMark(nil) // marks b, selects c
	if !tb.SelectIndex(3) {
		t.Error("SelectIndex(3) reported no change")
	}
	checkMarks(t, &tb, []string{"a", "b"}, 2, 0, "d")
	if !tb.SelectIndex(0) {
		t.Error("SelectIndex(0) reported no change")
	}
	checkMarks(t, &tb, []string{"a", "b"}, 2, 0, "a")

	for _, i := range []int{0, -1, 4, 100} {
		if tb.SelectIndex(i) {
			t.Errorf("SelectIndex(%d) reported a change", i)
		}
		checkMarks(t, &tb, []string{"a", "b"}, 2, 0, "a")
	}

	// It scrolls to keep the selection shown.
	long := mouseTable(40, 21)
	long.SelectIndex(30)
	checkWindow(t, &long, 30, 11)
}

func TestTableSeek(t *testing.T) {
	tb := mouseTable(101, 21) // a 20-row body
	for _, tc := range []struct {
		f    float64
		want int
	}{
		{0.5, 50}, {1, 100}, {0, 0}, {0.25, 25}, {0.999, 100}, {0.001, 0},
		{-1, 0}, {2, 100}, {math.NaN(), 0}, {math.Inf(1), 100}, {math.Inf(-1), 0},
	} {
		tb.Seek(tc.f)
		if got, want := selectedKey(&tb), fmt.Sprintf("k%d", tc.want); got != want {
			t.Errorf("Seek(%v) selected %q, want %q", tc.f, got, want)
		}
		first, shown, _ := tb.Window()
		if sel := tc.want + 1; sel < first || sel >= first+shown {
			t.Errorf("Seek(%v): row %d is outside the body's rows %d..%d", tc.f, sel, first, first+shown-1)
		}
	}

	one := mouseTable(1, 21)
	for _, f := range []float64{0, 0.5, 1} {
		one.Seek(f)
		checkWindow(t, &one, 0, 0)
	}
}

func TestTableMouseMethodsOnEmptyTable(t *testing.T) {
	check := func(t *testing.T, tb *Table) {
		t.Helper()
		before := tb.View()
		tb.Wheel(1)
		tb.Wheel(-1)
		tb.Seek(0)
		tb.Seek(0.5)
		tb.Seek(1)
		for _, i := range []int{-1, 0, 1} {
			if tb.SelectIndex(i) {
				t.Errorf("SelectIndex(%d) reported a change", i)
			}
		}
		for y := -1; y <= tb.height; y++ {
			if got, ok := tb.RowAtLine(y); ok {
				t.Errorf("RowAtLine(%d) = %d", y, got)
			}
		}
		if _, ok := tb.Selected(); ok {
			t.Error("empty table reports a selection")
		}
		if tb.cursor != 0 || tb.offset != 0 {
			t.Errorf("cursor %d, offset %d; want 0, 0", tb.cursor, tb.offset)
		}
		if after := tb.View(); after != before {
			t.Errorf("view changed:\n%s\nwant\n%s", after, before)
		}
	}
	t.Run("no rows", func(t *testing.T) {
		tb := mouseTable(0, 21)
		check(t, &tb)
	})
	t.Run("filtered to nothing", func(t *testing.T) {
		tb := mouseTable(40, 21)
		press(t, &tb, "/")
		typeText(&tb, "nothing matches")
		press(t, &tb, "enter")
		check(t, &tb)
	})
	t.Run("zero size", func(t *testing.T) {
		tb := mouseTable(0, 0)
		check(t, &tb)
	})
}

func TestTableMouseMethodsEdges(t *testing.T) {
	t.Run("huge steps", func(t *testing.T) {
		tb := mouseTable(40, 21)
		tb.SelectIndex(5)
		tb.Wheel(math.MaxInt)
		checkWindow(t, &tb, 39, 20)
		tb.Wheel(math.MinInt)
		checkWindow(t, &tb, 0, 0)
	})

	t.Run("one-line body", func(t *testing.T) {
		tb := mouseTable(10, 2)
		tb.Wheel(3)
		checkWindow(t, &tb, 3, 3)
		if got, ok := tb.RowAtLine(1); !ok || got != 3 {
			t.Errorf("RowAtLine(1) = %d, %v; want 3", got, ok)
		}
		if _, ok := tb.RowAtLine(2); ok {
			t.Error("RowAtLine(2) found a row below a one-line body")
		}
		tb.Seek(1)
		checkWindow(t, &tb, 9, 9)
	})

	t.Run("no body", func(t *testing.T) {
		tb := mouseTable(10, 1) // the header alone
		tb.Wheel(2)
		tb.Seek(0.5)
		if got := selectedKey(&tb); got != "k5" {
			t.Errorf("selected %q, want k5", got)
		}
		for y := -1; y <= 2; y++ {
			if got, ok := tb.RowAtLine(y); ok {
				t.Errorf("RowAtLine(%d) = %d with no body", y, got)
			}
		}
	})

	t.Run("zero width", func(t *testing.T) {
		tb := mouseTable(10, 21)
		tb.SetSize(0, 21)
		for y := 0; y <= 21; y++ {
			if got, ok := tb.RowAtLine(y); ok {
				t.Errorf("RowAtLine(%d) = %d in a table with no width", y, got)
			}
		}
	})

	t.Run("filtered", func(t *testing.T) {
		tb := mouseTable(40, 21)
		press(t, &tb, "/")
		typeText(&tb, "row-3") // row-3, row-30..row-39
		press(t, &tb, "enter")
		tb.Seek(1)
		if got := selectedKey(&tb); got != "k39" {
			t.Errorf("Seek(1) selected %q, want k39", got)
		}
		tb.Wheel(-1)
		if got := selectedKey(&tb); got != "k38" {
			t.Errorf("Wheel(-1) selected %q, want k38", got)
		}
		tb.Seek(0)
		if got := selectedKey(&tb); got != "k3" {
			t.Errorf("Seek(0) selected %q, want k3", got)
		}
	})
}

// headerCells returns the cells of tb's header line without styling.
func headerCells(tb *Table) []string {
	line := strings.Split(ansi.Strip(tb.View()), "\n")[0]
	var cells []string
	for _, r := range line {
		cells = append(cells, string(r))
	}
	return cells
}

func TestTableTitleAt(t *testing.T) {
	cols := []Column{
		{Title: "NAME ▲", Width: 12, Flex: true},
		{Title: "SIZE ▼", Width: 10, Align: AlignRight},
		{Title: "CREATED", Width: 12},
		{Title: "IN USE", Width: 8, Align: AlignRight},
	}
	for _, width := range []int{60, 40, 30} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			tb := NewTable(cols)
			tb.SetSize(width, 6)
			tb.SetRows([]Row{{Key: "a", Cells: []string{"alpha", "1 MB", "2 days", "1"}}})
			cells := headerCells(&tb)
			// Every cell of a title maps to its column, and no blank cell
			// does: the cells TitleAt accepts are exactly the drawn
			// non-blank ones that belong to a title, and those of one
			// column are contiguous.
			hit := map[int][]int{}
			for x := range width + 3 {
				col, ok := tb.TitleAt(x)
				if !ok {
					continue
				}
				if x >= width {
					t.Errorf("TitleAt(%d) hit past the table width %d", x, width)
				}
				hit[col] = append(hit[col], x)
				if x < len(cells) && cells[x] == " " && !titleSpaceAt(cols[col].Title, hit[col], x) {
					t.Errorf("TitleAt(%d) = %d on a blank cell of %q", x, col, strings.Join(cells, ""))
				}
			}
			for col, xs := range hit {
				for i := 1; i < len(xs); i++ {
					if xs[i] != xs[i-1]+1 {
						t.Errorf("column %d title cells %v are not contiguous", col, xs)
					}
				}
			}
			// The first title starts right after the gutter.
			if col, ok := tb.TitleAt(gutterWidth); !ok || col != 0 {
				t.Errorf("TitleAt(%d) = %d, %v, want the first title", gutterWidth, col, ok)
			}
		})
	}
}

func TestTableTitleAtGeometry(t *testing.T) {
	tb := NewTable([]Column{
		{Title: "NAME ▲", Width: 12},
		{Title: "SIZE ▼", Width: 10, Align: AlignRight},
		{Title: "CREATED", Width: 12},
	})
	tb.SetSize(60, 6)
	// Gutter 0-1, NAME ▲ at 2-7 (blank 8-13), gap 14-15, SIZE ▼ padded to
	// 16-25 and drawn at 20-25, gap 26-27, CREATED at 28-34.
	want := map[int]int{}
	for x := 2; x <= 7; x++ {
		want[x] = 0
	}
	for x := 20; x <= 25; x++ {
		want[x] = 1
	}
	for x := 28; x <= 34; x++ {
		want[x] = 2
	}
	for x := -2; x < 70; x++ {
		col, ok := tb.TitleAt(x)
		w, wantHit := want[x]
		if ok != wantHit || (ok && col != w) {
			t.Errorf("TitleAt(%d) = %d, %v; want %d, %v", x, col, ok, w, wantHit)
		}
	}
}

func TestTableTitleAtCutTitle(t *testing.T) {
	tb := NewTable([]Column{
		{Title: "REPOSITORY:TAG ▲", Width: 6},
		{Title: "SIZE", Width: 6},
	})
	tb.SetSize(40, 4)
	// The title is cut to its 6 cells (2-7); the gap follows.
	for x, want := range map[int]bool{1: false, 2: true, 7: true, 8: false, 9: false, 10: true} {
		if _, ok := tb.TitleAt(x); ok != want {
			t.Errorf("TitleAt(%d) hit = %v, want %v", x, ok, want)
		}
	}
}

func TestTableTitleAtNoHeader(t *testing.T) {
	tb := NewTable([]Column{{Title: "NAME", Width: 10}})
	if _, ok := tb.TitleAt(2); ok {
		t.Error("TitleAt hit in a table with no size")
	}
	tb.SetSize(30, 1)
	tb.Update(uitest.KeyPress("/"))
	if !tb.InputFocused() {
		t.Fatal("the filter did not open")
	}
	if _, ok := tb.TitleAt(2); ok {
		t.Error("TitleAt hit while the input replaces the header")
	}
}

// titleSpaceAt reports whether the blank cell x is the space inside the
// title of a column, whose title cells so far are xs (ending at x): the
// space is drawn between two characters of the title.
func titleSpaceAt(title string, xs []int, x int) bool {
	i := len(xs) - 1 // index of x among the title's cells
	r := []rune(title)
	return i < len(r) && r[i] == ' ' && i > 0 && i < len(r)-1
}

func TestTableTitleAtWideRune(t *testing.T) {
	// Cut to 4 cells, the wide-rune title is 日… (3 cells) plus a pad cell.
	tb := NewTable([]Column{{Title: "日本語日本", Width: 4}, {Title: "SIZE", Width: 6}})
	tb.SetSize(40, 4)
	want := ansi.StringWidth(Truncate("日本語日本", 4))
	if want != 3 {
		t.Fatalf("test assumes a 3-cell cut title, got %d", want)
	}
	n := 0
	for x := gutterWidth; x < gutterWidth+4; x++ {
		if col, ok := tb.TitleAt(x); ok && col == 0 {
			n++
		}
	}
	if n != want {
		t.Errorf("%d cells hit for the cut title, want %d (the pad cell is blank)", n, want)
	}
}

func TestTableTitleAtRightAlignedCut(t *testing.T) {
	tb := NewTable([]Column{{Title: "SIZE ▼", Width: 4, Align: AlignRight}, {Title: "X", Width: 3}})
	tb.SetSize(20, 4)
	// A title wider than its column is cut to it and starts at its left
	// edge: cells 2-5, a gap, then X at 8.
	for x, want := range map[int]bool{1: false, 2: true, 5: true, 6: false, 7: false, 8: true, 9: false} {
		if _, ok := tb.TitleAt(x); ok != want {
			t.Errorf("TitleAt(%d) = %v, want %v", x, ok, want)
		}
	}
}

func TestTableTitleAtCutByTableWidth(t *testing.T) {
	tb := NewTable([]Column{{Title: "NAME", Width: 10}, {Title: "STATUS", Width: 10}})
	tb.SetSize(17, 4) // the line is cut inside STATUS: cells 14-16 shown
	for x, want := range map[int]bool{13: false, 14: true, 16: true, 17: false, 19: false} {
		if _, ok := tb.TitleAt(x); ok != want {
			t.Errorf("TitleAt(%d) = %v, want %v", x, ok, want)
		}
	}
}

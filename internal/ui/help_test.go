package ui

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/alexnakagama/drydock/internal/store"
	"github.com/alexnakagama/drydock/internal/ui/components"
	"github.com/alexnakagama/drydock/internal/ui/keys"
	"github.com/alexnakagama/drydock/internal/ui/uitest"
)

// --- 3.1 edgeLine ---

// The help dialog's bottom edge shows its pre-styled close hint whole or not
// at all, never restyled, and is exactly as wide as asked.
func TestEdgeLineBottomCloseHint(t *testing.T) {
	st := components.Styles
	hint := helpCloseHint()
	plainHint := ansi.Strip(hint)
	for _, w := range []int{60, 20, 8} {
		got := edgeLine(w, "╰", "╯", "", hint, true, st.DialogBorder, st.FrameTitle)
		plain := ansi.Strip(got)
		if n := ansi.StringWidth(plain); n != w {
			t.Errorf("width %d: edge %q is %d cells", w, plain, n)
		}
		if !strings.HasPrefix(plain, "╰─") || !strings.HasSuffix(plain, "─╯") {
			t.Errorf("width %d: edge %q lacks its corners", w, plain)
		}
		shown := strings.Contains(plain, plainHint)
		if want := w >= ansi.StringWidth(plainHint)+6; shown != want {
			t.Errorf("width %d: hint shown = %v, want %v: %q", w, shown, want, plain)
		}
		if shown && !strings.Contains(got, hint) {
			t.Errorf("width %d: hint restyled: %q", w, got)
		}
		if !shown && (strings.Contains(plain, "close") || strings.Contains(plain, "esc") || strings.Contains(plain, "…")) {
			t.Errorf("width %d: part of the hint shown: %q", w, plain)
		}
	}
	if got := ansi.Strip(edgeLine(60, "╰", "╯", "", hint, true, st.DialogBorder, st.FrameTitle)); !strings.HasSuffix(got, " ?   esc  close ─╯") {
		t.Errorf("bottom edge %q does not end with the close keycaps", got)
	}
}

// edgeLine draws the title and the dashes in the styles it is given, and
// never panics or overflows at any width.
func TestEdgeLineStylesAndWidths(t *testing.T) {
	st := components.Styles
	got := edgeLine(30, "╭", "╮", "help", "", false, st.DialogBorder, st.FrameTitle)
	for _, want := range []string{st.DialogBorder.Render("╭─ "), st.FrameTitle.Render("help")} {
		if !strings.Contains(got, want) {
			t.Errorf("top edge %q lacks %q", got, want)
		}
	}
	if strings.Contains(got, st.FrameBorder.Render("╭─ ")) && st.FrameBorder.Render("x") != st.DialogBorder.Render("x") {
		t.Errorf("top edge %q is drawn in the frame's border style", got)
	}
	for w := -2; w <= 40; w++ {
		for _, rendered := range []bool{false, true} {
			got := ansi.Strip(edgeLine(w, "╰", "╯", "title", helpCloseHint(), rendered, st.DialogBorder, st.FrameTitle))
			if n := ansi.StringWidth(got); n != max(w, 0) {
				t.Errorf("width %d rendered=%v: edge %q is %d cells", w, rendered, got, n)
			}
		}
	}
}

// --- 3.2 helpSections ---

// helpStub is a list view (a Positioner) reporting the given bindings.
type helpStub struct {
	*listView
	kh []key.Binding
}

func (v helpStub) KeyHelp() []key.Binding { return v.kh }

// markHelpStub is a helpStub that also supports marking.
type markHelpStub struct{ helpStub }

func (markHelpStub) Marks() (marked, hidden int) { return 0, 0 }

// detailHelpStub is a detail view (not a Positioner) reporting the given
// bindings.
type detailHelpStub struct {
	*detailView
	kh []key.Binding
}

func (v detailHelpStub) KeyHelp() []key.Binding { return v.kh }

var (
	_ Positioner = helpStub{}
	_ Marker     = markHelpStub{}
)

// helpModel returns a model at 100x30 whose only resource is v.
func helpModel(t *testing.T, name string, v View) *Model {
	t.Helper()
	m := New([]Resource{{Name: name, New: func(store.Snapshot) View { return v }}}, name)
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	return m
}

func sectionTitles(secs []helpSection) []string {
	out := make([]string, len(secs))
	for i, s := range secs {
		out[i] = s.title
	}
	return out
}

// sectionKeys returns the "key desc" entries of the section titled title,
// and whether there is one.
func sectionKeys(secs []helpSection, title string) ([]string, bool) {
	for _, s := range secs {
		if s.title == title {
			out := make([]string, len(s.entries))
			for i, e := range s.entries {
				out[i] = e.key + " " + e.desc
			}
			return out, true
		}
	}
	return nil, false
}

// containersKeyHelp is what the containers view reports: its bindings and
// the filter key.
func containersKeyHelp() []key.Binding {
	return append(keys.Containers.Bindings(), keys.Table.Filter)
}

var listNavEntries = []string{"↑/k up", "↓/j down", "g top", "G bottom", "pgup page up", "pgdn page down"}

func TestHelpSectionsContainers(t *testing.T) {
	m := helpModel(t, "containers", markHelpStub{helpStub{newListView("containers", row("c1", "web", "nginx", "Up")), containersKeyHelp()}})
	secs := m.helpSections()
	if got, want := sectionTitles(secs), []string{"Global", "Containers", "Toggles", "Marking", "Navigation"}; !slices.Equal(got, want) {
		t.Fatalf("sections %v, want %v", got, want)
	}
	toggles, _ := sectionKeys(secs, "Toggles")
	var tk []string
	for _, e := range toggles {
		tk = append(tk, strings.Fields(e)[0])
	}
	if want := []string{"a", "t", "o"}; !slices.Equal(tk, want) {
		t.Errorf("toggle keys %v, want %v", tk, want)
	}
	if got, _ := sectionKeys(secs, "Navigation"); !slices.Equal(got, listNavEntries) {
		t.Errorf("navigation %v, want %v", got, listNavEntries)
	}
	if got, _ := sectionKeys(secs, "Marking"); !slices.Equal(got, []string{"space mark", "ctrl+a mark all"}) {
		t.Errorf("marking %v", got)
	}
	actions, _ := sectionKeys(secs, "Containers")
	for _, e := range actions {
		if k := strings.Fields(e)[0]; slices.Contains([]string{"a", "t", "o", "space", "g", "G"}, k) {
			t.Errorf("action section lists %q", e)
		}
	}
	if !slices.Contains(actions, "/ filter") {
		t.Errorf("action section %v lacks / filter", actions)
	}
}

func TestHelpSectionsLogs(t *testing.T) {
	kh := []key.Binding{keys.Logs.Follow, keys.Logs.Search, keys.Pager.Up, keys.Pager.Down,
		keys.Pager.PageUp, keys.Pager.PageDown, keys.Pager.Top, keys.Pager.Left, keys.Pager.Right}
	m := helpModel(t, "logs", detailHelpStub{&detailView{crumbs: []string{"web", "logs"}}, kh})
	secs := m.helpSections()
	if got, want := sectionTitles(secs), []string{"Global", "Logs", "Toggles", "Navigation"}; !slices.Equal(got, want) {
		t.Fatalf("sections %v, want %v", got, want)
	}
	if got, _ := sectionKeys(secs, "Logs"); !slices.Equal(got, []string{"/ search"}) {
		t.Errorf("logs section %v, want [/ search]", got)
	}
	if got, _ := sectionKeys(secs, "Toggles"); !slices.Equal(got, []string{"G follow"}) {
		t.Errorf("toggles %v, want [G follow]", got)
	}
	want := []string{"↑/k up", "↓/j down", "pgup page up", "pgdn page down", "g top", "← scroll left", "→ scroll right"}
	if got, _ := sectionKeys(secs, "Navigation"); !slices.Equal(got, want) {
		t.Errorf("navigation %v, want %v", got, want)
	}
	for _, s := range secs {
		for _, e := range s.entries {
			if e.key == "G" && e.desc == "bottom" {
				t.Errorf("logs help lists G bottom in %s", s.title)
			}
		}
	}
}

// A Positioner that reports G as follow does not get G bottom added.
func TestHelpSectionsPositionerKeepsReportedKeys(t *testing.T) {
	m := helpModel(t, "logs", helpStub{newListView("logs"), []key.Binding{keys.Logs.Follow}})
	nav, _ := sectionKeys(m.helpSections(), "Navigation")
	if slices.Contains(nav, "G bottom") {
		t.Errorf("navigation %v lists G bottom next to G follow", nav)
	}
	if len(nav) != len(listNavEntries)-1 {
		t.Errorf("navigation %v, want the list keys but G", nav)
	}
}

func TestHelpSectionsInspect(t *testing.T) {
	m := helpModel(t, "inspect", detailHelpStub{&detailView{crumbs: []string{"web", "inspect"}}, keys.Pager.Bindings()})
	secs := m.helpSections()
	if got, want := sectionTitles(secs), []string{"Global", "Navigation"}; !slices.Equal(got, want) {
		t.Fatalf("sections %v, want %v", got, want)
	}
	if got, _ := sectionKeys(secs, "Navigation"); !slices.Contains(got, "G bottom") {
		t.Errorf("navigation %v lacks G bottom", got)
	}
}

func TestHelpSectionsPositionerWithoutMarker(t *testing.T) {
	h := newHarness(t) // listView: a Positioner without Marker
	secs := h.m.helpSections()
	if got, want := sectionTitles(secs), []string{"Global", "Containers", "Navigation"}; !slices.Equal(got, want) {
		t.Errorf("sections %v, want %v", got, want)
	}
	if got, _ := sectionKeys(secs, "Navigation"); !slices.Equal(got, listNavEntries) {
		t.Errorf("navigation %v, want %v", got, listNavEntries)
	}
}

// Text reaching the help from a view (a crumb, a relabeled help) is cleaned
// before it is drawn.
func TestHelpSectionsCleanText(t *testing.T) {
	evil := key.NewBinding(key.WithKeys("z"), key.WithHelp("z\x1b[2J", "bad\ndesc\u202e"))
	m := helpModel(t, "containers", helpStub{newListView("con\x1b]0;x\atainers"), []key.Binding{evil}})
	secs := m.helpSections()
	got, ok := sectionKeys(secs, capitalize(components.Clean("con\x1b]0;x\atainers")))
	if want := components.Clean("z\x1b[2J") + " " + components.Clean("bad\ndesc\u202e"); !ok || !slices.Equal(got, []string{want}) {
		t.Fatalf("view section %v (found %v), want [%q]", got, ok, want)
	}
	m.Update(uitest.KeyPress("?"))
	if out := m.helpView(); strings.Contains(out, "\x1b[2J") || strings.Contains(out, "\x1b]") ||
		strings.Contains(out, "\a") || strings.Contains(out, "\u202e") {
		t.Errorf("help draws raw control text: %q", out)
	}
	for _, s := range secs {
		for _, txt := range append([]string{s.title}, func() []string {
			var out []string
			for _, e := range s.entries {
				out = append(out, e.key, e.desc)
			}
			return out
		}()...) {
			if components.Clean(txt) != txt {
				t.Errorf("help text %q is not clean", txt)
			}
		}
	}
}

// --- 3.3 renderColumn and layoutHelp ---

// bindingSection is a section built from bindings, as helpSections does.
func bindingSection(title string, bs ...key.Binding) helpSection {
	s := helpSection{title: title}
	for _, b := range bs {
		h := b.Help()
		s.entries = append(s.entries, helpEntry{key: h.Key, desc: h.Desc, enabled: b.Enabled()})
	}
	return s
}

// containersSections are the help sections of the containers view.
func containersSections() []helpSection {
	km := keys.Containers
	return []helpSection{
		bindingSection("Global", keys.Global.Bindings()...),
		bindingSection("Containers", km.StartStop, km.Pause, km.Restart, km.Delete, km.Logs, km.Inspect, km.Shell, km.Prune, keys.Table.Filter),
		bindingSection("Toggles", km.ToggleAll, km.Stats, km.Sort),
		bindingSection("Marking", keys.Mark, keys.MarkAll),
		bindingSection("Navigation", keys.ListNavigation()...),
	}
}

func TestRenderColumnAlignsDescriptions(t *testing.T) {
	secs := []helpSection{
		{title: "Global", entries: []helpEntry{{"?", "help", true}, {"ctrl+c", "quit", true}}},
		{title: "Logs", entries: []helpEntry{{"/", "search", false}, {"↑/k", "up", true}}},
	}
	lines, width := renderColumn(secs)
	starts := map[int]bool{}
	for _, l := range lines {
		plain := ansi.Strip(l)
		if n := ansi.StringWidth(plain); n > width {
			t.Errorf("line %q is %d cells, column is %d", plain, n, width)
		}
		for _, d := range []string{"help", "quit", "search", "up"} {
			if strings.HasSuffix(plain, " "+d) {
				starts[ansi.StringWidth(strings.TrimSuffix(plain, d))] = true
			}
		}
	}
	// "ctrl+c" is 6 cells: its keycap is 8, then a space.
	if len(starts) != 1 || !starts[9] {
		t.Errorf("descriptions start at cells %v, want only 9:\n%s", starts, ansi.Strip(strings.Join(lines, "\n")))
	}
	if got := ansi.Strip(lines[0]); got != "── Global "+strings.Repeat("─", width-10) {
		t.Errorf("title line %q", got)
	}
	if got := ansi.Strip(lines[3]); got != "" {
		t.Errorf("no blank line between sections: %q", got)
	}
}

// helpColumnOf returns the cell where the title rule of the section titled
// title starts in lines, and its line, or -1.
func helpColumnOf(lines []string, title string) (line, cell int) {
	for i, l := range lines {
		plain := ansi.Strip(l)
		if j := strings.Index(plain, "── "+title+" ─"); j >= 0 {
			return i, ansi.StringWidth(plain[:j])
		}
	}
	return -1, -1
}

// checkSectionsWhole checks that every section's title and entries are in
// one column, one below the other.
func checkSectionsWhole(t *testing.T, lines []string, secs []helpSection) {
	t.Helper()
	for _, s := range secs {
		i, x := helpColumnOf(lines, s.title)
		if i < 0 {
			t.Errorf("no title for %s:\n%s", s.title, ansi.Strip(strings.Join(lines, "\n")))
			continue
		}
		for j, e := range s.entries {
			if i+1+j >= len(lines) {
				t.Errorf("%s: entry %q cut off", s.title, e.key)
				break
			}
			plain := ansi.Strip(lines[i+1+j])
			cell := ansi.Cut(plain, x, x+ansi.StringWidth(e.key)+2)
			if cell != " "+e.key+" " {
				t.Errorf("%s: line %d at cell %d is %q, want the %q keycap", s.title, i+1+j, x, cell, e.key)
			}
		}
	}
}

// columnsOf returns how many columns lines hold, by the titles on the
// first line.
func columnsOf(lines []string) int {
	return len(helpTitleRule.FindAllString(ansi.Strip(lines[0]), -1))
}

// helpTitleRule matches the start of a section title rule.
var helpTitleRule = regexp.MustCompile(`── [A-Za-z]+ ─`)

func TestLayoutHelpContainers(t *testing.T) {
	secs := containersSections()
	tall := layoutHelp(secs, 100, 47)
	if n := columnsOf(tall); n != 1 {
		t.Errorf("at 100x47: %d columns, want 1", n)
	}
	checkSectionsWhole(t, tall, secs)

	small := layoutHelp(secs, 80, 21)
	if n := columnsOf(small); n < 2 {
		t.Errorf("at 80x21: %d columns, want more than 1", n)
	}
	checkSectionsWhole(t, small, secs)
	d := strings.Split(helpDialog(secs, 80, 21), "\n")
	if len(d) > 21 {
		t.Errorf("at 80x21: dialog %d lines high", len(d))
	}
	for _, l := range d {
		if n := ansi.StringWidth(l); n > 80 {
			t.Errorf("at 80x21: dialog line of %d cells", n)
		}
	}
}

// When no layout fits the height, the lowest that fits the width is used,
// fewer columns on a tie.
func TestLayoutHelpLowestFallback(t *testing.T) {
	entries := func(n int) []helpEntry {
		out := make([]helpEntry, n)
		for i := range out {
			out[i] = helpEntry{"k", "desc", true}
		}
		return out
	}
	// A is 6 lines; B and C are 2 each. Two columns ([A] [B, C]) and three
	// are both 6 lines tall.
	secs := []helpSection{{"A", entries(5)}, {"B", entries(1)}, {"C", entries(1)}}
	got := layoutHelp(secs, 200, 5)
	if first := ansi.Strip(got[0]); !strings.Contains(first, "── B") || strings.Contains(first, "── C") {
		t.Errorf("tie: first line %q, want two columns [A] [B, C]", first)
	}
	// With room for one column only, one column, however tall.
	if one := layoutHelp(secs, 14, 5); columnsOf(one) != 1 {
		t.Errorf("narrow: %d columns, want 1", columnsOf(one))
	}
	// Of equally tall splits with as many columns, the latest breaks win,
	// so the left column is the fuller one: [A, B] [C], not [A] [B, C].
	even := []helpSection{{"A", entries(1)}, {"B", entries(1)}, {"C", entries(1)}}
	if got := ansi.Strip(layoutHelp(even, 200, 7)[0]); !strings.Contains(got, "── A") || !strings.Contains(got, "── C") {
		t.Errorf("same-height tie: first line %q, want [A, B] [C]", got)
	}
	// Three columns win when they alone are lowest.
	secs = []helpSection{{"A", entries(3)}, {"B", entries(3)}, {"C", entries(3)}}
	if three := layoutHelp(secs, 200, 3); columnsOf(three) != 3 {
		t.Errorf("lowest: %d columns, want 3", columnsOf(three))
	}
}

// The fewest columns that fit win even when the lowest split of that many
// columns is too wide: column widths depend on which sections share one.
func TestLayoutHelpTriesEverySplit(t *testing.T) {
	wide := func(n int) []helpEntry {
		out := make([]helpEntry, n)
		for i := range out {
			out[i] = helpEntry{"k", strings.Repeat("w", 30), true}
		}
		return out
	}
	narrow := []helpEntry{{"k", "d", true}}
	// [A] [B, C, D] is the lowest two-column split (11 lines) but 76 cells
	// wide; [A, B] [C, D] is 14 lines and 48 wide. One column is 22 high.
	secs := []helpSection{{"A", wide(10)}, {"B", wide(1)}, {"C", narrow}, {"D", narrow}}
	got := layoutHelp(secs, 60, 16)
	first := ansi.Strip(got[0])
	if columnsOf(got) != 2 || !strings.Contains(first, "── A") || !strings.Contains(first, "── C") {
		t.Errorf("first line %q, want two columns [A, B] [C, D]", first)
	}
	checkSectionsWhole(t, got, secs)
	if d := strings.Split(helpDialog(secs, 60, 16), "\n"); len(d) > 16 || ansi.StringWidth(d[0]) > 60 {
		t.Errorf("dialog %d lines, %d cells: does not fit 60x16", len(d), ansi.StringWidth(d[0]))
	}
}

func TestHelpDialogWidths(t *testing.T) {
	secs := containersSections()
	// A relabeled, long description must not widen the dialog past maxW.
	secs[1].entries[0].desc = strings.Repeat("stop 12 containers ", 6)
	for _, w := range []int{40, 30, 10, 5, 4, 3, 1, 0, -1} {
		for _, h := range []int{0, 1, 3, 5, 21} {
			for _, l := range strings.Split(helpDialog(secs, w, h), "\n") {
				if n := ansi.StringWidth(l); n > max(w, 0) {
					t.Errorf("%dx%d: line of %d cells: %q", w, h, n, ansi.Strip(l))
				}
			}
		}
	}
	// layoutHelp does not cut lines (helpDialog does, checked above for
	// the same sizes), so at these sizes it is only checked not to panic.
	for _, sz := range []int{0, 1, 3, 5} {
		for _, h := range []int{0, 1, 3, 5} {
			_ = layoutHelp(secs, sz, h)
		}
	}
	if got := layoutHelp(nil, 80, 20); got != nil {
		t.Errorf("no sections: %q", got)
	}
}

// --- 3.4 helpView ---

func TestHelpViewBorder(t *testing.T) {
	m := helpModel(t, "containers", markHelpStub{helpStub{newListView("containers", row("c1", "web", "nginx", "Up")), containersKeyHelp()}})
	m.Update(uitest.KeyPress("?"))
	help := m.helpView()
	lines := strings.Split(ansi.Strip(help), "\n")
	if !strings.HasPrefix(lines[0], "╭─ help ") || !strings.HasSuffix(lines[0], "─╮") {
		t.Errorf("top edge %q", lines[0])
	}
	if last := lines[len(lines)-1]; !strings.HasSuffix(last, " ?   esc  close ─╯") || !strings.HasPrefix(last, "╰─") {
		t.Errorf("bottom edge %q", last)
	}
	width := ansi.StringWidth(lines[0])
	for i, l := range lines {
		if strings.Contains(l, "? or esc to close") {
			t.Errorf("line %d is the old close hint", i)
		}
		if n := ansi.StringWidth(l); n != width {
			t.Errorf("line %d is %d cells, the edge %d: %q", i, n, width, l)
		}
		if i > 0 && i < len(lines)-1 && (!strings.HasPrefix(l, "│ ") || !strings.HasSuffix(l, " │")) {
			t.Errorf("line %d lacks its sides: %q", i, l)
		}
	}
	// No style leaks into the right side.
	side := components.Styles.DialogBorder.Render("│")
	for _, l := range strings.Split(help, "\n")[1 : len(lines)-1] {
		if !strings.HasSuffix(l, ansi.ResetStyle+" "+side) {
			t.Errorf("inner line %q does not reset before its side", l)
			break
		}
	}
	if !regexp.MustCompile(regexp.QuoteMeta(components.Styles.FooterKey.Render("t")) + " +stats").MatchString(help) {
		t.Errorf("help lacks the t stats keycap:\n%q", help)
	}
}

// layoutHelp measures candidate splits with helpColumnWidths and draws only
// the chosen one with renderColumn, so the two must agree on every column.
func TestHelpColumnWidthsMatchesRender(t *testing.T) {
	secs := containersSections()
	secs[1].entries[0].desc = strings.Repeat("stop 12 containers ", 3)
	for n := 1; n <= len(secs); n++ {
		for _, starts := range helpSplits(len(secs), n) {
			for _, col := range helpRuns(secs, starts) {
				lines, want := renderColumn(col)
				if _, got := helpColumnWidths(col); got != want {
					t.Errorf("split %v: helpColumnWidths %d, renderColumn %d", starts, got, want)
				}
				for _, l := range lines {
					if w := ansi.StringWidth(l); w > want {
						t.Errorf("split %v: line of %d cells in a %d-cell column: %q", starts, w, want, ansi.Strip(l))
					}
				}
			}
		}
	}
}

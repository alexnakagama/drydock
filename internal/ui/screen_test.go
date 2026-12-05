package ui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/alexnakagama/drydock/internal/store"
	"github.com/alexnakagama/drydock/internal/ui/components"
	"github.com/alexnakagama/drydock/internal/ui/keys"
)

// tabLabels renders the resource tab strip's labels, joined by one space,
// as tabLayout joins them.
func (m *Model) tabLabels(short bool) string {
	return strings.Join(m.tabPills(short), " ")
}

// hints renders one footer hint per enabled binding that has help, as the
// footer's left part draws them.
func hints(bs []key.Binding) []string { return hintSlot(bs).hints }

// cells returns the cells [x, x+w) of the plain line l.
func cells(l string, x, w int) string { return ansi.Cut(l, x, x+w) }

// longWindow is a list view reporting a window of 20 of 100 rows, so a
// thumb is drawn on the track.
func longWindow() *windowView {
	return &windowView{scrollView: scrollView{detailView: detailView{crumbs: []string{"doc"}}}, first: 41, shown: 20, listed: 100}
}

// checkScreen checks h's screen geometry against what render draws: the
// tab strip, the content area (its cells hold the top view's lines), the
// track (its cells hold the frame's side or the thumb), the pane and the
// footer line are where the geometry says, and every region is on the
// screen.
func checkScreen(t *testing.T, h *harness) screen {
	t.Helper()
	s := h.m.screen()
	lines := h.plainLines()
	if len(lines) > h.m.height {
		t.Fatalf("screen has %d lines for a height of %d", len(lines), h.m.height)
	}
	at := func(y int) string {
		t.Helper()
		if y < 0 || y >= len(lines) {
			t.Fatalf("line %d is off the screen (%d lines)", y, len(lines))
		}
		return lines[y]
	}

	if s.tabs >= 0 {
		if got, want := at(s.tabs), ansi.Strip(h.m.tabsView()); got != want {
			t.Errorf("tabs line %d is %q, want the tab strip %q", s.tabs, got, want)
		}
	} else if h.m.showTabs() && h.m.height > 1 {
		t.Error("no tab line, but the tab strip is drawn")
	}

	if s.footer >= 0 {
		if s.footer != len(lines)-1 {
			t.Errorf("footer line %d, but the screen's last line is %d", s.footer, len(lines)-1)
		}
		if got, want := at(s.footer), ansi.Strip(h.m.footerView()); got != want {
			t.Errorf("footer line %d is %q, want %q", s.footer, got, want)
		}
	} else if got := lines[len(lines)-1]; len(lines) > 1 && got == ansi.Strip(h.m.footerView()) {
		t.Errorf("no footer line, but the last line %q is the footer", got)
	}

	cw, ch := h.m.contentSize()
	if s.content.w != cw || s.content.h != ch {
		t.Errorf("content %+v, want the content size %dx%d", s.content, cw, ch)
	}
	if !s.content.empty() {
		want := padLines(h.m.top().View(), s.content.w, s.content.h)
		for i := range s.content.h {
			got := cells(at(s.content.y+i), s.content.x, s.content.w)
			if w := ansi.Strip(want[i]); got != w {
				t.Errorf("content line %d (screen line %d) is %q, want %q", i, s.content.y+i, got, w)
			}
		}
	}

	switch s.body {
	case bodyFrame, bodyPane:
		if c := cells(at(s.content.y-1), s.content.x-1, 1); c != "╭" {
			t.Errorf("cell above and left of the content is %q, want the frame's corner", c)
		}
		if s.track.w != 1 || s.track.y != s.content.y || s.track.h != s.content.h {
			t.Errorf("track %+v, want one column level with the content %+v", s.track, s.content)
		}
		for i := range s.track.h {
			if c := cells(at(s.track.y+i), s.track.x, 1); c != "│" && c != "┃" {
				t.Errorf("track line %d holds %q, want │ or ┃", i, c)
			}
		}
	case bodyRule:
		if l := at(s.content.y - 1); l != strings.Repeat("─", h.m.width) {
			t.Errorf("line above the content is %q, want the rule", l)
		}
		fallthrough
	default:
		if !s.track.empty() {
			t.Errorf("track %+v without a frame", s.track)
		}
	}

	if s.body == bodyPane {
		lw, pw := h.m.paneWidths()
		if s.track.x != 1+lw || s.pane != (rect{2 + lw, s.content.y, pw, s.content.h}) {
			t.Errorf("track at %d and pane %+v, want the divider at %d and the pane beside it", s.track.x, s.pane, 1+lw)
		}
		if c := cells(at(s.pane.y), s.pane.x+s.pane.w, 1); c != "│" {
			t.Errorf("cell right of the pane is %q, want the frame's side", c)
		}
		_, pane := h.m.paneContent(s.pane.w, s.pane.h)
		for i := range s.pane.h {
			if got, want := cells(at(s.pane.y+i), s.pane.x, s.pane.w), ansi.Strip(pane[i]); got != want {
				t.Errorf("pane line %d is %q, want %q", i, got, want)
			}
		}
	} else if !s.pane.empty() {
		t.Errorf("pane %+v while it is not shown", s.pane)
	}
	return s
}

// Spec-free check of the screen geometry against the goldens' layouts and
// the layouts without a frame or tabs.
func TestScreenGeometry(t *testing.T) {
	for _, tc := range []struct {
		name          string
		width, height int
		pane          bool // a pane harness with the pane on
		push          func() View
		body          bodyKind
		tabs, footer  int
		content       rect
		thumb         bool
	}{
		{name: "80x24", width: 80, height: 24, body: bodyFrame, tabs: 1, footer: 23, content: rect{1, 3, 78, 19}},
		{name: "100x30", width: 100, height: 30, body: bodyFrame, tabs: 1, footer: 29, content: rect{1, 3, 98, 25}},
		{name: "100x30 long list", width: 100, height: 30, push: func() View { return longWindow() },
			body: bodyFrame, tabs: 1, footer: 29, content: rect{1, 3, 98, 25}, thumb: true},
		{name: "140x30", width: 140, height: 30, pane: true, body: bodyPane, tabs: 1, footer: 29, content: rect{1, 3, 98, 25}},
		{name: "160x30", width: 160, height: 30, pane: true, body: bodyPane, tabs: 1, footer: 29, content: rect{1, 3, 98, 25}},
		{name: "160x30 long list", width: 160, height: 30, pane: true, push: func() View { return windowPane{longWindow()} },
			body: bodyPane, tabs: 1, footer: 29, content: rect{1, 3, 98, 25}, thumb: true},
		{name: "39x24", width: 39, height: 24, body: bodyRule, tabs: 1, footer: 23, content: rect{0, 3, 39, 20}},
		{name: "100x11", width: 100, height: 11, body: bodyBare, tabs: 1, footer: 10, content: rect{0, 2, 100, 8}},
		{name: "80x4", width: 80, height: 4, body: bodyBare, tabs: -1, footer: 3, content: rect{0, 1, 80, 2}},
		{name: "80x2", width: 80, height: 2, body: bodyBare, tabs: -1, footer: 1, content: rect{0, 1, 80, 0}},
		{name: "80x1", width: 80, height: 1, body: bodyBare, tabs: -1, footer: -1, content: rect{0, 1, 80, 0}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var h *harness
			if tc.pane {
				h = newPaneHarness(t, tc.width, tc.height, true).harness
			} else {
				h = newHarness(t)
				h.update(tea.WindowSizeMsg{Width: tc.width, Height: tc.height})
			}
			if tc.push != nil {
				h.send(Push(tc.push()))
			}
			s := checkScreen(t, h)
			if s.body != tc.body || s.tabs != tc.tabs || s.footer != tc.footer || s.content != tc.content {
				t.Errorf("screen %+v, want body %d, tabs %d, footer %d, content %+v", s, tc.body, tc.tabs, tc.footer, tc.content)
			}
			thumb := false
			for i := range s.track.h {
				thumb = thumb || cells(h.plainLines()[s.track.y+i], s.track.x, 1) == "┃"
			}
			if thumb != tc.thumb {
				t.Errorf("thumb on the track %v, want %v", thumb, tc.thumb)
			}
		})
	}
}

// Every size from the smallest up keeps the geometry in step with render,
// across the thresholds for the tabs, the rule, the frame and the pane.
func TestScreenGeometrySweep(t *testing.T) {
	for _, width := range []int{1, 10, 39, 40, 100, 138, 139, 160} {
		for height := 1; height <= 14; height++ {
			t.Run(fmt.Sprintf("%dx%d", width, height), func(t *testing.T) {
				h := newPaneHarness(t, width, height, true).harness
				checkScreen(t, h)
			})
		}
	}
}

// While render draws nothing, every region is absent.
func TestScreenGeometryBlank(t *testing.T) {
	for _, tc := range []struct {
		name string
		set  func(h *harness)
	}{
		{"zero width", func(h *harness) { h.update(tea.WindowSizeMsg{Width: 0, Height: 30}) }},
		{"zero height", func(h *harness) { h.update(tea.WindowSizeMsg{Width: 100, Height: 0}) }},
		{"quitting", func(h *harness) { h.press("q") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			tc.set(h)
			s := h.m.screen()
			if s.tabs != -1 || s.footer != -1 || !s.content.empty() || !s.track.empty() || !s.pane.empty() {
				t.Errorf("screen %+v, want every region absent", s)
			}
			if r := h.m.render(); r != "" {
				t.Errorf("render drew %q", r)
			}
		})
	}
}

func TestRectContains(t *testing.T) {
	r := rect{2, 3, 4, 2}
	for _, tc := range []struct {
		x, y int
		want bool
	}{
		{2, 3, true}, {5, 4, true}, {1, 3, false}, {6, 3, false}, {2, 2, false}, {2, 5, false},
	} {
		if got := r.contains(tc.x, tc.y); got != tc.want {
			t.Errorf("%+v contains (%d, %d) = %v, want %v", r, tc.x, tc.y, got, tc.want)
		}
	}
	if (rect{0, 0, 0, 5}).contains(0, 0) || (rect{0, 0, 5, 0}).contains(0, 0) {
		t.Error("an empty rect contains a cell")
	}
}

// The harness's tab labels once a snapshot has loaded.
var (
	fullTabLabels  = []string{"1 containers (12)", "2 images (34)", "3 volumes (5)", "4 projects (3)", "5 networks (6)"}
	shortTabLabels = []string{"1 co (12)", "2 im (34)", "3 vol (5)", "4 pr (3)", "5 net (6)"}
)

// checkTabHits checks h's tab hits against the tab line drawn: they are in
// order with distinct resources, the first starts after the line's leading
// space, each holds its tab's label (or, for the last one when the strip is
// cut, a prefix of it followed by the ellipsis), and the cell between two
// hits is the space joining them. It returns the plain text of each hit.
func checkTabHits(t *testing.T, h *harness, labels []string) []string {
	t.Helper()
	s := h.m.screen()
	hits := h.m.tabHits()
	if s.tabs < 0 {
		if hits != nil {
			t.Errorf("tab hits %v with no tab line", hits)
		}
		return nil
	}
	line := h.plainLines()[s.tabs]
	var texts []string
	for i, hit := range hits {
		if hit.idx != i {
			t.Errorf("hit %d is for resource %d", i, hit.idx)
		}
		if hit.x0 >= hit.x1 || hit.x1 > h.m.width {
			t.Fatalf("hit %d %+v has no cells or is off the line", i, hit)
		}
		text := cells(line, hit.x0, hit.x1-hit.x0)
		texts = append(texts, text)
		label := strings.TrimSpace(text)
		if cut, ok := strings.CutSuffix(label, "…"); ok && i == len(hits)-1 {
			if !strings.HasPrefix(labels[i], strings.TrimSpace(cut)) {
				t.Errorf("cut hit %d holds %q, want a prefix of %q", i, text, labels[i])
			}
		} else if text != " "+labels[i]+" " {
			t.Errorf("hit %d holds %q, want the pill %q", i, text, " "+labels[i]+" ")
		}
		switch {
		case i == 0 && hit.x0 != 1:
			t.Errorf("first hit starts at %d, want 1, after the leading space", hit.x0)
		case i > 0 && hit.x0 != hits[i-1].x1+1:
			t.Errorf("hit %d starts at %d, want one cell after hit %d (%d)", i, hit.x0, i-1, hits[i-1].x1)
		case i > 0 && cells(line, hit.x0-1, 1) != " ":
			t.Errorf("the cell before hit %d is %q, want the joining space", i, cells(line, hit.x0-1, 1))
		}
	}
	// No tab is drawn without a hit: outside the hits, the line holds only
	// spaces, the position while no frame is drawn, and an ellipsis that
	// stands for no tab (a cut on a joining space, or one that leaves only
	// the ellipsis).
	rest := line
	for _, hit := range hits {
		rest = cells(rest, 0, hit.x0) + strings.Repeat(" ", hit.x1-hit.x0) + cells(rest, hit.x1, h.m.width)
	}
	rest = strings.TrimSpace(rest)
	if pos := h.m.positionText(); !h.m.showFrame() && pos != "" {
		if cut, ok := strings.CutSuffix(rest, "…"); ok && len(hits) == 0 && strings.HasPrefix(pos, cut) {
			rest = "" // too narrow for any tab: the position alone, cut
		}
		rest = strings.TrimSpace(strings.TrimSuffix(rest, pos))
	}
	if rest == "…" && len(hits) > 0 {
		// The ellipsis stands for no tab only when it takes the joining
		// space after the last hit, or the next pill's first cell (which
		// then shows nothing else); one after more of a pill's cells stands
		// for that pill, which then needs a hit.
		last := hits[len(hits)-1]
		if cells(line, last.x1, 1) != "…" && cells(line, last.x1+1, 1) != "…" {
			t.Errorf("tab line %q: the ellipsis is not right after the last hit %+v", line, last)
		}
	}
	if rest != "" && rest != "…" {
		t.Errorf("tab line %q: %q is drawn outside every hit %v", line, rest, hits)
	}
	return texts
}

// Spec "Click switches resources" geometry: each tab's cells hold its label
// at full and short labels, and a cut strip keeps the cells it shows.
func TestTabHits(t *testing.T) {
	for _, tc := range []struct {
		name          string
		width, height int
		labels        []string
		n             int    // hits
		last          string // the last hit's text
	}{
		{"full labels", 100, 30, fullTabLabels, 5, " 5 networks (6) "},
		{"short labels", 80, 24, shortTabLabels, 5, " 5 net (6) "},
		// At 50 columns the frame's strip gets 49 cells, and the short
		// labels take 58: 48 are shown before the ellipsis, the first cell
		// of `5 net (6)`'s pill among them.
		{"cut in the last pill's padding", 50, 24, shortTabLabels, 5, " …"},
		// 46 cells: 45 are shown, so the ellipsis takes the last cell of
		// `4 pr (3)`'s pill, and the fifth is gone.
		{"cut inside a pill", 47, 24, shortTabLabels, 4, " 4 pr (3)…"},
		// 47 cells: the cut lands on the space after `4 pr (3)`, whose
		// pill is whole; the ellipsis belongs to no tab.
		{"cut on the joining space", 48, 24, shortTabLabels, 4, " 4 pr (3) "},
		// No frame: the position takes the right of the line.
		{"beside the position", 39, 24, shortTabLabels, 3, " 3 vol (…"},
		{"no tab line", 80, 4, shortTabLabels, 0, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			h.update(tea.WindowSizeMsg{Width: tc.width, Height: tc.height})
			h.loaded()
			texts := checkTabHits(t, h, tc.labels)
			if len(texts) != tc.n {
				t.Fatalf("%d hits %q, want %d", len(texts), texts, tc.n)
			}
			if tc.n > 0 && texts[tc.n-1] != tc.last {
				t.Errorf("last hit %q, want %q", texts[tc.n-1], tc.last)
			}
			if tc.n > 0 && !h.m.showFrame() {
				pos := h.m.positionText()
				if pos == "" {
					t.Fatal("setup: no position beside the tabs")
				}
				line := h.plainLines()[h.m.screen().tabs]
				at := strings.Index(line, pos)
				if hits := h.m.tabHits(); at < 0 || hits[len(hits)-1].x1 > ansi.StringWidth(line[:at])-1 {
					t.Errorf("tab hits %v reach the position %q in %q", hits, pos, line)
				}
			}
		})
	}
}

// Every width keeps the tab hits in step with the strip drawn.
func TestTabHitsSweep(t *testing.T) {
	for width := 1; width <= 110; width++ {
		h := newHarness(t)
		h.update(tea.WindowSizeMsg{Width: width, Height: 24})
		h.loaded()
		labels := fullTabLabels
		if l := h.plainLines()[1]; !strings.Contains(l, "containers") {
			labels = shortTabLabels
		}
		checkTabHits(t, h, labels)
	}
}

// footerHintTexts maps each key a footer hint can stand for in h's current
// view to the plain texts of the hints for it: the view's hints, the
// global, input and help overlay groups, and `? more`.
func footerHintTexts(h *harness) map[string][]string {
	closeHelp := keys.Global.Back
	closeHelp.SetHelp("esc", "close")
	menuRun, menuClose := components.MenuKeys()
	bs := append(slices.Clone(h.m.top().KeyHelp()),
		keys.Global.Command, keys.Global.Menu, keys.Global.Help, keys.Global.Quit, moreHint,
		menuRun, menuClose,
		keys.Input.Submit, keys.Input.Cancel, closeHelp)
	out := map[string][]string{}
	for _, b := range bs {
		if t := ansi.Strip(hint(b)); t != "" {
			k := bindingKey(b)
			out[k] = append(out[k], t)
		}
	}
	return out
}

// checkFooterHits checks h's footer hits against the footer line drawn:
// they are on the screen's footer line, in order and apart, each holds a
// whole hint for its key, and every cell of the line outside them and
// outside free (the status or the command bar's input) is blank, so no
// drawn hint is without a hit. No hit overlaps free.
func checkFooterHits(t *testing.T, h *harness, free rect) []footerHit {
	t.Helper()
	s := h.m.screen()
	line, hits := h.m.footerLayout()
	if s.footer < 0 {
		t.Fatal("no footer line")
	}
	plain := h.plainLines()[s.footer]
	if plain != ansi.Strip(line) {
		t.Fatalf("footer line %q, footerLayout %q", plain, ansi.Strip(line))
	}
	texts := footerHintTexts(h)
	rest := []rune(plain)
	if len(rest) != h.m.width {
		t.Fatalf("footer line %q is not one rune per cell", plain)
	}
	blank := func(x0, x1 int) {
		for x := max(x0, 0); x < min(x1, len(rest)); x++ {
			rest[x] = ' '
		}
	}
	blank(free.x, free.x+free.w)
	for i, hit := range hits {
		if hit.x0 < 1 || hit.x1 > h.m.width-1 || hit.x0 >= hit.x1 {
			t.Errorf("hit %+v is off the line's inner cells", hit)
			continue
		}
		if i > 0 && hit.x0 <= hits[i-1].x1 {
			t.Errorf("hit %+v is not apart from and after %+v", hit, hits[i-1])
		}
		if free.w > 0 && hit.x0 < free.x+free.w && hit.x1 > free.x {
			t.Errorf("hit %+v overlaps %+v, which has none", hit, free)
		}
		got := cells(plain, hit.x0, hit.x1-hit.x0)
		if !slices.Contains(texts[hit.key], got) {
			t.Errorf("hit %+v holds %q, want one of the hints for %q: %q", hit, got, hit.key, texts[hit.key])
		}
		blank(hit.x0, hit.x1)
	}
	if r := string(rest); strings.TrimSpace(r) != "" {
		t.Errorf("footer %q: %q is drawn outside every hit", plain, strings.TrimSpace(r))
	}
	return hits
}

func hitKeys(hits []footerHit) []string {
	out := make([]string, len(hits))
	for i, h := range hits {
		out[i] = h.key
	}
	return out
}

// Spec "Click runs a footer hint" geometry: in every mode, each hint drawn
// in the footer has a hit holding it, carrying its key, and the status and
// the command bar's input have none.
func TestFooterHits(t *testing.T) {
	for _, width := range []int{80, 160} {
		for _, tc := range []struct {
			name string
			set  func(h *harness)
			free func(h *harness) rect // where no hit may be
			want []string              // the hits' keys, left to right
		}{
			{"normal", func(*harness) {}, nil, []string{"l", "d", "/", ":", ".", "?", "q"}},
			{"help open", func(h *harness) { h.press("?") }, nil, []string{"?", "esc"}},
			{"input focused", func(h *harness) { h.press("/") }, nil, []string{"enter", "esc"}},
			{"command bar", func(h *harness) { h.press(":"); h.typeText("co") }, func(h *harness) rect {
				room, _ := commandRoom(h.m.width, inputGroup())
				return rect{1, 0, room, 1}
			}, []string{"enter", "esc"}},
			{"status shown", func(h *harness) { h.send(Success("stop web: done")) }, func(h *harness) rect {
				return rect{1, 0, ansi.StringWidth(h.m.statusText()), 1}
			}, []string{":", ".", "?", "q"}},
			{"status over the line", func(h *harness) { h.send(Error(strings.Repeat("e", 200))) }, func(h *harness) rect {
				return rect{0, 0, h.m.width, 1}
			}, []string{}},
			{"status with the input focused", func(h *harness) { h.press("/"); h.send(Error("boom")) }, func(h *harness) rect {
				return rect{1, 0, ansi.StringWidth(h.m.statusText()), 1}
			}, []string{"enter", "esc"}},
		} {
			t.Run(fmt.Sprintf("%s at %d", tc.name, width), func(t *testing.T) {
				h := newHarness(t)
				h.update(tea.WindowSizeMsg{Width: width, Height: 24})
				tc.set(h)
				var free rect
				if tc.free != nil {
					free = tc.free(h)
				}
				hits := checkFooterHits(t, h, free)
				if got := hitKeys(hits); !slices.Equal(got, tc.want) {
					t.Errorf("hit keys %q, want %q", got, tc.want)
				}
			})
		}
	}
}

// Spec "Dropped hint": while `: command` is left out of the footer, no hit
// stands for `:`. `? more` stands for `?`.
func TestFooterHitsDropped(t *testing.T) {
	for _, tc := range []struct {
		width int
		want  []string
	}{
		{30, []string{".", "?"}},
		{12, []string{"?"}},
		{9, []string{}},
	} {
		t.Run(fmt.Sprint(tc.width), func(t *testing.T) {
			h := newHarness(t)
			h.update(tea.WindowSizeMsg{Width: tc.width, Height: 24})
			hits := checkFooterHits(t, h, rect{})
			if got := hitKeys(hits); !slices.Equal(got, tc.want) {
				t.Errorf("hit keys %q, want %q", got, tc.want)
			}
			if f := h.footerLine(); strings.Contains(f, " :  command") {
				t.Errorf("footer %q shows : command", f)
			}
		})
	}
}

// Every width keeps the footer hits in step with the line drawn, in the
// normal mode and with the help overlay open.
func TestFooterHitsSweep(t *testing.T) {
	for width := 1; width <= 170; width++ {
		for _, help := range []bool{false, true} {
			h := newHarness(t)
			h.update(tea.WindowSizeMsg{Width: width, Height: 24})
			if help {
				h.press("?")
			}
			checkFooterHits(t, h, rect{})
		}
	}
}

// A hint with no key is drawn but has no hit, and does not shift the hits
// of those after it. (A binding with no keys is disabled, so it is never
// drawn; layoutFooter's callers may still pass a hint without a key.)
func TestLayoutFooterHitsWithoutKeys(t *testing.T) {
	keyless := key.NewBinding(key.WithKeys("~"), key.WithHelp("~", "nothing"))
	left := hintSlot([]key.Binding{keyLogs, keyless, keyDelete})
	left.keys[1] = ""
	for _, tc := range []struct {
		name string
		left leftSlot
		want []string
	}{
		{"empty key", left, []string{"l", "d", ":", ".", "?", "q"}},
		{"fewer keys than hints", leftSlot{kind: leftHints, hints: left.hints, keys: []string{"l"}}, []string{"l", ":", ".", "?", "q"}},
	} {
		line, hits := layoutFooter(100, tc.left, globalGroup())
		plain := ansi.Strip(line)
		if !strings.HasPrefix(plain, "  l  logs   ~  nothing   d  delete ") {
			t.Fatalf("%s: footer %q, want every hint drawn", tc.name, plain)
		}
		if got := hitKeys(hits); !slices.Equal(got, tc.want) {
			t.Errorf("%s: hit keys %q, want %q", tc.name, got, tc.want)
		}
		for _, hit := range hits {
			if got, want := strings.TrimSpace(cells(plain, hit.x0, hit.x1-hit.x0)), map[string]string{
				"l": "l  logs", "d": "d  delete", ":": ":  command", ".": ".  actions", "?": "?  help", "q": "q  quit",
			}[hit.key]; got != want {
				t.Errorf("%s: %q's hit holds %q, want %q", tc.name, hit.key, got, want)
			}
		}
	}
}

// Wide characters: a pill cut inside a two-cell character keeps the cells
// before it and the ellipsis, as components.Fit draws them, at every width.
func TestTabHitsWide(t *testing.T) {
	names := []string{"コンテナ", "イメージ", "ボリューム"}
	labels := make([]string, len(names))
	var rs []Resource
	for i, n := range names {
		labels[i] = fmt.Sprintf("%d %s", i+1, n)
		rs = append(rs, Resource{Name: n, New: func(store.Snapshot) View { return newListView(n, row("a", "x", "y", "z")) }})
	}
	sawWideCut := false
	for width := 1; width <= 60; width++ {
		h := &harness{t: t, m: New(rs, names[0])}
		h.update(tea.WindowSizeMsg{Width: width, Height: 24})
		texts := checkTabHits(t, h, labels)
		if n := len(texts); n > 0 && strings.HasSuffix(texts[n-1], "…") {
			cut := strings.TrimSuffix(strings.TrimSpace(texts[n-1]), "…")
			sawWideCut = sawWideCut || (cut != "" && ansi.StringWidth(texts[n-1]) < ansi.StringWidth(" "+labels[n-1]+" ") &&
				h.m.tabHits()[n-1].x1 < 1+ansi.StringWidth(h.m.tabLabels(false)) &&
				cells(h.plainLines()[1], h.m.tabHits()[n-1].x1, 1) == " ")
		}
	}
	if !sawWideCut {
		t.Error("no width cut a pill inside a wide character")
	}
}

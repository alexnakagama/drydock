package ui

import (
	"bytes"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"

	"github.com/alexnakagama/drydock/internal/store"
	"github.com/alexnakagama/drydock/internal/ui/components"
	"github.com/alexnakagama/drydock/internal/ui/keys"
)

// sizedList is a list view that records every width SetSize gives it.
type sizedList struct {
	*listView
	widths []int
}

func (v *sizedList) SetSize(w, h int) {
	v.widths = append(v.widths, w)
	v.listView.SetSize(w, h)
}

func (v *sizedList) lastWidth() int {
	if len(v.widths) == 0 {
		return -1
	}
	return v.widths[len(v.widths)-1]
}

// paneView is a sizedList that describes its selected row in the detail
// pane: its name as the title, and its image and status.
type paneView struct{ *sizedList }

func newPaneView(name string, rows ...components.Row) *paneView {
	return &paneView{&sizedList{listView: newListView(name, rows...)}}
}

func (v *paneView) Detail() (string, []components.DetailSection, bool) {
	r, ok := v.table.Selected()
	if !ok {
		return "", nil, false
	}
	return r.Cells[0], []components.DetailSection{{Title: "Container", Fields: []components.DetailField{
		{Label: "IMAGE", Values: []components.DetailValue{components.PlainValue(r.Cells[1])}},
		{Label: "STATUS", Values: []components.DetailValue{components.TonedValue(r.Cells[2], components.ToneGood)}},
	}}}, true
}

func (v *detailView) lastWidth() int { return v.w }

var (
	_ Detailer = (*paneView)(nil)
	_ View     = (*sizedList)(nil)
)

// widthRecorder is a test view that reports the last width it was given.
type widthRecorder interface{ lastWidth() int }

// paneHarness is a harness whose containers and volumes views are
// Detailers (volumes has no rows) and whose images view is not. toggles
// records every call of the WithDetailPane callback.
type paneHarness struct {
	*harness
	toggles []bool
}

// newPaneHarness returns a paneHarness at width x height on containers,
// connected, with the pane turned on if shown.
func newPaneHarness(t *testing.T, width, height int, shown bool) *paneHarness {
	t.Helper()
	ph := &paneHarness{harness: &harness{t: t, views: map[string][]*listView{}}}
	h := ph.harness
	pane := func(name string, rows ...components.Row) func(store.Snapshot) View {
		return func(store.Snapshot) View {
			v := newPaneView(name, rows...)
			h.views[name] = append(h.views[name], v.listView)
			return v
		}
	}
	h.m = New([]Resource{
		{Name: "containers", Aliases: []string{"co"}, New: pane("containers",
			row("c1", "db", "postgres:16", "Up 2 hours"),
			row("c2", "web", "nginx:1.27", "Up 5 minutes"),
			row("c3", "worker", "alpine", "Exited (0)"),
		)},
		{Name: "images", Aliases: []string{"im"}, New: func(store.Snapshot) View {
			v := &sizedList{listView: newListView("images", row("i1", "nginx:1.27", "sha256:abc", "180MB"))}
			h.views["images"] = append(h.views["images"], v.listView)
			return v
		}},
		{Name: "volumes", Aliases: []string{"vol"}, New: pane("volumes")},
	}, "containers", WithDetailPane(shown, func(on bool) tea.Cmd {
		ph.toggles = append(ph.toggles, on)
		return nil
	}))
	h.m.after = func(d time.Duration, fn func(time.Time) tea.Msg) tea.Cmd {
		h.timers = append(h.timers, timer{d: d, fn: fn})
		return nil
	}
	h.send(h.m.Init())
	h.update(tea.WindowSizeMsg{Width: width, Height: height})
	h.update(store.ConnectionMsg{State: store.StateConnected})
	return ph
}

// checkTopWidth fails unless the top view was last sized to contentSize.
func (h *harness) checkTopWidth(step string) {
	h.t.Helper()
	want, _ := h.m.contentSize()
	r, ok := h.m.top().(widthRecorder)
	if !ok {
		h.t.Fatalf("%s: top view %T records no width", step, h.m.top())
	}
	if got := r.lastWidth(); got != want {
		h.t.Errorf("%s: top view sized to width %d, contentSize %d", step, got, want)
	}
}

// --- 4.1 ---

// Without WithDetailPane the pane starts off, and `v` toggles it without
// anything to save.
func TestDetailPaneOffByDefault(t *testing.T) {
	m := New([]Resource{{Name: "containers", New: func(store.Snapshot) View {
		return newPaneView("containers", row("c1", "web", "nginx", "Up"))
	}}}, "containers")
	m.Update(tea.WindowSizeMsg{Width: 160, Height: 30})
	if m.paneShown() {
		t.Fatal("pane shown without WithDetailPane")
	}
	if w, _ := m.contentSize(); w != 158 {
		t.Errorf("content width %d, want 158", w)
	}
	_, cmd := m.Update(tea.KeyPressMsg{Code: 'v', Text: "v"})
	if !m.paneShown() {
		t.Error("v did not turn the pane on")
	}
	if cmd != nil {
		t.Error("toggling without a callback returned a command")
	}
}

// --- 4.2 ---

// Spec "Detail pane width" and "Terminal too narrow".
func TestDetailPaneGeometry(t *testing.T) {
	for _, tc := range []struct {
		width      int
		shown      bool
		list, pane int
	}{
		{138, false, 136, 0},
		{139, true, 98, 38},
		{160, true, 98, 59},
		{200, true, 137, 60},
	} {
		h := newPaneHarness(t, tc.width, 30, true)
		if got := h.m.paneShown(); got != tc.shown {
			t.Errorf("width %d: paneShown %v, want %v", tc.width, got, tc.shown)
			continue
		}
		cw, _ := h.m.contentSize()
		if cw != tc.list {
			t.Errorf("width %d: content width %d, want %d", tc.width, cw, tc.list)
		}
		if !tc.shown {
			continue
		}
		lw, pw := h.m.paneWidths()
		if lw != tc.list || pw != tc.pane {
			t.Errorf("width %d: list %d, pane %d, want %d, %d", tc.width, lw, pw, tc.list, tc.pane)
		}
		if lw+pw+3 != tc.width {
			t.Errorf("width %d: list %d + pane %d + 3 borders is not the width", tc.width, lw, pw)
		}
		h.checkTopWidth("start")
	}
	if minPaneTermWidth != 139 {
		t.Errorf("minPaneTermWidth %d, want 139", minPaneTermWidth)
	}
}

// Spec "No frame": a wide but short terminal draws neither.
func TestDetailPaneNeedsFrame(t *testing.T) {
	h := newPaneHarness(t, 160, 11, true)
	if h.m.paneShown() {
		t.Error("pane shown without a frame")
	}
	if w, _ := h.m.contentSize(); w != 160 {
		t.Errorf("content width %d, want 160", w)
	}
	if s := h.screen(); strings.ContainsAny(s, "┬┴") {
		t.Errorf("screen shows a divider:\n%s", s)
	}
	h.checkTopWidth("short terminal")
}

// Every change of the top view, of the setting or of the terminal size
// leaves the top view sized to contentSize, with and without the pane.
func TestDetailPaneSizesFollowTop(t *testing.T) {
	h := newPaneHarness(t, 160, 30, true)
	h.checkTopWidth("start")
	if w, _ := h.m.contentSize(); w != 98 {
		t.Fatalf("setup: content width %d, want 98", w)
	}

	h.press("l") // logs: no pane
	if _, ok := h.top().(*detailView); !ok {
		t.Fatalf("setup: top %T, want the logs view", h.top())
	}
	h.checkTopWidth("push a non-Detailer over a Detailer")
	if w, _ := h.m.contentSize(); w != 158 {
		t.Errorf("logs content width %d, want 158", w)
	}

	h.update(tea.WindowSizeMsg{Width: 200, Height: 30})
	h.checkTopWidth("resize under logs")
	// The containers view below was sized for its own turn on top.
	if got := h.m.stack[0].view.(widthRecorder).lastWidth(); got != 137 {
		t.Errorf("containers under logs sized to %d, want 137", got)
	}

	h.press("esc")
	h.checkTopWidth("pop to a Detailer")
	h.press("v")
	h.checkTopWidth("toggle off")
	h.press("v")
	h.checkTopWidth("toggle on")

	h.press("2") // images: replace with a non-Detailer
	h.checkTopWidth("replace by a non-Detailer")
	if w, _ := h.m.contentSize(); w != 198 {
		t.Errorf("images content width %d, want 198", w)
	}
	h.send(Push(newPaneView("drill", row("c2", "web", "nginx:1.27", "Up"))))
	h.checkTopWidth("push a Detailer over a non-Detailer")
	if !h.m.paneShown() {
		t.Error("no pane beside a pushed Detailer")
	}
	h.press("esc")
	h.checkTopWidth("pop to a non-Detailer")

	h.press("1") // containers again: replace with a Detailer, pane on
	h.checkTopWidth("replace by a Detailer")
	h.press(":")
	h.typeText("volumes")
	h.press("enter")
	h.checkTopWidth("replace from the command bar")
	if !h.m.paneShown() {
		t.Error("no pane beside the volumes view")
	}

	h.update(tea.WindowSizeMsg{Width: 139, Height: 30})
	h.checkTopWidth("resize to the narrowest split")
	h.update(tea.WindowSizeMsg{Width: 138, Height: 30})
	h.checkTopWidth("resize below the split")
}

// --- 4.3 ---

// plainLines returns the plain lines of the screen.
func (h *harness) plainLines() []string { return strings.Split(h.screen(), "\n") }

// runeAt returns the cell at index i of a plain line of single-cell runes.
func runeAt(l string, i int) string {
	r := []rune(l)
	if i < 0 || i >= len(r) {
		return ""
	}
	return string(r[i])
}

// Spec "Detail pane borders": the divider joins both edges, every line is
// exactly the terminal's width, and the outer sides are the plain border.
func TestDetailPaneFrameWidths(t *testing.T) {
	for _, width := range []int{139, 160, 200} {
		h := newPaneHarness(t, width, 30, true)
		h.press("j") // select web
		for i, l := range strings.Split(h.m.render(), "\n") {
			if w := ansi.StringWidth(l); w != width {
				t.Errorf("width %d: line %d is %d cells wide", width, i+1, w)
			}
		}
		lw, _ := h.m.paneWidths()
		div := lw + 1
		ls := h.plainLines()
		top, bottom := ls[2], ls[len(ls)-2]
		if !strings.HasPrefix(top, "╭─ containers ") || runeAt(top, div) != "┬" || !strings.HasSuffix(top, "─╮") {
			t.Errorf("width %d: top edge %q, want the title, ┬ at %d and ╮", width, top, div)
		}
		if !strings.Contains(top, " 2/3 ─┬─ web ─") {
			t.Errorf("width %d: top edge %q, want the position next to ┬, then the pane title", width, top)
		}
		if !strings.HasPrefix(bottom, "╰─") || runeAt(bottom, div) != "┴" || !strings.HasSuffix(bottom, "─╯") {
			t.Errorf("width %d: bottom edge %q, want ┴ at %d", width, bottom, div)
		}
		for i, l := range ls[3 : len(ls)-2] {
			if runeAt(l, 0) != "│" || runeAt(l, div) != "│" || runeAt(l, width-1) != "│" {
				t.Errorf("width %d: content line %d %q lacks a side or the divider", width, i+1, l)
			}
		}
		if s := h.screen(); !strings.Contains(s, "IMAGE   nginx:1.27") || !strings.Contains(s, "── Container ─") {
			t.Errorf("width %d: pane does not show web's details:\n%s", width, s)
		}

		// An overlay may cover the pane; every line keeps its width.
		h.press("?")
		for i, l := range strings.Split(h.m.render(), "\n") {
			if w := ansi.StringWidth(l); w != width {
				t.Errorf("width %d, help open: line %d is %d cells wide", width, i+1, w)
			}
		}
	}
}

// Spec "Detail view on top" and "Back to the list".
func TestDetailPaneOnlyBesideDetailers(t *testing.T) {
	h := newPaneHarness(t, 160, 30, true)
	h.press("l")
	if s := h.screen(); strings.ContainsAny(s, "┬┴") {
		t.Errorf("logs view drawn with a pane:\n%s", s)
	}
	h.press("esc")
	if s := h.screen(); !strings.Contains(s, "┬") || !strings.Contains(s, "┴") {
		t.Errorf("containers view drawn without the pane after closing logs:\n%s", s)
	}
}

// Spec "Long name" and "No selection".
func TestDetailPaneTitle(t *testing.T) {
	h := newPaneHarness(t, 160, 30, true)
	long := strings.Repeat("x", 80)
	h.send(Push(newPaneView("drill", row("c9", long+"\x1b[31m", "img", "Up"))))
	top := h.plainLines()[2]
	_, after, ok := strings.Cut(top, "┬")
	if !ok || !strings.HasPrefix(after, "─ xxx") || !strings.Contains(after, "… ─") || !strings.HasSuffix(after, "─╮") {
		t.Errorf("pane edge %q, want the name cut with … and the edge ending in ╮", after)
	}
	if raw := h.m.render(); strings.Contains(raw, "\x1b[31m") {
		t.Error("the pane title's escape sequence reached the screen")
	}

	h.press("esc", "3") // volumes: no rows
	ls := h.plainLines()
	_, after, _ = strings.Cut(ls[2], "┬")
	if strings.Trim(after, "─╮") != "" {
		t.Errorf("pane edge %q, want no title", after)
	}
	lw, _ := h.m.paneWidths()
	if pane := string([]rune(ls[3])[lw+2:]); !strings.HasPrefix(pane, " Nothing selected ") {
		t.Errorf("first pane line %q, want Nothing selected", pane)
	}
	if !strings.Contains(h.m.render(), components.Styles.DetailNote.Render(noSelection)) {
		t.Error("Nothing selected is not muted")
	}
}

// Spec "Without color" (Detail pane borders).
func TestDetailPaneNoColor(t *testing.T) {
	prof := colorprofile.Env([]string{"NO_COLOR=1", "TERM=xterm-256color"})
	if prof > colorprofile.Ascii {
		t.Fatalf("NO_COLOR gives profile %v, want Ascii or less", prof)
	}
	h := newPaneHarness(t, 160, 30, true)
	h.send(Push(windowPane{&windowView{
		scrollView: scrollView{detailView: detailView{crumbs: []string{"doc"}}},
		first:      1, shown: 20, listed: 40,
	}}))
	var buf bytes.Buffer
	w := &colorprofile.Writer{Forward: &buf, Profile: prof}
	if _, err := w.Write([]byte(h.m.render())); err != nil {
		t.Fatal(err)
	}
	got := buf.String()
	if strings.Contains(got, "\x1b[38") || strings.Contains(got, "\x1b[48") {
		t.Error("no-color output carries color escapes")
	}
	ls := strings.Split(ansi.Strip(got), "\n")
	lw, _ := h.m.paneWidths()
	if runeAt(ls[2], lw+1) != "┬" || runeAt(ls[len(ls)-2], lw+1) != "┴" {
		t.Errorf("no-color frame lacks the divider's joints:\n%s", strings.Join(ls, "\n"))
	}
	// The thumb stays apart from the divider by its glyph alone.
	_, ch := h.m.contentSize()
	top, size := thumb(ch, 1, 20, 40)
	for i, l := range ls[3 : 3+ch] {
		want := "│"
		if i >= top && i < top+size {
			want = "┃"
		}
		if got := runeAt(l, lw+1); got != want {
			t.Errorf("no-color line %d: divider %q, want %q", i+1, got, want)
		}
	}
}

func TestGoldenDetailPane(t *testing.T) {
	for _, tc := range []struct {
		name  string
		width int
	}{
		{"root_detail_140x30.golden", 140},
		{"root_detail_160x30.golden", 160},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newPaneHarness(t, tc.width, 30, true)
			h.press("j") // select web
			got := h.screen()
			if n := len(strings.Split(got, "\n")); n != 30 {
				t.Fatalf("screen has %d lines, want 30", n)
			}
			checkGolden(t, tc.name, got)
		})
	}
}

// --- 4.4 ---

// windowPane is a list view reporting a window of 20 of 40 rows, with
// details.
type windowPane struct{ *windowView }

func (windowPane) Detail() (string, []components.DetailSection, bool) {
	return "row", []components.DetailSection{{Title: "Row", Fields: []components.DetailField{{Label: "ID"}}}}, true
}

// Spec "Long list beside the detail pane", "Pane shown, everything fits".
func TestDetailPaneScrollbarOnDivider(t *testing.T) {
	h := newPaneHarness(t, 160, 30, true)
	h.send(Push(windowPane{&windowView{
		scrollView: scrollView{detailView: detailView{crumbs: []string{"doc"}}},
		first:      1, shown: 20, listed: 40,
	}}))
	_, ch := h.m.contentSize()
	top, size := thumb(ch, 1, 20, 40)
	if size != ch/2 {
		t.Fatalf("setup: thumb of %d lines on %d", size, ch)
	}
	lw, _ := h.m.paneWidths()
	ls := h.plainLines()
	content := ls[3 : len(ls)-2]
	if len(content) != ch {
		t.Fatalf("%d content lines, want %d", len(content), ch)
	}
	for i, l := range content {
		want := "│"
		if i >= top && i < top+size {
			want = "┃"
		}
		if got := runeAt(l, lw+1); got != want {
			t.Errorf("line %d: divider %q, want %q", i+1, got, want)
		}
		if got := runeAt(l, 159); got != "│" {
			t.Errorf("line %d: right side %q, want the plain border", i+1, got)
		}
	}
	st := components.Styles
	if raw := strings.Split(h.m.render(), "\n")[3+top]; !strings.Contains(raw, ansi.ResetStyle+st.ScrollThumb.Render("┃")) {
		t.Errorf("thumb line %q, want a reset before the ScrollThumb glyph", raw)
	}

	// Pane off: the thumb is back on the frame's right side.
	h.press("v")
	if h.m.paneShown() {
		t.Fatal("setup: the pane is still shown")
	}
	_, ch = h.m.contentSize()
	top, size = thumb(ch, 1, 20, 40)
	for i, c := range rightEdge(t, h.screen()) {
		want := "│"
		if i >= top && i < top+size {
			want = "┃"
		}
		if c != want {
			t.Errorf("pane off, line %d: right side %q, want %q", i+1, c, want)
		}
	}

	// Everything fits: no thumb on either.
	h = newPaneHarness(t, 160, 30, true)
	if s := h.screen(); strings.Contains(s, "┃") {
		t.Errorf("thumb drawn for 3 rows:\n%s", s)
	}
}

// --- 4.5 ---

// Spec "Hide and show" and "Applies across views".
func TestDetailPaneToggle(t *testing.T) {
	h := newPaneHarness(t, 160, 30, true)
	h.press("v")
	if h.m.paneShown() || strings.Contains(h.screen(), "┬") {
		t.Error("v did not hide the pane")
	}
	h.checkTopWidth("hidden")
	if h.statusLine() != "" {
		t.Errorf("status %q after hiding the pane", h.statusLine())
	}
	h.press("v")
	if !h.m.paneShown() || !strings.Contains(h.screen(), "┬") {
		t.Error("v did not show the pane again")
	}
	if want := []bool{false, true}; !slices.Equal(h.toggles, want) {
		t.Errorf("callback got %v, want %v", h.toggles, want)
	}
	if h.statusLine() != "" {
		t.Errorf("status %q after showing the pane at 160 columns", h.statusLine())
	}

	h.press("v", "3") // hide, then switch to volumes
	if h.m.paneShown() {
		t.Error("volumes view drawn with the pane after hiding it in containers")
	}
}

// Spec "Typing in a filter".
func TestDetailPaneKeyInFilter(t *testing.T) {
	h := newPaneHarness(t, 160, 30, true)
	h.press("/", "v", "enter")
	if !h.m.paneShown() || len(h.toggles) != 0 {
		t.Errorf("v in the filter toggled the pane (callback %v)", h.toggles)
	}
	if f := h.views["containers"][0].table.Filter(); f != "v" {
		t.Errorf("filter %q, want v", f)
	}
}

// v does nothing while the help overlay is open.
func TestDetailPaneKeyWithHelpOpen(t *testing.T) {
	h := newPaneHarness(t, 160, 30, true)
	h.press("?", "v")
	if !h.m.paneShown() || len(h.toggles) != 0 {
		t.Errorf("v with help open toggled the pane (callback %v)", h.toggles)
	}
	if h.m.overlay != overlayHelp {
		t.Error("v closed the help overlay")
	}
}

// keyLog is a non-Detailer detail view that records the keys it gets.
type keyLog struct {
	detailView
	keys []string
}

func (v *keyLog) Update(msg tea.Msg) tea.Cmd {
	if k, ok := msg.(tea.KeyPressMsg); ok {
		v.keys = append(v.keys, k.String())
	}
	return nil
}

// Spec "Detail view": v reaches a view without a pane, and changes nothing.
func TestDetailPaneKeyOnNonDetailer(t *testing.T) {
	for _, shown := range []bool{true, false} {
		h := newPaneHarness(t, 160, 30, shown)
		v := &keyLog{detailView: detailView{crumbs: []string{"web", "logs"}}}
		h.send(Push(v))
		before := h.screen()
		h.press("v")
		if h.m.detail != shown || len(h.toggles) != 0 {
			t.Errorf("shown %v: v on logs toggled the pane (callback %v)", shown, h.toggles)
		}
		if !slices.Equal(v.keys, []string{"v"}) {
			t.Errorf("shown %v: logs view got keys %v, want [v]", shown, v.keys)
		}
		if after := h.screen(); after != before {
			t.Errorf("shown %v: screen changed:\n%s", shown, after)
		}
	}
}

// Spec "Too narrow": an info status, without a glyph, that expires like a
// success message.
func TestDetailPaneTooNarrow(t *testing.T) {
	h := newPaneHarness(t, 120, 30, false)
	h.press("v")
	if !h.m.detail || h.m.paneShown() {
		t.Fatalf("detail %v, paneShown %v: want the pane turned on but not drawn", h.m.detail, h.m.paneShown())
	}
	got := h.statusLine()
	if got != "details need a terminal at least 139 columns wide" {
		t.Errorf("status %q", got)
	}
	if strings.ContainsAny(got, "✓✗") {
		t.Errorf("status %q carries a glyph", got)
	}
	if !strings.Contains(h.m.render(), components.Styles.StatusInfo.Render(detailNeedsWidth)) {
		t.Error("status is not drawn in the StatusInfo style")
	}
	if ts := h.statusTimers(); len(ts) != 1 || ts[0].d != successTTL {
		t.Errorf("status timers %v, want one of %v", ts, successTTL)
	}
	if want := []bool{true}; !slices.Equal(h.toggles, want) {
		t.Errorf("callback got %v, want %v", h.toggles, want)
	}

	// Turning it off clears the note at once, before it expires.
	h.press("v")
	if s := h.statusLine(); s != "" {
		t.Errorf("status %q after turning the pane off", s)
	}
}

// The note never hides an error, and turning the pane off leaves the error.
func TestDetailPaneTooNarrowKeepsError(t *testing.T) {
	h := newPaneHarness(t, 120, 30, false)
	h.send(Error("stop web: boom"))
	h.press("v")
	if got := h.statusLine(); got != "✗ stop web: boom" {
		t.Errorf("status %q, want the error kept", got)
	}
	if !h.m.detail {
		t.Error("v did not turn the pane on")
	}
	h.press("v")
	if got := h.statusLine(); got != "✗ stop web: boom" {
		t.Errorf("status %q after turning the pane off, want the error kept", got)
	}
}

// A success shown meanwhile is not cleared when the pane is turned off.
func TestDetailPaneOffKeepsOtherStatus(t *testing.T) {
	h := newPaneHarness(t, 120, 30, true)
	h.send(Success("web: started"))
	h.press("v")
	if got := h.statusLine(); got != "✓ web: started" {
		t.Errorf("status %q, want the success kept", got)
	}
}

// The note names minPaneTermWidth.
func TestDetailNeedsWidthText(t *testing.T) {
	want := "details need a terminal at least " + strconv.Itoa(minPaneTermWidth) + " columns wide"
	if detailNeedsWidth != want {
		t.Errorf("detailNeedsWidth %q, want %q", detailNeedsWidth, want)
	}
}

// Spec "Too short": no status on a wide but short terminal.
func TestDetailPaneTooShort(t *testing.T) {
	h := newPaneHarness(t, 160, 11, false)
	h.press("v")
	if !h.m.detail || h.m.paneShown() {
		t.Errorf("detail %v, paneShown %v: want turned on but not drawn", h.m.detail, h.m.paneShown())
	}
	if s := h.statusLine(); s != "" {
		t.Errorf("status %q, want none", s)
	}
}

// statusInfo is styled apart from success and error.
func TestStatusInfoText(t *testing.T) {
	h := newHarness(t)
	h.update(statusMsg{kind: statusInfo, text: "note\x1b[2J"})
	st := components.Styles
	if got, want := h.m.statusText(), st.StatusInfo.Render("note"+components.Clean("\x1b[2J")); got != want {
		t.Errorf("statusText %q, want %q", got, want)
	}
}

// --- 4.6 ---

// detailMarkHelpStub is the containers help stub with a detail pane.
type detailMarkHelpStub struct{ markHelpStub }

func (detailMarkHelpStub) Detail() (string, []components.DetailSection, bool) { return "", nil, false }

// detailHelpStubList is a list help stub (no marking) with a detail pane.
type detailHelpStubList struct{ helpStub }

func (detailHelpStubList) Detail() (string, []components.DetailSection, bool) { return "", nil, false }

var (
	_ Detailer = detailMarkHelpStub{}
	_ Detailer = detailHelpStubList{}
)

// Spec "Containers help": v after the view's own toggles, never dimmed.
func TestHelpListsDetailToggle(t *testing.T) {
	m := helpModel(t, "containers", detailMarkHelpStub{markHelpStub{helpStub{newListView("containers", row("c1", "web", "nginx", "Up")), containersKeyHelp()}}})
	secs := m.helpSections()
	toggles, _ := sectionKeys(secs, "Toggles")
	var tk []string
	for _, e := range toggles {
		tk = append(tk, strings.Fields(e)[0])
	}
	if want := []string{"a", "t", "o", "O", "v"}; !slices.Equal(tk, want) {
		t.Errorf("toggle keys %v, want %v", tk, want)
	}
	if toggles[len(toggles)-1] != "v details" {
		t.Errorf("last toggle %q, want v details", toggles[len(toggles)-1])
	}
	for _, s := range secs {
		for _, e := range s.entries {
			if e.key == "v" && !e.enabled {
				t.Errorf("v is dimmed in %s", s.title)
			}
		}
	}
	// It is drawn in the overlay too.
	if !regexp.MustCompile(`│.* v +details +│`).MatchString(ansi.Strip(m.helpView())) {
		t.Errorf("help overlay lacks v details:\n%s", ansi.Strip(m.helpView()))
	}
}

// Spec "Volumes help": the Toggles section holds the sort keys, then v.
func TestHelpDetailToggleOnly(t *testing.T) {
	kh := append(keys.Volumes.Bindings(), keys.Table.Filter)
	m := helpModel(t, "volumes", detailHelpStubList{helpStub{newListView("volumes"), kh}})
	secs := m.helpSections()
	if got, want := sectionTitles(secs), []string{"Global", "Volumes", "Toggles", "Navigation"}; !slices.Equal(got, want) {
		t.Errorf("sections %v, want %v", got, want)
	}
	if got, _ := sectionKeys(secs, "Toggles"); !slices.Equal(got, []string{"o sort in use", "O reverse", "v details"}) {
		t.Errorf("toggles %v, want [o sort in use, O reverse, v details]", got)
	}
}

// Spec "Help in the projects view": o and O in Toggles, before v.
func TestHelpProjectsSortToggles(t *testing.T) {
	kh := append(keys.Projects.Bindings(), keys.Table.Filter)
	m := helpModel(t, "projects", detailHelpStubList{helpStub{newListView("projects"), kh}})
	if got, _ := sectionKeys(m.helpSections(), "Toggles"); !slices.Equal(got, []string{"o sort state", "O reverse", "v details"}) {
		t.Errorf("toggles %v, want [o sort state, O reverse, v details]", got)
	}
}

// Spec "Logs help": no v in a view without a pane.
func TestHelpNoDetailToggleInLogs(t *testing.T) {
	kh := []key.Binding{keys.Logs.Follow, keys.Logs.Search, keys.Pager.Up, keys.Pager.Down}
	m := helpModel(t, "logs", detailHelpStub{&detailView{crumbs: []string{"web", "logs"}}, kh})
	for _, s := range m.helpSections() {
		for _, e := range s.entries {
			if e.key == "v" {
				t.Errorf("logs help lists v in %s", s.title)
			}
		}
	}
}

// Spec "Not in the footer": the footer of a Detailer is the footer of the
// same view without a pane.
func TestFooterOmitsDetailToggle(t *testing.T) {
	mk := func(detailer bool) *Model {
		base := markHelpStub{helpStub{newListView("containers", row("c1", "web", "nginx", "Up")), containersKeyHelp()}}
		var v View = base
		if detailer {
			v = detailMarkHelpStub{base}
		}
		return helpModel(t, "containers", v)
	}
	with, without := mk(true).footerView(), mk(false).footerView()
	if with != without {
		t.Errorf("footer with a pane %q, without %q", with, without)
	}
	if strings.Contains(ansi.Strip(with), "details") {
		t.Errorf("footer %q shows v", ansi.Strip(with))
	}
}

// Widening the terminal enough for the pane clears the note that said it
// was too narrow; a resize that leaves it too narrow keeps the note.
func TestDetailPaneWidenClearsNote(t *testing.T) {
	h := newPaneHarness(t, 120, 30, false)
	h.press("v")
	h.update(tea.WindowSizeMsg{Width: 130, Height: 30})
	if s := h.statusLine(); s != detailNeedsWidth {
		t.Errorf("status %q at 130 columns, want the note kept", s)
	}
	h.update(tea.WindowSizeMsg{Width: 160, Height: 30})
	if !h.m.paneShown() {
		t.Fatal("pane not shown at 160 columns")
	}
	if s := h.statusLine(); s != "" {
		t.Errorf("status %q once the pane is drawn, want none", s)
	}
}

// Widening leaves any other status alone.
func TestDetailPaneWidenKeepsOtherStatus(t *testing.T) {
	h := newPaneHarness(t, 120, 30, true)
	h.send(h.m.setStatus(statusSuccess, "stopped web"))
	h.update(tea.WindowSizeMsg{Width: 160, Height: 30})
	if s := h.statusLine(); !strings.Contains(s, "stopped web") {
		t.Errorf("status %q, want the success message kept", s)
	}
}

// A pane title holding invalid UTF-8 is drawn with U+FFFD, and the top edge
// keeps its width.
func TestDetailPaneTitleInvalidUTF8(t *testing.T) {
	h := newPaneHarness(t, 160, 30, true)
	h.send(Push(newPaneView("drill", row("c9", "we\xffb", "img", "Up"))))
	raw := h.m.render()
	top := strings.Split(raw, "\n")[2]
	if !utf8.ValidString(top) {
		t.Errorf("top edge %q holds invalid UTF-8", top)
	}
	if n := ansi.StringWidth(top); n != 160 {
		t.Errorf("top edge is %d cells, want 160", n)
	}
	if !strings.Contains(ansi.Strip(top), "we�b") {
		t.Errorf("top edge %q, want the title with U+FFFD", ansi.Strip(top))
	}
}

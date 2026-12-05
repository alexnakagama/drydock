package ui

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/alexnakagama/drydock/internal/docker/dockerfake"
	"github.com/alexnakagama/drydock/internal/store"
	"github.com/alexnakagama/drydock/internal/ui/components"
	"github.com/alexnakagama/drydock/internal/ui/keys"
	"github.com/alexnakagama/drydock/internal/ui/uitest"
)

var update = flag.Bool("update", false, "rewrite golden files")

// listView is a minimal resource view built on the shared table: `l` pushes
// a detail view for the selected row and `d` asks to delete it.
type listView struct {
	name    string
	table   components.Table
	closed  int
	got     []tea.Msg // non-key messages received
	deleted []string
}

type deletedMsg struct{ key string }

func newListView(name string, rows ...components.Row) *listView {
	v := &listView{name: name, table: components.NewTable([]components.Column{
		{Title: "NAME", Width: 12, Filter: true},
		{Title: "IMAGE", Width: 20, Flex: true, Filter: true},
		{Title: "STATUS", Width: 12},
	})}
	v.table.SetEmptyText("No " + name + ".")
	v.table.SetRows(rows)
	return v
}

var (
	keyLogs   = key.NewBinding(key.WithKeys("l"), key.WithHelp("l", "logs"))
	keyDelete = key.NewBinding(key.WithKeys("d"), key.WithHelp("d", "delete"))
)

func (v *listView) Init() tea.Cmd { return nil }
func (v *listView) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		if ok, cmd := v.table.Update(msg); ok {
			return cmd
		}
		r, ok := v.table.Selected()
		if !ok {
			return nil
		}
		switch {
		case key.Matches(msg, keyLogs):
			return Push(&detailView{crumbs: []string{r.Cells[0], "logs"}})
		case key.Matches(msg, keyDelete):
			k := r.Key
			return Confirm("Delete "+r.Cells[0]+"?", []string{"This cannot be undone."},
				func() tea.Msg { return deletedMsg{key: k} })
		}
	case tea.PasteMsg:
		_, cmd := v.table.Update(msg)
		return cmd
	case tea.BackgroundColorMsg:
		_, cmd := v.table.Update(msg)
		return cmd
	case deletedMsg:
		v.deleted = append(v.deleted, msg.key)
	default:
		v.got = append(v.got, msg)
	}
	return nil
}
func (v *listView) View() string     { return v.table.View() }
func (v *listView) SetSize(w, h int) { v.table.SetSize(w, h) }
func (v *listView) Crumbs() []string { return []string{v.name} }
func (v *listView) KeyHelp() []key.Binding {
	return append([]key.Binding{keyLogs, keyDelete}, keys.Table.Filter)
}
func (v *listView) InputFocused() bool { return v.table.InputFocused() }
func (v *listView) Back() bool         { return v.table.Back() }
func (v *listView) Close()             { v.closed++ }
func (v *listView) selected() string   { r, _ := v.table.Selected(); return r.Key }
func (v *listView) Position() (selected, listed, total int, filtered bool) {
	return v.table.Position()
}
func (v *listView) Indicators() []string {
	if f := v.table.Filter(); f != "" {
		return []string{"/" + f}
	}
	return nil
}

// detailView is a pushed view with no input of its own.
type detailView struct {
	crumbs []string
	inds   []string // its indicators
	closed int
	w, h   int
}

func (v *detailView) Init() tea.Cmd          { return nil }
func (v *detailView) Update(tea.Msg) tea.Cmd { return nil }
func (v *detailView) View() string           { return "detail" }
func (v *detailView) SetSize(w, h int)       { v.w, v.h = w, h }
func (v *detailView) Crumbs() []string       { return v.crumbs }
func (v *detailView) Indicators() []string   { return v.inds }
func (v *detailView) KeyHelp() []key.Binding { return nil }
func (v *detailView) InputFocused() bool     { return false }
func (v *detailView) Back() bool             { return false }
func (v *detailView) Close()                 { v.closed++ }

func row(key, name, image, status string) components.Row {
	return components.Row{Key: key, Cells: []string{name, image, status}}
}

// harness builds a root model whose resource views are recorded, so tests
// can inspect them.
type harness struct {
	t      *testing.T
	m      *Model
	views  map[string][]*listView // by resource name, in creation order
	timers []timer                // scheduled by the model, not yet fired
}

// timer is a call to Model.after recorded by the harness.
type timer struct {
	d  time.Duration
	fn func(time.Time) tea.Msg
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	return newHarnessAt(t, "containers")
}

// Engine totals the harness resources report once a snapshot has loaded.
const (
	countContainers = 12
	countImages     = 34
	countVolumes    = 5
	countProjects   = 3
	countNetworks   = 6
)

func constCount(n int) func(store.Snapshot) int { return func(store.Snapshot) int { return n } }

// newHarnessAt is newHarness starting on the resource named (or aliased)
// initial, with the model configured by opts.
func newHarnessAt(t *testing.T, initial string, opts ...Option) *harness {
	t.Helper()
	h := &harness{t: t, views: map[string][]*listView{}}
	mk := func(name string, rows ...components.Row) func(store.Snapshot) View {
		return func(store.Snapshot) View {
			v := newListView(name, rows...)
			h.views[name] = append(h.views[name], v)
			return v
		}
	}
	h.m = New([]Resource{
		{Name: "containers", Aliases: []string{"co"}, Count: constCount(countContainers), New: mk("containers",
			row("c1", "db", "postgres:16", "Up 2 hours"),
			row("c2", "web", "nginx:1.27", "Up 5 minutes"),
			row("c3", "worker", "alpine", "Exited (0)"),
		)},
		{Name: "images", Aliases: []string{"im"}, Count: constCount(countImages), New: mk("images", row("i1", "nginx:1.27", "sha256:abc", "180MB"))},
		{Name: "volumes", Aliases: []string{"vol"}, Count: constCount(countVolumes), New: mk("volumes")},
		{Name: "projects", Aliases: []string{"pr"}, Count: constCount(countProjects), New: mk("projects")},
		{Name: "networks", Aliases: []string{"net"}, Count: constCount(countNetworks), New: mk("networks")},
	}, initial, opts...)
	h.m.after = func(d time.Duration, fn func(time.Time) tea.Msg) tea.Cmd {
		h.timers = append(h.timers, timer{d: d, fn: fn})
		return nil
	}
	h.send(h.m.Init())
	h.update(tea.WindowSizeMsg{Width: 100, Height: 30})
	return h
}

// update delivers msg and then every message its commands produce, until
// the model settles.
func (h *harness) update(msg tea.Msg) []tea.Msg {
	h.t.Helper()
	_, cmd := h.m.Update(msg)
	return h.send(cmd)
}

// send runs cmd and delivers its messages, recursively. It returns every
// message produced, including tea.QuitMsg (which is not delivered).
func (h *harness) send(cmd tea.Cmd) []tea.Msg {
	h.t.Helper()
	var all []tea.Msg
	queue := uitest.Run(h.t, cmd)
	for i := 0; len(queue) > 0; i++ {
		if i > 1000 {
			h.t.Fatal("model did not settle")
		}
		msg := queue[0]
		queue = queue[1:]
		all = append(all, msg)
		if _, ok := msg.(tea.QuitMsg); ok {
			continue
		}
		_, c := h.m.Update(msg)
		queue = append(queue, uitest.Run(h.t, c)...)
	}
	return all
}

// fire delivers the messages of every scheduled timer whose message
// matches keep, and forgets them.
func (h *harness) fire(keep func(tea.Msg) bool) {
	h.t.Helper()
	var rest []timer
	var due []tea.Msg
	for _, tm := range h.timers {
		msg := tm.fn(time.Time{})
		if keep(msg) {
			due = append(due, msg)
		} else {
			rest = append(rest, tm)
		}
	}
	h.timers = rest
	for _, msg := range due {
		h.update(msg)
	}
}

func (h *harness) statusTimers() []timer {
	var out []timer
	for _, tm := range h.timers {
		if _, ok := tm.fn(time.Time{}).(statusExpireMsg); ok {
			out = append(out, tm)
		}
	}
	return out
}

func (h *harness) press(names ...string) []tea.Msg {
	h.t.Helper()
	var all []tea.Msg
	for _, n := range names {
		all = append(all, h.update(uitest.KeyPress(n))...)
	}
	return all
}

func (h *harness) typeText(s string) {
	h.t.Helper()
	for _, r := range s {
		h.press(string(r))
	}
}

func (h *harness) screen() string { return ansi.Strip(h.m.render()) }

// header returns the header line as plain text. Checks of the location
// use location and checks of the mode indicators use pills, which read
// them wherever they are drawn; header is for the line itself (the
// context, the connection state, how it fits).
func (h *harness) header() string {
	return strings.TrimSpace(strings.SplitN(h.screen(), "\n", 2)[0])
}

// location returns the breadcrumb the screen shows, from the header or,
// while the header shows only the brand mark, from the frame title (see
// uitest.Location), such as `drydock > containers > web > logs`.
func (h *harness) location() string { return uitest.Location(h.screen()) }

// pills returns the top view's mode indicators the header shows, in order
// and without brackets or padding (see uitest.Pills).
func (h *harness) pills() []string {
	h.t.Helper()
	if st := components.Styles; st.HeaderPill.GetBackground() == st.HeaderBar.GetBackground() {
		h.t.Fatal("HeaderPill is on the bar's background: pills could not be told apart, so no pill would be found")
	}
	header, _, _ := strings.Cut(h.m.render(), "\n")
	return uitest.Pills(header, components.Styles.HeaderBar.Render(" "))
}

// statusLine returns the footer line's status area: its left part, with
// the right group stripped, while it shows a status (or the command bar's
// input), and "" while it shows the view's hints or nothing. The left part
// starts at the line's second cell; a view hint starts there with its
// keycap's padding, while a status starts with a visible character.
func (h *harness) statusLine() string {
	lines := strings.Split(h.screen(), "\n")
	l := strings.TrimRight(lines[len(lines)-1], " ")
	if r := []rune(l); len(r) < 2 || r[1] == ' ' {
		return ""
	}
	for _, g := range footerRightGroups {
		if rest, ok := strings.CutSuffix(l, g); ok {
			l = rest
			break
		}
	}
	return strings.TrimSpace(l)
}

// footerRightGroups lists, longest first, the plain texts the footer's right
// group can show, built from the groups footerView uses: every subset kept
// as the group shrinks, with each hint in its plain or more form. The views
// package's harness keeps a hand-written copy of this list (see
// views/harness_test.go), checked against the screen there.
var footerRightGroups = func() []string {
	closeHelp := keys.Global.Back
	closeHelp.SetHelp("esc", "close")
	helpGroup := group(hintRank{b: keys.Global.Help, drop: 1}, hintRank{b: closeHelp, drop: 0})
	seen := map[string]bool{}
	var out []string
	for _, g := range [][]footerHint{globalGroup(), inputGroup(), helpGroup} {
		for avail := groupWidth(g); avail > 0; avail-- {
			kept := fitGroup(g, avail)
			if len(kept) == 0 {
				break
			}
			for _, more := range []bool{false, true} {
				texts := make([]string, len(kept))
				for i, h := range kept {
					texts[i] = h.text
					if more && h.more != "" {
						texts[i] = h.more
					}
				}
				if s := ansi.Strip(strings.Join(texts, hintSep)); !seen[s] {
					seen[s] = true
					out = append(out, s)
				}
			}
		}
	}
	slices.SortStableFunc(out, func(a, b string) int { return len(b) - len(a) })
	return out
}()

func (h *harness) top() View { return h.m.top() }

func (h *harness) containers() *listView { return h.views["containers"][0] }

// checkGolden compares got with testdata/name, rewriting it with -update.
func checkGolden(t *testing.T, name, got string) {
	t.Helper()
	golden := filepath.Join("testdata", name)
	if *update {
		if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatalf("%v (run with -update to create it)", err)
	}
	if got != string(want) {
		t.Errorf("View() differs from %s (run with -update after checking):\n--- got ---\n%s\n--- want ---\n%s", golden, got, want)
	}
}

func TestGoldenConfirmOverlay(t *testing.T) {
	h := newHarness(t)
	h.update(tea.WindowSizeMsg{Width: 80, Height: 24})
	h.update(store.ConnectionMsg{State: store.StateConnected})
	h.press("j", "d")
	checkGolden(t, "confirm_80x24.golden", h.screen())
}

func TestGoldenRootView(t *testing.T) {
	h := newHarness(t)
	h.update(store.ConnectionMsg{State: store.StateConnected})
	h.press("j") // select web
	got := h.screen()

	lines := strings.Split(got, "\n")
	if len(lines) != 30 {
		t.Fatalf("screen has %d lines, want 30", len(lines))
	}
	for i, l := range strings.Split(h.m.render(), "\n") {
		if w := ansi.StringWidth(l); w != 100 {
			t.Errorf("line %d is %d cells wide, want 100", i+1, w)
		}
	}

	checkGolden(t, "root_100x30.golden", got)
}

// TestGoldenRootViewNarrow pins the 80-column layout, where the five full
// tab labels no longer fit and the strip falls back to the aliases.
func TestGoldenRootViewNarrow(t *testing.T) {
	h := newHarness(t)
	h.update(tea.WindowSizeMsg{Width: 80, Height: 24})
	h.update(store.ConnectionMsg{State: store.StateConnected})
	h.loaded()
	h.press("j") // select web
	got := h.screen()

	lines := strings.Split(got, "\n")
	if len(lines) != 24 {
		t.Fatalf("screen has %d lines, want 24", len(lines))
	}
	for i, l := range strings.Split(h.m.render(), "\n") {
		if w := ansi.StringWidth(l); w != 80 {
			t.Errorf("line %d is %d cells wide, want 80", i+1, w)
		}
	}
	if plain := ansi.Strip(lines[1]); !strings.HasPrefix(plain, "  1 co (12)   2 im (34)   3 vol (5)   4 pr (3)   5 net (6)  ") {
		t.Errorf("tabs %q, want the alias fallback", plain)
	}

	checkGolden(t, "root_80x24.golden", got)
}

func TestLayoutStartsOnContainers(t *testing.T) {
	h := newHarness(t)
	if hd := h.location(); !strings.HasPrefix(hd, "drydock > containers") {
		t.Errorf("location %q, want breadcrumb drydock > containers", hd)
	}
	lines := strings.Split(h.screen(), "\n")
	footer := lines[len(lines)-1]
	for _, want := range []string{" l  logs", " d  delete", " /  filter", " :  command", " ?  help", " q  quit"} {
		if !strings.Contains(footer, want) {
			t.Errorf("footer %q lacks %q", footer, want)
		}
	}
}

func TestConnectionIndicator(t *testing.T) {
	h := newHarness(t)
	if hd := h.header(); !strings.HasSuffix(hd, "◌ connecting") {
		t.Errorf("initial header %q, want connecting indicator", hd)
	}
	h.update(store.ConnectionMsg{State: store.StateConnected})
	if hd := h.header(); !strings.HasSuffix(hd, "● connected") {
		t.Errorf("header %q, want connected indicator", hd)
	}
	h.update(store.ConnectionMsg{State: store.StateDisconnected, Err: errors.New("x"), Reason: "connection refused\x1b[2J", RetryIn: 4 * time.Second})
	if hd := h.header(); !strings.HasSuffix(hd, "✗ disconnected · retrying") {
		t.Errorf("header %q, want disconnected indicator", hd)
	}
	if st := h.statusLine(); !strings.Contains(st, "engine unreachable: connection refused") {
		t.Errorf("status %q, want the disconnect reason", st)
	}
	if strings.Contains(h.m.render(), "\x1b[2J") {
		t.Error("control sequence in the disconnect reason reached the screen")
	}
}

// headerAt renders the model at width and returns the header line with
// its styling stripped, failing the test unless it is exactly width cells
// and drawn on the bar background throughout.
func (h *harness) headerAt(width int) string {
	h.t.Helper()
	h.update(tea.WindowSizeMsg{Width: width, Height: 30})
	line := strings.SplitN(h.m.render(), "\n", 2)[0]
	if w := ansi.StringWidth(line); w != width {
		h.t.Errorf("width %d: header is %d cells", width, w)
	}
	checkOnBar(h.t, line, width)
	return ansi.Strip(line)
}

// TestContextIndicator checks the header's active-context indicator: shown
// before the connection state for a named context, absent for the default
// one, and dropped before the connection state is shortened.
func TestContextIndicator(t *testing.T) {
	t.Run("named context", func(t *testing.T) {
		h := newHarnessAt(t, "containers", WithContext("colima"))
		h.update(store.ConnectionMsg{State: store.StateConnected})
		want := " drydock" + strings.Repeat(" ", 69) + "ctx:colima ● connected "
		if got := h.headerAt(100); got != want {
			t.Errorf("header %q, want %q", got, want)
		}
	})

	t.Run("default context", func(t *testing.T) {
		for _, name := range []string{"", "default"} {
			h := newHarnessAt(t, "containers", WithContext(name))
			h.update(store.ConnectionMsg{State: store.StateConnected})
			want := " drydock" + strings.Repeat(" ", 80) + "● connected "
			if got := h.headerAt(100); got != want {
				t.Errorf("WithContext(%q): header %q, want %q", name, got, want)
			}
			if strings.Contains(h.header(), "ctx:") {
				t.Errorf("WithContext(%q): header %q shows a context indicator", name, h.header())
			}
		}
	})

	t.Run("nil option", func(t *testing.T) {
		h := newHarnessAt(t, "containers", nil, WithContext("colima"), nil)
		if !strings.Contains(h.header(), "ctx:colima") {
			t.Errorf("header %q, want ctx:colima", h.header())
		}
	})

	t.Run("narrow terminal", func(t *testing.T) {
		h := newHarnessAt(t, "containers", WithContext("colima"))
		h.update(store.ConnectionMsg{State: store.StateConnected})
		for _, tc := range []struct {
			width int
			want  string
		}{
			// The right side is 22 cells; with the trailing space and
			// a 10-cell gap for the breadcrumb, both fit from 33 columns.
			{33, " drydock …ctx:colima ● connected "},
			// One column less: the context goes, the full state stays.
			{32, " drydock > containe…● connected "},
			{22, " drydock …● connected "},
			// Narrower still: only the state symbol remains.
			{21, " drydock > contain…● "},
			{3, "…● "},
			{1, "●"},
		} {
			if got := h.headerAt(tc.width); got != tc.want {
				t.Errorf("width %d: header %q, want %q", tc.width, got, tc.want)
			}
		}
	})

	t.Run("long or unusual name", func(t *testing.T) {
		long := "evil\x1b[2J" + strings.Repeat("x", 36) // 40 characters
		cjk := strings.Repeat("容器", 6)                  // 24 cells
		for _, tc := range []struct {
			name, want string
		}{
			{long, "ctx:evil\ufffd[2Jxxxxxxxxxxx…"},
			{cjk, "ctx:容器容器容器容器容…"},
			{strings.Repeat("y", 20), "ctx:" + strings.Repeat("y", 20)}, // exactly 20: no ellipsis
			{"\x1b\x07\x9b", "ctx:\ufffd\ufffd\ufffd"},                  // controls only
			{"prod\u202ekcab", "ctx:prod\ufffdkcab"},                    // bidi override
			{"two\nlines", "ctx:two lines"},
		} {
			h := newHarnessAt(t, "containers", WithContext(tc.name))
			h.update(store.ConnectionMsg{State: store.StateConnected})
			out := h.m.render()
			if strings.Contains(out, "\x1b[2J") || strings.Contains(out, "\x07") || strings.Contains(out, "\u202e") || strings.Contains(out, "\x9b") {
				t.Errorf("WithContext(%q): control sequence reached the screen", tc.name)
			}
			hd := h.headerAt(100)
			if !strings.HasSuffix(hd, " "+tc.want+" ● connected ") {
				t.Errorf("WithContext(%q): header %q, want it to end with %q", tc.name, hd, tc.want+" ● connected ")
			}
			label := strings.TrimPrefix(tc.want, "ctx:")
			if w := ansi.StringWidth(label); w > maxContextWidth {
				t.Errorf("WithContext(%q): name takes %d cells, want at most %d", tc.name, w, maxContextWidth)
			}
		}
	})
}

// sgrParams returns the parameters of the SGR sequence s starts with, or
// false if it does not start with one.
func sgrParams(s string) (string, bool) {
	rest, ok := strings.CutPrefix(s, "\x1b[")
	if !ok {
		return "", false
	}
	params, _, ok := strings.Cut(rest, "m")
	return params, ok
}

// TestHeaderBar checks that the header line is drawn on the bar background
// across its full width, with no unstyled run and nothing off the bar but
// the pills, and that it fits: framed, only the brand mark and the pill;
// unframed (under minFrameWidth columns), the whole breadcrumb, the pill
// dropped whole before the breadcrumb is cut.
func TestHeaderBar(t *testing.T) {
	bar, ok := sgrParams(components.Styles.HeaderBar.Render(" "))
	if !ok || bar == "" {
		t.Fatalf("HeaderBar renders no SGR sequence: %q", components.Styles.HeaderBar.Render(" "))
	}
	h := newHarness(t)
	h.update(store.ConnectionMsg{State: store.StateConnected})
	h.press("/")
	h.typeText("w")
	h.press("enter") // a filter pill: /w
	for _, tc := range []struct {
		width int
		want  string
	}{
		{100, " drydock  /w " + strings.Repeat(" ", 75) + "● connected "},
		{minFrameWidth, " drydock  /w " + strings.Repeat(" ", 15) + "● connected "},
		// Unframed: the breadcrumb (21 cells) and the pill (5) fill the
		// gap the connection state leaves (width - 12).
		{39, " drydock > containers  /w  ● connected "},
		{38, " drydock > containers  /w ● connected "},
		// One cell short: the pill is dropped whole, not cut.
		{37, " drydock > containers    ● connected "},
		{20, " drydock > contai…● "}, // compact indicator, breadcrumb cut
		{3, "…● "},                   // no room for any breadcrumb
		{1, "●"},
	} {
		h.update(tea.WindowSizeMsg{Width: tc.width, Height: 30})
		line := strings.SplitN(h.m.render(), "\n", 2)[0]
		if got := ansi.Strip(line); got != tc.want {
			t.Errorf("width %d: header %q, want %q", tc.width, got, tc.want)
		}
		if w := ansi.StringWidth(line); w != tc.width {
			t.Errorf("width %d: header is %d cells", tc.width, w)
		}
		checkOnBar(t, line, tc.width)
	}
}

// checkOnBar fails the test with every complaint barErrors has about the
// rendered header line.
func checkOnBar(t *testing.T, line string, width int) {
	t.Helper()
	for _, e := range barErrors(t, line) {
		t.Errorf("width %d: %s", width, e)
	}
}

// barErrors checks the header bar invariant on a rendered header line: each
// run between the full resets each styled span ends with either sets the
// header bar background itself or belongs to a whole HeaderPill (the runs
// HeaderPill renders, in order), and each pill follows a space on the bar,
// not the breadcrumb or another pill right away. It returns a complaint
// per break.
func barErrors(t *testing.T, line string) []string {
	t.Helper()
	bar, ok := sgrParams(components.Styles.HeaderBar.Render(" "))
	if !ok || bar == "" {
		t.Fatalf("HeaderBar renders no SGR sequence: %q", components.Styles.HeaderBar.Render(" "))
	}
	// The SGR parameters of a pill's runs, in order: its padding and its
	// text.
	var pill []string
	for _, seg := range strings.Split(components.Styles.HeaderPill.Render("x"), ansi.ResetStyle) {
		if params, ok := sgrParams(seg); ok {
			pill = append(pill, params)
		}
	}
	if len(pill) == 0 || slices.Contains(pill, bar) {
		t.Fatalf("HeaderPill renders no SGR sequence of its own: %q", components.Styles.HeaderPill.Render("x"))
	}
	var runs []string
	for _, seg := range strings.Split(line, ansi.ResetStyle) {
		if seg != "" {
			runs = append(runs, seg)
		}
	}
	var errs []string
	afterBarSpace := false // the previous run is on the bar and ends with a space
	for i := 0; i < len(runs); i++ {
		params, ok := sgrParams(runs[i])
		if ok && strings.Contains(";"+params+";", ";"+bar+";") {
			afterBarSpace = strings.HasSuffix(ansi.Strip(runs[i]), " ")
			continue
		}
		if !ok || params != pill[0] || i+len(pill) > len(runs) {
			errs = append(errs, fmt.Sprintf("run %d %q is neither on the bar background (%s) nor a pill", i, runs[i], bar))
			afterBarSpace = false
			continue
		}
		for j, want := range pill {
			if got, _ := sgrParams(runs[i+j]); got != want {
				errs = append(errs, fmt.Sprintf("run %d %q breaks the pill starting at run %d", i+j, runs[i+j], i))
			}
		}
		if !afterBarSpace {
			errs = append(errs, fmt.Sprintf("pill at run %d %q does not follow a space on the bar", i, runs[i]))
		}
		i += len(pill) - 1
		afterBarSpace = false
	}
	return errs
}

// The header bar invariant holds for a header with pills, and still
// catches a run on another background, an unstyled run and a pill glued to
// what comes before it.
func TestBarErrors(t *testing.T) {
	st := components.Styles
	sp := st.HeaderBar.Render(" ")
	brand := st.Crumb.Render("drydock")
	pills := sp + st.HeaderPill.Render("all") + sp + st.HeaderPill.Render("sort mem")
	if errs := barErrors(t, sp+brand+pills+st.HeaderBar.Render("   ")); len(errs) != 0 {
		t.Errorf("a header with pills breaks the invariant: %q", errs)
	}
	for name, line := range map[string]string{
		"keycap":           sp + brand + sp + st.FooterKey.Render("q"),
		"unstyled gap":     sp + brand + " " + st.HeaderPill.Render("all"),
		"off-bar padding":  sp + brand + pills + st.Position.Render("  "),
		"pill after crumb": sp + brand + st.HeaderPill.Render("all"),
		"pill after pill":  sp + brand + pills + st.HeaderPill.Render("stats"),
	} {
		if errs := barErrors(t, line); len(errs) == 0 {
			t.Errorf("%s: barErrors(%q) found nothing", name, line)
		}
	}
}

// TestFrameAndRule checks where the content frame and the rule below the
// tab strip are drawn, and what they take from the content area: the frame
// from minRuleHeight lines and minFrameWidth columns, the rule on tall
// terminals narrower than that, and neither on short terminals.
func TestFrameAndRule(t *testing.T) {
	h := newHarness(t)
	for _, tc := range []struct {
		width, height     int
		frame, rule       bool
		contentW, content int
	}{
		{100, 30, true, false, 98, 30 - 5},                      // spec "Tall terminal"
		{80, minRuleHeight, true, false, 78, minRuleHeight - 5}, // the smallest framed height
		{minFrameWidth, 30, true, false, minFrameWidth - 2, 30 - 5},
		{80, minRuleHeight - 1, false, false, 80, minRuleHeight - 1 - 3}, // spec "Short terminal"
		{minFrameWidth - 1, 30, false, true, minFrameWidth - 1, 30 - 4},  // spec "Narrow terminal"
		{30, 30, false, true, 30, 30 - 4},                                // spec "Tall, narrow terminal"
	} {
		name := fmt.Sprintf("%dx%d", tc.width, tc.height)
		h.update(tea.WindowSizeMsg{Width: tc.width, Height: tc.height})
		raw := strings.Split(h.m.render(), "\n")
		if len(raw) != tc.height {
			t.Fatalf("%s: screen has %d lines", name, len(raw))
		}
		lines := make([]string, len(raw))
		for i, l := range raw {
			lines[i] = ansi.Strip(l)
			if w := ansi.StringWidth(l); w != tc.width {
				t.Errorf("%s: line %d is %d cells wide", name, i+1, w)
			}
		}
		if cw, ch := h.m.contentSize(); cw != tc.contentW || ch != tc.content {
			t.Errorf("%s: content %dx%d, want %dx%d", name, cw, ch, tc.contentW, tc.content)
		}
		if h.m.showFrame() != tc.frame || h.m.showRule() != tc.rule {
			t.Errorf("%s: frame %v rule %v, want %v and %v", name, h.m.showFrame(), h.m.showRule(), tc.frame, tc.rule)
		}
		third := lines[2]
		switch {
		case tc.frame:
			// The top edge on the third line, the bottom edge right above
			// the footer line, and the sides on every line between: the
			// content is 2 lines shorter than the frame.
			bottom := len(lines) - 2
			if !strings.HasPrefix(third, "╭─") || !strings.HasSuffix(third, "─╮") {
				t.Errorf("%s: third line %q, want the frame's top edge", name, third)
			}
			if want := "╰" + strings.Repeat("─", tc.width-2) + "╯"; lines[bottom] != want {
				t.Errorf("%s: line %d %q, want the frame's bottom edge", name, bottom+1, lines[bottom])
			}
			if got := bottom - 2 - 1; got != tc.content {
				t.Errorf("%s: %d lines inside the frame, want the content height %d", name, got, tc.content)
			}
			for i := 3; i < bottom; i++ {
				if !strings.HasPrefix(lines[i], "│") || !strings.HasSuffix(lines[i], "│") {
					t.Errorf("%s: line %d %q lacks the frame's sides", name, i+1, lines[i])
				}
			}
			if !strings.HasPrefix(strings.TrimPrefix(lines[3], "│"), "  NAME") {
				t.Errorf("%s: line 4 %q, want the table header inside the frame", name, lines[3])
			}
			st := components.Styles
			if want := st.FrameBorder.Render("╰" + strings.Repeat("─", tc.width-2) + "╯"); raw[bottom] != want {
				t.Errorf("%s: bottom edge %q, want it in the FrameBorder style", name, raw[bottom])
			}
			if side := st.FrameBorder.Render("│"); !strings.HasPrefix(raw[3], side) || !strings.HasSuffix(raw[3], side) {
				t.Errorf("%s: sides %q, want them in the FrameBorder style", name, raw[3])
			}
		case tc.rule:
			if third != strings.Repeat("─", tc.width) {
				t.Errorf("%s: third line %q, want the rule", name, third)
			}
			if want := components.Styles.Rule.Render(strings.Repeat("─", tc.width)); raw[2] != want {
				t.Errorf("%s: rule %q, want it in the Rule style %q", name, raw[2], want)
			}
		default:
			if !strings.HasPrefix(strings.TrimSpace(third), "NAME") {
				t.Errorf("%s: third line %q, want the table header right below the tabs", name, third)
			}
		}
		if strings.ContainsAny(strings.Join(lines, ""), "╭╮╰╯") != tc.frame {
			t.Errorf("%s: frame corners shown %v, want %v", name, !tc.frame, tc.frame)
		}
		// The body is the content with the frame's edges or the rule.
		body := tc.content
		if tc.frame {
			body += 2
		}
		if tc.rule {
			body++
		}
		if got := h.m.bodyHeight(); got != body {
			t.Errorf("%s: body height %d, want %d", name, got, body)
		}
	}
}

// Spec "Frame without color": with styling stripped the frame keeps its
// glyphs, and the screen reads the same as the styled one.
func TestFrameWithoutColor(t *testing.T) {
	h := newHarness(t)
	h.loaded()
	plain := h.screen()
	lines := strings.Split(plain, "\n")
	for i, want := range map[int]string{2: "╭─ containers ", len(lines) - 2: "╰──"} {
		if !strings.HasPrefix(lines[i], want) {
			t.Errorf("line %d %q, want it to start with %q", i+1, lines[i], want)
		}
	}
	if !strings.HasSuffix(lines[2], " 1/3 ─╮") || !strings.HasSuffix(lines[len(lines)-2], "─╯") {
		t.Errorf("frame edges %q and %q lack their right corners", lines[2], lines[len(lines)-2])
	}
	for i := 3; i < len(lines)-2; i++ {
		if !strings.HasPrefix(lines[i], "│") || !strings.HasSuffix(lines[i], "│") {
			t.Errorf("line %d %q lacks the frame's sides", i+1, lines[i])
		}
	}
}

// leakyView is a detail view whose line leaves a background style open.
type leakyView struct{ detailView }

func (*leakyView) View() string { return "\x1b[41mopen background" }

// A style a view leaves open does not reach the frame's right side.
func TestFrameSideNotStyledByContent(t *testing.T) {
	h := newHarness(t)
	h.send(Push(&leakyView{detailView{crumbs: []string{"leak"}}}))
	line := strings.Split(h.m.render(), "\n")[3]
	side := components.Styles.FrameBorder.Render("│")
	if !strings.HasSuffix(line, ansi.ResetStyle+side) {
		t.Errorf("content line %q does not reset its style before the right side", line)
	}
}

// frameTopPlain is frameTop with its styling stripped.
func frameTopPlain(width int, title, pos string) string {
	return ansi.Strip(frameTop(width, title, pos, "╮"))
}

func TestFrameTop(t *testing.T) {
	for _, tc := range []struct {
		name       string
		width      int
		title, pos string
		want       string
	}{
		{"title and position", 30, "containers", "3/12", "╭─ containers ──────── 3/12 ─╮"},
		{"no position", 20, "web > logs", "", "╭─ web > logs ─────╮"},
		{"no title", 20, "", "3/12", "╭─────────── 3/12 ─╮"},
		{"neither", 10, "", "", "╭────────╮"},
		// Spec "Position wins over the title": the title gets what is left
		// after its spaces and one dash, and is shortened to fit.
		{"title just fits", 23, "containers", "3/12", "╭─ containers ─ 3/12 ─╮"},
		{"title one cell short", 22, "containers", "3/12", "╭─ containe… ─ 3/12 ─╮"},
		{"title shortened", 22, "containers", "1/5 of 12", "╭─ con… ─ 1/5 of 12 ─╮"},
		{"two cells for the title", 20, "containers", "1/5 of 12", "╭─ c… ─ 1/5 of 12 ─╮"},
		// Fewer than 2 cells left for the title: it is left out with its
		// spaces.
		{"one cell for the title", 19, "containers", "1/5 of 12", "╭───── 1/5 of 12 ─╮"},
		{"no room for the title", 15, "containers", "1/5 of 12", "╭─ 1/5 of 12 ─╮"},
		// A position wider than the edge is shortened too.
		{"position shortened", 12, "containers", "123/4567 of 99999", "╭─ 123/4… ─╮"},
		{"tiny", 4, "containers", "3/12", "╭──╮"},
		{"too narrow for corners", 3, "containers", "3/12", "───"},
		{"zero", 0, "containers", "3/12", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := frameTopPlain(tc.width, tc.title, tc.pos)
			if got != tc.want {
				t.Errorf("frameTop(%d, %q, %q) = %q, want %q", tc.width, tc.title, tc.pos, got, tc.want)
			}
			if w := ansi.StringWidth(got); w != max(tc.width, 0) {
				t.Errorf("frameTop(%d, ...) is %d cells wide", tc.width, w)
			}
		})
	}
	// Every width from 0 to 60 gives an edge of exactly that width, and the
	// position, when shown, is shown in full.
	for w := range 61 {
		got := frameTopPlain(w, "projects > myapp > containers", "12/345 of 6789")
		if n := ansi.StringWidth(got); n != w {
			t.Errorf("width %d: edge %q is %d cells", w, got, n)
		}
		if w >= len("12/345 of 6789")+6 && !strings.HasSuffix(got, " 12/345 of 6789 ─╮") {
			t.Errorf("width %d: edge %q lacks the full position", w, got)
		}
	}
	// Double-width titles: a wide rune cut at the ellipsis leaves the title
	// a cell short of the room it was given, and the dashes absorb it.
	for w := range 61 {
		got := frameTopPlain(w, "日本語コンテナ > ログ", "3/12")
		if n := ansi.StringWidth(got); n != w {
			t.Errorf("wide title, width %d: edge %q is %d cells", w, got, n)
		}
		if w >= len("3/12")+6 && !strings.HasSuffix(got, " 3/12 ─╮") {
			t.Errorf("wide title, width %d: edge %q lacks the full position", w, got)
		}
	}
}

func TestFrameTopStyles(t *testing.T) {
	st := components.Styles
	got := frameTop(30, "containers", "3/12", "╮")
	for _, want := range []string{
		st.FrameBorder.Render("╭─ "),
		st.FrameTitle.Render("containers"),
		st.Position.Render("3/12"),
		st.FrameBorder.Render(" ─╮"),
	} {
		if !strings.Contains(got, want) {
			t.Errorf("top edge %q lacks %q", got, want)
		}
	}
}

// frameTopLine returns the plain third screen line, the frame's top edge
// when the frame is drawn.
func (h *harness) frameTopLine() string {
	h.t.Helper()
	lines := strings.Split(h.screen(), "\n")
	if len(lines) < 3 {
		h.t.Fatalf("screen has %d lines", len(lines))
	}
	return lines[2]
}

// Spec "List view" and "Position in the frame".
func TestFrameTitleListView(t *testing.T) {
	rows := make([]components.Row, 12)
	for i := range rows {
		rows[i] = row(fmt.Sprintf("c%d", i), fmt.Sprintf("app-%02d", i), "nginx", "Up")
	}
	m := New([]Resource{{Name: "containers", Count: constCount(12), New: func(store.Snapshot) View {
		return newListView("containers", rows...)
	}}}, "containers")
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m.Update(uitest.KeyPress("j"))
	m.Update(uitest.KeyPress("j"))
	lines := strings.Split(ansi.Strip(m.render()), "\n")
	top, tabs := lines[2], lines[1]
	if !strings.HasPrefix(top, "╭─ containers ─") || !strings.HasSuffix(top, "─ 3/12 ─╮") {
		t.Errorf("top edge %q, want containers at the left and 3/12 at the right", top)
	}
	if strings.Contains(tabs, "3/12") {
		t.Errorf("tab line %q shows the position while the frame is drawn", tabs)
	}
	// The tabs get the full width: one leading space, then the pills.
	if want := " " + components.Fit(ansi.Strip(m.tabLabels(false)), 99); tabs != want {
		t.Errorf("tab line %q, want the full-width tabs %q", tabs, want)
	}
}

// Spec "Detail view": the title is the breadcrumb of every view on the
// stack, without its drydock segment.
func TestFrameTitleDetailView(t *testing.T) {
	h := newHarness(t)
	h.press("j", "l") // web's logs
	if top := h.frameTopLine(); !strings.HasPrefix(top, "╭─ containers > web > logs ──") || !strings.HasSuffix(top, "───╮") {
		t.Errorf("top edge %q, want the title containers > web > logs and no position", top)
	}
	if got, want := h.location(), "drydock > containers > web > logs"; got != want {
		t.Errorf("location %q, want %q", got, want)
	}
}

// Spec "Drill-down from another resource": the title starts at the root
// resource the drill-down was opened from.
func TestFrameTitleDrillDown(t *testing.T) {
	h := newHarnessAt(t, "images")
	h.loaded()
	h.send(Push(&detailView{crumbs: []string{"nginx:1.27", "containers"}}))
	if top := h.frameTopLine(); !strings.HasPrefix(top, "╭─ images > nginx:1.27 > containers ──") {
		t.Errorf("top edge %q, want the title images > nginx:1.27 > containers", top)
	}
}

// The title is cleaned and each crumb shortened, as in the header.
func TestFrameTitleCleansCrumbs(t *testing.T) {
	h := newHarness(t)
	h.update(tea.WindowSizeMsg{Width: 100, Height: 30})
	h.send(Push(&detailView{crumbs: []string{"evil\x1b[31mred\nname" + strings.Repeat("x", 60), "logs"}}))
	raw := strings.Split(h.m.render(), "\n")[2]
	if strings.Contains(raw, "\x1b[31m") || strings.Contains(raw, "\n") {
		t.Errorf("top edge %q carries the crumb's control sequences", raw)
	}
	title, ok := uitest.FrameTitle(h.frameTopLine())
	crumb, rest, cut := strings.Cut(strings.TrimPrefix(title, "containers > "), " > ")
	if !ok || !cut || rest != "logs" {
		t.Fatalf("frame title %q, want containers > <crumb> > logs", title)
	}
	if w := ansi.StringWidth(crumb); w != maxCrumbWidth || !strings.HasSuffix(crumb, "…") {
		t.Errorf("crumb %q is %d cells, want it shortened to %d", crumb, w, maxCrumbWidth)
	}
}

// Spec "Position wins over the title": the position is shown in full, and
// the title gives way from the front, then is cut at its end.
func TestFramePositionWinsOverTitle(t *testing.T) {
	h := newHarness(t)
	h.loaded()
	h.send(Push(newListView("a-very-long-project-name-for-the-frame")))
	h.update(tea.WindowSizeMsg{Width: minFrameWidth, Height: 30})
	top := h.frameTopLine()
	if !strings.HasSuffix(top, " 0/0 ─╮") {
		t.Errorf("top edge %q lacks the full position", top)
	}
	if !strings.HasPrefix(top, "╭─ … > a-very-long-") || !strings.Contains(top, "… ─") {
		t.Errorf("top edge %q, want the title shortened from the front, then with an ellipsis", top)
	}
	if w := ansi.StringWidth(top); w != minFrameWidth {
		t.Errorf("top edge is %d cells", w)
	}
}

func TestFitTitle(t *testing.T) {
	path := []string{"containers", "web", "logs"}
	full := "containers > web > logs" // 23 cells
	for _, tc := range []struct {
		name string
		segs []string
		room int
		want string
	}{
		{"fits", path, 60, full},
		{"just fits", path, 23, full},
		// Spec "Leading segments give way first".
		{"one cell short", path, 22, "… > web > logs"},
		{"only the last two", path, 14, "… > web > logs"},
		{"only the last", path, 13, "… > logs"},
		{"the last just fits", path, 8, "… > logs"},
		// Spec "Last segment shortened": EdgeLine cuts what is left, as
		// long as the last segment keeps 2 cells after `… > `; otherwise
		// the last segment alone is cut.
		{"not even the last", path, 7, "… > logs"},
		{"two cells for the last", path, 6, "… > logs"},
		{"one cell for the last", path, 5, "logs"},
		{"no room", path, 0, "logs"},
		{"one segment fits", []string{"containers"}, 10, "containers"},
		{"one segment too wide", []string{"containers"}, 5, "containers"},
		{"two segments", []string{"web", "logs"}, 7, "… > logs"},
		{"two segments, last cut alone", []string{"web", "logs"}, 3, "logs"},
		{"no segment", nil, 10, ""},
		// Widths are cells, not bytes.
		{"wide runes", []string{"日本語", "ログ"}, 13, "日本語 > ログ"},
		{"wide runes, front shortened", []string{"日本語", "ログ"}, 12, "… > ログ"},
	} {
		if got := fitTitle(tc.segs, tc.room); got != tc.want {
			t.Errorf("%s: fitTitle(%q, %d) = %q, want %q", tc.name, tc.segs, tc.room, got, tc.want)
		}
	}
}

// Spec "Frame title shortening", at every width: the position is always
// shown in full, the title is the whole path when it fits, then `… > ` and
// as many trailing segments as fit, then `… > ` and the last segment cut
// with an ellipsis, and is left out with fewer than 2 cells for it.
func TestFrameTitleShortening(t *testing.T) {
	segs := []string{"containers", "web", "logs"}
	const pos = "1-8/40 · 20%"
	candidates := []string{"containers > web > logs", "… > web > logs", "… > logs"}
	seen := map[string]bool{}
	for w := ansi.StringWidth(pos) + 6; w <= 60; w++ {
		top := ansi.Strip(framePathTop(w, segs, pos, "╮"))
		if n := ansi.StringWidth(top); n != w {
			t.Fatalf("width %d: top edge %q is %d cells", w, top, n)
		}
		if !strings.HasSuffix(top, " "+pos+" ─╮") {
			t.Errorf("width %d: top edge %q lacks the full position", w, top)
		}
		room := components.EdgeTitleRoom(w, pos, false)
		title, _ := uitest.FrameTitle(top)
		step := ""
		for _, c := range candidates {
			if ansi.StringWidth(c) <= room {
				step = c
				break
			}
		}
		// Below the last candidate, `… > logs` is cut while logs keeps 2
		// cells after `… > `, and logs alone is shown (cut if need be)
		// below that.
		whole := candidates[len(candidates)-1]
		if room < ansi.StringWidth("… > ")+components.EdgeMinTitle {
			whole = "logs"
			if step == "" && room >= ansi.StringWidth(whole) {
				step = whole
			}
		}
		switch {
		case step != "":
			if title != step {
				t.Errorf("width %d (room %d): title %q, want %q", w, room, title, step)
			}
		case room >= components.EdgeMinTitle:
			step = "cut " + whole
			if !strings.HasSuffix(title, "…") || ansi.StringWidth(title) != room ||
				!strings.HasPrefix(whole, strings.TrimSuffix(title, "…")) {
				t.Errorf("width %d (room %d): title %q, want %s cut to %d cells", w, room, title, whole, room)
			}
		default:
			step = "none"
			if title != "" {
				t.Errorf("width %d (room %d): title %q, want none", w, room, title)
			}
		}
		seen[step] = true
	}
	// The sweep goes through every step.
	for _, step := range append(candidates, "cut … > logs", "logs", "cut logs", "none") {
		if !seen[step] {
			t.Errorf("no width shows the step %q", step)
		}
	}
}

// The model's frame title is the stack's path, shortened from the front to
// the room its position leaves, at every framed width.
func TestFrameTitleShorteningOnScreen(t *testing.T) {
	h := newHarness(t)
	h.loaded()
	v := &scrollView{detailView: detailView{crumbs: []string{"web", "logs"}}, first: 1, last: 8, total: 40, ok: true}
	h.send(Push(v))
	const pos = "1-8/40 · 20%"
	var shortened bool
	for w := minFrameWidth; w <= 100; w++ {
		h.update(tea.WindowSizeMsg{Width: w, Height: 30})
		top := h.frameTopLine()
		if want := ansi.Strip(framePathTop(w, []string{"containers", "web", "logs"}, pos, "╮")); top != want {
			t.Errorf("width %d: top edge %q, want %q", w, top, want)
		}
		if title, _ := uitest.FrameTitle(top); title == "… > web > logs" {
			shortened = true
		}
	}
	if !shortened {
		t.Error("no framed width shortens the title from the front")
	}
}

// A confirmation dialog at 80x24 stays centred over the body: the frame
// and the content inside it.
func TestConfirmCentredOverFrame(t *testing.T) {
	h := newHarness(t)
	h.update(tea.WindowSizeMsg{Width: 80, Height: 24})
	h.press("d")
	dialog := strings.Split(ansi.Strip(h.m.overlayView()), "\n")
	dw, dh := ansi.StringWidth(dialog[0]), len(dialog)
	// The header, the tab strip and the footer line are around the body.
	if h.m.bodyHeight() != 24-3 {
		t.Fatalf("body height %d, want 21", h.m.bodyHeight())
	}
	x, y := (80-dw)/2, 2+(21-dh)/2
	lines := strings.Split(h.screen(), "\n")
	for i, want := range dialog {
		line := []rune(lines[y+i])
		if got := string(line[x : x+len([]rune(want))]); got != want {
			t.Errorf("line %d at column %d: %q, want the dialog line %q", y+i+1, x, got, want)
		}
	}
}

func TestResizePreservesSelectionAndFilter(t *testing.T) {
	h := newHarness(t)
	h.press("/")
	h.typeText("w")
	h.press("enter")
	h.press("j") // web, worker -> worker
	c := h.containers()
	if c.selected() != "c3" || c.table.Filter() != "w" {
		t.Fatalf("setup: selected %q filter %q", c.selected(), c.table.Filter())
	}
	for _, sz := range []tea.WindowSizeMsg{{Width: 60, Height: 12}, {Width: 200, Height: 50}, {Width: 100, Height: 30}} {
		h.update(sz)
		if c.selected() != "c3" || c.table.Filter() != "w" {
			t.Errorf("after resize to %dx%d: selected %q filter %q, want c3 and w", sz.Width, sz.Height, c.selected(), c.table.Filter())
		}
		lines := strings.Split(h.m.render(), "\n")
		if len(lines) != sz.Height {
			t.Errorf("after resize to %dx%d: %d lines", sz.Width, sz.Height, len(lines))
		}
		for i, l := range lines {
			if w := ansi.StringWidth(l); w != sz.Width {
				t.Errorf("after resize to %dx%d: line %d is %d wide", sz.Width, sz.Height, i, w)
			}
		}
	}
	if !slices.Contains(h.pills(), "/w") {
		t.Errorf("pills %q does not show the active filter", h.pills())
	}
}

func TestTinyTerminalDoesNotPanic(t *testing.T) {
	h := newHarness(t)
	for _, sz := range [][2]int{{0, 0}, {1, 1}, {10, 2}, {20, 3}, {5, 40}} {
		h.update(tea.WindowSizeMsg{Width: sz[0], Height: sz[1]})
		h.press("?")
		_ = h.m.View()
		h.press("esc", "d")
		_ = h.m.View()
		h.press("n")
	}
}

// --- 4.2 view stack ---

func TestDrillIntoLogsAndBack(t *testing.T) {
	h := newHarness(t)
	h.press("j") // web
	h.press("l")
	d, ok := h.top().(*detailView)
	if !ok {
		t.Fatalf("top view is %T after l, want the pushed detail view", h.top())
	}
	if hd := h.location(); !strings.HasPrefix(hd, "drydock > containers > web > logs") {
		t.Errorf("location %q, want drydock > containers > web > logs", hd)
	}
	if want := 30 - baseChromeLines - 3; d.w != 98 || d.h != want { // tabs and the frame's edges and sides
		t.Errorf("pushed view sized %dx%d, want 98x%d", d.w, d.h, want)
	}
	h.press("esc")
	if h.top() != View(h.containers()) {
		t.Fatalf("after esc top is %T, want the containers view", h.top())
	}
	if h.containers().selected() != "c2" {
		t.Errorf("after esc selected %q, want web (c2)", h.containers().selected())
	}
	if d.closed != 1 {
		t.Errorf("popped view closed %d times, want 1", d.closed)
	}
	if hd := h.location(); !strings.HasPrefix(hd, "drydock > containers") || strings.Contains(hd, "logs") {
		t.Errorf("location after pop %q", hd)
	}
}

func TestEscAtRootDoesNothing(t *testing.T) {
	h := newHarness(t)
	msgs := h.press("esc", "esc")
	if uitest.IsQuit(msgs) {
		t.Fatal("esc at the root view quit")
	}
	if len(h.m.stack) != 1 || h.top() != View(h.containers()) {
		t.Errorf("stack changed: %d views", len(h.m.stack))
	}
	if h.containers().closed != 0 {
		t.Error("root view was closed")
	}
}

func TestEscClearsFilterBeforePopping(t *testing.T) {
	h := newHarness(t)
	h.press("l") // push detail for db
	h.press("esc")
	// Apply a filter on the root, then push again and come back.
	h.press("/")
	h.typeText("web")
	h.press("enter")
	h.press("l")
	h.press("esc")
	c := h.containers()
	if h.top() != View(c) || c.table.Filter() != "web" || c.selected() != "c2" {
		t.Fatalf("after pop: filter %q selected %q; want filter and selection restored", c.table.Filter(), c.selected())
	}
	h.press("esc") // clears the filter, does not pop
	if c.table.Filter() != "" || h.top() != View(c) {
		t.Errorf("first esc: filter %q, top %T; want filter cleared on the same view", c.table.Filter(), h.top())
	}
	if c.table.Len() != 3 {
		t.Errorf("after clearing, %d rows listed, want 3", c.table.Len())
	}
}

func TestEscClearsFilterOnPushedView(t *testing.T) {
	h := newHarness(t)
	h.press(":")
	h.typeText("images")
	h.press("enter")
	// Push a second list view directly, as a drill-down would.
	child := newListView("containers", row("c1", "db", "postgres", ""))
	h.send(Push(child))
	h.press("/")
	h.typeText("db")
	h.press("enter")
	h.press("esc")
	if h.top() != View(child) || child.table.Filter() != "" {
		t.Fatalf("esc with filter on pushed view: top %T filter %q", h.top(), child.table.Filter())
	}
	h.press("esc")
	if h.top() != View(h.views["images"][0]) || child.closed != 1 {
		t.Errorf("second esc did not pop to images (top %T, child closed %d)", h.top(), child.closed)
	}
}

func TestCommandReplacesStack(t *testing.T) {
	h := newHarness(t)
	h.press("l")
	d := h.top().(*detailView)
	h.press(":")
	h.typeText("images")
	h.press("enter")
	if len(h.m.stack) != 1 || h.top() != View(h.views["images"][0]) {
		t.Fatalf("stack after :images has %d views, top %T", len(h.m.stack), h.top())
	}
	if d.closed != 1 || h.containers().closed != 1 {
		t.Errorf("replaced views closed: detail %d, containers %d; want 1 each", d.closed, h.containers().closed)
	}
	if hd := h.location(); !strings.HasPrefix(hd, "drydock > images") || strings.Contains(hd, "containers") {
		t.Errorf("location %q, want drydock > images", hd)
	}
	img := h.views["images"][0]
	if img.table.Len() != 1 {
		t.Error("new root view not sized or populated")
	}
	h.press("esc")
	if h.top() != View(img) {
		t.Error("esc popped the new root view")
	}
}

// --- 4.3 command bar ---

func TestCommandBar(t *testing.T) {
	cases := []struct {
		input, want string
	}{
		{"images", "images"}, {"im", "images"},
		{"volumes", "volumes"}, {"vol", "volumes"},
		{"containers", "containers"}, {"co", "containers"},
		{"  IM ", "images"},
	}
	for _, c := range cases {
		t.Run(c.input, func(t *testing.T) {
			h := newHarness(t)
			h.press(":")
			if !strings.HasPrefix(h.statusLine(), ":") {
				t.Fatalf("command bar not shown: status %q", h.statusLine())
			}
			h.typeText(c.input)
			h.press("enter")
			if hd := h.location(); !strings.HasPrefix(hd, "drydock > "+c.want) {
				t.Errorf("location %q, want drydock > %s", hd, c.want)
			}
			if h.m.overlay != overlayNone {
				t.Error("command bar still open")
			}
		})
	}
}

func TestCommandBarUnknownCommand(t *testing.T) {
	h := newHarness(t)
	before := h.top()
	h.press(":")
	h.typeText("foo")
	h.press("enter")
	if h.top() != before || before.(*listView).closed != 0 {
		t.Error("unknown command changed the view")
	}
	if st := h.statusLine(); !strings.Contains(st, "unknown command: foo") {
		t.Errorf("status %q, want an unknown-command error naming foo", st)
	}
}

func TestCommandBarEscCancels(t *testing.T) {
	h := newHarness(t)
	before := h.top()
	h.press(":")
	h.typeText("images")
	h.press("esc")
	if h.m.overlay != overlayNone || h.top() != before {
		t.Error("esc did not cancel the command bar")
	}
	if strings.HasPrefix(h.statusLine(), ":") {
		t.Errorf("command bar still rendered: %q", h.statusLine())
	}
	// It reopens empty.
	h.press(":")
	if v := h.m.command.Value(); v != "" {
		t.Errorf("command bar reopened with %q", v)
	}
}

func TestCommandBarTypesGlobalKeys(t *testing.T) {
	h := newHarness(t)
	h.press(":")
	msgs := h.press("q", "?")
	if uitest.IsQuit(msgs) || h.m.overlay != overlayCommand {
		t.Fatal("q or ? acted as a global key inside the command bar")
	}
	if v := h.m.command.Value(); v != "q?" {
		t.Errorf("command text %q, want q?", v)
	}
}

func TestEmptyCommandDoesNothing(t *testing.T) {
	h := newHarness(t)
	before := h.top()
	h.press(":", "enter")
	if h.top() != before || h.m.status.kind != statusNone {
		t.Error("empty command changed the view or set a status")
	}
}

// --- 4.5 overlays and key routing ---

func TestConfirmDialog(t *testing.T) {
	for _, k := range []string{"n", "esc", "Y", "q", "enter", "x"} {
		t.Run("cancel with "+k, func(t *testing.T) {
			h := newHarness(t)
			h.press("d")
			if h.m.overlay != overlayConfirm {
				t.Fatal("d did not open the confirm dialog")
			}
			if !strings.Contains(h.screen(), "Delete db?") {
				t.Errorf("dialog not rendered:\n%s", h.screen())
			}
			msgs := h.press(k)
			if h.m.overlay != overlayNone {
				t.Error("dialog still open")
			}
			if len(h.containers().deleted) != 0 {
				t.Error("deletion performed")
			}
			if uitest.IsQuit(msgs) {
				t.Error("key quit the program")
			}
			if strings.Contains(h.screen(), "Delete db?") {
				t.Error("dialog still rendered")
			}
		})
	}
	t.Run("confirm with y", func(t *testing.T) {
		h := newHarness(t)
		h.press("d", "y")
		if got := h.containers().deleted; len(got) != 1 || got[0] != "c1" {
			t.Errorf("deleted %v, want [c1]", got)
		}
		if h.m.overlay != overlayNone {
			t.Error("dialog still open")
		}
	})
}

func TestHelpOverlay(t *testing.T) {
	h := newHarness(t)
	h.press(":")
	h.typeText("im")
	h.press("enter")
	h.press("?")
	if h.m.overlay != overlayHelp {
		t.Fatal("? did not open help")
	}
	s := h.screen()
	for _, want := range []string{"Global", ": ", "command", "Images", "logs", "delete", "filter"} {
		if !strings.Contains(s, want) {
			t.Errorf("help lacks %q:\n%s", want, s)
		}
	}
	// Other keys are ignored while help is open and do not reach the view.
	img := h.views["images"][0]
	if msgs := h.press("q", "d", "j"); uitest.IsQuit(msgs) || h.m.overlay != overlayHelp {
		t.Fatal("help closed or quit on an unrelated key")
	}
	h.press("?")
	if h.m.overlay != overlayNone || h.top() != View(img) {
		t.Error("? did not close help")
	}
	h.press("?", "esc")
	if h.m.overlay != overlayNone || h.top() != View(img) {
		t.Error("esc did not close help, or popped the view")
	}
}

func TestCtrlCQuitsFromAnywhere(t *testing.T) {
	setups := map[string][]string{
		"no overlay":     nil,
		"confirm dialog": {"d"},
		"help":           {"?"},
		"command bar":    {":"},
		"filter":         {"/"},
	}
	for name, setup := range setups {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			h.press(setup...)
			msgs := h.press("ctrl+c")
			if !uitest.IsQuit(msgs) {
				t.Fatal("ctrl+c did not quit")
			}
			if h.containers().closed != 1 {
				t.Error("views not closed on quit")
			}
			if len(h.containers().deleted) != 0 {
				t.Error("ctrl+c confirmed the dialog")
			}
			if h.m.render() != "" {
				t.Error("screen not cleared on quit")
			}
		})
	}
	t.Run("prompt", func(t *testing.T) {
		h := newHarness(t)
		h.send(Prompt("Name", "", func(string) tea.Cmd { t.Error("prompt submitted"); return nil }))
		if h.m.overlay != overlayPrompt {
			t.Fatal("prompt not open")
		}
		if !uitest.IsQuit(h.press("ctrl+c")) {
			t.Error("ctrl+c did not quit")
		}
	})
}

func TestFilterTakesGlobalKeysAsText(t *testing.T) {
	h := newHarness(t)
	h.press(":")
	h.typeText("images")
	h.press("enter")
	h.press("/")
	var msgs []tea.Msg
	for _, r := range "quay?:" {
		msgs = append(msgs, h.press(string(r))...)
	}
	img := h.views["images"][0]
	if uitest.IsQuit(msgs) {
		t.Fatal("q quit while typing a filter")
	}
	if h.m.overlay != overlayNone {
		t.Fatalf("overlay %v opened while typing a filter", h.m.overlay)
	}
	if f := img.table.Filter(); f != "quay?:" {
		t.Errorf("filter %q, want quay?:", f)
	}
	// Paste goes to the filter too.
	h.update(tea.PasteMsg{Content: "xy"})
	if f := img.table.Filter(); f != "quay?:xy" {
		t.Errorf("after paste filter %q", f)
	}
}

func TestPrompt(t *testing.T) {
	h := newHarness(t)
	var got []string
	open := Prompt("Volume name", "empty for a generated name", func(s string) tea.Cmd {
		got = append(got, s)
		return Success("created " + s)
	})
	h.send(open)
	h.typeText("q?:data")
	if len(got) != 0 {
		t.Fatal("submitted before enter")
	}
	h.press("enter")
	if len(got) != 1 || got[0] != "q?:data" || h.m.overlay != overlayNone {
		t.Fatalf("submitted %v, overlay %v", got, h.m.overlay)
	}
	if st := h.statusLine(); !strings.Contains(st, "created q?:data") {
		t.Errorf("status %q", st)
	}
	h.send(open)
	h.typeText("x")
	h.press("esc")
	if len(got) != 1 || h.m.overlay != overlayNone {
		t.Errorf("esc: submitted %v, overlay %v", got, h.m.overlay)
	}
	// Empty submission is passed through (an empty volume name is valid).
	h.send(open)
	h.press("enter")
	if len(got) != 2 || got[1] != "" {
		t.Errorf("empty submit: %v", got)
	}
}

// TestInitRequestsBackgroundColor checks that the model asks the terminal
// for its background color when it starts, which the palette depends on.
func TestInitRequestsBackgroundColor(t *testing.T) {
	want := reflect.TypeOf(tea.RequestBackgroundColor())
	m := New([]Resource{{Name: "containers", New: func(store.Snapshot) View { return newListView("containers") }}}, "containers")
	for _, msg := range uitest.Run(t, m.Init()) {
		if reflect.TypeOf(msg) == want {
			return
		}
	}
	t.Error("Init does not request the terminal background color")
}

// TestBackgroundColorSwapsPalette checks that a light background report
// switches to the light palette, including the prompts of text inputs that
// were created, and are open, before the report, and that only colors
// change.
func TestBackgroundColorSwapsPalette(t *testing.T) {
	dark, light := components.NewStyles(true), components.NewStyles(false)
	if dark.InputPrompt.Render(":") == light.InputPrompt.Render(":") {
		t.Fatal("dark and light InputPrompt render the same; the test cannot tell them apart")
	}
	screen := func(h *harness) string { return h.m.render() }
	// A dialog is checked before it is composited over the screen, which
	// merges its first style run with the next.
	dialog := func(h *harness) string { return h.m.overlayView() }
	// A dialog's prompt marker is drawn in a field, on its background.
	input := func(st components.StyleSet) lipgloss.Style { return st.InputPrompt }
	field := func(st components.StyleSet) lipgloss.Style {
		return st.InputPrompt.Background(st.DialogField.GetBackground())
	}
	cases := []struct {
		name   string
		open   func(h *harness)
		prompt string
		raw    func(h *harness) string // where the prompt is rendered
		style  func(components.StyleSet) lipgloss.Style
	}{
		{"command bar", func(h *harness) { h.press(":") }, ":", screen, input},
		{"list filter", func(h *harness) { h.press("/"); h.typeText("we") }, "/", screen, input},
		{"prompt", func(h *harness) { h.send(Prompt("Volume name", "name", nil)) }, "> ", dialog, field},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			// components.Styles is a package global: this test must not run
			// in parallel with any test that renders.
			saved := components.Styles
			t.Cleanup(func() { components.Styles = saved })

			h := newHarness(t)
			if !components.Styles.Dark {
				t.Fatal("light palette in use before the terminal reported its background")
			}
			c.open(h)
			before, raw := h.m.render(), c.raw(h)
			if !strings.Contains(raw, c.style(dark).Render(c.prompt)) {
				t.Fatalf("before the report, %q prompt not in the dark style:\n%q", c.prompt, raw)
			}

			h.update(tea.BackgroundColorMsg{Color: color.White})
			if components.Styles.Dark {
				t.Fatal("dark palette still in use after a light background report")
			}
			after, raw := h.m.render(), c.raw(h)
			if !strings.Contains(raw, c.style(light).Render(c.prompt)) {
				t.Errorf("after the report, %q prompt not in the light style:\n%q", c.prompt, raw)
			}
			if strings.Contains(raw, c.style(dark).Render(c.prompt)) {
				t.Errorf("after the report, %q prompt still in the dark style", c.prompt)
			}
			if b, a := ansi.Strip(before), ansi.Strip(after); b != a {
				t.Errorf("text changed with the palette:\n--- before ---\n%s\n--- after ---\n%s", b, a)
			}

			// A dark report switches back.
			h.update(tea.BackgroundColorMsg{Color: color.Black})
			if !components.Styles.Dark {
				t.Error("light palette still in use after a dark background report")
			}
			if got := c.raw(h); !strings.Contains(got, c.style(dark).Render(c.prompt)) {
				t.Errorf("after a dark report, %q prompt not in the dark style", c.prompt)
			}
		})
	}
}

// --- 4.6 status and quit ---

func TestActionResultStatus(t *testing.T) {
	h := newHarness(t)
	h.update(store.ActionResultMsg{Label: "stop web"})
	if st := h.statusLine(); st != "✓ stop web: done" {
		t.Errorf("success status %q", st)
	}
	seq := h.m.status.seq
	engineErr := errors.New("Error response from daemon: container is paused")
	h.update(store.ActionResultMsg{Label: "stop web", Err: engineErr, Reason: engineErr.Error() + "\x1b]0;pwned\x07"})
	if st := h.statusLine(); !strings.HasPrefix(st, "✗ stop web: Error response from daemon: container is paused") {
		t.Errorf("error status %q", st)
	}
	if strings.Contains(h.m.render(), "\x1b]0;pwned") {
		t.Error("control sequence in engine error reached the screen")
	}
	// An older message's expiry does not clear the newer one.
	h.update(statusExpireMsg{seq: seq})
	if h.m.status.kind != statusError {
		t.Error("stale expiry cleared the current status")
	}
	h.update(statusExpireMsg{seq: h.m.status.seq})
	if h.m.status.kind != statusNone || h.statusLine() != "" {
		t.Errorf("status not cleared on expiry: %q", h.statusLine())
	}
	// Views receive action results too.
	var seen bool
	for _, m := range h.containers().got {
		if _, ok := m.(store.ActionResultMsg); ok {
			seen = true
		}
	}
	if !seen {
		t.Error("ActionResultMsg not forwarded to the view")
	}
}

func TestStartupError(t *testing.T) {
	t.Run("shown after Init", func(t *testing.T) {
		h := newHarnessAt(t, "containers", WithStartupError("saved settings ignored (/s/state.json): invalid JSON\x1b]0;pwned\x07"))
		if st := h.statusLine(); !strings.HasPrefix(st, "✗ saved settings ignored (/s/state.json): invalid JSON") {
			t.Errorf("status %q, want the startup error", st)
		}
		if h.m.status.kind != statusError {
			t.Errorf("status kind %v, want statusError", h.m.status.kind)
		}
		if strings.Contains(h.m.render(), "\x1b]0;pwned") {
			t.Error("control sequence in the startup error reached the screen")
		}
		if ts := h.statusTimers(); len(ts) != 1 || ts[0].d != errorTTL {
			t.Errorf("scheduled expiries %v, want one of %v", ts, errorTTL)
		}
		// Shown once: a second Init does not show it again.
		h.fire(func(m tea.Msg) bool { _, ok := m.(statusExpireMsg); return ok })
		h.send(h.m.Init())
		if st := h.statusLine(); st != "" {
			t.Errorf("status %q after a second Init, want none", st)
		}
	})
	for _, tc := range []struct {
		name string
		opts []Option
	}{
		{name: "no option"},
		{name: "empty text", opts: []Option{WithStartupError("")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarnessAt(t, "containers", tc.opts...)
			if st := h.statusLine(); st != "" {
				t.Errorf("status %q, want none", st)
			}
			if h.m.status.kind != statusNone || len(h.statusTimers()) != 0 {
				t.Errorf("status %+v with timers %v, want none", h.m.status, h.statusTimers())
			}
		})
	}
}

func TestStatusExpiryIsScheduled(t *testing.T) {
	h := newHarness(t)
	h.update(statusMsg{kind: statusSuccess, text: "ok"})
	h.update(statusMsg{kind: statusError, text: "bad"})
	ts := h.statusTimers()
	if len(ts) != 2 || ts[0].d != successTTL || ts[1].d != errorTTL {
		t.Fatalf("scheduled expiries %v, want [%v %v]", ts, successTTL, errorTTL)
	}
	h.fire(func(m tea.Msg) bool { _, ok := m.(statusExpireMsg); return ok })
	if h.statusLine() != "" {
		t.Errorf("status %q after expiry", h.statusLine())
	}
}

func TestErrorVisibleWhileTaskRuns(t *testing.T) {
	h := newHarness(t)
	h.m.Update(trackStartMsg{text: "Pulling alpine…"})
	engineErr := errors.New("container is paused")
	h.update(store.ActionResultMsg{Label: "stop web", Err: engineErr, Reason: engineErr.Error()})
	st := h.statusLine()
	if !strings.Contains(st, "✗ stop web: container is paused") || !strings.Contains(st, "Pulling alpine…") {
		t.Fatalf("status %q, want both the error and the progress", st)
	}
	if !strings.HasPrefix(st, "✗") {
		t.Errorf("status %q: the error must come first so it is never cut off", st)
	}
	// The error's expiry starts only once nothing hides it.
	if n := len(h.statusTimers()); n != 0 {
		t.Fatalf("%d expiries scheduled while a task runs", n)
	}
	h.update(trackDoneMsg{id: 1})
	if ts := h.statusTimers(); len(ts) != 1 || ts[0].d != errorTTL {
		t.Fatalf("expiries after the task %v, want one of %v", ts, errorTTL)
	}
	if st := h.statusLine(); st != "✗ stop web: container is paused" {
		t.Errorf("status after the task %q", st)
	}
}

func TestSpinnerAnimatesOnlyWhileTasksRun(t *testing.T) {
	h := newHarness(t)
	isTick := func(m tea.Msg) bool { _, ok := m.(spinnerTickMsg); return ok }
	h.m.Update(trackStartMsg{text: "a"})
	h.m.Update(trackStartMsg{text: "b"})
	ticks := 0
	for _, tm := range h.timers {
		if isTick(tm.fn(time.Time{})) {
			ticks++
		}
	}
	if ticks != 1 {
		t.Fatalf("%d spinner ticks scheduled for two tasks, want 1", ticks)
	}
	before := h.m.frame
	h.fire(isTick)
	if h.m.frame == before {
		t.Error("spinner did not advance")
	}
	h.update(trackDoneMsg{id: 1})
	h.update(trackDoneMsg{id: 2})
	h.fire(isTick)
	for _, tm := range h.timers {
		if isTick(tm.fn(time.Time{})) {
			t.Fatal("spinner keeps ticking with no task")
		}
	}
}

func TestTrackShowsProgress(t *testing.T) {
	h := newHarness(t)
	release := make(chan struct{})
	work := func() tea.Msg {
		<-release
		return store.ActionResultMsg{Label: "pull alpine"}
	}
	// Start the task by hand so the blocking command is not run yet.
	_, cmd := h.m.Update(trackStartMsg{text: "Pulling alpine…", cmd: work})
	if st := h.statusLine(); !strings.Contains(st, "Pulling alpine…") {
		t.Fatalf("progress not shown: %q", st)
	}
	// The UI stays responsive while the task runs.
	h.press("j")
	if h.containers().selected() != "c2" {
		t.Error("keys not handled while a task runs")
	}
	close(release)
	h.send(cmd)
	if len(h.m.tasks) != 0 {
		t.Errorf("%d tasks still running", len(h.m.tasks))
	}
	if st := h.statusLine(); st != "✓ pull alpine: done" {
		t.Errorf("status after task %q", st)
	}
}

func TestTrackMultipleTasks(t *testing.T) {
	h := newHarness(t)
	h.m.Update(trackStartMsg{text: "one"})
	h.m.Update(trackStartMsg{text: "two"})
	if st := h.statusLine(); !strings.Contains(st, "two (+1 more)") {
		t.Errorf("status %q", st)
	}
	h.update(trackDoneMsg{id: 2})
	if st := h.statusLine(); !strings.Contains(st, "one") || strings.Contains(st, "more") {
		t.Errorf("status %q", st)
	}
	h.update(trackDoneMsg{id: 1})
	if h.statusLine() != "" {
		t.Errorf("status %q after all tasks done", h.statusLine())
	}
}

func TestQuit(t *testing.T) {
	h := newHarness(t)
	h.press("l")
	d := h.top().(*detailView)
	if !uitest.IsQuit(h.press("q")) {
		t.Fatal("q did not quit")
	}
	if d.closed != 1 || h.containers().closed != 1 {
		t.Errorf("views not closed: detail %d containers %d", d.closed, h.containers().closed)
	}
	// Messages arriving after quit are ignored without panicking.
	h.update(store.SnapshotMsg{})
	h.update(tea.WindowSizeMsg{Width: 10, Height: 10})
	h.press("j")
	_ = h.m.View()
}

func TestBroadcastReachesViewsBelowTop(t *testing.T) {
	h := newHarness(t)
	h.press("l")
	type custom struct{}
	h.update(custom{})
	var n int
	for _, m := range h.containers().got {
		if _, ok := m.(custom); ok {
			n++
		}
	}
	if n != 1 {
		t.Errorf("view below the top received %d custom messages, want 1", n)
	}
}

func TestNewPanicsOnUnknownInitial(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("New accepted an unknown initial resource")
		}
	}()
	New(nil, "nope")
}

// --- requests from views that are no longer in front ---

func TestStalePushIsDroppedAndClosed(t *testing.T) {
	h := newHarness(t)
	_, cmd := h.m.Update(uitest.KeyPress("l")) // containers asks to push logs
	h.press(":")
	h.typeText("images")
	h.press("enter") // ...but the stack is replaced before the request lands
	msgs := uitest.Run(t, cmd)
	if len(msgs) != 1 {
		t.Fatalf("got %d messages", len(msgs))
	}
	pm := msgs[0].(pushMsg)
	h.update(pm)
	if len(h.m.stack) != 1 || h.top() != View(h.views["images"][0]) {
		t.Fatalf("stale push changed the stack (top %T)", h.top())
	}
	if d := pm.view.(*detailView); d.closed != 1 {
		t.Errorf("dropped view closed %d times, want 1", d.closed)
	}
}

func TestStaleConfirmIsDropped(t *testing.T) {
	h := newHarness(t)
	_, cmd := h.m.Update(uitest.KeyPress("d"))
	h.press(":")
	h.typeText("images")
	h.press("enter")
	h.send(cmd)
	if h.m.overlay != overlayNone {
		t.Fatal("a delete confirmation from the replaced view opened over the images view")
	}
}

func TestConfirmFromViewBelowTopIsDropped(t *testing.T) {
	h := newHarness(t)
	_, cmd := h.m.Update(uitest.KeyPress("d"))
	h.press("l") // a detail view is now on top
	h.send(cmd)
	if h.m.overlay != overlayNone {
		t.Fatal("confirmation from a covered view opened")
	}
}

func TestDialogDoesNotReplaceOpenOverlay(t *testing.T) {
	t.Run("prompt", func(t *testing.T) {
		h := newHarness(t)
		_, confirm := h.m.Update(uitest.KeyPress("d"))
		var submitted []string
		h.send(Prompt("Name", "", func(s string) tea.Cmd { submitted = append(submitted, s); return nil }))
		h.typeText("abc")
		h.send(confirm)
		if h.m.overlay != overlayPrompt || h.m.prompt.Value() != "abc" {
			t.Fatalf("overlay %v value %q: the prompt was replaced", h.m.overlay, h.m.prompt.Value())
		}
		h.press("enter")
		if len(submitted) != 1 || submitted[0] != "abc" {
			t.Errorf("submitted %v", submitted)
		}
	})
	t.Run("command bar", func(t *testing.T) {
		h := newHarness(t)
		_, confirm := h.m.Update(uitest.KeyPress("d"))
		h.press(":")
		h.typeText("im")
		h.send(confirm)
		if h.m.overlay != overlayCommand || h.m.command.Value() != "im" {
			t.Fatalf("overlay %v value %q: the command bar was replaced", h.m.overlay, h.m.command.Value())
		}
	})
}

func TestPushAfterQuitClosesView(t *testing.T) {
	h := newHarness(t)
	_, cmd := h.m.Update(uitest.KeyPress("l"))
	h.press("q")
	pm := uitest.Run(t, cmd)[0].(pushMsg)
	h.m.Update(pm)
	if d := pm.view.(*detailView); d.closed != 1 {
		t.Errorf("view pushed after quit closed %d times, want 1", d.closed)
	}
}

func TestEveryViewClosedExactlyOnce(t *testing.T) {
	h := newHarness(t)
	var details []*detailView
	pushDetail := func() {
		h.press("l")
		details = append(details, h.top().(*detailView))
	}
	pushDetail()
	h.press("esc") // pop
	pushDetail()
	h.press(":")
	h.typeText("vol")
	h.press("enter") // replace (closes containers and the second detail)
	h.press(":")
	h.typeText("co")
	h.press("enter") // replace again
	pushDetail()
	h.press("q")
	h.m.Close() // as main's deferred Close does
	for i, d := range details {
		if d.closed != 1 {
			t.Errorf("detail %d closed %d times", i, d.closed)
		}
	}
	for name, vs := range h.views {
		for i, v := range vs {
			if v.closed != 1 {
				t.Errorf("%s view %d closed %d times", name, i, v.closed)
			}
		}
	}
}

func TestStaleSnapshotsIgnored(t *testing.T) {
	snap := loadSnapshot(t)
	h := newHarness(t)
	count := func() int {
		n := 0
		for _, m := range h.containers().got {
			if _, ok := m.(store.SnapshotMsg); ok {
				n++
			}
		}
		return n
	}
	h.update(store.SnapshotMsg{Snapshot: snap})
	if count() != 1 || h.m.snap.Seq() != snap.Seq() {
		t.Fatalf("snapshot not delivered (views got %d)", count())
	}
	h.update(store.SnapshotMsg{Snapshot: snap})             // repeated
	h.update(store.SnapshotMsg{Snapshot: store.Snapshot{}}) // older
	if count() != 1 || h.m.snap.Seq() != snap.Seq() {
		t.Errorf("stale snapshots delivered: views got %d", count())
	}
}

// loadSnapshot returns the first snapshot a store publishes for an empty
// fake engine.
func loadSnapshot(t *testing.T) store.Snapshot {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	msgs := make(chan tea.Msg)
	st := store.New(dockerfake.New(), func(m tea.Msg) {
		select {
		case msgs <- m:
		case <-ctx.Done():
		}
	})
	done := make(chan struct{})
	go func() { defer close(done); _ = st.Run(ctx) }()
	defer func() { cancel(); <-done }()
	timeout := time.After(5 * time.Second)
	for {
		select {
		case m := <-msgs:
			if s, ok := m.(store.SnapshotMsg); ok {
				return s.Snapshot
			}
		case <-timeout:
			t.Fatal("no snapshot from the store")
		}
	}
}

type foregroundRanMsg struct{}

func TestForegroundRunsOnlyWhenInFront(t *testing.T) {
	ran := func() tea.Msg { return foregroundRanMsg{} }
	ranIn := func(msgs []tea.Msg) bool {
		for _, m := range msgs {
			if _, ok := m.(foregroundRanMsg); ok {
				return true
			}
		}
		return false
	}

	// From the top view with nothing open: runs.
	h := newHarness(t)
	if !ranIn(h.send(tagCmd(h.m.topID(), Foreground(ran, "dropped")))) {
		t.Error("not run from the top view")
	}

	// From a view below the top: dropped with the given status.
	h = newHarness(t)
	root := h.m.topID()
	h.press("l") // push a detail view
	if ranIn(h.send(tagCmd(root, Foreground(ran, "shell not opened")))) {
		t.Error("run from a view below the top")
	}
	if !strings.Contains(h.statusLine(), "shell not opened") {
		t.Errorf("status = %q", h.statusLine())
	}

	// With an overlay open: dropped, and the overlay stays.
	h = newHarness(t)
	h.press("?")
	if ranIn(h.send(tagCmd(h.m.topID(), Foreground(ran, "dropped")))) {
		t.Error("run with the help overlay open")
	}
	if h.m.overlay != overlayHelp {
		t.Error("overlay closed")
	}
}

func TestTrackProgressUpdatesIndicator(t *testing.T) {
	h := newHarness(t)
	progress := make(chan string, 1)
	release := make(chan struct{})
	work := func() tea.Msg {
		<-release
		close(progress)
		return store.ActionResultMsg{Label: "pull redis:7"}
	}
	_, cmd := h.m.Update(trackStartMsg{text: "pulling redis:7", cmd: work, progress: progress})
	if st := h.statusLine(); !strings.Contains(st, "pulling redis:7") {
		t.Fatalf("status %q", st)
	}
	id := h.m.tasks[0].id

	SendLatest(progress, "pulling redis:7: 1/3 layers")
	SendLatest(progress, "pulling redis:7: 2/3 layers") // replaces the unread value
	msg := listenProgress(id, progress)()
	if p, ok := msg.(trackProgressMsg); !ok || p.text != "pulling redis:7: 2/3 layers" {
		t.Fatalf("progress message %#v", msg)
	}
	_, next := h.m.Update(msg)
	if next == nil {
		t.Fatal("no further receive pending on the progress channel")
	}
	if st := h.statusLine(); !strings.Contains(st, "pulling redis:7: 2/3 layers") {
		t.Errorf("status %q, want the latest progress", st)
	}

	close(release)
	h.send(cmd)
	if st := h.statusLine(); st != "✓ pull redis:7: done" {
		t.Errorf("status after the task %q", st)
	}
	// The closed channel ends the pending receive without a message.
	if msg := next(); msg != nil {
		t.Errorf("receive after close returned %#v", msg)
	}
	// A late update for a finished task changes nothing.
	h.m.Update(trackProgressMsg{id: id, text: "stale"})
	if strings.Contains(h.statusLine(), "stale") {
		t.Error("progress of a finished task shown")
	}
}

func TestTrackWithoutProgressListensToNothing(t *testing.T) {
	if listenProgress(1, nil) != nil {
		t.Error("listenProgress(nil) returned a command")
	}
}

func TestActionResultDetail(t *testing.T) {
	h := newHarness(t)
	h.update(store.ActionResultMsg{Label: "prune dangling images", Detail: "reclaimed 450MB"})
	if st := h.statusLine(); st != "✓ prune dangling images: reclaimed 450MB" {
		t.Errorf("status %q", st)
	}
}

// --- resource tabs: switching keys ---

// rootName returns the name of the resource the stack's root view is.
func (h *harness) rootName() string {
	h.t.Helper()
	return h.m.resources[h.m.rootIdx].Name
}

// onlyView fails the test unless the stack holds exactly one view, the
// newest view of resource name, and returns it.
func (h *harness) onlyView(name string) *listView {
	h.t.Helper()
	vs := h.views[name]
	if len(vs) == 0 {
		h.t.Fatalf("no %s view was created", name)
	}
	v := vs[len(vs)-1]
	if len(h.m.stack) != 1 || h.top() != View(v) {
		h.t.Fatalf("stack has %d views with %T on top, want only the newest %s view", len(h.m.stack), h.top(), name)
	}
	if got := h.rootName(); got != name {
		h.t.Errorf("active tab %q, want %q", got, name)
	}
	return v
}

func TestNewWithAliasSetsActiveTab(t *testing.T) {
	h := newHarnessAt(t, "im")
	h.onlyView("images")
	if hd := h.location(); !strings.HasPrefix(hd, "drydock > images") {
		t.Errorf("location %q", hd)
	}
}

func TestDigitSwitchesResource(t *testing.T) {
	h := newHarness(t)
	h.press("2")
	h.onlyView("images")
	if hd := h.location(); !strings.HasPrefix(hd, "drydock > images") {
		t.Errorf("location %q, want drydock > images", hd)
	}
	if h.containers().closed != 1 {
		t.Errorf("containers view closed %d times, want 1", h.containers().closed)
	}
	h.press("3")
	h.onlyView("volumes")
	h.press("4")
	h.onlyView("projects")
	if hd := h.location(); !strings.HasPrefix(hd, "drydock > projects") {
		t.Errorf("location %q, want drydock > projects", hd)
	}
	h.press("5")
	h.onlyView("networks")
	if hd := h.location(); !strings.HasPrefix(hd, "drydock > networks") {
		t.Errorf("location %q, want drydock > networks", hd)
	}
	h.press("1")
	h.onlyView("containers")
}

// TestDigitWithoutResourceIsNoop checks that a number key with no resource
// behind it does nothing and is not passed to the view, which must never
// see a reserved switching key.
func TestDigitWithoutResourceIsNoop(t *testing.T) {
	var got []string
	m := New([]Resource{
		{Name: "containers", New: func(store.Snapshot) View { return &keyRecorder{keys: &got} }},
		{Name: "images", New: func(store.Snapshot) View { return newListView("images") }},
		{Name: "volumes", New: func(store.Snapshot) View { return newListView("volumes") }},
	}, "containers")
	v := m.top()
	for _, k := range []string{"4", "5"} {
		_, cmd := m.Update(uitest.KeyPress(k))
		if cmd != nil {
			t.Errorf("%s without a resource behind it returned a command", k)
		}
		if m.top() != v || len(m.stack) != 1 || m.rootIdx != 0 {
			t.Errorf("%s changed the stack: %d views, root %d", k, len(m.stack), m.rootIdx)
		}
	}
	if len(got) != 0 {
		t.Errorf("view received keys %q, want none", got)
	}
}

// keyRecorder is a root view that records the key presses it receives.
type keyRecorder struct {
	detailView
	keys *[]string
}

func (v *keyRecorder) Update(msg tea.Msg) tea.Cmd {
	if k, ok := msg.(tea.KeyPressMsg); ok {
		*v.keys = append(*v.keys, k.String())
	}
	return nil
}

func TestTabCyclesResources(t *testing.T) {
	h := newHarnessAt(t, "volumes")
	h.press("tab")
	h.onlyView("projects")
	h.press("tab")
	h.onlyView("networks")
	h.press("tab") // wraps from the fifth to the first
	h.onlyView("containers")
	h.press("tab")
	h.onlyView("images")

	h = newHarness(t)
	h.press("shift+tab") // wraps from the first to the fifth
	h.onlyView("networks")
	h.press("shift+tab")
	h.onlyView("projects")
	h.press("shift+tab")
	h.onlyView("volumes")
	h.press("shift+tab")
	h.onlyView("images")
}

func TestDigitFromDrillDownReplacesStack(t *testing.T) {
	h := newHarness(t)
	h.press("j", "l") // logs of web
	d, ok := h.top().(*detailView)
	if !ok {
		t.Fatalf("top %T, want the detail view", h.top())
	}
	h.press("3")
	h.onlyView("volumes")
	if d.closed != 1 || h.containers().closed != 1 {
		t.Errorf("closed: detail %d, containers %d; want 1 each", d.closed, h.containers().closed)
	}

	// The active resource's key from a drill-down gives a fresh root.
	h = newHarness(t)
	h.press("j", "l")
	h.press("1")
	if got := len(h.views["containers"]); got != 2 {
		t.Fatalf("%d containers views created, want 2", got)
	}
	fresh := h.onlyView("containers")
	if fresh.selected() != "c1" {
		t.Errorf("fresh root selected %q, want the first row", fresh.selected())
	}
}

func TestActiveTabKeyAtRootKeepsView(t *testing.T) {
	h := newHarness(t)
	h.press("/")
	h.typeText("w")
	h.press("enter", "j") // web, worker -> worker
	c := h.containers()
	h.press("1")
	if len(h.views["containers"]) != 1 || c.closed != 0 {
		t.Fatal("1 replaced the active root view")
	}
	if c.table.Filter() != "w" || c.selected() != "c3" {
		t.Errorf("after 1: filter %q selected %q, want w and c3", c.table.Filter(), c.selected())
	}
	// Tab wrapping onto the active resource (a single resource) is a no-op too.
	only := New([]Resource{{Name: "containers", New: func(store.Snapshot) View { return newListView("containers") }}}, "containers")
	v := only.top()
	only.Update(uitest.KeyPress("tab"))
	only.Update(uitest.KeyPress("shift+tab"))
	if only.top() != v {
		t.Error("tab with a single resource replaced the root view")
	}
}

func TestCommandOnActiveRootStillReplaces(t *testing.T) {
	h := newHarness(t)
	h.press("/")
	h.typeText("w")
	h.press("enter")
	h.press(":")
	h.typeText("containers")
	h.press("enter")
	if got := len(h.views["containers"]); got != 2 {
		t.Fatalf("%d containers views created, want 2", got)
	}
	if v := h.onlyView("containers"); v.table.Filter() != "" {
		t.Errorf("new root has filter %q", v.table.Filter())
	}
}

func TestCommandSetsActiveTab(t *testing.T) {
	h := newHarness(t)
	h.press(":")
	h.typeText("vol")
	h.press("enter")
	h.onlyView("volumes")
	h.press(":")
	h.typeText("pr")
	h.press("enter")
	h.onlyView("projects")
	h.press("1")
	h.onlyView("containers")
}

func TestSwitchKeysTypedIntoFilter(t *testing.T) {
	h := newHarnessAt(t, "images")
	img := h.onlyView("images")
	h.press("/")
	h.press("2", "tab", "1")
	if f := img.table.Filter(); f != "21" {
		t.Errorf("filter %q, want 21", f)
	}
	h.onlyView("images")
}

func TestSwitchKeysIgnoredInOverlays(t *testing.T) {
	t.Run("help", func(t *testing.T) {
		h := newHarness(t)
		h.press("?", "2", "tab", "shift+tab", "3", "4")
		if h.m.overlay != overlayHelp {
			t.Error("help closed")
		}
		h.onlyView("containers")
	})
	t.Run("prompt", func(t *testing.T) {
		h := newHarness(t)
		var got string
		h.send(Prompt("Name", "", func(s string) tea.Cmd { got = s; return nil }))
		h.press("2", "3", "4", "enter")
		if got != "234" {
			t.Errorf("prompt submitted %q, want 234", got)
		}
		h.onlyView("containers")
	})
	t.Run("confirm", func(t *testing.T) {
		h := newHarness(t)
		h.press("d", "2") // any key but y cancels; it must not switch
		h.onlyView("containers")
	})
	t.Run("command bar", func(t *testing.T) {
		h := newHarness(t)
		h.press(":", "2", "esc")
		h.onlyView("containers")
	})
}

// --- resource tabs: rendering ---

var _ Positioner = (*listView)(nil)

// tabsLine returns the styled tab strip line (the second screen line).
func (h *harness) tabsLine() string {
	h.t.Helper()
	lines := strings.Split(h.m.render(), "\n")
	if len(lines) < 2 {
		h.t.Fatalf("screen has %d lines", len(lines))
	}
	return lines[1]
}

// loaded delivers a loaded snapshot, so the tabs show counts.
func (h *harness) loaded() {
	h.t.Helper()
	h.update(store.SnapshotMsg{Snapshot: loadSnapshot(h.t)})
}

func TestTabsShowCounts(t *testing.T) {
	st := components.Styles
	h := newHarness(t)
	// Pills are padded by one cell on each side and joined by one space.
	before := ansi.Strip(h.tabsLine())
	if !strings.HasPrefix(before, "  1 containers   2 images   3 volumes   4 projects   5 networks  ") {
		t.Errorf("tabs before the first load %q, want no counts", before)
	}
	h.loaded()
	const loadedTabs = "  1 containers (12)   2 images (34)   3 volumes (5)   4 projects (3)   5 networks (6)  "
	line := h.tabsLine()
	if plain := ansi.Strip(line); !strings.HasPrefix(plain, loadedTabs) {
		t.Errorf("tabs %q, want parenthesized counts", plain)
	}
	for _, want := range []string{
		st.TabPillActive.Render("1 containers (12)"),
		st.TabPill.Render("2 images (34)"),
		st.TabPill.Render("3 volumes (5)"),
		st.TabPill.Render("4 projects (3)"),
		st.TabPill.Render("5 networks (6)"),
	} {
		if !strings.Contains(line, want) {
			t.Errorf("tabs %q lack %q", line, want)
		}
	}
	h.press("2")
	line = h.tabsLine()
	if !strings.Contains(line, st.TabPill.Render("1 containers (12)")) || !strings.Contains(line, st.TabPillActive.Render("2 images (34)")) {
		t.Errorf("after 2 the images tab is not the highlighted one: %q", line)
	}
	// Active and inactive pills are padded alike: switching never moves
	// the labels.
	if plain := ansi.Strip(line); !strings.HasPrefix(plain, loadedTabs) {
		t.Errorf("labels moved when switching tabs: %q", plain)
	}
}

func TestTabsCountsNotYetLoaded(t *testing.T) {
	st := components.Styles
	h := newHarness(t)
	line := h.tabsLine()
	if strings.ContainsAny(ansi.Strip(line), "()") {
		t.Errorf("tabs %q show counts before the first load", ansi.Strip(line))
	}
	for _, want := range []string{
		st.TabPillActive.Render("1 containers"),
		st.TabPill.Render("2 images"),
		st.TabPill.Render("3 volumes"),
		st.TabPill.Render("4 projects"),
		st.TabPill.Render("5 networks"),
	} {
		if !strings.Contains(line, want) {
			t.Errorf("tabs %q lack %q", ansi.Strip(line), ansi.Strip(want))
		}
	}
}

func TestTabsCountIgnoresViewRows(t *testing.T) {
	// The count is the resource's engine total, whatever the view lists:
	// here the containers view lists 3 rows of the 12 the engine reports.
	h := newHarness(t)
	h.loaded()
	plain, top := ansi.Strip(h.tabsLine()), h.frameTopLine()
	if !strings.Contains(plain, "1 containers (12)") || !strings.HasSuffix(top, " 1/3 ─╮") {
		t.Errorf("tabs %q, top edge %q, want containers 12 and position 1/3", plain, top)
	}
}

func TestTabsHighlightFollowsRootOfDrillDown(t *testing.T) {
	st := components.Styles
	h := newHarnessAt(t, "images")
	h.loaded()
	h.send(Push(newListView("containers", row("c2", "web", "nginx:1.27", "Up"))))
	if len(h.m.stack) != 2 {
		t.Fatalf("stack has %d views, want 2", len(h.m.stack))
	}
	line := h.tabsLine()
	if !strings.Contains(line, st.TabPillActive.Render("2 images (34)")) || !strings.Contains(line, st.TabPill.Render("1 containers (12)")) {
		t.Errorf("tabs %q, want images highlighted after the drill-down", line)
	}
	// The detail view on top reports no position.
	h.press("l")
	if plain := strings.TrimRight(ansi.Strip(h.tabsLine()), " "); strings.Contains(plain, "/") {
		t.Errorf("tabs %q show a position for a view without one", plain)
	}
}

func TestTabsNarrowUseAliases(t *testing.T) {
	st := components.Styles
	h := newHarness(t)
	h.loaded()
	// Full pills plus the position need 1+85+1+3+1 = 91 cells, short ones
	// 1+58+1+3+1 = 64.
	const width = 72
	h.update(tea.WindowSizeMsg{Width: width, Height: 10})
	line := h.tabsLine()
	if strings.Contains(ansi.Strip(line), "containers") {
		t.Errorf("narrow tabs %q use the full names", ansi.Strip(line))
	}
	for _, want := range []string{st.TabPillActive.Render("1 co (12)"), st.TabPill.Render("2 im (34)"), st.TabPill.Render("3 vol (5)"), st.TabPill.Render("4 pr (3)"), st.TabPill.Render("5 net (6)")} {
		if !strings.Contains(line, want) {
			t.Errorf("narrow tabs %q lack %q", ansi.Strip(line), ansi.Strip(want))
		}
	}
	if w := ansi.StringWidth(line); w != width {
		t.Errorf("tabs line is %d cells, want %d", w, width)
	}
	if plain := ansi.Strip(line); strings.Contains(plain, "…") {
		t.Errorf("narrow tabs %q are clipped, want the short form in full", plain)
	}

	// The full names are used exactly when they fit.
	for _, tc := range []struct {
		width int
		full  bool
	}{{91, true}, {90, false}, {64, false}} {
		h.update(tea.WindowSizeMsg{Width: tc.width, Height: 10})
		plain := ansi.Strip(h.tabsLine())
		if got := strings.Contains(plain, "5 networks (6)"); got != tc.full {
			t.Errorf("width %d: tabs %q, full names %v, want %v", tc.width, plain, got, tc.full)
		}
		if strings.Contains(plain, "…") {
			t.Errorf("width %d: tabs %q are clipped", tc.width, plain)
		}
	}

	// A resource without an alias keeps its name. Full pills need
	// 1+26+1+3+1 = 32 cells with the 0/0 position, short ones 24.
	m := New([]Resource{
		{Name: "containers", Aliases: []string{"co"}, New: func(store.Snapshot) View { return newListView("containers") }},
		{Name: "secrets", New: func(store.Snapshot) View { return newListView("secrets") }},
	}, "containers")
	m.Update(tea.WindowSizeMsg{Width: 28, Height: 10})
	if got := ansi.Strip(strings.Split(m.render(), "\n")[1]); !strings.HasPrefix(got, "  1 co   2 secrets  ") {
		t.Errorf("tabs %q, want the alias and the bare name", got)
	}
}

func TestTabsPositionWinsWhenNarrow(t *testing.T) {
	st := components.Styles
	h := newHarness(t)
	h.loaded()
	h.press("/")
	h.typeText("w")
	h.press("enter") // 1/2 of 3
	for _, w := range []int{30, 16, 12, 11} {
		h.update(tea.WindowSizeMsg{Width: w, Height: 10})
		line := h.tabsLine()
		if !strings.HasSuffix(line, st.Position.Render("1/2 of 3")+" ") {
			t.Errorf("width %d: tabs %q do not end with the full position", w, ansi.Strip(line))
		}
		if got := ansi.StringWidth(line); got != w {
			t.Errorf("width %d: tabs line is %d cells", w, got)
		}
	}
}

func TestPositionText(t *testing.T) {
	for _, tc := range []struct {
		sel, listed, total int
		filtered           bool
		marked, hidden     int
		want               string
	}{
		{3, 12, 12, false, 0, 0, "3/12"},
		{1, 5, 12, true, 0, 0, "1/5 of 12"},
		{0, 0, 12, true, 0, 0, "0/0 of 12"},
		{1, 12, 12, true, 0, 0, "1/12 of 12"},
		{0, 0, 0, false, 0, 0, "0/0"},
		// Spec "Marked rows" and "Hidden marked rows".
		{3, 12, 12, false, 4, 0, "3/12 · 4 marked"},
		{1, 5, 12, true, 4, 1, "1/5 of 12 · 4 marked, 1 hidden"},
		{0, 0, 12, true, 2, 2, "0/0 of 12 · 2 marked, 2 hidden"},
		// Inconsistent counts never show a hidden count without marks, or
		// more hidden rows than marked ones.
		{3, 12, 12, false, 0, 3, "3/12"},
		{3, 12, 12, false, -1, 0, "3/12"},
		{1, 5, 12, true, 2, 5, "1/5 of 12 · 2 marked, 2 hidden"},
	} {
		if got := formatPosition(tc.sel, tc.listed, tc.total, tc.filtered, tc.marked, tc.hidden); got != tc.want {
			t.Errorf("formatPosition(%d, %d, %d, %v, %d, %d) = %q, want %q",
				tc.sel, tc.listed, tc.total, tc.filtered, tc.marked, tc.hidden, got, tc.want)
		}
	}

	h := newHarness(t)
	// At 100x30 the position is in the frame's top edge.
	pos := func() string {
		f := strings.Fields(strings.TrimSuffix(h.frameTopLine(), " ─╮"))
		if i := slices.Index(f, "of"); i > 0 {
			return strings.Join(f[i-1:], " ")
		}
		return f[len(f)-1]
	}
	if got := pos(); got != "1/3" {
		t.Errorf("position %q, want 1/3", got)
	}
	h.press("j")
	if got := pos(); got != "2/3" {
		t.Errorf("after j position %q, want 2/3", got)
	}
	h.press("/")
	h.typeText("zzz")
	if got := pos(); got != "0/0 of 3" {
		t.Errorf("filter matching nothing: position %q, want 0/0 of 3", got)
	}
	h.press("esc")
	h.press("3") // the volumes view lists nothing
	if got := pos(); got != "0/0" {
		t.Errorf("empty volumes: position %q, want 0/0", got)
	}
}

func TestShortTerminalHasNoTabs(t *testing.T) {
	h := newHarness(t)
	h.loaded()
	h.update(tea.WindowSizeMsg{Width: 80, Height: 4})
	lines := strings.Split(h.screen(), "\n")
	if len(lines) != 4 {
		t.Fatalf("screen has %d lines, want 4:\n%s", len(lines), h.screen())
	}
	if !strings.HasPrefix(strings.TrimSpace(lines[0]), "drydock > containers") {
		t.Errorf("first line %q, want the header", lines[0])
	}
	if strings.Contains(h.screen(), "1 containers") {
		t.Errorf("tab strip shown at height 4:\n%s", h.screen())
	}
	if !strings.HasPrefix(strings.TrimSpace(lines[1]), "NAME") {
		t.Errorf("content line %q, want the table header", lines[1])
	}
	if !strings.Contains(lines[3], " l  logs") {
		t.Errorf("footer %q, want the key hints", lines[3])
	}
	if c := h.containers(); c.table.Len() != 3 {
		t.Fatalf("setup: %d rows", c.table.Len())
	}
	if _, ch := h.m.contentSize(); ch != 2 {
		t.Errorf("content height %d at height 4, want 2", ch)
	}
	// An error still reaches the status area, in the footer line.
	h.send(Error("boom"))
	lines = strings.Split(h.screen(), "\n")
	if got := lines[len(lines)-1]; !strings.HasPrefix(got, " ✗ boom ") || !strings.HasSuffix(strings.TrimRight(got, " "), "q  quit") {
		t.Errorf("footer line %q, want the error and the global hints", got)
	}

	h.update(tea.WindowSizeMsg{Width: 80, Height: 5})
	lines = strings.Split(h.screen(), "\n")
	// At 80 columns the five tabs use their aliases.
	if len(lines) != 5 || !strings.Contains(lines[1], "1 co (12)") {
		t.Errorf("at height 5 the tab strip is missing:\n%s", h.screen())
	}
	if _, ch := h.m.contentSize(); ch != 2 {
		t.Errorf("content height %d at height 5, want 2", ch)
	}
}

// --- footer and help overlay ---

// The footer keeps whole hints at every width: the view's hints while they
// fit beside the global group, then ? more in place of ? help, then the
// global group shrinks.
func TestFooterFitsWholeHints(t *testing.T) {
	h := newHarness(t)
	footer := func() string {
		lines := strings.Split(h.screen(), "\n")
		return strings.TrimRight(lines[len(lines)-1], " ")
	}
	const (
		view   = "  l  logs   d  delete   /  filter"
		global = " :  command   .  actions   ?  help   q  quit"
		more   = " :  command   .  actions   ?  more   q  quit"
		noCmd  = " .  actions   ?  more   q  quit"
		noQuit = " .  actions   ?  more"
		onlyQ  = " ?  more"
	)
	// The edges, the view hints (32 cells), the gap and the global group
	// (44 cells).
	full := 2 + len(view) - 1 + 2 + len(global)
	for _, tc := range []struct {
		width      int
		left, rest string
	}{
		{full, view, global},
		{full - 1, "  l  logs   d  delete", more},
		{full - 12, "  l  logs   d  delete", more},
		{full - 13, "  l  logs", more},
		{full - 24, "  l  logs", more},
		{full - 25, "", more},
		// The drop order: `: command`, `q quit`, `. actions`, then `? help`.
		{2 + len(more), "", more},
		{45, "  l  logs", noCmd},
		{2 + len(noCmd), "", noCmd},
		{2 + len(noQuit), "", noQuit},
		{2 + len(onlyQ), "", onlyQ},
	} {
		h.update(tea.WindowSizeMsg{Width: tc.width, Height: 10})
		got := footer()
		// Only padding between the kept view hints and the right group.
		mid, ok := strings.CutPrefix(got, tc.left)
		if ok {
			mid, ok = strings.CutSuffix(mid, tc.rest)
		}
		if !ok || strings.TrimSpace(mid) != "" {
			t.Errorf("width %d: footer %q, want %q at the left and %q at the right", tc.width, got, tc.left, tc.rest)
		}
	}
}

// shellView is a list view whose `x shell` key applies only to rows whose
// status starts with "Up".
type shellView struct{ *listView }

var keyShell = key.NewBinding(key.WithKeys("x"), key.WithHelp("x", "shell"))

func (v shellView) KeyHelp() []key.Binding {
	shell := keyShell
	if r, ok := v.table.Selected(); !ok || !strings.HasPrefix(r.Cells[2], "Up") {
		shell.SetEnabled(false)
	}
	return []key.Binding{keyLogs, shell}
}

func TestHelpDimsDisabledKeys(t *testing.T) {
	st := components.Styles
	m := New([]Resource{{Name: "containers", New: func(store.Snapshot) View {
		return shellView{newListView("containers",
			row("c1", "web", "nginx", "Up 5 minutes"),
			row("c3", "worker", "alpine", "Exited (0)"))}
	}}}, "containers")
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m.Update(uitest.KeyPress("j")) // worker: shell does not apply
	m.Update(uitest.KeyPress("?"))
	help := m.helpView()
	// The fill between a keycap and its description depends on the
	// column's widest key, so only its presence is checked.
	dimmed := regexp.MustCompile(regexp.QuoteMeta(st.HelpKeyDim.Render("x")) + " +" + regexp.QuoteMeta(st.FooterDesc.Render("shell")))
	if !dimmed.MatchString(help) {
		t.Errorf("help does not list x shell dimmed:\n%q", help)
	}
	if enabled := regexp.MustCompile(regexp.QuoteMeta(st.FooterKey.Render("l")) + " +logs"); !enabled.MatchString(help) {
		t.Errorf("help does not list l logs as enabled:\n%q", help)
	}
	if strings.Contains(m.footerView(), "shell") {
		t.Error("footer shows the disabled x shell")
	}
	m.Update(uitest.KeyPress("esc"))
	m.Update(uitest.KeyPress("k")) // web: shell applies
	if !regexp.MustCompile(regexp.QuoteMeta(st.FooterKey.Render("x")) + " +shell").MatchString(m.helpView()) {
		t.Error("help does not list x shell as enabled on a running row")
	}
}

func TestHelpListsSwitchKeysOnce(t *testing.T) {
	h := newHarness(t)
	h.press("?")
	s := h.screen()
	if !regexp.MustCompile(`1-5/tab +switch resource`).MatchString(s) {
		t.Errorf("help lacks the full switch entry:\n%s", s)
	}
	for _, k := range []string{"shift+tab", "tab "} {
		if strings.Contains(s, k) && !strings.Contains(s, "1-5/"+k) {
			t.Errorf("help lists %q on its own:\n%s", k, s)
		}
	}
	if !strings.Contains(s, "close ─╯") {
		t.Errorf("help lacks the close hint:\n%s", s)
	}
}

// TestPromptScrollsAtTerminalWidth checks that the root sizes an open
// prompt's input for the terminal, when it opens and on resize, so long
// typed text scrolls inside the dialog instead of wrapping or being cut,
// with the cursor kept in view.
func TestPromptScrollsAtTerminalWidth(t *testing.T) {
	var b strings.Builder
	for i := range 30 {
		fmt.Fprintf(&b, "%02d,", i) // every 3-character run occurs once
	}
	typed := b.String()
	h := newHarness(t)
	h.send(Prompt("Volume name", "name", nil))
	h.typeText(typed)
	for range 43 {
		h.press("left")
	}
	pos := len(typed) - 43
	for _, w := range []int{80, 30} {
		h.update(tea.WindowSizeMsg{Width: w, Height: 24})
		d := strings.Split(ansi.Strip(h.m.overlayView()), "\n")
		if len(d) != 3 {
			t.Fatalf("width %d: prompt has %d lines, want 3 (typed text wrapped?):\n%s", w, len(d), strings.Join(d, "\n"))
		}
		for i, l := range d {
			if lw := ansi.StringWidth(l); lw > w {
				t.Errorf("width %d: prompt line %d is %d cells wide", w, i, lw)
			}
		}
		in := strings.Trim(d[1], "│ ")
		shown, ok := strings.CutPrefix(in, "> ")
		start := strings.Index(typed, shown)
		if !ok || shown == "" || start < 0 {
			t.Fatalf("width %d: input line %q is not a part of the typed text", w, in)
		}
		if pos < start || pos > start+len(shown) {
			t.Errorf("width %d: cursor %d outside the shown text [%d, %d)", w, pos, start, start+len(shown))
		}
	}
}

// --- show/hide signal (Activatable) ---

// activeView is a list view that records, in a log shared with other views,
// every Init, SetActive and Close call it gets, as "name:event". onActive,
// if set, is the command SetActive returns.
type activeView struct {
	*listView
	log      *[]string
	onActive func(active bool) tea.Cmd
}

func newActiveView(name string, log *[]string) *activeView {
	return &activeView{listView: newListView(name, row("c1", "db", "postgres", "")), log: log}
}

func (v *activeView) record(event string) { *v.log = append(*v.log, v.name+":"+event) }

func (v *activeView) Init() tea.Cmd {
	v.record("init")
	return nil
}

func (v *activeView) SetActive(active bool) tea.Cmd {
	if active {
		v.record("active")
	} else {
		v.record("inactive")
	}
	if v.onActive != nil {
		return v.onActive(active)
	}
	return nil
}

func (v *activeView) Close() {
	v.record("close")
	v.listView.Close()
}

var _ Activatable = (*activeView)(nil)

// newActiveHarness is a harness whose resource views ("containers" and
// "images") are activeViews logging into log, starting on containers.
func newActiveHarness(t *testing.T, log *[]string) *harness {
	t.Helper()
	h := &harness{t: t, views: map[string][]*listView{}}
	mk := func(name string) func(store.Snapshot) View {
		return func(store.Snapshot) View {
			v := newActiveView(name, log)
			h.views[name] = append(h.views[name], v.listView)
			return v
		}
	}
	h.m = New([]Resource{
		{Name: "containers", New: mk("containers")},
		{Name: "images", New: mk("images")},
	}, "containers")
	h.m.after = func(time.Duration, func(time.Time) tea.Msg) tea.Cmd { return nil }
	h.send(h.m.Init())
	h.update(tea.WindowSizeMsg{Width: 100, Height: 30})
	return h
}

func checkLog(t *testing.T, step string, log *[]string, want ...string) {
	t.Helper()
	if !slices.Equal(*log, want) {
		t.Errorf("%s: calls %q, want %q", step, *log, want)
	}
	*log = nil
}

func TestInitActivatesRootView(t *testing.T) {
	var log []string
	newActiveHarness(t, &log)
	checkLog(t, "Init", &log, "containers:init", "containers:active")
}

func TestPushAndPopSwitchActivity(t *testing.T) {
	var log []string
	h := newActiveHarness(t, &log)
	log = nil
	root := h.top()

	child := newActiveView("logs", &log)
	h.send(Push(child))
	if h.top() != View(child) {
		t.Fatalf("top is %T after push, want the pushed view", h.top())
	}
	checkLog(t, "push", &log, "containers:inactive", "logs:init", "logs:active")

	h.press("esc")
	if h.top() != root {
		t.Fatalf("top is %T after esc, want the root view", h.top())
	}
	checkLog(t, "esc", &log, "logs:close", "containers:active")

	h.press("esc") // at the root: nothing to pop, nothing to activate
	checkLog(t, "esc at root", &log)
}

// TestPushNonActivatableView checks that views without SetActive
// are pushed and popped as before, next to views that have it.
func TestPushNonActivatableView(t *testing.T) {
	var log []string
	h := newActiveHarness(t, &log)
	log = nil
	d := &detailView{crumbs: []string{"detail"}}
	h.send(Push(d))
	checkLog(t, "push", &log, "containers:inactive")
	h.press("esc")
	if d.closed != 1 {
		t.Errorf("popped view closed %d times, want 1", d.closed)
	}
	checkLog(t, "esc", &log, "containers:active")
}

func TestSwitchTabActivatesNewRoot(t *testing.T) {
	var log []string
	h := newActiveHarness(t, &log)
	h.send(Push(newActiveView("logs", &log)))
	log = nil

	h.press(":")
	h.typeText("images")
	h.press("enter")
	checkLog(t, "switch", &log, "logs:close", "containers:close", "images:init", "images:active")

	// The closed views get nothing more, whatever happens next.
	h.send(Push(newActiveView("logs2", &log)))
	h.press("esc")
	checkLog(t, "after switch", &log, "images:inactive", "logs2:init", "logs2:active", "logs2:close", "images:active")
}

func TestOverlaysDoNotChangeActivity(t *testing.T) {
	var log []string
	h := newActiveHarness(t, &log)
	log = nil

	h.press("?")
	if h.m.overlay != overlayHelp {
		t.Fatal("? did not open help")
	}
	h.press("?")
	h.press("d") // the list view asks for a confirmation
	if h.m.overlay != overlayConfirm {
		t.Fatal("d did not open the confirmation")
	}
	h.press("n")
	h.send(Prompt("Name", "", nil))
	h.press("esc")
	h.press(":")
	h.press("esc")
	if h.m.overlay != overlayNone {
		t.Fatalf("overlay %v still open", h.m.overlay)
	}
	checkLog(t, "overlays", &log)
}

// TestSetActiveCommandsAreTagged checks that the commands SetActive returns
// carry the view's origin: a push requested on deactivation arrives after
// another view covers the requester, so it is dropped, while one requested
// on activation by the top view is honored.
func TestSetActiveCommandsAreTagged(t *testing.T) {
	var log []string
	h := newActiveHarness(t, &log)
	root := h.top().(*activeView)
	late := &detailView{crumbs: []string{"late"}}
	root.onActive = func(active bool) tea.Cmd {
		if active {
			return nil
		}
		return Push(late)
	}
	child := newActiveView("logs", &log)
	grand := &detailView{crumbs: []string{"grand"}}
	child.onActive = func(active bool) tea.Cmd {
		if active {
			return Push(grand)
		}
		return nil
	}

	h.send(Push(child))
	if late.closed != 1 {
		t.Errorf("push requested by the covered view: closed %d times, want 1 (dropped)", late.closed)
	}
	if len(h.m.stack) != 3 || h.top() != View(grand) {
		t.Errorf("stack has %d views with top %T, want the push requested by the active view honored", len(h.m.stack), h.top())
	}
}

// pushOrigins returns the origins of the push requests among msgs.
func pushOrigins(msgs []tea.Msg) []uint64 {
	var out []uint64
	for _, msg := range msgs {
		if p, ok := msg.(pushMsg); ok {
			out = append(out, p.origin)
		}
	}
	return out
}

// TestActivationCommandsCarryTopOrigin checks that the command returned with
// every SetActive(true) (from Init, pop and replace) is tagged with the id of
// the view it activates, not left untagged (which is always accepted) or
// tagged with another view's id.
func TestActivationCommandsCarryTopOrigin(t *testing.T) {
	var log []string
	pushOnActive := func(active bool) tea.Cmd {
		if !active {
			return nil
		}
		return Push(&detailView{crumbs: []string{"x"}})
	}
	m := New([]Resource{
		{Name: "containers", New: func(store.Snapshot) View {
			v := newActiveView("containers", &log)
			v.onActive = pushOnActive
			return v
		}},
		{Name: "images", New: func(store.Snapshot) View {
			v := newActiveView("images", &log)
			v.onActive = pushOnActive
			return v
		}},
	}, "containers")
	m.after = func(time.Duration, func(time.Time) tea.Msg) tea.Cmd { return nil }

	check := func(step string, cmd tea.Cmd) {
		t.Helper()
		got := pushOrigins(uitest.Run(t, cmd))
		if want := []uint64{m.topID()}; !slices.Equal(got, want) {
			t.Errorf("%s: push origins %v, want %v (the activated view)", step, got, want)
		}
	}
	check("Init", m.Init())

	m.push(&detailView{crumbs: []string{"detail"}})
	_, cmd := m.Update(uitest.KeyPress("esc"))
	check("pop", cmd)

	check("replace", m.switchTo(1))
}

// TestReplacedRootRequestsAreDropped checks that a push requested by a root
// view after a tab switch replaced it is dropped without touching the new
// root's activity.
func TestReplacedRootRequestsAreDropped(t *testing.T) {
	var log []string
	h := newActiveHarness(t, &log)
	oldID := h.m.topID()
	h.press(":")
	h.typeText("images")
	h.press("enter")
	log = nil

	late := newActiveView("late", &log)
	h.update(pushMsg{view: late, origin: oldID})
	checkLog(t, "stale push", &log, "late:close")
	if len(h.m.stack) != 1 {
		t.Errorf("stack has %d views, want the stale push dropped", len(h.m.stack))
	}
}

// TestNoActivityAfterQuit checks that quitting only closes views, and that a
// push arriving afterwards is closed without being initialized or activated.
func TestNoActivityAfterQuit(t *testing.T) {
	var log []string
	h := newActiveHarness(t, &log)
	h.send(Push(newActiveView("logs", &log)))
	log = nil

	if msgs := h.press("ctrl+c"); !uitest.IsQuit(msgs) {
		t.Fatal("ctrl+c did not quit")
	}
	h.update(pushMsg{view: newActiveView("late", &log)})
	h.press("esc")
	checkLog(t, "quit", &log, "logs:close", "containers:close", "late:close")
}

// --- marking: position and help ---

// markView is a list view whose rows can be marked with Space and Ctrl+A,
// as the resource views do.
type markView struct{ *listView }

var _ Marker = markView{}

func newMarkView(name string, rows ...components.Row) markView {
	return markView{newListView(name, rows...)}
}

func (v markView) Update(msg tea.Msg) tea.Cmd {
	if kp, ok := msg.(tea.KeyPressMsg); ok {
		if handled, cmd := v.table.Update(kp); handled {
			return cmd
		}
		switch {
		case key.Matches(kp, keys.Mark):
			v.table.ToggleMark(nil)
			return nil
		case key.Matches(kp, keys.MarkAll):
			v.table.MarkAllListed(nil)
			return nil
		}
	}
	return v.listView.Update(msg)
}

func (v markView) Back() bool                  { return v.table.Back() || v.table.ClearMarks() }
func (v markView) Marks() (marked, hidden int) { return v.table.MarkCounts() }

// markModel returns a model whose only resource is a markView listing
// three containers, at 100x30.
func markModel(t *testing.T) (*Model, markView) {
	t.Helper()
	var v markView
	m := New([]Resource{{Name: "containers", New: func(store.Snapshot) View {
		v = newMarkView("containers",
			row("c1", "db", "postgres:16", "Up 2 hours"),
			row("c2", "web", "nginx:1.27", "Up 5 minutes"),
			row("c3", "worker", "alpine", "Exited (0)"))
		return v
	}}}, "containers")
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	return m, v
}

func TestPositionShowsMarks(t *testing.T) {
	m, _ := markModel(t)
	pos := func() string { return strings.TrimSpace(ansi.Strip(m.positionView())) }
	if got := pos(); got != "1/3" {
		t.Fatalf("position %q, want 1/3", got)
	}
	m.Update(uitest.KeyPress("space")) // marks db, selects web
	m.Update(uitest.KeyPress("space")) // marks web, selects worker
	if got := pos(); got != "3/3 · 2 marked" {
		t.Errorf("position %q, want 3/3 · 2 marked", got)
	}
	m.Update(uitest.KeyPress("/"))
	for _, r := range "work" {
		m.Update(uitest.KeyPress(string(r)))
	}
	m.Update(uitest.KeyPress("enter"))
	if got := pos(); got != "1/1 of 3 · 2 marked, 2 hidden" {
		t.Errorf("filtered position %q, want 1/1 of 3 · 2 marked, 2 hidden", got)
	}
	m.Update(uitest.KeyPress("esc")) // clears the filter, keeps the marks
	if got := pos(); got != "3/3 · 2 marked" {
		t.Errorf("after clearing the filter position %q, want 3/3 · 2 marked", got)
	}
	m.Update(uitest.KeyPress("esc")) // clears the marks (spec "Marks cleared")
	if got := pos(); got != "3/3" {
		t.Errorf("after clearing the marks position %q, want 3/3", got)
	}
}

func TestHelpListsMarkingKeys(t *testing.T) {
	st := components.Styles
	m, _ := markModel(t)
	footer := m.footerView()
	m.Update(uitest.KeyPress("?"))
	help := m.helpView()
	for _, want := range []string{
		regexp.QuoteMeta(st.FooterKey.Render("space")) + " +mark",
		regexp.QuoteMeta(st.FooterKey.Render("ctrl+a")) + " +mark all",
	} {
		if !regexp.MustCompile(want).MatchString(help) {
			t.Errorf("help lacks %q, enabled:\n%q", want, help)
		}
	}
	// They are in their own Marking section, after the view's own keys. The
	// order is read from the sections, not from the text, which the help
	// overlay may lay out in columns.
	view, marking := -1, -1
	for i, sec := range m.helpSections() {
		for _, e := range sec.entries {
			switch {
			case sec.title == "Marking" && e.key == "space":
				marking = i
			case sec.title != "Marking" && e.desc == "delete":
				view = i
			}
		}
	}
	if view < 0 || marking < view {
		t.Errorf("marking keys not in a Marking section after the view keys (view %d, marking %d):\n%s", view, marking, ansi.Strip(help))
	}
	if strings.Contains(footer, "space") || strings.Contains(footer, "ctrl+a") || strings.Contains(footer, "mark") {
		t.Errorf("footer shows a marking key: %q", ansi.Strip(footer))
	}
	if want := layoutLine(m.width, leftSlot{kind: leftHints, hints: hints([]key.Binding{keyLogs, keyDelete, keys.Table.Filter})}, globalGroup()); footer != want {
		t.Errorf("footer %q, want the view hints unchanged", ansi.Strip(footer))
	}
}

func TestHelpMarkingKeysNeverDimmed(t *testing.T) {
	st := components.Styles
	orig := keys.Mark
	t.Cleanup(func() { keys.Mark = orig })
	keys.Mark.SetEnabled(false)
	m, _ := markModel(t)
	m.Update(uitest.KeyPress("?"))
	if want := regexp.QuoteMeta(st.FooterKey.Render("space")) + " +mark"; !regexp.MustCompile(want).MatchString(m.helpView()) {
		t.Errorf("help lists space dimmed:\n%q", m.helpView())
	}
	if keys.Mark.Enabled() {
		t.Error("helpView changed the shared binding")
	}
}

func TestHelpWithoutMarkerHasNoMarkingKeys(t *testing.T) {
	h := newHarness(t) // listView does not implement Marker
	h.press("?")
	help := ansi.Strip(h.m.helpView())
	for _, k := range []string{"space", "ctrl+a", "mark"} {
		if strings.Contains(help, k) {
			t.Errorf("help of a view without marking lists %q:\n%s", k, help)
		}
	}
}

func TestHelpMarkerWithoutKeyHelp(t *testing.T) {
	m := New([]Resource{{Name: "volumes", New: func(store.Snapshot) View {
		return bareMarkView{newMarkView("volumes")}
	}}}, "volumes")
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m.Update(uitest.KeyPress("?"))
	help := ansi.Strip(m.helpView())
	for _, want := range []string{`── Marking ─`, `space +mark`, `ctrl\+a +mark all`} {
		if !regexp.MustCompile(want).MatchString(help) {
			t.Errorf("help lacks %q:\n%s", want, help)
		}
	}
	// With no keys of its own, the view's section is left out.
	if strings.Contains(help, "Volumes") {
		t.Errorf("help shows an empty Volumes section:\n%s", help)
	}
}

// bareMarkView is a markView with no key bindings of its own.
type bareMarkView struct{ markView }

func (bareMarkView) KeyHelp() []key.Binding { return nil }

// scrollView is a detail view reporting a fixed scroll position.
type scrollView struct {
	detailView
	first, last, total int
	ok                 bool
}

func (v *scrollView) ScrollPosition() (first, last, total int, ok bool) {
	return v.first, v.last, v.total, v.ok
}

var _ Scroller = (*scrollView)(nil)

// scrollPosShown pushes v on a harness of the given size and returns the
// plain tab line.
func scrollPosShown(t *testing.T, v *scrollView, width, height int) string {
	t.Helper()
	h := newHarness(t)
	h.update(tea.WindowSizeMsg{Width: width, Height: height})
	h.send(Push(v))
	if h.m.top() != View(v) {
		t.Fatal("scroll view not pushed")
	}
	return ansi.Strip(h.tabsLine())
}

func TestScrollPosition(t *testing.T) {
	for _, tc := range []struct {
		name               string
		first, last, total int
		want               string
	}{
		{"middle of an inspection", 13, 24, 40, "13-24/40 · 60%"},
		{"everything fits", 1, 8, 8, "1-8/8 · 100%"},
		{"percent rounds down", 1, 5, 40, "1-5/40 · 12%"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := formatScroll(tc.first, tc.last, tc.total); got != tc.want {
				t.Errorf("formatScroll(%d, %d, %d) = %q, want %q", tc.first, tc.last, tc.total, got, tc.want)
			}
			v := &scrollView{detailView: detailView{crumbs: []string{"doc", "inspect"}}, first: tc.first, last: tc.last, total: tc.total, ok: true}
			h := newHarness(t)
			h.send(Push(v))
			if got := strings.TrimSpace(ansi.Strip(h.m.positionView())); got != tc.want {
				t.Errorf("positionView() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestScrollPositionWithoutFrame(t *testing.T) {
	// 80x11 is too short for the content frame: the position is shown at
	// the right of the tab strip.
	v := &scrollView{detailView: detailView{crumbs: []string{"doc", "inspect"}}, first: 1, last: 5, total: 40, ok: true}
	line := scrollPosShown(t, v, 80, 11)
	if !strings.HasSuffix(line, " 1-5/40 · 12% ") {
		t.Errorf("tab line %q does not end with the scroll position", line)
	}
	if !strings.Contains(line, "containers") {
		t.Errorf("tab line %q lost the tabs", line)
	}
}

func TestScrollPositionHiddenWithoutLines(t *testing.T) {
	v := &scrollView{detailView: detailView{crumbs: []string{"web", "logs"}}, ok: false}
	line := scrollPosShown(t, v, 80, 11)
	if strings.ContainsAny(line, "%/") {
		t.Errorf("tab line %q shows a position for a view with no lines", line)
	}
}

func TestFormatScrollClampsOutOfRange(t *testing.T) {
	for _, tc := range []struct {
		first, last, total int
		want               string
	}{
		{0, 50, 40, "1-40/40 · 100%"},
		{9, 5, 10, "5-5/10 · 50%"},
	} {
		if got := formatScroll(tc.first, tc.last, tc.total); got != tc.want {
			t.Errorf("formatScroll(%d, %d, %d) = %q, want %q", tc.first, tc.last, tc.total, got, tc.want)
		}
	}
}

// bothView is a list view that also reports a scroll position.
type bothView struct{ markView }

func (bothView) ScrollPosition() (first, last, total int, ok bool) { return 1, 5, 40, true }

var (
	_ Positioner = bothView{}
	_ Scroller   = bothView{}
)

func TestListPositionWinsOverScrollPosition(t *testing.T) {
	m := New([]Resource{{Name: "containers", New: func(store.Snapshot) View {
		return bothView{newMarkView("containers", row("c1", "db", "postgres:16", "Up 2 hours"))}
	}}}, "containers")
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	if got := strings.TrimSpace(ansi.Strip(m.positionView())); got != "1/1" {
		t.Errorf("positionView() = %q, want the list position 1/1", got)
	}
}

func TestEmptyScrollWindowHidden(t *testing.T) {
	for _, tc := range []struct{ first, last, total int }{
		{1, 0, 0},    // no lines
		{1, 0, 40},   // zero-height window
		{-3, -1, 10}, // nonsense from a misbehaving view
	} {
		v := &scrollView{detailView: detailView{crumbs: []string{"doc", "inspect"}}, first: tc.first, last: tc.last, total: tc.total, ok: true}
		h := newHarness(t)
		h.send(Push(v))
		if got := ansi.Strip(h.m.positionView()); got != "" {
			t.Errorf("ScrollPosition %v with ok true: positionView() = %q, want none", tc, got)
		}
	}
}

// --- Pop and ReplaceTop ---

func TestPopFromTopViewPopsIt(t *testing.T) {
	var log []string
	h := newActiveHarness(t, &log)
	child := newActiveView("child", &log)
	h.send(Push(child))
	log = nil
	_, cmd := h.m.Update(popMsg{origin: h.m.topID()})
	h.send(cmd)
	if h.top() == View(child) || len(h.m.stack) != 1 {
		t.Fatalf("stack has %d views, top %T", len(h.m.stack), h.top())
	}
	checkLog(t, "pop", &log, "child:close", "containers:active")
}

func TestPopFromViewNoLongerOnTopDoesNothing(t *testing.T) {
	h := newHarness(t)
	h.press("l")
	below := h.m.stack[0].id
	d := h.top().(*detailView)
	h.update(popMsg{origin: below})
	if len(h.m.stack) != 2 || h.top() != View(d) || d.closed != 0 {
		t.Fatalf("stale pop changed the stack: %d views", len(h.m.stack))
	}
}

func TestPopViaCommandIsTaggedWithItsView(t *testing.T) {
	h := newHarness(t)
	h.press("l")
	tagged := tagCmd(h.m.topID(), Pop())
	h.press("esc") // the view is gone before the request lands
	h.press("l")   // another view is on top now
	d := h.top().(*detailView)
	h.send(tagged)
	if len(h.m.stack) != 2 || d.closed != 0 {
		t.Fatal("a pop from a view that is gone popped another view")
	}
}

func TestPopWithOverlayOpenDoesNothing(t *testing.T) {
	h := newHarness(t)
	h.press("l")
	h.send(Prompt("Name", "", func(string) tea.Cmd { return nil }))
	h.update(popMsg{origin: h.m.topID()})
	if len(h.m.stack) != 2 {
		t.Fatal("pop closed a view under an open dialog")
	}
}

func TestPopOnRootViewDoesNothing(t *testing.T) {
	h := newHarness(t)
	h.update(popMsg{origin: h.m.topID()})
	h.update(popMsg{})
	if len(h.m.stack) != 1 {
		t.Fatalf("root view popped: %d views", len(h.m.stack))
	}
}

func TestReplaceTopSwapsTopViewAndCrumbs(t *testing.T) {
	h := newHarness(t)
	h.press("l")
	old := h.top().(*detailView)
	nv := &detailView{crumbs: []string{"db", "run"}}
	_, cmd := h.m.Update(replaceTopMsg{view: nv, origin: h.m.topID()})
	h.send(cmd)
	if len(h.m.stack) != 2 || h.top() != View(nv) {
		t.Fatalf("stack has %d views, top %T", len(h.m.stack), h.top())
	}
	if old.closed != 1 || nv.closed != 0 {
		t.Errorf("closed: old %d, new %d, want 1, 0", old.closed, nv.closed)
	}
	c := h.m.crumbs()
	if len(c) < 2 || c[len(c)-2] != "db" || c[len(c)-1] != "run" {
		t.Errorf("crumbs %q do not reflect the new view", c)
	}
	if nv.w == 0 || nv.h == 0 {
		t.Error("the new view was not sized")
	}
}

func TestReplaceTopDroppedClosesNewView(t *testing.T) {
	t.Run("stale origin", func(t *testing.T) {
		h := newHarness(t)
		h.press("l")
		old := h.top().(*detailView)
		nv := &detailView{}
		h.update(replaceTopMsg{view: nv, origin: h.m.stack[0].id})
		if nv.closed != 1 || old.closed != 0 || h.top() != View(old) {
			t.Fatalf("new closed %d, old closed %d", nv.closed, old.closed)
		}
	})
	t.Run("overlay open", func(t *testing.T) {
		h := newHarness(t)
		h.press("l")
		h.send(Prompt("Name", "", func(string) tea.Cmd { return nil }))
		nv := &detailView{}
		h.update(replaceTopMsg{view: nv, origin: h.m.topID()})
		if nv.closed != 1 || len(h.m.stack) != 2 {
			t.Fatalf("new closed %d, %d views", nv.closed, len(h.m.stack))
		}
	})
	t.Run("root view", func(t *testing.T) {
		h := newHarness(t)
		root := h.top()
		nv := &detailView{}
		h.update(replaceTopMsg{view: nv, origin: h.m.topID()})
		if nv.closed != 1 || h.top() != root || len(h.m.stack) != 1 {
			t.Fatalf("new closed %d, %d views", nv.closed, len(h.m.stack))
		}
	})
}

func TestReplaceTopDoesNotActivateRevealedView(t *testing.T) {
	var log []string
	h := newActiveHarness(t, &log)
	h.send(Push(newActiveView("a", &log)))
	log = nil
	h.send(tagCmd(h.m.topID(), ReplaceTop(newActiveView("b", &log))))
	checkLog(t, "replace", &log, "a:close", "b:init", "b:active")
	h.press("esc")
	checkLog(t, "esc", &log, "b:close", "containers:active")
}

func TestReplaceTopAfterQuitClosesView(t *testing.T) {
	h := newHarness(t)
	h.press("l")
	h.press("q")
	nv := &detailView{}
	h.m.Update(replaceTopMsg{view: nv})
	if nv.closed != 1 {
		t.Errorf("view replaced in after quit closed %d times, want 1", nv.closed)
	}
}

func TestReplaceTopNilViewIsIgnored(t *testing.T) {
	h := newHarness(t)
	h.press("l")
	h.update(replaceTopMsg{origin: h.m.topID()})
	if len(h.m.stack) != 2 {
		t.Fatalf("a nil view changed the stack: %d views", len(h.m.stack))
	}
}

func TestQuitAfterReplaceTopClosesEveryViewOnce(t *testing.T) {
	h := newHarness(t)
	h.press("l")
	old := h.top().(*detailView)
	nv := &detailView{}
	h.send(tagCmd(h.m.topID(), ReplaceTop(nv)))
	h.press("q")
	h.m.Close()
	if old.closed != 1 || nv.closed != 1 {
		t.Errorf("closed: old %d, new %d, want 1, 1", old.closed, nv.closed)
	}
}

func TestPopAndReplaceTopInBatchCarryOrigin(t *testing.T) {
	for name, mk := range map[string]func() tea.Cmd{
		"pop":     func() tea.Cmd { return tea.Batch(nil, Pop()) },
		"replace": func() tea.Cmd { return tea.Batch(ReplaceTop(&detailView{})) },
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			h.press("l")
			cmd := tagCmd(h.m.topID(), mk())
			h.press("esc")
			h.press("l")
			d := h.top().(*detailView)
			h.send(cmd)
			if len(h.m.stack) != 2 || h.top() != View(d) || d.closed != 0 {
				t.Fatal("a request from a view that is gone acted on another view")
			}
		})
	}
}

package ui

import (
	"strconv"
	"strings"
	"testing"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/alexnakagama/drydock/internal/store"
	"github.com/alexnakagama/drydock/internal/ui/keys"
)

// --- statusText ---

// statusText returns the status parts the old status line showed, without
// its leading space and unfitted, or "" with nothing to show.
func TestStatusText(t *testing.T) {
	for _, tc := range []struct {
		name string
		set  func(h *harness)
		want string
	}{
		{"none", func(*harness) {}, ""},
		{"error", func(h *harness) { h.send(Error("boom")) }, "✗ boom"},
		{"success", func(h *harness) { h.send(Success("stop web: done")) }, "✓ stop web: done"},
		{"task", func(h *harness) { h.m.tasks = []task{{id: 1, text: "pulling nginx"}} }, spinnerFrames[0] + " pulling nginx"},
		{"tasks", func(h *harness) {
			h.m.tasks = []task{{id: 1, text: "a"}, {id: 2, text: "pulling nginx"}}
		}, spinnerFrames[0] + " pulling nginx (+1 more)"},
		{"error and task", func(h *harness) {
			h.m.tasks = []task{{id: 1, text: "pulling"}}
			h.send(Error("boom"))
		}, "✗ boom  ·  " + spinnerFrames[0] + " pulling"},
		{"engine unreachable", func(h *harness) {
			h.update(store.ConnectionMsg{State: store.StateDisconnected, Reason: "dial unix: refused"})
		}, "engine unreachable: dial unix: refused"},
		{"engine unreachable hidden by an error", func(h *harness) {
			h.update(store.ConnectionMsg{State: store.StateDisconnected, Reason: "refused"})
			h.send(Error("boom"))
		}, "✗ boom"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			tc.set(h)
			if got := ansi.Strip(h.m.statusText()); got != tc.want {
				t.Errorf("statusText %q, want %q", got, tc.want)
			}
		})
	}
}

// --- layoutFooter ---

// footerTestHints are the containers view's hints, in priority order. With
// keycaps they take, joined, 8, 18, 29, 40, 53, 66, 78, 95, 107, 126, 137
// and 151 cells.
func footerTestHints() []string {
	var bs []key.Binding
	for _, h := range [][2]string{
		{"l", "logs"}, {"s", "stop"}, {"p", "pause"}, {"x", "shell"}, {"i", "inspect"}, {"r", "restart"},
		{"d", "delete"}, {"a", "all/running"}, {"/", "filter"}, {"P", "prune stopped"}, {"t", "stats"}, {"o", "sort cpu"},
	} {
		bs = append(bs, key.NewBinding(key.WithKeys(h[0]), key.WithHelp(h[0], h[1])))
	}
	return hints(bs)
}

// Plain forms of the right groups' hints.
const (
	plainCommand = " :  command"
	plainHelp    = " ?  help"
	plainMore    = " ?  more"
	plainQuit    = " q  quit"
	plainEnter   = " enter  apply"
	plainEsc     = " esc  cancel"
	plainClose   = " esc  close"
)

// checkFooterLine checks what holds for every footer line: it is exactly
// width cells, and each of the given hints is either shown whole or not
// at all. It returns the line without styling.
func checkFooterLine(t *testing.T, name, line string, width int, all []string) string {
	t.Helper()
	if w := ansi.StringWidth(line); w != width {
		t.Errorf("%s: line is %d cells, want %d: %q", name, w, width, ansi.Strip(line))
	}
	plain := ansi.Strip(line)
	// A cut hint would show its key's keycap without any whole hint for
	// that key (`? help` and `? more` share theirs).
	byKey := map[string][]string{}
	for _, h := range all {
		h = ansi.Strip(h)
		k := strings.SplitN(strings.TrimPrefix(h, " "), " ", 2)[0]
		byKey[k] = append(byKey[k], h)
	}
	for k, hs := range byKey {
		if !strings.Contains(plain, " "+k+"  ") {
			continue
		}
		whole := false
		for _, h := range hs {
			whole = whole || strings.Contains(plain, h)
		}
		if !whole {
			t.Errorf("%s: a hint for %q is cut in %q", name, k, plain)
		}
	}
	return plain
}

func TestLayoutFooterViewHints(t *testing.T) {
	view := footerTestHints()
	for _, tc := range []struct {
		width int
		kept  int      // leading view hints shown
		right []string // the right group, in order
	}{
		{200, 12, []string{plainCommand, plainHelp, plainQuit}},
		{130, 8, []string{plainCommand, plainMore, plainQuit}},
		{100, 5, []string{plainCommand, plainMore, plainQuit}},
		{60, 2, []string{plainCommand, plainMore, plainQuit}},
		{30, 1, []string{plainMore, plainQuit}}, // `: command` dropped first
		{12, 0, []string{plainMore}},            // then `q quit`
		{9, 0, nil},                             // not even `? more` fits with the edges
	} {
		name := "width " + strconv.Itoa(tc.width)
		line := layoutFooter(tc.width, leftSlot{kind: leftHints, hints: view}, globalGroup())
		plain := checkFooterLine(t, name, line, tc.width, append(view, plainCommand, plainHelp, plainMore, plainQuit))
		if strings.Contains(plain, "…") {
			t.Errorf("%s: %q is cut", name, plain)
		}
		var want strings.Builder
		for i, h := range view[:tc.kept] {
			if i > 0 {
				want.WriteString(hintSep)
			}
			want.WriteString(ansi.Strip(h))
		}
		if !strings.HasPrefix(plain, " "+want.String()) {
			t.Errorf("%s: %q, want the first %d view hints at the left", name, plain, tc.kept)
		}
		if tc.kept < len(view) && strings.Contains(plain, ansi.Strip(view[tc.kept])) {
			t.Errorf("%s: %q shows more than %d view hints", name, plain, tc.kept)
		}
		right := strings.Join(tc.right, hintSep)
		if !strings.HasSuffix(strings.TrimRight(plain, " "), right) || (len(tc.right) > 0 && !strings.HasSuffix(plain, right+" ")) {
			t.Errorf("%s: %q, want the right group %q right-aligned with one trailing space", name, plain, right)
		}
		// `? more` is shown exactly when a view hint was dropped (and it fits).
		if more := strings.Contains(plain, plainMore); more != (tc.kept < len(view) && len(tc.right) > 0) {
			t.Errorf("%s: ? more shown %v with %d of %d view hints", name, more, tc.kept, len(view))
		}
		if tc.kept > 0 && tc.width > 30 {
			// At least footerGap cells between the left part and the group.
			if i := strings.Index(plain, right); i < 0 || !strings.HasSuffix(plain[:i], strings.Repeat(" ", footerGap)) {
				t.Errorf("%s: %q, want at least %d cells before the right group", name, plain, footerGap)
			}
		}
	}
}

func TestLayoutFooterSkipsDisabled(t *testing.T) {
	off := key.NewBinding(key.WithKeys("x"), key.WithHelp("x", "shell"))
	off.SetEnabled(false)
	line := layoutFooter(200, leftSlot{kind: leftHints, hints: hints([]key.Binding{keyLogs, off, keyDelete})}, globalGroup())
	plain := ansi.Strip(line)
	if !strings.HasPrefix(plain, "  l  logs   d  delete ") || strings.Contains(plain, "shell") {
		t.Errorf("footer %q, want l logs then d delete and no x shell", plain)
	}
	if !strings.HasSuffix(plain, plainCommand+hintSep+plainHelp+hintSep+plainQuit+" ") {
		t.Errorf("footer %q, want the global group with ? help", plain)
	}
}

func TestLayoutFooterStatus(t *testing.T) {
	right := []string{plainCommand, plainHelp, plainQuit}
	for _, tc := range []struct {
		name      string
		width     int
		status    string
		withGroup bool
		cut       bool
	}{
		{"short at 130", 130, "✓ stop web: done", true, false},
		{"short at 100", 100, "✓ stop web: done", true, false},
		{"short at 60", 60, "✓ stop web: done", true, false},
		// 2 edges + 27 + 2 gap + 31 = 62 > 60: the status takes the line.
		{"beside room exceeded at 60", 60, "✗ " + strings.Repeat("e", 25), false, false},
		{"exactly beside at 62", 62, "✗ " + strings.Repeat("e", 25), true, false},
		{"long at 100", 100, "✗ " + strings.Repeat("e", 80), false, false},
		{"wider than the line at 100", 100, "✗ " + strings.Repeat("e", 150), false, true},
		// At 30 the group is `? help  q quit` (18 cells).
		{"short at 30", 30, "✓ ok", true, false},
		{"wider than the line at 30", 30, "✗ " + strings.Repeat("e", 40), false, true},
		{"at 12", 12, "✓ ok", false, false},
	} {
		line := layoutFooter(tc.width, leftSlot{kind: leftStatus, text: tc.status}, globalGroup())
		plain := checkFooterLine(t, tc.name, line, tc.width, nil)
		hasGroup := strings.Contains(plain, plainQuit) || strings.Contains(plain, plainHelp)
		if hasGroup != tc.withGroup {
			t.Errorf("%s: %q, right group shown %v, want %v", tc.name, plain, hasGroup, tc.withGroup)
		}
		if strings.Contains(plain, plainMore) {
			t.Errorf("%s: %q shows ? more with a status", tc.name, plain)
		}
		cut := strings.Contains(plain, "…")
		if cut != tc.cut {
			t.Errorf("%s: %q, cut %v, want %v", tc.name, plain, cut, tc.cut)
		}
		if cut && !strings.HasSuffix(plain, "…") {
			t.Errorf("%s: %q, want the status to end in …", tc.name, plain)
		}
		if !cut && !strings.HasPrefix(plain, " "+tc.status) {
			t.Errorf("%s: %q, want the whole status at the left", tc.name, plain)
		}
		if tc.withGroup && tc.width >= 60 && !strings.HasSuffix(plain, strings.Join(right, hintSep)+" ") {
			t.Errorf("%s: %q, want the full global group", tc.name, plain)
		}
	}
}

func TestLayoutFooterRightGroupOrder(t *testing.T) {
	// The input group drops `enter` before `esc`.
	for _, tc := range []struct {
		width int
		want  string
	}{
		{40, plainEnter + hintSep + plainEsc},
		{2 + 13 + 2 + 12, plainEnter + hintSep + plainEsc},
		{2 + 13 + 2 + 12 - 1, plainEsc},
		{2 + 12, plainEsc},
		{2 + 12 - 1, ""},
	} {
		plain := checkFooterLine(t, "input", layoutFooter(tc.width, leftSlot{}, inputGroup()), tc.width, []string{plainEnter, plainEsc})
		if got := strings.TrimSpace(plain); got != strings.TrimSpace(tc.want) {
			t.Errorf("input group at %d: %q, want %q", tc.width, got, strings.TrimSpace(tc.want))
		}
	}
	// The help overlay's group drops `esc close` before `?`.
	closeHelp := keys.Global.Back
	closeHelp.SetHelp("esc", "close")
	help := group(hintRank{b: keys.Global.Help, drop: 1}, hintRank{b: closeHelp, drop: 0})
	for _, tc := range []struct {
		width int
		want  string
	}{
		{40, plainHelp + hintSep + plainClose},
		{2 + 8 + 2 + 11 - 1, plainHelp},
		{2 + 8, plainHelp},
	} {
		plain := checkFooterLine(t, "help", layoutFooter(tc.width, leftSlot{}, help), tc.width, nil)
		if got := strings.TrimSpace(plain); got != strings.TrimSpace(tc.want) {
			t.Errorf("help group at %d: %q, want %q", tc.width, got, strings.TrimSpace(tc.want))
		}
	}
}

func TestLayoutFooterCommandBar(t *testing.T) {
	for _, tc := range []struct {
		width     int
		room      int
		withGroup bool
	}{
		{130, 130 - 2 - 27 - 2, true},
		{80, 80 - 2 - 27 - 2, true},
		{45, 45 - 2 - 27 - 2, true},
		{2 + 27 + 2 + minCommandWidth, minCommandWidth, true},
		{2 + 27 + 2 + minCommandWidth - 1, 2 + 27 + 2 + minCommandWidth - 1 - 2, false},
		{30, 28, false},
		{12, 10, false},
	} {
		name := "command bar at " + strconv.Itoa(tc.width)
		room, keep := commandRoom(tc.width, inputGroup())
		if room != tc.room || keep != tc.withGroup {
			t.Errorf("%s: commandRoom %d, %v, want %d, %v", name, room, keep, tc.room, tc.withGroup)
		}
		input := ":" + strings.Repeat("x", 200)
		plain := checkFooterLine(t, name, layoutFooter(tc.width, leftSlot{kind: leftInput, text: input}, inputGroup()), tc.width, nil)
		hasGroup := strings.HasSuffix(plain, plainEnter+hintSep+plainEsc+" ")
		if hasGroup != tc.withGroup {
			t.Errorf("%s: %q, keycaps shown %v, want %v", name, plain, hasGroup, tc.withGroup)
		}
		if !strings.HasPrefix(plain, " :x") {
			t.Errorf("%s: %q, want the input at the left", name, plain)
		}
	}
}

func TestLayoutFooterZeroWidth(t *testing.T) {
	for _, w := range []int{-1, 0} {
		if got := layoutFooter(w, leftSlot{kind: leftStatus, text: "x"}, globalGroup()); got != "" {
			t.Errorf("width %d: %q, want empty", w, got)
		}
	}
	for _, w := range []int{1, 2, 3} {
		for _, left := range []leftSlot{{}, {kind: leftHints, hints: footerTestHints()}, {kind: leftStatus, text: "✗ boom"}, {kind: leftInput, text: ":abc"}} {
			if got := ansi.StringWidth(layoutFooter(w, left, globalGroup())); got != w {
				t.Errorf("width %d, left %v: line is %d cells", w, left.kind, got)
			}
		}
	}
}

// --- footer line in the model ---

func (h *harness) footerLine() string {
	lines := strings.Split(h.screen(), "\n")
	return lines[len(lines)-1]
}

const plainGlobal = plainCommand + hintSep + plainHelp + hintSep + plainQuit

// Spec "Success message with global hints".
func TestFooterSuccessWithGlobalHints(t *testing.T) {
	h := newHarness(t)
	h.send(Success("stop web: done"))
	f := h.footerLine()
	if !strings.HasPrefix(f, " ✓ stop web: done ") || !strings.HasSuffix(f, plainGlobal+" ") {
		t.Errorf("footer %q, want the success message and the global hints", f)
	}
	if strings.Contains(f, " l  logs") {
		t.Errorf("footer %q shows the view hints beside a status", f)
	}
	if ansi.StringWidth(f) != 100 {
		t.Errorf("footer is %d cells", ansi.StringWidth(f))
	}
}

// Spec "Long error".
func TestFooterLongError(t *testing.T) {
	h := newHarness(t)
	msg := "stop web: " + strings.Repeat("engine error ", 7) // 2 + 101 cells: wider than the room beside the hints
	h.send(Error(msg))
	f := h.footerLine()
	if strings.Contains(f, plainQuit) || strings.Contains(f, plainHelp) {
		t.Errorf("footer %q, want the global hints hidden", f)
	}
	if !strings.HasPrefix(f, " ✗ stop web: engine error") || !strings.HasSuffix(f, "…") || ansi.StringWidth(f) != 100 {
		t.Errorf("footer %q, want the error across the full line", f)
	}
	// One that fits the line but not beside the hints is not cut.
	h.send(Error(strings.Repeat("e", 80)))
	if f := h.footerLine(); strings.Contains(f, "…") || strings.Contains(f, plainQuit) || !strings.Contains(f, strings.Repeat("e", 80)) {
		t.Errorf("footer %q, want the whole error and no global hints", f)
	}
}

// Spec "Status expires".
func TestFooterStatusExpires(t *testing.T) {
	h := newHarness(t)
	h.send(Success("stop web: done"))
	h.fire(func(msg tea.Msg) bool { _, ok := msg.(statusExpireMsg); return ok })
	f := h.footerLine()
	if strings.Contains(f, "stop web") || !strings.HasPrefix(f, "  l  logs   d  delete   /  filter ") || !strings.HasSuffix(f, plainGlobal+" ") {
		t.Errorf("footer %q, want the view hints back", f)
	}
}

// Spec "Engine unreachable".
func TestFooterEngineUnreachable(t *testing.T) {
	h := newHarness(t)
	h.update(store.ConnectionMsg{State: store.StateDisconnected, Reason: "dial unix: refused"})
	if f := h.footerLine(); !strings.HasPrefix(f, " engine unreachable: dial unix: refused ") || !strings.HasSuffix(f, plainGlobal+" ") {
		t.Errorf("footer %q, want why the engine is unreachable", f)
	}
}

// Spec "Open the command bar" and "Status hidden while typing".
func TestFooterCommandBar(t *testing.T) {
	h := newHarness(t)
	h.send(Error("boom"))
	h.press(":")
	f := h.footerLine()
	if !strings.HasPrefix(f, " :") || !strings.HasSuffix(f, plainEnter+hintSep+plainEsc+" ") {
		t.Errorf("footer %q, want the command bar and the input keycaps", f)
	}
	for _, bad := range []string{"boom", " l  logs", plainQuit} {
		if strings.Contains(f, bad) {
			t.Errorf("footer %q shows %q with the command bar open", f, bad)
		}
	}
	// The status comes back once the command bar closes.
	h.press("esc")
	if f := h.footerLine(); !strings.HasPrefix(f, " ✗ boom") {
		t.Errorf("footer %q after esc, want the error back", f)
	}
}

// Spec "Input focused": the input keys replace the global hints, the view's
// hints are hidden, and a status still takes the left part.
func TestFooterInputFocused(t *testing.T) {
	h := newHarness(t)
	h.press("/")
	if !h.m.top().InputFocused() {
		t.Fatal("setup: the filter is not focused")
	}
	f := h.footerLine()
	if strings.TrimSpace(f) != strings.TrimSpace(plainEnter+hintSep+plainEsc) || !strings.HasSuffix(f, plainEsc+" ") {
		t.Errorf("footer %q, want only the input keys at the right", f)
	}
	h.send(Error("boom"))
	if f := h.footerLine(); !strings.HasPrefix(f, " ✗ boom ") || !strings.HasSuffix(f, plainEnter+hintSep+plainEsc+" ") {
		t.Errorf("footer %q, want the error and the input keys", f)
	}
}

// The help overlay's keys, with a status at the left when there is one.
func TestFooterHelpOpen(t *testing.T) {
	h := newHarness(t)
	h.press("?")
	if f := h.footerLine(); strings.TrimSpace(f) != strings.TrimSpace(plainHelp+hintSep+plainClose) {
		t.Errorf("footer %q, want ? help and esc close", f)
	}
	h.send(Error("boom"))
	if f := h.footerLine(); !strings.HasPrefix(f, " ✗ boom ") || !strings.HasSuffix(f, plainHelp+hintSep+plainClose+" ") {
		t.Errorf("footer %q, want the error and ? help, esc close", f)
	}
	if got := h.statusLine(); got != "✗ boom" {
		t.Errorf("statusLine %q, want the error alone", got)
	}
}

// The harness's statusLine reads exactly the status, with every right
// group stripped, and "" only while the view's hints are shown.
func TestHarnessStatusLine(t *testing.T) {
	h := newHarness(t)
	if got, f := h.statusLine(), h.footerLine(); got != "" || !strings.HasPrefix(f, "  l  logs ") {
		t.Errorf("statusLine %q with footer %q, want \"\" beside the view hints", got, f)
	}
	h.send(Error("boom"))
	if got := h.statusLine(); got != "✗ boom" {
		t.Errorf("statusLine %q beside the global group, want the error alone", got)
	}
	h.press("/")
	if got := h.statusLine(); got != "✗ boom" {
		t.Errorf("statusLine %q beside the input keys, want the error alone", got)
	}
	h.press("esc")
	for _, w := range []int{60, 30, 25} {
		h.update(tea.WindowSizeMsg{Width: w, Height: 10})
		if got := h.statusLine(); got != "✗ boom" {
			t.Errorf("width %d: statusLine %q, want the error alone", w, got)
		}
	}
}

// Spec "No separate status line".
func TestNoSeparateStatusLine(t *testing.T) {
	h := newHarness(t)
	h.send(Success("stop web: done"))
	lines := strings.Split(h.screen(), "\n")
	if len(lines) != 30 {
		t.Fatalf("screen has %d lines", len(lines))
	}
	if !strings.HasPrefix(lines[29], " ✓ stop web: done") {
		t.Errorf("last line %q, want the footer line with the status", lines[29])
	}
	if !strings.HasPrefix(lines[28], "╰") {
		t.Errorf("line 29 %q, want the frame's bottom edge", lines[28])
	}
	// The content was 30 - 6 lines with a separate status line.
	if _, ch := h.m.contentSize(); ch != 30-6+1 {
		t.Errorf("content height %d, want %d", ch, 30-6+1)
	}
}

// --- command bar width ---

func TestCommandBarWidth(t *testing.T) {
	for _, tc := range []struct {
		width    int
		withKeys bool
	}{
		{80, true},
		{45, true},
		{30, false},
	} {
		name := "width " + strconv.Itoa(tc.width)
		h := newHarness(t)
		h.update(tea.WindowSizeMsg{Width: tc.width, Height: 24})
		h.press(":")
		room, _ := commandRoom(tc.width, inputGroup())
		for _, typed := range []string{"", "co", strings.Repeat("containers", 10)} {
			h.typeText(typed)
			raw := strings.Split(h.m.render(), "\n")
			footer := raw[len(raw)-1]
			if w := ansi.StringWidth(footer); w != tc.width {
				t.Errorf("%s, typed %d: footer is %d cells", name, len(typed), w)
			}
			if w := ansi.StringWidth(h.m.command.View()); w > room {
				t.Errorf("%s, typed %d: input is %d cells, room %d", name, len(typed), w, room)
			}
			plain := ansi.Strip(footer)
			if keys := strings.HasSuffix(plain, plainEnter+hintSep+plainEsc+" "); keys != tc.withKeys {
				t.Errorf("%s: %q, keycaps shown %v, want %v", name, plain, keys, tc.withKeys)
			}
			if strings.Contains(plain, "…") {
				t.Errorf("%s: %q, the input is cut instead of sized", name, plain)
			}
		}
		// The width follows a resize while the bar is open.
		h.update(tea.WindowSizeMsg{Width: tc.width + 20, Height: 24})
		room, _ = commandRoom(tc.width+20, inputGroup())
		if w := ansi.StringWidth(h.m.command.View()); w != room {
			t.Errorf("%s: after a resize the input is %d cells, want %d", name, w, room)
		}
	}
}

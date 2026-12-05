package ui

import (
	"slices"
	"strings"
	"testing"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/alexnakagama/drydock/internal/store"
	"github.com/alexnakagama/drydock/internal/ui/components"
	"github.com/alexnakagama/drydock/internal/ui/keys"
)

// menuStub is a view whose KeyHelp is a fixture and which records the keys
// it receives.
type menuStub struct {
	help    func() []key.Binding
	crumbs  []string
	focused bool
	got     []string
	react   func(k string) tea.Cmd
	closed  int
}

type menuDoneMsg struct{}

func (v *menuStub) Init() tea.Cmd { return nil }
func (v *menuStub) Update(msg tea.Msg) tea.Cmd {
	if kp, ok := msg.(tea.KeyPressMsg); ok {
		v.got = append(v.got, kp.String())
		if v.react != nil {
			return v.react(kp.String())
		}
	}
	return nil
}
func (v *menuStub) View() string         { return "stub" }
func (v *menuStub) SetSize(int, int)     {}
func (v *menuStub) Crumbs() []string     { return v.crumbs }
func (v *menuStub) Indicators() []string { return nil }
func (v *menuStub) KeyHelp() []key.Binding {
	if v.help == nil {
		return nil
	}
	return v.help()
}
func (v *menuStub) InputFocused() bool { return v.focused }
func (v *menuStub) Back() bool         { return false }
func (v *menuStub) Close()             { v.closed++ }

type menuDetailStub struct {
	*menuStub
	title string
	ok    bool
}

func (v menuDetailStub) Detail() (string, []components.DetailSection, bool) {
	return v.title, nil, v.ok
}

type menuMarkStub struct {
	*menuStub
	marked, hidden int
}

func (v menuMarkStub) Marks() (int, int) { return v.marked, v.hidden }

type menuDetailMarkStub struct {
	menuDetailStub
	marked, hidden int
}

func (v menuDetailMarkStub) Marks() (int, int) { return v.marked, v.hidden }

var (
	menuRestart = key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "restart"))
	menuStop    = key.NewBinding(key.WithKeys("s"), key.WithHelp("s", "stop"))
	menuDelete  = key.NewBinding(key.WithKeys("d"), key.WithHelp("d", "delete"))
)

func fixedHelp(bs ...key.Binding) func() []key.Binding {
	return func() []key.Binding { return bs }
}

// newMenuHarness returns a harness whose only resource is v, at 100x30.
func newMenuHarness(t *testing.T, v View) *harness {
	t.Helper()
	h := &harness{t: t, views: map[string][]*listView{}}
	h.m = New([]Resource{{Name: "stub", New: func(store.Snapshot) View { return v }}}, "stub")
	h.m.after = func(d time.Duration, fn func(time.Time) tea.Msg) tea.Cmd {
		h.timers = append(h.timers, timer{d: d, fn: fn})
		return nil
	}
	h.send(h.m.Init())
	h.update(tea.WindowSizeMsg{Width: 100, Height: 30})
	return h
}

func menuKeys(entries []menuEntry) []string {
	out := make([]string, len(entries))
	for i, e := range entries {
		out[i] = e.key
	}
	return out
}

func disabled(b key.Binding) key.Binding {
	b.SetEnabled(false)
	return b
}

func TestMenuEntries(t *testing.T) {
	noHelp := key.NewBinding(key.WithKeys("x"))
	noKeys := key.NewBinding(key.WithHelp("?", "nokeys"))
	stub := &menuStub{help: fixedHelp(
		menuRestart,
		disabled(menuDelete),
		keys.Table.Up, // navigation
		noHelp,
		noKeys,
		keys.Containers.Sort, // toggle
		keys.Table.Filter,
	)}
	h := newMenuHarness(t, stub)
	got := menuKeys(h.m.menuEntries())
	want := []string{"r", bindingKey(keys.Containers.Sort), "/"}
	if !slices.Equal(got, want) {
		t.Errorf("entries = %q, want %q", got, want)
	}
	first := h.m.menuEntries()[0]
	if first.keycap != "r" || first.desc != "restart" {
		t.Errorf("first entry = %+v, want keycap r and desc restart", first)
	}
}

func TestMenuTitle(t *testing.T) {
	base := func() *menuStub { return &menuStub{crumbs: []string{"web", "logs"}} }
	tests := []struct {
		name string
		view View
		want string
	}{
		{"detailer", menuDetailStub{base(), "web", true}, "web"},
		{"detailer and marks", menuDetailMarkStub{menuDetailStub{base(), "web", true}, 3, 0}, "web · 3 marked"},
		{"marks hidden by a filter are not counted", menuDetailMarkStub{menuDetailStub{base(), "web", true}, 3, 3}, "web"},
		{"marks only", menuMarkStub{base(), 3, 0}, "3 marked"},
		{"detailer with no selection and marks", menuDetailMarkStub{menuDetailStub{base(), "", false}, 2, 0}, "2 marked"},
		{"detailer with no selection", menuDetailStub{base(), "", false}, "Logs"},
		{"view name", base(), "Logs"},
		{"long crumb is shortened", &menuStub{crumbs: []string{strings.Repeat("a", 50)}}, "A" + strings.Repeat("a", 28) + "…"},
		{"no crumbs", &menuStub{}, "View"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := newMenuHarness(t, tc.view)
			if got := h.m.menuTitle(); got != tc.want {
				t.Errorf("menuTitle() = %q, want %q", got, tc.want)
			}
		})
	}
}

func actionStub() *menuStub {
	return &menuStub{
		crumbs: []string{"web"},
		help:   fixedHelp(menuRestart, menuStop, menuDelete),
	}
}

func TestMenuOpens(t *testing.T) {
	t.Run("with entries", func(t *testing.T) {
		stub := actionStub()
		h := newMenuHarness(t, stub)
		h.press(".")
		if h.m.overlay != overlayMenu {
			t.Fatalf("overlay = %v, want the menu", h.m.overlay)
		}
		if h.m.menuCursor != 0 || h.m.menuKey != "r" || h.m.menuOf != h.m.topID() {
			t.Errorf("menu state = cursor %d key %q of %d, want cursor 0 key r of the top view", h.m.menuCursor, h.m.menuKey, h.m.menuOf)
		}
		if len(stub.got) != 0 {
			t.Errorf("the view received %q, want nothing", stub.got)
		}
	})
	t.Run("without entries", func(t *testing.T) {
		stub := &menuStub{help: fixedHelp(keys.Table.Up, keys.Table.Down)}
		h := newMenuHarness(t, stub)
		h.press(".")
		if h.m.overlay != overlayNone {
			t.Fatalf("overlay = %v, want none", h.m.overlay)
		}
		if h.m.status.kind != statusInfo || h.m.status.text != "no actions here" {
			t.Errorf("status = %+v, want the info note %q", h.m.status, "no actions here")
		}
		if line := h.statusLine(); line != "no actions here" {
			t.Errorf("status line = %q, want %q with no ✓ or ✗", line, "no actions here")
		}
	})
	t.Run("input focused", func(t *testing.T) {
		stub := actionStub()
		stub.focused = true
		h := newMenuHarness(t, stub)
		h.press(".")
		if h.m.overlay != overlayNone {
			t.Errorf("overlay = %v, want none", h.m.overlay)
		}
		if !slices.Equal(stub.got, []string{"."}) {
			t.Errorf("the view received %q, want the key", stub.got)
		}
	})
	t.Run("help open", func(t *testing.T) {
		h := newMenuHarness(t, actionStub())
		h.press("?", ".")
		if h.m.overlay != overlayHelp {
			t.Errorf("overlay = %v, want help to stay open", h.m.overlay)
		}
	})
}

// openMenu returns a harness with the menu open over a stub.
func openMenuOver(t *testing.T, stub *menuStub) *harness {
	t.Helper()
	h := newMenuHarness(t, stub)
	h.press(".")
	if h.m.overlay != overlayMenu {
		t.Fatalf("overlay = %v, want the menu", h.m.overlay)
	}
	return h
}

func TestMenuCursorKeys(t *testing.T) {
	tests := []struct {
		name  string
		start int
		keys  []string
		want  int
	}{
		{"j moves down", 0, []string{"j"}, 1},
		{"down moves down", 0, []string{"down"}, 1},
		{"j wraps from the last", 2, []string{"j"}, 0},
		{"k moves up", 2, []string{"k"}, 1},
		{"k wraps from the first", 0, []string{"k"}, 2},
		{"g goes to the first", 2, []string{"g"}, 0},
		{"home goes to the first", 2, []string{"home"}, 0},
		{"G goes to the last", 0, []string{"G"}, 2},
		{"end goes to the last", 0, []string{"end"}, 2},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			stub := actionStub()
			h := openMenuOver(t, stub)
			for range tc.start {
				h.press("j")
			}
			h.press(tc.keys...)
			if h.m.menuCursor != tc.want {
				t.Errorf("cursor = %d, want %d", h.m.menuCursor, tc.want)
			}
			if want := h.m.menuEntries()[tc.want].key; h.m.menuKey != want {
				t.Errorf("menuKey = %q, want %q", h.m.menuKey, want)
			}
			if len(stub.got) != 0 || h.m.overlay != overlayMenu {
				t.Errorf("view got %q, overlay %v; want nothing sent and the menu open", stub.got, h.m.overlay)
			}
		})
	}
}

func TestMenuFollowKeyDoesNotRunWithG(t *testing.T) {
	stub := &menuStub{crumbs: []string{"web", "logs"}, help: fixedHelp(keys.Logs.Follow, menuRestart)}
	h := openMenuOver(t, stub)
	h.press("G")
	if h.m.menuCursor != 1 {
		t.Errorf("cursor = %d, want G to move it to the last entry", h.m.menuCursor)
	}
	if len(stub.got) != 0 {
		t.Errorf("the view received %q, want nothing", stub.got)
	}
	// Enter on the follow entry sends its first key.
	h.press("g", "enter")
	if !slices.Equal(stub.got, []string{"G"}) {
		t.Errorf("the view received %q, want G", stub.got)
	}
}

func TestMenuRunning(t *testing.T) {
	t.Run("enter runs the cursor entry", func(t *testing.T) {
		stub := actionStub()
		h := openMenuOver(t, stub)
		h.press("j", "enter")
		if !slices.Equal(stub.got, []string{"s"}) {
			t.Errorf("the view received %q, want s", stub.got)
		}
		if h.m.overlay != overlayNone {
			t.Errorf("overlay = %v, want the menu closed", h.m.overlay)
		}
	})
	t.Run("an entry's key runs it", func(t *testing.T) {
		stub := actionStub()
		h := openMenuOver(t, stub)
		h.press("r")
		if !slices.Equal(stub.got, []string{"r"}) {
			t.Errorf("the view received %q, want r", stub.got)
		}
		if h.m.overlay != overlayNone {
			t.Errorf("overlay = %v, want the menu closed", h.m.overlay)
		}
	})
	t.Run("the menu is closed when the key arrives", func(t *testing.T) {
		stub := actionStub()
		var overlayAtKey overlay = -1
		var h *harness
		stub.react = func(string) tea.Cmd { overlayAtKey = h.m.overlay; return nil }
		h = openMenuOver(t, stub)
		h.press("enter")
		if overlayAtKey != overlayNone {
			t.Errorf("overlay when the view got the key = %v, want none", overlayAtKey)
		}
	})
	t.Run("esc closes without sending", func(t *testing.T) {
		stub := actionStub()
		h := openMenuOver(t, stub)
		h.press("esc")
		if h.m.overlay != overlayNone || len(stub.got) != 0 {
			t.Errorf("overlay %v, view got %q; want closed and nothing", h.m.overlay, stub.got)
		}
	})
	t.Run("the menu key closes without sending", func(t *testing.T) {
		stub := actionStub()
		h := openMenuOver(t, stub)
		h.press(".")
		if h.m.overlay != overlayNone || len(stub.got) != 0 {
			t.Errorf("overlay %v, view got %q; want closed and nothing", h.m.overlay, stub.got)
		}
	})
	t.Run("an unlisted key does nothing", func(t *testing.T) {
		stub := actionStub()
		h := openMenuOver(t, stub)
		h.press("x")
		if h.m.overlay != overlayMenu || len(stub.got) != 0 {
			t.Errorf("overlay %v, view got %q; want the menu open and nothing", h.m.overlay, stub.got)
		}
	})
	t.Run("q does not quit", func(t *testing.T) {
		h := openMenuOver(t, actionStub())
		msgs := h.press("q")
		if h.m.quitting || slices.ContainsFunc(msgs, func(m tea.Msg) bool { _, ok := m.(tea.QuitMsg); return ok }) {
			t.Error("q quit the program")
		}
		if h.m.overlay != overlayMenu {
			t.Errorf("overlay = %v, want the menu open", h.m.overlay)
		}
	})
	t.Run("ctrl+c quits", func(t *testing.T) {
		h := openMenuOver(t, actionStub())
		msgs := h.press("ctrl+c")
		if !slices.ContainsFunc(msgs, func(m tea.Msg) bool { _, ok := m.(tea.QuitMsg); return ok }) {
			t.Error("ctrl+c did not quit")
		}
	})
	t.Run("enter with no entries sends nothing", func(t *testing.T) {
		stub := actionStub()
		h := openMenuOver(t, stub)
		stub.help = nil
		h.update(menuDoneMsg{}) // a message lets the menu notice its entries are gone
		h.press("enter")
		if len(stub.got) != 0 {
			t.Errorf("the view received %q, want nothing", stub.got)
		}
	})
	t.Run("a confirmation opens once the menu has closed", func(t *testing.T) {
		stub := actionStub()
		stub.react = func(k string) tea.Cmd {
			if k == "d" {
				return Confirm("Delete?", nil, func() tea.Msg { return menuDoneMsg{} })
			}
			return nil
		}
		h := openMenuOver(t, stub)
		h.press("j", "j", "enter")
		if h.m.overlay != overlayConfirm {
			t.Errorf("overlay = %v, want the confirmation", h.m.overlay)
		}
	})
}

func TestMenuStaysLive(t *testing.T) {
	label := "stop"
	hasStop, extra := true, false
	stub := &menuStub{crumbs: []string{"web"}}
	stub.help = func() []key.Binding {
		s := menuStop
		s.SetHelp("s", label)
		bs := []key.Binding{menuRestart}
		if extra {
			bs = append(bs, key.NewBinding(key.WithKeys("x"), key.WithHelp("x", "extra")))
		}
		if hasStop {
			bs = append(bs, s)
		}
		return append(bs, menuDelete)
	}
	h := openMenuOver(t, stub)
	h.press("j") // on s

	label, extra = "start", true
	h.update(menuDoneMsg{})
	if h.m.menuCursor != 2 || h.m.menuKey != "s" {
		t.Errorf("after the relabel: cursor %d key %q, want 2 and s", h.m.menuCursor, h.m.menuKey)
	}
	if e := h.m.menuEntries()[2]; e.desc != "start" {
		t.Errorf("entry = %+v, want the new label", e)
	}

	hasStop, extra = false, false
	h.update(menuDoneMsg{})
	if h.m.menuCursor != 1 || h.m.menuKey != "d" {
		t.Errorf("after the entry left: cursor %d key %q, want the same index on d", h.m.menuCursor, h.m.menuKey)
	}

	// The cursor was last; the entry before it disappears and it is clamped.
	h.press("G")
	stub.help = fixedHelp(menuRestart)
	h.update(menuDoneMsg{})
	if h.m.menuCursor != 0 || h.m.menuKey != "r" {
		t.Errorf("after entries left: cursor %d key %q, want 0 and r", h.m.menuCursor, h.m.menuKey)
	}

	stub.help = nil
	h.update(menuDoneMsg{})
	if h.m.overlay != overlayMenu || h.m.menuKey != "" {
		t.Errorf("with no entries: overlay %v key %q, want the menu open and no key", h.m.overlay, h.m.menuKey)
	}
	h.press("enter")
	if len(stub.got) != 0 {
		t.Errorf("the view received %q, want nothing", stub.got)
	}
}

func TestMenuClosesWhenTheViewChanges(t *testing.T) {
	stub := actionStub()
	h := openMenuOver(t, stub)
	pushed := &menuStub{crumbs: []string{"web", "logs"}, focused: true, help: fixedHelp(menuRestart)}
	h.update(pushMsg{view: pushed, origin: h.m.topID()})
	if h.m.overlay != overlayNone {
		t.Fatalf("overlay = %v, want the menu closed by the push", h.m.overlay)
	}
	if h.m.menuOf != 0 || h.m.menuKey != "" || h.m.menuCursor != 0 || h.m.menuFirst != 0 {
		t.Errorf("menu state not reset: %d %q %d %d", h.m.menuOf, h.m.menuKey, h.m.menuCursor, h.m.menuFirst)
	}
	// A key now reaches the pushed view, not the closed menu.
	h.press("r")
	if !slices.Equal(pushed.got, []string{"r"}) || len(stub.got) != 0 {
		t.Errorf("pushed got %q, first got %q; want r and nothing", pushed.got, stub.got)
	}
}

func TestMenuWindowFollowsCursor(t *testing.T) {
	var bs []key.Binding
	for _, k := range strings.Split("p q r s t u v w x y z P", " ") {
		bs = append(bs, key.NewBinding(key.WithKeys(k), key.WithHelp(k, "act "+k)))
	}
	stub := &menuStub{crumbs: []string{"web"}, help: fixedHelp(bs...)}
	h := newMenuHarness(t, stub)
	h.update(tea.WindowSizeMsg{Width: 100, Height: 10})
	rows := components.MenuRows(h.m.bodyHeight())
	if rows >= len(bs) {
		t.Fatalf("rows = %d, want fewer than %d entries", rows, len(bs))
	}
	h.press(".")
	for range rows {
		h.press("j")
	}
	if h.m.menuCursor != rows || h.m.menuFirst != 1 {
		t.Errorf("after %d downs: cursor %d first %d, want first 1", rows, h.m.menuCursor, h.m.menuFirst)
	}
	h.press("G")
	if want := len(bs) - rows; h.m.menuFirst != want {
		t.Errorf("at the last entry: first %d, want %d", h.m.menuFirst, want)
	}
	h.press("j") // wraps to the first
	if h.m.menuCursor != 0 || h.m.menuFirst != 0 {
		t.Errorf("after wrapping: cursor %d first %d, want 0 and 0", h.m.menuCursor, h.m.menuFirst)
	}
	h.press("G")
	stub.help = fixedHelp(bs[:3]...)
	h.update(menuDoneMsg{})
	if h.m.menuCursor != 2 || h.m.menuFirst != 0 {
		t.Errorf("after entries shrank: cursor %d first %d, want 2 and 0", h.m.menuCursor, h.m.menuFirst)
	}
}

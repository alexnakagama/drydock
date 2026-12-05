package views

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/alexnakagama/drydock/internal/docker/dockerfake"
)

// Tests of the action menu (spec action-menu) on the real views, which
// package ui cannot check: its entries come from each view's KeyHelp.

// menuBox is the action menu as drawn on the screen.
type menuBox struct {
	title   string
	entries []string // descriptions, in order, without keycaps
	keys    []string // keycaps, parallel to entries
	cursor  string   // the description under the cursor
}

var menuTopEdge = regexp.MustCompile(`╭─ (.*?) ─+╮`)

// menu returns the open menu, parsed from the screen, and fails the test
// if none is drawn. The menu is drawn over the body, so its lines can
// start after cells of the view and are cut at the box's columns.
func (e *env) menu() menuBox {
	e.t.Helper()
	var box menuBox
	left, right := -1, -1
	for _, l := range e.content() {
		r := []rune(l)
		if left < 0 {
			loc := menuTopEdge.FindStringSubmatchIndex(l)
			if loc == nil {
				continue
			}
			box.title = l[loc[2]:loc[3]]
			left = len([]rune(l[:loc[0]]))
			right = left + len([]rune(l[loc[0]:loc[1]]))
			continue
		}
		if len(r) < right {
			e.t.Fatalf("menu line %q is cut; screen:\n%s", l, e.screen())
		}
		line := string(r[left:right])
		if strings.HasPrefix(line, "╰") {
			if !strings.Contains(line, "enter  run") || !strings.Contains(line, "esc  close") {
				e.t.Fatalf("box %q is not the action menu; screen:\n%s", box.title, e.screen())
			}
			return box
		}
		inner := strings.TrimSuffix(strings.TrimPrefix(line, "│"), "│")
		cursor := strings.HasPrefix(strings.TrimLeft(inner, " "), "▌")
		f := strings.Fields(strings.ReplaceAll(inner, "▌", " "))
		if len(f) < 2 {
			e.t.Fatalf("menu line %q has no description and keycap; screen:\n%s", l, e.screen())
		}
		desc := strings.Join(f[:len(f)-1], " ")
		box.entries = append(box.entries, desc)
		box.keys = append(box.keys, f[len(f)-1])
		if cursor {
			box.cursor = desc
		}
	}
	e.t.Fatalf("no action menu on screen:\n%s", e.screen())
	return box
}

// openMenu presses `.` and returns the menu it opens.
func (e *env) openMenu() menuBox {
	e.t.Helper()
	e.press(".")
	return e.menu()
}

func (e *env) wantNoMenu() {
	e.t.Helper()
	for _, l := range e.content() {
		if strings.Contains(l, "enter  run") && strings.Contains(l, "esc  close") {
			e.t.Fatalf("an action menu is open; screen:\n%s", e.screen())
		}
	}
}

func (e *env) wantEntries(what string, want ...string) {
	e.t.Helper()
	if got := e.menu().entries; !slices.Equal(got, want) {
		e.t.Errorf("%s: menu entries %q, want %q", what, got, want)
	}
}

// Spec "Menu entries": running, exited and paused containers.
func TestMenuContainerStates(t *testing.T) {
	f, _ := sample()
	e := newEnv(t, f, 100, 30)
	e.press("a")
	e.settle()

	e.selectRow("web")
	box := e.openMenu()
	e.wantEntries("running", "logs", "stop", "pause", "shell", "inspect", "restart", "delete",
		"all/running", "filter", "prune stopped", "stats", "sort cpu", "reverse")
	if box.title != "web" || box.cursor != "logs" {
		t.Errorf("running: title %q, cursor on %q, want web and logs", box.title, box.cursor)
	}
	if want := []string{"l", "s", "p", "x", "i", "r", "d", "a", "/", "P", "t", "o", "O"}; !slices.Equal(box.keys, want) {
		t.Errorf("running: keycaps %q, want %q", box.keys, want)
	}
	e.press("esc")
	e.wantNoMenu()

	e.selectRow("old")
	got := e.openMenu().entries
	if !slices.Contains(got, "start") || slices.ContainsFunc(got, func(s string) bool {
		return s == "stop" || s == "pause" || s == "shell"
	}) {
		t.Errorf("exited: entries %q, want start and no stop, pause or shell", got)
	}
	e.press("esc")

	e.selectRow("frozen")
	got = e.openMenu().entries
	if !slices.Contains(got, "unpause") || slices.ContainsFunc(got, func(s string) bool {
		return s == "start" || s == "stop" || s == "pause" || s == "shell"
	}) {
		t.Errorf("paused: entries %q, want unpause and no start, stop, pause or shell", got)
	}
}

// Spec "Marked rows" and "Marked rows counted".
func TestMenuMarkedContainers(t *testing.T) {
	f, _ := sample()
	e := newEnv(t, f, 100, 30)
	e.press("a")
	e.settle()
	e.markRows(e.selectRow, "web", "db", "old")
	e.selectRow("web")
	box := e.openMenu()
	if box.title != "web · 3 marked" {
		t.Errorf("title %q, want %q", box.title, "web · 3 marked")
	}
	if !slices.Contains(box.entries, "delete 3") {
		t.Errorf("entries %q, want delete 3", box.entries)
	}
}

// Spec "Menu entries" for a view with no row.
func TestMenuImagesWithoutRows(t *testing.T) {
	e := imagesEnv(t, dockerfake.New(), 100, 30)
	e.openMenu()
	e.wantEntries("no rows", "pull", "filter", "all/tagged", "prune dangling", "sort size", "reverse")
}

// Spec "Logs view": open and ended streams.
func TestMenuLogs(t *testing.T) {
	e, f, id := logEnv(t, 2, nil)
	e.openLogs()
	e.until("backlog", func() bool { return e.lastContentLine() == "line 1" })
	box := e.openMenu()
	if !slices.Equal(box.entries, []string{"follow", "search", "wrap", "timestamps"}) {
		t.Errorf("open: menu entries %q, want follow, search, wrap and timestamps", box.entries)
	}
	if box.title != "Logs" {
		t.Errorf("title %q, want Logs", box.title)
	}
	e.press("esc")

	if err := f.ContainerStop(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	e.until("ended", func() bool { return slices.Contains(e.pills(), "ended") })
	e.openMenu()
	e.wantEntries("ended", "reopen", "follow", "search", "wrap", "timestamps")
}

// Spec "Nothing applies": an inspect view has no actions.
func TestMenuInspectHasNone(t *testing.T) {
	f, _ := sample()
	e := newEnv(t, f, 80, 14)
	e.pushInspect("doc", `{"Image":"nginx:1.27"}`, `"Image"`)
	e.press(".")
	e.wantNoMenu()
	if got := e.statusLine(); got != "no actions here" {
		t.Errorf("status %q, want the plain message no actions here", got)
	}
}

// Spec "Run by key": r restarts through the menu.
func TestMenuRunByKey(t *testing.T) {
	f, ids := sample()
	e := newEnv(t, f, 100, 30)
	e.selectRow("web")
	e.openMenu()
	e.press("r")
	e.until("restart", func() bool { return len(f.CallsTo(dockerfake.MethodContainerRestart)) == 1 })
	e.wantNoMenu()
	if c := f.CallsTo(dockerfake.MethodContainerRestart)[0]; len(c.Args) == 0 || c.Args[0] != ids["web"] {
		t.Errorf("restart call %+v, want web (%s)", c, ids["web"])
	}
}

// Spec "Destructive entry confirms": nothing is deleted before y.
func TestMenuDeleteConfirms(t *testing.T) {
	f, _ := sample()
	e := newEnv(t, f, 100, 30)
	e.selectRow("web")
	e.openMenu()
	e.press("j", "j", "j", "j", "j", "j")
	if box := e.menu(); box.cursor != "delete" {
		t.Fatalf("cursor on %q, want delete", box.cursor)
	}
	e.press("enter")
	e.until("confirmation dialog", func() bool { return strings.Contains(e.screen(), "⚠ confirm") })
	e.wantNoMenu()
	e.settle()
	if n := len(f.CallsTo(dockerfake.MethodContainerRemove)); n != 0 {
		t.Fatalf("%d removals before the confirmation", n)
	}
	e.press("y")
	e.until("removal", func() bool { return len(f.CallsTo(dockerfake.MethodContainerRemove)) == 1 })
}

// Spec "Menu stays live": an exit turns stop into start in the next frame.
func TestMenuFollowsContainerState(t *testing.T) {
	f, ids := sample()
	e := newEnv(t, f, 100, 30)
	e.press("a")
	e.settle()
	e.selectRow("web")
	e.openMenu()
	e.wantEntries("running", "logs", "stop", "pause", "shell", "inspect", "restart", "delete",
		"all/running", "filter", "prune stopped", "stats", "sort cpu", "reverse")
	if err := f.ContainerStop(t.Context(), ids["web"]); err != nil {
		t.Fatal(err)
	}
	e.until("start offered", func() bool {
		return slices.Contains(e.menu().entries, "start")
	})
	if got := e.menu().entries; slices.Contains(got, "stop") {
		t.Errorf("entries %q still offer stop", got)
	}
}

// Spec "Right click opens the menu".
func TestMenuRightClick(t *testing.T) {
	f, _ := sample()
	e := newEnvPrefs(t, f, f, 100, 30, &Prefs{}, withMouse())
	e.selectRow("web") // so that the click has to move the selection
	y := -1
	for i, l := range e.lines() {
		if fields := rowFields(strings.TrimPrefix(strings.TrimLeft(l, " "), "│")); len(fields) > 0 && fields[0] == "db" {
			y = i
			break
		}
	}
	if y < 0 {
		t.Fatalf("no db row; screen:\n%s", e.screen())
	}
	e.deliver(tea.MouseClickMsg{X: 10, Y: y, Button: tea.MouseRight})
	box := e.menu()
	if box.title != "db" || e.selectedName() != "db" {
		t.Errorf("title %q, want db (the row clicked)", box.title)
	}
}

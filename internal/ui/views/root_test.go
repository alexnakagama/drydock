package views

import (
	"context"
	"encoding/json"
	"fmt"
	"image/color"
	"regexp"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/network"
	"github.com/moby/moby/api/types/volume"

	"github.com/alexnakagama/drydock/internal/docker"
	"github.com/alexnakagama/drydock/internal/docker/dockerfake"
	"github.com/alexnakagama/drydock/internal/ui/components"
)

// Tests of the root model's chrome (tab strip, footer, help overlay)
// driven by the real resource views.

// tabsLine returns the resource tab strip, right-trimmed.
func (e *env) tabsLine() string {
	e.t.Helper()
	ls := e.lines()
	if len(ls) < 5 {
		e.t.Fatalf("screen of %d lines has no tab strip", len(ls))
	}
	return strings.TrimRight(ls[1], " ")
}

// positionLine returns the line the top view's position ends: the frame's
// top edge up to its position, when the frame is drawn, and otherwise the
// tab line, right-trimmed. A position shows as its suffix.
func (e *env) positionLine() string {
	e.t.Helper()
	ls := e.lines()
	if !framed(ls) {
		return e.tabsLine()
	}
	return strings.TrimSuffix(strings.TrimSuffix(ls[2], "╮"), " ─")
}

func (e *env) footer() string {
	ls := e.lines()
	return strings.TrimRight(ls[len(ls)-1], " ")
}

func (e *env) resize(width, height int) {
	e.t.Helper()
	e.deliver(tea.WindowSizeMsg{Width: width, Height: height})
}

// mixedContainers returns an engine with web running, worker exited and
// fresh created.
func mixedContainers() *dockerfake.Service {
	f := dockerfake.New()
	f.AddContainer(ctr(cid(0), "web", "nginx", container.StateRunning, "Up 5 minutes"))
	f.AddContainer(ctr(cid(1), "worker", "alpine", container.StateExited, "Exited (0)"))
	f.AddContainer(ctr(cid(2), "fresh", "busybox", container.StateCreated, "Created"))
	return f
}

func TestTabsCountIndependentOfRunningMode(t *testing.T) {
	e := newEnv(t, mixedContainers(), 100, 12)
	if e.root().all {
		t.Fatal("setup: the containers view starts in all mode")
	}
	tabs, pos := e.tabsLine(), e.positionLine()
	if !strings.Contains(tabs, "1 containers (3)") || !strings.HasSuffix(pos, " 1/1") {
		t.Errorf("tabs %q, position %q, want containers (3) and position 1/1 (running only)", tabs, pos)
	}
	e.press("a")
	if tabs, pos := e.tabsLine(), e.positionLine(); !strings.Contains(tabs, "1 containers (3)") || !strings.HasSuffix(pos, "/3") {
		t.Errorf("all mode: tabs %q, position %q, want containers (3) and 3 rows listed", tabs, pos)
	}
}

func TestTabsCountsUpdateLive(t *testing.T) {
	f := dockerfake.New()
	e := newEnv(t, f, 100, 12)
	if tabs := e.tabsLine(); !strings.Contains(tabs, "3 volumes (0)") {
		t.Fatalf("tabs %q, want volumes (0)", tabs)
	}
	f.AddVolume(volume.Volume{Name: "cache"})
	e.until("volumes count", func() bool { return strings.Contains(e.tabsLine(), "3 volumes (1)") })
}

func TestTabsSwitchAndHighlightWithRealViews(t *testing.T) {
	st := components.Styles
	e := newEnv(t, mixedContainers(), 100, 12)
	e.press("2")
	e.settle()
	if h := e.location(); !strings.HasPrefix(h, "drydock > images") {
		t.Fatalf("location %q after 2", h)
	}
	if raw := e.m.View().Content; !strings.Contains(raw, st.TabPillActive.Render("2 images (0)")) {
		t.Errorf("images tab not highlighted:\n%s", e.tabsLine())
	}
}

func TestProjectsResourceOpens(t *testing.T) {
	for _, open := range []func(e *env){
		func(e *env) { e.command("projects") },
		func(e *env) { e.command("pr") },
		func(e *env) { e.press("4"); e.settle() },
	} {
		e := newEnv(t, projectSample(), 100, 12)
		open(e)
		if h := e.location(); !strings.HasPrefix(h, "drydock > projects") {
			t.Fatalf("location %q, want drydock > projects", h)
		}
		if raw := e.m.View().Content; !strings.Contains(raw, components.Styles.TabPillActive.Render("4 projects (4)")) {
			t.Errorf("projects tab not highlighted with its count:\n%s", e.tabsLine())
		}
	}
}

func TestNetworksResourceOpens(t *testing.T) {
	for _, open := range []func(e *env){
		func(e *env) { e.command("networks") },
		func(e *env) { e.command("net") },
		func(e *env) { e.press("5"); e.settle() },
	} {
		e := newEnv(t, networkSample(t), 100, 12)
		open(e)
		if h := e.location(); !strings.HasPrefix(h, "drydock > networks") {
			t.Fatalf("location %q, want drydock > networks", h)
		}
		if raw := e.m.View().Content; !strings.Contains(raw, components.Styles.TabPillActive.Render("5 networks (8)")) {
			t.Errorf("networks tab not highlighted with its count:\n%s", e.tabsLine())
		}
	}
}

func TestTabsNetworksCountUpdatesLive(t *testing.T) {
	f := dockerfake.New()
	e := newEnv(t, f, 100, 12)
	if tabs := e.tabsLine(); !strings.Contains(tabs, "5 networks (3)") {
		t.Fatalf("tabs %q, want the 3 built-in networks", tabs)
	}
	if _, err := f.AddNetwork(network.Network{Name: "test-net"}); err != nil {
		t.Fatal(err)
	}
	e.until("networks count", func() bool { return strings.Contains(e.tabsLine(), "5 networks (4)") })
}

func TestTabsProjectsCount(t *testing.T) {
	f := dockerfake.New()
	e := newEnv(t, f, 100, 12)
	if tabs := e.tabsLine(); !strings.Contains(tabs, "4 projects (0)") {
		t.Fatalf("tabs %q, want projects (0) with no Compose container", tabs)
	}
	// Two containers of one project count once; a one-off container still
	// makes its project exist.
	f.AddContainer(composeCtr(0, "myapp-web-1", "nginx", container.StateRunning, "Up", dockerfake.Compose{Project: "myapp", Service: "web"}))
	f.AddContainer(composeCtr(1, "myapp-db-1", "postgres", container.StateExited, "Exited (0)", dockerfake.Compose{Project: "myapp", Service: "db"}))
	f.AddContainer(composeCtr(2, "tools-run-1", "alpine", container.StateExited, "Exited (0)", dockerfake.Compose{Project: "tools", OneOff: true}))
	e.until("projects count", func() bool { return strings.Contains(e.tabsLine(), "4 projects (2)") })
}

func TestFooterWideShowsEverything(t *testing.T) {
	e := newEnv(t, mixedContainers(), 220, 12)
	e.selectRow("web")
	// Every view hint at the left (166 cells after the line's leading
	// space), the global group right-aligned with one trailing space (which
	// footer trims), and padding between them.
	view := "  l  logs   s  stop   p  pause   x  shell   i  inspect   r  restart   d  delete   a  all/running   /  filter   P  prune stopped   t  stats   o  sort cpu   O  reverse"
	global := " :  command   .  actions   ?  help   q  quit"
	want := view + strings.Repeat(" ", 220-1-len(view)-len(global)) + global
	if got := e.footer(); got != want {
		t.Errorf("footer\n  %q\nwant\n  %q", got, want)
	}
}

// A narrow footer keeps the view's highest-priority hints and the global
// group, with ? more in place of ? help.
func TestFooterNarrowShowsMore(t *testing.T) {
	check := func(t *testing.T, footer string, width int) {
		t.Helper()
		if !strings.HasSuffix(footer, " :  command   .  actions   ?  more   q  quit") {
			t.Errorf("footer %q does not end with the global group showing ? more", footer)
		}
		for _, bad := range []string{"…", "?  help"} {
			if strings.Contains(footer, bad) {
				t.Errorf("footer %q contains %q", footer, bad)
			}
		}
		if w := len([]rune(footer)); w > width {
			t.Errorf("footer is %d cells, want at most %d", w, width)
		}
	}
	t.Run("containers", func(t *testing.T) {
		e := newEnv(t, mixedContainers(), 60, 12)
		e.selectRow("web")
		got := e.footer()
		check(t, got, 60)
		if !strings.HasPrefix(got, "  l  logs ") {
			t.Errorf("footer %q does not keep the highest-priority hints", got)
		}
	})
	t.Run("logs", func(t *testing.T) {
		e, _, _ := logEnv(t, 3, nil)
		e.resize(60, 12)
		e.openLogs()
		got := e.footer()
		check(t, got, 60)
		if !strings.HasPrefix(got, "  G  follow ") {
			t.Errorf("footer %q does not keep the highest-priority hints", got)
		}
	})
}

func TestFooterHidesInapplicableActions(t *testing.T) {
	e := newEnv(t, mixedContainers(), 200, 12)
	e.press("a")
	e.selectRow("worker")
	got := e.footer()
	if strings.Contains(got, " x  shell") || !strings.Contains(got, " s  start") {
		t.Errorf("exited container: footer %q, want s start and no x shell", got)
	}
	// The hidden key still answers with its error.
	e.press("x")
	e.waitStatus("must be running")
}

func TestHelpListsInapplicableKeys(t *testing.T) {
	// The dimmed style itself is checked by the ui package, on the overlay
	// before it is composited over the view.
	e := newEnv(t, mixedContainers(), 100, 30)
	e.press("a")
	e.selectRow("worker")
	e.press("?")
	s := e.screen()
	for _, want := range [][2]string{{"x", "shell"}, {"l", "logs"}, {"1-5/tab", "switch resource"}} {
		if !hasHelpEntry(s, want[0], want[1]) {
			t.Errorf("help lacks %q:\n%s", want[0]+" "+want[1], s)
		}
	}
}

// hasHelpEntry reports whether the plain screen s shows the help entry
// key desc: the keycap's text, the fill to the column's key width and the
// description. The fill depends on the column's widest key, so only its
// presence is checked.
func hasHelpEntry(s, key, desc string) bool {
	return regexp.MustCompile(`(^|\s)` + regexp.QuoteMeta(key) + ` +` + regexp.QuoteMeta(desc) + `\b`).MatchString(s)
}

func TestHelpFitsAt80x24(t *testing.T) {
	e := newEnv(t, mixedContainers(), 80, 24)
	e.selectRow("web") // running: every container key applies
	e.press("?")
	s := e.screen()
	// The bottom edge's close hint, not just a corner: the content frame
	// has a ╰ too.
	if !strings.Contains(s, "close ─╯") {
		t.Errorf("help overlay is clipped at 80x24:\n%s", s)
	}
	for _, want := range []string{"Global", "1-5/tab", "Containers", "Toggles", "Navigation", "l", "/ ", "filter"} {
		if !strings.Contains(s, want) {
			t.Errorf("help lacks %q:\n%s", want, s)
		}
	}
	if !hasHelpEntry(s, "t", "stats") {
		t.Errorf("help lacks t stats:\n%s", s)
	}
	if !hasHelpEntry(s, "m", "mouse") {
		t.Errorf("help lacks m mouse:\n%s", s)
	}
}

// TestBackgroundColorRestylesViewInputs checks that the real views restyle
// the text inputs they own when the terminal reports a light background:
// each resource view's list filter, and the logs view's search input.
func TestBackgroundColorRestylesViewInputs(t *testing.T) {
	dark, light := components.NewStyles(true), components.NewStyles(false)
	setup := map[string]func(e *env){
		"containers": func(*env) {},
		"images":     func(e *env) { e.command("images") },
		"volumes":    func(e *env) { e.command("volumes") },
		"networks":   func(e *env) { e.command("networks") },
		"logs":       func(e *env) { e.openLogs() },
	}
	for name, open := range setup {
		t.Run(name, func(t *testing.T) {
			// components.Styles is a package global: this test must not run
			// in parallel with any test that renders.
			saved := components.Styles
			t.Cleanup(func() { components.Styles = saved })

			e, _, _ := logEnv(t, 3, nil)
			open(e)
			e.press("/")
			e.typeText("x")
			raw := e.m.View().Content
			if !strings.Contains(raw, dark.InputPrompt.Render("/")) {
				t.Fatalf("before the report, input prompt not in the dark style:\n%q", raw)
			}
			e.deliver(tea.BackgroundColorMsg{Color: color.White})
			raw = e.m.View().Content
			if !strings.Contains(raw, light.InputPrompt.Render("/")) {
				t.Errorf("after a light report, input prompt not in the light style:\n%q", raw)
			}
		})
	}
}

// TestBackgroundColorRestylesViewsBelowTop checks that a view below the top
// of the stack restyles its input too: the containers filter, applied before
// the logs view was pushed, shows the light prompt once the user comes back
// and edits it.
func TestBackgroundColorRestylesViewsBelowTop(t *testing.T) {
	saved := components.Styles // a package global: this test must stay serial
	t.Cleanup(func() { components.Styles = saved })

	e, _, _ := logEnv(t, 3, nil)
	e.press("/")
	e.typeText("we")
	e.press("enter")
	e.openLogs()
	e.deliver(tea.BackgroundColorMsg{Color: color.White})
	e.press("esc") // back to the containers view
	if e.location() != "drydock > containers" {
		t.Fatalf("not back on containers: location %q", e.location())
	}
	e.press("/")
	raw := e.m.View().Content
	if !strings.Contains(raw, components.NewStyles(false).InputPrompt.Render("/")) {
		t.Errorf("containers filter below the logs view not restyled:\n%q", raw)
	}
}

// TestStatsSettingIsSessionWide drives the root model through every way a
// containers view is shown, checking the stats setting carries over and
// that stats are read only while a containers view with stats on is shown.
func TestStatsSettingIsSessionWide(t *testing.T) {
	f := imageSample() // web runs nginx; old (stopped) too
	e := newEnv(t, f, 120, 14)

	// Off at startup: the PORTS layout and no stream.
	e.settle()
	if got := e.headerTitles(); !slices.Contains(got, "PORTS") || slices.Contains(got, "CPU") {
		t.Errorf("startup columns %q, want PORTS", got)
	}
	if n := len(f.CallsTo(dockerfake.MethodContainerStats)); n != 0 {
		t.Errorf("%d stats streams opened at startup", n)
	}

	e.press("t")
	e.waitStreams(1)

	// Switching to images closes every stream.
	e.press("2")
	e.waitStreams(0)

	// A drill-down from an image shows CPU and MEM and reads its container.
	e.selectImage("nginx:1.27")
	e.press("enter")
	e.until("drill-down", func() bool { return strings.Contains(e.location(), "nginx:1.27 > containers") })
	if got := e.headerTitles(); !slices.Contains(got, "CPU") || !slices.Contains(got, "MEM") {
		t.Errorf("drill-down columns %q, want CPU and MEM", got)
	}
	e.waitStreams(1)
	e.press("esc")
	e.waitStreams(0)

	// Switching back reopens them.
	e.press("1")
	e.waitStreams(1)
	if got := e.headerTitles(); !slices.Contains(got, "CPU") {
		t.Errorf("columns %q after switching back, want stats", got)
	}

	// So does :containers.
	e.command("images")
	e.waitStreams(0)
	e.command("containers")
	e.waitStreams(1)
	if !slices.Contains(e.pills(), "stats") {
		t.Errorf("pills %q after :containers, want the stats indicator", e.pills())
	}

	// Logs pushed on top close the streams, and Esc reopens them.
	e.selectRow("web")
	e.press("l")
	e.until("logs view", func() bool { return strings.Contains(e.location(), "web > logs") })
	e.waitStreams(0)
	e.press("esc")
	e.waitStreams(1)

	// Quitting closes them.
	e.m.Close()
	e.waitStreams(0)
}

// The help sections go into columns only when stacking them would not fit;
// at any size the overlay stays within the screen width. At 80x24, Global
// and Containers sit in separate columns, so their headings share a line.
func TestHelpLayoutFollowsSpace(t *testing.T) {
	sameLine := func(s string) bool {
		for _, l := range strings.Split(s, "\n") {
			if strings.Contains(l, "Global") && strings.Contains(l, "Containers") {
				return true
			}
		}
		return false
	}
	for _, tc := range []struct {
		w, h int
		side bool
	}{{80, 24, true}, {100, 50, false}, {40, 24, false}} {
		e := newEnv(t, mixedContainers(), tc.w, tc.h)
		e.press("?")
		s := e.screen()
		if got := sameLine(s); got != tc.side {
			t.Errorf("%dx%d: side by side = %v, want %v:\n%s", tc.w, tc.h, got, tc.side, s)
		}
		for _, l := range e.lines() {
			if n := len([]rune(l)); n > tc.w {
				t.Errorf("%dx%d: line of %d cells", tc.w, tc.h, n)
			}
		}
	}
}

// The harness's statusLine reads exactly the status with each right group
// stripped (so a label that drifts from footerRightGroups fails here), and
// "" only while the view's hints are shown.
func TestHarnessStatusLine(t *testing.T) {
	e := newEnv(t, mixedContainers(), 100, 12)
	e.selectRow("web")
	if got, f := e.statusLine(), e.footer(); got != "" || !strings.HasPrefix(f, "  l  logs ") {
		t.Errorf("statusLine %q with footer %q, want \"\" beside the view hints", got, f)
	}
	e.press(":")
	e.typeText("nosuch")
	e.press("enter")
	const want = "✗ unknown command: nosuch"
	if got := e.statusLine(); got != want {
		t.Errorf("statusLine %q beside the global group, want %q", got, want)
	}
	e.press("/")
	if got := e.statusLine(); got != want {
		t.Errorf("statusLine %q beside the input keys, want %q", got, want)
	}
	e.press("esc", "?")
	if got := e.statusLine(); got != want {
		t.Errorf("statusLine %q beside the help keys, want %q", got, want)
	}
	e.press("esc")
	// At 45 and 30 columns the error takes the full line, without a cut.
	for _, w := range []int{60, 45, 30} {
		e.resize(w, 12)
		if got := e.statusLine(); got != want {
			t.Errorf("width %d: statusLine %q, want %q", w, got, want)
		}
	}
}

// helpSectionTitles returns the help section titles on screen, in reading
// order (top to bottom, then left to right on a line).
func helpSectionTitles(s string) []string {
	var out []string
	for _, m := range helpTitleRule.FindAllStringSubmatch(s, -1) {
		out = append(out, m[1])
	}
	return out
}

var helpTitleRule = regexp.MustCompile(`── ([A-Za-z]+) ─`)

// The spec's section scenarios, on the real views: at 100x50 the help is
// one column, so the titles read in section order.
func TestHelpSectionsRealViews(t *testing.T) {
	e := newEnv(t, mixedContainers(), 100, 50)
	e.selectRow("web")
	e.press("?")
	s := e.screen()
	if got, want := helpSectionTitles(s), []string{"Global", "Containers", "Toggles", "Marking", "Navigation"}; !slices.Equal(got, want) {
		t.Errorf("containers sections %v, want %v:\n%s", got, want, s)
	}
	for _, want := range [][2]string{{"a", "all/running"}, {"t", "stats"}, {"↑/k", "up"}, {"pgdn", "page down"}, {"G", "bottom"}} {
		if !hasHelpEntry(s, want[0], want[1]) {
			t.Errorf("containers help lacks %q:\n%s", want[0]+" "+want[1], s)
		}
	}
	e.press("esc")

	e.openLogs()
	e.press("?")
	s = e.screen()
	if got, want := helpSectionTitles(s), []string{"Global", "Logs", "Toggles", "Navigation"}; !slices.Equal(got, want) {
		t.Errorf("logs sections %v, want %v:\n%s", got, want, s)
	}
	if !hasHelpEntry(s, "G", "follow") || hasHelpEntry(s, "G", "bottom") {
		t.Errorf("logs help: want G follow and no G bottom:\n%s", s)
	}
	e.press("esc", "esc")

	e.selectRow("web")
	e.press("i")
	e.until("inspection shown", func() bool { return strings.Contains(e.screen(), `"Status": "running"`) })
	e.press("?")
	s = e.screen()
	if got, want := helpSectionTitles(s), []string{"Global", "Navigation"}; !slices.Equal(got, want) {
		t.Errorf("inspect sections %v, want %v:\n%s", got, want, s)
	}
}

// longContainers returns an engine with n running containers, c000 to
// c<n-1>.
func longContainers(n int) *dockerfake.Service {
	f := dockerfake.New()
	for i := range n {
		f.AddContainer(ctr(fmt.Sprintf("%064x", i+1), fmt.Sprintf("c%03d", i), "alpine", container.StateRunning, "Up"))
	}
	return f
}

// rightEdge returns the last cell of every line between the frame's top
// and bottom edges, or fails if the screen has no frame.
func (e *env) rightEdge() []string {
	e.t.Helper()
	ls := e.lines()
	if !framed(ls) {
		e.t.Fatalf("screen has no frame:\n%s", e.screen())
	}
	var out []string
	for _, l := range ls[3 : len(ls)-2] {
		r := []rune(l)
		out = append(out, string(r[len(r)-1]))
	}
	return out
}

// thumbLines returns the 0-based first content line of the thumb on the
// frame's right side and its length, and fails unless the thumb is one
// run of ┃ with the plain border on every other line.
func (e *env) thumbLines() (top, size int) {
	e.t.Helper()
	top = -1
	for i, c := range e.rightEdge() {
		switch c {
		case "┃":
			if top < 0 {
				top = i
			} else if top+size != i {
				e.t.Fatalf("thumb is not one run of lines:\n%s", e.screen())
			}
			size++
		case "│":
		default:
			e.t.Fatalf("content line %d ends with %q, not a frame side:\n%s", i+1, c, e.screen())
		}
	}
	return max(top, 0), size
}

// Spec "Frame scrollbar": a long list in the frame at 100x30 (content area
// 25 lines, table body 24 rows) has a thumb on its right side that follows
// the scroll and touches each end only there.
func TestFrameScrollbarLongList(t *testing.T) {
	e := newEnv(t, longContainers(100), 100, 30)
	e.until("rows listed", func() bool { return strings.HasSuffix(e.positionLine(), " 1/100") })
	if n := len(e.rightEdge()); n != 25 {
		t.Fatalf("content area of %d lines, want 25", n)
	}
	// 25 × 24 ÷ 100 = 6 lines, at the top.
	if top, size := e.thumbLines(); top != 0 || size != 6 {
		t.Errorf("at the top: thumb at line %d, %d long, want 0 and 6", top, size)
	}
	// The left side is never the thumb.
	for i, l := range e.lines()[3 : len(e.lines())-2] {
		if !strings.HasPrefix(l, "│") {
			t.Errorf("content line %d %q does not start with the plain side", i+1, l)
		}
	}
	// One row past the first page: off the top end.
	for range 24 {
		e.press("j")
	}
	if top, _ := e.thumbLines(); top < 1 {
		t.Errorf("one row scrolled: thumb at line %d, want it off the top end", top)
	}
	e.press("G")
	if top, size := e.thumbLines(); top != 19 || size != 6 {
		t.Errorf("at the end: thumb at line %d, %d long, want 19 and 6", top, size)
	}
	e.press("k")
	if top, _ := e.thumbLines(); top != 19 {
		t.Errorf("selection moved within the page: thumb at line %d, want 19", top)
	}
	e.press("g")
	if top, _ := e.thumbLines(); top != 0 {
		t.Errorf("back at the top: thumb at line %d, want 0", top)
	}

	// Styled, the thumb is the ScrollThumb glyph; with the color stripped,
	// the ┃ is still there, apart from the border's │.
	raw := strings.Split(e.m.View().Content, "\n")
	if knob := components.Styles.ScrollThumb.Render("┃"); !strings.HasSuffix(raw[3], knob) {
		t.Errorf("thumb line %q does not end with the ScrollThumb glyph %q", raw[3], knob)
	}
	if !strings.HasSuffix(e.lines()[3], "┃") {
		t.Errorf("plain thumb line %q lacks the ┃", e.lines()[3])
	}
}

// Spec "Filter narrows a long list" and "Filtered list": the thumb counts
// the rows listed after the filter.
func TestFrameScrollbarFilteredList(t *testing.T) {
	f := dockerfake.New()
	for i := range 200 {
		name := fmt.Sprintf("db-%03d", i)
		if i < 40 {
			name = fmt.Sprintf("web-%02d", i)
		}
		f.AddContainer(ctr(fmt.Sprintf("%064x", i+1), name, "alpine", container.StateRunning, "Up"))
	}
	e := newEnv(t, f, 100, 30)
	e.until("rows listed", func() bool { return strings.HasSuffix(e.positionLine(), " 1/200") })
	e.press("/")
	e.typeText("web-")
	e.press("enter")
	e.until("filter applied", func() bool { return strings.HasSuffix(e.positionLine(), " 1/40 of 200") })
	// 25 × 24 ÷ 40 = 15 lines.
	if top, size := e.thumbLines(); top != 0 || size != 15 {
		t.Errorf("200 rows filtered to 40: thumb at line %d, %d long, want 0 and 15", top, size)
	}
	e.press("esc")
	e.press("/")
	e.typeText("web-0")
	e.press("enter")
	e.until("filter applied", func() bool { return strings.HasSuffix(e.positionLine(), " 1/10 of 200") })
	if _, size := e.thumbLines(); size != 0 {
		t.Errorf("filtered to 10 rows, all shown: thumb %d long, want none", size)
	}
}

// Spec "Everything fits", "No lines yet" and the unframed screen: no thumb.
func TestFrameScrollbarAbsent(t *testing.T) {
	t.Run("short list", func(t *testing.T) {
		e := newEnv(t, longContainers(3), 100, 30)
		e.until("rows listed", func() bool { return strings.HasSuffix(e.positionLine(), " 1/3") })
		if _, size := e.thumbLines(); size != 0 {
			t.Errorf("3 rows: thumb %d long, want none", size)
		}
	})
	t.Run("inspect loading", func(t *testing.T) {
		e := newEnv(t, longContainers(100), 100, 30)
		e.until("rows listed", func() bool { return strings.HasSuffix(e.positionLine(), " 1/100") })
		release := make(chan struct{})
		t.Cleanup(func() { close(release) })
		v := newInspectView(e.st, "doc", func(context.Context, docker.Service) (json.RawMessage, error) {
			<-release
			return json.RawMessage("{}"), nil
		})
		e.push(v)
		if !v.loading {
			t.Fatal("setup: the inspect view is not loading")
		}
		if _, size := e.thumbLines(); size != 0 {
			t.Errorf("inspect loading: thumb %d long, want none", size)
		}
	})
	t.Run("unframed", func(t *testing.T) {
		e := newEnv(t, longContainers(100), 100, 10)
		e.until("rows listed", func() bool { return strings.HasSuffix(e.positionLine(), " 1/100") })
		if framed(e.lines()) {
			t.Fatal("setup: 100x10 is framed")
		}
		if s := e.screen(); strings.Contains(s, "┃") {
			t.Errorf("unframed screen shows a thumb:\n%s", s)
		}
	})
}

// The run form counts as a focused text input for the whole application:
// global keys are text or no-ops while it is on top, the footer shows the
// input group, and a successful run lands on the containers drill-down with
// the new container selected.
func TestRunFormThroughRoot(t *testing.T) {
	f := imageSample()
	e := newEnvPrefs(t, f, f, 100, 24, &Prefs{}, withMouse())
	e.command("images")
	e.selectImage("nginx:1.27")
	mouseBefore := e.mouseOn()

	e.press("r")
	e.until("run form shown", func() bool { return e.location() == "drydock > images > nginx:1.27 > run" })
	// Global keys are text in NAME.
	e.typeText("q:?2")
	if s := e.screen(); !strings.Contains(s, "NAME") || !strings.Contains(s, "q:?2") {
		t.Errorf("NAME does not read q:?2:\n%s", s)
	}
	if got := e.location(); got != "drydock > images > nginx:1.27 > run" {
		t.Errorf("location = %q after typing global keys", got)
	}

	// And are inert on REMOVE.
	e.press("shift+tab") // wraps from NAME to REMOVE
	if !strings.Contains(e.screen(), "space change") {
		t.Fatalf("REMOVE is not focused:\n%s", e.screen())
	}
	removeLine := func() string {
		for _, l := range e.lines() {
			if strings.Contains(l, "REMOVE") {
				return l
			}
		}
		return ""
	}
	before := removeLine()
	e.press("m", "1", "2", "3", "q")
	if e.mouseOn() != mouseBefore {
		t.Error("m changed the mouse setting")
	}
	if got := removeLine(); got != before {
		t.Errorf("REMOVE line changed from %q to %q", before, got)
	}
	if got := e.location(); got != "drydock > images > nginx:1.27 > run" {
		t.Errorf("location = %q after m and 2", got)
	}

	// The footer shows the input group only.
	footer := e.footer()
	for _, want := range []string{"enter", "esc"} {
		if !strings.Contains(footer, want) {
			t.Errorf("footer %q lacks %q", footer, want)
		}
	}
	for _, bad := range []string{"next field", "  run", "pull", "containers"} {
		if strings.Contains(footer, bad) {
			t.Errorf("footer %q shows %q, want the input group only", footer, bad)
		}
	}
	if strings.Contains(footer, "next field") {
		t.Errorf("footer %q shows the form's own hints", footer)
	}

	// Fix NAME and submit.
	e.press("tab") // back to NAME
	for range len("q:?2") {
		e.press("backspace")
	}
	e.typeText("fresh")
	e.press("enter")
	e.waitStatus("run nginx:1.27: started fresh")
	e.until("drill-down", func() bool { return e.location() == "drydock > images > nginx:1.27 > containers" })
	e.until("new container selected", func() bool { return strings.HasPrefix(e.rowOf("fresh"), "▌") })
	calls := f.CallsTo(dockerfake.MethodContainerCreate)
	if len(calls) != 1 {
		t.Fatalf("ContainerCreate calls = %d, want 1", len(calls))
	}
	opts, ok := calls[0].Args[0].(docker.ContainerCreateOptions)
	if !ok || opts.Name != "fresh" || opts.Image != "nginx:1.27" {
		t.Errorf("create args %+v, want name fresh from nginx:1.27", calls[0].Args)
	}
}

package views

import (
	"context"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/moby/moby/api/types/container"

	"github.com/alexnakagama/drydock/internal/docker"
	"github.com/alexnakagama/drydock/internal/docker/dockerctx"
	"github.com/alexnakagama/drydock/internal/docker/dockerfake"
	"github.com/alexnakagama/drydock/internal/store"
	"github.com/alexnakagama/drydock/internal/ui"
	"github.com/alexnakagama/drydock/internal/ui/components"
	"github.com/alexnakagama/drydock/internal/ui/uitest"
)

var update = flag.Bool("update", false, "rewrite golden files")

const waitTimeout = 5 * time.Second

// testStatsFlush is how often stats batches reach the views in tests.
const testStatsFlush = 20 * time.Millisecond

// env runs the real root model and store against a fake engine, like a
// small tea.Program: commands run in goroutines and their messages, and the
// store's, are delivered to the model on the test goroutine by until and
// settle.
type env struct {
	t   *testing.T
	f   *dockerfake.Service
	st  *store.Store
	m   *ui.Model
	in  chan tea.Msg
	ctx context.Context
	wg  sync.WaitGroup

	// Recorded by the containers views the model creates.
	containers []*containersView
	images     []*imagesView
	volumes    []*volumesView
	projects   []*projectsView
	networks   []*networksView
	logs       []*logsView
	// pushed are the containers views a test pushed itself, for helpers
	// that act on the top containers view.
	pushed []*containersView

	execMu sync.Mutex
	execs  []*exec.Cmd // shells actually handed the terminal

	// execEnv and logsCfg configure the views the model creates, and prefs
	// are the session settings they share.
	execEnv     execEnv
	logsCfg     logsConfig
	projectsCfg projectsConfig
	prefs       *Prefs
	// execResult is returned by the fake terminal handover.
	execResult error
	// detailPane wires the root's detail pane to prefs (see withDetailPane).
	detailPane bool
	// mouse wires the root's mouse reporting to prefs (see withMouse).
	mouse bool

	// confirmBodies are the bodies of the confirmations the views asked
	// for, in order (see recordConfirm).
	confirmBodies [][]string
}

func newEnv(t *testing.T, f *dockerfake.Service, width, height int) *env {
	t.Helper()
	return newEnvOn(t, f, f, width, height)
}

// newEnvOn is newEnv on any engine: svc is the engine the store uses, and
// f, which may be nil, is the fake the test controls (svc itself, if it is
// a fake). Integration tests pass the real engine and no fake.
func newEnvOn(t *testing.T, svc docker.Service, f *dockerfake.Service, width, height int) *env {
	t.Helper()
	return newEnvPrefs(t, svc, f, width, height, &Prefs{})
}

// envOption configures an env before its root model is built.
type envOption func(*env)

// withDetailPane wires the root's detail pane to the env's session
// settings, as drydock does through Resources: the pane starts as the
// settings say and `v` saves the choice. Without it the root is built with
// no pane option, so the pane starts off and screen-parsing tests keep the
// full-width layout.
func withDetailPane() envOption {
	return func(e *env) { e.detailPane = true }
}

// withMouse wires the root's mouse reporting to the env's session settings,
// as drydock does through Resources: reporting starts as the settings say
// and `m` saves the choice. Without it the root is built with no mouse
// option, so the mouse starts off and `m` toggles it only for the session.
func withMouse() envOption {
	return func(e *env) { e.mouse = true }
}

// newEnvPrefs is newEnvOn with p as the session settings the views share,
// as Resources builds them from the saved settings at startup.
func newEnvPrefs(t *testing.T, svc docker.Service, f *dockerfake.Service, width, height int, p *Prefs, opts ...envOption) *env {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	e := &env{t: t, f: f, in: make(chan tea.Msg, 256), ctx: ctx, prefs: p, projectsCfg: projectsConfig{home: testHome}}
	for _, opt := range opts {
		opt(e)
	}
	var uiOpts []ui.Option
	if e.detailPane {
		uiOpts = append(uiOpts, e.prefs.detailOption())
	}
	if e.mouse {
		uiOpts = append(uiOpts, e.prefs.mouseOption())
	}
	e.logsCfg = defaultLogsConfig()
	e.execEnv = execEnv{
		lookPath: func(string) (string, error) { return "/usr/bin/docker", nil },
		environ:  func() []string { return []string{"PATH=/usr/bin", "DOCKER_CONTEXT=remote"} },
		run: func(cmd *exec.Cmd, done tea.ExecCallback) tea.Cmd {
			err := e.execResult
			return func() tea.Msg {
				e.recordExec(cmd)
				return done(err)
			}
		},
		poll: time.Millisecond,
		// The context store is unchanged unless a test says otherwise.
		resolve: func(dockerctx.Inputs) (dockerctx.Endpoint, error) { return svc.Endpoint(), nil },
	}

	e.st = store.New(svc, func(msg tea.Msg) {
		select {
		case e.in <- msg:
		case <-ctx.Done():
		}
	}, store.WithStatsTimings(testStatsFlush, 20*time.Millisecond, 20*time.Millisecond, 100*time.Millisecond))
	storeDone := make(chan struct{})
	go func() { defer close(storeDone); _ = e.st.Run(ctx) }()

	e.m = ui.New([]ui.Resource{
		{Name: "containers", Aliases: []string{"co"}, New: func(snap store.Snapshot) ui.View {
			v := newContainersView(e.st, snap, e.prefs, []string{"containers"}, "No containers.", nil, e.execEnv)
			e.wrapLogs(v)
			e.containers = append(e.containers, v)
			return v
		}, Count: store.Snapshot.NumContainers},
		{Name: "images", Aliases: []string{"im"}, New: func(snap store.Snapshot) ui.View {
			v := newImagesView(e.st, snap, e.prefs, imagesConfig{now: func() time.Time { return testNow }})
			e.images = append(e.images, v)
			return v
		}, Count: store.Snapshot.NumImages},
		{Name: "volumes", Aliases: []string{"vol"}, New: func(snap store.Snapshot) ui.View {
			v := newVolumesView(e.st, snap, e.prefs)
			e.volumes = append(e.volumes, v)
			return v
		}, Count: store.Snapshot.NumVolumes},
		{Name: "projects", Aliases: []string{"pr"}, New: func(snap store.Snapshot) ui.View {
			v := newProjectsView(e.st, snap, e.prefs, e.projectsCfg)
			e.projects = append(e.projects, v)
			return v
		}, Count: store.Snapshot.NumProjects},
		{Name: "networks", Aliases: []string{"net"}, New: func(snap store.Snapshot) ui.View {
			v := newNetworksView(e.st, snap, e.prefs)
			e.networks = append(e.networks, v)
			return v
		}, Count: store.Snapshot.NumNetworks},
	}, "containers", uiOpts...)
	e.m.SetTimerFunc(func(time.Duration, func(time.Time) tea.Msg) tea.Cmd { return nil })

	t.Cleanup(func() {
		e.m.Close()
		cancel()
		<-storeDone
		done := make(chan struct{})
		go func() { e.wg.Wait(); close(done) }()
		select {
		case <-done:
		case <-time.After(waitTimeout):
			t.Error("commands still running after the test")
		}
		for _, l := range e.logs {
			select {
			case <-l.done:
			case <-time.After(waitTimeout):
				t.Error("log stream goroutines still running after the test")
			}
		}
	})

	e.run(e.m.Init())
	e.deliver(tea.WindowSizeMsg{Width: width, Height: height})
	e.until("connected with a snapshot", func() bool {
		return e.st.State() == store.StateConnected && strings.Contains(e.screen(), "connected")
	})
	return e
}

func (e *env) recordExec(cmd *exec.Cmd) {
	e.execMu.Lock()
	defer e.execMu.Unlock()
	e.execs = append(e.execs, cmd)
}

// shells returns the commands that were handed the terminal.
func (e *env) shells() []*exec.Cmd {
	e.execMu.Lock()
	defer e.execMu.Unlock()
	return slices.Clone(e.execs)
}

// wrapLogs makes v create its logs views with the env's config, and records
// them.
func (e *env) wrapLogs(v *containersView) {
	v.newLogs = func(id, name string) ui.View {
		lv := newLogsView(e.st, id, name, e.logsCfg, v.prefs)
		e.logs = append(e.logs, lv)
		return lv
	}
}

// push pushes a view built by the test, as a view's command would.
func (e *env) push(v ui.View) {
	e.t.Helper()
	e.run(ui.Push(v))
	want := strings.Join(v.Crumbs(), " > ")
	e.until("view pushed", func() bool { return strings.Contains(e.location(), want) })
}

// run starts cmd; its message is delivered later by until or settle.
func (e *env) run(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	e.wg.Add(1)
	go func() {
		defer e.wg.Done()
		msg := cmd()
		if msg == nil {
			return
		}
		select {
		case e.in <- msg:
		case <-e.ctx.Done():
		}
	}()
}

// deliver hands msg to the model and starts the commands it returns.
func (e *env) deliver(msg tea.Msg) {
	switch msg := msg.(type) {
	case nil:
	case tea.BatchMsg:
		for _, c := range msg {
			e.run(c)
		}
	case tea.QuitMsg:
	default:
		e.recordConfirm(msg)
		_, cmd := e.m.Update(msg)
		e.run(cmd)
	}
}

// until delivers messages until pred holds. pred is also re-checked
// periodically, for conditions that change without a message (for example
// an engine call made by a command that returns nothing).
func (e *env) until(what string, pred func() bool) {
	e.t.Helper()
	deadline := time.NewTimer(waitTimeout)
	defer deadline.Stop()
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for !pred() {
		select {
		case msg := <-e.in:
			e.deliver(msg)
		case <-tick.C:
		case <-deadline.C:
			e.t.Fatalf("timed out waiting for %s; screen:\n%s", what, e.screen())
		}
	}
}

// settle delivers messages until none has arrived for a while.
func (e *env) settle() {
	e.t.Helper()
	quiet := time.NewTimer(100 * time.Millisecond)
	defer quiet.Stop()
	for {
		select {
		case msg := <-e.in:
			e.deliver(msg)
			quiet.Reset(100 * time.Millisecond)
		case <-quiet.C:
			return
		}
	}
}

func (e *env) press(names ...string) {
	e.t.Helper()
	for _, n := range names {
		e.deliver(uitest.KeyPress(n))
	}
}

func (e *env) typeText(s string) {
	for _, r := range s {
		e.press(string(r))
	}
}

func (e *env) screen() string { return ansi.Strip(e.m.View().Content) }

func (e *env) lines() []string { return strings.Split(e.screen(), "\n") }

// header returns the header line as plain text. Checks of the location
// use location and checks of the mode indicators use pills, which read
// them wherever they are drawn; header is for the line itself (the
// context, the connection state, how it fits).
func (e *env) header() string { return strings.TrimSpace(e.lines()[0]) }

// location returns the breadcrumb the screen shows, from the header or,
// while the header shows only the brand mark, from the frame title (see
// uitest.Location), such as `drydock > containers > web > logs`.
func (e *env) location() string { return uitest.Location(e.screen()) }

// pills returns the top view's mode indicators the header shows, in order
// and without brackets or padding (see uitest.Pills).
func (e *env) pills() []string {
	e.t.Helper()
	if st := components.Styles; st.HeaderPill.GetBackground() == st.HeaderBar.GetBackground() {
		e.t.Fatal("HeaderPill is on the bar's background: pills could not be told apart, so no pill would be found")
	}
	header, _, _ := strings.Cut(e.m.View().Content, "\n")
	return uitest.Pills(header, components.Styles.HeaderBar.Render(" "))
}

// statusLine returns the footer line's status area: its left part, with
// the right group stripped, while it shows a status (or the command bar's
// input), and "" while it shows the view's hints or nothing. The left part
// starts at the line's second cell; a view hint starts there with its
// keycap's padding, while a status starts with a visible character.
func (e *env) statusLine() string {
	ls := e.lines()
	if len(ls) == 0 {
		return ""
	}
	l := strings.TrimRight(ls[len(ls)-1], " ")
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
// group can show: the global hints (with `? help` or `? more`, after
// `: command`, `q quit` and then `. actions` are dropped), the input keys,
// the help overlay's keys and the action menu's keys. It mirrors the ui package's list, which is built from the
// code (this package cannot import ui's test helpers);
// TestHarnessStatusLine fails if a label drifts from it.
var footerRightGroups = func() []string {
	hint := func(k, d string) string { return " " + k + "  " + d }
	var out []string
	add := func(hs ...string) { out = append(out, strings.Join(hs, "  ")) }
	cmd, act, quit := hint(":", "command"), hint(".", "actions"), hint("q", "quit")
	for _, help := range []string{hint("?", "help"), hint("?", "more")} {
		add(cmd, act, help, quit)
		add(act, help, quit)
		add(act, help)
		add(help)
	}
	add(hint("enter", "run"), hint("esc", "close"))
	add(hint("esc", "close"))
	add(hint("enter", "apply"), hint("esc", "cancel"))
	add(hint("esc", "cancel"))
	add(hint("?", "help"), hint("esc", "close"))
	slices.SortStableFunc(out, func(a, b string) int { return len(b) - len(a) })
	return out
}()

// Frame and rule thresholds, as the root model applies them: the rule
// below the tabs from 12 lines, which becomes the frame's top edge on
// terminals at least 40 columns wide; the tab strip from 5 lines.
const (
	envMinTabsHeight = 5
	envMinRuleHeight = 12
	envMinFrameWidth = 40
)

// framed reports whether a screen of these lines has the content frame.
func framed(ls []string) bool {
	return len(ls) >= envMinRuleHeight && ansi.StringWidth(ls[0]) >= envMinFrameWidth
}

// unframed returns the screen lines with the content frame's sides cut
// from the lines between its edges; the edges themselves are kept. A
// screen without the frame is returned as is.
func unframed(ls []string) []string {
	if !framed(ls) {
		return ls
	}
	out := slices.Clone(ls)
	for i := 3; i < len(out)-2; i++ {
		r := []rune(out[i])
		if len(r) >= 2 {
			out[i] = string(r[1 : len(r)-1])
		}
	}
	return out
}

// content returns the lines of the content area (between the header, the
// resource tab strip, the rule below it or the frame's top edge, and the
// footer line or the frame's bottom edge), right-trimmed and without the
// frame's sides.
func (e *env) content() []string {
	ls := unframed(e.lines())
	first, last := 1, len(ls)-1
	switch {
	case framed(ls):
		first, last = 3, len(ls)-2
	case len(ls) >= envMinRuleHeight:
		first = 3
	case len(ls) >= envMinTabsHeight:
		first = 2
	}
	if last <= first {
		return nil
	}
	out := make([]string, 0, last-first)
	for _, l := range ls[first:last] {
		out = append(out, strings.TrimRight(l, " "))
	}
	return out
}

// rowFields splits a table line into its space-separated words, without
// the 2-cell gutter (the selection marker or a blank, then the mark glyph or
// a blank). A line without a gutter is not a table line and has no fields.
func rowFields(l string) []string {
	for _, gutter := range []string{"▌ ", "  ", "▌✓", " ✓"} {
		if rest, ok := strings.CutPrefix(l, gutter); ok {
			return strings.Fields(rest)
		}
	}
	return nil
}

// rowOf returns the content line listing name as its first cell, or "".
func (e *env) rowOf(name string) string {
	for _, l := range e.content() {
		if f := rowFields(l); len(f) > 0 && f[0] == name {
			return l
		}
	}
	return ""
}

// waitStatus waits until the status area contains s.
func (e *env) waitStatus(s string) {
	e.t.Helper()
	e.until("status "+s, func() bool { return strings.Contains(e.statusLine(), s) })
}

// root returns the root containers view.
func (e *env) root() *containersView { return e.containers[len(e.containers)-1] }

// selectRow moves the selection of the root view to the container called
// name.
func (e *env) selectRow(name string) {
	e.t.Helper()
	v := e.root()
	for id, c := range v.shown {
		if store.ContainerName(c) == name && v.table.Select(id) {
			return
		}
	}
	e.t.Fatalf("no row %s; screen:\n%s", name, e.screen())
}

// testHome is the home directory the projects view shortens to ~ in tests.
const testHome = "/home/me"

// testNow is the reference time of views that display ages.
var testNow = time.Date(2026, time.November, 24, 12, 0, 0, 0, time.UTC)

// command runs a command-bar entry, for example "images".
func (e *env) command(name string) {
	e.t.Helper()
	e.press(":")
	e.typeText(name)
	e.press("enter")
	e.settle()
}

func checkGolden(t *testing.T, name, got string) {
	t.Helper()
	golden := filepath.Join("testdata", name)
	if *update {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatalf("%v (run with -update to create it)", err)
	}
	if got != string(want) {
		t.Errorf("screen differs from %s (run with -update after checking):\n--- got ---\n%s\n--- want ---\n%s", golden, got, want)
	}
}

// ctr builds a container summary as the engine lists it.
func ctr(id, name, img string, state container.ContainerState, status string, ports ...container.PortSummary) container.Summary {
	return container.Summary{
		ID:      id,
		Names:   []string{"/" + name},
		Image:   img,
		ImageID: "sha256:" + strings.Repeat(img[:1], 64),
		State:   state,
		Status:  status,
		Ports:   ports,
	}
}

func cid(n int) string { return strings.Repeat(string(rune('a'+n)), 64) }

package views

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/alexnakagama/drydock/internal/docker/dockerfake"
	settings "github.com/alexnakagama/drydock/internal/prefs"
	"github.com/alexnakagama/drydock/internal/store"
	"github.com/alexnakagama/drydock/internal/ui"
	"github.com/alexnakagama/drydock/internal/ui/uitest"
)

// stateFile returns a settings file path in a fresh directory; neither the
// file nor its drydock directory exists yet.
func stateFile(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "drydock", "state.json")
}

// writeStateFile writes data as the settings file at path.
func writeStateFile(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}

// startSaved starts an env as drydock does: it loads the settings at path,
// which must be usable or missing, and saves changes back to path. It
// returns the saver so the test can quit as drydock does (see quitSaved).
// opts configure the env, as for newEnvPrefs.
func startSaved(t *testing.T, f *dockerfake.Service, width, height int, path string, opts ...envOption) (*env, *settings.Saver) {
	t.Helper()
	s, res := settings.Load(path)
	if res.Status != settings.LoadOK {
		t.Fatalf("Load(%s) = %+v", path, res)
	}
	saver := settings.NewSaver(path, res)
	return newEnvPrefs(t, f, f, width, height, prefsFrom(s, saver), opts...), saver
}

// quitSaved does what quitting drydock does to the settings: it lets the
// commands already started finish, then flushes the saver.
func (e *env) quitSaved(saver *settings.Saver) {
	e.t.Helper()
	e.settle()
	saver.Flush(2 * time.Second)
}

// waitSaved waits until the settings file at path loads as want.
func (e *env) waitSaved(path string, want settings.Settings) {
	e.t.Helper()
	e.until(fmt.Sprintf("settings %+v saved", want), func() bool {
		s, res := settings.Load(path)
		_, err := os.Stat(path)
		return err == nil && res.Status == settings.LoadOK && s == want
	})
}

// noStateFile fails the test if anything was saved at path.
func noStateFile(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("settings file at %s: %v, want none", path, err)
	}
}

// Spec "Stats remembered", and container-management "Saved between runs":
// stats turned on with t are on after a restart, and read from the engine.
func TestContainersStatsRemembered(t *testing.T) {
	path := stateFile(t)
	f, _ := sample()
	e, saver := startSaved(t, f, 120, 12, path)
	e.press("t")
	e.waitSaved(path, settings.Settings{Stats: true, Sort: settings.SortName})
	e.quitSaved(saver)

	e2, _ := startSaved(t, f, 120, 12, path)
	v := e2.root()
	if !v.prefs.Stats || !v.statsCols || !slices.Contains(e2.pills(), "stats") {
		t.Fatalf("stats not on after a restart; screen:\n%s", e2.screen())
	}
	if !strings.Contains(e2.content()[0], "CPU") || !strings.Contains(e2.content()[0], "MEM") {
		t.Errorf("column titles %q, want CPU and MEM", e2.content()[0])
	}
	e2.until("stats streams", func() bool { return f.StatsStreams() > 0 })
}

// Spec "Sort remembered": MEM order chosen with o is restored, with stats,
// after a restart.
func TestContainersSortRemembered(t *testing.T) {
	path := stateFile(t)
	f, _ := sample()
	e, saver := startSaved(t, f, 120, 12, path)
	e.press("o", "o")
	e.waitSaved(path, settings.Settings{Stats: true, Sort: settings.SortMEM})
	e.quitSaved(saver)

	e2, _ := startSaved(t, f, 120, 12, path)
	v := e2.root()
	if v.prefs.ContainersSort != sortByMem || v.sortApplied != sortByMem || !v.statsCols {
		t.Errorf("after a restart: sort %v applied %v stats %v, want MEM with stats", v.prefs.ContainersSort, v.sortApplied, v.statsCols)
	}
	if p := e2.pills(); !slices.Contains(p, "sort mem") || !slices.Contains(p, "stats") {
		t.Errorf("pills %q, want the stats and sort mem indicators", p)
	}
}

// Spec "Rapid changes": o three times ends saved in name order, with stats
// on, whatever order the writes ran in.
func TestContainersRapidSortChangesSaveTheLast(t *testing.T) {
	path := stateFile(t)
	f, _ := sample()
	e, saver := startSaved(t, f, 120, 12, path)
	e.press("o", "o", "o")
	e.quitSaved(saver)
	s, res := settings.Load(path)
	if want := (settings.Settings{Stats: true, Sort: settings.SortName}); res.Status != settings.LoadOK || s != want {
		t.Errorf("saved %+v (%+v), want %+v", s, res, want)
	}
}

// Spec "Root containers mode remembered".
func TestContainersRootModeRemembered(t *testing.T) {
	path := stateFile(t)
	f, _ := sample()
	e, saver := startSaved(t, f, 100, 12, path)
	e.press("a")
	e.waitSaved(path, settings.Settings{Sort: settings.SortName, ContainersAll: true})
	e.quitSaved(saver)

	e2, _ := startSaved(t, f, 100, 12, path)
	if !slices.Contains(e2.pills(), "all") || e2.rowOf("old") == "" {
		t.Fatalf("root view not in all mode after a restart; screen:\n%s", e2.screen())
	}
	// Back to running-only is remembered too.
	e2.press("a")
	e2.waitSaved(path, settings.Defaults())
}

// Spec "Drill-down mode not remembered": a in a drill-down neither saves
// nor changes the root view's mode, and drill-downs still start in all mode.
func TestContainersDrillDownModeNotRemembered(t *testing.T) {
	path := stateFile(t)
	f := imageSample()
	e, saver := startSaved(t, f, 120, 14, path)
	e.command("images")
	e.selectImage("nginx:1.27")
	e.press("enter")
	e.until("drill-down shown", func() bool { return strings.Contains(e.location(), "nginx:1.27 > containers") })
	if !slices.Contains(e.pills(), "all") {
		t.Fatalf("drill-down pills %q, want all mode", e.pills())
	}
	e.press("a")
	if !slices.Contains(e.pills(), "running") {
		t.Fatalf("drill-down pills %q after a, want running", e.pills())
	}
	e.settle()
	if e.prefs.ContainersAll {
		t.Error("a in a drill-down changed the root containers mode")
	}
	e.quitSaved(saver)
	noStateFile(t, path)

	e2, _ := startSaved(t, f, 120, 14, path)
	if !slices.Contains(e2.pills(), "running") || e2.rowOf("old") != "" {
		t.Fatalf("root view not running-only after a restart; screen:\n%s", e2.screen())
	}
	e2.command("images")
	e2.selectImage("nginx:1.27")
	e2.press("enter")
	e2.until("drill-down shown", func() bool { return strings.Contains(e2.location(), "nginx:1.27 > containers") })
	if !slices.Contains(e2.pills(), "all") {
		t.Errorf("drill-down pills %q after a restart, want all mode", e2.pills())
	}
}

// A drill-down shares the stats setting, so t there is saved.
func TestContainersDrillDownStatsSaved(t *testing.T) {
	path := stateFile(t)
	e, _ := startSaved(t, imageSample(), 120, 14, path)
	e.command("images")
	e.selectImage("nginx:1.27")
	e.press("enter")
	e.until("drill-down shown", func() bool { return strings.Contains(e.location(), "nginx:1.27 > containers") })
	e.press("t")
	e.waitSaved(path, settings.Settings{Stats: true, Sort: settings.SortName})
}

// Spec "Reopening the containers view": :containers keeps the a mode
// chosen in the root view, and resets the filter.
func TestContainersReopenKeepsMode(t *testing.T) {
	path := stateFile(t)
	f, _ := sample()
	e, _ := startSaved(t, f, 100, 12, path)
	e.press("a")
	e.press("/")
	e.typeText("old")
	e.press("enter")
	if !slices.Contains(e.pills(), "/old") {
		t.Fatalf("filter not applied; pills %q", e.pills())
	}
	e.command("images")
	e.command("containers")
	if p := e.pills(); !slices.Contains(p, "all") || slices.Contains(p, "/old") {
		t.Errorf("reopened pills %q, want all mode and no filter", p)
	}
	if e.rowOf("old") == "" || e.rowOf("web") == "" {
		t.Errorf("reopened view does not list every container:\n%s", e.screen())
	}
	if len(e.containers) < 2 {
		t.Fatal("the containers view was not rebuilt")
	}
}

// Container-management "On at startup when saved".
func TestContainersStatsOnAtStartupWhenSaved(t *testing.T) {
	path := stateFile(t)
	writeStateFile(t, path, `{"version":1,"containers":{"stats":true}}`)
	f, _ := sample()
	e, _ := startSaved(t, f, 120, 12, path)
	if !e.root().statsCols || !slices.Contains(e.pills(), "stats") {
		t.Fatalf("stats off at startup; screen:\n%s", e.screen())
	}
	if strings.Contains(e.content()[0], "PORTS") {
		t.Errorf("column titles %q, want no PORTS", e.content()[0])
	}
	e.until("stats streams", func() bool { return f.StatsStreams() > 0 })
}

// Container-management "Saved order at startup", and spec "Inconsistent
// saved settings": a saved CPU order starts with stats on even when the
// file says they are off.
func TestContainersSavedOrderAtStartup(t *testing.T) {
	path := stateFile(t)
	writeStateFile(t, path, `{"version":1,"containers":{"stats":false,"sort":"cpu"}}`)
	f, _ := sample()
	e, _ := startSaved(t, f, 220, 12, path) // wide enough for the o hint
	if p := e.pills(); !slices.Contains(p, "stats") || !slices.Contains(p, "sort cpu") {
		t.Errorf("pills %q, want the stats and sort cpu indicators", p)
	}
	if ft := e.footer(); !strings.Contains(ft, "sort mem") {
		t.Errorf("footer %q, want the o hint to read sort mem", ft)
	}
}

// Without a saver nothing is saved, and the remembered-setting keys return
// no command of their own.
func TestRememberedKeysWithoutSaver(t *testing.T) {
	st := store.New(dockerfake.New(), func(tea.Msg) {})
	for _, p := range []*Prefs{nil, {}, prefsFrom(settings.Settings{Stats: true}, nil)} {
		cv := newContainersView(st, store.Snapshot{}, p, []string{"containers"}, "No containers.", nil, defaultExecEnv())
		// The view is not on screen, so syncStats has nothing to start.
		if cmd := cv.toggleAll(); cmd != nil {
			t.Error("a in the root view returned a command without a saver")
		}
		if cmd := cv.toggleStats(); cmd != nil {
			t.Error("t returned a command without a saver")
		}
		if cmd := cv.cycleSort(); cmd != nil {
			t.Error("o returned a command without a saver")
		}
		iv := newImagesView(st, store.Snapshot{}, p, defaultImagesConfig())
		if cmd := iv.handleKey(uitest.KeyPress("a")); cmd != nil {
			t.Error("a in the images view returned a command without a saver")
		}
		cv.Close()
		iv.Close()
	}
}

// paneDrawn reports whether the screen shows the detail pane: the frame's
// top edge splits at the divider's `┬` and its bottom edge at `┴`.
func (e *env) paneDrawn() bool {
	e.t.Helper()
	ls := e.lines()
	if !framed(ls) {
		return false
	}
	top, bottom := ls[2], ls[len(ls)-2]
	return strings.HasPrefix(top, "╭") && strings.Contains(top, "┬") && strings.HasSuffix(top, "╮") &&
		strings.HasPrefix(bottom, "╰") && strings.Contains(bottom, "┴") && strings.HasSuffix(bottom, "╯")
}

// savedLayout returns the "layout" group of the settings file at path, as
// written: the group's fields by name.
func savedLayout(t *testing.T, path string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Layout map[string]any `json:"layout"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatalf("settings file %s: %v\n%s", path, err, data)
	}
	return file.Layout
}

// Spec "Detail pane remembered" and "First run": with nothing saved the
// pane is drawn on a wide terminal; v hides it and saves layout.detail
// false, and the next start begins with the pane hidden. v there shows it
// again, which is saved too.
func TestDetailPaneRemembered(t *testing.T) {
	path := stateFile(t)
	f, _ := sample()
	e, saver := startSaved(t, f, 160, 30, path, withDetailPane())
	if !e.paneDrawn() {
		t.Fatalf("no detail pane with default settings at 160x30; screen:\n%s", e.screen())
	}
	if !strings.Contains(e.screen(), "── Container") {
		t.Errorf("the pane does not show the selected container; screen:\n%s", e.screen())
	}
	noStateFile(t, path)

	e.press("v")
	if e.paneDrawn() {
		t.Fatalf("v did not hide the pane; screen:\n%s", e.screen())
	}
	e.waitSaved(path, settings.Settings{Sort: settings.SortName, HideDetail: true})
	if got := savedLayout(t, path); len(got) != 1 || got["detail"] != false {
		t.Errorf("saved layout %v, want {detail: false}", got)
	}
	e.quitSaved(saver)

	e2, saver2 := startSaved(t, f, 160, 30, path, withDetailPane())
	if e2.paneDrawn() || !e2.prefs.HideDetail {
		t.Fatalf("pane drawn after a restart with it hidden; screen:\n%s", e2.screen())
	}
	e2.press("v")
	if !e2.paneDrawn() {
		t.Fatalf("v did not show the pane again; screen:\n%s", e2.screen())
	}
	e2.waitSaved(path, settings.Defaults())
	if got := savedLayout(t, path); got["detail"] != true {
		t.Errorf("saved layout %v, want {detail: true}", got)
	}
	e2.quitSaved(saver2)
}

// Spec "Applies across views": the pane hidden in the containers view stays
// hidden in the images view, and the session settings every view shares
// record each change.
func TestDetailPaneHiddenAcrossViews(t *testing.T) {
	f := imageSample()
	e := newEnvPrefs(t, f, f, 160, 30, &Prefs{}, withDetailPane())
	if !e.paneDrawn() {
		t.Fatalf("no detail pane at 160x30; screen:\n%s", e.screen())
	}
	e.press("v")
	if !e.prefs.HideDetail {
		t.Error("v in the containers view did not record the pane as hidden")
	}
	e.press("2")
	e.until("images shown", func() bool { return strings.HasPrefix(e.location(), "drydock > images") })
	if e.paneDrawn() {
		t.Errorf("images view drawn with the pane after v hid it; screen:\n%s", e.screen())
	}
	e.press("v")
	if !e.paneDrawn() {
		t.Errorf("v in the images view did not show the pane; screen:\n%s", e.screen())
	}
	if e.prefs.HideDetail {
		t.Error("v in the images view did not record the pane as shown")
	}
}

// savedInput returns the "input" group of the settings file at path, as
// written: the group's fields by name.
func savedInput(t *testing.T, path string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Input map[string]any `json:"input"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatalf("settings file %s: %v\n%s", path, err, data)
	}
	return file.Input
}

// mouseOn reports whether the root model asks the terminal for mouse events.
func (e *env) mouseOn() bool {
	return e.m.View().MouseMode == tea.MouseModeCellMotion
}

// Spec "Mouse remembered" and "First run": with nothing saved the mouse is
// on; m turns it off and saves input.mouse false, and the next start begins
// with it off. m there turns it on again, which is saved too.
func TestMouseRemembered(t *testing.T) {
	path := stateFile(t)
	f, _ := sample()
	e, saver := startSaved(t, f, 160, 30, path, withMouse())
	if !e.mouseOn() {
		t.Fatalf("mouse off with default settings: MouseMode %v", e.m.View().MouseMode)
	}
	noStateFile(t, path)

	e.press("m")
	if e.mouseOn() {
		t.Fatal("m did not turn the mouse off")
	}
	if !strings.Contains(e.screen(), "mouse off") {
		t.Errorf("no status naming the new state; screen:\n%s", e.screen())
	}
	e.waitSaved(path, settings.Settings{Sort: settings.SortName, NoMouse: true})
	if got := savedInput(t, path); len(got) != 1 || got["mouse"] != false {
		t.Errorf("saved input %v, want {mouse: false}", got)
	}
	e.quitSaved(saver)

	e2, saver2 := startSaved(t, f, 160, 30, path, withMouse())
	if e2.mouseOn() || !e2.prefs.NoMouse {
		t.Fatalf("mouse on after a restart with it off: MouseMode %v", e2.m.View().MouseMode)
	}
	e2.press("m")
	if !e2.mouseOn() {
		t.Fatal("m did not turn the mouse on again")
	}
	e2.waitSaved(path, settings.Defaults())
	if got := savedInput(t, path); got["mouse"] != true {
		t.Errorf("saved input %v, want {mouse: true}", got)
	}
	e2.quitSaved(saver2)
}

// Spec "Settings saved before mouse support": a file written before the
// input group existed, with the pane hidden, starts with the pane hidden
// and the mouse on.
func TestMouseOnWithOlderSettings(t *testing.T) {
	path := stateFile(t)
	writeStateFile(t, path, `{"version": 1, "layout": {"detail": false}}`)
	f, _ := sample()
	e, _ := startSaved(t, f, 160, 30, path, withDetailPane(), withMouse())
	if e.paneDrawn() {
		t.Errorf("pane drawn although the file hides it; screen:\n%s", e.screen())
	}
	if !e.mouseOn() {
		t.Errorf("mouse off with a file that does not mention it: MouseMode %v", e.m.View().MouseMode)
	}
}

// Spec "Images mode remembered".
func TestImagesModeRemembered(t *testing.T) {
	path := stateFile(t)
	f := imageSample()
	e, saver := startSaved(t, f, 100, 15, path) // 15 lines: room for all 8 image rows inside the frame
	e.command("images")
	e.press("a")
	e.waitSaved(path, settings.Settings{Sort: settings.SortName, ImagesAll: true})
	e.quitSaved(saver)

	e2, _ := startSaved(t, f, 100, 15, path)
	if !slices.Contains(e2.pills(), "running") {
		t.Errorf("the images mode changed the containers mode: %q", e2.pills())
	}
	e2.command("images")
	if n := strings.Count(e2.screen(), "<none>:<none>"); n != 3 || !slices.Contains(e2.pills(), "all") {
		t.Errorf("images view after a restart: %d dangling rows, pills %q; want 3 and all", n, e2.pills())
	}
}

// Spec "Reopening the images view": the a mode survives switching to
// volumes and back with 2.
func TestImagesReopenKeepsMode(t *testing.T) {
	path := stateFile(t)
	e, _ := startSaved(t, imageSample(), 100, 15, path) // 15 lines: room for all 8 image rows inside the frame
	e.command("images")
	e.press("a")
	e.press("3")
	e.until("volumes shown", func() bool { return strings.HasPrefix(e.location(), "drydock > volumes") })
	e.press("2")
	e.until("images shown", func() bool { return strings.HasPrefix(e.location(), "drydock > images") })
	if len(e.images) < 2 {
		t.Fatal("the images view was not rebuilt")
	}
	if n := strings.Count(e.screen(), "<none>:<none>"); n != 3 || !slices.Contains(e.pills(), "all") {
		t.Errorf("reopened images view: %d dangling rows, pills %q; want 3 and all", n, e.pills())
	}
}

// Image-management "Starts in the saved mode".
func TestImagesStartInSavedMode(t *testing.T) {
	path := stateFile(t)
	writeStateFile(t, path, `{"version":1,"images":{"all":true}}`)
	e, _ := startSaved(t, imageSample(), 100, 15, path) // 15 lines: room for all 8 image rows inside the frame
	e.command("images")
	if n := strings.Count(e.screen(), "<none>:<none>"); n != 3 || !slices.Contains(e.pills(), "all") {
		t.Errorf("images view: %d dangling rows, pills %q; want 3 and all", n, e.pills())
	}
}

// readOnlyStateDir returns a settings path whose drydock directory exists
// but cannot be written. It skips the test as root, who can write anyway.
func readOnlyStateDir(t *testing.T) string {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	path := stateFile(t)
	dir := filepath.Dir(path)
	if err := os.Mkdir(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	return path
}

// block makes the settings at path unsavable for any user, root included,
// by putting a regular file where the drydock directory goes: creating it
// then fails with "not a directory". Call it after startSaved, which needs
// a loadable path. unblock removes the file.
func block(t *testing.T, path string) {
	t.Helper()
	dir := filepath.Dir(path)
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir, nil, 0o600); err != nil {
		t.Fatal(err)
	}
}

func unblock(t *testing.T, path string) {
	t.Helper()
	if err := os.Remove(filepath.Dir(path)); err != nil {
		t.Fatal(err)
	}
}

// saveNow runs the save command for e's current settings synchronously
// and returns its message: nil when nothing is reported.
func (e *env) saveNow() tea.Msg {
	e.t.Helper()
	cmd := e.prefs.save()
	if cmd == nil {
		e.t.Fatal("no save command")
	}
	return cmd()
}

// Spec "Read-only directory": the save fails, the setting still changes
// and the status area warns.
func TestFailedSaveReadOnlyDirectory(t *testing.T) {
	path := readOnlyStateDir(t)
	f, _ := sample()
	e, _ := startSaved(t, f, 120, 12, path)
	e.press("t")
	e.waitStatus("settings not saved")
	if !e.root().statsCols || !slices.Contains(e.pills(), "stats") {
		t.Errorf("stats did not toggle; screen:\n%s", e.screen())
	}
	noStateFile(t, path)
}

// Spec "One warning per session": the first
// failed save warns, the setting still changes, and later failures stay
// silent.
func TestFailedSaveWarnsOnce(t *testing.T) {
	path := stateFile(t)
	f, _ := sample()
	e, _ := startSaved(t, f, 120, 12, path)
	block(t, path)
	e.press("t")
	e.waitStatus("settings not saved")
	if !e.root().statsCols || !slices.Contains(e.pills(), "stats") {
		t.Errorf("stats did not toggle; screen:\n%s", e.screen())
	}
	// The reason is checked on the full message in
	// TestFailedSaveWarningSanitized: here the status area may truncate it
	// behind a long temporary path (macOS's are).

	// Replace the warning, so a second one would be visible.
	e.run(ui.Success("marker"))
	e.waitStatus("marker")
	e.press("o")
	e.settle()
	if s := e.statusLine(); !strings.Contains(s, "marker") {
		t.Errorf("status %q after a second failed save, want no new warning", s)
	}
	if !slices.Contains(e.pills(), "sort cpu") {
		t.Errorf("pills %q, want the sort to change", e.pills())
	}
	// Deterministic check of what a further failed save reports.
	if msg := e.saveNow(); msg != nil {
		t.Errorf("a further failed save reported %+v, want nothing", msg)
	}
}

// Spec "Later save succeeds" and "Failure after a success": after a
// failure, a save to a location that became usable records the current
// settings, and a failure after that success shows no new warning.
func TestSaveSucceedsAfterFailure(t *testing.T) {
	path := stateFile(t)
	f, _ := sample()
	e, _ := startSaved(t, f, 120, 12, path)
	block(t, path)
	e.press("t")
	e.waitStatus("settings not saved")
	unblock(t, path)
	e.press("a")
	e.waitSaved(path, settings.Settings{Stats: true, Sort: settings.SortName, ContainersAll: true})

	block(t, path)
	e.run(ui.Success("marker"))
	e.waitStatus("marker")
	e.press("o")
	e.settle()
	if s := e.statusLine(); !strings.Contains(s, "marker") {
		t.Errorf("status %q after a failure following a success, want no new warning", s)
	}
	if msg := e.saveNow(); msg != nil {
		t.Errorf("a failure after a success reported %+v, want nothing", msg)
	}
	if !slices.Contains(e.pills(), "sort cpu") {
		t.Errorf("pills %q, want the sort to change", e.pills())
	}
}

// A successful save shows nothing in the status area.
func TestSuccessfulSaveShowsNoStatus(t *testing.T) {
	path := stateFile(t)
	f, _ := sample()
	e, _ := startSaved(t, f, 120, 12, path)
	before := e.statusLine()
	e.press("t")
	e.waitSaved(path, settings.Settings{Stats: true, Sort: settings.SortName})
	e.settle()
	if s := e.statusLine(); s != before {
		t.Errorf("status %q after a successful save, was %q", s, before)
	}
	// Deterministic check of what a successful save reports.
	if msg := e.saveNow(); msg != nil {
		t.Errorf("a successful save reported %+v, want nothing", msg)
	}
}

// The save warning's text has terminal control characters replaced.
func TestFailedSaveWarningSanitized(t *testing.T) {
	// A regular file as the parent makes the save fail for any user, with
	// an error naming the path.
	parent := filepath.Join(t.TempDir(), "evil\x1b[31m")
	if err := os.WriteFile(parent, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(parent, "drydock", "state.json")
	p := prefsFrom(settings.Defaults(), settings.NewSaver(path, settings.LoadResult{}))
	p.Stats = true
	cmd := p.save()
	if cmd == nil {
		t.Fatal("no save command")
	}
	msg := fmt.Sprintf("%+v", cmd())
	if !strings.Contains(msg, "settings not saved: ") {
		t.Fatalf("message %q, want the save warning", msg)
	}
	if !strings.Contains(msg, "not a directory") {
		t.Errorf("message %q, want the reason", msg)
	}
	if strings.Contains(msg, "\x1b") || !strings.Contains(msg, "evil�[31m") {
		t.Errorf("message %q, want the escape replaced", msg)
	}
}

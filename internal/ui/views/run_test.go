package views

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	cerrdefs "github.com/containerd/errdefs"
	"github.com/moby/moby/api/types/container"

	"github.com/alexnakagama/drydock/internal/docker"
	"github.com/alexnakagama/drydock/internal/docker/dockerfake"
	"github.com/alexnakagama/drydock/internal/store"
)

// runEnv starts an env on f, selects the image row labelled label in the
// images view and opens a run form for it on top of the root model.
func runEnv(t *testing.T, f *dockerfake.Service, label string, width, height int) (*env, *runView) {
	t.Helper()
	e := imagesEnv(t, f, width, height)
	e.selectImage(label)
	iv := e.imagesView()
	row, ok := iv.selected()
	if !ok {
		t.Fatalf("no selected row for %s", label)
	}
	v := newRunView(e.st, iv.snap, e.prefs, row)
	e.push(v)
	return e, v
}

// fieldValue returns what the form holds for field f.
func (v *runView) fieldValue(f docker.Field) string {
	switch int(f) {
	case runFieldRestart:
		return string(runRestartPolicies[v.restart])
	case runFieldRemove:
		if v.remove {
			return "on"
		}
		return "off"
	}
	return v.inputs[f].Value()
}

// focusField moves the form's focus to f with Tab.
func (e *env) focusField(v *runView, f docker.Field) {
	e.t.Helper()
	for range runFieldCount {
		if v.focus == int(f) {
			return
		}
		e.press("tab")
	}
	e.t.Fatalf("cannot focus %v", f)
}

func TestRunViewInitialState(t *testing.T) {
	e, v := runEnv(t, imageSample(), "nginx:1.27", 80, 24)
	if got := e.location(); got != "drydock > images > nginx:1.27 > run" {
		t.Errorf("location = %q", got)
	}
	if v.focus != int(docker.FieldName) {
		t.Errorf("focus = %d, want NAME", v.focus)
	}
	for f := docker.FieldName; f <= docker.FieldVolumes; f++ {
		if got := v.fieldValue(f); got != "" {
			t.Errorf("%v = %q, want empty", f, got)
		}
	}
	if got := v.fieldValue(docker.FieldRestart); got != "no" {
		t.Errorf("RESTART = %q, want no", got)
	}
	if got := v.fieldValue(docker.FieldRemove); got != "off" {
		t.Errorf("REMOVE = %q, want off", got)
	}
	if !v.InputFocused() {
		t.Error("InputFocused = false")
	}
	if len(v.KeyHelp()) != 4 {
		t.Errorf("KeyHelp has %d bindings, want 4", len(v.KeyHelp()))
	}
	for _, in := range v.inputs {
		if in.CharLimit != runInputLimit {
			t.Errorf("CharLimit = %d, want %d", in.CharLimit, runInputLimit)
		}
	}
}

func TestRunViewGolden(t *testing.T) {
	e, _ := runEnv(t, imageSample(), "nginx:1.27", 80, 24)
	checkGolden(t, "run_80x24.golden", e.screen())

	e.press("1") // an invalid name
	e.press("enter")
	checkGolden(t, "run_error_80x24.golden", e.screen())
}

func TestRunViewFocusWraps(t *testing.T) {
	e, v := runEnv(t, imageSample(), "nginx:1.27", 80, 24)
	e.press("shift+tab")
	if v.focus != runFieldRemove {
		t.Errorf("Shift+Tab from NAME: focus = %d, want REMOVE", v.focus)
	}
	e.press("tab")
	if v.focus != int(docker.FieldName) {
		t.Errorf("Tab from REMOVE: focus = %d, want NAME", v.focus)
	}
	e.press("down", "down")
	if v.focus != int(docker.FieldEnv) {
		t.Errorf("Down twice: focus = %d, want ENV", v.focus)
	}
	e.press("up")
	if v.focus != int(docker.FieldPorts) {
		t.Errorf("Up: focus = %d, want PORTS", v.focus)
	}
	// Only the focused text input has the cursor.
	for i, in := range v.inputs {
		if in.Focused() != (i == v.focus) {
			t.Errorf("input %d focused = %v with focus %d", i, in.Focused(), v.focus)
		}
	}
}

func TestRunViewRestartCycle(t *testing.T) {
	e, v := runEnv(t, imageSample(), "nginx:1.27", 80, 24)
	e.focusField(v, docker.FieldRestart)
	e.press("right", "right")
	if got := v.fieldValue(docker.FieldRestart); got != "unless-stopped" {
		t.Errorf("after Right twice: %q, want unless-stopped", got)
	}
	e.press("space")
	if got := v.fieldValue(docker.FieldRestart); got != "always" {
		t.Errorf("after Space: %q, want always", got)
	}
	e.press("right")
	if got := v.fieldValue(docker.FieldRestart); got != "no" {
		t.Errorf("Right from always: %q, want no (wraps)", got)
	}
	e.press("left")
	if got := v.fieldValue(docker.FieldRestart); got != "always" {
		t.Errorf("Left from no: %q, want always (wraps)", got)
	}
}

func TestRunViewRemoveToggle(t *testing.T) {
	e, v := runEnv(t, imageSample(), "nginx:1.27", 80, 24)
	e.focusField(v, docker.FieldRemove)
	for _, k := range []string{"space", "left", "right"} {
		before := v.remove
		e.press(k)
		if v.remove == before {
			t.Errorf("%s did not toggle REMOVE", k)
		}
	}
	// Printable keys that are global elsewhere do nothing here.
	before := v.remove
	e.press("q")
	if v.remove != before {
		t.Error("q changed REMOVE")
	}
	if !strings.Contains(e.location(), "run") {
		t.Errorf("q left the form: %q", e.location())
	}
}

func TestRunViewTyping(t *testing.T) {
	e, v := runEnv(t, imageSample(), "nginx:1.27", 80, 24)
	e.typeText("q:?2")
	if got := v.fieldValue(docker.FieldName); got != "q:?2" {
		t.Errorf("NAME = %q, want q:?2", got)
	}
	e.press("space")
	e.press("a")
	if got := v.fieldValue(docker.FieldName); got != "q:?2 a" {
		t.Errorf("NAME = %q, want a typed space", got)
	}
	e.press("tab")
	e.deliver(tea.PasteMsg{Content: "8080:80"})
	if got := v.fieldValue(docker.FieldPorts); got != "8080:80" {
		t.Errorf("PORTS = %q after paste", got)
	}
	if got := v.fieldValue(docker.FieldName); got != "q:?2 a" {
		t.Errorf("paste reached NAME: %q", got)
	}
	for _, f := range []docker.Field{docker.FieldEnv, docker.FieldVolumes} {
		if got := v.fieldValue(f); got != "" {
			t.Errorf("%v = %q, want empty", f, got)
		}
	}
	// A paste on a toggle field goes nowhere.
	e.focusField(v, docker.FieldRestart)
	e.deliver(tea.PasteMsg{Content: "junk"})
	if got := v.fieldValue(docker.FieldRestart); got != "no" {
		t.Errorf("RESTART = %q after paste", got)
	}
	if got := v.fieldValue(docker.FieldPorts); got != "8080:80" {
		t.Errorf("paste on RESTART reached PORTS: %q", got)
	}
}

func TestRunViewAcceptsLongInput(t *testing.T) {
	e, v := runEnv(t, imageSample(), "nginx:1.27", 80, 24)
	e.focusField(v, docker.FieldEnv)
	e.deliver(tea.PasteMsg{Content: strings.Repeat("A=1 ", 1100)})
	if got := len(v.fieldValue(docker.FieldEnv)); got != runInputLimit {
		t.Errorf("ENV holds %d characters, want %d", got, runInputLimit)
	}
}

func TestRunViewScrollsToFocus(t *testing.T) {
	e, v := runEnv(t, imageSample(), "nginx:1.27", 80, 24)
	v.SetSize(80, 6)
	e.focusField(v, docker.FieldVolumes)
	v.SetSize(80, 6)
	if got := v.View(); !strings.Contains(got, "VOLUMES") || len(strings.Split(got, "\n")) != 6 {
		t.Errorf("6-line view lost VOLUMES:\n%s", got)
	}
	e.focusField(v, docker.FieldRemove)
	if got := v.View(); !strings.Contains(got, "REMOVE") {
		t.Errorf("6-line view lost REMOVE:\n%s", got)
	}
	// The whole error shows when the focused field stays shown with it.
	v.SetSize(80, 8)
	v.errText = strings.Repeat("long engine error ", 12)
	v.focus = runFieldRemove
	got := v.View()
	if !strings.Contains(got, "REMOVE") || !strings.HasSuffix(strings.TrimRight(got, " \n"), "…") &&
		!strings.Contains(got, "engine error") {
		t.Errorf("focused field or error missing:\n%s", got)
	}
	_, _, errEnd := v.lines()
	if last := strings.Split(got, "\n")[7]; strings.TrimSpace(last) == "" && errEnd >= 0 {
		t.Errorf("last error line scrolled out:\n%s", got)
	}
	// With the focus at the top, the focused field wins over the error.
	v.focus = int(docker.FieldName)
	if got := v.View(); !strings.Contains(got, "NAME") {
		t.Errorf("focused NAME scrolled out:\n%s", got)
	}
}

func TestRunViewFitsItsSize(t *testing.T) {
	_, v := runEnv(t, imageSample(), "nginx:1.27", 80, 24)
	v.errText = strings.Repeat("あいう error ", 30)
	for _, f := range []docker.Field{docker.FieldName, docker.FieldPorts, docker.FieldEnv, docker.FieldVolumes} {
		v.inputs[f].SetValue(strings.Repeat("日本語x", 200))
	}
	for _, sz := range [][2]int{{10, 3}, {20, 6}, {80, 24}, {200, 40}} {
		for _, f := range []int{0, 3, 5} {
			v.focus = f
			v.SetSize(sz[0], sz[1])
			lines := strings.Split(v.View(), "\n")
			if len(lines) != sz[1] {
				t.Errorf("%dx%d focus %d: %d lines", sz[0], sz[1], f, len(lines))
			}
			for i, l := range lines {
				if w := ansi.StringWidth(l); w != sz[0] {
					t.Errorf("%dx%d focus %d line %d is %d cells wide", sz[0], sz[1], f, i, w)
				}
			}
		}
	}
}

func TestRunViewKeyLine(t *testing.T) {
	e, v := runEnv(t, imageSample(), "nginx:1.27", 80, 24)
	if s := e.screen(); !strings.Contains(s, "tab/↓ next field · shift+tab/↑ previous field") || strings.Contains(s, "space change") {
		t.Errorf("NAME key line wrong:\n%s", s)
	}
	e.focusField(v, docker.FieldRestart)
	if s := e.screen(); !strings.Contains(s, "space change") {
		t.Errorf("RESTART key line lacks space change:\n%s", s)
	}
}

// noEngineCalls fails the test if the form reached the engine to create or
// inspect anything.
func noEngineCalls(t *testing.T, f *dockerfake.Service) {
	t.Helper()
	for _, m := range []dockerfake.Method{dockerfake.MethodContainerCreate, dockerfake.MethodContainerStart,
		dockerfake.MethodContainerRemove, dockerfake.MethodImageInspect} {
		if n := len(f.CallsTo(m)); n != 0 {
			t.Errorf("%s called %d times, want none", m, n)
		}
	}
}

func TestRunInvalidInputStaysLocal(t *testing.T) {
	cases := []struct {
		name  string
		field docker.Field
		value string
		want  string
	}{
		{"port range", docker.FieldPorts, "8000-8010:8000-8010", "range"},
		{"env without value", docker.FieldEnv, "HOME", "KEY=value"},
		{"bad volume", docker.FieldVolumes, "data", "source:target"},
		{"bad name", docker.FieldName, "a", "NAME"},
		{"unclosed quote", docker.FieldEnv, `A="b`, "quote"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := imageSample()
			e, v := runEnv(t, f, "nginx:1.27", 80, 24)
			if c.field != docker.FieldName {
				e.typeText("ok") // a value elsewhere that must survive
			}
			e.focusField(v, c.field)
			e.deliver(tea.PasteMsg{Content: c.value})
			e.press("enter")
			e.settle()
			noEngineCalls(t, f)
			if !strings.Contains(v.errText, c.want) || !strings.Contains(v.errText, c.field.String()) {
				t.Errorf("error = %q, want it to name %v and mention %q", v.errText, c.field, c.want)
			}
			if v.focus != int(c.field) {
				t.Errorf("focus = %d, want %v", v.focus, c.field)
			}
			if !strings.Contains(e.screen(), "✗ "+c.field.String()) {
				t.Errorf("error line missing:\n%s", e.screen())
			}
			if got := v.fieldValue(c.field); got != c.value {
				t.Errorf("%v = %q, value was not kept", c.field, got)
			}
			// Editing clears the error line.
			e.press("z")
			if v.errText != "" {
				t.Errorf("error %q survived an edit", v.errText)
			}
		})
	}
}

func TestRunRemoveWithRestartIsLocal(t *testing.T) {
	f := imageSample()
	e, v := runEnv(t, f, "nginx:1.27", 80, 24)
	e.focusField(v, docker.FieldRestart)
	e.press("left") // always
	e.press("tab", "space")
	e.press("enter")
	e.settle()
	noEngineCalls(t, f)
	if v.focus != runFieldRemove || !strings.Contains(v.errText, "REMOVE") {
		t.Errorf("focus %d, error %q; want REMOVE", v.focus, v.errText)
	}
	// A toggle edit clears the error.
	e.press("space")
	if v.errText != "" {
		t.Errorf("error %q survived a toggle", v.errText)
	}
}

func TestRunNameInUseIsLocal(t *testing.T) {
	f := imageSample()
	e, v := runEnv(t, f, "nginx:1.27", 80, 24)
	e.typeText("web")
	e.press("enter")
	e.settle()
	noEngineCalls(t, f)
	if !strings.Contains(v.errText, `"web"`) || !strings.Contains(v.errText, "in use") {
		t.Errorf("error = %q", v.errText)
	}
	if v.running {
		t.Error("form is running")
	}
}

func TestRunDefaults(t *testing.T) {
	f := imageSample()
	f.AddImage(img(imgID('g'), 1, day, "redis:7"))
	e, _ := runEnv(t, f, "redis:7", 80, 24)
	e.press("enter")
	e.waitStatus("run redis:7: started")

	creates := f.CallsTo(dockerfake.MethodContainerCreate)
	if len(creates) != 1 {
		t.Fatalf("ContainerCreate called %d times", len(creates))
	}
	opts := creates[0].Args[0].(docker.ContainerCreateOptions)
	if opts.Image != "redis:7" || opts.Name != "" || opts.AutoRemove || opts.Restart != container.RestartPolicyDisabled {
		t.Errorf("create options = %+v", opts)
	}
	if n := len(f.CallsTo(dockerfake.MethodContainerStart)); n != 1 {
		t.Errorf("ContainerStart called %d times", n)
	}
	if n := len(f.CallsTo(dockerfake.MethodContainerRemove)); n != 0 {
		t.Errorf("ContainerRemove called %d times", n)
	}
}

func TestRunPassesParsedOptions(t *testing.T) {
	f := imageSample()
	e, v := runEnv(t, f, "nginx:1.27", 80, 24)
	e.typeText("api")
	e.press("tab")
	e.typeText("8080:80")
	e.press("tab")
	e.typeText(`A="x y"`)
	e.press("tab")
	e.typeText("pgdata:/data")
	e.press("tab", "left") // RESTART: always
	e.press("enter")
	e.waitStatus("run nginx:1.27: started api")
	_ = v
	opts := f.CallsTo(dockerfake.MethodContainerCreate)[0].Args[0].(docker.ContainerCreateOptions)
	if opts.Name != "api" || opts.Restart != container.RestartPolicyAlways ||
		len(opts.Env) != 1 || opts.Env[0] != "A=x y" || len(opts.Binds) != 1 || opts.Binds[0] != "pgdata:/data" ||
		len(opts.PortBindings) != 1 {
		t.Errorf("create options = %+v", opts)
	}
}

func TestRunMovedTag(t *testing.T) {
	f := imageSample()
	e, v := runEnv(t, f, "app:latest", 80, 24)
	// app:latest moves to another image after the form opened.
	f.AddImage(img(imgID('b'), 52_300_000, 3*day, "app:1.0"))
	f.AddImage(img(imgID('g'), 1, day, "app:latest"))
	e.press("enter")
	e.waitStatus("now refers to a different image")
	e.until("error line", func() bool { return strings.Contains(v.errText, "now refers to a different image") })
	if n := len(f.CallsTo(dockerfake.MethodContainerCreate)); n != 0 {
		t.Errorf("ContainerCreate called %d times", n)
	}
	if v.running {
		t.Error("form still running")
	}
}

func TestRunStartFailureRemovesContainer(t *testing.T) {
	f := imageSample()
	f.FailNext(dockerfake.MethodContainerStart, errors.New("port is already allocated"))
	e, v := runEnv(t, f, "nginx:1.27", 80, 24)
	e.typeText("web2")
	e.press("tab")
	e.typeText("8080:80")
	e.press("enter")
	e.waitStatus("✗ run nginx:1.27: port is already allocated")
	e.until("error line", func() bool { return strings.Contains(v.errText, "port is already allocated") })

	rm := f.CallsTo(dockerfake.MethodContainerRemove)
	if len(rm) != 1 {
		t.Fatalf("ContainerRemove called %d times", len(rm))
	}
	if o := rm[0].Args[1].(docker.ContainerRemoveOptions); !o.Force || !o.RemoveVolumes {
		t.Errorf("remove options = %+v, want Force and RemoveVolumes", o)
	}
	if strings.Contains(v.errText, "left behind") {
		t.Errorf("error = %q", v.errText)
	}
	if v.fieldValue(docker.FieldName) != "web2" || v.fieldValue(docker.FieldPorts) != "8080:80" {
		t.Error("values were not kept")
	}
	if !strings.Contains(e.location(), "run") {
		t.Errorf("form left: %q", e.location())
	}

	// Retry with the same name after the engine accepts it.
	e.press("enter")
	e.waitStatus("run nginx:1.27: started web2")
	e.until("drill-down", func() bool { return strings.HasSuffix(e.location(), "nginx:1.27 > containers") })
}

func TestRunCleanupOutcomes(t *testing.T) {
	cases := []struct {
		name       string
		rmErr      error
		wantLeft   bool
		wantReason string
	}{
		{"not found counts as removed", cerrdefs.ErrNotFound.WithMessage("no such container"), false, ""},
		{"removal in progress counts as removed", cerrdefs.ErrConflict.WithMessage("removal of container x is already in progress"), false, ""},
		{"another error is left behind", errors.New("device busy"), true, "device busy"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := imageSample()
			f.FailNext(dockerfake.MethodContainerStart, errors.New("start failed"))
			f.FailNext(dockerfake.MethodContainerRemove, c.rmErr)
			e, v := runEnv(t, f, "nginx:1.27", 80, 24)
			e.typeText("keep")
			e.press("enter")
			e.until("error line", func() bool { return strings.Contains(v.errText, "start failed") })
			if got := strings.Contains(v.errText, "left behind"); got != c.wantLeft {
				t.Errorf("error = %q; left behind = %v, want %v", v.errText, got, c.wantLeft)
			}
			if c.wantLeft && (!strings.Contains(v.errText, "keep") || !strings.Contains(v.errText, c.wantReason)) {
				t.Errorf("error = %q, want the container name and the removal error", v.errText)
			}
		})
	}
}

func TestRunDanglingImageUsesFullID(t *testing.T) {
	f := imageSample()
	e := imagesEnv(t, f, 80, 24)
	e.press("a") // show dangling images
	var row imageRow
	found := false
	for _, r := range e.imagesView().shown {
		if r.dangling && r.img.ID == imgID('d') {
			row, found = r, true
		}
	}
	if !found {
		t.Fatalf("no dangling row; screen:\n%s", e.screen())
	}
	v := newRunView(e.st, e.imagesView().snap, e.prefs, row)
	e.push(v)
	short := strings.TrimPrefix(imgID('d'), "sha256:")[:12]
	if got := e.location(); !strings.HasSuffix(got, short+" > run") {
		t.Errorf("location = %q, want the short ID", got)
	}
	e.press("enter")
	e.waitStatus("run " + short + ": started")
	opts := f.CallsTo(dockerfake.MethodContainerCreate)[0].Args[0].(docker.ContainerCreateOptions)
	if opts.Image != imgID('d') {
		t.Errorf("Image = %q, want the full ID", opts.Image)
	}
	if n := len(f.CallsTo(dockerfake.MethodImageInspect)); n != 0 {
		t.Errorf("a row addressed by ID was inspected %d times", n)
	}
}

func TestRunResultForClosedFormIsIgnored(t *testing.T) {
	f := imageSample()
	e, first := runEnv(t, f, "nginx:1.27", 80, 24)
	e.press("esc")
	e.until("images on top", func() bool { return e.location() == "drydock > images" })

	row, _ := e.imagesView().selected()
	second := newRunView(e.st, e.imagesView().snap, e.prefs, row)
	e.push(second)
	e.deliver(runResultMsg{form: first.id, err: "from the first form"})
	if second.errText != "" {
		t.Errorf("second form got the first form's result: %q", second.errText)
	}
	e.deliver(runResultMsg{form: first.id, containerID: "abc"})
	if !strings.HasSuffix(e.location(), "> run") {
		t.Errorf("first form's success replaced the second: %q", e.location())
	}
}

func TestRunDisconnected(t *testing.T) {
	f := imageSample()
	e, v := runEnv(t, f, "nginx:1.27", 80, 24)
	f.Disconnect(errors.New("gone"))
	e.until("disconnected", func() bool { return e.st.State() == store.StateDisconnected })
	e.press("enter")
	e.until("error line", func() bool { return strings.Contains(v.errText, "not connected") })
	if !strings.Contains(e.location(), "run") {
		t.Errorf("form left: %q", e.location())
	}
}

func TestRunSuccessReplacesForm(t *testing.T) {
	f := imageSample()
	e, _ := runEnv(t, f, "nginx:1.27", 80, 24)
	e.typeText("fresh")
	e.press("enter")
	e.waitStatus("run nginx:1.27: started fresh")
	e.until("drill-down", func() bool { return e.location() == "drydock > images > nginx:1.27 > containers" })
	e.until("new container selected", func() bool { return strings.HasPrefix(e.rowOf("fresh"), "▌") })
	// Esc returns to the images view.
	e.press("esc")
	e.until("images", func() bool { return e.location() == "drydock > images" })
}

func TestRunEscBeforeResult(t *testing.T) {
	f := imageSample()
	f.FailNext(dockerfake.MethodContainerStart, errors.New("late failure"))
	e, v := runEnv(t, f, "nginx:1.27", 80, 24)
	e.press("enter")
	if !v.running {
		t.Fatal("form is not running after Enter")
	}
	e.press("enter") // ignored while pending
	e.press("esc")
	e.waitStatus("late failure")
	if got := e.location(); got != "drydock > images" {
		t.Errorf("location = %q, want the images view", got)
	}
	if n := len(f.CallsTo(dockerfake.MethodContainerCreate)); n != 1 {
		t.Errorf("ContainerCreate called %d times, want 1", n)
	}
}

func TestRunEscBeforeSuccess(t *testing.T) {
	f := imageSample()
	e, v := runEnv(t, f, "nginx:1.27", 80, 24)
	e.typeText("late")
	e.press("enter")
	if !v.running {
		t.Fatal("form is not running after Enter")
	}
	// Results are delivered only by until/settle, so Esc comes first.
	e.press("esc")
	e.waitStatus("run nginx:1.27: started late")
	e.settle()
	if got := e.location(); got != "drydock > images" {
		t.Errorf("location = %q, want the images view to stay on top", got)
	}
}

func TestRunIndicatorUsesShortID(t *testing.T) {
	f := imageSample()
	e := imagesEnv(t, f, 80, 24)
	e.press("a")
	var row imageRow
	for _, r := range e.imagesView().shown {
		if r.dangling && r.img.ID == imgID('d') {
			row = r
		}
	}
	e.push(newRunView(e.st, e.imagesView().snap, e.prefs, row))
	short := strings.TrimPrefix(imgID('d'), "sha256:")[:12]
	e.press("enter")
	e.until("indicator", func() bool { return strings.Contains(e.statusLine(), "running "+short) })
}

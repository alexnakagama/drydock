package views

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/moby/moby/api/types/container"

	"github.com/alexnakagama/drydock/internal/docker"
	"github.com/alexnakagama/drydock/internal/store"
	"github.com/alexnakagama/drydock/internal/ui"
	"github.com/alexnakagama/drydock/internal/ui/components"
	"github.com/alexnakagama/drydock/internal/ui/keys"
)

// Run timings.
const (
	// runTimeout bounds the whole run: the inspect, the create and the
	// start. The store's own action timeout is private to it.
	runTimeout = 2 * time.Minute
	// runCleanupTimeout bounds the removal of a container whose start
	// failed. It has a context of its own, so that a start that timed out
	// still gets cleaned up.
	runCleanupTimeout = 10 * time.Second
)

// Limits of the run form.
const (
	// runInputLimit is how many characters a text field accepts: the
	// components' default of 512 is too short for a list of variables or
	// mounts.
	runInputLimit = 4096
	// runLabelWidth is the width of the label column.
	runLabelWidth = 8
	// runGutter is the width of the focus marker column.
	runGutter = 2
	// runErrorLines bounds the lines the error text wraps to.
	runErrorLines = 4
)

// runFocusMarker marks the focused field, so that it shows without color.
const runFocusMarker = "▌"

// Positions of the form's fields, which are the values of docker.Field.
const (
	runFieldRestart = int(docker.FieldRestart)
	runFieldRemove  = int(docker.FieldRemove)
	runFieldCount   = runFieldRemove + 1
	runTextFields   = runFieldRestart // NAME, PORTS, ENV and VOLUMES
)

// runRestartPolicies are the values RESTART cycles through, in order.
var runRestartPolicies = []container.RestartPolicyMode{
	container.RestartPolicyDisabled,
	container.RestartPolicyOnFailure,
	container.RestartPolicyUnlessStopped,
	container.RestartPolicyAlways,
}

// runPlaceholders are the examples the empty text fields show.
var runPlaceholders = [runTextFields]string{
	docker.FieldName:    "generated if empty, e.g. web",
	docker.FieldPorts:   "8080:80 127.0.0.1:5432:5432 53/udp",
	docker.FieldEnv:     `KEY=value "OPTS=-Xmx1g -Xms256m"`,
	docker.FieldVolumes: "pgdata:/data /host/path:/etc/app:ro  (path on the engine host)",
}

var _ ui.View = (*runView)(nil)

// runResultMsg delivers the outcome of a run to the form that started it.
type runResultMsg struct {
	// form is the ID of the form the run belongs to, so that a result
	// never reaches a later form opened on the same image.
	form uint64
	// containerID is the new container's ID, on success.
	containerID string
	// err is the failure's display text, or "".
	err string
}

// runView is the form that creates and starts a container from an image.
// It is a view of its own, rather than a dialog, because it must stay open
// while the engine works and show the engine's error afterwards. It reports
// InputFocused for as long as it is on top, so the root sends it every key.
type runView struct {
	id    uint64
	st    *store.Store
	snap  store.Snapshot
	prefs *Prefs
	row   imageRow

	inputs  [runTextFields]textinput.Model
	focus   int // index of the focused field, in docker.Field order
	restart int // index in runRestartPolicies
	remove  bool

	errText string // the error line without its glyph, or ""
	running bool   // a run is in flight

	width, height int
}

// newRunView returns the run form for the image the row shows.
func newRunView(st *store.Store, snap store.Snapshot, prefs *Prefs, row imageRow) *runView {
	v := &runView{
		id:    nextViewID(),
		st:    st,
		snap:  snap,
		prefs: orNewPrefs(prefs),
		row:   row,
	}
	for i := range v.inputs {
		in := components.NewInput("", components.Clean(runPlaceholders[i]))
		in.CharLimit = runInputLimit
		components.StyleField(&in)
		v.inputs[i] = in
	}
	// Focus only styles the input here: the cursor does not blink, so the
	// command it returns is of no use.
	_ = v.inputs[v.focus].Focus()
	return v
}

func (v *runView) Init() tea.Cmd { return nil }

func (v *runView) Crumbs() []string { return []string{v.row.name(), "run"} }

func (v *runView) Indicators() []string { return nil }

// KeyHelp returns the form's bindings. The footer shows the input group
// while the form is on top, so only the help machinery reads these.
func (v *runView) KeyHelp() []key.Binding {
	km := keys.RunForm
	return []key.Binding{km.Submit, km.Next, km.Prev, km.Cancel}
}

// InputFocused is always true: the form owns the keyboard.
func (v *runView) InputFocused() bool { return true }

// Back is never reached while the form has input focus; Esc is Cancel.
func (v *runView) Back() bool { return false }

func (v *runView) Close() {}

func (v *runView) SetSize(w, h int) {
	v.width, v.height = w, h
	for i := range v.inputs {
		components.FitInput(&v.inputs[i], v.inputWidth())
	}
}

// inputWidth is the width of a text field's text area: what is left of the
// content width after the gutter and label, and the cursor cell.
func (v *runView) inputWidth() int {
	return max(v.width-runGutter-runLabelWidth-1, 1)
}

func (v *runView) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case store.SnapshotMsg:
		v.snap = msg.Snapshot
		return nil
	case runResultMsg:
		return v.handleResult(msg)
	case tea.BackgroundColorMsg:
		// The palette changed: inputs copy their styles when styled.
		for i := range v.inputs {
			components.StyleField(&v.inputs[i])
		}
		return nil
	case tea.PasteMsg:
		return v.edit(msg)
	case tea.KeyPressMsg:
		return v.handleKey(msg)
	default:
		// The focused input's own messages (its cursor).
		if v.focus < runTextFields {
			var cmd tea.Cmd
			v.inputs[v.focus], cmd = components.UpdateInput(v.inputs[v.focus], msg)
			return cmd
		}
		return nil
	}
}

func (v *runView) handleKey(msg tea.KeyPressMsg) tea.Cmd {
	km := keys.RunForm
	switch {
	case key.Matches(msg, km.Submit):
		return v.submit()
	case key.Matches(msg, km.Cancel):
		return ui.Pop()
	case key.Matches(msg, km.Next):
		return v.moveFocus(1)
	case key.Matches(msg, km.Prev):
		return v.moveFocus(-1)
	}
	if v.focus >= runTextFields {
		v.cycle(msg)
		return nil
	}
	return v.edit(msg)
}

// edit passes msg to the focused text field, and clears the error line if
// the text changed. Nothing happens on RESTART and REMOVE.
func (v *runView) edit(msg tea.Msg) tea.Cmd {
	if v.focus >= runTextFields {
		return nil
	}
	before := v.inputs[v.focus].Value()
	var cmd tea.Cmd
	v.inputs[v.focus], cmd = components.UpdateInput(v.inputs[v.focus], msg)
	if v.inputs[v.focus].Value() != before {
		v.errText = ""
	}
	return cmd
}

// cycle handles the keys of the RESTART and REMOVE fields; any other key is
// ignored.
func (v *runView) cycle(msg tea.KeyPressMsg) {
	km := keys.RunForm
	next, prev := key.Matches(msg, km.CycleNext), key.Matches(msg, km.CyclePrev)
	if !next && !prev {
		return
	}
	v.errText = ""
	if v.focus == runFieldRemove {
		v.remove = !v.remove
		return
	}
	n := len(runRestartPolicies)
	if next {
		v.restart = (v.restart + 1) % n
	} else {
		v.restart = (v.restart + n - 1) % n
	}
}

// moveFocus moves the focus by delta fields, wrapping around.
func (v *runView) moveFocus(delta int) tea.Cmd {
	return v.setFocus((v.focus + delta + runFieldCount) % runFieldCount)
}

func (v *runView) setFocus(i int) tea.Cmd {
	if i == v.focus {
		return nil
	}
	if v.focus < runTextFields {
		v.inputs[v.focus].Blur()
	}
	v.focus = i
	if i < runTextFields {
		return v.inputs[i].Focus()
	}
	return nil
}

// input returns the form's content as the parser reads it.
func (v *runView) input() docker.RunInput {
	return docker.RunInput{
		Name:    v.inputs[docker.FieldName].Value(),
		Ports:   v.inputs[docker.FieldPorts].Value(),
		Env:     v.inputs[docker.FieldEnv].Value(),
		Volumes: v.inputs[docker.FieldVolumes].Value(),
		Restart: runRestartPolicies[v.restart],
		Remove:  v.remove,
	}
}

// fail shows an error on the error line and focuses field f (a negative f
// leaves the focus alone).
func (v *runView) fail(f docker.Field, text string) tea.Cmd {
	v.errText = text
	if f < 0 {
		return nil
	}
	return v.setFocus(int(f))
}

// submit checks the form locally, then starts the run. A local failure
// never reaches the engine.
func (v *runView) submit() tea.Cmd {
	if v.running {
		return nil
	}
	opts, perr := docker.ParseRunInput(v.input())
	if perr != nil {
		return v.fail(perr.Field, components.Clean(perr.Msg))
	}
	if opts.Name != "" && v.nameInUse(opts.Name) {
		return v.fail(docker.FieldName, components.Clean(fmt.Sprintf("NAME: the name %q is in use by another container", opts.Name)))
	}
	opts.Image = v.row.ref
	v.errText = ""
	v.running = true
	return ui.Track("running "+v.row.name(), v.runCmd(opts))
}

// nameInUse reports whether a container of the latest snapshot has the
// name. The engine still decides if another client takes it meanwhile.
func (v *runView) nameInUse(name string) bool {
	return slices.ContainsFunc(v.snap.Containers(), func(c container.Summary) bool {
		return slices.Contains(c.Names, "/"+name) || slices.Contains(c.Names, name)
	})
}

// runCmd returns the command that creates and starts the container. It
// blocks until the engine has answered, and returns the status message and
// the form's result together.
func (v *runView) runCmd(opts docker.ContainerCreateOptions) tea.Cmd {
	st, form, row := v.st, v.id, v.row
	shown := row.name()
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), runTimeout)
		defer cancel()
		var id string
		err := st.Do(ctx, func(ctx context.Context, svc docker.Service) error {
			var err error
			id, err = runContainer(ctx, svc, row, opts)
			return err
		})
		if err != nil {
			reason := st.ErrorText(err)
			return tea.BatchMsg{
				ui.Error("run " + shown + ": " + reason),
				func() tea.Msg { return runResultMsg{form: form, err: reason} },
			}
		}
		started := opts.Name
		if started == "" {
			started = store.ShortID(id)
		}
		return tea.BatchMsg{
			ui.Success("run " + shown + ": started " + started),
			func() tea.Msg { return runResultMsg{form: form, containerID: id} },
		}
	}
}

// runContainer creates and starts a container from the row's image and
// returns its ID.
//
// The form showed the image the row had when it opened. A row addressed by
// a reference is inspected first: if the reference now points to another
// image, creating from it would run something the user did not choose.
//
// A container that was created but could not be started is removed, with
// its anonymous volumes, so that submitting again does not fail on its name
// (docker run leaves it "created"; a form is retried).
func runContainer(ctx context.Context, svc docker.Service, row imageRow, opts docker.ContainerCreateOptions) (string, error) {
	if row.ref != row.img.ID {
		cur, err := svc.ImageInspect(ctx, row.ref)
		if err != nil {
			return "", err
		}
		if cur.Image.ID != row.img.ID {
			return "", fmt.Errorf("%s now refers to a different image; nothing was created, close the form and check", shortRef(row.ref))
		}
	}
	id, err := svc.ContainerCreate(ctx, opts)
	if err != nil {
		return "", err
	}
	startErr := svc.ContainerStart(ctx, id)
	if startErr == nil {
		return id, nil
	}
	// A fresh context: a start that timed out still has to be cleaned up.
	cctx, cancel := context.WithTimeout(context.Background(), runCleanupTimeout)
	defer cancel()
	rmErr := svc.ContainerRemove(cctx, id, docker.ContainerRemoveOptions{Force: true, RemoveVolumes: true})
	if rmErr == nil || docker.IsRemovedOrRemoving(rmErr) {
		return "", startErr
	}
	left := opts.Name
	if left == "" {
		left = store.ShortID(id)
	}
	return "", fmt.Errorf("%w; container %s was left behind: %w", startErr, left, rmErr)
}

// handleResult shows a run's failure, or replaces the form with the image's
// containers on success. A result for another form is ignored.
func (v *runView) handleResult(msg runResultMsg) tea.Cmd {
	if msg.form != v.id {
		return nil
	}
	v.running = false
	if msg.err != "" {
		v.errText = components.Clean(msg.err)
		return nil
	}
	var opts []ContainersOption
	if msg.containerID != "" {
		opts = append(opts, WithPendingSelect(msg.containerID))
	}
	return ui.ReplaceTop(imageContainers(v.st, v.snap, v.prefs, v.row, opts...))
}

// View renders the form into the size SetSize gave: the lines are scrolled
// by whole lines to keep the focused field, and the error when there is
// room, in view.
func (v *runView) View() string {
	if v.width <= 0 || v.height <= 0 {
		return ""
	}
	lines, focusLine, errEnd := v.lines()
	off := 0
	if len(lines) > v.height {
		if errEnd >= 0 {
			// The error's last line at the bottom, so all of it shows.
			off = errEnd - v.height + 1
		}
		// The focused field stays shown, whatever the error needs.
		off = min(max(off, focusLine-v.height+1), focusLine)
		off = min(max(off, 0), len(lines)-v.height)
	}
	out := make([]string, v.height)
	for i := range out {
		if j := off + i; j < len(lines) {
			out[i] = components.Fit(lines[j], v.width) + ansi.ResetStyle
		} else {
			out[i] = strings.Repeat(" ", v.width)
		}
	}
	return strings.Join(out, "\n")
}

// lines returns every line of the form, the index of the focused field's
// line, and the index of the error's last line (-1 without an error).
func (v *runView) lines() (lines []string, focusLine, errEnd int) {
	muted := components.Styles.DetailLabel
	lines = append(lines, fieldGutter(false)+muted.Render(components.Fit("IMAGE", runLabelWidth)+components.Clean(v.row.name())))
	for f := range runFieldCount {
		if f == v.focus {
			focusLine = len(lines)
		}
		lines = append(lines, v.fieldLine(f))
	}
	lines = append(lines, "", fieldGutter(false)+muted.Render(components.Truncate(v.keyLine(), v.width-runGutter)))
	errEnd = -1
	if v.errText != "" {
		for _, l := range v.errorLines() {
			lines = append(lines, fieldGutter(false)+components.Styles.StatusError.Render(l))
		}
		errEnd = len(lines) - 1
	}
	return lines, focusLine, errEnd
}

// fieldGutter returns the cells before a label: the focus marker when
// focused.
func fieldGutter(focused bool) string {
	if focused {
		return components.Styles.SelectionMarker.Render(runFocusMarker) + " "
	}
	return strings.Repeat(" ", runGutter)
}

// fieldLine renders field f on one line.
func (v *runView) fieldLine(f int) string {
	focused := f == v.focus
	label := docker.Field(f).String()
	labelStyle := components.Styles.DetailLabel
	if focused {
		labelStyle = components.Styles.InputPrompt
	}
	cell := fieldGutter(focused) + labelStyle.Render(components.Fit(label, runLabelWidth))
	room := max(v.width-runGutter-runLabelWidth, 1)
	switch f {
	case runFieldRestart:
		return cell + string(runRestartPolicies[v.restart])
	case runFieldRemove:
		val := "off"
		if v.remove {
			val = "on"
		}
		note := components.Styles.DetailLabel.Render("  remove the container when it exits")
		return cell + components.Truncate(val+note, room)
	}
	field := components.Truncate(strings.ReplaceAll(v.inputs[f].View(), "\x00", ""), room)
	if pad := room - ansi.StringWidth(field); pad > 0 {
		field += components.Styles.DialogField.Render(strings.Repeat(" ", pad))
	}
	return cell + field
}

// keyLine names the keys the footer does not show while the form is open.
func (v *runView) keyLine() string {
	s := "tab/↓ next field · shift+tab/↑ previous field"
	if v.focus >= runTextFields {
		s += " · space change"
	}
	return s
}

// errorLines returns the error line, wrapped to the width and bounded in
// height, the first led by the error glyph.
func (v *runView) errorLines() []string {
	lead := "✗ "
	width := max(v.width-runGutter, 1)
	text := strings.Split(ansi.Wrap(lead+v.errText, width, ""), "\n")
	if len(text) > runErrorLines {
		text = text[:runErrorLines]
		text[runErrorLines-1] = components.Truncate(text[runErrorLines-1]+"…", width)
	}
	return text
}

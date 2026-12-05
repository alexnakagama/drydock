package views

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/moby/moby/api/types/container"

	"github.com/alexnakagama/drydock/internal/docker"
	"github.com/alexnakagama/drydock/internal/store"
	"github.com/alexnakagama/drydock/internal/ui"
	"github.com/alexnakagama/drydock/internal/ui/components"
	"github.com/alexnakagama/drydock/internal/ui/keys"
)

// projectColumns are the projects view's columns. PROJECT and WORKING DIR
// are searched by the filter, as displayed (with the home directory shown
// as ~).
var projectColumns = []components.Column{
	{Title: "PROJECT", Width: 20, Flex: true, Filter: true},
	{Title: "RUNNING", Width: 7, Align: components.AlignRight},
	{Title: "STATE", Width: 9}, // a state glyph, a space, then the state
	{Title: "WORKING DIR", Width: 30, Flex: true, Filter: true, Muted: true},
}

// Column indexes of the projects view's sortable columns, in the order of
// projectsSortSettings.
const (
	projectColName = iota
	projectColState
)

// projectSortColumns are the projects view's sortable columns, in the order
// `o` cycles them. STATE orders running, then partial, then exited in its
// natural direction. Equal rows are ordered by compareProjects.
var projectSortColumns = sortColumns[store.Project]{
	projectColName: {
		title:   "PROJECT",
		label:   projectsSortSettings[projectColName],
		setting: projectsSortSettings[projectColName],
		less:    func(a, b store.Project) int { return cmp.Compare(a.Name, b.Name) },
	},
	projectColState: {
		title:   "STATE",
		label:   projectsSortSettings[projectColState],
		setting: projectsSortSettings[projectColState],
		desc:    true,
		// ProjectExited < ProjectPartial < ProjectRunning.
		less: func(a, b store.Project) int { return cmp.Compare(a.State, b.State) },
	},
}

// compareProjects orders projects that compare equal on the sort column by
// name. It is never reversed.
func compareProjects(a, b store.Project) int { return cmp.Compare(a.Name, b.Name) }

// noWorkingDir is the WORKING DIR cell of a project whose containers record
// no working directory.
const noWorkingDir = "-"

// projectsConfig holds what the projects view takes from its environment.
// Tests replace it.
type projectsConfig struct {
	// home is the user's home directory, shown as ~ in WORKING DIR, or ""
	// to show every path unchanged.
	home string
}

// defaultProjectsConfig reads the user's home directory once. If it cannot
// be read, paths are shown unchanged.
func defaultProjectsConfig() projectsConfig {
	home, err := os.UserHomeDir()
	if err != nil {
		home = ""
	}
	return projectsConfig{home: home}
}

var (
	_ ui.Positioner    = (*projectsView)(nil)
	_ ui.Detailer      = (*projectsView)(nil)
	_ ui.Wheeler       = (*projectsView)(nil)
	_ ui.LineClicker   = (*projectsView)(nil)
	_ ui.HeaderClicker = (*projectsView)(nil)
	_ ui.Seeker        = (*projectsView)(nil)
)

// projectsView lists the Compose projects derived from the containers'
// labels (see store.Snapshot.Projects) and acts on the selected one.
type projectsView struct {
	st    *store.Store
	snap  store.Snapshot
	cfg   projectsConfig
	prefs *Prefs // shared with the containers views it opens

	table components.Table
	// shown maps the names of the listed projects to their summaries in
	// snap.
	shown map[string]store.Project
}

// NewProjects returns the projects view. prefs are the session's settings,
// passed on to the containers views it opens; nil gives the view settings
// of its own.
func NewProjects(st *store.Store, snap store.Snapshot, prefs *Prefs) ui.View {
	return newProjectsView(st, snap, prefs, defaultProjectsConfig())
}

func newProjectsView(st *store.Store, snap store.Snapshot, prefs *Prefs, cfg projectsConfig) *projectsView {
	if st == nil {
		panic("views: nil store")
	}
	v := &projectsView{
		st:    st,
		snap:  snap,
		cfg:   cfg,
		prefs: orNewPrefs(prefs),
		table: components.NewTable(projectColumns),
	}
	v.applySort()
	return v
}

func (v *projectsView) Init() tea.Cmd { return nil }

func (v *projectsView) SetSize(w, h int) { v.table.SetSize(w, h) }

func (v *projectsView) View() string { return v.table.View() }

func (v *projectsView) Crumbs() []string { return []string{"projects"} }

func (v *projectsView) Indicators() []string {
	if f := v.table.Filter(); f != "" {
		return []string{"/" + f}
	}
	return nil
}

// KeyHelp returns the view's bindings in priority order, as copies: the
// row actions are disabled when no row is selected, s is labeled by what it
// would do to the selected project (stop or start) and disabled when it
// would do neither, and r is disabled when the project has nothing to
// restart. Key presses are still matched against keys.Projects, so a
// disabled hint never disables its key: pressing it explains why it is
// unavailable.
func (v *projectsView) KeyHelp() []key.Binding {
	km := keys.Projects
	ctrs, startStop, restart := km.Containers, km.StartStop, km.Restart
	p, ok := v.selected()
	if !ok {
		disable(&ctrs, &startStop, &restart)
	} else {
		switch {
		case len(stopTargets(p)) > 0:
			startStop.SetHelp(km.StartStop.Help().Key, "stop")
		case len(startTargets(p)) > 0:
			startStop.SetHelp(km.StartStop.Help().Key, "start")
		default:
			disable(&startStop)
		}
		if len(restartTargets(p)) == 0 {
			disable(&restart)
		}
	}
	return []key.Binding{ctrs, startStop, restart, keys.Table.Filter, projectSortColumns.hint(km.Sort, v.prefs.ProjectsSort), km.Reverse}
}

// Position reports the table's selection and row counts (ui.Positioner).
func (v *projectsView) Position() (selected, listed, total int, filtered bool) {
	return v.table.Position()
}

// Window reports which listed rows the table shows (ui.Windower).
func (v *projectsView) Window() (first, shown, listed int) {
	return v.table.Window()
}

// Wheel moves the selection one row per vertical wheel step (ui.Wheeler).
// A list does not scroll sideways, so dx is ignored.
func (v *projectsView) Wheel(dy, _ int) { wheelTable(&v.table, dy) }

// ClickLine selects the row drawn on line y and reports whether the
// selection changed (ui.LineClicker).
func (v *projectsView) ClickLine(y int) bool { return clickTableLine(&v.table, y) }

// Seek selects the row at fraction f of the listed rows (ui.Seeker).
func (v *projectsView) Seek(f float64) { seekTable(&v.table, f) }

func (v *projectsView) InputFocused() bool { return v.table.InputFocused() }

func (v *projectsView) Back() bool { return v.table.Back() }

func (v *projectsView) Close() {}

func (v *projectsView) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case store.SnapshotMsg:
		v.snap = msg.Snapshot
		v.refresh()
		return nil
	case tea.PasteMsg:
		_, cmd := v.table.Update(msg)
		return cmd
	case tea.BackgroundColorMsg:
		// The palette changed: the filter input restyles itself.
		_, cmd := v.table.Update(msg)
		return cmd
	case tea.KeyPressMsg:
		return v.handleKey(msg)
	default:
		// The filter input's own messages (cursor) while it is focused.
		if v.table.InputFocused() {
			_, cmd := v.table.Update(msg)
			return cmd
		}
		return nil
	}
}

// ClickHeader sorts by the column whose title is drawn at column x of the
// title line, or reverses the order if it is the sorted one, and returns the
// command that saves it (ui.HeaderClicker).
func (v *projectsView) ClickHeader(x int) tea.Cmd {
	st, ok := clickTableTitle(&v.table, projectColumns, projectSortColumns, v.prefs.ProjectsSort, x)
	if !ok {
		return nil
	}
	return v.setSort(st)
}

// RowAt reports whether line y shows a row, changing nothing
// (ui.LineClicker).
func (v *projectsView) RowAt(y int) bool { return tableRowAt(&v.table, y) }

func (v *projectsView) handleKey(msg tea.KeyPressMsg) tea.Cmd {
	if ok, cmd := v.table.Update(msg); ok {
		return cmd
	}
	km := keys.Projects
	switch {
	case key.Matches(msg, km.Sort):
		return v.setSort(projectSortColumns.next(v.prefs.ProjectsSort))
	case key.Matches(msg, km.Reverse):
		return v.setSort(v.prefs.ProjectsSort.toggleReverse())
	}
	p, ok := v.selected()
	if !ok {
		switch {
		case key.Matches(msg, km.StartStop):
			return ui.Error("start/stop is unavailable: no project selected")
		case key.Matches(msg, km.Restart):
			return ui.Error("restart is unavailable: no project selected")
		}
		return nil
	}
	switch {
	case key.Matches(msg, km.Containers):
		return v.showContainers(p.Name)
	case key.Matches(msg, km.StartStop):
		return v.startStop(p)
	case key.Matches(msg, km.Restart):
		return v.restart(p)
	}
	return nil
}

// selected returns the selected project as of the current snapshot.
func (v *projectsView) selected() (store.Project, bool) {
	r, ok := v.table.Selected()
	if !ok {
		return store.Project{}, false
	}
	p, ok := v.shown[r.Key]
	return p, ok
}

// Detail describes the selected project for the detail pane (ui.Detailer)
// from its summary cached by refresh: its state, running count and working
// directory as the row shows them, its service containers, each with its
// state glyph and service, and, when it has any, its one-off containers
// the same way.
func (v *projectsView) Detail() (string, []components.DetailSection, bool) {
	p, ok := v.selected()
	if !ok {
		return "", nil, false
	}
	tone := projectTone(p.State)
	secs := []components.DetailSection{
		{Title: "Project", Fields: []components.DetailField{
			{Label: "STATE", Values: []components.DetailValue{toneValue(tone, p.State.String())}},
			field("RUNNING", strconv.Itoa(p.Running)+"/"+strconv.Itoa(p.Total())),
			field("WORKING DIR", v.workingDir(p.WorkingDir)),
		}},
		{Title: "Services", Fields: []components.DetailField{{Values: serviceValues(p.Services)}}},
	}
	if len(p.OneOffs) > 0 {
		secs = append(secs, components.DetailSection{Title: "One-off",
			Fields: []components.DetailField{{Values: serviceValues(p.OneOffs)}}})
	}
	return p.Name, secs, true
}

// serviceValues returns one value per container of a project, in the given
// order: its name after its state glyph, then its Compose service, the
// services lined up, all in the container's state tone.
func serviceValues(cs []container.Summary) []components.DetailValue {
	names := make([]string, len(cs))
	for i, c := range cs {
		names[i] = detailText(store.ContainerName(c))
	}
	col := pairColumn(names)
	vals := make([]components.DetailValue, len(cs))
	for i, c := range cs {
		service := detailText(c.Labels[store.ComposeServiceLabel])
		if service == "" {
			service = noCompose
		}
		vals[i] = toneValue(containerTone(c.State), pair(names[i], service, col))
	}
	return vals
}

// setSort makes st the projects order of the session, shows it, and saves
// it.
func (v *projectsView) setSort(st sortState) tea.Cmd {
	v.prefs.ProjectsSort = st
	v.applySort()
	return v.prefs.save()
}

// applySort shows the session's projects order: the marker on the sorted
// column's title, and the rows in that order, keeping the selection.
// SetColumns drops the rows, so refresh must follow.
func (v *projectsView) applySort() {
	v.table.SetColumns(projectSortColumns.titleWith(projectColumns, v.prefs.ProjectsSort))
	v.refresh()
}

// refresh rebuilds the rows from the snapshot in the session's order. Rows
// are keyed by project name, which the snapshot keeps unique, so the
// selection follows its project across snapshots.
func (v *projectsView) refresh() {
	projects := v.snap.Projects()
	sortRows(projects, projectSortColumns, v.prefs.ProjectsSort, compareProjects)
	v.shown = make(map[string]store.Project, len(projects))
	rows := make([]components.Row, 0, len(projects))
	for _, p := range projects {
		v.shown[p.Name] = p
		tone := projectTone(p.State)
		rows = append(rows, components.Row{Key: p.Name, Tone: tone, Cells: []string{
			p.Name,
			strconv.Itoa(p.Running) + "/" + strconv.Itoa(p.Total()),
			toneGlyph(tone) + " " + p.State.String(),
			v.workingDir(p.WorkingDir),
		}})
	}
	if v.snap.Loaded() {
		v.table.SetEmptyText("No Compose projects.")
	} else {
		v.table.SetEmptyText("Loading projects…")
	}
	v.table.SetRows(rows)
}

// workingDir returns the WORKING DIR cell for dir: noWorkingDir if it is
// empty, otherwise dir with the home directory shown as ~.
func (v *projectsView) workingDir(dir string) string {
	if dir == "" {
		return noWorkingDir
	}
	return shortenHome(dir, v.cfg.home)
}

// shortenHome shows path as ~ when it is the home directory and replaces
// the home directory with ~ when path lies inside it: home followed by a
// path separator, so /home/meow is not shortened for the home /home/me.
// Both are compared cleaned (see filepath.Clean), so /home/me/../other is
// not inside /home/me; a shortened path is shown cleaned. Any other path,
// and every path when home is empty, relative or the root directory, is
// returned unchanged.
func shortenHome(path, home string) string {
	if home == "" || !filepath.IsAbs(home) || !filepath.IsAbs(path) {
		return path
	}
	home = filepath.Clean(home)
	if home == filepath.VolumeName(home)+string(filepath.Separator) {
		return path // the root directory: every path would be inside it
	}
	clean := filepath.Clean(path)
	if clean == home {
		return "~"
	}
	rest, ok := strings.CutPrefix(clean, home)
	if !ok || rest == "" || (rest[0] != '/' && rest[0] != filepath.Separator) {
		return path
	}
	return "~" + rest
}

// projectTone colors a project row by its state: running is good, partial
// needs attention and exited is dimmed.
func projectTone(s store.ProjectState) components.Tone {
	switch s {
	case store.ProjectRunning:
		return components.ToneGood
	case store.ProjectPartial:
		return components.ToneWarn
	default:
		return components.ToneDim
	}
}

// showContainers pushes a containers view listing every container of the
// named project, running or stopped, one-off containers included, with the
// SERVICE column in place of PROJECT. Its scoped prune (P) is limited to
// the project's stopped containers.
func (v *projectsView) showContainers(name string) tea.Cmd {
	return ui.Push(NewFilteredContainers(v.st, v.snap, v.prefs, []string{name, "containers"},
		"No containers in project "+name+".", func(c container.Summary) bool { return inProject(c, name) },
		WithServiceColumn()))
}

// inProject reports whether c belongs to the named project, following the
// same rule as the snapshot's project index: its project label is exactly
// name, which is never empty.
func inProject(c container.Summary, name string) bool {
	return name != "" && c.Labels[store.ComposeProjectLabel] == name
}

// stopTargets returns the containers s stops: the project's running
// service containers. Paused and restarting ones are left alone, as the
// single-container s leaves them, and one-off containers are never acted
// on.
func stopTargets(p store.Project) []container.Summary {
	return serviceContainers(p, func(s container.ContainerState) bool { return s == container.StateRunning })
}

// startTargets returns the containers s starts when none is running: the
// project's created and exited service containers. Nothing is created, so
// a service whose container was removed stays absent.
func startTargets(p store.Project) []container.Summary {
	return serviceContainers(p, func(s container.ContainerState) bool {
		return s == container.StateCreated || s == container.StateExited
	})
}

// restartTargets returns the containers r restarts: every service
// container of the project that is not paused, whatever its other state.
// A paused container cannot act on SIGTERM, so restarting it would wait
// out its whole stop timeout while holding a slot of the parallel runner.
func restartTargets(p store.Project) []container.Summary {
	return serviceContainers(p, func(s container.ContainerState) bool { return s != container.StatePaused })
}

// serviceContainers returns p's service containers whose state satisfies
// keep, in p's order (name then ID).
func serviceContainers(p store.Project, keep func(container.ContainerState) bool) []container.Summary {
	var out []container.Summary
	for _, c := range p.Services {
		if keep(c.State) {
			out = append(out, c)
		}
	}
	return out
}

// startStop stops the selected project's running service containers or,
// when none is running, starts its created and exited ones. Otherwise
// nothing is sent to the engine.
func (v *projectsView) startStop(p store.Project) tea.Cmd {
	name := docker.SanitizeText(p.Name)
	if ts := stopTargets(p); len(ts) > 0 {
		return v.act(name, "stop", "stopping", "stopped", ts, docker.Service.ContainerStop)
	}
	if ts := startTargets(p); len(ts) > 0 {
		return v.act(name, "start", "starting", "started", ts, docker.Service.ContainerStart)
	}
	if len(p.Services) == 0 {
		return ui.Error(fmt.Sprintf("start/stop is unavailable for project %s: it has no service container", name))
	}
	return ui.Error(fmt.Sprintf("start/stop is unavailable for project %s: no service container is running, created or exited", name))
}

// restart restarts the selected project's service containers that are not
// paused. Otherwise nothing is sent to the engine.
func (v *projectsView) restart(p store.Project) tea.Cmd {
	name := docker.SanitizeText(p.Name)
	if ts := restartTargets(p); len(ts) > 0 {
		return v.act(name, "restart", "restarting", "restarted", ts, docker.Service.ContainerRestart)
	}
	if len(p.Services) == 0 {
		return ui.Error(fmt.Sprintf("restart is unavailable for project %s: it has no service container", name))
	}
	return ui.Error(fmt.Sprintf("restart is unavailable for project %s: every service container is paused", name))
}

// act runs call on every target in parallel, without confirmation, bounded
// by projectActionTimeout, and reports the outcome naming the project (see
// parallelAction.run). The targets were chosen from the view's snapshot;
// they are acted on by ID, so a container that changed state meanwhile is
// handled by the engine (a stop of a stopped container does nothing) and a
// removed one is reported as failed.
func (v *projectsView) act(project, verb, gerund, past string, targets []container.Summary,
	call func(docker.Service, context.Context, string) error) tea.Cmd {
	return ui.Track(gerund+" "+project, v.st.ActionWith(verb+" "+project, projectActionTimeout,
		func(ctx context.Context, svc docker.Service) (string, error) {
			n, _, err := parallelAction[container.Summary]{
				name: store.ContainerName,
				act: func(ctx context.Context, c container.Summary) error {
					return call(svc, ctx, c.ID)
				},
				verb: past,
			}.run(ctx, targets)
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("%s %s of %s", past, plural(n, "container", "containers"), project), nil
		}))
}

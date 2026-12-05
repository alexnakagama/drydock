package views

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	cerrdefs "github.com/containerd/errdefs"
	"github.com/docker/go-units"
	"github.com/moby/moby/api/types/container"

	"github.com/alexnakagama/drydock/internal/docker"
	"github.com/alexnakagama/drydock/internal/store"
	"github.com/alexnakagama/drydock/internal/ui"
	"github.com/alexnakagama/drydock/internal/ui/components"
	"github.com/alexnakagama/drydock/internal/ui/keys"
)

// viewIDs numbers view instances. Every non-key message reaches every view
// on the stack, and several views of one type can be stacked (a containers
// view and a drill-down containers view), so a view's asynchronous results
// carry its ID and other views ignore them.
var viewIDs atomic.Uint64

func nextViewID() uint64 { return viewIDs.Add(1) }

// containerColumns are the containers view's columns while no container in
// the engine belongs to a Compose project. NAME and IMAGE are searched by the
// filter.
var containerColumns = []components.Column{
	{Title: "NAME", Width: 18, Flex: true, Filter: true},
	{Title: "IMAGE", Width: 24, Flex: true, Filter: true},
	{Title: "STATUS", Width: 24}, // a state glyph, a space, then the status
	{Title: "PORTS", Width: 24, Flex: true, Muted: true},
}

// statsColumns replace PORTS with the live CPU and MEM columns while stats
// are shown. They take as many cells as containerColumns (96 with the
// gaps, 98 with the table's gutter), so both layouts fit the 98 columns a
// 100-column terminal leaves inside the content frame; MEM, the last flex
// column, gets any width left over. CPU is right-aligned so that its values
// line up.
var statsColumns = []components.Column{
	{Title: "NAME", Width: 18, Flex: true, Filter: true},
	{Title: "IMAGE", Width: 20, Flex: true, Filter: true},
	{Title: "STATUS", Width: 24},
	{Title: "CPU", Width: 7, Align: components.AlignRight, MuteUnits: true},
	{Title: "MEM", Width: 19, Flex: true, Meter: true, MuteUnits: true},
}

// composeColumnWidth is the minimum width of the Compose column (PROJECT or
// SERVICE).
const composeColumnWidth = 12

// composeContainerColumns and composeStatsColumns are containerColumns and
// statsColumns with the Compose column after NAME, shown while any
// container in the engine belongs to a Compose project. The other minimum
// widths are narrowed so that both still take 96 cells with the gaps. The
// Compose column's title is set by composeColumns.
var (
	composeContainerColumns = []components.Column{
		{Title: "NAME", Width: 16, Flex: true, Filter: true},
		{Width: composeColumnWidth, Flex: true, Filter: true},
		{Title: "IMAGE", Width: 18, Flex: true, Filter: true},
		{Title: "STATUS", Width: 24},
		{Title: "PORTS", Width: 18, Flex: true, Muted: true},
	}
	composeStatsColumns = []components.Column{
		{Title: "NAME", Width: 16, Flex: true, Filter: true},
		{Width: composeColumnWidth, Flex: true, Filter: true},
		{Title: "IMAGE", Width: 12, Flex: true, Filter: true},
		{Title: "STATUS", Width: 24},
		{Title: "CPU", Width: 7, Align: components.AlignRight, MuteUnits: true},
		{Title: "MEM", Width: 15, Flex: true, Meter: true, MuteUnits: true},
	}
)

// composeMode says which Compose label a containers view shows in its
// Compose column.
type composeMode uint8

const (
	// composeProject shows the project label, in the PROJECT column: the
	// root containers view and the image and volume drill-downs.
	composeProject composeMode = iota
	// composeService shows the service label, in the SERVICE column: a
	// project's drill-down, whose containers all share one project.
	composeService
)

// title returns the Compose column's header.
func (m composeMode) title() string {
	if m == composeService {
		return "SERVICE"
	}
	return "PROJECT"
}

// label returns the label the Compose column shows.
func (m composeMode) label() string {
	if m == composeService {
		return store.ComposeServiceLabel
	}
	return store.ComposeProjectLabel
}

// cell returns c's Compose column cell: the mode's label, or noCompose when
// c has none.
func (m composeMode) cell(c container.Summary) string {
	if v := c.Labels[m.label()]; v != "" {
		return v
	}
	return noCompose
}

// noCompose is the Compose column's cell for a container without the label.
const noCompose = "-"

// columnsFor returns the column set for a layout: stats or ports, with or
// without the Compose column titled for mode. It returns a new slice when
// compose is set, so the package-level sets are never modified.
func columnsFor(stats, compose bool, mode composeMode) []components.Column {
	switch {
	case !compose && !stats:
		return containerColumns
	case !compose:
		return statsColumns
	}
	cols := composeContainerColumns
	if stats {
		cols = composeStatsColumns
	}
	cols = slices.Clone(cols)
	cols[1].Title = mode.title()
	return cols
}

// ContainersOption configures a drill-down containers view (see
// NewFilteredContainers).
type ContainersOption func(*containersOptions)

type containersOptions struct {
	compose composeMode
	pending string
}

// WithServiceColumn makes the view's Compose column show each container's
// Compose service, under SERVICE, instead of its project. It is for a
// drill-down listing the containers of one project.
func WithServiceColumn() ContainersOption {
	return func(o *containersOptions) { o.compose = composeService }
}

// WithPendingSelect makes the view select the container with the given ID
// as soon as a snapshot lists it, for a drill-down opened right after that
// container was created. Any input that moves the selection (a key press,
// the wheel, a click or the scrollbar) cancels it, so the user's choice
// always wins; an ID that never appears changes nothing.
func WithPendingSelect(id string) ContainersOption {
	return func(o *containersOptions) { o.pending = id }
}

// noStats is a stats cell's text when there is no value to show.
const noStats = "-"

var (
	_ ui.Positioner    = (*containersView)(nil)
	_ ui.Activatable   = (*containersView)(nil)
	_ ui.Marker        = (*containersView)(nil)
	_ ui.Wheeler       = (*containersView)(nil)
	_ ui.LineClicker   = (*containersView)(nil)
	_ ui.HeaderClicker = (*containersView)(nil)
	_ ui.Seeker        = (*containersView)(nil)
)

// statsMsg delivers a stats batch to the containers view, and the
// subscription, that asked for it.
type statsMsg struct {
	view  uint64
	sub   *store.StatsSub
	stats map[string]store.ContainerStats
}

// containersView lists containers and acts on the selected one.
//
// The root containers view lists every container, running-only unless the
// session's ContainersAll says otherwise.
// A drill-down view (see NewFilteredContainers) lists only the containers
// matching a fixed predicate and starts in "all" mode.
type containersView struct {
	id   uint64
	st   *store.Store
	snap store.Snapshot

	crumbs []string
	// match restricts a drill-down view to some containers; nil lists all.
	match func(container.Summary) bool
	// emptyText is shown when no container matches (in "all" mode, or in
	// running-only mode with no stopped container hidden).
	emptyText string
	all       bool
	// pending is the ID of a container to select once it is listed (see
	// WithPendingSelect); empty when there is none.
	pending string

	table components.Table
	// list holds the listed containers in display order, and shown maps
	// their IDs to them; both come from snap.
	list  []container.Summary
	shown map[string]container.Summary

	// prefs are the session's settings; prefs.Stats is what the user last
	// chose in any containers view. statsCols is the layout the table has,
	// which follows prefs.Stats whenever the view is on screen.
	prefs     *Prefs
	statsCols bool
	// sortApplied is the row order list was last sorted in (see
	// effectiveSort): what the header and the `o` hint describe.
	sortApplied sortState
	// compose says what the Compose column shows, and composeCols whether
	// the table has it: while the snapshot has any Compose project,
	// whatever the listed rows.
	compose     composeMode
	composeCols bool
	// active is set while the view is on screen (ui.Activatable), and
	// closed once Close has been called.
	active, closed bool
	// conn is the last connection state the view was told about. Stats
	// cells show noStats while it is not StateConnected.
	conn store.State
	// sub is the stats subscription, held only while the view is active
	// with stats on; subCtx is cancelled when sub is closed, which ends the
	// command waiting for its next batch. stats is sub's latest batch.
	sub       *store.StatsSub
	subCtx    context.Context
	subCancel context.CancelFunc
	stats     map[string]store.ContainerStats

	exec execEnv
	// probing is set while a shell probe started by this view runs.
	probing bool
	// newLogs creates the logs view for a container; tests replace it.
	newLogs func(containerID, name string) ui.View
	// now is the reference time for the detail pane's CREATED field; tests
	// replace it.
	now func() time.Time
}

// NewContainers returns the root containers view, listing running
// containers, or every container when prefs.ContainersAll is set, until `a`
// is pressed. prefs are the session's settings, shared with every other
// containers view; nil gives the view settings of its own.
func NewContainers(st *store.Store, snap store.Snapshot, prefs *Prefs) ui.View {
	return newContainersView(st, snap, prefs, []string{"containers"}, "No containers.", nil, defaultExecEnv())
}

// NewFilteredContainers returns a drill-down containers view that lists
// only the containers, running or stopped, for which match returns true.
// prefs are as for NewContainers. crumbs are its breadcrumb segments (for
// example {"nginx:1.27", "containers"}) and emptyText is shown when no
// container matches. The view starts in "all" mode; `a` toggles it as usual.
// Its Compose column shows the project unless opts say otherwise (see
// WithServiceColumn).
func NewFilteredContainers(st *store.Store, snap store.Snapshot, prefs *Prefs, crumbs []string, emptyText string,
	match func(container.Summary) bool, opts ...ContainersOption) ui.View {
	if match == nil {
		panic("views: nil container predicate")
	}
	return newContainersView(st, snap, prefs, slices.Clone(crumbs), emptyText, match, defaultExecEnv(), opts...)
}

// newContainersView builds a containers view: the root view when match is
// nil, starting in the session's ContainersAll mode, and otherwise a
// drill-down, starting in all mode.
func newContainersView(st *store.Store, snap store.Snapshot, prefs *Prefs, crumbs []string, emptyText string,
	match func(container.Summary) bool, env execEnv, opts ...ContainersOption) *containersView {
	if st == nil {
		panic("views: nil store")
	}
	var o containersOptions
	for _, opt := range opts {
		if opt != nil {
			opt(&o)
		}
	}
	prefs = orNewPrefs(prefs)
	composeCols := snap.NumProjects() > 0
	v := &containersView{
		id:          nextViewID(),
		st:          st,
		snap:        snap,
		crumbs:      crumbs,
		match:       match,
		emptyText:   emptyText,
		all:         match != nil || prefs.ContainersAll,
		prefs:       prefs,
		statsCols:   prefs.Stats,
		compose:     o.compose,
		pending:     o.pending,
		composeCols: composeCols,
		conn:        st.State(),
		exec:        env,
		now:         time.Now,
	}
	v.sortApplied = v.effectiveSort()
	v.table = components.NewTable(v.columns())
	v.newLogs = func(id, name string) ui.View { return newLogsView(st, id, name, defaultLogsConfig(), v.prefs) }
	v.refresh()
	return v
}

func (v *containersView) Init() tea.Cmd { return nil }

func (v *containersView) SetSize(w, h int) { v.table.SetSize(w, h) }

func (v *containersView) View() string { return v.table.View() }

func (v *containersView) Crumbs() []string { return v.crumbs }

func (v *containersView) Indicators() []string {
	ind := []string{"running"}
	if v.all {
		ind[0] = "all"
	}
	if v.statsCols {
		ind = append(ind, "stats")
	}
	if f := v.table.Filter(); f != "" {
		ind = append(ind, "/"+f)
	}
	return ind
}

// KeyHelp returns the view's bindings in priority order, as copies:
// actions that do not apply to the selected container (or that need a
// selection when there is none) are disabled, and `s`, `p`, `t` and `o` are
// labelled with what they would do. `p` follows `s`, so it is dropped late;
// `P`, which needs no selection, comes just before `t`, and `t` and `o`
// come last, so they are the first hints the footer drops when it runs out
// of room, `o` first. Key presses are still matched against keys.Containers,
// so a disabled hint never disables its key. While listed rows are marked,
// `s`, `p`, `r` and `d` describe the marked containers instead (see bulkHint).
func (v *containersView) KeyHelp() []key.Binding {
	km := keys.Containers
	logs, startStop, pause, shell, inspect, restart, del := km.Logs, km.StartStop, km.Pause, km.Shell, km.Inspect, km.Restart, km.Delete
	stats, sortKey, reverse := km.Stats, km.Sort, km.Reverse
	if v.statsCols {
		stats.SetHelp(km.Stats.Help().Key, "ports")
	}
	sortKey.SetHelp(km.Sort.Help().Key, "sort "+containerSortColumns(v.conn, v.stats).nextLabel(v.sortApplied))
	c, ok := v.selected()
	if !ok {
		disable(&logs, &startStop, &pause, &shell, &inspect, &restart, &del)
	} else {
		switch c.State {
		case container.StateRunning:
			startStop.SetHelp(km.StartStop.Help().Key, "stop")
			pause.SetHelp(km.Pause.Help().Key, "pause")
		case container.StatePaused:
			disable(&startStop)
			pause.SetHelp(km.Pause.Help().Key, "unpause")
		case container.StateCreated, container.StateExited:
			startStop.SetHelp(km.StartStop.Help().Key, "start")
			disable(&pause)
		default:
			disable(&startStop, &pause)
		}
		if c.State != container.StateRunning {
			disable(&shell)
		}
	}
	if cs := v.listedMarkedContainers(); len(cs) > 0 {
		// The bulk keys act on the listed marked containers: their hints
		// describe those, from the same plans the keys run (spec "Bulk
		// footer hints"). The other hints still follow the selected row.
		startStop, pause, restart, del = km.StartStop, km.Pause, km.Restart, km.Delete
		bulkHint(&startStop, startStopPlan(cs))
		bulkHint(&pause, pausePlan(cs))
		bulkHint(&restart, restartPlan(cs))
		del = bulkDeleteHint(km.Delete, len(cs))
	}
	return []key.Binding{logs, startStop, pause, shell, inspect, restart, del, km.ToggleAll, keys.Table.Filter, km.Prune, stats, sortKey, reverse}
}

// Position reports the table's selection and row counts (ui.Positioner).
func (v *containersView) Position() (selected, listed, total int, filtered bool) {
	return v.table.Position()
}

// Window reports which listed rows the table shows (ui.Windower).
func (v *containersView) Window() (first, shown, listed int) {
	return v.table.Window()
}

// Wheel moves the selection one row per vertical wheel step (ui.Wheeler).
// A list does not scroll sideways, so dx is ignored.
func (v *containersView) Wheel(dy, _ int) {
	defer v.cancelPendingIfMoved(v.selectedKey())
	wheelTable(&v.table, dy)
}

// ClickLine selects the row drawn on line y and reports whether the
// selection changed (ui.LineClicker).
func (v *containersView) ClickLine(y int) bool {
	defer v.cancelPendingIfMoved(v.selectedKey())
	return clickTableLine(&v.table, y)
}

// ClickHeader sorts by the column whose title is drawn at column x of the
// title line, or reverses the order if it is the one shown sorted, and
// returns the command that saves it (ui.HeaderClicker). Like `o` and `O` it
// starts from the order the view shows. CPU and MEM titles are only drawn
// with stats on, so a click never has to turn them on.
func (v *containersView) ClickHeader(x int) tea.Cmd {
	st, ok := clickTableTitle(&v.table, columnsFor(v.statsCols, v.composeCols, v.compose), containerSortColumns(v.conn, v.stats), v.sortApplied, x)
	if !ok {
		return nil
	}
	return v.setSort(st)
}

// RowAt reports whether line y shows a row, changing nothing
// (ui.LineClicker).
func (v *containersView) RowAt(y int) bool { return tableRowAt(&v.table, y) }

// Seek selects the row at fraction f of the listed rows (ui.Seeker).
func (v *containersView) Seek(f float64) {
	defer v.cancelPendingIfMoved(v.selectedKey())
	seekTable(&v.table, f)
}

// Marks reports how many containers are marked and how many of those are
// not listed (ui.Marker).
func (v *containersView) Marks() (marked, hidden int) { return v.table.MarkCounts() }

func (v *containersView) InputFocused() bool { return v.table.InputFocused() }

// Back clears the filter, or else the marks, and reports whether it did
// either; with neither, Esc goes back.
func (v *containersView) Back() bool { return v.table.Back() || v.table.ClearMarks() }

// Close stops reading stats. The view ignores SetActive afterwards.
func (v *containersView) Close() {
	v.closed = true
	v.active = false
	v.closeStats()
}

// SetActive starts reading stats when the view comes on screen with stats
// on, and stops when it leaves the screen (ui.Activatable). A view revealed
// again first takes the layout and the sort order chosen meanwhile in
// another containers view.
func (v *containersView) SetActive(active bool) tea.Cmd {
	if v.closed {
		return nil
	}
	v.active = active
	if active {
		switch {
		case v.statsCols != v.prefs.Stats:
			v.applyLayout()
		case v.sortApplied != v.effectiveSort():
			v.setRows()
		}
	}
	return v.syncStats()
}

func (v *containersView) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case store.SnapshotMsg:
		v.snap = msg.Snapshot
		v.refresh()
		if v.sub != nil {
			v.sub.SetTargets(v.statsTargets())
		}
		return nil
	case store.ConnectionMsg:
		if msg.State == v.conn {
			return nil
		}
		v.conn = msg.State
		if v.statsCols {
			v.setRows()
		}
		return nil
	case statsMsg:
		return v.receiveStats(msg)
	case execProbeMsg:
		if msg.view != v.id {
			return nil
		}
		return v.startShell(msg)
	case execDoneMsg:
		if msg.view != v.id {
			return nil
		}
		return v.shellDone(msg)
	case tea.PasteMsg:
		// Pasting into the filter can refilter, and so move the selection.
		defer v.cancelPendingIfMoved(v.selectedKey())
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

func (v *containersView) handleKey(msg tea.KeyPressMsg) tea.Cmd {
	defer v.cancelPendingIfMoved(v.selectedKey())
	if ok, cmd := v.table.Update(msg); ok {
		return cmd
	}
	if ok, _ := markKey(&v.table, msg, nil); ok {
		return nil
	}
	km := keys.Containers
	if key.Matches(msg, km.ToggleAll) {
		return v.toggleAll()
	}
	if key.Matches(msg, km.Stats) {
		return v.toggleStats()
	}
	if key.Matches(msg, km.Sort) {
		return v.cycleSort()
	}
	if key.Matches(msg, km.Reverse) {
		return v.reverseSort()
	}
	if key.Matches(msg, km.Prune) {
		return v.confirmPrune()
	}
	if cmd, ok := bulkKey(&v.table, msg,
		bulkAction{km.StartStop, v.bulkStartStop},
		bulkAction{km.Pause, v.bulkPause},
		bulkAction{km.Restart, v.bulkRestart},
		bulkAction{km.Delete, v.confirmBulkDelete},
	); ok {
		return cmd
	}
	c, ok := v.selected()
	if !ok {
		return nil
	}
	switch {
	case key.Matches(msg, km.StartStop):
		return v.startStop(c)
	case key.Matches(msg, km.Pause):
		return v.pause(c)
	case key.Matches(msg, km.Restart):
		return v.restart(c)
	case key.Matches(msg, km.Delete):
		return v.confirmDelete(c)
	case key.Matches(msg, km.Inspect):
		return v.inspect(c)
	case key.Matches(msg, km.Logs):
		return ui.Push(v.newLogs(c.ID, store.ContainerName(c)))
	case key.Matches(msg, km.Shell):
		return v.shell(c)
	}
	return nil
}

// bulkStartStop stops the listed marked running containers or, when none
// is running, starts the created and exited ones (see startStopPlan).
func (v *containersView) bulkStartStop(marked []components.Row) tea.Cmd {
	return v.runBulk(startStopPlan(v.markedContainers(marked)))
}

// bulkPause pauses the listed marked running containers or, when none is
// running, unpauses the paused ones (see pausePlan).
func (v *containersView) bulkPause(marked []components.Row) tea.Cmd {
	return v.runBulk(pausePlan(v.markedContainers(marked)))
}

// bulkRestart restarts the listed marked containers that are not paused
// (see restartPlan).
func (v *containersView) bulkRestart(marked []components.Row) tea.Cmd {
	return v.runBulk(restartPlan(v.markedContainers(marked)))
}

// markedContainers returns the containers of marked, the listed marked
// rows, as of the current snapshot and in the view's order. Every listed
// row is in shown; a row that is not is left out rather than acted on
// from stale data.
func (v *containersView) markedContainers(marked []components.Row) []container.Summary {
	cs := make([]container.Summary, 0, len(marked))
	for _, r := range marked {
		if c, ok := v.shown[r.Key]; ok {
			cs = append(cs, c)
		}
	}
	return cs
}

// listedMarkedContainers returns the listed marked containers, in the
// view's order; nil when no listed row is marked.
func (v *containersView) listedMarkedContainers() []container.Summary {
	marked := v.table.Marked()
	if len(marked) == 0 {
		return nil
	}
	return v.markedContainers(marked)
}

// bulkPlan is what a bulk container key does to the marked containers it
// was given: the engine call it makes, on which of them, and how many it
// skips because their state does not take the action.
type bulkPlan struct {
	// verb, gerund and past name the action, as in "stop", "stopping" and
	// "stopped"; unavailable is the error shown when targets is empty.
	verb, gerund, past string
	unavailable        string
	call               func(docker.Service, context.Context, string) error
	// targets are the containers acted on, in the order given.
	targets []container.Summary
	skipped int
}

// splitByState returns the containers of cs whose state satisfies keep, in
// order, and how many it left out.
func splitByState(cs []container.Summary, keep func(container.ContainerState) bool) (targets []container.Summary, skipped int) {
	for _, c := range cs {
		if keep(c.State) {
			targets = append(targets, c)
		} else {
			skipped++
		}
	}
	return targets, skipped
}

// isRunning reports whether s is the running state.
func isRunning(s container.ContainerState) bool { return s == container.StateRunning }

// startStopPlan is the plan of a bulk `s` (spec "Bulk start and stop
// containers"): stop the running containers of cs when any is running,
// otherwise start the created and exited ones. Paused, restarting and
// dead containers are always skipped: a paused container cannot act on
// SIGTERM, so stopping it would wait out its whole stop timeout, as a
// single `s` refuses too.
func startStopPlan(cs []container.Summary) bulkPlan {
	if ts, skipped := splitByState(cs, isRunning); len(ts) > 0 {
		return bulkPlan{verb: "stop", gerund: "stopping", past: "stopped",
			call: docker.Service.ContainerStop, targets: ts, skipped: skipped}
	}
	ts, skipped := splitByState(cs, func(s container.ContainerState) bool {
		return s == container.StateCreated || s == container.StateExited
	})
	return bulkPlan{verb: "start", gerund: "starting", past: "started",
		unavailable: "start/stop is unavailable for the marked containers: none is running, created or exited",
		call:        docker.Service.ContainerStart, targets: ts, skipped: skipped}
}

// pausePlan is the plan of a bulk `p` (spec "Bulk pause and unpause
// containers"): pause the running containers of cs when any is running,
// otherwise unpause the paused ones.
func pausePlan(cs []container.Summary) bulkPlan {
	if ts, skipped := splitByState(cs, isRunning); len(ts) > 0 {
		return bulkPlan{verb: "pause", gerund: "pausing", past: "paused",
			call: docker.Service.ContainerPause, targets: ts, skipped: skipped}
	}
	ts, skipped := splitByState(cs, func(s container.ContainerState) bool { return s == container.StatePaused })
	return bulkPlan{verb: "unpause", gerund: "unpausing", past: "unpaused",
		unavailable: "pause/unpause is unavailable for the marked containers: none is running or paused",
		call:        docker.Service.ContainerUnpause, targets: ts, skipped: skipped}
}

// restartPlan is the plan of a bulk `r` (spec "Bulk restart containers"):
// restart every container of cs that is not paused. A paused container
// cannot act on SIGTERM, so restarting it would wait out its whole stop
// timeout while holding a slot of the parallel runner.
func restartPlan(cs []container.Summary) bulkPlan {
	ts, skipped := splitByState(cs, func(s container.ContainerState) bool { return s != container.StatePaused })
	return bulkPlan{verb: "restart", gerund: "restarting", past: "restarted",
		unavailable: "restart is unavailable for the marked containers: every one is paused",
		call:        docker.Service.ContainerRestart, targets: ts, skipped: skipped}
}

// runBulk runs p's call on every target in parallel, without confirmation
// (as a single-row s, p or r and a project action do), bounded by
// projectActionTimeout since a stop or restart waits up to each
// container's own stop timeout. With no target, nothing is sent to the
// engine and p.unavailable is shown.
//
// The targets were chosen from the view's snapshot and are acted on by
// ID, so a container that changed state meanwhile is handled by the engine
// and a removed one is reported as failed. The marks are left as they are
// (spec "Marks kept after an action").
func (v *containersView) runBulk(p bulkPlan) tea.Cmd {
	if len(p.targets) == 0 {
		return ui.Error(p.unavailable)
	}
	targets, call, past, skipped := p.targets, p.call, p.past, p.skipped
	what := plural(len(targets), "container", "containers")
	return ui.Track(p.gerund+" "+what, v.st.ActionWith(p.verb+" "+what, projectActionTimeout,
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
			return bulkDetail(past, n, 0, skipped), nil
		}))
}

// bulkHint labels b, a copy of a bulk key's binding, with p's verb and
// target count, as in "stop 3", or disables it when p has no target.
func bulkHint(b *key.Binding, p bulkPlan) {
	if len(p.targets) == 0 {
		disable(b)
		return
	}
	b.SetHelp(b.Help().Key, fmt.Sprintf("%s %d", p.verb, len(p.targets)))
}

// bulkDetail is the success detail of a bulk container action, such as
// "stopped 3 containers, 1 skipped" or "removed 2 containers, 1 already
// gone".
func bulkDetail(past string, done, gone, skipped int) string {
	s := past + " " + plural(done, "container", "containers")
	if gone > 0 {
		s += fmt.Sprintf(", %d already gone", gone)
	}
	if skipped > 0 {
		s += fmt.Sprintf(", %d skipped", skipped)
	}
	return s
}

// confirmBulkDelete asks once before removing the listed marked
// containers (spec "Bulk delete containers"). The dialog lists them by
// name (see bulkBody) and names those that are running, paused or
// restarting, which are force-removed as a single delete does; volumes
// are always kept.
//
// Force is decided per container from the snapshot the dialog was opened
// on, so what is removed with force is what the dialog said. The removals
// run in parallel, since force-removing running containers one by one is
// slow, and a container removed meanwhile by another client is counted as
// already gone.
func (v *containersView) confirmBulkDelete(marked []components.Row) tea.Cmd {
	targets := v.markedContainers(marked)
	if len(targets) == 0 {
		return ui.Error("delete: the marked containers are no longer listed")
	}
	lines := make([]string, len(targets))
	var active []container.Summary
	for i, c := range targets {
		lines[i] = "  " + store.ContainerName(c) + "  " + stateName(c.State)
		if isActive(c.State) {
			active = append(active, c)
		}
	}
	var notes []string
	switch len(active) {
	case 0:
	case 1:
		notes = append(notes, fmt.Sprintf("%s is %s and will be force-removed (killed, then removed).",
			store.ContainerName(active[0]), stateName(active[0].State)))
	default:
		names := make([]string, len(active))
		for i, c := range active {
			names[i] = store.ContainerName(c)
		}
		notes = append(notes, fmt.Sprintf("%d are running, paused or restarting and will be force-removed (killed, then removed): %s.",
			len(active), listNames(names)))
	}
	if len(targets) == 1 {
		notes = append(notes, "Its volumes are kept.")
	} else {
		notes = append(notes, "Their volumes are kept.")
	}
	body := bulkDialogBody(notes, lines)
	what := plural(len(targets), "container", "containers")
	return ui.Confirm("Delete "+what+"?", body,
		ui.Track("deleting "+what, v.st.ActionWith("delete "+what, projectActionTimeout,
			func(ctx context.Context, svc docker.Service) (string, error) {
				n, gone, err := parallelAction[container.Summary]{
					name: store.ContainerName,
					act: func(ctx context.Context, c container.Summary) error {
						err := svc.ContainerRemove(ctx, c.ID, docker.ContainerRemoveOptions{Force: isActive(c.State), RemoveVolumes: false})
						if cerrdefs.IsNotFound(err) {
							return fmt.Errorf("%w: %w", errContainerGone, err)
						}
						return err
					},
					gone: errContainerGone,
					verb: "removed",
				}.run(ctx, targets)
				if err != nil {
					return "", err
				}
				return bulkDetail("removed", n, gone, 0), nil
			})))
}

// selectedKey returns the key of the selected row, or "" with none.
func (v *containersView) selectedKey() string {
	r, _ := v.table.Selected()
	return r.Key
}

// cancelPendingIfMoved drops the pending selection when the selected row is
// no longer the one with key before: the user moved it. A refresh keeps the
// selection on the same key, so it never counts.
func (v *containersView) cancelPendingIfMoved(before string) {
	if v.pending != "" && v.selectedKey() != before {
		v.pending = ""
	}
}

// selected returns the selected container as of the current snapshot.
func (v *containersView) selected() (container.Summary, bool) {
	r, ok := v.table.Selected()
	if !ok {
		return container.Summary{}, false
	}
	c, ok := v.shown[r.Key]
	return c, ok
}

// toggleAll flips the view between running-only and all containers. In the
// root view (match == nil) the mode is a remembered setting: it becomes the
// session's ContainersAll and is saved. A drill-down's mode is its own.
func (v *containersView) toggleAll() tea.Cmd {
	v.all = !v.all
	v.refresh()
	if v.match != nil {
		return nil
	}
	v.prefs.ContainersAll = v.all
	return v.prefs.save()
}

// toggleStats flips the session's stats setting and applies it to this
// view: other containers views take it when they are next shown. Turning
// stats off also sets the sort order back to name, since the CPU and MEM
// orders sort on the stats columns (see Prefs.ContainersSort). The new settings are
// saved.
func (v *containersView) toggleStats() tea.Cmd {
	v.prefs.Stats = !v.prefs.Stats
	if !v.prefs.Stats && v.prefs.ContainersSort.col != containerColName {
		v.prefs.ContainersSort = sortState{}
	}
	v.applyLayout()
	return tea.Batch(v.syncStats(), v.prefs.save())
}

// cycleSort moves the session's sort order to the next one (name, CPU,
// MEM, then name) and applies it to this view: other containers views take
// it when they are next shown. Choosing CPU or MEM with stats off turns
// stats on, as `t` would, starting the stats subscription; choosing name
// leaves stats as they are. The new settings are saved.
//
// The next order follows the one this view shows, which is what its `o`
// hint names.
func (v *containersView) cycleSort() tea.Cmd {
	return v.setSort(v.sortApplied.next(len(containerSortColumns(v.conn, v.stats))))
}

// setSort makes st the session's containers order and applies it to this
// view, as cycleSort describes, and saves the settings.
func (v *containersView) setSort(st sortState) tea.Cmd {
	v.prefs.ContainersSort = st
	if st.col != containerColName && !v.prefs.Stats {
		v.prefs.Stats = true
	}
	if v.statsCols != v.prefs.Stats {
		v.applyLayout()
	} else {
		v.setRows()
	}
	return tea.Batch(v.syncStats(), v.prefs.save())
}

// reverseSort flips the direction of the order this view shows, keeping the
// column, and saves the new settings. Like cycleSort it starts from the
// order the view shows, which its hints describe. It never changes stats:
// the shown order is name, or a CPU or MEM order that already has them on.
func (v *containersView) reverseSort() tea.Cmd {
	v.prefs.ContainersSort = v.sortApplied.toggleReverse()
	v.setRows()
	return v.prefs.save()
}

// effectiveSort returns the order the rows are sorted in: the session's
// sort order while the table shows the stats columns, and name otherwise,
// so a view whose layout has not caught up with prefs (one hidden while
// another view changed them) never sorts on columns it does not show.
func (v *containersView) effectiveSort() sortState {
	st := v.prefs.ContainersSort.valid(len(containerSortSettings))
	if v.statsCols || st.col == containerColName {
		return st
	}
	return sortState{}
}

// applyLayout switches the table to the layout prefs.Stats and the
// snapshot select, keeping the filter and the selection.
func (v *containersView) applyLayout() {
	v.setColumns()
	v.setRows()
}

// setColumns gives the table the column set prefs.Stats and the snapshot
// select: the Compose column is shown while the snapshot has any Compose
// project. The caller must call setRows next.
func (v *containersView) setColumns() {
	v.statsCols = v.prefs.Stats
	v.composeCols = v.snap.NumProjects() > 0
	v.table.SetColumns(v.columns())
}

// columns returns the table's columns for its layout, the sorted column's
// title carrying the marker for the order the rows are sorted in
// (sortApplied).
func (v *containersView) columns() []components.Column {
	return containerSortColumns(v.conn, v.stats).titleWith(columnsFor(v.statsCols, v.composeCols, v.compose), v.sortApplied)
}

// syncStats holds a stats subscription exactly while the view is on screen
// with stats on. It returns the command waiting for the first batch of a
// new subscription.
func (v *containersView) syncStats() tea.Cmd {
	want := v.active && v.statsCols && !v.closed
	switch {
	case want && v.sub == nil:
		v.sub = v.st.SubscribeStats()
		v.subCtx, v.subCancel = context.WithCancel(context.Background())
		// A new subscription starts with no values, and the rows may still
		// show those of an earlier one if the view was hidden meanwhile.
		v.stats = nil
		v.setRows()
		v.sub.SetTargets(v.statsTargets())
		return v.waitStats()
	case !want && v.sub != nil:
		v.closeStats()
		// A hidden view is redrawn when it is shown again; one still on
		// screen (stats turned off) is redrawn by the layout switch.
	}
	return nil
}

// closeStats closes the subscription, if any, and forgets its values.
func (v *containersView) closeStats() {
	if v.sub == nil {
		return
	}
	v.sub.Close()
	v.subCancel()
	v.sub, v.subCtx, v.subCancel = nil, nil, nil
	v.stats = nil
}

// waitStats returns a command that delivers the subscription's next batch,
// or nothing once the subscription is closed.
func (v *containersView) waitStats() tea.Cmd {
	id, sub, ctx := v.id, v.sub, v.subCtx
	return func() tea.Msg {
		select {
		case b := <-sub.C():
			return statsMsg{view: id, sub: sub, stats: b}
		case <-ctx.Done():
			return nil
		}
	}
}

// receiveStats takes a batch from the current subscription and waits for
// the next one. Batches for another view, or from a subscription closed
// since, are dropped.
//
// A batch received while disconnected is kept but not shown: the cells show
// noStats until the connection is back. Each batch holds every current
// value, but one is sent only when a value changed, so a discarded batch
// may not be followed by another and the cells would show the older values
// once reconnected. A batch equal to the one shown changes nothing.
func (v *containersView) receiveStats(msg statsMsg) tea.Cmd {
	if msg.view != v.id || msg.sub == nil || msg.sub != v.sub {
		return nil
	}
	if maps.Equal(msg.stats, v.stats) {
		return v.waitStats()
	}
	v.stats = msg.stats
	if v.statsCols && v.conn == store.StateConnected {
		v.setRows()
	}
	return v.waitStats()
}

// statsTargets returns the IDs of the running containers the view lists,
// whatever the "all" mode and the filter: those it reads stats for.
func (v *containersView) statsTargets() []string {
	var ids []string
	for _, c := range v.snap.Containers() {
		if c.State != container.StateRunning || (v.match != nil && !v.match(c)) {
			continue
		}
		ids = append(ids, c.ID)
	}
	return ids
}

// refresh rebuilds the list from the snapshot and the current mode. Marks
// are kept for the containers still in the view's scope, listed or left out
// by the running-only mode, and dropped for the others.
func (v *containersView) refresh() {
	var list []container.Summary
	hidden := 0
	inScope := make(map[string]struct{})
	for _, c := range v.snap.Containers() {
		if v.match != nil && !v.match(c) {
			continue
		}
		inScope[c.ID] = struct{}{}
		if !v.all && !isActive(c.State) {
			hidden++
			continue
		}
		list = append(list, c)
	}
	slices.SortFunc(list, compareByName)

	// The Compose column follows the whole snapshot, not the listed rows,
	// so neither the `a` mode nor the filter makes the layout jump.
	if want := v.snap.NumProjects() > 0; want != v.composeCols {
		v.composeCols = want
		v.table.SetColumns(v.columns())
	}

	keepMarksIn(&v.table, v.snap, inScope)

	v.list = list
	v.shown = make(map[string]container.Summary, len(list))
	for _, c := range list {
		v.shown[c.ID] = c
	}

	switch {
	case !v.snap.Loaded():
		v.table.SetEmptyText("Loading containers…")
	case !v.all && hidden > 0:
		v.table.SetEmptyHint(
			fmt.Sprintf("No running containers (%d stopped; press ", hidden),
			keys.Containers.ToggleAll.Help().Key,
			" to show all).",
		)
	case !v.all && v.match == nil:
		v.table.SetEmptyText("No running containers.")
	default:
		v.table.SetEmptyText(v.emptyText)
	}
	v.setRows()
	// Not while the filter is being typed: the selection must not jump
	// under the user's cursor.
	if v.pending != "" && !v.table.InputFocused() {
		if _, ok := v.shown[v.pending]; ok && v.table.Select(v.pending) {
			v.pending = ""
		}
	}
}

// setRows sorts the list in the effective order (see effectiveSort) and
// rebuilds the table rows from it, in the table's layout. Every path that
// changes the rows or the values they are sorted on ends here, so the order
// always matches the cells shown. The table keeps the selection on the
// same container wherever its row moves.
func (v *containersView) setRows() {
	if st := v.effectiveSort(); st != v.sortApplied {
		// The marker follows the order the rows are in. SetColumns drops
		// the rows, which SetRows below restores.
		v.sortApplied = st
		v.table.SetColumns(v.columns())
	}
	sortRows(v.list, containerSortColumns(v.conn, v.stats), v.sortApplied, compareByName)
	v.table.SetRows(v.rows())
}

// rows returns the table rows for the list, in its current order and the
// table's layout. In the stats layout the CPU and MEM cells take their
// usage tones and the row its memory level as the MEM meter (see
// statsLevels).
func (v *containersView) rows() []components.Row {
	rows := make([]components.Row, len(v.list))
	for i, c := range v.list {
		cells := make([]string, 0, 6)
		cells = append(cells, store.ContainerName(c))
		if v.composeCols {
			cells = append(cells, v.compose.cell(c))
		}
		cells = append(cells,
			displayImage(c.Image),
			containerGlyph(c.State)+" "+displayStatus(c),
		)
		r := components.Row{Key: c.ID, Tone: containerTone(c.State)}
		if v.statsCols {
			cpu, mem := v.statsCells(c)
			cpuTone, memTone, meter, hasMeter := statsLevels(shownStats(c, v.conn, v.stats))
			if cpuTone != components.ToneDefault || memTone != components.ToneDefault {
				r.CellTones = make([]components.Tone, len(cells)+2)
				r.CellTones[len(cells)] = cpuTone
				r.CellTones[len(cells)+1] = memTone
			}
			r.Meter, r.HasMeter = meter, hasMeter
			cells = append(cells, cpu, mem)
		} else {
			cells = append(cells, FormatPorts(c.Ports))
		}
		r.Cells = cells
		rows[i] = r
	}
	return rows
}

// statsLevels returns how the stats cells showing s are drawn: the CPU and
// MEM cells' usage tones (see usageTone), and the memory level the MEM
// meter shows, if any. s must come from shownStats, so placeholder cells,
// containers that are not running and every row while disconnected have no
// tone and no meter.
func statsLevels(s store.ContainerStats) (cpuTone, memTone components.Tone, meter float64, hasMeter bool) {
	cpuTone = usageTone(cpuLevel(s))
	meter, hasMeter = memLevel(s)
	memTone = usageTone(meter, hasMeter)
	return cpuTone, memTone, meter, hasMeter
}

// statsCells returns c's CPU and MEM cells: its latest values, or noStats
// for a container that is not running, for a value not reported yet, and
// for every container while the engine is not connected.
func (v *containersView) statsCells(c container.Summary) (cpu, mem string) {
	cpu, mem = noStats, noStats
	s := shownStats(c, v.conn, v.stats)
	if s.HasCPU {
		cpu = formatCPU(s.CPUPercent)
	}
	if s.HasMem {
		mem = formatMem(s.MemUsage, s.MemLimit)
	}
	return cpu, mem
}

// shownStats returns the stats values c's cells show, given the connection
// state and the latest stats batch: c's sample from stats while c is
// running and the engine is connected, and the zero value (HasCPU and
// HasMem false) otherwise. HasCPU and HasMem in the result are exactly
// whether the CPU and MEM cells show a value rather than noStats, so the
// cells and the sort order cannot disagree.
func shownStats(c container.Summary, conn store.State, stats map[string]store.ContainerStats) store.ContainerStats {
	if c.State != container.StateRunning || conn != store.StateConnected {
		return store.ContainerStats{}
	}
	return stats[c.ID]
}

// compareByName orders containers by name, then by ID. Names are unique
// among an engine's containers, but the ID keeps the order total.
func compareByName(a, b container.Summary) int {
	return cmp.Or(cmp.Compare(store.ContainerName(a), store.ContainerName(b)), cmp.Compare(a.ID, b.ID))
}

// containerSortColumns returns the containers view's sortable columns, in
// the order `o` cycles them (see containerSortSettings and the containerCol
// constants), given the connection state and the latest stats batch the
// CPU and MEM keys read through shownStats.
//
// The CPU and MEM columns list the rows whose cell shows a value first,
// largest first, and the rows showing noStats after them in either
// direction. CPU compares the value the cell shows, rounded to one decimal as
// formatCPU rounds it, so values that look the same (0.04% and 0.0%) compare
// equal and idle containers keep their name order. MEM compares the usage in
// bytes. Rows that compare equal are in name order (compareByName).
func containerSortColumns(conn store.State, stats map[string]store.ContainerStats) sortColumns[container.Summary] {
	shown := func(c container.Summary) store.ContainerStats { return shownStats(c, conn, stats) }
	return sortColumns[container.Summary]{
		containerColName: {
			title:   "NAME",
			label:   containerSortSettings[containerColName],
			setting: containerSortSettings[containerColName],
			less: func(a, b container.Summary) int {
				return cmp.Compare(store.ContainerName(a), store.ContainerName(b))
			},
		},
		containerColCPU: {
			title:   "CPU",
			label:   containerSortSettings[containerColCPU],
			setting: containerSortSettings[containerColCPU],
			desc:    true,
			less: func(a, b container.Summary) int {
				return cmp.Compare(shownCPU(shown(a).CPUPercent), shownCPU(shown(b).CPUPercent))
			},
			has: func(c container.Summary) bool { return shown(c).HasCPU },
		},
		containerColMem: {
			title:   "MEM",
			label:   containerSortSettings[containerColMem],
			setting: containerSortSettings[containerColMem],
			desc:    true,
			less: func(a, b container.Summary) int {
				return cmp.Compare(shown(a).MemUsage, shown(b).MemUsage)
			},
			has: func(c container.Summary) bool { return shown(c).HasMem },
		},
	}
}

// shownCPU returns pct as formatCPU shows it: rounded to one decimal by the
// same formatting, so a half such as 0.25 compares as the 0.2 the cell
// shows (math.Round would make it 0.3). Cells with the same text give equal
// values; the only distinct texts with equal values are "-0.0" and "0.0",
// which both read as zero.
func shownCPU(pct float64) float64 {
	v, err := strconv.ParseFloat(cpuText(pct), 64)
	if err != nil {
		// FormatFloat's output always parses (NaN and ±Inf included); keep
		// the raw value rather than panic if that ever changes.
		return pct
	}
	return v
}

// Usage thresholds: a CPU or MEM cell whose usage level (see cpuLevel and
// memLevel) reaches usageWarnLevel is drawn in the warning color, and one
// that reaches usageBadLevel in the error color.
const (
	usageWarnLevel = 0.7
	usageBadLevel  = 0.9
)

// cpuLevel returns the share of the host's CPU capacity s's CPU cell shows:
// the value as the cell shows it (see shownCPU), over 100% times the number
// of online CPUs. It reports no level when s has no CPU value, no CPU count
// or a value that is not a number.
func cpuLevel(s store.ContainerStats) (float64, bool) {
	if !s.HasCPU || s.CPUs <= 0 {
		return 0, false
	}
	l := shownCPU(s.CPUPercent) / (100 * float64(s.CPUs))
	if math.IsNaN(l) {
		return 0, false
	}
	return l, true
}

// memLevel returns the share of its memory limit s uses, from the byte
// values rather than the rounded cell text, clamped to [0, 1]. It reports no
// level when s has no memory value or a zero limit.
func memLevel(s store.ContainerStats) (float64, bool) {
	if !s.HasMem || s.MemLimit == 0 {
		return 0, false
	}
	return min(float64(s.MemUsage)/float64(s.MemLimit), 1), true
}

// usageTone returns the tone of a stats cell at usage level l: ToneBad from
// usageBadLevel, ToneWarn from usageWarnLevel, and ToneDefault (the row's
// tone) below that or when ok is false.
func usageTone(l float64, ok bool) components.Tone {
	switch {
	case !ok:
		return components.ToneDefault
	case l >= usageBadLevel:
		return components.ToneBad
	case l >= usageWarnLevel:
		return components.ToneWarn
	default:
		return components.ToneDefault
	}
}

// formatCPU renders a CPU percentage with one decimal, as `docker stats`
// does: "100.0%".
func formatCPU(pct float64) string { return cpuText(pct) + "%" }

// cpuText is formatCPU's number, without the percent sign.
func cpuText(pct float64) string { return strconv.FormatFloat(pct, 'f', 1, 64) }

// formatMem renders memory usage and limit in binary units, as `docker
// stats` does: "512.3MiB / 2GiB".
func formatMem(usage, limit uint64) string {
	return units.BytesSize(float64(usage)) + " / " + units.BytesSize(float64(limit))
}

// containerTone colors a container row by its state: running is good,
// paused and restarting need attention, and exited, created and dead are
// dimmed. Any other state (for example removing) keeps the default color.
func containerTone(s container.ContainerState) components.Tone {
	switch s {
	case container.StateRunning:
		return components.ToneGood
	case container.StatePaused, container.StateRestarting:
		return components.ToneWarn
	case container.StateExited, container.StateCreated, container.StateDead:
		return components.ToneDim
	default:
		return components.ToneDefault
	}
}

// containerGlyph returns the glyph that begins a container's STATUS cell:
// ● for running, ◐ for paused and restarting, ○ for exited, created and
// dead, and a blank for any other state. It is derived from containerTone,
// so the glyph and the row color always agree. The glyph is part of the
// cell text, so the state stays readable on the selected row (which is not
// colored) and without color.
func containerGlyph(s container.ContainerState) string {
	return toneGlyph(containerTone(s))
}

// toneGlyph returns the glyph that begins a state cell for a row of the
// given tone: ● for good, ◐ for warn, ○ for dim and a blank otherwise.
func toneGlyph(t components.Tone) string {
	switch t {
	case components.ToneGood:
		return "●"
	case components.ToneWarn:
		return "◐"
	case components.ToneDim:
		return "○"
	default:
		return " "
	}
}

// disable disables the given binding copies. They must be copies: the
// package-level keymaps are what key presses are matched against.
func disable(bs ...*key.Binding) {
	for _, b := range bs {
		b.SetEnabled(false)
	}
}

// isActive reports whether a container is running in the broad sense the
// engine and `docker ps` use: running, paused or restarting. These are the
// containers the running-only mode lists, and the ones the engine refuses
// to remove without force.
func isActive(s container.ContainerState) bool {
	return s == container.StateRunning || s == container.StatePaused || s == container.StateRestarting
}

// displayImage shortens an image given by ID (a container whose image was
// untagged after it was created) as the docker CLI does.
func displayImage(img string) string {
	if strings.HasPrefix(img, "sha256:") {
		return store.ShortID(img)
	}
	return img
}

func displayStatus(c container.Summary) string {
	if c.Status != "" {
		return c.Status
	}
	return string(c.State)
}

// FormatPorts renders a container's ports as the PORTS column shows them:
// published ports as "8080->80/tcp" and exposed but unpublished ones as
// "5432/tcp", sorted by container port, with the duplicates the engine
// reports for each host address (IPv4 and IPv6) removed. An exposed port
// that is also published is shown only as published.
func FormatPorts(ports []container.PortSummary) string {
	type port struct {
		private, public uint16
		proto           string
	}
	published := make(map[port]bool)
	seen := make(map[port]bool)
	var list []port
	for _, p := range ports {
		proto := strings.ToLower(p.Type)
		if proto == "" {
			proto = "tcp"
		}
		k := port{private: p.PrivatePort, public: p.PublicPort, proto: proto}
		if seen[k] {
			continue
		}
		seen[k] = true
		list = append(list, k)
		if p.PublicPort != 0 {
			published[port{private: p.PrivatePort, proto: proto}] = true
		}
	}
	list = slices.DeleteFunc(list, func(p port) bool {
		return p.public == 0 && published[port{private: p.private, proto: p.proto}]
	})
	slices.SortFunc(list, func(a, b port) int {
		return cmp.Or(cmp.Compare(a.private, b.private), cmp.Compare(a.proto, b.proto), cmp.Compare(a.public, b.public))
	})
	parts := make([]string, len(list))
	for i, p := range list {
		s := strconv.Itoa(int(p.private)) + "/" + p.proto
		if p.public != 0 {
			s = strconv.Itoa(int(p.public)) + "->" + s
		}
		parts[i] = s
	}
	return strings.Join(parts, ", ")
}

// startStop stops a running container and starts a created or exited one.
// Any other state is refused without calling the engine.
func (v *containersView) startStop(c container.Summary) tea.Cmd {
	name, id := store.ContainerName(c), c.ID
	switch c.State {
	case container.StateRunning:
		return ui.Track("stopping "+name, v.st.Action("stop "+name, func(ctx context.Context, svc docker.Service) error {
			return svc.ContainerStop(ctx, id)
		}))
	case container.StateCreated, container.StateExited:
		return ui.Track("starting "+name, v.st.Action("start "+name, func(ctx context.Context, svc docker.Service) error {
			return svc.ContainerStart(ctx, id)
		}))
	case container.StatePaused:
		// A paused container cannot act on SIGTERM, so a stop would wait out
		// the whole timeout before the engine killed it. Point to p instead.
		return ui.Error(fmt.Sprintf("start/stop is unavailable for a %s container (%s); press p to unpause",
			stateName(c.State), name))
	default:
		return ui.Error(fmt.Sprintf("start/stop is unavailable for a %s container (%s)", stateName(c.State), name))
	}
}

// pause pauses a running container and unpauses a paused one, without
// confirmation since both are reversible. Any other state is refused
// without calling the engine.
func (v *containersView) pause(c container.Summary) tea.Cmd {
	name, id := store.ContainerName(c), c.ID
	switch c.State {
	case container.StateRunning:
		return ui.Track("pausing "+name, v.st.Action("pause "+name, func(ctx context.Context, svc docker.Service) error {
			return svc.ContainerPause(ctx, id)
		}))
	case container.StatePaused:
		return ui.Track("unpausing "+name, v.st.Action("unpause "+name, func(ctx context.Context, svc docker.Service) error {
			return svc.ContainerUnpause(ctx, id)
		}))
	default:
		return ui.Error(fmt.Sprintf("pause/unpause is unavailable for a %s container (%s)", stateName(c.State), name))
	}
}

func (v *containersView) restart(c container.Summary) tea.Cmd {
	name, id := store.ContainerName(c), c.ID
	return ui.Track("restarting "+name, v.st.Action("restart "+name, func(ctx context.Context, svc docker.Service) error {
		return svc.ContainerRestart(ctx, id)
	}))
}

// confirmDelete asks before removing a container. Running, paused and
// restarting containers are removed with force, which the engine requires
// for them, and the dialog says so; volumes are always kept.
func (v *containersView) confirmDelete(c container.Summary) tea.Cmd {
	name, id := store.ContainerName(c), c.ID
	force := isActive(c.State)
	var body []string
	if force {
		body = append(body, fmt.Sprintf("%s is %s and will be force-removed (killed, then removed).", name, stateName(c.State)))
	} else {
		body = append(body, fmt.Sprintf("%s (%s) will be removed.", name, stateName(c.State)))
	}
	body = append(body, "Its volumes are kept.")
	opts := docker.ContainerRemoveOptions{Force: force, RemoveVolumes: false}
	return ui.Confirm("Delete container "+name+"?", body,
		ui.Track("deleting "+name, v.st.Action("delete "+name, func(ctx context.Context, svc docker.Service) error {
			return svc.ContainerRemove(ctx, id, opts)
		})))
}

func (v *containersView) inspect(c container.Summary) tea.Cmd {
	id := c.ID
	return ui.Push(newInspectView(v.st, store.ContainerName(c), func(ctx context.Context, svc docker.Service) (json.RawMessage, error) {
		res, err := svc.ContainerInspect(ctx, id)
		return res.Raw, err
	}, withContainerState()))
}

// stateName returns a container state for display.
func stateName(s container.ContainerState) string {
	if s == "" {
		return "unknown"
	}
	return components.Clean(string(s))
}

// containerPruneTimeout bounds a container prune, which removes the
// previewed containers one by one.
const containerPruneTimeout = 5 * time.Minute

// errContainerGone reports that a container no longer exists.
var errContainerGone = errors.New("container no longer exists")

// isStopped reports whether a container is stopped: exited, created or
// dead. These are the containers a prune removes.
func isStopped(s container.ContainerState) bool {
	return s == container.StateExited || s == container.StateCreated || s == container.StateDead
}

// pruneCandidates returns the stopped containers in the view's scope,
// sorted by name: every container the view would list in "all" mode,
// whatever the `a` toggle and the filter.
func (v *containersView) pruneCandidates() []container.Summary {
	var cands []container.Summary
	for _, c := range v.snap.Containers() {
		if !isStopped(c.State) || (v.match != nil && !v.match(c)) {
			continue
		}
		cands = append(cands, c)
	}
	slices.SortFunc(cands, func(a, b container.Summary) int {
		return cmp.Or(cmp.Compare(store.ContainerName(a), store.ContainerName(b)), cmp.Compare(a.ID, b.ID))
	})
	return cands
}

// confirmPrune previews the stopped containers in the view's scope (see
// pruneCandidates) and asks before removing them.
//
// The engine's own prune decides what to remove when it runs, which could
// differ from the preview, and cannot express a drill-down's scope.
// Instead exactly the previewed containers are removed, one by one, by ID
// and without force: one started meanwhile is refused by the engine and
// reported, never killed. Their volumes are kept.
func (v *containersView) confirmPrune() tea.Cmd {
	if !v.snap.Loaded() {
		return ui.Error("prune: containers are still loading")
	}
	cands := v.pruneCandidates()
	if len(cands) == 0 {
		return ui.Success("nothing to prune: no stopped containers")
	}
	body := make([]string, 0, len(cands)+2)
	body = append(body, plural(len(cands), "stopped container", "stopped containers")+" will be removed:")
	for _, c := range cands {
		body = append(body, "  "+store.ContainerName(c)+"  "+stateName(c.State))
	}
	body = append(body, "Their volumes are kept.")
	return ui.Confirm("Prune stopped containers?", body,
		ui.Track("pruning stopped containers", v.st.ActionWith("prune stopped containers", containerPruneTimeout,
			func(ctx context.Context, svc docker.Service) (string, error) {
				return containerRemoval(svc).run(ctx, cands)
			})))
}

// containerRemoval removes containers one by one by ID, without force and
// keeping their volumes. IDs are never reused, so unlike volumes no
// identity check is needed: a container that is no longer there is
// reported as already gone, and one that started since the preview is
// refused by the engine.
func containerRemoval(svc docker.Service) removal[container.Summary] {
	opts := docker.ContainerRemoveOptions{Force: false, RemoveVolumes: false}
	return removal[container.Summary]{
		name: store.ContainerName,
		remove: func(ctx context.Context, c container.Summary) error {
			err := svc.ContainerRemove(ctx, c.ID, opts)
			if cerrdefs.IsNotFound(err) {
				return fmt.Errorf("%w: %w", errContainerGone, err)
			}
			return err
		},
		gone: errContainerGone,
		noun: [2]string{"container", "containers"},
	}
}

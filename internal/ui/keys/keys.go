package keys

import (
	"slices"
	"strconv"

	"charm.land/bubbles/v2/key"
)

// GlobalMap holds the keys handled by the root model whenever no overlay is
// open and no text input is focused.
type GlobalMap struct {
	Command key.Binding
	Help    key.Binding
	Back    key.Binding
	Quit    key.Binding
	// ForceQuit quits from anywhere, even with an overlay or a text input
	// focused. It is not shown in the footer.
	ForceQuit key.Binding
	// Detail shows or hides the detail pane beside a list view. The root
	// matches it only while the top view provides details; elsewhere the
	// key reaches the view, which ignores it. It is reserved: no view may
	// bind it. It is left out of Bindings, and so of the footer: the help
	// overlay lists it under Toggles in the views it applies to.
	Detail key.Binding
	// Mouse turns mouse reporting off and on. The root matches it after
	// the overlay and input checks, so a focused input still types it. It is
	// reserved: no view may bind it. It is listed in Bindings, after Help and Menu, so
	// the help overlay shows it under Global; the footer's global group
	// leaves it out.
	Mouse key.Binding
	// Menu opens the action menu for the current view. The root matches it
	// after the overlay and input checks, so a focused input still types it.
	// It is reserved: no view may bind it. It is listed in Bindings, between
	// Help and Mouse, so the help overlay shows it under Global; it stays out
	// of switchKeys.
	Menu key.Binding

	// Tab1 to Tab5 switch to the resource with that number, and NextTab
	// and PrevTab cycle through the resources. They are used only for
	// matching and have no help: SwitchHelp documents them all.
	Tab1    key.Binding
	Tab2    key.Binding
	Tab3    key.Binding
	Tab4    key.Binding
	Tab5    key.Binding
	NextTab key.Binding
	PrevTab key.Binding
	// SwitchHelp is display-only: it lists the resource-switching keys as a
	// single help entry. It carries their keys only because a binding
	// without keys reports itself disabled; the root matches the individual
	// bindings above, never this one.
	SwitchHelp key.Binding
}

// The resource-switching keys, shared by the bindings that match them and
// by SwitchHelp, so the help cannot drift from what is matched. They are
// reserved: no view may bind them, since the root takes them first.
var (
	tabKeys    = [...]string{"1", "2", "3", "4", "5"}
	nextTabKey = "tab"
	prevTabKey = "shift+tab"
	switchKeys = append(tabKeys[:], nextTabKey, prevTabKey)
)

// Global is the global keymap.
var Global = GlobalMap{
	Command:   key.NewBinding(key.WithKeys(":"), key.WithHelp(":", "command")),
	Help:      key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "help")),
	Back:      key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "back")),
	Quit:      key.NewBinding(key.WithKeys("q"), key.WithHelp("q", "quit")),
	ForceQuit: key.NewBinding(key.WithKeys("ctrl+c"), key.WithHelp("ctrl+c", "quit")),
	Detail:    key.NewBinding(key.WithKeys("v"), key.WithHelp("v", "details")),
	Mouse:     key.NewBinding(key.WithKeys("m"), key.WithHelp("m", "mouse")),
	Menu:      key.NewBinding(key.WithKeys("."), key.WithHelp(".", "actions")),

	Tab1:       key.NewBinding(key.WithKeys(tabKeys[0])),
	Tab2:       key.NewBinding(key.WithKeys(tabKeys[1])),
	Tab3:       key.NewBinding(key.WithKeys(tabKeys[2])),
	Tab4:       key.NewBinding(key.WithKeys(tabKeys[3])),
	Tab5:       key.NewBinding(key.WithKeys(tabKeys[4])),
	NextTab:    key.NewBinding(key.WithKeys(nextTabKey)),
	PrevTab:    key.NewBinding(key.WithKeys(prevTabKey)),
	SwitchHelp: key.NewBinding(key.WithKeys(switchKeys...), key.WithHelp("1-5/tab", "switch resource")),
}

// Bindings returns the global bindings in display order. The
// resource-switching keys appear once, as SwitchHelp. Detail is not listed:
// it applies only to list views, and the help overlay lists it there. Menu
// and Mouse are listed after Help, in that order: they apply in every view.
func (m GlobalMap) Bindings() []key.Binding {
	return []key.Binding{m.Command, m.SwitchHelp, m.Help, m.Menu, m.Mouse, m.Back, m.Quit, m.ForceQuit}
}

// TabKeys returns the keys that jump to a resource, in resource order: the
// first selects resource 0.
func (m GlobalMap) TabKeys() []key.Binding {
	return []key.Binding{m.Tab1, m.Tab2, m.Tab3, m.Tab4, m.Tab5}
}

// TableMap holds the navigation and filter keys shared by every list view.
type TableMap struct {
	Up       key.Binding
	Down     key.Binding
	Top      key.Binding
	Bottom   key.Binding
	PageUp   key.Binding
	PageDown key.Binding
	Filter   key.Binding
}

// Table is the list-navigation keymap.
var Table = TableMap{
	Up:       key.NewBinding(key.WithKeys("up", "k"), key.WithHelp("↑/k", "up")),
	Down:     key.NewBinding(key.WithKeys("down", "j"), key.WithHelp("↓/j", "down")),
	Top:      key.NewBinding(key.WithKeys("g", "home"), key.WithHelp("g", "top")),
	Bottom:   key.NewBinding(key.WithKeys("G", "end"), key.WithHelp("G", "bottom")),
	PageUp:   key.NewBinding(key.WithKeys("pgup", "ctrl+b"), key.WithHelp("pgup", "page up")),
	PageDown: key.NewBinding(key.WithKeys("pgdown", "ctrl+f"), key.WithHelp("pgdn", "page down")),
	Filter:   key.NewBinding(key.WithKeys("/"), key.WithHelp("/", "filter")),
}

// Bindings returns the table bindings in display order.
func (m TableMap) Bindings() []key.Binding {
	return []key.Binding{m.Up, m.Down, m.Top, m.Bottom, m.PageUp, m.PageDown, m.Filter}
}

// The row-marking keys, shared by the list views that support marking
// (containers, images, volumes and networks). The table does not match them:
// each marking view does, after the table has had first pick, so while the
// filter input is focused they are typed into it like any other key. They
// are listed in the help overlay of those views but never in the footer.
var (
	// Mark toggles the mark of the selected row and moves down one row. In
	// bubbletea v2 the space bar's key string is "space", not " ".
	Mark = key.NewBinding(key.WithKeys("space"), key.WithHelp("space", "mark"))
	// MarkAll marks every listed row that can be marked, or unmarks them
	// all when every one of them already is.
	MarkAll = key.NewBinding(key.WithKeys("ctrl+a"), key.WithHelp("ctrl+a", "mark all"))
)

// InputMap holds the keys that end a single-line text input (command bar,
// prompt, filter).
type InputMap struct {
	Submit key.Binding
	Cancel key.Binding
}

// Input is the text-input keymap.
var Input = InputMap{
	Submit: key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "apply")),
	Cancel: key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "cancel")),
}

// ConfirmMap holds the confirmation dialog keys. Only Yes confirms; every
// other key cancels.
type ConfirmMap struct {
	Yes key.Binding
}

// Confirm is the confirmation-dialog keymap.
var Confirm = ConfirmMap{
	Yes: key.NewBinding(key.WithKeys("y"), key.WithHelp("y", "confirm")),
}

// PagerMap holds the scrolling keys of text views (inspect, logs).
type PagerMap struct {
	Up       key.Binding
	Down     key.Binding
	Top      key.Binding
	Bottom   key.Binding
	PageUp   key.Binding
	PageDown key.Binding
	Left     key.Binding
	Right    key.Binding
}

// Pager is the text-view scrolling keymap. Vertical keys match the list
// keys, so moving around feels the same in every view.
var Pager = PagerMap{
	Up:       Table.Up,
	Down:     Table.Down,
	Top:      Table.Top,
	Bottom:   Table.Bottom,
	PageUp:   Table.PageUp,
	PageDown: Table.PageDown,
	Left:     key.NewBinding(key.WithKeys("left"), key.WithHelp("←", "scroll left")),
	Right:    key.NewBinding(key.WithKeys("right"), key.WithHelp("→", "scroll right")),
}

// Bindings returns the pager bindings in display order.
func (m PagerMap) Bindings() []key.Binding {
	return []key.Binding{m.Up, m.Down, m.Top, m.Bottom, m.PageUp, m.PageDown, m.Left, m.Right}
}

// ContainersMap holds the containers view's action keys.
type ContainersMap struct {
	StartStop key.Binding
	// Pause pauses a running container and unpauses a paused one. The
	// view relabels its help to name the action for the selected row.
	Pause     key.Binding
	Restart   key.Binding
	Delete    key.Binding
	Logs      key.Binding
	Inspect   key.Binding
	Shell     key.Binding
	ToggleAll key.Binding
	// Prune removes the stopped containers in the view's scope.
	Prune key.Binding
	// Stats switches the PORTS column for the live CPU and MEM columns.
	Stats key.Binding
	// Sort cycles the row order through name, CPU and MEM. The view
	// relabels its help to name the order the next press would choose.
	Sort key.Binding
	// Reverse flips the direction of the current sort order.
	Reverse key.Binding
}

// Containers is the containers-view keymap.
var Containers = ContainersMap{
	StartStop: key.NewBinding(key.WithKeys("s"), key.WithHelp("s", "start/stop")),
	Pause:     key.NewBinding(key.WithKeys("p"), key.WithHelp("p", "pause/unpause")),
	Restart:   key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "restart")),
	Delete:    key.NewBinding(key.WithKeys("d"), key.WithHelp("d", "delete")),
	Logs:      key.NewBinding(key.WithKeys("l"), key.WithHelp("l", "logs")),
	Inspect:   key.NewBinding(key.WithKeys("i"), key.WithHelp("i", "inspect")),
	Shell:     key.NewBinding(key.WithKeys("x"), key.WithHelp("x", "shell")),
	ToggleAll: key.NewBinding(key.WithKeys("a"), key.WithHelp("a", "all/running")),
	Prune:     key.NewBinding(key.WithKeys("P"), key.WithHelp("P", "prune stopped")),
	Stats:     key.NewBinding(key.WithKeys("t"), key.WithHelp("t", "stats")),
	Sort:      key.NewBinding(key.WithKeys("o"), key.WithHelp("o", "sort cpu")),
	Reverse:   key.NewBinding(key.WithKeys("O"), key.WithHelp("O", "reverse")),
}

// Bindings returns the containers-view bindings in display order.
func (m ContainersMap) Bindings() []key.Binding {
	return []key.Binding{m.StartStop, m.Pause, m.Restart, m.Delete, m.Logs, m.Inspect, m.Shell, m.ToggleAll, m.Prune, m.Stats, m.Sort, m.Reverse}
}

// LogsMap holds the logs view's own keys (scrolling uses Pager).
type LogsMap struct {
	// Follow jumps to the newest line and resumes auto-follow.
	Follow key.Binding
	Search key.Binding
	// Next and Prev move the current match to the next newer and the next
	// older match of the applied search.
	Next key.Binding
	Prev key.Binding
	// MatchesOnly narrows the shown lines to the matches of the applied
	// search, and back.
	MatchesOnly key.Binding
	// Wrap wraps long lines onto several rows instead of scrolling them
	// sideways.
	Wrap key.Binding
	// Timestamps shows the time the engine recorded for each line.
	Timestamps key.Binding
	// Reopen restarts a stream that has ended (for example after the
	// container was restarted).
	Reopen key.Binding
}

// Logs is the logs-view keymap.
var Logs = LogsMap{
	Follow:      key.NewBinding(key.WithKeys("G", "end"), key.WithHelp("G", "follow")),
	Search:      key.NewBinding(key.WithKeys("/"), key.WithHelp("/", "search")),
	Next:        key.NewBinding(key.WithKeys("n"), key.WithHelp("n", "next match")),
	Prev:        key.NewBinding(key.WithKeys("N"), key.WithHelp("N", "previous match")),
	MatchesOnly: key.NewBinding(key.WithKeys("f"), key.WithHelp("f", "matches only")),
	Wrap:        key.NewBinding(key.WithKeys("w"), key.WithHelp("w", "wrap")),
	Timestamps:  key.NewBinding(key.WithKeys("t"), key.WithHelp("t", "timestamps")),
	Reopen:      key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "reopen")),
}

// ImagesMap holds the images view's action keys.
type ImagesMap struct {
	Containers key.Binding
	Delete     key.Binding
	Inspect    key.Binding
	// Run opens the run form for the selected image.
	Run       key.Binding
	Pull      key.Binding
	Prune     key.Binding
	ToggleAll key.Binding
	// Sort cycles the row order through the sortable columns. The view
	// relabels its help to name the column the next press would choose.
	Sort key.Binding
	// Reverse flips the direction of the current sort order.
	Reverse key.Binding
}

// Images is the images-view keymap.
var Images = ImagesMap{
	Containers: key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "containers")),
	Delete:     key.NewBinding(key.WithKeys("d"), key.WithHelp("d", "delete")),
	Inspect:    key.NewBinding(key.WithKeys("i"), key.WithHelp("i", "inspect")),
	Run:        key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "run")),
	Pull:       key.NewBinding(key.WithKeys("p"), key.WithHelp("p", "pull")),
	Prune:      key.NewBinding(key.WithKeys("P"), key.WithHelp("P", "prune dangling")),
	ToggleAll:  key.NewBinding(key.WithKeys("a"), key.WithHelp("a", "all/tagged")),
	Sort:       key.NewBinding(key.WithKeys("o"), key.WithHelp("o", "sort size")),
	Reverse:    key.NewBinding(key.WithKeys("O"), key.WithHelp("O", "reverse")),
}

// Bindings returns the images-view bindings in display order.
func (m ImagesMap) Bindings() []key.Binding {
	return []key.Binding{m.Containers, m.Delete, m.Inspect, m.Run, m.Pull, m.Prune, m.ToggleAll, m.Sort, m.Reverse}
}

// RunFormMap holds the keys of the run form. The form keeps a text input
// focused for as long as it is on top, so the root sends it every key and
// none of these is shadowed by a global binding; that is why Next and Prev
// may use tab and shift+tab, and CycleNext space, which are reserved
// elsewhere. CycleNext and CyclePrev act only on the RESTART and REMOVE
// fields: on a text field the text input takes space, left and right.
type RunFormMap struct {
	Submit    key.Binding
	Next      key.Binding
	Prev      key.Binding
	Cancel    key.Binding
	CycleNext key.Binding
	CyclePrev key.Binding
}

// RunForm is the run-form keymap.
var RunForm = RunFormMap{
	Submit:    key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "run")),
	Next:      key.NewBinding(key.WithKeys("tab", "down"), key.WithHelp("tab/↓", "next field")),
	Prev:      key.NewBinding(key.WithKeys("shift+tab", "up"), key.WithHelp("shift+tab/↑", "previous field")),
	Cancel:    key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "cancel")),
	CycleNext: key.NewBinding(key.WithKeys("space", "right"), key.WithHelp("space/→", "next value")),
	CyclePrev: key.NewBinding(key.WithKeys("left"), key.WithHelp("←", "previous value")),
}

// Bindings returns the run-form bindings in display order.
func (m RunFormMap) Bindings() []key.Binding {
	return []key.Binding{m.Submit, m.Next, m.Prev, m.Cancel, m.CycleNext, m.CyclePrev}
}

// VolumesMap holds the volumes view's action keys.
type VolumesMap struct {
	Containers key.Binding
	Create     key.Binding
	Delete     key.Binding
	Inspect    key.Binding
	Prune      key.Binding
	// Sort cycles the row order through NAME and IN USE. The view relabels
	// its help to name the column the next press would choose.
	Sort key.Binding
	// Reverse flips the direction of the current sort order.
	Reverse key.Binding
}

// Volumes is the volumes-view keymap.
var Volumes = VolumesMap{
	Containers: key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "containers")),
	Create:     key.NewBinding(key.WithKeys("c"), key.WithHelp("c", "create")),
	Delete:     key.NewBinding(key.WithKeys("d"), key.WithHelp("d", "delete")),
	Inspect:    key.NewBinding(key.WithKeys("i"), key.WithHelp("i", "inspect")),
	Prune:      key.NewBinding(key.WithKeys("P"), key.WithHelp("P", "prune unused")),
	Sort:       key.NewBinding(key.WithKeys("o"), key.WithHelp("o", "sort in use")),
	Reverse:    key.NewBinding(key.WithKeys("O"), key.WithHelp("O", "reverse")),
}

// Bindings returns the volumes-view bindings in display order.
func (m VolumesMap) Bindings() []key.Binding {
	return []key.Binding{m.Containers, m.Create, m.Delete, m.Inspect, m.Prune, m.Sort, m.Reverse}
}

// NetworksMap holds the networks view's action keys.
type NetworksMap struct {
	// Containers opens the containers attached to the selected network.
	Containers key.Binding
	Inspect    key.Binding
	// Delete removes the selected network. Built-in networks cannot be
	// removed, and the view hides its hint on them.
	Delete key.Binding
	// Prune removes the networks no container, running or stopped, uses.
	Prune key.Binding
	// Sort cycles the row order through NAME and IN USE. The view relabels
	// its help to name the column the next press would choose.
	Sort key.Binding
	// Reverse flips the direction of the current sort order.
	Reverse key.Binding
}

// Networks is the networks-view keymap.
var Networks = NetworksMap{
	Containers: key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "containers")),
	Inspect:    key.NewBinding(key.WithKeys("i"), key.WithHelp("i", "inspect")),
	Delete:     key.NewBinding(key.WithKeys("d"), key.WithHelp("d", "delete")),
	Prune:      key.NewBinding(key.WithKeys("P"), key.WithHelp("P", "prune unused")),
	Sort:       key.NewBinding(key.WithKeys("o"), key.WithHelp("o", "sort in use")),
	Reverse:    key.NewBinding(key.WithKeys("O"), key.WithHelp("O", "reverse")),
}

// Bindings returns the networks-view bindings in display order.
func (m NetworksMap) Bindings() []key.Binding {
	return []key.Binding{m.Containers, m.Inspect, m.Delete, m.Prune, m.Sort, m.Reverse}
}

// ProjectsMap holds the projects view's action keys.
type ProjectsMap struct {
	// Containers opens the containers of the selected project.
	Containers key.Binding
	// StartStop stops the project's running service containers, or starts
	// its created and exited ones when none is running.
	StartStop key.Binding
	// Restart restarts the project's service containers that are not
	// paused.
	Restart key.Binding
	// Sort cycles the row order through PROJECT and STATE. The view
	// relabels its help to name the column the next press would choose.
	Sort key.Binding
	// Reverse flips the direction of the current sort order.
	Reverse key.Binding
}

// Projects is the projects-view keymap.
var Projects = ProjectsMap{
	Containers: key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "containers")),
	StartStop:  key.NewBinding(key.WithKeys("s"), key.WithHelp("s", "start/stop")),
	Restart:    key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "restart")),
	Sort:       key.NewBinding(key.WithKeys("o"), key.WithHelp("o", "sort state")),
	Reverse:    key.NewBinding(key.WithKeys("O"), key.WithHelp("O", "reverse")),
}

// Bindings returns the projects-view bindings in display order.
func (m ProjectsMap) Bindings() []key.Binding {
	return []key.Binding{m.Containers, m.StartStop, m.Restart, m.Sort, m.Reverse}
}

// Kind is what a binding does, as the help overlay groups it.
type Kind int

const (
	// KindAction is a binding that acts on the view or its selection. It is
	// the kind of every binding that is neither a toggle nor navigation.
	KindAction Kind = iota
	// KindToggle is a binding that switches a mode of the view.
	KindToggle
	// KindNavigation is a binding that moves the selection or scrolls.
	KindNavigation
)

// String returns the kind's name, for test failures and debugging.
func (k Kind) String() string {
	switch k {
	case KindAction:
		return "action"
	case KindToggle:
		return "toggle"
	case KindNavigation:
		return "navigation"
	default:
		return "Kind(" + strconv.Itoa(int(k)) + ")"
	}
}

// toggleBindings returns the bindings that switch a mode of a view.
func toggleBindings() []key.Binding {
	return []key.Binding{Containers.ToggleAll, Containers.Stats, Containers.Sort, Containers.Reverse, Images.ToggleAll,
		Images.Sort, Images.Reverse, Volumes.Sort, Volumes.Reverse, Networks.Sort, Networks.Reverse, Projects.Sort, Projects.Reverse,
		Logs.Follow, Logs.MatchesOnly, Logs.Wrap, Logs.Timestamps, Global.Detail}
}

// navigationBindings returns the bindings that move the selection or
// scroll. Pager's vertical keys are Table's, so only its horizontal ones are
// listed on top of ListNavigation.
func navigationBindings() []key.Binding {
	return append(ListNavigation(), Pager.Left, Pager.Right)
}

// KindOf classifies b by its key list: views relabel a binding's help (for
// example "o sort mem", or a bulk label) and disable copies of it, but never
// change its keys, so a relabeled or disabled copy classifies as the
// original does. b is a toggle or navigation binding when its key list
// equals, in order, that of one of the bindings listed for the kind;
// anything else is an action.
//
// Toggles are checked first, with one exception for the single overlap
// between the lists: Logs.Follow and Table.Bottom (and Pager.Bottom, which
// is Table.Bottom) share the keys G and end. No view reports both: the logs
// view reports Follow in place of Bottom, and the inspect view reports
// Bottom. Since the key lists cannot tell them apart, a binding whose keys
// match both a toggle and a navigation binding is a toggle only when its
// help description is the toggle's ("follow"), and navigation otherwise.
// Views do not relabel either binding; a test pins both descriptions.
func KindOf(b key.Binding) Kind {
	ks := b.Keys()
	if len(ks) == 0 {
		return KindAction
	}
	same := func(o key.Binding) bool { return slices.Equal(ks, o.Keys()) }
	nav := slices.ContainsFunc(navigationBindings(), same)
	for _, t := range toggleBindings() {
		if same(t) && (!nav || b.Help().Desc == t.Help().Desc) {
			return KindToggle
		}
	}
	if nav {
		return KindNavigation
	}
	return KindAction
}

// ListNavigation returns the navigation bindings every list view accepts, in
// help order: up, down, top, bottom, page up and page down. List views do
// not report them in KeyHelp, so the help overlay adds them for any view
// with a selectable row.
func ListNavigation() []key.Binding {
	return []key.Binding{Table.Up, Table.Down, Table.Top, Table.Bottom, Table.PageUp, Table.PageDown}
}

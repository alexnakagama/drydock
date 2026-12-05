package ui

import (
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/alexnakagama/drydock/internal/store"
	"github.com/alexnakagama/drydock/internal/ui/components"
)

// View is a full-screen view on the root model's view stack: a resource
// list, or a detail view (logs, inspect, related containers) pushed on top
// of one.
//
// Views are mutable and used through a pointer. The root model calls every
// method on the UI goroutine.
type View interface {
	// Init returns the view's initial command. It is called once, when the
	// view is pushed (or becomes the root view), after SetSize.
	Init() tea.Cmd

	// Update handles a message. Key presses (and pastes) reach only the
	// view on top of the stack, after the root has taken the keys it owns;
	// every other message (snapshots, connection changes, action results,
	// the view's own asynchronous results) reaches every view on the stack,
	// so a view must ignore messages that are not meant for it.
	Update(msg tea.Msg) tea.Cmd

	// View renders the view into exactly the size given by SetSize.
	View() string

	// SetSize sets the size of the content area the view renders into.
	SetSize(width, height int)

	// Crumbs returns the view's own breadcrumb segments. The header shows
	// "drydock" followed by the crumbs of every view on the stack, so a
	// logs view pushed on the containers view returns {"web", "logs"} and
	// the header reads "drydock > containers > web > logs". Segments are
	// cleaned before rendering.
	Crumbs() []string

	// Indicators returns short state flags shown in the header as pills
	// after the breadcrumb, most important first, for example "all" or the
	// applied filter. The indicator of an applied filter or search starts
	// with "/" (as in "/pos"), and no other does: when the header is short
	// of room, pills are dropped from the last one, but that one only once
	// it is the last pill left.
	Indicators() []string

	// KeyHelp returns the view's own key bindings, for the footer and the
	// help overlay. Global keys are added by the root.
	KeyHelp() []key.Binding

	// InputFocused reports whether a text input of the view (a filter or a
	// search) has the keyboard. While it does, every key except Ctrl+C goes
	// to the view, so `q`, `:` and `?` are typed as text.
	InputFocused() bool

	// Back handles Esc when no text input is focused. It returns true if
	// the view consumed it (for example by clearing an applied filter);
	// otherwise the root pops the view.
	Back() bool

	// Close releases the view's resources (streams, goroutines). It is
	// called exactly once, when the view leaves the stack or the program
	// quits; no other method is called afterwards.
	Close()
}

// Positioner is implemented by list views that can report where their
// selection is. The root detects it with a type assertion and shows the
// position next to the resource tabs.
type Positioner interface {
	// Position returns the 1-based index of the selected row among the
	// listed rows (0 when none is listed), the number of rows listed, the
	// number of rows before filtering, and whether a filter is applied.
	Position() (selected, listed, total int, filtered bool)
}

// Scroller is implemented by detail views that show a window of lines. The
// root detects it with a type assertion, when the view is not a Positioner,
// and shows the scroll position where a list's position is shown.
type Scroller interface {
	// ScrollPosition returns the 1-based first and last shown lines and the
	// number of lines, or ok false while no line is shown.
	ScrollPosition() (first, last, total int, ok bool)
}

// Windower is implemented by list views that can report which of their
// listed rows are shown. first is 1-based; shown is 0 while nothing is listed,
// and also when the list's area has no room for a row (first and listed are
// then still set).
// The root detects it with a type assertion, before Scroller, and uses it
// only to draw the frame's scrollbar.
type Windower interface {
	// Window returns the 1-based index of the first shown row among the
	// listed rows, how many rows are shown, and how many are listed (after
	// any filter). It returns 0, 0, 0 while nothing is listed. The root
	// draws no thumb when shown is 0 or at least listed, so a view with no
	// window to report returns 0 shown rather than shown == listed.
	Window() (first, shown, listed int)
}

// Wheeler is implemented by views that scroll with the mouse wheel. The root
// detects it with a type assertion and calls Wheel for each wheel step over
// the content area, while no overlay is open and no text input of the view
// is focused.
type Wheeler interface {
	// Wheel scrolls by wheel steps: dy steps down (up when negative) and dx
	// steps right (left when negative). A list moves its selection one row
	// per vertical step and ignores dx; a window of lines scrolls by a few
	// lines per vertical step and sideways as the left and right keys do.
	// The view never scrolls past either end.
	Wheel(dy, dx int)
}

// HeaderClicker is implemented by list views whose column titles can be
// clicked to sort. The root detects it with a type assertion and calls
// ClickHeader for a left-button press on line 0 of the content area, the
// table's title line, while no overlay is open and no text input of the view
// is focused. The press is then not passed to ClickLine, as the title line
// shows no row.
type HeaderClicker interface {
	// ClickHeader handles a press at column x of line 0 of the view's area
	// (0-based, the first cell of the area SetSize gave). It returns the
	// command the equivalent key press would (the settings save), or nil
	// when nothing changed: the press was not on a sortable title.
	ClickHeader(x int) tea.Cmd
}

// LineClicker is implemented by list views whose rows can be selected with a
// click. The root detects it with a type assertion and calls ClickLine for a
// left-button press inside the content area, while no overlay is open and no
// text input of the view is focused.
type LineClicker interface {
	// ClickLine selects the row the view draws on line y of its area
	// (0-based, the first line of the area SetSize gave), as moving to it
	// with the keyboard does, and reports whether the selection changed. A
	// line that shows no row (a column header, the empty-list message, a
	// blank line, an input) changes nothing. Marks are not touched.
	ClickLine(y int) bool
	// RowAt reports whether line y (as in ClickLine) shows a row. It
	// changes nothing, and reports false while a text input of the view is
	// focused. The root asks it before ClickLine to tell a press on a row
	// from one on the already selected row, which ClickLine reports as no
	// change.
	RowAt(y int) bool
}

// Seeker is implemented by views with a scroll range that the scrollbar can
// move through. The root detects it with a type assertion and calls Seek for
// a press or a drag on the scroll track, while no overlay is open and no
// text input of the view is focused.
type Seeker interface {
	// Seek scrolls to fraction f of the scroll range: 0 shows the first
	// line and 1 the last. A list selects the row at that point. f outside
	// [0, 1] is clamped, and NaN counts as 0.
	Seek(f float64)
}

// Marker is implemented by list views whose rows can be marked. The root
// detects it with a type assertion: it shows the mark count after the list
// position and lists the marking keys in the help overlay (never in the
// footer).
type Marker interface {
	// Marks returns how many rows of the view are marked, and how many of
	// those are not listed (hidden by a filter or a toggle).
	Marks() (marked, hidden int)
}

// Detailer is implemented by list views that can describe their selected
// row in the detail pane beside the list. The root detects it with a type
// assertion: only while the top view is a Detailer is the pane drawn (on
// terminals wide enough, see WithDetailPane) and does `v` toggle it.
//
// Detail is called on every render, so it must be cheap and must not block.
// It builds the pane from state the view already holds; the root never asks
// the view to fetch anything for it.
type Detailer interface {
	// Detail returns the pane title (the selected row's name) and its
	// sections, or ok false when no row is selected. Text may come from the
	// engine: the root and components.RenderDetail clean it before drawing.
	Detail() (title string, secs []components.DetailSection, ok bool)
}

// Activatable is implemented by views that need to know whether they are on
// screen, that is, the top of the view stack. The root detects it with a type
// assertion and calls SetActive on the UI goroutine:
//
//   - SetActive(true) when the view becomes the top: after its Init when it
//     starts as the root, is pushed, or replaces the stack, and when the view
//     above it is popped.
//   - SetActive(false) just before another view is pushed on top of it.
//
// Overlays (help, confirmation, prompt, command bar) do not change activity:
// the view stays on screen behind them. A view leaving the stack only gets
// Close, which implies inactive; SetActive is never called after Close.
//
// The returned command is tagged like the view's other commands.
type Activatable interface {
	SetActive(active bool) tea.Cmd
}

// Resource is a root view the command bar can switch to.
type Resource struct {
	// Name is the command, for example "containers".
	Name string
	// Aliases are the short forms, for example "co".
	Aliases []string
	// New creates the view, seeded with the latest snapshot (which is the
	// zero Snapshot until the store's first load arrives).
	New func(snap store.Snapshot) View
	// Count returns how many of the resource the engine has, for the tab
	// strip. It is called on every render, so it must be cheap and must not
	// block. Nil leaves the count out.
	Count func(snap store.Snapshot) int
}

// Messages views use to drive the root model. They are produced by the
// exported command constructors below, so views never touch the root model
// directly.
//
// The root tags these messages with the view whose command produced them
// (origin), so that a request that arrives after its view left the top of
// the stack is dropped instead of acting on another view. Commands nested in
// tea.Sequence are not tagged and are always accepted; views should use
// tea.Batch.
type (
	pushMsg struct {
		view   View
		origin uint64
	}
	popMsg        struct{ origin uint64 }
	replaceTopMsg struct {
		view   View
		origin uint64
	}
	confirmMsg struct {
		title  string
		body   []string
		onYes  tea.Cmd
		origin uint64
	}
	promptMsg struct {
		title, placeholder string
		onSubmit           func(string) tea.Cmd
		origin             uint64
	}
	statusMsg struct {
		kind statusKind
		text string
	}
	foregroundMsg struct {
		cmd     tea.Cmd
		dropped string
		origin  uint64
	}
	trackStartMsg struct {
		text     string
		cmd      tea.Cmd
		progress <-chan string // optional; see TrackProgress
	}
	trackProgressMsg struct {
		id       uint64
		text     string
		progress <-chan string
	}
	trackDoneMsg struct {
		id  uint64
		msg tea.Msg
	}
)

// tagCmd wraps cmd so that the requests it produces carry origin (see
// above). A zero origin leaves cmd unchanged.
func tagCmd(origin uint64, cmd tea.Cmd) tea.Cmd {
	if cmd == nil || origin == 0 {
		return cmd
	}
	return func() tea.Msg { return tagMsg(origin, cmd()) }
}

func tagMsg(origin uint64, msg tea.Msg) tea.Msg {
	switch msg := msg.(type) {
	case tea.BatchMsg:
		out := make(tea.BatchMsg, len(msg))
		for i, c := range msg {
			out[i] = tagCmd(origin, c)
		}
		return out
	case pushMsg:
		if msg.origin == 0 {
			msg.origin = origin
		}
		return msg
	case popMsg:
		if msg.origin == 0 {
			msg.origin = origin
		}
		return msg
	case replaceTopMsg:
		if msg.origin == 0 {
			msg.origin = origin
		}
		return msg
	case confirmMsg:
		if msg.origin == 0 {
			msg.origin = origin
		}
		return msg
	case promptMsg:
		if msg.origin == 0 {
			msg.origin = origin
		}
		return msg
	case foregroundMsg:
		if msg.origin == 0 {
			msg.origin = origin
		}
		return msg
	case trackStartMsg:
		msg.cmd = tagCmd(origin, msg.cmd)
		return msg
	}
	return msg
}

// Push returns a command that pushes v onto the view stack. If the view
// that issued it is no longer the top view when it arrives, v is closed
// instead.
func Push(v View) tea.Cmd {
	return func() tea.Msg { return pushMsg{view: v} }
}

// Pop returns a command that removes the top view and closes it. It does
// nothing if the view that issued it is no longer the top view, if an
// overlay is open, or if the top view is the root view.
func Pop() tea.Cmd {
	return func() tea.Msg { return popMsg{} }
}

// ReplaceTop returns a command that swaps the top view for v in one step:
// the top view is closed and v takes its place, without the view underneath
// being activated in between. If the view that issued it is no longer the
// top view, if an overlay is open, or if the top view is the root view, v is
// closed instead.
func ReplaceTop(v View) tea.Cmd {
	return func() tea.Msg { return replaceTopMsg{view: v} }
}

// Confirm returns a command that opens a confirmation dialog for a
// destructive action, labelled "⚠ confirm" on its top edge with its keys
// (y confirm, esc cancel) on the bottom edge. title is the question naming
// the action, shown in bold as the first content line (wrapped to at most
// two lines), and body lists what it affects, one entry per line. An entry
// that lists an affected item is indented by two spaces ("  old  exited")
// and is drawn in the normal text color; every other entry is a note and is
// drawn muted (see components.Confirm.View). onYes runs only if the user
// presses `y`; any other key cancels, Esc included. The request is dropped
// if another overlay is open or the view that issued it is no longer the
// top view.
func Confirm(title string, body []string, onYes tea.Cmd) tea.Cmd {
	return func() tea.Msg { return confirmMsg{title: title, body: body, onYes: onYes} }
}

// Prompt returns a command that opens a single-line text prompt. On Enter,
// onSubmit is called with the trimmed text (possibly empty) and its command
// runs; Esc cancels without calling it. The request is dropped if another
// overlay is open or the view that issued it is no longer the top view.
func Prompt(title, placeholder string, onSubmit func(string) tea.Cmd) tea.Cmd {
	return func() tea.Msg { return promptMsg{title: title, placeholder: placeholder, onSubmit: onSubmit} }
}

// Foreground returns a command that runs cmd only if, when the request
// arrives, the view that issued it is still the top view and no overlay is
// open. It is meant for commands that take over the screen, such as
// tea.ExecProcess, and that were decided asynchronously: if the user has
// moved on meanwhile (opened another view or a dialog), cmd is not run and
// the status area shows dropped as an error instead.
func Foreground(cmd tea.Cmd, dropped string) tea.Cmd {
	return func() tea.Msg { return foregroundMsg{cmd: cmd, dropped: dropped} }
}

// Track returns a command that runs cmd while the status area shows an
// in-progress indicator labelled text. The indicator is removed when cmd
// returns, and cmd's message is then delivered as usual. cmd should be a
// single blocking command: if it returns a batch, the indicator is removed
// as soon as the batch is returned, before the batched commands run.
func Track(text string, cmd tea.Cmd) tea.Cmd {
	return func() tea.Msg { return trackStartMsg{text: text, cmd: cmd} }
}

// TrackProgress is like Track, but the indicator's text is replaced by each
// value received from progress, so a long action (a pull) can report how
// far it has got. The producer must close progress no later than when cmd
// returns; until then the root keeps one receive pending on it. Values are
// display text and are cleaned before rendering. The producer should never
// block on a send: use a buffered channel and drop or replace values the
// UI has not consumed yet (see SendLatest).
func TrackProgress(text string, progress <-chan string, cmd tea.Cmd) tea.Cmd {
	return func() tea.Msg { return trackStartMsg{text: text, cmd: cmd, progress: progress} }
}

// SendLatest sends v on ch, a channel with a buffer of one that only ch's
// producer sends on, without blocking: if the buffer holds a value the
// consumer has not received yet, that value is replaced by v.
func SendLatest[T any](ch chan T, v T) {
	select {
	case ch <- v:
		return
	default:
	}
	select {
	case <-ch: // drop the stale value
	default:
	}
	select {
	case ch <- v:
	default: // only reachable with several producers; drop v
	}
}

// Success returns a command that shows a transient success message.
func Success(text string) tea.Cmd {
	return func() tea.Msg { return statusMsg{kind: statusSuccess, text: text} }
}

// Info returns a command that shows a transient informational note, drawn
// muted and without a success or error glyph.
func Info(text string) tea.Cmd {
	return func() tea.Msg { return statusMsg{kind: statusInfo, text: text} }
}

// Error returns a command that shows an error message.
func Error(text string) tea.Cmd {
	return func() tea.Msg { return statusMsg{kind: statusError, text: text} }
}

package ui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/alexnakagama/drydock/internal/ui/components"
)

// The status messages `m` shows, naming the new state. Turning the mouse
// off says what it is for: the terminal selects text on a plain drag again.
const (
	mouseOnText  = "mouse on"
	mouseOffText = "mouse off: drag selects text"
)

// toggleMouse turns mouse reporting on or off (View asks the terminal for
// it), ends any drag, runs the onMouse callback and says so in the status
// area.
func (m *Model) toggleMouse() tea.Cmd {
	m.mouse = !m.mouse
	m.endDrag()
	var save tea.Cmd
	if m.onMouse != nil {
		save = m.onMouse(m.mouse)
	}
	text := mouseOffText
	if m.mouse {
		text = mouseOnText
	}
	return tea.Batch(save, m.setStatus(statusInfo, text))
}

// handleMouse routes a mouse message by where it lands on the screen (see
// screen), so it acts as the key or the keys it stands for:
//
//   - While the mouse is off, nothing: the message was queued before `m`
//     turned it off.
//   - A release ends a drag. Motion with the left button held continues
//     one; any other motion ends it.
//   - A left press on a footer hint presses that hint's key (see
//     clickFooter), whatever has the keyboard. This is the only region that
//     responds while an overlay is open or the top view has an input
//     focused.
//   - While the action menu is open, it takes the mouse (see clickMenu and
//     wheelMenu): a left press on an entry runs it, the footer's hints keep
//     working, and any other press closes it.
//   - A right press on a row of a LineClicker top view selects the row and
//     opens the action menu, as `.` does.
//   - A wheel step over the content area scrolls a Wheeler top view.
//   - A left press on a tab switches to its resource, as its number key
//     does; on the scroll track, while a thumb is drawn, it seeks a Seeker
//     top view and starts a drag; on the first line of the content area it
//     sorts a HeaderClicker top view by the column title under it; on any
//     other line of the content area it selects the line of a LineClicker
//     top view.
//
// Every other button, and every press or wheel step anywhere else (the
// header, the frame's edges, the detail pane), does nothing. No mouse
// message reaches the views as a message.
func (m *Model) handleMouse(msg tea.MouseMsg) tea.Cmd {
	if !m.mouse {
		m.endDrag()
		return nil
	}
	ev := msg.Mouse()
	switch msg.(type) {
	case tea.MouseReleaseMsg:
		m.endDrag()
	case tea.MouseMotionMsg:
		m.dragTo(ev)
	case tea.MouseWheelMsg:
		m.wheel(ev)
	case tea.MouseClickMsg:
		return m.click(ev)
	}
	return nil
}

// mouseBlocked reports whether the mouse may act only on footer hints: an
// overlay is open or the top view has an input focused, so the keyboard
// would reach only that overlay or input.
func (m *Model) mouseBlocked() bool {
	return m.blank() || m.overlay != overlayNone || m.top().InputFocused()
}

// wheel scrolls a Wheeler top view by one wheel step over the content area.
func (m *Model) wheel(ev tea.Mouse) {
	if m.overlay == overlayMenu {
		m.wheelMenu(ev)
		return
	}
	if m.mouseBlocked() || !m.screen().content.contains(ev.X, ev.Y) {
		return
	}
	w, ok := m.top().(Wheeler)
	if !ok {
		return
	}
	switch ev.Button {
	case tea.MouseWheelUp:
		w.Wheel(-1, 0)
	case tea.MouseWheelDown:
		w.Wheel(1, 0)
	case tea.MouseWheelLeft:
		w.Wheel(0, -1)
	case tea.MouseWheelRight:
		w.Wheel(0, 1)
	}
}

// click handles a button press. Any press ends a drag still in progress,
// whose release the terminal never delivered (it ended outside the window).
func (m *Model) click(ev tea.Mouse) tea.Cmd {
	m.endDrag()
	if m.blank() {
		return nil
	}
	if m.overlay == overlayMenu {
		return m.clickMenu(ev)
	}
	if ev.Button == tea.MouseRight {
		return m.rightClick(ev)
	}
	if ev.Button != tea.MouseLeft {
		return nil
	}
	s := m.screen()
	if s.footer >= 0 && ev.Y == s.footer {
		return m.clickFooter(ev.X)
	}
	if m.mouseBlocked() {
		return nil
	}
	switch {
	case s.tabs >= 0 && ev.Y == s.tabs:
		for _, h := range m.tabHits() {
			if ev.X >= h.x0 && ev.X < h.x1 {
				return m.switchTab(h.idx)
			}
		}
	case s.track.contains(ev.X, ev.Y):
		m.startDrag(s.track, ev.Y)
	case s.content.contains(ev.X, ev.Y):
		if h, ok := m.top().(HeaderClicker); ok && ev.Y == s.content.y {
			// The table's title line selects no row, so ClickLine is not
			// asked.
			return tagCmd(m.topID(), h.ClickHeader(ev.X-s.content.x))
		}
		if c, ok := m.top().(LineClicker); ok {
			c.ClickLine(ev.Y - s.content.y)
		}
	}
	return nil
}

// rightClick opens the action menu for the row drawn under the pointer, as
// a left click on it followed by `.` would. It does nothing while an overlay
// is open or an input is focused, outside the content area, or on a line
// that shows no row. The root asks RowAt first because ClickLine reports
// only whether the selection changed, which it does not on the row that is
// already selected.
func (m *Model) rightClick(ev tea.Mouse) tea.Cmd {
	if m.mouseBlocked() {
		return nil
	}
	s := m.screen()
	if !s.content.contains(ev.X, ev.Y) {
		return nil
	}
	c, ok := m.top().(LineClicker)
	if !ok || !c.RowAt(ev.Y-s.content.y) {
		return nil
	}
	c.ClickLine(ev.Y - s.content.y)
	return m.openMenu()
}

// clickMenu handles a button press while the action menu is open, before
// mouseBlocked, which the open menu always trips:
//
//   - A left press on a footer hint presses its key, as clickFooter does.
//   - A left press on an entry's line runs that entry.
//   - A press on the menu's border, or on an entry-less line inside it, does
//     nothing.
//   - Every other press closes the menu without acting on what is under it:
//     a right or middle press anywhere, a left press outside the menu, and
//     a left press on the footer where no hint is drawn.
func (m *Model) clickMenu(ev tea.Mouse) tea.Cmd {
	m.syncMenu()
	if m.overlay != overlayMenu {
		return nil
	}
	s := m.screen()
	if ev.Button == tea.MouseLeft && s.footer >= 0 && ev.Y == s.footer {
		if cmd, hit := m.footerHit(ev.X); hit {
			return cmd
		}
	}
	if ev.Button == tea.MouseLeft {
		if r := m.menuRect(); r.contains(ev.X, ev.Y) {
			if i, ok := m.menuEntryAt(ev.X, ev.Y); ok {
				return m.runMenuEntry(m.menuEntries()[i])
			}
			return nil
		}
	}
	m.closeMenu()
	return nil
}

// menuEntryAt returns the index of the entry drawn at screen cell (x, y), if
// there is one: the side borders are not part of an entry. The menu's first line is its top edge, so the entries start
// one line below it, at menuFirst, and at most MenuRows of them are drawn.
// A body too short for the whole menu clips its bottom, so a line is an
// entry only while the menu's rectangle still holds it.
func (m *Model) menuEntryAt(x, y int) (int, bool) {
	r := m.menuRect()
	line := y - (r.y + 1)
	i := m.menuFirst + line
	if line < 0 || y >= r.y+r.h || x <= r.x || x >= r.x+r.w-1 || line >= components.MenuRows(m.bodyHeight()) || i >= len(m.menuEntries()) {
		return 0, false
	}
	return i, true
}

// wheelMenu moves the open menu's cursor by one entry per wheel step over
// the menu, without wrapping. A step anywhere else does nothing.
func (m *Model) wheelMenu(ev tea.Mouse) {
	m.syncMenu()
	if m.overlay != overlayMenu || !m.menuRect().contains(ev.X, ev.Y) {
		return
	}
	entries := m.menuEntries()
	switch ev.Button {
	case tea.MouseWheelUp:
		if m.menuCursor > 0 {
			m.moveMenu(entries, m.menuCursor-1)
		}
	case tea.MouseWheelDown:
		if m.menuCursor < len(entries)-1 {
			m.moveMenu(entries, m.menuCursor+1)
		}
	}
}

// clickFooter presses the key of the footer hint drawn at column x, routed
// exactly as that key from the keyboard (handleKey), so an open overlay or
// a focused input gets it first and a destructive action still confirms.
// The space between hints, the status and the command bar's input have no
// hint, and do nothing.
func (m *Model) clickFooter(x int) tea.Cmd {
	cmd, _ := m.footerHit(x)
	return cmd
}

// footerHit presses the key of the footer hint drawn at column x, and
// reports whether a hint is drawn there.
func (m *Model) footerHit(x int) (tea.Cmd, bool) {
	_, hits := m.footerLayout()
	for _, h := range hits {
		if x < h.x0 || x >= h.x1 {
			continue
		}
		k := keyPress(h.key)
		if k.Code == 0 {
			return nil, true // a key keyPress cannot build (see TestKeyPressCoversEveryBinding)
		}
		return m.handleKey(k), true
	}
	return nil, false
}

// startDrag seeks a Seeker top view to line y of the scroll track and
// starts a drag on it, while a thumb is drawn. With no thumb (every line
// shown) the press does nothing.
func (m *Model) startDrag(track rect, y int) {
	sk, ok := m.top().(Seeker)
	if !ok {
		return
	}
	if _, ok := m.scrollWindow(); !ok {
		return
	}
	m.dragging, m.dragOf = true, m.topID()
	seekTrack(sk, track, y)
}

// dragTo continues a drag to the pointer's line, clamped to the track. The
// drag ends when the left button is no longer held, and also when the view
// it started on is no longer on top, an overlay opened or an input took the
// keyboard, or the track is gone (the terminal shrank below the frame).
// While every line is shown, and so no thumb is drawn, the view is left as
// it is, as a press on the track would leave it.
func (m *Model) dragTo(ev tea.Mouse) {
	if !m.dragging {
		return
	}
	if ev.Button != tea.MouseLeft || m.mouseBlocked() || m.topID() != m.dragOf {
		m.endDrag()
		return
	}
	s := m.screen()
	sk, ok := m.top().(Seeker)
	if !ok || s.track.empty() {
		m.endDrag()
		return
	}
	if _, ok := m.scrollWindow(); ok {
		seekTrack(sk, s.track, ev.Y)
	}
}

// endDrag ends any drag in progress.
func (m *Model) endDrag() { m.dragging, m.dragOf = false, 0 }

// seekTrack seeks sk to the point of its range that line y stands for on
// track: line n of h (0-based, clamped into the track) is n/(h-1) of the
// range, so the track's first line shows the first line and its last line
// the last. A one-line track always seeks to the start.
func seekTrack(sk Seeker, track rect, y int) {
	h := track.h
	if h <= 0 {
		return
	}
	n := min(max(y-track.y, 0), h-1)
	f := 0.0
	if h > 1 {
		f = float64(n) / float64(h-1)
	}
	sk.Seek(f)
}

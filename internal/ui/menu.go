package ui

import (
	"slices"
	"strconv"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/alexnakagama/drydock/internal/ui/components"
	"github.com/alexnakagama/drydock/internal/ui/keys"
)

// noActionsStatus is the note shown when the menu key is pressed over a view
// with nothing to list.
const noActionsStatus = "no actions here"

// menuEntry is one line of the action menu, derived from the top view's
// KeyHelp. key is the key press that runs it: the first key of the binding,
// the one its keycap shows.
type menuEntry struct{ key, keycap, desc string }

// menuEntries returns the entries of the action menu for the top view: its
// enabled action and toggle bindings that have help text, in KeyHelp order.
// It is recomputed whenever it is used, never cached, so the menu always
// offers what the view does now.
func (m *Model) menuEntries() []menuEntry {
	var entries []menuEntry
	for _, b := range m.top().KeyHelp() {
		h := b.Help()
		k := bindingKey(b)
		if !b.Enabled() || h.Key == "" || k == "" {
			continue
		}
		if kind := keys.KindOf(b); kind != keys.KindAction && kind != keys.KindToggle {
			continue
		}
		entries = append(entries, menuEntry{key: k, keycap: h.Key, desc: h.Desc})
	}
	return entries
}

// menuTitle returns the text on the menu's top edge: the selected row's name
// for a Detailer, followed by ` · N marked` while N listed rows are marked;
// `N marked` alone when no row is selected; otherwise the top view's name,
// as the help overlay names it. The result is cleaned and shortened later,
// by the component.
func (m *Model) menuTitle() string {
	top := m.top()
	title := ""
	if d, ok := top.(Detailer); ok {
		if t, _, ok := d.Detail(); ok {
			title = t
		}
	}
	marked := 0
	if mk, ok := top.(Marker); ok {
		n, hidden := mk.Marks()
		marked = n - hidden
	}
	switch {
	case marked > 0 && title != "":
		return title + " · " + strconv.Itoa(marked) + " marked"
	case marked > 0:
		return strconv.Itoa(marked) + " marked"
	case title != "":
		return title
	}
	if crumbs := top.Crumbs(); len(crumbs) > 0 {
		return capitalize(components.Truncate(components.Clean(crumbs[len(crumbs)-1]), 30))
	}
	return "View"
}

// menuComponentEntries converts entries for components.MenuView.
func menuComponentEntries(entries []menuEntry) []components.MenuEntry {
	out := make([]components.MenuEntry, len(entries))
	for i, e := range entries {
		out[i] = components.MenuEntry{Key: e.key, Keycap: e.keycap, Desc: e.desc}
	}
	return out
}

// openMenu opens the action menu on the top view with the cursor on its first
// entry, or says there is nothing to list.
func (m *Model) openMenu() tea.Cmd {
	entries := m.menuEntries()
	if len(entries) == 0 {
		return m.setStatus(statusInfo, noActionsStatus)
	}
	m.overlay = overlayMenu
	m.menuOf = m.topID()
	m.menuCursor, m.menuKey = 0, entries[0].key
	m.menuFirst = components.MenuWindow(len(entries), 0, 0, components.MenuRows(m.bodyHeight()))
	return nil
}

// closeMenu closes the menu and forgets its state.
func (m *Model) closeMenu() {
	m.overlay = overlayNone
	m.menuOf, m.menuCursor, m.menuKey, m.menuFirst = 0, 0, "", 0
}

// syncMenu brings the open menu up to date with its view. It closes the menu
// when the top view is no longer the one it was opened on. Otherwise it puts
// the cursor back on its entry's key if that key is still listed, clamps the
// cursor into range if not, and scrolls the window to keep the cursor in
// view. It does nothing while the menu is closed. All of the menu's state
// changes here and in the menu's handlers, never in View, so drawing and
// hit-testing read what the last frame drew.
func (m *Model) syncMenu() {
	if m.overlay != overlayMenu {
		return
	}
	if len(m.stack) == 0 || m.topID() != m.menuOf {
		m.closeMenu()
		return
	}
	entries := m.menuEntries()
	if len(entries) == 0 {
		m.menuCursor, m.menuKey, m.menuFirst = 0, "", 0
		return
	}
	if i := slices.IndexFunc(entries, func(e menuEntry) bool { return e.key == m.menuKey }); i >= 0 {
		m.menuCursor = i
	} else {
		m.menuCursor = min(max(m.menuCursor, 0), len(entries)-1)
		m.menuKey = entries[m.menuCursor].key
	}
	m.menuFirst = components.MenuWindow(len(entries), m.menuCursor, m.menuFirst, components.MenuRows(m.bodyHeight()))
}

// moveMenu puts the cursor on entry i of entries and scrolls to it.
func (m *Model) moveMenu(entries []menuEntry, i int) {
	m.menuCursor, m.menuKey = i, entries[i].key
	m.menuFirst = components.MenuWindow(len(entries), i, m.menuFirst, components.MenuRows(m.bodyHeight()))
}

// handleMenuKey routes a key press while the menu is open: the cursor keys
// (which wrap), Enter to run the cursor's entry, Esc or the menu key to close,
// and an entry's own key to run that entry. Any other key does nothing, so a
// stray press never reaches the view behind the menu. Ctrl+C was handled by
// handleKey.
func (m *Model) handleMenuKey(msg tea.KeyPressMsg) tea.Cmd {
	m.syncMenu()
	if m.overlay != overlayMenu {
		return nil
	}
	entries := m.menuEntries()
	n := len(entries)
	switch {
	case key.Matches(msg, keys.Table.Down):
		if n > 0 {
			m.moveMenu(entries, (m.menuCursor+1)%n)
		}
	case key.Matches(msg, keys.Table.Up):
		if n > 0 {
			m.moveMenu(entries, (m.menuCursor-1+n)%n)
		}
	case key.Matches(msg, keys.Table.Top):
		if n > 0 {
			m.moveMenu(entries, 0)
		}
	case key.Matches(msg, keys.Table.Bottom):
		if n > 0 {
			m.moveMenu(entries, n-1)
		}
	case key.Matches(msg, keys.Input.Submit):
		if n > 0 {
			return m.runMenuEntry(entries[m.menuCursor])
		}
	case key.Matches(msg, keys.Global.Back, keys.Global.Menu):
		m.closeMenu()
	default:
		// An entry runs by its first key only, compared as a string, so an
		// entry whose binding carries other keys (follow also has `end`)
		// is never run by one of them.
		if i := slices.IndexFunc(entries, func(e menuEntry) bool { return e.key == msg.String() }); i >= 0 {
			return m.runMenuEntry(entries[i])
		}
	}
	return nil
}

// runMenuEntry closes the menu and presses the entry's key, through the
// normal path, so the action sees exactly what a direct key press would.
func (m *Model) runMenuEntry(e menuEntry) tea.Cmd {
	m.closeMenu()
	k := keyPress(e.key)
	if k.Code == 0 {
		return nil // a key keyPress cannot build; the keypress tests cover every keymap
	}
	return m.handleKey(k)
}

// menuView renders the menu from the stored cursor and window, reading them
// without changing anything. The menu is as wide as the screen allows and as
// tall as the body leaves room for.
func (m *Model) menuView() string {
	return components.MenuView(m.menuTitle(), menuComponentEntries(m.menuEntries()),
		m.menuCursor, m.menuFirst, m.width, components.MenuRows(m.bodyHeight()))
}

// menuRect returns where the open menu is drawn, in screen cells, clipped to
// the body. It is empty while the menu is closed. An entry i is on line
// menuRect().y + 1 + i - menuFirst. It uses the same MenuView call and
// placeOffset as render, so hit-testing matches what is drawn.
func (m *Model) menuRect() rect {
	if m.overlay != overlayMenu || m.blank() {
		return rect{}
	}
	body := m.screen().bodyRect
	if body.empty() {
		return rect{}
	}
	dialog := m.menuView()
	dw, dh := lipgloss.Width(dialog), lipgloss.Height(dialog)
	x, y := placeOffset(body.w, body.h, dw, dh)
	return rect{body.x + x, body.y + y, min(dw, body.w-x), min(dh, body.h-y)}
}

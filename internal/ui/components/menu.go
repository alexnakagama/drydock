package components

import (
	"strings"

	"charm.land/bubbles/v2/key"
	"github.com/charmbracelet/x/ansi"

	"github.com/alexnakagama/drydock/internal/ui/keys"
)

// MenuEntry is one line of the action menu. Key is the key press that runs
// the entry; the menu only carries it for the caller. Keycap is the key as
// shown, and Desc the action's description. Keycap and Desc are untrusted
// and are cleaned before rendering.
type MenuEntry struct{ Key, Keycap, Desc string }

const (
	// menuGutter is the width of the gutter left of a description: the
	// selected-row marker, or a space.
	menuGutter = 1
	// menuGap is the least space between a description and its keycap.
	menuGap = 2
	// menuEmpty is the line shown when no entry applies.
	menuEmpty = "no actions"
	// menuEdgeKeys is the width the bottom edge reserves around its keys
	// (corners, dashes and spaces; see edgeKeys).
	menuEdgeKeys = 6
)

// MenuKeys returns the keys the menu's bottom edge, and the footer while
// the menu is open, show: Enter relabelled `run` and Esc relabelled
// `close`. They are copies, so the shared bindings keep their labels.
func MenuKeys() (run, closeKey key.Binding) {
	run, closeKey = keys.Input.Submit, keys.Input.Cancel
	run.SetHelp("enter", "run")
	closeKey.SetHelp("esc", "close")
	return run, closeKey
}

// MenuRows returns how many entry lines a menu gets inside maxH lines: the
// lines between its two edges, but at least 1. A body of 2 lines still shows
// the cursor's entry and leaves the compositor to clip the bottom edge. A
// body of 1 line can only show the top edge: no terminal that short has
// room for a menu.
func MenuRows(maxH int) int { return max(maxH-2, 1) }

// MenuWindow returns the index of the first entry to show, in a window of
// rows entries (at least 1) over n entries, so that cursor is visible. It
// scrolls minimally from first: first is kept whenever the cursor is already
// inside the window, and is clamped into range otherwise.
func MenuWindow(n, cursor, first, rows int) int {
	rows = max(rows, 1)
	cursor = min(max(cursor, 0), max(n-1, 0))
	first = min(max(first, 0), max(n-rows, 0))
	switch {
	case cursor < first:
		first = cursor
	case cursor >= first+rows:
		first = cursor - rows + 1
	}
	return first
}

// MenuView renders the action menu as a dialog at most maxW cells wide and
// rows+2 lines tall (fewer when entries fit), drawn in the accent color like
// the other dialogs: title on the top edge, shortened with an ellipsis, one
// line per entry with its description at the left and its keycap in a column
// shared by every entry, and the keys (enter to run, esc to close) as keycaps
// on the bottom edge.
//
// rows entries are shown, starting at first, moved the least needed to keep
// cursor visible (see MenuWindow). The entry at cursor is drawn with the
// selection bar and the selected-row marker. The width fits the widest
// entry, of all of them, not only the ones in view, and the bottom-edge
// keys, at most 60 cells and maxW. A description is shortened before a
// keycap is cut. No entries draw one muted `no actions` line.
func MenuView(title string, entries []MenuEntry, cursor, first, maxW, rows int) string {
	descs := make([]string, len(entries))
	caps := make([]string, len(entries))
	descW, capW := ansi.StringWidth(menuEmpty), 0
	if len(entries) > 0 {
		descW = 0
	}
	for i, e := range entries {
		descs[i] = Clean(e.Desc)
		caps[i] = Styles.FooterKey.Render(Clean(e.Keycap))
		descW = max(descW, ansi.StringWidth(descs[i]))
		capW = max(capW, ansi.StringWidth(caps[i]))
	}

	run, closeKey := MenuKeys()
	keysW := ansi.StringWidth(edgeKeys(1<<16, run, closeKey)) + menuEdgeKeys
	entryW := menuGutter + descW
	if capW > 0 {
		entryW += menuGap + capW
	}
	w := max(min(max(entryW+dialogChrome, keysW), maxDialogWidth, maxW), 1)
	inner := w - dialogChrome

	var lines []string
	if len(entries) == 0 {
		lines = []string{Fit(strings.Repeat(" ", menuGutter)+Styles.DialogNote.Render(menuEmpty), inner)}
	} else {
		first = MenuWindow(len(entries), cursor, first, rows)
		cursor = min(max(cursor, 0), len(entries)-1)
		last := min(first+max(rows, 1), len(entries))
		// The description gets what the gutter, the gap and the keycap
		// column leave, so a long one is cut before a keycap is.
		room := max(inner-menuGutter-menuGap-capW, 0)
		for i := first; i < last; i++ {
			lines = append(lines, menuLine(descs[i], caps[i], room, inner, capW, i == cursor))
		}
	}

	border := Styles.DialogBorder
	return dialogBox(w, lines,
		EdgeLine(w, "╭", "╮", Clean(title), "", false, border, Styles.FrameTitle),
		EdgeLine(w, "╰", "╯", "", edgeKeys(w, run, closeKey), true, border, border),
		border)
}

// menuLine draws one entry inner cells wide: the gutter, the description
// fitted to room, the gap and the keycap in the column that starts capW
// cells before the end. The selected line carries the marker and the
// selection bar; its keycap keeps its own background, drawn between two
// spans of the bar.
func menuLine(desc, keycap string, room, inner, capW int, selected bool) string {
	gap := strings.Repeat(" ", menuGap)
	tail := strings.Repeat(" ", max(capW-ansi.StringWidth(keycap), 0))
	if selected {
		return Styles.SelectionMarker.Render(selectionMarker) +
			Styles.TableSelected.Render(Fit(desc, room)+gap) + keycap +
			Styles.TableSelected.Render(tail)
	}
	return strings.Repeat(" ", menuGutter) + Fit(desc, room) + gap + keycap + tail
}

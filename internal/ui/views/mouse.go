package views

import (
	"slices"

	"github.com/alexnakagama/drydock/internal/ui/components"
)

// The list views implement ui.Wheeler, ui.LineClicker, ui.HeaderClicker and
// ui.Seeker through these helpers, so all five apply the same rule: while the filter input is
// focused the mouse changes nothing, as the keyboard only edits the filter
// then. The views refuse on their own, whatever the caller checks.

// wheelTable moves t's selection by dy rows (ui.Wheeler). A list has no
// sideways scroll, so the views drop horizontal steps before calling it.
func wheelTable(t *components.Table, dy int) {
	if t.InputFocused() {
		return
	}
	t.Wheel(dy)
}

// clickTableLine selects the row t draws on line y of its area and reports
// whether the selection changed (ui.LineClicker).
func clickTableLine(t *components.Table, y int) bool {
	if t.InputFocused() {
		return false
	}
	i, ok := t.RowAtLine(y)
	return ok && t.SelectIndex(i)
}

// tableRowAt reports whether t draws a row on line y of its area, without
// selecting it (ui.LineClicker).
func tableRowAt(t *components.Table, y int) bool {
	if t.InputFocused() {
		return false
	}
	_, ok := t.RowAtLine(y)
	return ok
}

// seekTable selects the row at fraction f of t's listed rows (ui.Seeker).
func seekTable(t *components.Table, f float64) {
	if t.InputFocused() {
		return
	}
	t.Seek(f)
}

// clickTableTitle returns the order a press at column x of t's title line
// chooses, and whether it chooses one (ui.HeaderClicker). base are the
// columns the table shows, without sort markers, so that a column's index in
// the table is its index in base. A press on the title of a sortable
// column, as titles are drawn (see components.Table.TitleAt), sorts by that
// column in its natural direction, or reverses the direction when it is the
// column st already sorts by. A press anywhere else, on an unsortable
// title included, chooses nothing, as does any press while the filter
// input is focused.
func clickTableTitle[R any](t *components.Table, base []components.Column, cols sortColumns[R], st sortState, x int) (sortState, bool) {
	if t.InputFocused() {
		return st, false
	}
	i, ok := t.TitleAt(x)
	if !ok || i >= len(base) {
		return st, false
	}
	j := slices.IndexFunc(cols, func(c sortColumn[R]) bool { return c.title == base[i].Title })
	if j < 0 {
		return st, false
	}
	if j == st.valid(len(cols)).col {
		return st.toggleReverse(), true
	}
	return sortState{col: j}, true
}

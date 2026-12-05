package views

import "github.com/alexnakagama/drydock/internal/ui/components"

// The list views implement ui.Wheeler, ui.LineClicker and ui.Seeker through
// these helpers, so all five apply the same rule: while the filter input is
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

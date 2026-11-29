package views

import (
	"fmt"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/alexnakagama/drydock/internal/store"
	"github.com/alexnakagama/drydock/internal/ui"
	"github.com/alexnakagama/drydock/internal/ui/components"
	"github.com/alexnakagama/drydock/internal/ui/keys"
)

// markKey handles the marking keys of a view that supports marking: Space
// toggles the selected row's mark and moves down one row, and Ctrl+A marks
// every listed row, or unmarks them when all are marked. can, when not nil,
// says which rows can be marked; Ctrl+A skips the others and Space leaves
// them unmarked but still moves down. It reports whether msg was a marking
// key, and whether Space was refused on the selected row, for the view to
// report.
//
// Views call it after the table has had first pick, so a Space typed into
// the focused filter is filter text, never a mark.
func markKey(t *components.Table, msg tea.KeyPressMsg, can func(components.Row) bool) (handled, refused bool) {
	switch {
	case key.Matches(msg, keys.Mark):
		return true, t.ToggleMark(can)
	case key.Matches(msg, keys.MarkAll):
		t.MarkAllListed(can)
		return true, false
	}
	return false, false
}

// keepMarksIn drops the marks whose row key is not in keep: the keys of the
// resources still in the view's scope, listed or not. A snapshot not loaded
// yet holds no engine data and drops nothing.
func keepMarksIn(t *components.Table, snap store.Snapshot, keep map[string]struct{}) {
	if !snap.Loaded() {
		return
	}
	t.KeepMarks(func(k string) bool {
		_, ok := keep[k]
		return ok
	})
}

// bulkAction pairs a view's bulk key with the method that acts on the
// listed marked rows in its place.
type bulkAction struct {
	key key.Binding
	// run acts on marked, the listed marked rows in the view's order. It is
	// only called with at least one row.
	run func(marked []components.Row) tea.Cmd
}

// bulkKey dispatches msg when it matches one of actions, the view's bulk
// keys (spec "Bulk keys act on listed marked rows"):
//
//   - with listed marked rows, it calls that action's run with them;
//   - with marked rows but none listed, it acts on no row, the selected one
//     included, and returns an error saying how many are hidden;
//   - with no marked row, it reports handled false, and the view runs its
//     single-row code as before.
//
// A key that is not a bulk key is never handled, whatever the marks, so
// the keys that ignore marks (logs, inspect, shell, Enter, prune) keep
// following the selected row. Views call it after the table and markKey
// have had their pick, and before looking up the selected row, so the
// hidden-marks error is shown even when the filter lists no row.
func bulkKey(t *components.Table, msg tea.KeyPressMsg, actions ...bulkAction) (cmd tea.Cmd, handled bool) {
	for _, a := range actions {
		if !key.Matches(msg, a.key) {
			continue
		}
		marked, hidden := t.MarkCounts()
		if marked == 0 {
			return nil, false
		}
		if rows := t.Marked(); len(rows) > 0 {
			return a.run(rows), true
		}
		return ui.Error(hiddenMarksError(hidden)), true
	}
	return nil, false
}

// hiddenMarksError is the error shown when a bulk key is pressed while
// every marked row is hidden.
func hiddenMarksError(hidden int) string {
	if hidden == 1 {
		return "1 marked row is hidden; press esc to clear the filter or the marks"
	}
	return fmt.Sprintf("%d marked rows are hidden; press esc to clear the filter or the marks", hidden)
}

// bulkPending is the outcome of a bulk action not implemented yet: it acts
// on no row, and says so, rather than falling back to the selected row,
// which the user did not ask to act on.
func bulkPending(action string, marked []components.Row) tea.Cmd {
	return ui.Error(fmt.Sprintf("%s is not available for marked rows yet (%d marked); press esc to clear the marks", action, len(marked)))
}

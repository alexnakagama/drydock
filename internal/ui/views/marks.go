package views

import (
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/alexnakagama/drydock/internal/store"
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

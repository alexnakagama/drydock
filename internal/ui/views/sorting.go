package views

import (
	"slices"

	"charm.land/bubbles/v2/key"

	"github.com/alexnakagama/drydock/internal/ui/components"
)

// sortState is the row order of one kind of list view: the index of the
// sort column in the view's sortColumns table, and whether the direction is
// the opposite of the column's natural one. The zero value is the view's
// first column (its name column) in its natural direction, which is the
// startup order.
type sortState struct {
	col     int
	reverse bool
}

// Markers drawn after the sorted column's title.
const (
	markerAsc  = "▲"
	markerDesc = "▼"
)

// valid returns st if col indexes one of n columns, and the zero value
// otherwise, so an unknown column reads as the name column A→Z, not
// reversed.
func (st sortState) valid(n int) sortState {
	if st.col < 0 || st.col >= n {
		return sortState{}
	}
	return st
}

// next returns the order `o` moves to from st in a table of n columns: the
// next column in its natural direction, wrapping from the last column to the
// first. An out-of-range column reads as the first, so it moves to the
// second.
func (st sortState) next(n int) sortState {
	if n <= 0 {
		return sortState{}
	}
	return sortState{col: (st.valid(n).col + 1) % n}
}

// toggleReverse returns st with its direction reversed, keeping the column
// (`O`).
func (st sortState) toggleReverse() sortState {
	st.reverse = !st.reverse
	return st
}

// sortColumn describes one sortable column of a list view whose rows are R.
type sortColumn[R any] struct {
	// title is the title of the table column the marker attaches to, as
	// the table's Column.Title spells it, e.g. "SIZE".
	title string
	// label is how the footer hint and the help overlay name the column,
	// e.g. "size".
	label string
	// setting is the column's value in the settings file, e.g. "size".
	setting string
	// desc says the natural direction is descending: the largest, newest or
	// most active first.
	desc bool
	// less returns the ascending comparison of a's and b's values in this
	// column: negative when a sorts first, zero when they are equal. It
	// should use cmp.Compare so a NaN key still gives a total order.
	less func(a, b R) int
	// has reports whether the row shows a value in this column. Rows that
	// do not (they show "-") sort after every row that does, in either
	// direction. A nil has means every row has a value.
	has func(R) bool
}

// sortColumns is the table of a view's sortable columns, in the order `o`
// cycles through them. The first is the name column.
type sortColumns[R any] []sortColumn[R]

// at returns the column st sorts by, reading an unknown column as the
// first. The table must not be empty.
func (t sortColumns[R]) at(st sortState) sortColumn[R] {
	return t[st.valid(len(t)).col]
}

// label names the column st sorts by, as the footer hint spells it.
func (t sortColumns[R]) label(st sortState) string { return t.at(st).label }

// nextLabel names the column `o` would sort by after st.
func (t sortColumns[R]) nextLabel(st sortState) string {
	return t.label(st.next(len(t)))
}

// hint returns a copy of the `o` binding b whose help reads `sort ` and the
// label of the column a press would choose after st.
func (t sortColumns[R]) hint(b key.Binding, st sortState) key.Binding {
	b.SetHelp(b.Help().Key, "sort "+t.nextLabel(st))
	return b
}

// next returns the order `o` moves to from st (see sortState.next).
func (t sortColumns[R]) next(st sortState) sortState { return st.next(len(t)) }

// descending reports whether st lists the column's values from the largest
// down: its natural direction, flipped by reverse.
func (t sortColumns[R]) descending(st sortState) bool {
	st = st.valid(len(t))
	return t.at(st).desc != st.reverse
}

// marker returns the character that shows st's direction: ▲ when values
// grow down the list (A→Z, smallest, oldest), ▼ when they shrink.
func (t sortColumns[R]) marker(st sortState) string {
	if t.descending(st) {
		return markerDesc
	}
	return markerAsc
}

// titleWith returns a copy of cols in which the title of the column st sorts
// by is followed by a space and the marker. The other columns are copied
// unchanged, and cols itself is left alone. A sorted column that cols does
// not have leaves every title as it was.
//
// A fixed-width column does not grow to fit the marker: its Width must
// already leave two cells for it.
func (t sortColumns[R]) titleWith(cols []components.Column, st sortState) []components.Column {
	out := slices.Clone(cols)
	title := t.at(st).title
	for i := range out {
		if out[i].Title == title {
			out[i].Title = title + " " + t.marker(st)
			break
		}
	}
	return out
}

// sortRows sorts rows in place by the column st chooses in cols.
//
// The column's values are compared in its natural direction, flipped when st
// is reversed. Rows with no value in the column come after every row that
// has one, in either direction. Rows that compare equal are ordered by tie,
// which is never reversed: with the name column sorted, reversal applies to
// the name itself, and tie, which orders by that name and then the ID, only
// breaks the ties that remain. A nil tie leaves equal rows in their order.
// An empty cols sorts by tie alone.
func sortRows[R any](rows []R, cols sortColumns[R], st sortState, tie func(a, b R) int) {
	if tie == nil {
		tie = func(R, R) int { return 0 }
	}
	if len(cols) == 0 {
		slices.SortStableFunc(rows, tie)
		return
	}
	col := cols.at(st)
	desc := cols.descending(st)
	slices.SortStableFunc(rows, func(a, b R) int {
		aHas, bHas := col.has == nil || col.has(a), col.has == nil || col.has(b)
		switch {
		case aHas && !bHas:
			return -1
		case !aHas && bHas:
			return 1
		case aHas && bHas:
			x, y := a, b
			if desc {
				x, y = b, a
			}
			if c := col.less(x, y); c != 0 {
				return c
			}
		}
		return tie(a, b)
	})
}

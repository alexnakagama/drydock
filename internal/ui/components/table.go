package components

import (
	"math"
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/alexnakagama/drydock/internal/ui/keys"
)

const (
	// columnGap is the number of spaces between table columns.
	columnGap = 2
	// gutterWidth is the number of cells left of the first column, on every
	// line: cell 0 shows the selected row's marker and cell 1 a marked row's
	// glyph.
	gutterWidth = 2
	// selectionMarker marks the selected row in gutter cell 0, so the
	// selection is visible without color.
	selectionMarker = "▌"
	// markGlyph marks a marked row in gutter cell 1, so marks are visible
	// without color, on the selected row too. It is one cell wide.
	markGlyph = "✓"
	// meterGap is the number of spaces between a meter column's text and
	// its bar.
	meterGap = 2
	// minMeterWidth and maxMeterWidth bound a meter bar's width in cells.
	minMeterWidth = 5
	maxMeterWidth = 10
)

// Align is the horizontal alignment of a column's cells and header.
type Align uint8

// Column alignments. The zero value is AlignLeft.
const (
	AlignLeft  Align = iota // cells start at the column's left edge
	AlignRight              // cells end at the column's right edge
)

// Column describes a table column.
type Column struct {
	Title string
	// Width is the column's width in cells. For a Flex column it is the
	// minimum width.
	Width int
	// Flex columns grow from Width toward their natural width: the widest
	// of their title and the cells of the listed rows. Width left over once
	// every flex column fits goes to the last column if it is a flex
	// column, and is otherwise left blank after the last column.
	Flex bool
	// Filter marks the column as searched by the list filter.
	Filter bool
	// Meter draws each row's Meter fraction as a bar (see Bar) in the
	// column's spare width: after the widest of the column's listed cells
	// and a gap, at most maxMeterWidth cells wide. The bar is drawn only
	// when the column is wider than its minimum width and at least
	// minMeterWidth cells are left for it, so it never changes a column's
	// width, and neither the widths nor the filter see it.
	Meter bool
	// Align places cells narrower than the column. A cell wider than the
	// column is cut at its end with an ellipsis whatever the alignment.
	// AlignRight is meant for fixed columns without a meter: in a flex
	// column the padding would also take the column's leftover width, and
	// a meter is drawn after the widest text as if it were left-aligned.
	Align Align
	// Muted marks a secondary column: one that describes a row rather than
	// identifies it. On an unselected row, its whole cell (alignment
	// padding and a truncation ellipsis included) is drawn in the muted
	// color (KindStateDim), whatever the row's tone. A known CellTones
	// entry wins over it.
	Muted bool
	// MuteUnits marks a number column whose units are quieter than its
	// digits. On an unselected row whose cell text holds at least one ASCII
	// digit, the runs of digits and '.' keep the cell's color and every
	// other run of the text (units, '%', separators, an ellipsis) is drawn
	// in the muted color. A right-aligned cell's leading padding, and in a
	// cell with a meter bar the padding after the value, the gap and the
	// bar, keep the cell's color. A left-aligned cell's trailing padding is
	// muted with the run before it, which does not show, since muting sets
	// only a foreground. A known CellTones entry and Muted win over it.
	//
	// For each cell of an unselected row the first matching rule applies:
	// a known CellTones entry, then Muted, then MuteUnits, then the row's
	// Tone. The selected row is drawn with the selection style alone.
	MuteUnits bool
}

// Tone colors an unselected row by its resource's state. The selected row
// is always rendered with the selection style alone.
type Tone uint8

// Row tones. The zero value is ToneDefault.
const (
	ToneDefault Tone = iota // the terminal's default color
	ToneGood                // healthy, for example a running container
	ToneWarn                // needs attention, for example a paused container
	ToneDim                 // inactive, for example an exited container
	ToneBad                 // critical, for example a cell near its limit
)

// Row is one table row.
type Row struct {
	// Key identifies the resource shown by the row (for example a container
	// ID). It keeps the selection on the same resource when the rows are
	// replaced, so it must be unique within the table.
	Key string
	// Cells holds one value per column. Values are untrusted: the table
	// cleans them (see Clean) before rendering.
	Cells []string
	// Tone colors the row while it is not selected.
	Tone Tone
	// CellTones colors single cells while the row is not selected, indexed
	// like Cells. A missing entry, ToneDefault or an unknown tone leaves
	// the cell in the row's Tone. Like Cells, the slice is shared with the
	// table and must not be modified after SetRows.
	CellTones []Tone
	// Meter is the fraction drawn as a bar in each Meter column, when
	// HasMeter is set and the row has a cell in that column. It is clamped
	// to [0, 1] (see Bar). The bar is part of the cell, so it takes the
	// cell's tone.
	Meter    float64
	HasMeter bool
}

// Table is a scrollable, filterable list with a selection that follows its
// resource across refreshes. Views embed it and forward every message to
// Update (key presses, pastes and the filter input's cursor blinks). The
// zero value is not usable; create one with NewTable.
type Table struct {
	cols      []Column
	all       []Row
	visible   []Row
	lowered   [][]string // lower-cased filter cells of all, by row
	cellWidth [][]int    // rendered width of each cleaned cell of all, by row
	natural   []int      // natural width of each column over visible
	textMax   []int      // widest cell of each column over visible, without title or minimum
	cursor    int
	offset    int
	width     int
	height    int

	// The empty-list message: emptyBefore, then emptyKey drawn as a keycap
	// when it is set, then emptyAfter (see SetEmptyHint).
	emptyBefore string
	emptyKey    string
	emptyAfter  string

	filter    string // applied filter, as typed
	filtering bool   // filter input focused
	input     textinput.Model

	// marked holds the keys of the marked rows, listed or not. SetRows does
	// not prune it, since a view may leave a marked row out of the rows for
	// a while (the a toggle); views prune it with KeepMarks. It is replaced,
	// never modified in place, so a copied Table does not share its marks.
	marked map[string]struct{}

	// keepKey is the key of the row that was selected when SetColumns
	// cleared the rows; the next SetRows restores the selection to it, and
	// the scroll offset to keepOffset, or falls back to the row at
	// keepCursor if the key is gone. hasKeepKey tells an empty key from
	// none. They are needed because anything that clamps the cursor or the
	// offset while no rows are set (a resize, a filter edit) resets them.
	keepKey    string
	keepCursor int
	keepOffset int
	hasKeepKey bool
}

// NewTable returns an empty table with the given columns.
func NewTable(cols []Column) Table {
	return Table{
		cols:        slices.Clone(cols),
		emptyBefore: "No items.",
		input:       NewInput("/", "filter"),
	}
}

// SetEmptyText sets the message shown when the table has no rows and no
// filter is active. It is SetEmptyHint(s, "", "").
func (t *Table) SetEmptyText(s string) { t.SetEmptyHint(s, "", "") }

// SetEmptyHint sets the message shown when the table has no rows and no
// filter is active to before, key and after, in that order. A non-empty key
// is drawn as a footer keycap (Styles.FooterKey) between the muted words
// around it, as long as the whole message fits the table width; otherwise
// the plain text before+key+after is shown, truncated, with no keycap.
func (t *Table) SetEmptyHint(before, key, after string) {
	t.emptyBefore, t.emptyKey, t.emptyAfter = before, key, after
}

// SetSize sets the area the table renders into, including its header line
// and, while filtering, the filter input line.
func (t *Table) SetSize(width, height int) {
	t.width, t.height = max(width, 0), max(height, 0)
	t.input.SetWidth(max(t.width-2, 1))
	t.clampOffset()
}

// SetColumns replaces the columns. It drops the rows, whose cells are laid
// out for the old columns, and keeps the filter text, the selected key and
// the scroll offset: the next SetRows, which the caller must make with rows
// of the new width, restores the selection to the same key and re-applies
// the filter to the new filter columns. Until then the table renders the new
// header over an empty body. The table keeps its own copy of cols.
func (t *Table) SetColumns(cols []Column) {
	if r, ok := t.Selected(); ok {
		// A second SetColumns before SetRows finds no selection and must
		// not forget what the first one kept.
		t.keepKey, t.keepCursor, t.keepOffset, t.hasKeepKey = r.Key, t.cursor, t.offset, true
	}
	t.cols = slices.Clone(cols)
	t.all, t.visible = nil, nil
	t.lowered, t.cellWidth, t.natural, t.textMax = nil, nil, nil, nil
}

// SetRows replaces the rows. The selection stays on the row with the same
// key if it is still listed (and matches the filter); otherwise it moves to
// the nearest remaining row, at the same position or the last one. The
// table keeps its own copy of rows (the Cells slices are shared and must not
// be modified afterwards).
func (t *Table) SetRows(rows []Row) {
	t.all = slices.Clone(rows)
	t.lowered = make([][]string, len(rows))
	t.cellWidth = make([][]int, len(rows))
	for i, r := range rows {
		n := min(len(r.Cells), len(t.cols))
		t.cellWidth[i] = make([]int, n)
		for c := range n {
			clean := Clean(r.Cells[c])
			t.cellWidth[i][c] = ansi.StringWidth(clean)
			if t.cols[c].Filter {
				t.lowered[i] = append(t.lowered[i], strings.ToLower(clean))
			}
		}
	}
	t.refilter(false)
	t.keepKey, t.keepCursor, t.keepOffset, t.hasKeepKey = "", 0, 0, false
}

// Selected returns the selected row, or false if the table shows no rows.
func (t *Table) Selected() (Row, bool) {
	if t.cursor < 0 || t.cursor >= len(t.visible) {
		return Row{}, false
	}
	return t.visible[t.cursor], true
}

// Select moves the selection to the row with the given key, if it is
// visible, and reports whether it did.
func (t *Table) Select(rowKey string) bool {
	for i, r := range t.visible {
		if r.Key == rowKey {
			t.cursor = i
			t.clampOffset()
			return true
		}
	}
	return false
}

// SelectIndex moves the selection to the listed row at index i (0-based,
// after filtering) and scrolls to keep it shown. It reports whether the
// selection changed: an index out of range, or the row already selected,
// leaves the table as it is. Marks are not touched.
func (t *Table) SelectIndex(i int) bool {
	if i < 0 || i >= len(t.visible) || i == t.cursor {
		return false
	}
	t.cursor = i
	t.clampOffset()
	return true
}

// Wheel moves the selection by dy rows (down when positive), as that many
// presses of the down or up key would, stopping at the first and last row.
// The body scrolls to keep the selection shown. With no row listed it does
// nothing.
func (t *Table) Wheel(dy int) { t.move(dy) }

// RowAtLine returns the index among the listed rows of the row drawn on line
// y of the table's area (0-based, as View lays it out), and false when that
// line shows no row: the column header (line 0), a line below the last row
// (the empty-list message included), the filter input line, or a line
// outside the area.
func (t *Table) RowAtLine(y int) (int, bool) {
	first, shown, _ := t.Window()
	// View draws nothing in an area with no width.
	if t.width <= 0 || y < 1 || y > shown {
		return 0, false
	}
	// Window's first is 1-based and body line 1 shows it.
	return first - 1 + y - 1, true
}

// TitleAt returns the index of the column whose title is drawn on cell x of
// the header line (0-based from the table's left edge, the gutter
// included), and false when no title text is drawn there: the gutter, a
// gap between columns, the blank cells after a left-aligned title or before
// a right-aligned one, a cell past the last column or past the table's
// width, or any cell when the header is not drawn. A title cut short to
// fit its column covers only the cells it is drawn on, and the title
// includes any sort marker the caller put in Column.Title. It uses the
// layout View draws the header with.
func (t *Table) TitleAt(x int) (int, bool) {
	if t.width <= 0 || t.height <= 0 || (t.filtering && t.height == 1) {
		return 0, false
	}
	if x < gutterWidth || x >= t.width {
		return 0, false
	}
	left := gutterWidth
	for i, w := range t.widths() {
		title := Clean(t.cols[i].Title)
		// renderLine cuts a title wider than its column to it, ellipsis
		// included. A wide rune at the cut can leave the cut text a cell
		// short of the column, which is then padded: that cell is blank.
		tw := ansi.StringWidth(Truncate(title, w))
		start := left
		if t.cols[i].Align == AlignRight {
			start += w - tw
		}
		if x >= start && x < start+tw {
			return i, true
		}
		left += w + columnGap
	}
	return 0, false
}

// Seek selects the listed row at fraction f of the list: the row at index
// round(f × (listed − 1)), so 0 selects the first row and 1 the last. f is
// clamped to [0, 1], and NaN counts as 0. The body scrolls to keep the
// selection shown. With no row listed it does nothing.
func (t *Table) Seek(f float64) {
	n := len(t.visible)
	if n == 0 {
		return
	}
	t.cursor = int(math.Round(clampFraction(f) * float64(n-1)))
	t.clampOffset()
}

// Len returns the number of rows shown (after filtering).
func (t *Table) Len() int { return len(t.visible) }

// Position reports where the selection is: selected is the 1-based index
// of the selected row among the listed rows (0 when none is listed), listed
// is the number of rows shown after filtering, total is the number of rows
// before filtering, and filtered reports whether a non-blank filter is
// applied (including one still being typed).
func (t *Table) Position() (selected, listed, total int, filtered bool) {
	listed = len(t.visible)
	if listed > 0 {
		selected = t.cursor + 1
	}
	// Match refilter: a whitespace-only filter (possible while typing)
	// narrows nothing, so it does not count as applied.
	return selected, listed, len(t.all), strings.TrimSpace(t.filter) != ""
}

// Window reports which listed rows the body shows: first is the 1-based
// index of the first shown row, shown is how many rows the body shows, and
// listed is the number of rows shown after filtering. The column header,
// the filter input and the empty-list message are not rows. It returns
// 0, 0, 0 while nothing is listed, and shown is 0 when the area has no room
// for a row.
func (t *Table) Window() (first, shown, listed int) {
	listed = len(t.visible)
	if listed == 0 {
		return 0, 0, 0
	}
	// clampOffset keeps offset within [0, listed-1] after every change to
	// the rows, the size or the filter; clamp again so a stale offset can
	// never report rows that do not exist.
	off := min(max(t.offset, 0), listed-1)
	return off + 1, max(min(t.bodyHeight(), listed-off), 0), listed
}

// Filter returns the applied filter text, or "" if none.
func (t *Table) Filter() string { return t.filter }

// InputFocused reports whether the filter input has the keyboard, in which
// case every printable key is filter text.
func (t *Table) InputFocused() bool { return t.filtering }

// Back handles Esc when the filter input is not focused: it clears an
// applied filter and reports true, or reports false if there is nothing to
// clear.
func (t *Table) Back() bool {
	if t.filtering {
		t.stopFiltering(true)
		return true
	}
	if t.filter == "" {
		return false
	}
	t.setFilter("")
	return true
}

// ClearFilter removes the filter and closes the filter input.
func (t *Table) ClearFilter() {
	t.filtering = false
	t.input.Blur()
	t.input.Reset()
	t.setFilter("")
}

// IsMarked reports whether the row with the given key is marked.
func (t *Table) IsMarked(rowKey string) bool {
	_, ok := t.marked[rowKey]
	return ok
}

// ToggleMark toggles the mark of the selected row and then moves the
// selection down one row, staying put on the last row. When can is not nil
// and refuses the row, the mark is left alone but the selection still moves,
// so a run of presses is not stopped by a row that cannot be marked; the
// caller reports the refusal. With no row listed it does nothing. It reports
// whether the selected row was refused.
func (t *Table) ToggleMark(can func(Row) bool) (refused bool) {
	r, ok := t.Selected()
	if !ok {
		return false
	}
	if can != nil && !can(r) {
		t.move(1)
		return true
	}
	m := t.cloneMarks(1)
	if _, ok := m[r.Key]; ok {
		delete(m, r.Key)
	} else {
		m[r.Key] = struct{}{}
	}
	t.setMarks(m)
	t.move(1)
	return false
}

// MarkAllListed marks every listed row that can be marked (every listed row
// when can is nil). When all of those rows are already marked, it unmarks
// them instead. Rows that are not listed keep their mark state either way,
// and so do listed rows that can refuses.
func (t *Table) MarkAllListed(can func(Row) bool) {
	var targets []string
	all := true
	for _, r := range t.visible {
		if can != nil && !can(r) {
			continue
		}
		targets = append(targets, r.Key)
		if !t.IsMarked(r.Key) {
			all = false
		}
	}
	if len(targets) == 0 {
		return
	}
	m := t.cloneMarks(len(targets))
	for _, k := range targets {
		if all {
			delete(m, k)
		} else {
			m[k] = struct{}{}
		}
	}
	t.setMarks(m)
}

// ClearMarks unmarks every row, listed or not, and reports whether any row
// was marked.
func (t *Table) ClearMarks() bool {
	if len(t.marked) == 0 {
		return false
	}
	t.marked = nil
	return true
}

// KeepMarks drops the mark of every row whose key keep rejects, listed or
// not. Views call it on each refresh with "the resource still exists, in the
// view's scope", since a mark must outlive a row the view leaves out for a
// while but not the resource itself. A nil keep keeps every mark.
func (t *Table) KeepMarks(keep func(rowKey string) bool) {
	if keep == nil {
		return
	}
	var drop []string
	for k := range t.marked {
		if !keep(k) {
			drop = append(drop, k)
		}
	}
	if len(drop) == 0 {
		return
	}
	m := t.cloneMarks(0)
	for _, k := range drop {
		delete(m, k)
	}
	t.setMarks(m)
}

// Marked returns the listed marked rows, in the order they are listed. Marked
// rows hidden by the filter, or left out of the rows by the view, are not
// returned. The rows share their Cells with the table and must not be
// modified.
func (t *Table) Marked() []Row {
	if len(t.marked) == 0 {
		return nil
	}
	var rows []Row
	for _, r := range t.visible {
		if t.IsMarked(r.Key) {
			rows = append(rows, r)
		}
	}
	return rows
}

// MarkCounts returns the number of marked rows and how many of them are not
// listed, whether the filter hides them or the view left them out of the
// rows.
func (t *Table) MarkCounts() (marked, hidden int) {
	marked = len(t.marked)
	if marked == 0 {
		return 0, 0
	}
	return marked, marked - len(t.Marked())
}

// cloneMarks returns a copy of the mark set with room for extra more keys,
// for a change that must not reach a copied Table sharing the old set.
func (t *Table) cloneMarks(extra int) map[string]struct{} {
	m := make(map[string]struct{}, len(t.marked)+extra)
	for k := range t.marked {
		m[k] = struct{}{}
	}
	return m
}

// setMarks installs a mark set built by cloneMarks, keeping no empty map.
func (t *Table) setMarks(m map[string]struct{}) {
	if len(m) == 0 {
		m = nil
	}
	t.marked = m
}

// Update handles navigation and filter keys. It reports whether msg was a
// key the table consumed; unconsumed keys are left to the view.
func (t *Table) Update(msg tea.Msg) (bool, tea.Cmd) {
	if _, ok := msg.(tea.BackgroundColorMsg); ok {
		// The palette changed; the filter input copied the old one.
		StyleInput(&t.input)
		return false, nil
	}
	if t.filtering {
		return t.updateFilter(msg)
	}
	kmsg, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return false, nil
	}
	km := keys.Table
	switch {
	case key.Matches(kmsg, km.Up):
		t.move(-1)
	case key.Matches(kmsg, km.Down):
		t.move(1)
	case key.Matches(kmsg, km.Top):
		t.move(-len(t.visible))
	case key.Matches(kmsg, km.Bottom):
		t.move(len(t.visible))
	case key.Matches(kmsg, km.PageUp):
		t.move(-max(t.bodyHeight(), 1))
	case key.Matches(kmsg, km.PageDown):
		t.move(max(t.bodyHeight(), 1))
	case key.Matches(kmsg, km.Filter):
		t.filtering = true
		t.input.SetValue(t.filter)
		t.input.CursorEnd()
		t.clampOffset()
		return true, t.input.Focus()
	default:
		return false, nil
	}
	return true, nil
}

// updateFilter handles a message while the filter input is focused. Every
// key is consumed: Enter keeps the filter and closes the input, Esc clears
// the filter, and anything else edits it.
func (t *Table) updateFilter(msg tea.Msg) (bool, tea.Cmd) {
	if kmsg, ok := msg.(tea.KeyPressMsg); ok {
		switch {
		case key.Matches(kmsg, keys.Input.Submit):
			t.stopFiltering(false)
			return true, nil
		case key.Matches(kmsg, keys.Input.Cancel):
			t.stopFiltering(true)
			return true, nil
		}
	}
	var cmd tea.Cmd
	t.input, cmd = UpdateInput(t.input, msg)
	if v := t.input.Value(); v != t.filter {
		t.setFilter(v)
	}
	_, isKey := msg.(tea.KeyPressMsg)
	_, isPaste := msg.(tea.PasteMsg)
	return isKey || isPaste, cmd
}

func (t *Table) stopFiltering(clear bool) {
	t.filtering = false
	t.input.Blur()
	if clear {
		t.input.Reset()
		t.setFilter("")
	} else {
		t.setFilter(strings.TrimSpace(t.filter))
	}
	t.clampOffset()
}

func (t *Table) setFilter(f string) {
	if f == t.filter {
		return
	}
	t.filter = f
	t.refilter(true)
}

// refilter recomputes the visible rows, the columns' natural widths and
// their widest listed cells. The selection follows its key; if the key is
// gone it falls back to the first row when the filter changed (the list was
// narrowed or widened by the user), or to the nearest row otherwise (the
// resource disappeared).
func (t *Table) refilter(filterChanged bool) {
	prev, hadPrev := t.Selected()
	prevIdx := t.cursor
	kept := !hadPrev && t.hasKeepKey
	if kept {
		// SetColumns cleared the rows: follow what was selected before.
		prev, hadPrev, prevIdx = Row{Key: t.keepKey}, true, t.keepCursor
	}

	needle := strings.ToLower(strings.TrimSpace(t.filter))
	t.visible = t.visible[:0:0]
	t.natural = make([]int, 0, len(t.cols)) // fresh: a copied Table must not share them
	t.textMax = make([]int, len(t.cols))
	for _, c := range t.cols {
		t.natural = append(t.natural, max(c.Width, 1, ansi.StringWidth(Clean(c.Title))))
	}
	for i, r := range t.all {
		if needle == "" || matches(t.lowered[i], needle) {
			t.visible = append(t.visible, r)
			for c, w := range t.cellWidth[i] {
				t.natural[c] = max(t.natural[c], w)
				t.textMax[c] = max(t.textMax[c], w)
			}
		}
	}

	switch {
	case hadPrev && t.Select(prev.Key):
		if kept {
			t.offset = t.keepOffset
			t.clampOffset()
		}
		return
	case filterChanged:
		t.cursor = 0
	default:
		t.cursor = min(prevIdx, len(t.visible)-1)
	}
	t.cursor = max(t.cursor, 0)
	t.clampOffset()
}

func matches(cells []string, needle string) bool {
	for _, c := range cells {
		if strings.Contains(c, needle) {
			return true
		}
	}
	return false
}

func (t *Table) move(delta int) {
	n := len(t.visible)
	if n == 0 {
		return
	}
	// Bound delta first so that cursor+delta cannot overflow.
	delta = min(max(delta, -n), n)
	t.cursor = min(max(t.cursor+delta, 0), n-1)
	t.clampOffset()
}

// bodyHeight is the number of row lines: the area minus the column header
// and, while filtering, the filter input.
func (t *Table) bodyHeight() int {
	h := t.height - 1
	if t.filtering {
		h--
	}
	return max(h, 0)
}

// clampOffset scrolls so that the cursor is visible.
func (t *Table) clampOffset() {
	body := t.bodyHeight()
	if body <= 0 {
		t.offset = t.cursor
		return
	}
	if t.cursor < t.offset {
		t.offset = t.cursor
	}
	if t.cursor >= t.offset+body {
		t.offset = t.cursor - body + 1
	}
	t.offset = max(min(t.offset, len(t.visible)-body), 0)
}

// widths computes the rendered column widths for the current table width,
// less the gutter. Every column gets its minimum width (Column.Width). Any
// spare width grows the flex columns toward their natural width, one cell
// at a time in turn. What is left after that goes to the last column if it
// is a flex column, and is otherwise left out, so renderLine pads the line
// with it after the last column instead of opening a gap between columns.
// When even the minimums do not fit, the line is cut (renderLine
// fits it to the width).
func (t *Table) widths() []int {
	ws := make([]int, len(t.cols))
	used := columnGap * max(len(t.cols)-1, 0)
	var flex []int // indexes of the flex columns, in column order
	for i, c := range t.cols {
		ws[i] = max(c.Width, 1)
		used += ws[i]
		if c.Flex {
			flex = append(flex, i)
		}
	}
	extra := t.width - gutterWidth - used
	if extra <= 0 || len(flex) == 0 {
		return ws
	}
	extra = t.growToNatural(ws, flex, extra)
	if last := len(t.cols) - 1; t.cols[last].Flex {
		ws[last] += extra
	}
	return ws
}

// growToNatural water-fills up to extra cells into the flex columns of ws,
// none past its natural width, and returns the cells it did not use. The
// result is the same as handing out one cell at a time, left to right, to
// the columns still below their natural width.
func (t *Table) growToNatural(ws, flex []int, extra int) int {
	need := func(i int) int {
		if i >= len(t.natural) {
			return 0 // not measured yet: no rows were ever set
		}
		return max(t.natural[i]-ws[i], 0)
	}
	// Columns by growth need, smallest first; ties keep column order.
	order := slices.Clone(flex)
	slices.SortStableFunc(order, func(a, b int) int { return need(a) - need(b) })
	for k, i := range order {
		n := len(order) - k // columns still growing, including i
		if d := need(i); d*n <= extra {
			// i reaches its natural width before the others stop growing.
			ws[i] += d
			extra -= d
			continue
		}
		// Every remaining column needs more than an equal share: they all
		// get the share, and the leftmost ones one cell more each.
		rest := order[k:]
		slices.Sort(rest)
		share, rem := extra/n, extra%n
		for j, c := range rest {
			ws[c] += share
			if j < rem {
				ws[c]++
			}
		}
		return 0
	}
	return extra
}

// cellRange is the bytes [start, end) a cell takes in a line built by
// renderLine. text is where the cell's drawn content begins: after a
// right-aligned cell's padding, and at start otherwise.
type cellRange struct{ start, end, text int }

// renderLine renders cells in columns of widths ws, fitted to the table
// width less the gutter, and returns the byte range each column's cell
// takes in the line before that fit. The fit can only cut the end of the
// line (or pad it), so a range may run past the end of a cut line; callers
// clamp it. View adds the gutter.
func (t *Table) renderLine(cells []string, ws []int) (string, []cellRange) {
	var b strings.Builder
	ranges := make([]cellRange, len(ws))
	for i, w := range ws {
		if i > 0 {
			b.WriteString(strings.Repeat(" ", columnGap))
		}
		var v string
		if i < len(cells) {
			v = Clean(cells[i])
		}
		start, text := b.Len(), b.Len()
		// ws comes from widths, so it has one entry per column.
		if pad := w - ansi.StringWidth(v); pad > 0 && t.cols[i].Align == AlignRight {
			// The padding is part of the cell's range, so a cell tone
			// covers the whole column, as it does for a left-aligned cell.
			b.WriteString(strings.Repeat(" ", pad))
			text = b.Len()
			b.WriteString(v)
		} else {
			b.WriteString(Fit(v, w))
		}
		ranges[i] = cellRange{start: start, end: b.Len(), text: text}
	}
	return Fit(b.String(), t.width-gutterWidth), ranges
}

// rowSpans covers the whole of an unselected row's line, as built by
// renderLine from ranges, with spans. Each cell is drawn by the first rule
// that matches it (see Column.MuteUnits):
//
//  1. a known CellTones entry: the whole cell in that tone's kind;
//  2. a Muted column: the whole cell in KindStateDim;
//  3. a MuteUnits column whose text holds a digit: runs of digits and '.'
//     in the row tone's kind, the other runs of the text in KindStateDim;
//  4. otherwise the row tone's kind.
//
// Everything outside the cells (the gaps, and padding past the last
// column) is in the row tone's kind. bars is this frame's meterWidths: a
// cell with a bar has only its row's own value scanned for units, so its
// padding, gap and bar keep the cell's kind. Adjacent spans of the same
// kind are merged, so a row without cell tones or muted cells is one span,
// which renders exactly like its tone's style over the whole line (see
// TestRenderSpansMatchesStyleRender), and so is a ToneDim row. Span
// boundaries always fall between characters.
func (t *Table) rowSpans(r Row, line string, ranges []cellRange, bars []int) []Span {
	lineLen := len(line)
	rowKind := r.Tone.kind()
	// A cell is at most two spans (a gap and itself), except a MuteUnits
	// cell, which is typically a handful (for example 512.3|MiB / |2|GiB).
	units := 0
	for _, col := range t.cols {
		if col.MuteUnits {
			units++
		}
	}
	spans := make([]Span, 0, 1+2*len(ranges)+4*units)
	add := func(start, end int, k SpanKind) {
		// ranges are offsets into the line before renderLine cut it, so an
		// offset can fall inside the cut's ellipsis: move it to the end of
		// that character, as RenderSpans would.
		start, end = runeBoundary(line, start), runeBoundary(line, end)
		if start >= end {
			return
		}
		if n := len(spans); n > 0 && spans[n-1].Kind == k && spans[n-1].End == start {
			spans[n-1].End = end
			return
		}
		spans = append(spans, Span{Start: start, End: end, Kind: k})
	}
	pos := 0
	for c, rg := range ranges {
		add(pos, rg.start, rowKind)
		pos = max(pos, rg.end)
		var col Column
		if c < len(t.cols) {
			col = t.cols[c]
		}
		k := KindNone
		if c < len(r.CellTones) {
			k = r.CellTones[c].kind()
		}
		switch {
		case k != KindNone:
			add(rg.start, rg.end, k)
		case col.Muted:
			add(rg.start, rg.end, KindStateDim)
		case col.MuteUnits:
			// The scanned text: up to the cell's end, or only the row's own
			// value when the cell holds a bar (see meterCells).
			text, end := min(max(rg.text, rg.start), rg.end, lineLen), min(rg.end, lineLen)
			if bars != nil && r.HasMeter && c < len(bars) && bars[c] > 0 && c < len(r.Cells) {
				end = min(end, text+len(Clean(r.Cells[c])))
			}
			if !strings.ContainsAny(line[text:end], "0123456789") {
				add(rg.start, rg.end, rowKind)
				break
			}
			add(rg.start, text, rowKind)
			// Bytes, not runes: digits and '.' are ASCII, and every byte of
			// a multi-byte rune is outside that set, so a rune is never
			// split between two runs.
			for i := text; i < end; {
				num := isNumByte(line[i])
				j := i + 1
				for j < end && isNumByte(line[j]) == num {
					j++
				}
				if num {
					add(i, j, rowKind)
				} else {
					add(i, j, KindStateDim)
				}
				i = j
			}
			add(end, rg.end, rowKind)
		default:
			add(rg.start, rg.end, rowKind)
		}
	}
	add(pos, lineLen, rowKind)
	return spans
}

// isNumByte reports whether b is part of a number's digits for MuteUnits:
// an ASCII digit or a decimal point.
func isNumByte(b byte) bool { return b >= '0' && b <= '9' || b == '.' }

// meterWidths returns the width of the bar drawn in each column this frame,
// given the rendered column widths ws, or nil if no column draws one. A
// Meter column draws a bar only when it is wider than its minimum width and
// at least minMeterWidth cells are left after its widest listed cell and
// the gap; this keeps every layout at the minimum widths bar-free whatever
// the cells hold.
func (t *Table) meterWidths(ws []int) []int {
	var bars []int
	for c, col := range t.cols {
		if !col.Meter || c >= len(ws) || c >= len(t.textMax) {
			continue
		}
		w := ws[c]
		barW := min(maxMeterWidth, w-t.textMax[c]-meterGap)
		if w <= max(col.Width, 1) || barW < minMeterWidth {
			continue
		}
		if bars == nil {
			bars = make([]int, len(t.cols))
		}
		bars[c] = barW
	}
	return bars
}

// meterCells returns r's cells with a bar drawn into each Meter column that
// has one this frame (bars, from meterWidths): the cleaned text padded to
// the column's widest listed cell, the gap, then the bar. It returns
// r.Cells itself when there is nothing to draw, and never modifies it.
func (t *Table) meterCells(r Row, bars []int) []string {
	if bars == nil || !r.HasMeter {
		return r.Cells
	}
	var cells []string
	for c, barW := range bars {
		if barW == 0 || c >= len(r.Cells) {
			continue
		}
		if cells == nil {
			cells = slices.Clone(r.Cells)
		}
		// textMax covers this row's cleaned cell, so Fit only pads.
		// renderLine cleans the result again, which is a no-op here.
		cells[c] = Fit(Clean(r.Cells[c]), t.textMax[c]) +
			strings.Repeat(" ", meterGap) + Bar(r.Meter, barW)
	}
	if cells == nil {
		return r.Cells
	}
	return cells
}

// gutter prepends the gutter to a rendered line: in cell 0 the selection
// marker on the selected row, in cell 1 the mark glyph on a marked row, and
// blanks otherwise. On the selected row, cell 1 starts the selection bar,
// with the glyph drawn over it. On a table narrower than the gutter, only
// the part of the gutter that fits is returned, so the selection marker wins
// over the glyph.
func (t *Table) gutter(line string, selected, marked bool) string {
	if t.width < gutterWidth {
		if selected {
			return Fit(Styles.SelectionMarker.Render(selectionMarker), t.width)
		}
		return strings.Repeat(" ", t.width)
	}
	switch {
	case selected && marked:
		// The glyph is its own span carrying the bar's background, so the
		// bar stays continuous into the line's span.
		return Styles.SelectionMarker.Render(selectionMarker) +
			Styles.MarkSelected.Render(markGlyph) + Styles.TableSelected.Render(line)
	case selected:
		return Styles.SelectionMarker.Render(selectionMarker) +
			Styles.TableSelected.Render(" "+line)
	case marked:
		return " " + Styles.Mark.Render(markGlyph) + line
	}
	return strings.Repeat(" ", gutterWidth) + line
}

// View renders the table into exactly its height (lines) and width (cells).
func (t *Table) View() string {
	if t.width <= 0 || t.height <= 0 {
		return ""
	}
	if t.filtering && t.height == 1 {
		// No room for the header: the input being typed in wins.
		return Fit(t.input.View(), t.width)
	}
	ws := t.widths()
	titles := make([]string, len(t.cols))
	for i, c := range t.cols {
		titles[i] = c.Title
	}
	lines := make([]string, 0, t.height)
	header, _ := t.renderLine(titles, ws)
	lines = append(lines, t.gutter(Styles.TableHeader.Render(header), false, false))

	bars := t.meterWidths(ws)
	body := t.bodyHeight()
	if len(t.visible) == 0 && body > 0 {
		lines = append(lines, t.emptyLines(body)...)
	}
	for i := t.offset; i < len(t.visible) && i < t.offset+body; i++ {
		r := t.visible[i]
		line, ranges := t.renderLine(t.meterCells(r, bars), ws)
		if i == t.cursor {
			// The selection bar is drawn over the untoned line: neither the
			// row's nor the cells' tones are shown on the selected row,
			// whose state stays readable from its text (for example a state
			// glyph).
			line = t.gutter(line, true, t.IsMarked(r.Key))
		} else {
			line = t.gutter(RenderSpans(line, t.rowSpans(r, line, ranges, bars)), false, t.IsMarked(r.Key))
		}
		lines = append(lines, line)
	}
	for len(lines) < t.height-boolInt(t.filtering) {
		lines = append(lines, strings.Repeat(" ", t.width))
	}
	if t.filtering {
		lines = append(lines, Fit(t.input.View(), t.width))
	}
	return strings.Join(lines[:min(len(lines), t.height)], "\n")
}

// emptyLines renders the body area of a table with no visible rows: the
// empty-list or no-match message, centered in body lines of the full table
// width. An empty-list hint's key is drawn as a keycap when the message
// fits; any other message, or a hint too wide for the table, is drawn as
// plain muted text truncated to the table width.
func (t *Table) emptyLines(body int) []string {
	var msg string
	// A whitespace-only filter is not applied (see refilter), so the list
	// is empty for the same reason as without one.
	if strings.TrimSpace(t.filter) != "" {
		msg = Styles.Empty.Render(Truncate(Clean("No rows match the filter "+Quote(t.filter)+"."), t.width))
	} else {
		msg = t.emptyHint()
	}
	placed := strings.Split(lipgloss.Place(t.width, body, lipgloss.Center, lipgloss.Center, msg), "\n")
	for i, l := range placed {
		placed[i] = Fit(l, t.width) // Place leaves the width alone if nothing is to be added
	}
	return placed
}

// emptyHint renders the empty-list message for the table width: before and
// after in Styles.Empty around key in Styles.FooterKey, or, when there is no
// key or the keycap version is wider than the table, the plain message
// truncated in Styles.Empty. A keycap cut in half would read as broken.
func (t *Table) emptyHint() string {
	before, key, after := Clean(t.emptyBefore), Clean(t.emptyKey), Clean(t.emptyAfter)
	// A blank key (Clean turns tabs and line breaks into spaces) would be an
	// empty keycap: draw the message as plain text instead.
	if strings.TrimSpace(key) != "" {
		keycap := Styles.FooterKey.Render(key)
		if ansi.StringWidth(before)+ansi.StringWidth(keycap)+ansi.StringWidth(after) <= t.width {
			return renderEmpty(before) + keycap + renderEmpty(after)
		}
	}
	return renderEmpty(Truncate(before+key+after, t.width))
}

// renderEmpty draws s in Styles.Empty, and an empty s as nothing rather
// than as a bare pair of escape sequences.
func renderEmpty(s string) string {
	if s == "" {
		return ""
	}
	return Styles.Empty.Render(s)
}

// kind returns the span kind an unselected row or cell of this tone is
// drawn in. ToneDefault and unknown tones are KindNone (unstyled).
func (tn Tone) kind() SpanKind {
	switch tn {
	case ToneGood:
		return KindStateGood
	case ToneWarn:
		return KindStateWarn
	case ToneDim:
		return KindStateDim
	case ToneBad:
		return KindStateBad
	default:
		return KindNone
	}
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// Quote wraps untrusted text in double quotes for display, cleaned and
// shortened so that a long value cannot push the message off screen.
func Quote(s string) string {
	return `"` + Truncate(Clean(s), 40) + `"`
}

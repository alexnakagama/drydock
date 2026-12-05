package components

import (
	"fmt"
	"math"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/alexnakagama/drydock/internal/ui/uitest"
)

// wrapped returns a pager of the given width and height that wraps lines
// taking rows[i] screen rows each.
func wrapped(width, height int, rows []int) *Pager {
	p := &Pager{}
	p.SetSize(width, height)
	p.SetTotal(len(rows))
	p.SetWrap(func(i int) int { return rows[i] })
	return p
}

// uniform returns n lines of r rows each.
func uniform(n, r int) []int {
	rows := make([]int, n)
	for i := range rows {
		rows[i] = r
	}
	return rows
}

func checkPos(t *testing.T, p *Pager, top, topRow int) {
	t.Helper()
	if p.Top() != top || p.TopRow() != topRow {
		t.Errorf("position = line %d row %d, want line %d row %d", p.Top(), p.TopRow(), top, topRow)
	}
}

func TestPagerWrapWheelScrollsRows(t *testing.T) {
	p := wrapped(10, 20, uniform(5, 10))
	p.Wheel(1, 0)
	checkPos(t, p, 0, 3) // one step is three rows, not three lines
	p.Wheel(3, 0)
	checkPos(t, p, 1, 2) // 3 + 9 = 12 rows: into the second line
	p.Wheel(-1, 0)
	checkPos(t, p, 0, 9)
	p.Wheel(-100, 0)
	checkPos(t, p, 0, 0)
	p.Wheel(0, 5)
	checkPos(t, p, 0, 0) // sideways steps do nothing
}

func TestPagerWrapKeys(t *testing.T) {
	p := wrapped(10, 5, uniform(4, 6)) // 24 rows
	for _, tc := range []struct {
		key     string
		top, tr int
	}{
		{"j", 0, 1}, {"pgdown", 1, 0}, {"pgup", 0, 1}, {"k", 0, 0}, {"k", 0, 0},
		{"G", 3, 1}, {"j", 3, 1}, {"g", 0, 0},
	} {
		if !p.Update(uitest.KeyPress(tc.key)) {
			t.Fatalf("%s not handled", tc.key)
		}
		checkPos(t, p, tc.top, tc.tr)
	}
	// The sideways keys are handled and do nothing.
	before := p.View(func(i int) string { return strings.Repeat("x", 60) })
	for _, k := range []string{"right", "right", "left"} {
		if !p.Update(uitest.KeyPress(k)) {
			t.Fatalf("%s not handled", k)
		}
	}
	if after := p.View(func(i int) string { return strings.Repeat("x", 60) }); after != before {
		t.Errorf("sideways keys changed the view:\n%s\n---\n%s", before, after)
	}
}

func TestPagerWrapBottomWithTallLastLine(t *testing.T) {
	p := wrapped(10, 20, []int{3, 3, 30})
	if p.AtBottom() {
		t.Error("at bottom at the start")
	}
	p.GotoBottom()
	checkPos(t, p, 2, 10) // the last row of the last line is the last row of the window
	if !p.AtBottom() {
		t.Error("not at bottom after GotoBottom")
	}
	p.ScrollBy(1000)
	checkPos(t, p, 2, 10) // cannot scroll past the last row
	p.ScrollBy(-1)
	if p.AtBottom() {
		t.Error("at bottom one row above the end")
	}
	checkPos(t, p, 2, 9)
}

func TestPagerWrapReachesLastRowOfLastLine(t *testing.T) {
	// The line-based maximum (total - height) would be 0 here.
	p := wrapped(10, 20, uniform(3, 30))
	p.ScrollBy(10_000)
	checkPos(t, p, 2, 10)
	if !p.AtBottom() {
		t.Error("not at bottom")
	}
	p.GotoTop()
	checkPos(t, p, 0, 0)
	if p.AtBottom() {
		t.Error("at bottom at the top of 90 rows")
	}
}

func TestPagerWrapFitsWindow(t *testing.T) {
	p := wrapped(10, 20, []int{2, 3, 4})
	p.ScrollBy(5)
	checkPos(t, p, 0, 0)
	if !p.AtBottom() {
		t.Error("everything fits, yet not at bottom")
	}
	p = wrapped(10, 20, nil)
	if !p.AtBottom() {
		t.Error("empty pager not at bottom")
	}
	checkPos(t, p, 0, 0)
}

func TestPagerWrapSeek(t *testing.T) {
	p := wrapped(10, 20, uniform(11, 10)) // 110 rows
	p.Seek(0)
	checkPos(t, p, 0, 0)
	p.Seek(1)
	checkPos(t, p, 9, 0) // the bottom position: 90 rows above the last 20
	if !p.AtBottom() {
		t.Error("Seek(1) not at bottom")
	}
	p.Seek(0.5)
	checkPos(t, p, 5, 0) // line round(0.5 × 10), at its first row
	p.Seek(0.95)         // line 10 would leave blank rows: clamped to the bottom
	checkPos(t, p, 9, 0)
	p.Seek(-3)
	checkPos(t, p, 0, 0)
}

func TestPagerWrapVisible(t *testing.T) {
	t.Run("whole lines between cut ones", func(t *testing.T) {
		// Line 101 cut at the top with its last row shown, lines 102 to 110
		// shown whole, and only the first row of line 111.
		p := wrapped(10, 30, uniform(500, 3))
		p.ScrollBy(100*3 + 2)
		checkPos(t, p, 100, 2)
		first, last, total := p.Visible()
		if first != 102 || last != 110 || total != 500 {
			t.Errorf("Visible() = %d, %d, %d; want 102, 110, 500", first, last, total)
		}
	})
	t.Run("one line taller than the window", func(t *testing.T) {
		rows := uniform(500, 1)
		rows[39] = 30
		p := wrapped(10, 20, rows)
		p.ScrollBy(39 + 2)
		checkPos(t, p, 39, 2)
		first, last, _ := p.Visible()
		if first != 40 || last != 40 {
			t.Errorf("Visible() = %d, %d; want 40, 40", first, last)
		}
	})
	t.Run("end of the output", func(t *testing.T) {
		rows := uniform(500, 3)
		p := wrapped(10, 20, rows)
		p.GotoBottom()
		first, last, total := p.Visible()
		if last != 500 || total != 500 || first < 490 {
			t.Errorf("Visible() = %d, %d, %d; want last 500 of 500", first, last, total)
		}
		if !p.AtBottom() {
			t.Error("not at bottom")
		}
	})
	t.Run("cut at both ends has no whole line", func(t *testing.T) {
		p := wrapped(10, 10, []int{8, 8, 8})
		p.ScrollBy(4)
		first, last, _ := p.Visible()
		if first != 1 || last != 1 {
			t.Errorf("Visible() = %d, %d; want the top line, 1, 1", first, last)
		}
	})
	t.Run("empty", func(t *testing.T) {
		p := wrapped(10, 10, nil)
		if first, last, total := p.Visible(); last >= first || total != 0 {
			t.Errorf("Visible() = %d, %d, %d on an empty pager", first, last, total)
		}
	})
}

func TestPagerWrapSetWrapResetsSideways(t *testing.T) {
	var p Pager
	p.SetSize(5, 2)
	p.SetTotal(2)
	p.SetContentWidth(20)
	p.Update(uitest.KeyPress("right"))
	p.Update(uitest.KeyPress("right"))
	lines := []string{"abcdefghijklmnopqrst", "uv"}
	p.SetWrap(func(i int) int { return len(WrapBreaks(lines[i], 5)) })
	if got := p.View(func(i int) string { return lines[i] }); got != "abcde\nfghij" {
		t.Errorf("wrapped view after a sideways offset = %q", got)
	}
	p.SetWrap(nil) // the offset was reset, not just ignored
	if got := p.View(func(i int) string { return lines[i] }); got != "abcd…\nuv   " {
		t.Errorf("view after turning wrap off = %q", got)
	}
}

func TestPagerWrapRender(t *testing.T) {
	lines := []string{"short", "aaaaaaaaaabbbbbbbbbbcccccccccc", "世世世世世", "end"}
	p := &Pager{}
	p.SetSize(10, 4)
	p.SetTotal(len(lines))
	p.SetWrap(func(i int) int { return len(WrapBreaks(lines[i], 10)) })
	get := func(i int) string { return lines[i] }
	want := "short     \naaaaaaaaaa\nbbbbbbbbbb\ncccccccccc"
	if got := p.View(get); got != want {
		t.Errorf("view =\n%q\nwant\n%q", got, want)
	}
	p.ScrollBy(2) // starts in the middle of the long line, and ends at the last line
	want = "bbbbbbbbbb\ncccccccccc\n世世世世世\nend       "
	if got := p.View(get); got != want {
		t.Errorf("view after scrolling =\n%q\nwant\n%q", got, want)
	}
	// A wide character that does not fit starts the next row; the row it
	// leaves is padded.
	narrow := []string{"abc世def"}
	q := wrapped(4, 3, []int{3})
	if got := q.View(func(i int) string { return narrow[i] }); got != "abc \n世de\nf   " {
		t.Errorf("wide character at the edge: %q", got)
	}
}

func TestPagerWrapStyledRowsKeepStyling(t *testing.T) {
	text := "abcdefghij"
	spans := []Span{{Start: 3, End: 8, Kind: KindMatch}} // crosses the row edge at 5
	p := wrapped(5, 2, []int{2})
	got := p.ViewStyled(func(int) (string, []Span) { return text, spans })
	rows := strings.Split(got, "\n")
	if len(rows) != 2 || ansi.Strip(rows[0]) != "abcde" || ansi.Strip(rows[1]) != "fghij" {
		t.Fatalf("rows = %q", rows)
	}
	match, _, _ := strings.Cut(KindMatch.style().Render("x"), "x")
	if got := leadingStyle(rows[1]); got != match {
		t.Errorf("second row starts in style %q, want the match style %q: %q", got, match, rows[1])
	}
	for i, r := range rows {
		if last := strings.LastIndex(r, "\x1b["); last >= 0 && !strings.HasPrefix(r[last:], "\x1b[m") {
			t.Errorf("row %d %q leaves a style open", i, r)
		}
	}
}

func TestPagerShiftLines(t *testing.T) {
	// The view's real order: shift, then SetTotal, with row counts that
	// already refer to the new lines and panic past them.
	lines := uniform(20, 5)
	p := wrapped(10, 10, lines)
	p.SetWrap(func(i int) int { return lines[i] }) // panics for i >= len(lines)
	p.ScrollBy(5*8 + 3)
	checkPos(t, p, 8, 3)
	lines = lines[:17] // three lines dropped from the front
	p.ShiftLines(-3)
	p.SetTotal(len(lines))
	checkPos(t, p, 5, 3)
	lines = lines[:7]
	p.ShiftLines(-10) // the top line itself was dropped
	p.SetTotal(len(lines))
	checkPos(t, p, 0, 0)

	var q Pager // without wrapping it is ScrollBy
	q.SetSize(10, 3)
	q.SetTotal(20)
	q.ScrollBy(8)
	q.ShiftLines(-3)
	if q.Top() != 5 {
		t.Errorf("non-wrap ShiftLines: top = %d, want 5", q.Top())
	}
}

func TestPagerWrapEmptyAndExtremes(t *testing.T) {
	p := wrapped(10, 5, nil)
	p.Seek(0.5)
	p.Wheel(3, 3)
	p.ScrollBy(-1)
	checkPos(t, p, 0, 0)
	q := wrapped(10, 5, uniform(5, 4))
	q.ScrollBy(10)
	q.ScrollBy(math.MinInt)
	checkPos(t, q, 0, 0)
	q.ScrollBy(math.MaxInt)
	if !q.AtBottom() {
		t.Error("not at bottom after a huge scroll")
	}
}

func TestPagerWrapResize(t *testing.T) {
	rows := []int{4, 4, 4}
	p := wrapped(10, 4, rows)
	p.ScrollBy(7)
	checkPos(t, p, 1, 3)
	rows[1] = 2 // a wider terminal: the line has fewer rows
	p.SetSize(20, 4)
	checkPos(t, p, 1, 1) // topRow clamped to the last row of the line
	rows[0], rows[1], rows[2] = 1, 1, 1
	p.SetContentWidth(5)
	checkPos(t, p, 0, 0) // three rows fit a window of four
	if !p.AtBottom() {
		t.Error("not at bottom when everything fits")
	}
	p.SetTotal(0)
	checkPos(t, p, 0, 0)
}

func TestPagerWrapShowLine(t *testing.T) {
	rows := uniform(100, 3)
	rows[60] = 40
	p := wrapped(10, 30, rows)
	p.ShowLine(5) // whole line in the window: nothing moves
	checkPos(t, p, 0, 0)
	p.ShowLine(50) // below: its first row goes a third of the window (10 rows) down
	checkPos(t, p, 46, 2)
	p.ShowLine(50) // now shown
	checkPos(t, p, 46, 2)
	p.ShowLine(47)
	checkPos(t, p, 46, 2)
	p.ShowLine(46) // at the top but with its first row cut off
	checkPos(t, p, 42, 2)
	p.ShowLine(3) // above: the start of the lines is as far up as it goes
	checkPos(t, p, 0, 0)
	p.ScrollBy(1)
	p.ShowLine(0) // the first row is cut off
	checkPos(t, p, 0, 0)
	p.ShowLine(60) // taller than the window: scrolled to, and stable
	checkPos(t, p, 56, 2)
	p.ShowLine(60)
	checkPos(t, p, 56, 2)
	p.ShowLine(1_000_000) // out of range counts as the last line
	if !p.AtBottom() {
		t.Errorf("last line not shown: line %d row %d", p.Top(), p.TopRow())
	}
	p.ShowLine(-4)
	checkPos(t, p, 0, 0)
}

// Wrap mode keeps a position equal to a row offset into the flat list of rows:
// compare every move with that model.
func TestPagerWrapMatchesFlatRowModel(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	for round := range 200 {
		n := 1 + rng.IntN(12)
		rows := make([]int, n)
		starts := make([]int, n+1)
		for i := range rows {
			rows[i] = 1 + rng.IntN(9)
			starts[i+1] = starts[i] + rows[i]
		}
		h := 1 + rng.IntN(12)
		p := wrapped(10, h, rows)
		maxOff := max(starts[n]-h, 0)
		off := 0
		for step := range 40 {
			var op string
			switch rng.IntN(5) {
			case 0:
				d := rng.IntN(41) - 20
				p.ScrollBy(d)
				off += d
				op = fmt.Sprintf("ScrollBy(%d)", d)
			case 1:
				d := rng.IntN(9) - 4
				p.Wheel(d, 0)
				off += d * wheelStep
				op = fmt.Sprintf("Wheel(%d)", d)
			case 2:
				p.GotoBottom()
				off = maxOff
				op = "GotoBottom"
			case 3:
				p.GotoTop()
				off = 0
				op = "GotoTop"
			case 4:
				f := rng.Float64()
				p.Seek(f)
				l := min(int(f*float64(n-1)+0.5), n-1)
				off = starts[l]
				op = fmt.Sprintf("Seek(%.2f)", f)
			}
			off = min(max(off, 0), maxOff)
			got := starts[p.Top()] + p.TopRow()
			if got != off {
				t.Fatalf("round %d step %d after %s (rows %v, h %d): offset %d, want %d", round, step, op, rows, h, got, off)
			}
			if want := off == maxOff; p.AtBottom() != want {
				t.Fatalf("round %d step %d after %s: AtBottom = %v, want %v", round, step, op, p.AtBottom(), want)
			}
		}
	}
}

func TestPagerWrapZeroHeight(t *testing.T) {
	p := wrapped(10, 0, uniform(3, 4))
	p.ScrollBy(5)
	p.GotoBottom()
	p.ShowLine(1)
	p.Visible()
	if got := p.View(func(int) string { return "x" }); got != "" {
		t.Errorf("view of a 0-row window = %q", got)
	}
}

// BenchmarkWrapPager renders and pages a 30-row window over 16 KiB lines of
// wide characters at 80 columns: the slow path of the logs view's row count,
// which walks every cluster of a line that is not plain ASCII.
func BenchmarkWrapPager(b *testing.B) {
	const (
		width, height = 80, 30
		nLines        = 200
	)
	// 16 KiB of text: a few ASCII characters, then CJK ones (3 bytes, 2 cells).
	unit := "level=info msg=进行中的请求处理 "
	line := strings.Repeat(unit, 16<<10/len(unit))
	lines := make([]string, nLines)
	for i := range lines {
		lines[i] = fmt.Sprintf("%05d %s", i, line)
	}
	p := &Pager{}
	p.SetSize(width, height)
	p.SetTotal(nLines)
	p.SetWrap(func(i int) int { return len(WrapBreaks(lines[i], width)) })
	get := func(i int) string { return lines[i] }
	b.ResetTimer()
	for range b.N {
		p.ScrollBy(height) // a page down, then draw it
		if p.AtBottom() {
			p.GotoTop()
		}
		_ = p.View(get)
	}
}

// SetTop makes a line the first shown, with its first row, wrapping or not.
func TestPagerSetTop(t *testing.T) {
	var p Pager
	p.SetSize(10, 3)
	p.SetTotal(20)
	p.SetTop(5)
	if p.Top() != 5 {
		t.Errorf("Top = %d, want 5", p.Top())
	}
	p.SetTop(100)
	if p.Top() != 17 || !p.AtBottom() {
		t.Errorf("past the end: Top = %d, at bottom %v; want 17, true", p.Top(), p.AtBottom())
	}
	p.SetTop(-4)
	if p.Top() != 0 {
		t.Errorf("before the start: Top = %d, want 0", p.Top())
	}
	// Wrapping: lines of 4 rows. The first row of the line is shown, not a
	// row of an earlier line or the middle of this one.
	p.SetWrap(func(int) int { return 4 })
	p.SetTop(6)
	p.ScrollBy(2)
	if p.Top() != 6 || p.TopRow() != 2 {
		t.Fatalf("setup: line %d row %d, want line 6 row 2", p.Top(), p.TopRow())
	}
	p.SetTop(8)
	if p.Top() != 8 || p.TopRow() != 0 {
		t.Errorf("SetTop(8): line %d row %d, want line 8 row 0", p.Top(), p.TopRow())
	}
	p.SetTop(1000)
	if p.Top() != 19 || p.TopRow() != 0 {
		t.Errorf("SetTop past the end: line %d row %d, want the last line, row 0", p.Top(), p.TopRow())
	}
}

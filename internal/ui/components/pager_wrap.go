package components

import (
	"math"

	"github.com/charmbracelet/x/ansi"
)

// Wrap mode addresses the window by (line, row): the first visible row is
// row topRow of line top. Every walk below is bounded by the window height
// (or, for a scroll, by the distance scrolled), never by the number of lines.

// rowsOf returns how many screen rows line i takes.
func (p *Pager) rowsOf(i int) int { return max(p.wrap(i), 1) }

// wrapHeight is the window height wrap mode works with: a window with no rows
// behaves like one of one row, so that the positions stay well defined.
func (p *Pager) wrapHeight() int { return max(p.height, 1) }

// rowsFromTop counts the rows from (top, topRow) to the end of the lines,
// stopping as soon as the count exceeds limit, so the result is the count
// when it is at most limit and some larger number otherwise.
func (p *Pager) rowsFromTop(limit int) int {
	if p.total == 0 {
		return 0
	}
	n := p.rowsOf(p.top) - p.topRow
	for i := p.top + 1; i < p.total && n <= limit; i++ {
		n += p.rowsOf(i)
	}
	return n
}

// wrapBottom returns the position that puts the last row of the last line at
// the bottom of the window, or (0, 0) when all the rows fit.
func (p *Pager) wrapBottom() (line, row int) {
	need := p.wrapHeight()
	for i := p.total - 1; i >= 0; i-- {
		r := p.rowsOf(i)
		if r >= need {
			return i, r - need
		}
		need -= r
	}
	return 0, 0
}

// clampWrap keeps (top, topRow) on a row that exists and not below the bottom
// position, and the sideways scroll at 0.
func (p *Pager) clampWrap() {
	p.left = 0
	if p.total == 0 {
		p.top, p.topRow = 0, 0
		return
	}
	p.top = min(max(p.top, 0), p.total-1)
	p.topRow = min(max(p.topRow, 0), p.rowsOf(p.top)-1)
	// The line-based maximum (total - height) is wrong when lines take
	// several rows. Only when fewer rows than the window is tall lie below
	// the top is the position past the bottom one.
	if h := p.wrapHeight(); p.rowsFromTop(h) < h {
		p.top, p.topRow = p.wrapBottom()
	}
}

// scrollRows moves the top of the window by delta rows (up if negative),
// walking line by line. The position must be a valid one, though it may be
// below the bottom position (ShowLine starts a walk there): the result is
// clamped.
func (p *Pager) scrollRows(delta int) {
	if p.total == 0 {
		return
	}
	delta = min(max(delta, -math.MaxInt32), math.MaxInt32) // -delta cannot overflow
	switch {
	case delta > 0:
		for rem := delta; rem > 0; {
			r := p.rowsOf(p.top) - p.topRow
			if rem < r {
				p.topRow += rem
				break
			}
			if p.top == p.total-1 { // already on the last row
				p.topRow = p.rowsOf(p.top) - 1
				break
			}
			rem -= r
			p.top++
			p.topRow = 0
		}
	case delta < 0:
		for rem := -delta; rem > 0; {
			if rem <= p.topRow {
				p.topRow -= rem
				break
			}
			rem -= p.topRow
			if p.top == 0 {
				p.topRow = 0
				break
			}
			p.top--
			p.topRow = p.rowsOf(p.top) // one past the last row: rem >= 1 steps back into it
		}
	}
	p.clampWrap()
}

// wrapVisible returns the 1-based numbers of the first and last lines shown
// whole (first and last row both in the window), or of the top line for both
// when no line is.
func (p *Pager) wrapVisible() (first, last int) {
	if p.total == 0 {
		return 1, 0
	}
	h := p.wrapHeight()
	first, last = -1, -1
	used := 0
	for i := p.top; i < p.total && used < h; i++ {
		r := p.rowsOf(i)
		if i == p.top {
			r -= p.topRow
		}
		if used+r > h {
			break // cut at the bottom
		}
		used += r
		if i == p.top && p.topRow > 0 {
			continue // cut at the top
		}
		if first < 0 {
			first = i
		}
		last = i
	}
	if first < 0 {
		first, last = p.top, p.top
	}
	return first + 1, last + 1
}

// wrapShowLine is ShowLine while wrapping: a line counts as shown when all its
// rows are in the window, or when it is the top line, starting with its first
// row. Otherwise (a line cut at either end, or taller than the window and not
// at the top) its first row goes about a third of the way down the window, as
// far as the ends of the lines allow.
func (p *Pager) wrapShowLine(i int) {
	h := p.wrapHeight()
	r := p.rowsOf(i)
	switch {
	case i < p.top, i == p.top && p.topRow > 0:
		// above the window, or its first row is
	case i == p.top:
		return
	default:
		before := p.rowsOf(p.top) - p.topRow
		for j := p.top + 1; j < i && before < h; j++ {
			before += p.rowsOf(j)
		}
		if before+r <= h {
			return
		}
	}
	p.top, p.topRow = i, 0
	p.scrollRows(-(h / 3))
}

// renderWrapped appends the rows of the window to out.
func (p *Pager) renderWrapped(out []string, line func(i int) (plain, styled string)) []string {
	row := p.topRow
	for i := p.top; i < p.total && len(out) < p.height; i++ {
		plain, styled := line(i)
		breaks := WrapBreaks(plain, p.width)
		if len(breaks) == 1 {
			out = append(out, Fit(styled, p.width))
		} else {
			for k := row; k < len(breaks) && len(out) < p.height; k++ {
				end := math.MaxInt32
				if k+1 < len(breaks) {
					end = breaks[k+1]
				}
				out = append(out, Fit(ansi.Cut(styled, breaks[k], end), p.width))
			}
		}
		row = 0
	}
	return out
}

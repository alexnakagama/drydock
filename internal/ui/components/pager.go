package components

import (
	"math"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/alexnakagama/drydock/internal/ui/keys"
)

// horizontalStep is how many cells one left/right key press scrolls.
const horizontalStep = 8

// wheelStep is how many lines one mouse wheel step scrolls.
const wheelStep = 3

// Pager is the scroll state of a window over a list of text lines. It does
// not own the lines: the view that embeds it reports how many there are
// (SetTotal) and how wide the widest is (SetContentWidth), and supplies
// them when rendering, so a view can keep its lines in whatever structure
// suits it (a slice, a ring buffer, a filtered index). Lines must be plain
// and display-safe; styling is supplied as spans (see ViewStyled).
//
// The zero value is an empty pager of size 0x0.
type Pager struct {
	width, height int
	total         int // number of lines
	contentWidth  int // widest line, in cells
	top           int // index of the first visible line
	left          int // horizontal scroll, in cells

	// Wrap mode (see SetWrap): wrap reports how many screen rows a line
	// takes, and topRow is the first visible row of line top.
	wrap   func(i int) int
	topRow int
}

// SetSize sets the window size.
func (p *Pager) SetSize(width, height int) {
	p.width, p.height = max(width, 0), max(height, 0)
	p.clamp()
}

// Height returns the window height in lines.
func (p *Pager) Height() int { return p.height }

// SetTotal sets the number of lines, keeping the scroll position when
// possible.
func (p *Pager) SetTotal(n int) {
	p.total = max(n, 0)
	p.clamp()
}

// SetContentWidth sets the width of the widest line, which bounds
// horizontal scrolling.
func (p *Pager) SetContentWidth(w int) {
	p.contentWidth = max(w, 0)
	p.clamp()
}

// Top returns the index of the first visible line.
func (p *Pager) Top() int { return p.top }

// TopRow returns the first visible row of the line at Top: always 0 unless
// the pager wraps (see SetWrap).
func (p *Pager) TopRow() int { return p.topRow }

// ScrollBy scrolls down by delta lines (up if negative); while wrapping, by
// delta screen rows.
func (p *Pager) ScrollBy(delta int) {
	if p.wrap != nil {
		p.scrollRows(delta)
		return
	}
	p.top += delta
	p.clamp()
}

// ShiftLines moves the window by delta whole lines (down if positive) for a
// view whose lines were added or dropped at the front: unlike ScrollBy it
// keeps the row shown within the top line when wrapping, and shows the first
// row of the new top line when the top line itself went away. Without
// wrapping it is ScrollBy.
//
// While wrapping it does not clamp, because the lines the row counts refer to
// are already the new ones while the pager still has the old total: call it
// before SetTotal, which clamps.
func (p *Pager) ShiftLines(delta int) {
	if p.wrap == nil {
		p.ScrollBy(delta)
		return
	}
	p.top += delta
	if p.top < 0 {
		p.top, p.topRow = 0, 0
	}
}

// SetTop makes line i the first line shown, starting with its first row, as
// far as the ends of the lines allow. An index outside the lines is clamped.
func (p *Pager) SetTop(i int) {
	p.top, p.topRow = i, 0
	p.clamp()
}

// GotoTop scrolls to the first line.
func (p *Pager) GotoTop() {
	p.top, p.topRow = 0, 0
	p.clamp()
}

// GotoBottom scrolls so that the last line is at the bottom of the window:
// while wrapping, so that the last row of the last line is.
func (p *Pager) GotoBottom() {
	if p.wrap != nil {
		p.top, p.topRow = p.wrapBottom()
		p.clamp()
		return
	}
	p.top = p.maxTop()
	p.clamp()
}

// SetWrap turns wrapping on or off. rows(i) must return how many screen rows
// line i takes at the current window width (at least 1; less counts as 1),
// and agree with WrapBreaks for the width of the window, which is how the
// lines are drawn. nil turns wrapping off. Wrapping scrolls by screen rows
// and ignores the sideways scroll, which it resets; either way the first
// visible line stays and its first row is shown.
func (p *Pager) SetWrap(rows func(i int) int) {
	p.wrap = rows
	p.left, p.topRow = 0, 0
	p.clamp()
}

// Wrapping reports whether the pager wraps lines (see SetWrap).
func (p *Pager) Wrapping() bool { return p.wrap != nil }

// ShowLine scrolls so that line i is in the window: it does nothing when the
// line is already shown, and otherwise puts it about a third of the way down
// the window, as far as the ends of the lines allow. An index outside the
// lines is clamped to them.
func (p *Pager) ShowLine(i int) {
	if p.total == 0 {
		return
	}
	i = min(max(i, 0), p.total-1)
	if p.wrap != nil {
		p.wrapShowLine(i)
		return
	}
	if i >= p.top && i < p.top+p.height {
		return
	}
	p.top = i - p.height/3
	p.clamp()
}

// Wheel scrolls by mouse wheel steps: dy steps of wheelStep lines down (up
// when negative) and dx steps of horizontalStep cells right (left when
// negative), as one press of the left or right key scrolls per step. The
// window never scrolls past either end of the lines or of the widest line.
func (p *Pager) Wheel(dy, dx int) {
	if p.wrap != nil {
		// Screen rows, and nothing sideways. Bound the steps so that the
		// product cannot overflow: the walk ends at the last row anyway.
		const most = math.MaxInt32 / wheelStep
		p.scrollRows(min(max(dy, -most), most) * wheelStep)
		return
	}
	// Bound the steps first so that the products cannot overflow: no more
	// steps are ever needed than there are lines or cells to scroll.
	dy = min(max(dy, -p.total), p.total)
	dx = min(max(dx, -p.contentWidth), p.contentWidth)
	p.top += dy * wheelStep
	p.left += dx * horizontalStep
	p.clamp()
}

// Seek scrolls to fraction f of the vertical scroll range: the first line
// shown is round(f × maxTop), so 0 shows the first line at the top and 1
// the last line at the bottom. f is clamped to [0, 1], and NaN counts as 0.
// With every line fitting the window it does nothing.
func (p *Pager) Seek(f float64) {
	if p.wrap != nil {
		// By lines, like the scrollbar, which counts lines.
		if clampFraction(f) >= 1 {
			p.GotoBottom()
			return
		}
		p.top = int(math.Round(clampFraction(f) * float64(max(p.total-1, 0))))
		p.topRow = 0
		p.clamp()
		return
	}
	p.top = int(math.Round(clampFraction(f) * float64(p.maxTop())))
	p.clamp()
}

// clampFraction clamps f to [0, 1], mapping NaN to 0, for the Seek methods.
func clampFraction(f float64) float64 {
	if math.IsNaN(f) {
		return 0
	}
	return min(max(f, 0), 1)
}

// Visible returns the 1-based numbers of the first and last lines in the
// window and the number of lines. The window can be empty (no lines, or a
// window 0 lines tall): first is then still top+1 but last is less than
// first, so callers must check last >= first before showing the range.
func (p *Pager) Visible() (first, last, total int) {
	if p.wrap != nil {
		first, last = p.wrapVisible()
		return first, last, p.total
	}
	return p.top + 1, min(p.top+p.height, p.total), p.total
}

// AtBottom reports whether the last line is visible.
func (p *Pager) AtBottom() bool {
	if p.wrap != nil {
		h := p.wrapHeight()
		return p.rowsFromTop(h) <= h
	}
	return p.top >= p.maxTop()
}

// Update handles the scrolling keys (see keys.Pager) and reports whether
// msg was one of them.
func (p *Pager) Update(msg tea.KeyPressMsg) bool {
	km := keys.Pager
	page := max(p.height, 1)
	switch {
	case key.Matches(msg, km.Up):
		p.ScrollBy(-1)
	case key.Matches(msg, km.Down):
		p.ScrollBy(1)
	case key.Matches(msg, km.Top):
		p.GotoTop()
	case key.Matches(msg, km.Bottom):
		p.GotoBottom()
	case key.Matches(msg, km.PageUp):
		p.ScrollBy(-page)
	case key.Matches(msg, km.PageDown):
		p.ScrollBy(page)
	case key.Matches(msg, km.Left):
		p.left -= horizontalStep // no effect while wrapping: clamp resets it
		p.clamp()
	case key.Matches(msg, km.Right):
		p.left += horizontalStep
		p.clamp()
	default:
		return false
	}
	return true
}

func (p *Pager) maxTop() int { return max(p.total-p.height, 0) }

func (p *Pager) clamp() {
	if p.wrap != nil {
		p.clampWrap()
		return
	}
	p.topRow = 0
	p.top = min(max(p.top, 0), p.maxTop())
	p.left = min(max(p.left, 0), max(p.contentWidth-p.width, 0))
}

// View renders the visible lines into exactly the window size. line returns
// the line at an index in [0, total). Lines must be plain and display-safe
// (see Clean): they hold no ANSI sequences. Use ViewStyled to supply styling
// as spans.
func (p *Pager) View(line func(i int) string) string {
	return p.render(func(i int) (string, string) {
		l := line(i)
		return l, l
	})
}

// ViewStyled is View for styled lines: line returns the plain, display-safe
// text of a line and the spans that style it (see RenderSpans). Styling is
// applied before the horizontal cut, so a span that starts left of the
// window keeps its style in the visible part, and the text shown is exactly
// what View shows for the same plain lines. The content width set with
// SetContentWidth is still that of the plain text.
func (p *Pager) ViewStyled(line func(i int) (string, []Span)) string {
	return p.render(func(i int) (string, string) {
		text, spans := line(i)
		return text, RenderSpans(text, spans)
	})
}

// render draws the window. line returns a line's plain text and the same
// text with the ANSI styling it gets (the two are equal for unstyled lines).
func (p *Pager) render(line func(i int) (plain, styled string)) string {
	if p.width <= 0 || p.height <= 0 {
		return ""
	}
	out := make([]string, 0, p.height)
	if p.wrap != nil {
		out = p.renderWrapped(out, line)
	} else {
		for i := p.top; i < p.total && len(out) < p.height; i++ {
			_, l := line(i)
			if p.left > 0 {
				l = ansi.Cut(l, p.left, p.left+p.width)
			}
			out = append(out, Fit(l, p.width))
		}
	}
	blank := strings.Repeat(" ", p.width)
	for len(out) < p.height {
		out = append(out, blank)
	}
	return strings.Join(out, "\n")
}

package components

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/alexnakagama/drydock/internal/ui/uitest"
)

func TestPagerScrolling(t *testing.T) {
	var p Pager
	p.SetSize(10, 3)
	p.SetTotal(10)
	line := func(i int) string { return fmt.Sprintf("line %d", i) }
	first := func() string { return strings.TrimSpace(strings.SplitN(p.View(line), "\n", 2)[0]) }

	if first() != "line 0" || p.AtBottom() {
		t.Fatalf("initial first line %q, at bottom %v", first(), p.AtBottom())
	}
	for _, step := range []struct {
		key  string
		want string
	}{
		{"j", "line 1"}, {"G", "line 7"}, {"j", "line 7"}, {"k", "line 6"},
		{"g", "line 0"}, {"k", "line 0"}, {"pgdown", "line 3"}, {"pgup", "line 0"},
	} {
		if !p.Update(uitest.KeyPress(step.key)) {
			t.Fatalf("%s not handled", step.key)
		}
		if got := first(); got != step.want {
			t.Errorf("after %s first line = %q, want %q", step.key, got, step.want)
		}
	}
	if p.Update(uitest.KeyPress("x")) {
		t.Error("x handled")
	}
	p.GotoBottom()
	if !p.AtBottom() {
		t.Error("GotoBottom not at bottom")
	}
	// Fewer lines than the window: always at the bottom, padded.
	p.SetTotal(1)
	if !p.AtBottom() || p.Top() != 0 {
		t.Errorf("short content: top %d", p.Top())
	}
	if got := p.View(line); len(strings.Split(got, "\n")) != 3 {
		t.Errorf("View has %d lines, want 3", len(strings.Split(got, "\n")))
	}
}

func TestPagerHorizontalScroll(t *testing.T) {
	var p Pager
	p.SetSize(5, 1)
	p.SetTotal(1)
	p.SetContentWidth(20)
	line := func(int) string { return "abcdefghijklmnopqrst" }
	p.Update(uitest.KeyPress("right"))
	if got := p.View(line); got != "ijklm" {
		t.Errorf("after right = %q", got)
	}
	for range 5 {
		p.Update(uitest.KeyPress("right"))
	}
	if got := p.View(line); got != "pqrst" {
		t.Errorf("scrolled past the end: %q", got)
	}
	p.Update(uitest.KeyPress("left"))
	p.Update(uitest.KeyPress("left"))
	p.Update(uitest.KeyPress("left"))
	if got := p.View(line); got != "abcd…" { // cut lines end with an ellipsis
		t.Errorf("after left = %q", got)
	}
}

func TestPagerZeroSize(t *testing.T) {
	var p Pager
	p.SetTotal(5)
	if p.View(func(int) string { return "x" }) != "" {
		t.Error("zero-size pager rendered something")
	}
}

func TestPagerViewStyled(t *testing.T) {
	// Each line has a string span crossing both window edges once scrolled,
	// and wide characters that the cut can split.
	lines := []string{
		`  "Image": "nginx:1.27-alpine-long-value",`,
		`  "Name": "中文中文中文中文中文",`,
		`  "x": 1`,
	}
	spans := func(i int) []Span {
		l := lines[i]
		colon := strings.Index(l, ":")
		end := len(l)
		if strings.HasSuffix(l, ",") {
			end--
		}
		return []Span{
			{2, colon, KindJSONKey},
			{colon, colon + 1, KindJSONPunct},
			{colon + 2, end, KindJSONString},
		}
	}
	plain := func(i int) string { return lines[i] }
	styled := func(i int) (string, []Span) { return lines[i], spans(i) }
	sgr := func(k SpanKind) string {
		s, _, _ := strings.Cut(k.style().Render("x"), "x")
		return s
	}

	for _, size := range []struct{ width, left int }{
		{80, 0}, {12, 0}, {12, 13}, {12, 14}, {12, 15}, {7, 18}, {5, 30},
	} {
		var p Pager
		p.SetSize(size.width, len(lines))
		p.SetTotal(len(lines))
		p.SetContentWidth(ansi.StringWidth(lines[0]))
		p.left = size.left
		p.clamp()

		want := p.View(plain)
		got := p.ViewStyled(styled)
		if s := ansi.Strip(got); s != want {
			t.Errorf("width %d left %d: stripped\n%q\nwant\n%q", size.width, p.left, s, want)
		}
		for i, l := range strings.Split(got, "\n") {
			if w := ansi.StringWidth(l); w != size.width {
				t.Errorf("width %d left %d line %d: %d cells", size.width, p.left, i, w)
			}
			// A line cut inside the string span starts in that span's style.
			if sp := spans(i)[2]; p.left > ansi.StringWidth(lines[i][:sp.Start]) && p.left < ansi.StringWidth(lines[i][:sp.End]) {
				if got := leadingStyle(l); got != sgr(KindJSONString) {
					t.Errorf("width %d left %d line %d: %q starts in style %q, want the string style", size.width, p.left, i, l, got)
				}
			}
			// Styling never leaks past the end of a line.
			if last := strings.LastIndex(l, "\x1b["); last >= 0 && !strings.HasPrefix(l[last:], "\x1b[m") {
				t.Errorf("width %d left %d line %d: %q leaves a style open", size.width, p.left, i, l)
			}
		}
	}
}

// leadingStyle returns the last escape sequence before the first printable
// character of l: the style that character is drawn in. ansi.Cut keeps the
// sequences of spans left of the cut, which are already closed.
func leadingStyle(l string) string {
	last := ""
	for strings.HasPrefix(l, "\x1b[") {
		end := strings.IndexByte(l, 'm')
		if end < 0 {
			break
		}
		last, l = l[:end+1], l[end+1:]
	}
	return last
}

func TestPagerVisible(t *testing.T) {
	for _, tc := range []struct {
		name                 string
		height, total, top   int
		first, last, wantTot int
	}{
		{"top of a long buffer", 12, 40, 0, 1, 12, 40},
		{"middle", 12, 40, 12, 13, 24, 40},
		{"bottom", 12, 40, 28, 29, 40, 40},
		{"scrolled past the bottom is clamped", 12, 40, 99, 29, 40, 40},
		{"shorter than the height", 12, 8, 0, 1, 8, 8},
		{"empty", 12, 0, 0, 1, 0, 0},
		{"zero height", 0, 40, 0, 1, 0, 40},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var p Pager
			p.SetSize(20, tc.height)
			p.SetTotal(tc.total)
			p.ScrollBy(tc.top)
			first, last, total := p.Visible()
			if first != tc.first || last != tc.last || total != tc.wantTot {
				t.Errorf("Visible() = %d, %d, %d; want %d, %d, %d", first, last, total, tc.first, tc.last, tc.wantTot)
			}
		})
	}
}

// checkVisible fails unless the pager shows lines first to last (1-based).
func checkVisible(t *testing.T, p *Pager, first, last int) {
	t.Helper()
	if f, l, _ := p.Visible(); f != first || l != last {
		t.Errorf("shows lines %d–%d, want %d–%d", f, l, first, last)
	}
}

func TestPagerWheel(t *testing.T) {
	var p Pager
	p.SetSize(40, 20)
	p.SetTotal(100)

	p.Wheel(1, 0)
	checkVisible(t, &p, 4, 23)
	p.Wheel(-1, 0)
	checkVisible(t, &p, 1, 20)
	p.Wheel(-1, 0) // clamped at the top
	checkVisible(t, &p, 1, 20)

	p.ScrollBy(1)
	checkVisible(t, &p, 2, 21)
	p.Wheel(-1, 0) // three lines up, clamped at the first line
	checkVisible(t, &p, 1, 20)

	p.Wheel(2, 0)
	checkVisible(t, &p, 7, 26)
	p.Wheel(100, 0) // clamped at the bottom
	checkVisible(t, &p, 81, 100)
	if !p.AtBottom() {
		t.Error("not at the bottom after wheeling past it")
	}
	p.ScrollBy(-2)
	p.Wheel(1, 0) // three lines down, clamped at the last line
	checkVisible(t, &p, 81, 100)

	p.Wheel(0, 0)
	checkVisible(t, &p, 81, 100)
}

func TestPagerWheelHorizontal(t *testing.T) {
	line := func(int) string { return "abcdefghijklmnopqrst" }
	newPager := func() *Pager {
		p := &Pager{}
		p.SetSize(5, 1)
		p.SetTotal(1)
		p.SetContentWidth(20)
		return p
	}
	// Each sideways step scrolls as one press of the matching arrow key.
	wheeled, pressed := newPager(), newPager()
	for _, step := range []struct {
		dx  int
		key string
	}{
		{1, "right"}, {1, "right"}, {1, "right"}, {-1, "left"}, {-1, "left"}, {-1, "left"},
	} {
		wheeled.Wheel(0, step.dx)
		pressed.Update(uitest.KeyPress(step.key))
		if got, want := wheeled.View(line), pressed.View(line); got != want {
			t.Errorf("after wheel %+d: %q, want %q as after %s", step.dx, got, want, step.key)
		}
	}

	p := newPager()
	p.Wheel(0, 1)
	if got := p.View(line); got != "ijklm" {
		t.Errorf("after one step right = %q", got)
	}
	p.Wheel(0, 10) // clamped at the content width
	if got := p.View(line); got != "pqrst" {
		t.Errorf("scrolled past the end: %q", got)
	}
	p.Wheel(0, -10) // clamped at the left edge
	if got := p.View(line); got != "abcd…" {
		t.Errorf("scrolled past the start: %q", got)
	}

	// Content no wider than the window: no sideways scroll.
	p.SetContentWidth(5)
	p.Wheel(0, 1)
	if got := p.View(func(int) string { return "abcde" }); got != "abcde" {
		t.Errorf("narrow content scrolled: %q", got)
	}
}

func TestPagerSeek(t *testing.T) {
	var p Pager
	p.SetSize(40, 20)
	p.SetTotal(100) // maxTop 80
	for _, tc := range []struct {
		f           float64
		first, last int
	}{
		{1, 81, 100}, {0, 1, 20}, {0.5, 41, 60}, {0.25, 21, 40},
		{0.994, 81, 100}, {0.006, 1, 20}, {0.01, 2, 21},
		{-1, 1, 20}, {2, 81, 100}, {math.NaN(), 1, 20}, {math.Inf(1), 81, 100},
	} {
		p.Seek(tc.f)
		if f, l, _ := p.Visible(); f != tc.first || l != tc.last {
			t.Errorf("Seek(%v) shows lines %d–%d, want %d–%d", tc.f, f, l, tc.first, tc.last)
		}
	}
	p.Seek(1)
	if !p.AtBottom() {
		t.Error("Seek(1) is not at the bottom")
	}
}

func TestPagerMouseNoOpWhenContentFits(t *testing.T) {
	var p Pager
	p.SetSize(40, 20)
	p.SetTotal(10)
	p.SetContentWidth(30)
	for _, op := range []struct {
		name string
		do   func()
	}{
		{"wheel down", func() { p.Wheel(1, 0) }},
		{"wheel up", func() { p.Wheel(-1, 0) }},
		{"wheel right", func() { p.Wheel(0, 1) }},
		{"wheel left", func() { p.Wheel(0, -1) }},
		{"seek 1", func() { p.Seek(1) }},
		{"seek 0.5", func() { p.Seek(0.5) }},
		{"seek 0", func() { p.Seek(0) }},
	} {
		op.do()
		if p.Top() != 0 || p.left != 0 {
			t.Errorf("%s: top %d, left %d; want 0, 0", op.name, p.Top(), p.left)
		}
		checkVisible(t, &p, 1, 10)
	}

	// The zero value: nothing to scroll, and no panic.
	var z Pager
	z.Wheel(1, 1)
	z.Seek(1)
	if z.Top() != 0 || z.left != 0 {
		t.Errorf("zero pager: top %d, left %d", z.Top(), z.left)
	}
}

func TestPagerWheelHugeSteps(t *testing.T) {
	var p Pager
	p.SetSize(5, 20)
	p.SetTotal(100)
	p.SetContentWidth(20)
	p.Wheel(math.MaxInt, math.MaxInt)
	checkVisible(t, &p, 81, 100)
	if p.left != 15 {
		t.Errorf("left %d, want 15", p.left)
	}
	p.Wheel(math.MinInt, math.MinInt)
	checkVisible(t, &p, 1, 20)
	if p.left != 0 {
		t.Errorf("left %d, want 0", p.left)
	}
}

func TestPagerShowLine(t *testing.T) {
	newPager := func(total int) *Pager {
		p := &Pager{}
		p.SetSize(10, 12)
		p.SetTotal(total)
		return p
	}
	tests := []struct {
		name    string
		total   int
		top     int // scroll position before
		line    int
		wantTop int
	}{
		{"visible at the top edge", 100, 20, 20, 20},
		{"visible at the bottom edge", 100, 20, 31, 20},
		{"below the window: a third of the way down", 100, 20, 60, 56},
		{"above the window: a third of the way down", 100, 50, 30, 26},
		{"just past the bottom edge", 100, 20, 32, 28},
		{"near the start: clamped", 100, 50, 2, 0},
		{"near the end: clamped", 100, 0, 98, 88},
		{"last line", 100, 0, 99, 88},
		{"fewer lines than the window", 5, 0, 3, 0},
		{"index past the end", 100, 0, 500, 88},
		{"negative index", 100, 50, -3, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := newPager(tt.total)
			p.ScrollBy(tt.top)
			if p.Top() != min(tt.top, max(tt.total-12, 0)) {
				t.Fatalf("setup: top %d", p.Top())
			}
			p.ShowLine(tt.line)
			if p.Top() != tt.wantTop {
				t.Errorf("ShowLine(%d) from top %d: top = %d, want %d", tt.line, tt.top, p.Top(), tt.wantTop)
			}
		})
	}
	t.Run("no lines", func(t *testing.T) {
		p := newPager(0)
		p.ShowLine(3)
		if p.Top() != 0 {
			t.Errorf("top = %d, want 0", p.Top())
		}
	})
	t.Run("no height", func(t *testing.T) {
		p := &Pager{}
		p.SetSize(10, 0)
		p.SetTotal(50)
		p.ShowLine(20) // must not panic or leave the lines
		if p.Top() < 0 || p.Top() > 50 {
			t.Errorf("top = %d", p.Top())
		}
	})
}

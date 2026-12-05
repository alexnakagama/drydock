package ui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/alexnakagama/drydock/internal/store"
	"github.com/alexnakagama/drydock/internal/ui/components"
	"github.com/alexnakagama/drydock/internal/ui/keys"
)

// baseChromeLines is the number of lines around the content area that are
// always drawn: the header and the footer line, which holds the status area
// (see footerView). The resource tab strip adds one more on terminals of at
// least minTabsHeight lines.
// On terminals of at least minRuleHeight lines, the content is framed if
// the terminal is at least minFrameWidth columns wide, which takes two
// more lines (the frame's top and bottom edges) and two columns (its
// sides); on narrower ones a rule below the tab strip takes one line.
const (
	baseChromeLines = 2
	minTabsHeight   = 5
	minRuleHeight   = 12
	minFrameWidth   = 40
)

// showTabs reports whether the resource tab strip is drawn. It is left out
// on very short terminals, so the header and the footer line keep their
// lines.
func (m *Model) showTabs() bool { return m.height >= minTabsHeight }

// showFrame reports whether the content area is drawn inside a frame.
// Small terminals keep the frame's lines and columns for the content.
func (m *Model) showFrame() bool {
	return m.showTabs() && m.height >= minRuleHeight && m.width >= minFrameWidth
}

// showRule reports whether the rule below the tab strip is drawn: on tall
// terminals too narrow for the frame. Short terminals keep that line for
// the content instead.
func (m *Model) showRule() bool {
	return m.showTabs() && m.height >= minRuleHeight && !m.showFrame()
}

// chromeLines returns the number of lines around the content area.
func (m *Model) chromeLines() int {
	n := baseChromeLines
	if m.showTabs() {
		n++
	}
	switch {
	case m.showFrame():
		n += 2
	case m.showRule():
		n++
	}
	return n
}

// Detail pane geometry. While the pane is shown, the frame's inner width
// is split into the list, a one-cell divider and the pane: the list keeps at
// least minListWidth columns (the width every containers layout is sized
// for), and the pane takes what is left, from minPaneWidth up to
// maxPaneWidth. minPaneTermWidth is the narrowest terminal that fits both
// inside the frame's sides.
const (
	minListWidth     = 98
	minPaneWidth     = 38
	maxPaneWidth     = 60
	minPaneTermWidth = 1 + minListWidth + 1 + minPaneWidth + 1
)

// paneShown reports whether the detail pane is drawn beside the top view.
// It is false on an empty stack (replace empties it before sizing the new
// view).
func (m *Model) paneShown() bool {
	return len(m.stack) > 0 && m.paneShownFor(m.top())
}

// paneShownFor reports whether the detail pane is drawn while v is the top
// view: the pane is turned on, the frame is drawn and wide enough for it,
// and v is a Detailer.
func (m *Model) paneShownFor(v View) bool {
	if !m.detail || !m.showFrame() || m.width < minPaneTermWidth {
		return false
	}
	_, ok := v.(Detailer)
	return ok
}

// paneWidths returns the widths of the list and of the pane, in cells,
// while the pane is shown: the pane gets the frame's inner width minus the
// divider and minListWidth, at most maxPaneWidth, and the list the rest.
// Their sum with the divider and the frame's sides is the terminal width.
func (m *Model) paneWidths() (list, pane int) {
	inner := m.width - 2
	pane = min(maxPaneWidth, inner-1-minListWidth)
	return inner - 1 - pane, pane
}

// contentSize returns the size of the area the top view renders into.
func (m *Model) contentSize() (int, int) {
	var top View
	if len(m.stack) > 0 {
		top = m.top()
	}
	return m.contentSizeFor(top)
}

// contentSizeFor returns the size of the area v renders into while it is
// the top view: the list's part of the frame while the detail pane is shown
// beside it, else the whole content area.
func (m *Model) contentSizeFor(v View) (int, int) {
	w := m.width
	switch {
	case m.paneShownFor(v):
		w, _ = m.paneWidths()
	case m.showFrame():
		w -= 2
	}
	return max(w, 0), max(m.height-m.chromeLines(), 0)
}

// bodyHeight returns the number of lines of the body: the content area
// with the frame's edges or the rule above it, whichever is drawn. Overlays
// are centred over the body.
func (m *Model) bodyHeight() int {
	_, ch := m.contentSize()
	switch {
	case m.showFrame():
		return ch + 2
	case m.showRule():
		return ch + 1
	}
	return ch
}

// rect is a rectangle of cells: its top-left cell is (x, y), zero-based
// from the screen's top-left corner, and it is w cells wide and h lines
// tall. A rectangle with no cells is empty.
type rect struct{ x, y, w, h int }

// empty reports whether r has no cells.
func (r rect) empty() bool { return r.w <= 0 || r.h <= 0 }

// contains reports whether the cell (x, y) is inside r.
func (r rect) contains(x, y int) bool {
	return !r.empty() && x >= r.x && x < r.x+r.w && y >= r.y && y < r.y+r.h
}

// bodyKind says how the body around the content area is drawn.
type bodyKind int

const (
	bodyBare  bodyKind = iota // the content alone
	bodyRule                  // a rule above the content
	bodyFrame                 // a frame around the content, its right side the scroll track
	bodyPane                  // a frame split into the content and the detail pane
)

// screen is the geometry of the screen render draws, for the model's
// current state: where each region is, in cells. render lays the screen out
// from it, and mouse hit-testing reads it, so a click is always tested
// against the regions that are drawn. A line at or beyond the terminal's
// height is cut by render, so it is reported absent here, as a line number
// of -1 (see Model.screen for which lines that can be).
type screen struct {
	body bodyKind
	// tabs is the line of the resource tab strip, or -1 if none is drawn.
	tabs int
	// content is the area the top view renders into: the list's part of
	// the frame while the detail pane is shown. Its size is contentSize's.
	content rect
	// track is the scroll track, one column wide and level with the
	// content: the frame's right side, or the divider while the detail
	// pane is shown. It is empty while no frame is drawn. A thumb is drawn
	// on it only while scrollWindow reports one.
	track rect
	// pane is the detail pane's area, empty while the pane is not shown.
	pane rect
	// bodyRect is the lines render centres dialogs over: the whole body,
	// m.width wide and bodyHeight tall, including the frame or rule around
	// the content. It is empty while the body has no lines.
	bodyRect rect
	// footer is the footer line, or -1 if it is cut.
	footer int
}

// blank reports whether render draws nothing: after quitting, with no view,
// or with no cells to draw on.
func (m *Model) blank() bool {
	return m.quitting || len(m.stack) == 0 || m.width <= 0 || m.height <= 0
}

// screen returns the screen's geometry (see the screen type). While render
// draws nothing, every region is absent.
func (m *Model) screen() screen {
	s := screen{tabs: -1, footer: -1}
	if m.blank() {
		return s
	}
	y := 1 // the header
	if m.showTabs() {
		s.tabs = y
		y++
	}
	cw, ch := m.contentSize()
	switch {
	case m.paneShown():
		s.body = bodyPane
	case m.showFrame():
		s.body = bodyFrame
	case m.showRule():
		s.body = bodyRule
	}
	x := 0
	switch s.body {
	case bodyFrame, bodyPane:
		x, y = 1, y+1 // the frame's left side and top edge
	case bodyRule:
		y++
	}
	s.content = rect{x, y, cw, ch}
	switch s.body {
	case bodyFrame:
		s.track = rect{m.width - 1, y, 1, ch}
	case bodyPane:
		lw, pw := m.paneWidths()
		s.track = rect{1 + lw, y, 1, ch}
		s.pane = rect{2 + lw, y, pw, ch}
	}
	s.bodyRect = rect{0, y, m.width, m.bodyHeight()}
	if s.body != bodyBare {
		s.bodyRect.y-- // the frame's top edge or the rule
	}
	y += ch
	if s.body == bodyFrame || s.body == bodyPane {
		y++ // the frame's bottom edge
	}
	// render cuts the lines at or beyond the terminal's height. While the
	// content area has lines, the chrome and the content fill the terminal
	// exactly (contentSizeFor), so only the footer of a terminal shorter
	// than the chrome is ever cut: the tabs need minTabsHeight lines, and
	// an empty content area has no lines to cut.
	if y < m.height {
		s.footer = y
	}
	return s
}

// View implements tea.Model.
func (m *Model) View() tea.View {
	v := tea.NewView(m.render())
	v.AltScreen = true
	v.WindowTitle = "drydock"
	if m.mouse && !m.quitting {
		// Presses, releases, wheel steps and motion only while a button is
		// held (for scrollbar drags): plain motion is never needed.
		v.MouseMode = tea.MouseModeCellMotion
	}
	return v
}

// render draws the full screen, laid out as screen describes: header,
// resource tabs, the content in its frame or below a rule (with any overlay
// on top), and the footer line with the status area, each fitted to the
// terminal width.
func (m *Model) render() string {
	if m.blank() {
		return ""
	}
	s := m.screen()
	var content []string
	if !s.content.empty() {
		content = padLines(m.top().View(), s.content.w, s.content.h)
	}
	// The body is the content area with the frame around it or the rule
	// above it. An overlay is centred over the whole body: the frame and
	// the rule are decoration only, so a tall dialog (the help overlay at
	// 80x24) may cover them rather than be cut.
	body := make([]string, 0, m.bodyHeight())
	st := components.Styles
	switch s.body {
	case bodyPane:
		body = append(body, m.paneFrame(content)...)
	case bodyFrame:
		// Every content line is exactly the content's width (padLines), so
		// the sides line up. A full reset after each line keeps any style a
		// view left open from reaching the right side, which is the scroll
		// track.
		side := st.FrameBorder.Render("│")
		track := m.trackCells(len(content))
		body = append(body, m.frameTop())
		for i, l := range content {
			body = append(body, side+l+ansi.ResetStyle+track[i])
		}
		body = append(body, st.FrameBorder.Render("╰"+strings.Repeat("─", m.width-2)+"╯"))
	case bodyRule:
		body = append(body, st.Rule.Render(strings.Repeat("─", m.width)))
		body = append(body, content...)
	default:
		body = append(body, content...)
	}
	if dialog := m.overlayView(); dialog != "" && len(body) > 0 {
		body = padLines(place(strings.Join(body, "\n"), dialog, m.width, len(body)), m.width, len(body))
	}

	lines := make([]string, 0, m.height)
	lines = append(lines, m.headerView())
	if s.tabs >= 0 {
		lines = append(lines, m.tabsView())
	}
	lines = append(lines, body...)
	lines = append(lines, m.footerView())
	// A terminal shorter than the chrome shows only what fits, header first.
	return strings.Join(lines[:min(len(lines), m.height)], "\n")
}

// paneFrame draws the frame split into the list and the detail pane, given
// the list's content lines (each exactly the list's width): the top edge,
// whose list part holds the frame title and the position and whose pane part
// holds the pane title, joined at `┬`; each content line as the left side,
// the list line, the divider, the pane line and the right side; and the
// bottom edge, joined at `┴`. The divider is the list's scroll track (see
// render), and the right side is always the plain border. Every line is
// exactly the terminal's width.
func (m *Model) paneFrame(content []string) []string {
	st := components.Styles
	lw, pw := m.paneWidths()
	title, pane := m.paneContent(pw, len(content))

	out := make([]string, 0, len(content)+2)
	out = append(out, framePathTop(lw+2, m.crumbs(), m.positionText(), "┬")+
		components.EdgeLine(pw+1, "", "╮", title, "", false, st.FrameBorder, st.FrameTitle))

	side := st.FrameBorder.Render("│")
	track := m.trackCells(len(content))
	for i, l := range content {
		// A full reset after each column keeps any style the view or the
		// pane left open from reaching the next one.
		out = append(out, side+l+ansi.ResetStyle+track[i]+pane[i]+ansi.ResetStyle+side)
	}
	out = append(out, st.FrameBorder.Render("╰"+strings.Repeat("─", lw)+"┴"+strings.Repeat("─", pw)+"╯"))
	return out
}

// trackCells returns the scroll track's cells, one per line of a track h
// lines tall: the thumb (thumb, from scrollWindow) on the lines it covers,
// none while everything fits, and the plain frame side elsewhere.
func (m *Model) trackCells(h int) []string {
	st := components.Styles
	side, knob := st.FrameBorder.Render("│"), st.ScrollThumb.Render("┃")
	var top, size int
	if w, ok := m.scrollWindow(); ok {
		top, size = thumb(h, w.first, w.shown, w.total)
	}
	out := make([]string, h)
	for i := range out {
		out[i] = side
		if i >= top && i < top+size {
			out[i] = knob
		}
	}
	return out
}

// noSelection is what the detail pane shows while the list has no row
// selected.
const noSelection = "Nothing selected"

// paneContent returns the detail pane's title, cleaned, and its lines,
// exactly height lines of exactly width cells, for the top view, which must
// be a Detailer: its selected row's details (see components.RenderDetail),
// or noSelection, muted, with no title, while no row is selected.
func (m *Model) paneContent(width, height int) (string, []string) {
	title, secs, ok := m.top().(Detailer).Detail()
	if ok {
		// Invalid UTF-8 is replaced as in the pane's lines, so the edge
		// measures the title at the width the terminal draws it.
		return components.Clean(strings.ToValidUTF8(title, "\uFFFD")), components.RenderDetail(secs, width, height)
	}
	lines := make([]string, height)
	blank := strings.Repeat(" ", width)
	for i := range lines {
		lines[i] = blank
	}
	// The same one-cell margin as the details' lines.
	if height > 0 && width > 2 {
		note := components.Styles.DetailNote.Render(components.Truncate(noSelection, width-2))
		lines[0] = " " + components.Fit(note, width-1)
	}
	return "", lines
}

// headerView renders the header bar, which spans the full width: at its
// left the brand mark, followed by the rest of the breadcrumb while no
// frame is drawn (the frame title shows it otherwise, see headerLocation),
// then the top view's indicators as pills (see headerPills); at its right
// the active context (unless it is the default one) and the connection
// state. While the left side's gap is under 10 cells, the right side
// shrinks in steps: first the context indicator is dropped, then the
// connection state is shortened to its symbol, and as a last resort the
// left side goes. The left side fits its gap by dropping whole pills first,
// and only then is the brand mark or breadcrumb cut.
//
// Every span in the line, padding included, carries the bar background,
// except the pills, which are drawn on their own (HeaderPill); the spaces
// around and between them are on the bar. Each styled span ends with a
// full reset, so an unstyled space would leave a hole in the bar.
func (m *Model) headerView() string {
	st := components.Styles
	sp := st.HeaderBar.Render(" ")

	state := m.connectionView(false)
	right := state
	if m.contextLabel != "" {
		right = st.Indicator.Render(m.contextLabel) + sp + state
	}
	gap := m.width - ansi.StringWidth(right) - 1
	if gap < 10 && right != state {
		// Too narrow for both: the connection state matters more.
		right = state
		gap = m.width - ansi.StringWidth(right) - 1
	}
	if gap < 10 {
		// Too narrow for the full indicator: keep only its symbol.
		right = m.connectionView(true)
		gap = m.width - ansi.StringWidth(right) - 1
		if gap < 1 {
			return fitBar(right, m.width)
		}
	}
	left := sp + m.headerLocation()
	left += headerPills(m.top().Indicators(), gap-ansi.StringWidth(left))
	return fitBar(left, gap) + right + sp
}

// brandMark is the breadcrumb's first segment, drawn in the header
// whether or not the rest of the breadcrumb follows it.
const brandMark = "drydock"

// headerLocation renders the header's share of the breadcrumb: only the
// brand mark while the frame is drawn, since the frame title shows the
// rest (see frameTop), and otherwise the whole breadcrumb, the brand mark
// and the last segment bold in the accent color and the segments between
// them muted.
func (m *Model) headerLocation() string {
	st := components.Styles
	brand := st.Crumb.Render(brandMark)
	crumbs := m.crumbs()
	if m.showFrame() || len(crumbs) == 0 {
		return brand
	}
	last := len(crumbs) - 1
	between := " > "
	if last > 0 {
		between = " > " + strings.Join(crumbs[:last], " > ") + " > "
	}
	return brand + st.Breadcrumb.Render(between) + st.Crumb.Render(crumbs[last])
}

// maxPillWidth is the most cells one pill's text takes; a longer one is
// shortened with an ellipsis.
const maxPillWidth = 30

// headerPills renders inds, a view's indicators, as the header's mode
// pills, each preceded by a space on the bar, in at most room cells. A
// pill is never cut: while they do not fit, whole pills are dropped from
// the last one, except that an applied filter's pill (its indicator starts
// with "/", see View.Indicators) is dropped only once it is the only one
// left. An indicator is cleaned and trimmed, and one left empty gets no
// pill.
func headerPills(inds []string, room int) string {
	st := components.Styles
	sp := st.HeaderBar.Render(" ")
	type pill struct {
		text   string
		filter bool
		width  int
	}
	pills := make([]pill, 0, len(inds))
	total := 0
	for _, ind := range inds {
		text := components.Truncate(strings.TrimSpace(components.Clean(ind)), maxPillWidth)
		if text == "" {
			continue
		}
		p := pill{text: st.HeaderPill.Render(text), filter: strings.HasPrefix(text, "/")}
		p.width = 1 + ansi.StringWidth(p.text)
		pills = append(pills, p)
		total += p.width
	}
	for len(pills) > 0 && total > room {
		drop := len(pills) - 1
		for i := len(pills) - 1; i >= 0; i-- {
			if !pills[i].filter {
				drop = i
				break
			}
		}
		total -= pills[drop].width
		pills = slices.Delete(pills, drop, drop+1)
	}
	var b strings.Builder
	for _, p := range pills {
		b.WriteString(sp + p.text)
	}
	return b.String()
}

// fitBar is components.Fit for the header line: s, made of spans carrying
// the bar background (and of pills, which are dropped before s is ever cut,
// see headerPills), is cut or padded to exactly width cells,
// with the padding drawn on the bar too. A cut keeps the escape sequences
// after it, so the ellipsis lands inside the span that was cut.
func fitBar(s string, width int) string {
	if width <= 0 {
		return ""
	}
	if ansi.StringWidth(s) > width {
		s = ansi.Truncate(s, width, "…")
	}
	if pad := width - ansi.StringWidth(s); pad > 0 {
		s += components.Styles.HeaderBar.Render(strings.Repeat(" ", pad))
	}
	return s
}

// maxCrumbWidth is the most cells one breadcrumb segment takes; a longer
// one is shortened with an ellipsis.
const maxCrumbWidth = 40

// crumbs returns the breadcrumb without its leading `drydock` segment: the
// breadcrumb segments of every view on the stack, bottom first, each
// cleaned and shortened to maxCrumbWidth cells.
func (m *Model) crumbs() []string {
	var out []string
	for _, e := range m.stack {
		for _, c := range e.view.Crumbs() {
			out = append(out, components.Truncate(components.Clean(c), maxCrumbWidth))
		}
	}
	return out
}

// frameTop renders the frame's top edge: the breadcrumb without its
// `drydock` segment (see crumbs) as its title at the left, shortened from
// the front to the room the position leaves (see fitTitle), and the top
// view's position at the right.
func (m *Model) frameTop() string {
	return framePathTop(m.width, m.crumbs(), m.positionText(), "╮")
}

// framePathTop lays out a frame's top edge, exactly width cells wide and
// ending in the corner right, with the path segs as its title, shortened
// from the front (see fitTitle) to the room pos leaves, and pos at the right.
func framePathTop(width int, segs []string, pos, right string) string {
	return frameTop(width, fitTitle(segs, components.EdgeTitleRoom(width, pos, false)), pos, right)
}

// titleGap stands for the leading segments a frame title leaves out.
const titleGap = "…"

// fitTitle joins segs with " > " into a title of at most room cells, when
// it can. While the whole path is too wide, its leading segments are
// replaced, from the first one on, by a single titleGap segment, keeping at
// least the last one: `… > web > logs`, then `… > logs`. If even that does
// not fit, it returns it unshortened, for EdgeLine to cut at its end; when
// that would leave the last segment fewer than components.EdgeMinTitle
// cells (EdgeLine would show only `……` or `… >…`), it returns the last
// segment alone instead. EdgeLine leaves the title out with fewer than
// components.EdgeMinTitle cells.
func fitTitle(segs []string, room int) string {
	if len(segs) == 0 {
		return ""
	}
	title := strings.Join(segs, " > ")
	for k := 1; k < len(segs) && ansi.StringWidth(title) > room; k++ {
		title = titleGap + " > " + strings.Join(segs[k:], " > ")
	}
	gap := ansi.StringWidth(titleGap + " > ")
	if len(segs) > 1 && ansi.StringWidth(title) > room && room-gap < components.EdgeMinTitle {
		return segs[len(segs)-1]
	}
	return title
}

// frameTop lays out a frame's top edge, exactly width cells wide, as
// `╭─ title ──── pos ─╮` with right as its right corner (`╮`, or `┬` where
// the detail pane's divider meets it), in the frame's styles. See
// components.EdgeLine.
func frameTop(width int, title, pos, right string) string {
	st := components.Styles
	return components.EdgeLine(width, "╭", right, title, pos, false, st.FrameBorder, st.FrameTitle)
}

// tabsView renders the resource tab strip (see tabLayout).
func (m *Model) tabsView() string {
	line, _ := m.tabLayout()
	return line
}

// tabHit is a tab's cells on the tab line: the columns [x0, x1) of the
// resource at index idx.
type tabHit struct{ x0, x1, idx int }

// tabHits returns the cells of every tab that is at least partly shown on
// the tab line (screen's tabs), in order (see tabLayout). It is empty while
// no tab is shown, or no tab line is drawn.
func (m *Model) tabHits() []tabHit {
	if m.screen().tabs < 0 {
		return nil
	}
	_, hits := m.tabLayout()
	return hits
}

// tabLayout lays out the resource tab strip and returns it with the cells
// of each tab it shows. While no frame is drawn, the top view's position is
// right-aligned on the same line; the frame shows it in its top edge
// instead, and the tabs get the full width. The position always wins: the
// tabs get what is left, with each label shortened to its first alias if
// the full labels do not fit, and are cut with an ellipsis if even those do
// not.
//
// A tab's cells are its pill, padding included, but not the space joining
// it to the next. A tab cut by the ellipsis keeps the cells it still shows
// and the ellipsis's; one that shows only the ellipsis, or nothing, has no
// cells.
func (m *Model) tabLayout() (string, []tabHit) {
	var right string
	if !m.showFrame() {
		right = m.positionView()
	}
	if right != "" {
		right += " "
	}
	rw := ansi.StringWidth(right)
	// One leading space and one space between the tabs and the position.
	avail := m.width - rw - 2
	if right == "" {
		avail = m.width - 1
	}
	if avail < 1 {
		// No room for any tab. The position is right-aligned and is only cut
		// (with an ellipsis) if it is wider than the terminal itself.
		return components.Fit(strings.Repeat(" ", max(m.width-rw, 0))+right, m.width), nil
	}
	pills := m.tabPills(false)
	tabs := strings.Join(pills, " ")
	if ansi.StringWidth(tabs) > avail {
		pills = m.tabPills(true)
		tabs = strings.Join(pills, " ")
	}
	line := " " + components.Fit(tabs, avail)
	if right != "" {
		line += " " + right
	}
	return line, tabCells(pills, tabs, avail)
}

// tabCells returns the cells of pills, joined by one space into tabs and
// drawn from the tab line's second cell, cut to avail cells as
// components.Fit cuts them (see tabLayout).
func tabCells(pills []string, tabs string, avail int) []tabHit {
	// The cells of the strip that are drawn as they are, and the one that
	// holds the ellipsis, or -1 if the strip is not cut.
	shown, ellipsis := ansi.StringWidth(tabs), -1
	if shown > avail {
		// Fit keeps what fits beside the ellipsis, which can be less than
		// avail-1 cells when a wide character is cut.
		shown = ansi.StringWidth(ansi.Truncate(tabs, avail-1, ""))
		ellipsis = shown
	}
	hits := make([]tabHit, 0, len(pills))
	x := 0
	for i, p := range pills {
		x0, x1 := x, x+ansi.StringWidth(p)
		x = x1 + 1
		if x0 >= shown {
			break
		}
		end := min(x1, shown)
		if x1 > shown && ellipsis >= 0 {
			end = ellipsis + 1 // the ellipsis stands for the rest of this pill
		}
		// The strip is drawn after the line's leading space.
		hits = append(hits, tabHit{1 + x0, 1 + end, i})
	}
	return hits
}

// tabPills renders every resource tab as a pill: its number (if a key
// selects it), its name (or, if short, its first alias) and, once the
// first snapshot has loaded, its count in parentheses, so the count cannot
// be mistaken for the number. The tab of the stack's root resource is a
// filled pill. Active and inactive pills are padded alike, so switching
// tabs never moves the labels, and the strip joins them with one space.
func (m *Model) tabPills(short bool) []string {
	st := components.Styles
	numbered := len(keys.Global.TabKeys())
	parts := make([]string, 0, len(m.resources))
	for i, r := range m.resources {
		var label []string
		if i < numbered {
			label = append(label, strconv.Itoa(i+1))
		}
		name := r.Name
		if short && len(r.Aliases) > 0 {
			name = r.Aliases[0]
		}
		label = append(label, components.Clean(name))
		if r.Count != nil && m.snap.Loaded() {
			label = append(label, "("+strconv.Itoa(r.Count(m.snap))+")")
		}
		style := st.TabPill
		if i == m.rootIdx {
			style = st.TabPillActive
		}
		parts = append(parts, style.Render(strings.Join(label, " ")))
	}
	return parts
}

// positionView renders the top view's position (see positionText) in the
// Position style, or returns "" if there is none.
func (m *Model) positionView() string {
	if pos := m.positionText(); pos != "" {
		return components.Styles.Position.Render(pos)
	}
	return ""
}

// positionText returns the top view's position as plain text: its list
// position if it is a Positioner, else its scroll position if it is a
// Scroller showing lines, else "".
func (m *Model) positionText() string {
	top := m.top()
	if p, ok := top.(Positioner); ok {
		selected, listed, total, filtered := p.Position()
		var marked, hidden int
		if mk, ok := top.(Marker); ok {
			marked, hidden = mk.Marks()
		}
		return formatPosition(selected, listed, total, filtered, marked, hidden)
	}
	if s, ok := top.(Scroller); ok {
		if first, last, total, ok := scrollLines(s); ok {
			return formatScroll(first, last, total)
		}
	}
	return ""
}

// scrollLines returns s's scroll position, with ok false while it shows no
// line: when s says so, has no lines, or reports its last shown line before
// its first (or before line 1), whatever its own ok says. The scroll
// position text and the scrollbar both read it, so they agree on when a
// Scroller shows lines.
func scrollLines(s Scroller) (first, last, total int, ok bool) {
	first, last, total, ok = s.ScrollPosition()
	if !ok || total <= 0 || last < max(first, 1) {
		return 0, 0, 0, false
	}
	return first, last, total, true
}

// scrollWin is the part of the top view's lines that is shown, for the
// frame's scrollbar: the 1-based first shown line, how many are shown, and
// how many there are.
type scrollWin struct{ first, shown, total int }

// scrollWindow returns the top view's scroll window, from its Window if it
// is a Windower, else from its scroll position (see scrollLines) if it is a
// Scroller. It reports false when the view is neither, shows no line, or
// shows every line, so that no thumb is drawn. first is clamped into
// [1, total-shown+1], so a view reporting it out of range still gets a
// thumb within the track.
func (m *Model) scrollWindow() (scrollWin, bool) {
	var first, shown, total int
	switch v := m.top().(type) {
	case Windower:
		first, shown, total = v.Window()
	case Scroller:
		f, last, t, ok := scrollLines(v)
		if !ok {
			return scrollWin{}, false
		}
		// Clamped by clampScroll, as formatScroll clamps them, so the
		// thumb and the position text describe the same window.
		f, last, total = clampScroll(f, last, t)
		first, shown = f, last-f+1
	default:
		return scrollWin{}, false
	}
	if total <= 0 || shown <= 0 || shown >= total {
		return scrollWin{}, false
	}
	first = min(max(first, 1), total-shown+1)
	return scrollWin{first, shown, total}, true
}

// thumb returns the first line and the length of a scrollbar thumb on a
// track of h lines, for a view showing shown of total lines from the
// 1-based line first. It returns 0, 0 (no thumb) when h is not positive,
// nothing is shown, or every line is shown.
//
// The length is h*shown/total, rounded down, at least 1. The thumb is at
// the track's top end exactly when the first line is shown and at its
// bottom end exactly when the last line is, as long as the track has at
// least two lines more than the thumb; in between, it follows the scroll
// offset, rounded to the nearest line, and never moves up while the offset
// grows.
func thumb(h, first, shown, total int) (top, size int) {
	if h <= 0 || shown <= 0 || shown >= total {
		return 0, 0
	}
	size = min(max(h*shown/total, 1), h)
	room := h - size
	maxOff := total - shown
	off := min(max(first-1, 0), maxOff)
	switch {
	case room == 0 || off == 0:
		return 0, size
	case off == maxOff:
		return room, size
	}
	top = (2*off*room + maxOff) / (2 * maxOff)
	if room >= 2 {
		top = min(max(top, 1), room-1)
	}
	return top, size
}

// clampScroll clamps a scroll position reported by a Scroller into range:
// total to at least 0, last into [0, total] and first into [1, max(last, 1)].
// formatScroll and scrollWindow both use it, so the position text and the
// scrollbar thumb always describe the same window.
func clampScroll(first, last, total int) (int, int, int) {
	total = max(total, 0)
	last = min(max(last, 0), total)
	first = min(max(first, 1), max(last, 1))
	return first, last, total
}

// formatScroll formats a scroll position as "13-24/40 · 60%": the 1-based
// first and last shown lines, the number of lines, and the share of lines
// up to the last shown one, rounded down. Values are clamped into range, so
// a misbehaving Scroller cannot produce a negative or oversized percentage.
func formatScroll(first, last, total int) string {
	first, last, total = clampScroll(first, last, total)
	pct := 100
	if total > 0 {
		pct = last * 100 / total
	}
	return strconv.Itoa(first) + "-" + strconv.Itoa(last) + "/" + strconv.Itoa(total) + " · " + strconv.Itoa(pct) + "%"
}

// formatPosition formats a list position as "3/12", or "3/5 of 12" while a
// filter is applied, followed by " · 4 marked" while rows are marked and
// ", 1 hidden" when some of them are not listed.
func formatPosition(selected, listed, total int, filtered bool, marked, hidden int) string {
	s := strconv.Itoa(selected) + "/" + strconv.Itoa(listed)
	if filtered {
		s += " of " + strconv.Itoa(total)
	}
	if marked > 0 {
		s += " · " + strconv.Itoa(marked) + " marked"
		if hidden = min(hidden, marked); hidden > 0 {
			s += ", " + strconv.Itoa(hidden) + " hidden"
		}
	}
	return s
}

// connectionView renders the connection state, as a single symbol if
// compact. The reconnection delay is not shown: it would not count down
// between the store's reports.
func (m *Model) connectionView(compact bool) string {
	st := components.Styles
	symbol, text, style := "◌", "◌ connecting", st.Connecting
	switch m.conn.State {
	case store.StateConnected:
		symbol, text, style = "●", "● connected", st.Connected
	case store.StateDisconnected:
		symbol, text, style = "✗", "✗ disconnected · retrying", st.Disconnected
	}
	if compact {
		return style.Render(symbol)
	}
	return style.Render(text)
}

// statusText returns, side by side, an error message, the in-progress
// indicator and a success or info message, whichever are present; an error comes
// first so a long indicator cannot push it out of sight. With none of those
// it returns why the engine is unreachable, if it is, and otherwise "". The
// text is styled, with no leading space, and not fitted to any width: the
// footer lays it out (see layoutFooter).
func (m *Model) statusText() string {
	st := components.Styles
	var parts []string
	if m.status.kind == statusError {
		parts = append(parts, st.StatusError.Render("✗ "+components.Clean(m.status.text)))
	}
	if len(m.tasks) > 0 {
		t := m.tasks[len(m.tasks)-1]
		text := components.Clean(t.text)
		if n := len(m.tasks); n > 1 {
			text += fmt.Sprintf(" (+%d more)", n-1)
		}
		parts = append(parts, st.StatusProgress.Render(spinnerFrames[m.frame]+" "+text))
	}
	switch m.status.kind {
	case statusSuccess:
		parts = append(parts, st.StatusSuccess.Render("✓ "+components.Clean(m.status.text)))
	case statusInfo:
		parts = append(parts, st.StatusInfo.Render(components.Clean(m.status.text)))
	}
	if len(parts) == 0 && m.conn.State == store.StateDisconnected && m.conn.Reason != "" {
		parts = append(parts, st.StatusError.Render("engine unreachable: "+components.Clean(m.conn.Reason)))
	}
	return strings.Join(parts, "  ·  ")
}

// moreHint is shown in place of the global `? help` hint while the footer
// could not fit every view hint; `?` opens the help overlay, which lists
// them all. It is display-only (keys.Global.Help is what matches `?`), but
// needs a key to report itself enabled.
var moreHint = key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "more"))

// hintSep separates footer hints.
const hintSep = "  "

// Footer layout constants: the footer line has one space at each edge, and
// at least footerGap cells between its left part and its right group. The
// command bar keeps the right group only while its input gets at least
// minCommandWidth cells beside it.
const (
	footerEdges     = 2
	footerGap       = 2
	minCommandWidth = 10
)

// footerHint is one hint of the footer's right group.
type footerHint struct {
	text string // the rendered hint
	more string // shown instead of text while view hints are dropped; "" for none
	drop int    // drop rank: when the group does not fit, the lowest goes first
	key  string // the key the hint stands for, in either form (see bindingKey)
}

// width is the most cells the hint takes, whichever of its forms is shown,
// so swapping text for more never changes the room around it.
func (h footerHint) width() int {
	return max(ansi.StringWidth(h.text), ansi.StringWidth(h.more))
}

// leftKind says what the footer line's left part holds.
type leftKind int

const (
	leftEmpty  leftKind = iota
	leftHints           // the top view's hints
	leftStatus          // the status text
	leftInput           // the command bar's input
)

// leftSlot is the content of the footer line's left part.
type leftSlot struct {
	kind  leftKind
	hints []string // leftHints: the rendered view hints, in priority order
	// keys holds, for leftHints, the key each of hints stands for, at the
	// same index (see bindingKey). A hint with no key there gets no hit.
	keys []string
	text string // leftStatus, leftInput: the rendered text
}

// footerHit is a footer hint's cells on the footer line: the columns
// [x0, x1), its keycap and its description, and the key it stands for.
type footerHit struct {
	x0, x1 int
	key    string
}

// layoutFooter lays out a footer line exactly width cells wide: one space,
// the left part, padding, the right group (right-aligned) and one space.
// Hints are kept whole or left out, never cut:
//
//   - The right group alone is fitted first: while it is too wide, the hint
//     with the lowest drop rank is left out.
//   - A status is shown beside the right group if it fits with footerGap
//     cells between them; otherwise the right group is left out and the
//     status gets the full line, cut with an ellipsis only if wider than it.
//   - View hints are kept in priority order while they fit beside the right
//     group. If any was left out, each right hint with a more form shows it
//     (`? help` becomes `? more`).
//   - The command bar's input gets the room beside the right group, or the
//     full line when that room is under minCommandWidth (see commandRoom).
//
// It also returns the cells of each hint it draws, left to right, for the
// hints that stand for a key. The status and the command bar's input have
// none, nor do the spaces between hints.
func layoutFooter(width int, left leftSlot, right []footerHint) (string, []footerHit) {
	if width <= 0 {
		return "", nil
	}
	inner := width - footerEdges
	group := fitGroup(right, inner)
	var (
		text string
		hits []footerHit
	)
	switch left.kind {
	case leftInput:
		room, keep := commandRoom(width, right)
		if !keep {
			group = nil
		}
		text = components.Fit(left.text, room)
	case leftStatus:
		if ansi.StringWidth(left.text) > besideRoom(inner, group) {
			// The status wins over the right group, and only a status wider
			// than the line itself is cut.
			return components.Fit(" "+left.text, width), nil
		}
		text = left.text
	case leftHints:
		room := besideRoom(inner, group)
		var kept []string
		used := 0
		for i, h := range left.hints {
			sep := 0
			if len(kept) > 0 {
				sep = len(hintSep)
			}
			w := ansi.StringWidth(h)
			if used+sep+w > room {
				break
			}
			if i < len(left.keys) && left.keys[i] != "" {
				// The left part starts after the line's leading space.
				x0 := 1 + used + sep
				hits = append(hits, footerHit{x0, x0 + w, left.keys[i]})
			}
			kept = append(kept, h)
			used += sep + w
		}
		if len(kept) < len(left.hints) {
			group = slices.Clone(group)
			for i, h := range group {
				if h.more != "" {
					group[i].text = h.more
				}
			}
		}
		text = strings.Join(kept, hintSep)
	}
	line, groupHits := joinFooter(width, text, group)
	return line, append(hits, groupHits...)
}

// joinFooter joins left and the right group into a line exactly width
// cells wide, and returns it with the cells of the group's hints that stand
// for a key. The caller has made sure they fit with the gap between them.
func joinFooter(width int, left string, group []footerHint) (string, []footerHit) {
	if len(group) == 0 {
		return components.Fit(" "+left, width), nil
	}
	texts := make([]string, len(group))
	for i, h := range group {
		texts[i] = h.text
	}
	right := strings.Join(texts, hintSep)
	lw := width - footerEdges - ansi.StringWidth(right)
	var hits []footerHit
	x := 1 + lw // the group starts after the leading space and the left part
	for _, h := range group {
		w := ansi.StringWidth(h.text)
		if h.key != "" {
			hits = append(hits, footerHit{x, x + w, h.key})
		}
		x += w + len(hintSep)
	}
	return " " + components.Fit(left, lw) + right + " ", hits
}

// groupWidth returns the cells group takes, joined by hintSep, counting
// each hint at its widest form.
func groupWidth(group []footerHint) int {
	if len(group) == 0 {
		return 0
	}
	w := len(hintSep) * (len(group) - 1)
	for _, h := range group {
		w += h.width()
	}
	return w
}

// fitGroup returns the hints of group, in their order, that fit in avail
// cells: while the group is too wide, the hint with the lowest drop rank
// is left out. group itself is not modified.
func fitGroup(group []footerHint, avail int) []footerHint {
	out := slices.Clone(group)
	for len(out) > 0 && groupWidth(out) > avail {
		low := 0
		for i, h := range out {
			if h.drop < out[low].drop {
				low = i
			}
		}
		out = slices.Delete(out, low, low+1)
	}
	return out
}

// besideRoom returns the cells left of group in a line of inner cells
// (edges excluded), keeping footerGap cells before a non-empty group.
func besideRoom(inner int, group []footerHint) int {
	if len(group) == 0 {
		return max(inner, 0)
	}
	return max(inner-groupWidth(group)-footerGap, 0)
}

// commandRoom returns the cells the command bar's input gets in a footer
// line width cells wide with the right group right, and whether the right
// group is kept: it is left out when the room beside it would be under
// minCommandWidth, and the input then gets the full line.
func commandRoom(width int, right []footerHint) (int, bool) {
	inner := max(width-footerEdges, 0)
	group := fitGroup(right, inner)
	if room := besideRoom(inner, group); len(group) > 0 && room >= minCommandWidth {
		return room, true
	}
	return inner, false
}

// sizeCommand fits the command bar's text input to the footer's left room.
// The input only recomputes which part of a long value it shows when its
// cursor moves, so the cursor is set again after the width: otherwise the
// input would be drawn at its old width until the next key press.
func (m *Model) sizeCommand() {
	m.command.SetWidth(m.commandWidth())
	m.command.SetCursor(m.command.Position())
}

// commandWidth returns the width to give the command bar's text input so
// that its rendered view, which adds the prompt and a cell for the cursor
// to the width, fills the left room of the footer line exactly.
func (m *Model) commandWidth() int {
	room, _ := commandRoom(m.width, inputGroup())
	return max(room-ansi.StringWidth(m.command.Prompt)-1, 1)
}

// footerView renders the footer line for the current mode (see
// footerLayout).
func (m *Model) footerView() string {
	line, _ := m.footerLayout()
	return line
}

// footerLayout lays out the footer line for the current mode (see
// layoutFooter) and returns it with the cells of the hints it draws, on
// screen's footer line. The right group holds the input keys while the
// command bar or a prompt is open or the top view has an input focused, `?`
// and `esc close` while the help overlay is open, `enter run` and
// `esc close` while the action menu is open (even if an input is focused),
// and the global hints otherwise. The left part holds the command bar's
// input while it is open, otherwise the status if there is one, otherwise
// the top view's hints, which are shown only when no input, help overlay or
// menu has the keyboard.
func (m *Model) footerLayout() (string, []footerHit) {
	if m.overlay == overlayCommand {
		return layoutFooter(m.width, leftSlot{kind: leftInput, text: m.command.View()}, inputGroup())
	}
	var right []footerHint
	normal := false
	switch {
	case m.overlay == overlayMenu:
		run, closeKey := components.MenuKeys()
		right = group(hintRank{b: run, drop: 0}, hintRank{b: closeKey, drop: 1})
	case m.overlay == overlayPrompt || m.top().InputFocused():
		right = inputGroup()
	case m.overlay == overlayHelp:
		closeHelp := keys.Global.Back
		closeHelp.SetHelp("esc", "close")
		right = group(hintRank{b: keys.Global.Help, drop: 1}, hintRank{b: closeHelp, drop: 0})
	default:
		right = globalGroup()
		normal = true
	}
	left := leftSlot{}
	switch status := m.statusText(); {
	case status != "":
		left = leftSlot{kind: leftStatus, text: status}
	case normal:
		left = hintSlot(m.top().KeyHelp())
	}
	return layoutFooter(m.width, left, right)
}

// hintRank pairs a binding with its drop rank in a right group. more marks
// the hint shown as moreHint while view hints are dropped.
type hintRank struct {
	b    key.Binding
	drop int
	more bool
}

// group renders the right group's hints, in order, leaving out bindings
// that are disabled or have no help.
func group(hs ...hintRank) []footerHint {
	out := make([]footerHint, 0, len(hs))
	for _, h := range hs {
		t := hint(h.b)
		if t == "" {
			continue
		}
		fh := footerHint{text: t, drop: h.drop, key: bindingKey(h.b)}
		if h.more {
			// moreHint is display-only, drawn in place of h.b, so its hint
			// stands for h.b's key.
			fh.more = hint(moreHint)
		}
		out = append(out, fh)
	}
	return out
}

// inputGroup is the right group while an input has the keyboard: `enter`
// is left out before `esc`.
func inputGroup() []footerHint {
	return group(hintRank{b: keys.Input.Submit, drop: 0}, hintRank{b: keys.Input.Cancel, drop: 1})
}

// globalGroup is the right group in the normal mode: `: command` is left
// out first, then `q quit`, then `. actions`, and `? help` (shown as
// `? more` while view hints are dropped) is kept while it fits.
func globalGroup() []footerHint {
	return group(
		hintRank{b: keys.Global.Command, drop: 0},
		hintRank{b: keys.Global.Menu, drop: 2},
		hintRank{b: keys.Global.Help, drop: 3, more: true},
		hintRank{b: keys.Global.Quit, drop: 1},
	)
}

// hintSlot is the footer's left part holding the view hints of bs: one per
// enabled binding that has help, with the key each stands for.
func hintSlot(bs []key.Binding) leftSlot {
	s := leftSlot{kind: leftHints, hints: make([]string, 0, len(bs)), keys: make([]string, 0, len(bs))}
	for _, b := range bs {
		if h := hint(b); h != "" {
			s.hints = append(s.hints, h)
			s.keys = append(s.keys, bindingKey(b))
		}
	}
	return s
}

// bindingKey returns the key a footer hint for b stands for: b's first
// key, which a click on the hint presses (see keyPress). It is not the
// help label, which may name several keys (`1-5/tab`) or a symbol (`↑/k`).
// It is "" for a binding with no key.
func bindingKey(b key.Binding) string {
	if ks := b.Keys(); len(ks) > 0 {
		return ks[0]
	}
	return ""
}

// hint renders b as a footer hint, its key as a keycap followed by its
// description, or returns "" if b is disabled or has no help.
func hint(b key.Binding) string {
	h := b.Help()
	if !b.Enabled() || h.Key == "" {
		return ""
	}
	st := components.Styles
	return st.FooterKey.Render(components.Clean(h.Key)) + " " + st.FooterDesc.Render(components.Clean(h.Desc))
}

// overlayView renders the open dialog, or "" if none is open (the command
// bar is rendered in the footer line instead).
func (m *Model) overlayView() string {
	switch m.overlay {
	case overlayHelp:
		return m.helpView()
	case overlayConfirm:
		return m.confirm.View(m.width)
	case overlayPrompt:
		return m.prompt.View(m.width)
	case overlayMenu:
		return m.menuView()
	}
	return ""
}

// helpEntry is one key of the help overlay. key and desc are Clean text.
type helpEntry struct {
	key, desc string
	enabled   bool // false draws the entry dimmed: its action does not apply now
}

// helpSection is one titled group of keys in the help overlay.
type helpSection struct {
	title   string
	entries []helpEntry
}

// helpSections returns the help overlay's sections, in order: Global, the
// view's actions (titled with the view's name), Toggles, Marking (for a
// Marker) and Navigation. The view's bindings are sorted into sections by
// keys.KindOf, keeping their KeyHelp order. A Positioner's Navigation also
// lists every keys.ListNavigation binding whose keys the view does not
// already report. Bindings without help text are skipped, and sections
// with no entries are left out.
func (m *Model) helpSections() []helpSection {
	top := m.top()
	viewName := "View"
	if crumbs := top.Crumbs(); len(crumbs) > 0 {
		viewName = capitalize(components.Truncate(components.Clean(crumbs[len(crumbs)-1]), 30))
	}
	vk := top.KeyHelp()
	var actions, toggles, nav []key.Binding
	for _, b := range vk {
		switch keys.KindOf(b) {
		case keys.KindToggle:
			toggles = append(toggles, b)
		case keys.KindNavigation:
			nav = append(nav, b)
		default:
			actions = append(actions, b)
		}
	}
	if _, ok := top.(Detailer); ok {
		// The root owns `v`, and it always applies in a list view, so it is
		// never dimmed. It is added here rather than in KeyHelp so the
		// footer never shows it.
		detail := keys.Global.Detail
		detail.SetEnabled(true)
		toggles = append(toggles, detail)
	}
	var marking []key.Binding
	if _, ok := top.(Marker); ok {
		// The marking keys always apply, so they are never dimmed. They are
		// added here rather than in KeyHelp so the footer never shows them.
		mark, markAll := keys.Mark, keys.MarkAll
		mark.SetEnabled(true)
		markAll.SetEnabled(true)
		marking = []key.Binding{mark, markAll}
	}
	if _, ok := top.(Positioner); ok {
		// List views accept the list navigation keys without reporting
		// them. A key list the view does report (such as G, which the logs
		// view reports as follow) is not listed again.
		for _, b := range keys.ListNavigation() {
			reported := slices.ContainsFunc(vk, func(o key.Binding) bool { return slices.Equal(o.Keys(), b.Keys()) })
			if !reported {
				nav = append(nav, b)
			}
		}
	}

	var secs []helpSection
	for _, s := range []struct {
		title string
		bs    []key.Binding
	}{
		{"Global", keys.Global.Bindings()},
		{viewName, actions},
		{"Toggles", toggles},
		{"Marking", marking},
		{"Navigation", nav},
	} {
		sec := helpSection{title: s.title}
		for _, b := range s.bs {
			h := b.Help()
			if h.Key == "" {
				continue
			}
			sec.entries = append(sec.entries, helpEntry{
				key:     components.Clean(h.Key),
				desc:    components.Clean(h.Desc),
				enabled: b.Enabled(),
			})
		}
		if len(sec.entries) > 0 {
			secs = append(secs, sec)
		}
	}
	return secs
}

// helpColumnGap is the space between two columns of the help overlay.
const helpColumnGap = 4

// helpColumnHeight is the number of lines secs take stacked in one column,
// with a blank line between sections.
func helpColumnHeight(secs []helpSection) int {
	h := max(len(secs)-1, 0)
	for _, s := range secs {
		h += 1 + len(s.entries) // the title line and one line per entry
	}
	return h
}

// helpColumnWidths returns the key width (the widest keycap) and the total
// width, in cells, of secs stacked in one column, without rendering them.
// renderColumn uses it too, so a layout measured with it matches what is drawn.
func helpColumnWidths(secs []helpSection) (keyW, width int) {
	for _, s := range secs {
		for _, e := range s.entries {
			keyW = max(keyW, ansi.StringWidth(e.key))
		}
	}
	keyW += 2 // the keycap's padding
	for _, s := range secs {
		width = max(width, 3+ansi.StringWidth(s.title)+2) // `── T ─`
		for _, e := range s.entries {
			width = max(width, keyW+1+ansi.StringWidth(e.desc))
		}
	}
	return keyW, width
}

// renderColumn renders secs stacked in one column, with a blank line
// between sections, and returns its lines and its width in cells. Every
// entry is its key as a keycap (FooterKey, or HelpKeyDim when dimmed),
// filled to the column's key width, a space and its description, so the
// descriptions of every section in the column start at the same cell. Each
// section starts with its title on a rule, `── Title ─…`, as wide as the
// column.
func renderColumn(secs []helpSection) (lines []string, width int) {
	st := components.Styles
	kw, width := helpColumnWidths(secs)
	lines = make([]string, 0, helpColumnHeight(secs))
	for i, s := range secs {
		if i > 0 {
			lines = append(lines, "")
		}
		dashes := width - 3 - ansi.StringWidth(s.title) - 1
		lines = append(lines, st.HelpRule.Render("── ")+st.HelpSection.Render(s.title)+
			st.HelpRule.Render(" "+strings.Repeat("─", max(dashes, 1))))
		for _, e := range s.entries {
			fill := strings.Repeat(" ", kw-ansi.StringWidth(e.key)-2+1)
			if e.enabled {
				lines = append(lines, st.FooterKey.Render(e.key)+fill+e.desc)
			} else {
				lines = append(lines, st.HelpKeyDim.Render(e.key)+fill+st.FooterDesc.Render(e.desc))
			}
		}
	}
	return lines, width
}

// helpSplits returns every way to split k sections into exactly n
// contiguous, non-empty runs, each as the indexes where its runs after the
// first start, in increasing order. With k at most 5 there are at most 16
// splits in all.
func helpSplits(k, n int) [][]int {
	if n < 1 || n > k {
		return nil
	}
	var out [][]int
	var rec func(from, left int, acc []int)
	rec = func(from, left int, acc []int) {
		if left == 0 {
			out = append(out, slices.Clone(acc))
			return
		}
		// Leave room for the runs still to start after this one.
		for i := from; i <= k-left; i++ {
			rec(i+1, left-1, append(acc, i))
		}
	}
	rec(1, n-1, nil)
	return out
}

// helpRuns cuts secs at the starts of a split (see helpSplits).
func helpRuns(secs []helpSection, starts []int) [][]helpSection {
	runs := make([][]helpSection, 0, len(starts)+1)
	prev := 0
	for _, s := range starts {
		runs = append(runs, secs[prev:s])
		prev = s
	}
	return append(runs, secs[prev:])
}

// layoutHelp lays out secs in columns, in order and never splitting a
// section, and returns the help dialog's inner lines (inside its border and
// padding). It uses the fewest columns for which some split fits a dialog
// of maxW x maxH cells; if no split fits the height, the lowest split that
// fits maxW, fewer columns on a tie; if none fits the width either, one
// column. Column widths depend on which sections share a column, so every
// split is tried, not only the lowest one per column count; with at most 5
// sections there are at most 16. Of equally good splits, the one with the
// latest breaks wins, so the left columns are the fuller ones. The lines are
// not cut to maxW: the dialog fits them to its width.
func layoutHelp(secs []helpSection, maxW, maxH int) []string {
	if len(secs) == 0 {
		return nil
	}
	type candidate struct {
		cols   [][]helpSection
		n      int // columns
		height int // the tallest column, in lines
		w, h   int // the dialog's size
	}
	// In column order, and within a column count with earlier breaks first
	// (see helpSplits).
	var cands []candidate
	for n := 1; n <= len(secs); n++ {
		for _, starts := range helpSplits(len(secs), n) {
			c := candidate{cols: helpRuns(secs, starts), n: n}
			for _, col := range c.cols {
				c.height = max(c.height, helpColumnHeight(col))
				_, w := helpColumnWidths(col)
				c.w += w
			}
			c.w += helpColumnGap*(n-1) + 4 // the gaps, the sides and their padding
			c.h = c.height + 2             // the top and bottom edges
			cands = append(cands, c)
		}
	}
	// pick returns the index of the best candidate that ok accepts: fewer
	// columns, then lower, then the latest breaks; or -1.
	pick := func(ok func(candidate) bool) int {
		best := -1
		for i, c := range cands {
			if !ok(c) {
				continue
			}
			// cands is in column order with earlier breaks first, so <=
			// on the height keeps the latest of equally good splits.
			if best < 0 || c.n == cands[best].n && c.height <= cands[best].height {
				best = i
			}
		}
		return best
	}
	best := pick(func(c candidate) bool { return c.w <= maxW && c.h <= maxH })
	if best < 0 {
		// The lowest that fits the width, fewer columns on a tie.
		for i, c := range cands {
			if c.w > maxW {
				continue
			}
			if best < 0 || c.height < cands[best].height ||
				c.height == cands[best].height && c.n == cands[best].n {
				best = i
			}
		}
	}
	if best < 0 {
		best = 0 // one column: the only split with n == 1
	}
	c := cands[best]
	cols := make([][]string, len(c.cols))
	widths := make([]int, len(c.cols))
	for i, col := range c.cols {
		cols[i], widths[i] = renderColumn(col)
	}
	return joinHelpColumns(cols, widths, c.height)
}

// joinHelpColumns puts the columns side by side, height lines tall, each
// column padded to its width and followed by helpColumnGap spaces except the
// last. Every line ends with a full reset, so no style reaches the next
// column.
func joinHelpColumns(cols [][]string, widths []int, height int) []string {
	out := make([]string, height)
	for i := range out {
		var b strings.Builder
		for c, col := range cols {
			l := ""
			if i < len(col) {
				l = col[i]
			}
			w := widths[c]
			if c < len(cols)-1 {
				w += helpColumnGap
			}
			b.WriteString(components.Fit(l, w))
			b.WriteString(ansi.ResetStyle)
		}
		out[i] = b.String()
	}
	return out
}

// helpView renders the help overlay for the top view, sized for the
// terminal's width and the body's height (see helpDialog).
func (m *Model) helpView() string {
	return helpDialog(m.helpSections(), m.width, m.bodyHeight())
}

// helpDialog renders secs in columns (see layoutHelp) in a box drawn in the
// DialogBorder style, with the title "help" on its top edge and the close
// keys on its bottom edge. Every line is at most maxW cells; a dialog taller
// than maxH is clipped by place. With no room for the border (maxW < 4 or
// maxH < 2), it is the bare sections, each line cut to maxW.
func helpDialog(secs []helpSection, maxW, maxH int) string {
	st := components.Styles
	if maxW < 4 || maxH < 2 {
		lines, _ := renderColumn(secs)
		for i, l := range lines {
			// The reset matches the boxed lines: no style reaches past
			// the cut.
			lines[i] = components.Fit(l, max(maxW, 0)) + ansi.ResetStyle
		}
		return strings.Join(lines, "\n")
	}
	inner := layoutHelp(secs, maxW, maxH)
	innerW := 0
	for _, l := range inner {
		innerW = max(innerW, ansi.StringWidth(l))
	}
	w := min(innerW+4, maxW)
	side := st.DialogBorder.Render("│")
	out := make([]string, 0, len(inner)+2)
	out = append(out, components.EdgeLine(w, "╭", "╮", "help", "", false, st.DialogBorder, st.FrameTitle))
	for _, l := range inner {
		out = append(out, side+" "+components.Fit(l, w-4)+ansi.ResetStyle+" "+side)
	}
	out = append(out, components.EdgeLine(w, "╰", "╯", "", helpCloseHint(), true, st.DialogBorder, st.FrameTitle))
	return strings.Join(out, "\n")
}

// helpCloseHint is the help dialog's bottom-edge hint: the keys that close
// it, as keycaps, and "close".
func helpCloseHint() string {
	st := components.Styles
	return st.FooterKey.Render(keys.Global.Help.Help().Key) + " " +
		st.FooterKey.Render(keys.Global.Back.Help().Key) + " " + st.FooterDesc.Render("close")
}

// placeOffset returns the top-left cell, relative to the area, at which a
// dialog of dw x dh cells is centred in an area of width x height cells.
// A dialog larger than the area starts at the area's corner. place and the
// menu's hit-testing both use it, so a click is tested against the menu
// where it is drawn.
func placeOffset(width, height, dw, dh int) (x, y int) {
	return max((width-dw)/2, 0), max((height-dh)/2, 0)
}

// place draws dialog centred over content, which is width x height cells.
// A dialog larger than the area is clipped.
func place(content, dialog string, width, height int) string {
	x, y := placeOffset(width, height, lipgloss.Width(dialog), lipgloss.Height(dialog))
	return lipgloss.NewCompositor(
		lipgloss.NewLayer(content),
		lipgloss.NewLayer(dialog).X(x).Y(y).Z(1),
	).Render()
}

// padLines splits s into exactly height lines of exactly width cells.
func padLines(s string, width, height int) []string {
	lines := strings.Split(s, "\n")
	if len(lines) > height {
		lines = lines[:height]
	}
	for i, l := range lines {
		lines[i] = components.Fit(l, width)
	}
	for len(lines) < height {
		lines = append(lines, strings.Repeat(" ", width))
	}
	return lines
}

// capitalize upper-cases the first letter of s.
func capitalize(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	if n == 0 {
		return s
	}
	return string(unicode.ToUpper(r)) + s[n:]
}

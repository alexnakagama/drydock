package components

import (
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

const (
	// detailMargin is the number of blank cells on each side of every
	// detail pane line.
	detailMargin = 1
	// detailLabelGap is the number of spaces between a section's label
	// column and its values.
	detailLabelGap = 2
	// detailNoValue is shown for a field without a value.
	detailNoValue = "-"
)

// DetailSection is a titled group of fields in the detail pane.
type DetailSection struct {
	Title  string
	Fields []DetailField
}

// DetailField is a labelled field of a DetailSection. Each value is drawn
// on its own line; a field without values shows "-", and so does an empty
// value. In a section whose fields all have an empty label, the values
// start at the section's left edge.
type DetailField struct {
	Label  string // upper case, like a column header (IMAGE, PORTS)
	Values []DetailValue
}

// DetailValue is one value of a DetailField: plain text, or text drawn in
// a row tone, such as a state glyph in the running color or a memory meter
// (see Bar). Text and Tail may come from the engine: RenderDetail cleans
// them.
type DetailValue struct {
	Text string
	// Tail is drawn right after Text and is kept whole when the value is
	// too wide for the pane: Text is cut instead. It holds the part of a
	// value that must stay in view, such as a mount's read-only marker or
	// a network's address. Only when Tail alone leaves no room for a cut
	// Text is the whole value cut from its end.
	Tail string
	Tone Tone // ToneDefault draws the text plain
}

// PlainValue returns a DetailValue drawn without a tone.
func PlainValue(s string) DetailValue { return DetailValue{Text: s} }

// PlainValueTail returns a DetailValue drawn without a tone, whose tail is
// kept in view when the value is cut (see DetailValue.Tail).
func PlainValueTail(s, tail string) DetailValue { return DetailValue{Text: s, Tail: tail} }

// TonedValue returns a DetailValue drawn in tone tn.
func TonedValue(s string, tn Tone) DetailValue { return DetailValue{Text: s, Tone: tn} }

// detailLine is one laid-out line of the pane, before it is drawn. Only
// the lines that are shown are drawn.
type detailLine struct {
	kind     detailLineKind
	text     string // a rule's title, a value's text (uncleaned)
	tail     string // a value's tail (uncleaned), see DetailValue.Tail
	tone     Tone   // a value's tone
	label    string // a field's cleaned label, on its first line only
	labelCol int    // the section's label column width, in cells
	gap      int    // spaces between the label column and the value
}

type detailLineKind uint8

const (
	detailBlank detailLineKind = iota
	detailRule
	detailField
)

// RenderDetail lays out secs for a pane width cells wide and height lines
// tall. It returns exactly height lines of exactly width cells each, so they
// can be joined with other columns without measuring.
//
// Each line has a blank cell on each side. A section starts with its title
// on a rule, like the help overlay's sections, and sections are separated
// by a blank line. A field's label is drawn muted (Styles.DetailLabel),
// padded to the widest label of its section, so the section's values start
// at one column; each further value of the field is on its own line in that
// column. Labels, titles and values are cleaned (see Clean; invalid UTF-8
// and blank text are handled too) and cut with "…" when they do not fit.
//
// When the laid-out lines do not fit in height, the first height-1 are
// shown, followed by `+N more` (Styles.DetailNote), N being the number of
// lines not shown.
func RenderDetail(secs []DetailSection, width, height int) []string {
	if height <= 0 {
		return []string{}
	}
	width = max(width, 0)
	// Only the lines shown are laid out: a field may hold far more values
	// than the pane has lines, and this runs on every frame.
	total := detailLineCount(secs)
	shown, more := total, 0
	if total > height {
		shown, more = height-1, total-(height-1)
	}
	lines := layoutDetail(secs, shown)

	// leftM + inner + rightM == width, at every width.
	leftM := min(detailMargin, width)
	inner := max(width-2*detailMargin, 0)
	rightM := width - leftM - inner
	left, right := strings.Repeat(" ", leftM), strings.Repeat(" ", rightM)
	blank := strings.Repeat(" ", width)

	out := make([]string, 0, height)
	for _, l := range lines {
		if l.kind == detailBlank || inner == 0 {
			out = append(out, blank)
			continue
		}
		out = append(out, left+l.render(inner)+right)
	}
	if more > 0 {
		note := ""
		if inner > 0 {
			note = padRight(styled(Styles.DetailNote.Render, Truncate("+"+strconv.Itoa(more)+" more", inner)), inner)
		}
		out = append(out, left+note+right)
	}
	for len(out) < height {
		out = append(out, blank)
	}
	return out
}

// detailLineCount returns the number of lines secs take: a rule per
// section, a blank line between sections and a line per value, or per
// field without values.
func detailLineCount(secs []DetailSection) int {
	n := max(len(secs)-1, 0) // the blank lines between sections
	for _, s := range secs {
		n++ // the rule
		for _, f := range s.Fields {
			n += max(len(f.Values), 1)
		}
	}
	return n
}

// layoutDetail returns the first limit lines secs take (see
// detailLineCount), in order, without drawing them.
func layoutDetail(secs []DetailSection, limit int) []detailLine {
	lines := make([]detailLine, 0, max(limit, 0))
	for i, s := range secs {
		if len(lines) >= limit {
			break
		}
		if i > 0 {
			lines = append(lines, detailLine{kind: detailBlank})
		}
		lines = append(lines, detailLine{kind: detailRule, text: s.Title})

		labels := make([]string, len(s.Fields))
		labelW := 0
		for j, f := range s.Fields {
			labels[j] = cleanDetail(f.Label)
			labelW = max(labelW, ansi.StringWidth(labels[j]))
		}
		gap := detailLabelGap
		if labelW == 0 { // no labels: the values start at the left
			gap = 0
		}
		for j, f := range s.Fields {
			base := detailLine{kind: detailField, label: labels[j], labelCol: labelW, gap: gap}
			vals := f.Values
			if len(vals) == 0 {
				vals = []DetailValue{{}} // drawn as detailNoValue
			}
			for k, v := range vals {
				if len(lines) >= limit {
					break
				}
				l := base
				if k > 0 {
					l.label = ""
				}
				l.text, l.tail, l.tone = v.Text, v.Tail, v.Tone
				lines = append(lines, l)
			}
		}
	}
	return lines[:min(len(lines), max(limit, 0))]
}

// render draws a rule or field line exactly inner cells wide (inner > 0).
func (l detailLine) render(inner int) string {
	st := &Styles
	if l.kind == detailRule {
		return renderDetailRule(cleanDetail(l.text), inner)
	}

	// Give the value at least one cell: when the label column and the gap
	// leave none, the labels are cut first, then the gap goes.
	labelCol, gap := l.labelCol, l.gap
	if labelCol+gap >= inner {
		labelCol = max(inner-gap-1, 0)
		if labelCol == 0 {
			gap = 0
		}
	}
	valueRoom := inner - labelCol - gap

	var b strings.Builder
	if labelCol > 0 {
		b.WriteString(padRight(styled(st.DetailLabel.Render, Truncate(l.label, labelCol)), labelCol))
	}
	b.WriteString(strings.Repeat(" ", gap))

	text, kind := fitValue(cleanDetail(l.text), cleanDetail(l.tail), valueRoom), l.tone.kind()
	if text == "" {
		text, kind = Truncate(detailNoValue, valueRoom), KindNone
	}
	b.WriteString(padRight(RenderSpans(text, []Span{{End: len(text), Kind: kind}}), valueRoom))
	return b.String()
}

// fitValue joins a value's cleaned text and tail, cut to room cells. When
// they do not fit, text is cut so the tail stays whole: first the spaces
// that pad text to a column, then text itself, with "…". When the tail
// leaves text fewer than two cells (a character and "…"), the joined value
// is cut from its end instead.
func fitValue(text, tail string, room int) string {
	tw := ansi.StringWidth(tail)
	if ansi.StringWidth(text)+tw <= room || tail == "" || room-tw < 2 {
		return Truncate(text+tail, room)
	}
	return Truncate(strings.TrimRight(text, " "), room-tw) + tail
}

// renderDetailRule draws a section's title on a rule, `── Title ─…`,
// exactly width cells wide (width > 0). title must be cleaned (see
// cleanDetail). A title that leaves no room for the rule around it is cut;
// one that would show as nothing but "…" is dropped.
func renderDetailRule(title string, width int) string {
	st := &Styles
	const lead, trail = "── ", " ─" // the shortest rule around a title
	room := width - ansi.StringWidth(lead) - ansi.StringWidth(trail)
	cut := Truncate(title, room) // "" for an empty title or no room
	if cut == "" || cut != title && strings.TrimSuffix(cut, "…") == "" {
		return st.HelpRule.Render(strings.Repeat("─", width))
	}
	title = cut
	dashes := width - ansi.StringWidth(lead) - ansi.StringWidth(title) - 1
	return st.HelpRule.Render(lead) + st.HelpSection.Render(title) +
		st.HelpRule.Render(" "+strings.Repeat("─", dashes))
}

// cleanDetail makes engine text safe for one pane line (see Clean). It also
// replaces each invalid UTF-8 sequence with U+FFFD, which a terminal draws
// in one cell, so the width it is measured at is the width it is drawn at.
// Text that is nothing but spaces becomes "", so it counts as no value.
func cleanDetail(s string) string {
	s = Clean(strings.ToValidUTF8(s, "\uFFFD"))
	if strings.TrimSpace(s) == "" {
		return ""
	}
	return s
}

// styled renders s with render, and an empty s as nothing rather than as a
// bare pair of escape sequences.
func styled(render func(...string) string, s string) string {
	if s == "" {
		return ""
	}
	return render(s)
}

// padRight pads s, which may hold styling, with spaces to width cells.
func padRight(s string, width int) string {
	if pad := width - ansi.StringWidth(s); pad > 0 {
		return s + strings.Repeat(" ", pad)
	}
	return s
}

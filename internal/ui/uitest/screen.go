package uitest

import (
	"slices"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// Location returns the breadcrumb a screen shows, wherever it is drawn:
// the header's breadcrumb when it has more than the brand mark, otherwise
// the brand mark followed by the frame title, if a frame is drawn with
// one. screen is the whole screen as plain text (ANSI sequences stripped).
// A dialog drawn over the frame's top edge can hide the title, so read the
// location with no overlay open.
//
// It reads both the header that shows the whole breadcrumb and the one that
// shows only `drydock` while the frame title shows the rest, so a location
// check holds wherever the breadcrumb is drawn. A shortened title keeps its
// `…`, as in `drydock > … > web > logs`.
func Location(screen string) string {
	lines := strings.Split(screen, "\n")
	crumbs := HeaderCrumbs(lines[0])
	if strings.Contains(crumbs, " > ") || len(lines) < 3 {
		return crumbs
	}
	// A frame is only drawn below the tab strip, so its top edge is the
	// third line.
	if title, ok := FrameTitle(lines[2]); ok && title != "" {
		return crumbs + " > " + title
	}
	return crumbs
}

// HeaderCrumbs returns the brand mark or breadcrumb at the left of a plain
// header line: the text up to the first indicator, written ` [x]` or as a
// pill (whose padding makes a gap of two spaces), or up to the gap before
// the header's right side. A breadcrumb cut to fit ends in an ellipsis that
// the right side may follow with no gap; the ellipsis of a shortened
// segment is followed by a space (or ends the line).
func HeaderCrumbs(header string) string {
	s := strings.TrimSpace(header)
	for _, stop := range []string{" [", "  "} {
		if i := strings.Index(s, stop); i >= 0 {
			s = s[:i]
		}
	}
	for i := 0; ; {
		j := strings.Index(s[i:], "…")
		if j < 0 {
			return s
		}
		end := i + j + len("…")
		if end < len(s) && s[end] != ' ' {
			return s[:end]
		}
		i = end
	}
}

// FrameTitle returns the title of a frame's plain top edge,
// `╭─ title ──── pos ─╮`, and whether line is a frame's top edge at all: it
// starts with `╭─` and ends with `─╮`, its corners. A top edge without a
// title gives "", including one with only the position: a title is
// followed by at least two dashes before the corner, the position by one.
func FrameTitle(line string) (string, bool) {
	rest, ok := strings.CutPrefix(line, "╭─")
	if !ok || !strings.HasSuffix(rest, "─╮") {
		return "", false
	}
	rest, ok = strings.CutPrefix(rest, " ")
	if !ok {
		return "", true // only dashes up to the position or the corner
	}
	title, after, _ := strings.Cut(rest, " ─")
	if after == "╮" {
		return "", true // the position, right before the corner
	}
	return title, true
}

// Pills returns the texts of the mode indicators in a rendered header line,
// in order. header carries its ANSI sequences, and bar is any text rendered
// in the header bar's style, whose background tells the bar from the pills.
//
// An indicator drawn as a pill is a span (a run ending in a full reset)
// whose leading SGR sequence does not carry the bar's background; its
// padding is trimmed. A header whose indicators are bracketed text on the
// bar, ` [x]`, gives their texts without the brackets. A header with
// neither gives nil. Pills are told apart by their color, so header must be
// rendered with color, as the views render it in tests.
func Pills(header, bar string) []string {
	barParams, _ := sgrParams(bar)
	var out []string
	if barParams != "" {
		for _, seg := range strings.Split(header, ansi.ResetStyle) {
			params, ok := sgrParams(seg)
			if !ok || strings.Contains(";"+params+";", ";"+barParams+";") {
				continue
			}
			if text := strings.TrimSpace(ansi.Strip(seg)); text != "" {
				out = append(out, text)
			}
		}
	}
	if out != nil {
		return out
	}
	rest := strings.TrimSpace(ansi.Strip(header))
	for {
		i := strings.Index(rest, " [")
		if i < 0 {
			return out
		}
		rest = rest[i+2:]
		j := strings.Index(rest, "]")
		if j < 0 {
			return out
		}
		out = append(out, rest[:j])
		rest = rest[j+1:]
	}
}

// HasPills reports whether want appears in got as a run of consecutive
// pills, in order. With no want it reports true.
func HasPills(got []string, want ...string) bool {
	for i := 0; i+len(want) <= len(got); i++ {
		if slices.Equal(got[i:i+len(want)], want) {
			return true
		}
	}
	return len(want) == 0
}

// sgrParams returns the parameters of the SGR sequence s starts with, and
// whether it starts with one.
func sgrParams(s string) (string, bool) {
	rest, ok := strings.CutPrefix(s, "\x1b[")
	if !ok {
		return "", false
	}
	params, _, ok := strings.Cut(rest, "m")
	return params, ok
}

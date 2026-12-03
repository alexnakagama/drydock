package components

import (
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// EdgeMinTitle is the narrowest title an edge (see EdgeLine) shows;
// with less room the title and the spaces around it are left out.
const EdgeMinTitle = 2

// EdgeLine lays out one horizontal edge of a box, exactly width cells wide,
// as `L─ title ──── right ─R`, where left and right are the edge's corners
// ("╭" and "╮", or "╰" and "╯"), each one cell wide. The left corner may
// also be "", for a segment that continues an edge drawn to its left (the
// detail pane's part of the frame's top edge, after the divider's `┬`): the
// segment then starts with its dash, is still exactly width cells wide, and
// its title gets the corner's cell. The dashes and corners
// are drawn in border, and title in titleStyle.
//
// title and rightText are either empty, and then left out with the spaces
// around them, or text. title is plain text. rightText is plain text drawn
// in the Position style, unless rightRendered is set: then it is already
// styled, and it is never shortened or restyled, but left out whole when it
// does not fit. The right text wins: it is shown and the title gets what is
// left, shortened with an ellipsis, or is left out with less than
// EdgeMinTitle cells. A plain right text too wide for the edge itself is
// shortened too. Below 4 cells (no room for the corners and a dash each) the
// edge is only dashes.
//
// Plain text must already be safe to render (see Clean).
func EdgeLine(width int, left, right, title, rightText string, rightRendered bool, border, titleStyle lipgloss.Style) string {
	if width < 4 {
		return border.Render(strings.Repeat("─", max(width, 0)))
	}
	rightText, rightW, avail := edgeLayout(width, rightText, rightRendered)
	if left == "" {
		avail++ // edgeLayout counts a one-cell left corner
	}
	if title != "" && avail >= EdgeMinTitle {
		title = Truncate(title, avail)
	} else {
		title = ""
	}
	head := left + "─"
	if title != "" {
		head += " "
	}
	fill := width - ansi.StringWidth(head) - ansi.StringWidth(title) - rightW
	if title != "" {
		fill-- // the space after the title
	}
	var b strings.Builder
	b.WriteString(border.Render(head))
	if title != "" {
		b.WriteString(titleStyle.Render(title))
		b.WriteString(border.Render(" " + strings.Repeat("─", max(fill, 0))))
	} else {
		b.WriteString(border.Render(strings.Repeat("─", max(fill, 0))))
	}
	if rightText != "" {
		b.WriteString(border.Render(" "))
		if rightRendered {
			// A full reset keeps the pre-styled text's attributes from
			// reaching the corner.
			b.WriteString(rightText + ansi.ResetStyle)
		} else {
			b.WriteString(Styles.Position.Render(rightText))
		}
		b.WriteString(border.Render(" ─" + right))
	} else {
		b.WriteString(border.Render("─" + right))
	}
	return b.String()
}

// EdgeTitleRoom returns the widest title, in cells, that EdgeLine shows
// whole (without an ellipsis) on an edge width cells wide with rightText at
// its right, rightRendered as EdgeLine takes it: the right text is shortened
// or left out first, as EdgeLine does, and the title gets what is left. A
// title wider than the room is shortened with an ellipsis. With less than
// EdgeMinTitle cells left, EdgeLine shows no title, and the room is 0.
//
// A caller that shortens its title some other way (for example from the
// front) measures it against this room, so it and EdgeLine cannot disagree.
func EdgeTitleRoom(width int, rightText string, rightRendered bool) int {
	if width < 4 {
		return 0
	}
	_, _, avail := edgeLayout(width, rightText, rightRendered)
	if avail < EdgeMinTitle {
		return 0
	}
	return avail
}

// edgeLayout lays out the right end of an edge width cells wide (at least
// 4): the right text it shows (rightText shortened, or "" when left out),
// the cells that end takes (the text with a space each side, a dash and the
// corner), and the room left for the title.
func edgeLayout(width int, rightText string, rightRendered bool) (shown string, rightW, titleRoom int) {
	// The corners with one dash each take 4 cells, and the right text the
	// spaces around it.
	room := width - 4 - 2
	if rightRendered {
		if ansi.StringWidth(rightText) > room {
			rightText = ""
		}
	} else {
		// Truncate returns "" when not even one cell is left.
		rightText = Truncate(rightText, room)
	}
	rightW = 2 // "─R"
	if rightText != "" {
		rightW += 1 + ansi.StringWidth(rightText) + 1
	}
	// The title needs its 2 spaces and at least one dash before the right
	// text or the corner.
	return rightText, rightW, width - 2 - rightW - 2 - 1
}

// edgeKeySep separates the keys on an edge, as in the footer.
const edgeKeySep = "  "

// edgeKeys renders bindings as keycap hints for the right of a box's bottom
// edge that is width cells wide: each binding's key as a FooterKey keycap,
// a space and its description in FooterDesc, joined by two spaces. Disabled
// bindings and bindings without help are skipped. Keys are never cut: while
// the hints are wider than the edge allows a rendered right text (width - 6,
// see EdgeLine), the last one is left out, and "" is returned when not even
// the first fits. The result is meant for EdgeLine with rightRendered set.
func edgeKeys(width int, bindings ...key.Binding) string {
	parts := make([]string, 0, len(bindings))
	for _, b := range bindings {
		h := b.Help()
		if !b.Enabled() || h.Key == "" {
			continue
		}
		parts = append(parts, Styles.FooterKey.Render(Clean(h.Key))+" "+Styles.FooterDesc.Render(Clean(h.Desc)))
	}
	room := width - 4 - 2
	for n := len(parts); n > 0; n-- {
		if s := strings.Join(parts[:n], edgeKeySep); ansi.StringWidth(s) <= room {
			return s
		}
	}
	return ""
}

package components

import "github.com/charmbracelet/x/ansi"

// WrapBreaks returns where each screen row of text starts when the text is
// wrapped to rows width cells wide: the cell offset (from the start of the
// text) of the first cluster of every row. The first element is always 0, so
// the result has one element per row and an empty text takes one row.
//
// Rows are cut between grapheme clusters, measured with the width function
// that ansi.StringWidth and ansi.Cut use, so ansi.Cut(s, b[k], b[k+1]) never
// splits a character and the rows read in order are exactly the text. A
// cluster that does not fit at the end of a row starts the next one. A row
// always holds at least one cluster, so a cluster wider than width (a 2-cell
// character at width 1) gets a row of its own, wider than width: whoever draws
// the row cuts it, as for any too-wide line. A width below 1 counts as 1.
//
// text must be plain and display-safe (see Clean): it holds no ANSI sequences.
func WrapBreaks(text string, width int) []int {
	width = max(width, 1)
	breaks := []int{0}
	if isPrintableASCII(text) {
		// One cell per byte: the rows are fixed-size slices.
		for off := width; off < len(text); off += width {
			breaks = append(breaks, off)
		}
		return breaks
	}
	col, rowWidth := 0, 0
	for rest := text; rest != ""; {
		cluster, w := ansi.FirstGraphemeCluster(rest, ansi.GraphemeWidth)
		if cluster == "" { // cannot happen for a non-empty string; never loop forever
			break
		}
		rest = rest[len(cluster):]
		// A zero-width cluster never starts a row: it stays with the cluster
		// before it, as ansi.Cut keeps it on the left of a cut.
		if w > 0 && rowWidth > 0 && rowWidth+w > width {
			breaks = append(breaks, col)
			rowWidth = 0
		}
		rowWidth += w
		col += w
	}
	return breaks
}

// isPrintableASCII reports whether every byte of s is a printable ASCII
// character, which takes exactly one cell.
func isPrintableASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] > 0x7e {
			return false
		}
	}
	return true
}

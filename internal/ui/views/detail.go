package views

import (
	"slices"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/moby/moby/api/types/container"

	"github.com/alexnakagama/drydock/internal/store"
	"github.com/alexnakagama/drydock/internal/ui/components"
)

// maxDetailNameColumn bounds the column that names are padded to in the
// detail pane's two-part values (a network and its address, a container and
// its service), so one long name does not push every second part out of
// the pane. A name wider than it is followed by a single space instead.
const maxDetailNameColumn = 24

// detailText makes engine text safe to measure and draw on one pane line:
// control sequences and line breaks are replaced (see components.Clean), and
// so is invalid UTF-8, so the width it is measured at is the width it is
// drawn at. components.RenderDetail cleans every value again.
func detailText(s string) string {
	return components.Clean(strings.ToValidUTF8(s, "�"))
}

// plainValues returns texts as plain detail values, cleaned.
func plainValues(texts ...string) []components.DetailValue {
	vals := make([]components.DetailValue, 0, len(texts))
	for _, s := range texts {
		vals = append(vals, components.PlainValue(detailText(s)))
	}
	return vals
}

// field returns a detail field labelled label with the given plain values,
// cleaned, leaving out those that are empty or blank: a field left without
// values shows "-".
func field(label string, texts ...string) components.DetailField {
	vals := plainValues(texts...)
	vals = slices.DeleteFunc(vals, func(v components.DetailValue) bool { return strings.TrimSpace(v.Text) == "" })
	if len(vals) == 0 {
		vals = nil
	}
	return components.DetailField{Label: label, Values: vals}
}

// toneValue returns text, cleaned, after the state glyph of tone (see
// toneGlyph) and drawn in tone, as a list's state cell shows it.
func toneValue(tn components.Tone, text string) components.DetailValue {
	return components.TonedValue(toneGlyph(tn)+" "+detailText(text), tn)
}

// containerValues returns one value per container, in the given order: its
// name after its state glyph, in its state's tone.
func containerValues(cs []container.Summary) []components.DetailValue {
	vals := make([]components.DetailValue, len(cs))
	for i, c := range cs {
		vals[i] = toneValue(containerTone(c.State), store.ContainerName(c))
	}
	return vals
}

// pairColumn returns the width the first parts of pairs are padded to: the
// widest of them, at most maxDetailNameColumn. firsts must be cleaned.
func pairColumn(firsts []string) int {
	w := 0
	for _, s := range firsts {
		w = max(w, ansi.StringWidth(s))
	}
	return min(w, maxDetailNameColumn)
}

// pair joins first and second, both cleaned, with first fitted to col cells
// (see pairColumn) so the second parts of a field line up: a first part
// wider than col is cut with "…", so a long name never pushes the second
// part out of the pane. An empty second part leaves first alone, uncut.
func pair(first, second string, col int) string {
	if second == "" {
		return first
	}
	return components.Fit(first, col) + " " + second
}

// pairTail is pair split for a DetailValue: first padded to col cells as
// its text, and " "+second as its tail, so a narrow pane cuts first and
// keeps second whole (see components.DetailValue.Tail). An empty second
// part gives first alone and no tail.
func pairTail(first, second string, col int) (text, tail string) {
	if second == "" {
		return first, ""
	}
	return components.Fit(first, col), " " + second
}

// maxMountSource bounds the width of a mount's source in the detail pane,
// so its destination has room beside it. The read-only marker is a value
// tail, which the pane keeps in view whatever the width.
const maxMountSource = 24

// shortPath fits path, cleaned, to width cells by cutting its start, which
// keeps the most specific part of a path: "…/volumes/data/_data".
func shortPath(path string, width int) string {
	if ansi.StringWidth(path) <= width {
		return path
	}
	return "…" + ansi.TruncateLeft(path, ansi.StringWidth(path)-width+1, "")
}

package components

import (
	"image/color"

	"charm.land/lipgloss/v2"
)

// palette is the set of colors a StyleSet is built from (ANSI 256 colors).
type palette struct {
	accent  color.Color // blue
	muted   color.Color // grey
	success color.Color // green
	error   color.Color // red
	warn    color.Color // orange

	onAccent  color.Color // text drawn on an accent background
	bar       color.Color // header bar background
	selection color.Color // selected-row background, a subtle accent tint
	keycap    color.Color // footer keycap background, a few steps from bar

	matchBg color.Color // search-match highlight background
	matchFg color.Color // text drawn on matchBg
}

// darkPalette is used on dark terminal backgrounds, and until the terminal
// reports its background.
var darkPalette = palette{
	accent:    lipgloss.Color("39"),
	muted:     lipgloss.Color("245"),
	success:   lipgloss.Color("42"),
	error:     lipgloss.Color("203"),
	warn:      lipgloss.Color("214"),
	onAccent:  lipgloss.Color("16"),
	bar:       lipgloss.Color("235"),
	selection: lipgloss.Color("24"),
	keycap:    lipgloss.Color("238"),
	matchBg:   lipgloss.Color("220"),
	matchFg:   lipgloss.Color("16"),
}

// lightPalette uses darker shades of the same hues, so text stays readable
// on light terminal backgrounds, the header bar included.
var lightPalette = palette{
	accent:    lipgloss.Color("25"),
	muted:     lipgloss.Color("240"),
	success:   lipgloss.Color("28"),
	error:     lipgloss.Color("160"),
	warn:      lipgloss.Color("130"),
	onAccent:  lipgloss.Color("231"),
	bar:       lipgloss.Color("255"),
	selection: lipgloss.Color("153"),
	keycap:    lipgloss.Color("252"),
	matchBg:   lipgloss.Color("222"),
	matchFg:   lipgloss.Color("16"),
}

// StyleSet holds every style used by drydock's UI, so the look is defined
// in one place.
type StyleSet struct {
	// Dark reports whether the set was built for a dark terminal
	// background.
	Dark bool

	// Header and footer.
	// Every style drawn inside the header line carries the bar background,
	// because each styled span ends with a full attribute reset, except
	// HeaderPill: a mode pill is the one span drawn on its own background.
	Header       lipgloss.Style
	HeaderBar    lipgloss.Style // the header line's background, alone
	Breadcrumb   lipgloss.Style
	Crumb        lipgloss.Style // the brand mark and the last (current) breadcrumb segment
	Indicator    lipgloss.Style // the active context's label
	HeaderPill   lipgloss.Style // a mode indicator: padded by one cell on the keycap background, so it stays apart without color
	Connected    lipgloss.Style
	Connecting   lipgloss.Style
	Disconnected lipgloss.Style
	FooterKey    lipgloss.Style // a keycap: the key padded by one cell on a subtle background
	FooterDesc   lipgloss.Style

	// Resource tab strip, the rule or frame below it, and list position.
	TabPillActive lipgloss.Style // the active tab, as a filled pill
	TabPill       lipgloss.Style // an inactive tab, padded like TabPillActive
	Rule          lipgloss.Style
	FrameBorder   lipgloss.Style // the content frame's edges and sides
	FrameTitle    lipgloss.Style // the top view's title in the frame's top edge
	ScrollThumb   lipgloss.Style // the scrollbar thumb on the frame's right side; its ┃ glyph shows without color
	Position      lipgloss.Style

	// Status area (the footer line's left part).
	StatusSuccess  lipgloss.Style
	StatusError    lipgloss.Style
	StatusProgress lipgloss.Style
	StatusInfo     lipgloss.Style // a note about the UI itself, without a glyph

	// Table.
	TableHeader     lipgloss.Style
	TableSelected   lipgloss.Style // the selected row's background bar
	SelectionMarker lipgloss.Style // the selected row's gutter marker
	Mark            lipgloss.Style // a marked row's gutter glyph; foreground only, so plain without color
	MarkSelected    lipgloss.Style // the glyph on the selected row: Mark over the selection bar
	Empty           lipgloss.Style
	RowGood         lipgloss.Style // unselected row with ToneGood
	RowWarn         lipgloss.Style // unselected row with ToneWarn
	RowDim          lipgloss.Style // unselected row with ToneDim
	RowBad          lipgloss.Style // unselected row or cell with ToneBad

	// Overlays and inputs.
	DialogTitle   lipgloss.Style
	DialogBorder  lipgloss.Style // the help and prompt dialogs' hand-drawn edges and sides, in the accent color
	ConfirmBorder lipgloss.Style // a confirmation's hand-drawn edges and sides, in the error color
	DialogNote    lipgloss.Style // a confirmation body line that is a note, not an affected item
	DialogField   lipgloss.Style // a prompt's input field: the keycap background, to the field's width
	HelpKeyDim    lipgloss.Style // a key that does not apply: a FooterKey keycap with muted, non-bold text
	HelpSection   lipgloss.Style // a help section's title, drawn on its HelpRule
	HelpRule      lipgloss.Style // the rule a help section's title sits on
	InputPrompt   lipgloss.Style

	// Detail pane (see RenderDetail). Section titles reuse HelpSection on
	// a HelpRule.
	DetailLabel lipgloss.Style // a field's label
	DetailNote  lipgloss.Style // a line about the pane itself, such as `+N more`

	// Inspection JSON tokens (see SpanKind).
	JSONKey    lipgloss.Style
	JSONString lipgloss.Style
	JSONNumber lipgloss.Style // numbers and the literals true, false, null
	JSONPunct  lipgloss.Style

	// Log lines.
	LogTime     lipgloss.Style // a leading timestamp
	LogError    lipgloss.Style
	LogWarn     lipgloss.Style
	LogDebug    lipgloss.Style
	SearchMatch lipgloss.Style // underlined, so it shows without color
	// SearchMatchCurrent is SearchMatch in reverse video: the matches on the
	// current match's line, distinct from the others without color too.
	SearchMatchCurrent lipgloss.Style
}

// NewStyles returns the style set for a dark (dark true) or light terminal
// background. Only colors differ between the two; text attributes, padding
// and borders are the same.
func NewStyles(dark bool) StyleSet {
	p := lightPalette
	if dark {
		p = darkPalette
	}
	return StyleSet{
		Dark: dark,

		Header:       lipgloss.NewStyle().Bold(true),
		HeaderBar:    lipgloss.NewStyle().Background(p.bar),
		Breadcrumb:   lipgloss.NewStyle().Foreground(p.muted).Background(p.bar),
		Crumb:        lipgloss.NewStyle().Bold(true).Foreground(p.accent).Background(p.bar),
		Indicator:    lipgloss.NewStyle().Foreground(p.warn).Background(p.bar),
		HeaderPill:   lipgloss.NewStyle().Foreground(p.warn).Background(p.keycap).Padding(0, 1),
		Connected:    lipgloss.NewStyle().Foreground(p.success).Background(p.bar),
		Connecting:   lipgloss.NewStyle().Foreground(p.warn).Background(p.bar),
		Disconnected: lipgloss.NewStyle().Bold(true).Foreground(p.error).Background(p.bar),
		FooterKey:    lipgloss.NewStyle().Bold(true).Foreground(p.accent).Background(p.keycap).Padding(0, 1),
		FooterDesc:   lipgloss.NewStyle().Foreground(p.muted),

		TabPillActive: lipgloss.NewStyle().Bold(true).Foreground(p.onAccent).Background(p.accent).Padding(0, 1),
		TabPill:       lipgloss.NewStyle().Foreground(p.muted).Padding(0, 1),
		Rule:          lipgloss.NewStyle().Foreground(p.muted),
		FrameBorder:   lipgloss.NewStyle().Foreground(p.muted),
		FrameTitle:    lipgloss.NewStyle().Bold(true).Foreground(p.accent),
		ScrollThumb:   lipgloss.NewStyle().Foreground(p.accent),
		Position:      lipgloss.NewStyle().Foreground(p.muted),

		StatusSuccess:  lipgloss.NewStyle().Foreground(p.success),
		StatusError:    lipgloss.NewStyle().Foreground(p.error),
		StatusInfo:     lipgloss.NewStyle().Foreground(p.muted),
		StatusProgress: lipgloss.NewStyle().Foreground(p.accent),

		TableHeader:     lipgloss.NewStyle().Bold(true).Foreground(p.muted),
		TableSelected:   lipgloss.NewStyle().Bold(true).Background(p.selection),
		SelectionMarker: lipgloss.NewStyle().Foreground(p.accent),
		Mark:            lipgloss.NewStyle().Foreground(p.success),
		MarkSelected:    lipgloss.NewStyle().Bold(true).Background(p.selection).Foreground(p.success),
		Empty:           lipgloss.NewStyle().Foreground(p.muted).Italic(true),
		RowGood:         lipgloss.NewStyle().Foreground(p.success),
		RowWarn:         lipgloss.NewStyle().Foreground(p.warn),
		RowDim:          lipgloss.NewStyle().Foreground(p.muted),
		RowBad:          lipgloss.NewStyle().Foreground(p.error),

		DialogTitle:   lipgloss.NewStyle().Bold(true),
		DialogBorder:  lipgloss.NewStyle().Foreground(p.accent),
		ConfirmBorder: lipgloss.NewStyle().Foreground(p.error),
		DialogNote:    lipgloss.NewStyle().Foreground(p.muted),
		DialogField:   lipgloss.NewStyle().Background(p.keycap),
		HelpKeyDim:    lipgloss.NewStyle().Foreground(p.muted).Background(p.keycap).Padding(0, 1),
		HelpSection:   lipgloss.NewStyle().Bold(true).Foreground(p.accent),
		HelpRule:      lipgloss.NewStyle().Foreground(p.muted),
		InputPrompt:   lipgloss.NewStyle().Bold(true).Foreground(p.accent),

		DetailLabel: lipgloss.NewStyle().Foreground(p.muted),
		DetailNote:  lipgloss.NewStyle().Foreground(p.muted),

		JSONKey:    lipgloss.NewStyle().Foreground(p.accent),
		JSONString: lipgloss.NewStyle().Foreground(p.success),
		JSONNumber: lipgloss.NewStyle().Foreground(p.warn),
		JSONPunct:  lipgloss.NewStyle().Foreground(p.muted),

		LogTime:     lipgloss.NewStyle().Foreground(p.muted),
		LogError:    lipgloss.NewStyle().Bold(true).Foreground(p.error),
		LogWarn:     lipgloss.NewStyle().Foreground(p.warn),
		LogDebug:    lipgloss.NewStyle().Foreground(p.muted),
		SearchMatch: lipgloss.NewStyle().Foreground(p.matchFg).Background(p.matchBg).Underline(true),
		SearchMatchCurrent: lipgloss.NewStyle().Foreground(p.matchFg).Background(p.matchBg).
			Underline(true).Reverse(true),
	}
}

// Styles is the style set used by every component and view. It starts as
// the dark set; the root model replaces it when the terminal reports its
// background color. Like the rest of the UI state, it is only read and
// written on the Bubble Tea event loop.
var Styles = NewStyles(true)

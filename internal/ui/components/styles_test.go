package components

import (
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestContentStylesRenderStyled(t *testing.T) {
	for _, dark := range []bool{true, false} {
		s := NewStyles(dark)
		for name, st := range map[string]lipgloss.Style{
			"JSONKey":            s.JSONKey,
			"JSONString":         s.JSONString,
			"JSONNumber":         s.JSONNumber,
			"JSONPunct":          s.JSONPunct,
			"LogTime":            s.LogTime,
			"LogError":           s.LogError,
			"LogWarn":            s.LogWarn,
			"LogDebug":           s.LogDebug,
			"SearchMatch":        s.SearchMatch,
			"SearchMatchCurrent": s.SearchMatchCurrent,
		} {
			if got := st.Render("sample"); got == "sample" {
				t.Errorf("dark=%v: %s renders plain text", dark, name)
			}
		}
		if !s.SearchMatch.GetUnderline() {
			t.Errorf("dark=%v: SearchMatch is not underlined", dark)
		}
		// The underline must reach the terminal, not only the style.
		if s.SearchMatch.Render("x") == s.SearchMatch.Underline(false).Render("x") {
			t.Errorf("dark=%v: SearchMatch output has no underline", dark)
		}
		// The current match differs from the others without color too.
		if !s.SearchMatchCurrent.GetUnderline() || !s.SearchMatchCurrent.GetReverse() || s.SearchMatch.GetReverse() {
			t.Errorf("dark=%v: SearchMatchCurrent must be underlined and reversed, SearchMatch not reversed", dark)
		}
		if s.SearchMatchCurrent.Render("x") == s.SearchMatch.Render("x") {
			t.Errorf("dark=%v: SearchMatchCurrent output is the same as SearchMatch", dark)
		}
		if !s.LogError.GetBold() {
			t.Errorf("dark=%v: LogError is not bold", dark)
		}
	}
	if NewStyles(true).SearchMatch.Render("x") == NewStyles(false).SearchMatch.Render("x") {
		t.Error("SearchMatch is the same on both palettes")
	}
}

// RowBad is the error color on both palettes, and stands apart from the
// other row tones, so a critical cell is visible inside a good or warn row.
func TestRowBadUsesErrorColor(t *testing.T) {
	for _, tc := range []struct {
		dark bool
		p    palette
	}{{true, darkPalette}, {false, lightPalette}} {
		s := NewStyles(tc.dark)
		if got := s.RowBad.GetForeground(); got != tc.p.error {
			t.Errorf("dark=%v: RowBad foreground %v, want the error color %v", tc.dark, got, tc.p.error)
		}
		if s.RowBad.GetBackground() != (lipgloss.NoColor{}) || s.RowBad.GetBold() {
			t.Errorf("dark=%v: RowBad sets more than its foreground", tc.dark)
		}
		bad := s.RowBad.Render("x")
		for name, other := range map[string]lipgloss.Style{"RowGood": s.RowGood, "RowWarn": s.RowWarn, "RowDim": s.RowDim} {
			if bad == other.Render("x") {
				t.Errorf("dark=%v: RowBad renders like %s", tc.dark, name)
			}
		}
		if bad == "x" {
			t.Errorf("dark=%v: RowBad renders plain text", tc.dark)
		}
	}
}

// Mark sets only a foreground, so it is plain text without color and keeps
// the selection bar when drawn over it, and it differs from the selection
// marker so a marked selected row shows both.
func TestMarkStyle(t *testing.T) {
	for _, tc := range []struct {
		dark bool
		p    palette
	}{{true, darkPalette}, {false, lightPalette}} {
		s := NewStyles(tc.dark)
		if got := s.Mark.GetForeground(); got != tc.p.success {
			t.Errorf("dark=%v: Mark foreground %v, want the success color %v", tc.dark, got, tc.p.success)
		}
		if s.Mark.GetBackground() != (lipgloss.NoColor{}) || s.Mark.GetBold() || s.Mark.GetReverse() {
			t.Errorf("dark=%v: Mark sets more than its foreground", tc.dark)
		}
		if s.Mark.GetForeground() == s.SelectionMarker.GetForeground() {
			t.Errorf("dark=%v: Mark has the selection marker's color", tc.dark)
		}
		if s.MarkSelected.GetForeground() != s.Mark.GetForeground() ||
			s.MarkSelected.GetBackground() != s.TableSelected.GetBackground() ||
			s.MarkSelected.GetBold() != s.TableSelected.GetBold() {
			t.Errorf("dark=%v: MarkSelected is not Mark over the selection bar", tc.dark)
		}
		if s.Mark.GetForeground() == s.TableSelected.GetBackground() {
			t.Errorf("dark=%v: Mark is invisible on the selection bar", tc.dark)
		}
	}
}

// The frame styles are defined on both palettes, follow the palette's
// colors, and only color the text: switching palettes changes no text.
func TestFrameStyles(t *testing.T) {
	for _, tc := range []struct {
		dark bool
		p    palette
	}{{true, darkPalette}, {false, lightPalette}} {
		s := NewStyles(tc.dark)
		if got := s.FrameBorder.GetForeground(); got != tc.p.muted {
			t.Errorf("dark=%v: FrameBorder foreground %v, want the muted color %v", tc.dark, got, tc.p.muted)
		}
		if got := s.FrameTitle.GetForeground(); got != tc.p.accent {
			t.Errorf("dark=%v: FrameTitle foreground %v, want the accent color %v", tc.dark, got, tc.p.accent)
		}
		if !s.FrameTitle.GetBold() {
			t.Errorf("dark=%v: FrameTitle is not bold", tc.dark)
		}
		for name, st := range map[string]lipgloss.Style{"FrameBorder": s.FrameBorder, "FrameTitle": s.FrameTitle} {
			if st.Render("x") == "x" {
				t.Errorf("dark=%v: %s renders plain text", tc.dark, name)
			}
			if st.GetHorizontalFrameSize() != 0 || st.GetVerticalFrameSize() != 0 {
				t.Errorf("dark=%v: %s adds padding, margin or border", tc.dark, name)
			}
		}
	}
	dark, light := NewStyles(true), NewStyles(false)
	for name, pair := range map[string][2]lipgloss.Style{
		"FrameBorder": {dark.FrameBorder, light.FrameBorder},
		"FrameTitle":  {dark.FrameTitle, light.FrameTitle},
	} {
		d, l := pair[0].Render("╭─ title ─╮"), pair[1].Render("╭─ title ─╮")
		if d == l {
			t.Errorf("%s is the same on both palettes", name)
		}
		if ansi.Strip(d) != ansi.Strip(l) {
			t.Errorf("%s text differs between palettes: %q vs %q", name, ansi.Strip(d), ansi.Strip(l))
		}
	}
}

// Both palettes define a keycap background that stands apart from the header
// bar and the selection, FooterKey draws the key on it padded by one cell on
// each side, and only colors differ between palettes, so the text is the
// same in both and without color.
func TestFooterKeycap(t *testing.T) {
	for _, tc := range []struct {
		dark bool
		p    palette
	}{{true, darkPalette}, {false, lightPalette}} {
		if tc.p.keycap == nil {
			t.Fatalf("dark=%v: palette has no keycap color", tc.dark)
		}
		if tc.p.keycap == tc.p.bar {
			t.Errorf("dark=%v: keycap color %v equals the bar color", tc.dark, tc.p.keycap)
		}
		if tc.p.keycap == tc.p.selection {
			t.Errorf("dark=%v: keycap color %v equals the selection color", tc.dark, tc.p.keycap)
		}
		s := NewStyles(tc.dark)
		if got := s.FooterKey.GetBackground(); got != tc.p.keycap {
			t.Errorf("dark=%v: FooterKey background %v, want the keycap color %v", tc.dark, got, tc.p.keycap)
		}
		if got := s.FooterKey.GetForeground(); got != tc.p.accent {
			t.Errorf("dark=%v: FooterKey foreground %v, want the accent color %v", tc.dark, got, tc.p.accent)
		}
		if !s.FooterKey.GetBold() {
			t.Errorf("dark=%v: FooterKey is not bold", tc.dark)
		}
		out := s.FooterKey.Render("l")
		if got := ansi.Strip(out); got != " l " {
			t.Errorf("dark=%v: FooterKey text %q, want %q", tc.dark, got, " l ")
		}
		if out == " l " {
			t.Errorf("dark=%v: FooterKey renders plain text", tc.dark)
		}
		// The description is unchanged: foreground only, no padding.
		if s.FooterDesc.GetBackground() != (lipgloss.NoColor{}) || s.FooterDesc.GetHorizontalFrameSize() != 0 {
			t.Errorf("dark=%v: FooterDesc sets a background or padding", tc.dark)
		}
	}
	if NewStyles(true).FooterKey.Render("l") == NewStyles(false).FooterKey.Render("l") {
		t.Error("FooterKey is the same on both palettes")
	}
}

// The help overlay's styles: a dimmed key is drawn on the keycap background
// like an enabled one, so it stays visible as a key, but in the muted color,
// so it reads as "not available"; section titles and the dialog border use the
// accent color, and the section rules the muted color, like the frame.
func TestHelpStyles(t *testing.T) {
	for _, tc := range []struct {
		dark bool
		p    palette
	}{{true, darkPalette}, {false, lightPalette}} {
		s := NewStyles(tc.dark)

		out := s.HelpKeyDim.Render("x")
		if got := ansi.Strip(out); got != " x " {
			t.Errorf("dark=%v: HelpKeyDim text %q, want %q", tc.dark, got, " x ")
		}
		if out == " x " {
			t.Errorf("dark=%v: HelpKeyDim renders plain text", tc.dark)
		}
		if got := s.HelpKeyDim.GetBackground(); got != tc.p.keycap {
			t.Errorf("dark=%v: HelpKeyDim background %v, want the keycap color %v", tc.dark, got, tc.p.keycap)
		}
		if got := s.HelpKeyDim.GetForeground(); got != tc.p.muted {
			t.Errorf("dark=%v: HelpKeyDim foreground %v, want the muted color %v", tc.dark, got, tc.p.muted)
		}
		// Padded exactly like the enabled keycap, so both line up.
		if ansi.StringWidth(out) != ansi.StringWidth(s.FooterKey.Render("x")) {
			t.Errorf("dark=%v: HelpKeyDim is not as wide as FooterKey", tc.dark)
		}

		if got := s.HelpSection.GetForeground(); got != tc.p.accent {
			t.Errorf("dark=%v: HelpSection foreground %v, want the accent color %v", tc.dark, got, tc.p.accent)
		}
		if !s.HelpSection.GetBold() || s.HelpSection.GetUnderline() {
			t.Errorf("dark=%v: HelpSection must be bold and not underlined", tc.dark)
		}
		if got := s.HelpRule.GetForeground(); got != tc.p.muted {
			t.Errorf("dark=%v: HelpRule foreground %v, want the muted color %v", tc.dark, got, tc.p.muted)
		}
		if got := s.DialogBorder.GetForeground(); got != tc.p.accent {
			t.Errorf("dark=%v: DialogBorder foreground %v, want the accent color %v", tc.dark, got, tc.p.accent)
		}
		for name, st := range map[string]lipgloss.Style{
			"HelpSection": s.HelpSection, "HelpRule": s.HelpRule, "DialogBorder": s.DialogBorder,
		} {
			if st.Render("x") == "x" {
				t.Errorf("dark=%v: %s renders plain text", tc.dark, name)
			}
			if st.GetHorizontalFrameSize() != 0 || st.GetVerticalFrameSize() != 0 {
				t.Errorf("dark=%v: %s adds padding, margin or border", tc.dark, name)
			}
			if st.GetBackground() != (lipgloss.NoColor{}) {
				t.Errorf("dark=%v: %s sets a background", tc.dark, name)
			}
		}
	}
}

// The refined dialogs' styles: a confirmation's edges in the error color,
// body notes in the muted color and a prompt's field on the keycap
// background. Each sets only that one color, so the text is unchanged
// without color and the styles add no width.
func TestDialogStyles(t *testing.T) {
	for _, tc := range []struct {
		dark bool
		p    palette
	}{{true, darkPalette}, {false, lightPalette}} {
		s := NewStyles(tc.dark)
		if got := s.ConfirmBorder.GetForeground(); got != tc.p.error {
			t.Errorf("dark=%v: ConfirmBorder foreground %v, want the error color %v", tc.dark, got, tc.p.error)
		}
		if got := s.DialogNote.GetForeground(); got != tc.p.muted {
			t.Errorf("dark=%v: DialogNote foreground %v, want the muted color %v", tc.dark, got, tc.p.muted)
		}
		if got := s.DialogField.GetBackground(); got != tc.p.keycap {
			t.Errorf("dark=%v: DialogField background %v, want the keycap color %v", tc.dark, got, tc.p.keycap)
		}
		for name, st := range map[string]lipgloss.Style{"ConfirmBorder": s.ConfirmBorder, "DialogNote": s.DialogNote} {
			if st.GetBackground() != (lipgloss.NoColor{}) {
				t.Errorf("dark=%v: %s sets a background", tc.dark, name)
			}
		}
		if s.DialogField.GetForeground() != (lipgloss.NoColor{}) {
			t.Errorf("dark=%v: DialogField sets a foreground", tc.dark)
		}
		for name, st := range map[string]lipgloss.Style{
			"ConfirmBorder": s.ConfirmBorder, "DialogNote": s.DialogNote, "DialogField": s.DialogField,
		} {
			out := st.Render("x y")
			if out == "x y" {
				t.Errorf("dark=%v: %s renders plain text", tc.dark, name)
			}
			if got := ansi.Strip(out); got != "x y" {
				t.Errorf("dark=%v: %s text %q, want %q", tc.dark, name, got, "x y")
			}
			if st.GetHorizontalFrameSize() != 0 || st.GetVerticalFrameSize() != 0 {
				t.Errorf("dark=%v: %s adds padding, margin or border", tc.dark, name)
			}
			if st.GetBold() || st.GetItalic() || st.GetUnderline() || st.GetReverse() {
				t.Errorf("dark=%v: %s sets a text attribute", tc.dark, name)
			}
		}
		// The destructive border stands apart from the prompt and help border.
		if s.ConfirmBorder.GetForeground() == s.DialogBorder.GetForeground() {
			t.Errorf("dark=%v: ConfirmBorder has DialogBorder's color", tc.dark)
		}
	}
	dark, light := NewStyles(true), NewStyles(false)
	for name, pair := range map[string][2]lipgloss.Style{
		"ConfirmBorder": {dark.ConfirmBorder, light.ConfirmBorder},
		"DialogNote":    {dark.DialogNote, light.DialogNote},
		"DialogField":   {dark.DialogField, light.DialogField},
	} {
		if pair[0].Render("x") == pair[1].Render("x") {
			t.Errorf("%s is the same on both palettes", name)
		}
	}
}

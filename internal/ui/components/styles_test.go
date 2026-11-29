package components

import (
	"testing"

	"charm.land/lipgloss/v2"
)

func TestContentStylesRenderStyled(t *testing.T) {
	for _, dark := range []bool{true, false} {
		s := NewStyles(dark)
		for name, st := range map[string]lipgloss.Style{
			"JSONKey":     s.JSONKey,
			"JSONString":  s.JSONString,
			"JSONNumber":  s.JSONNumber,
			"JSONPunct":   s.JSONPunct,
			"LogTime":     s.LogTime,
			"LogError":    s.LogError,
			"LogWarn":     s.LogWarn,
			"LogDebug":    s.LogDebug,
			"SearchMatch": s.SearchMatch,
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

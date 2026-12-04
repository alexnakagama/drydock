package components

import (
	"slices"
	"strings"
	"testing"

	"charm.land/bubbles/v2/textinput"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestIsItem(t *testing.T) {
	for entry, want := range map[string]bool{
		"  old  exited":           true,
		"   deeper indent":        true,
		"Their volumes are kept.": false,
		" x":                      false,
		"":                        false,
		"  … and 4 more":          false,
		"… and 4 more":            false,
	} {
		if got := isItem(entry); got != want {
			t.Errorf("isItem(%q) = %v, want %v", entry, got, want)
		}
	}
}

// confirmContent returns the text of each content line of a rendered
// confirmation (the lines between its edges), without the sides and the
// padding, with trailing spaces removed.
func confirmContent(t *testing.T, v string) []string {
	t.Helper()
	lines, _ := dialogLines(t, v)
	var out []string
	for _, l := range lines[1 : len(lines)-1] {
		s := ansi.Strip(l)
		if !strings.HasPrefix(s, "│ ") || !strings.HasSuffix(s, " │") {
			t.Fatalf("content line %q is not between the sides", s)
		}
		out = append(out, strings.TrimRight(strings.TrimSuffix(strings.TrimPrefix(s, "│ "), " │"), " "))
	}
	return out
}

// noteStyle returns the SGR sequence that starts a muted body line, and
// checks that it cannot be mistaken for the border's or the question's.
func noteStyle(t *testing.T) string {
	t.Helper()
	sgr := func(st lipgloss.Style) string {
		p, _, _ := strings.Cut(st.Render("x"), "x")
		return p
	}
	muted := sgr(Styles.DialogNote)
	if muted == "" || muted == sgr(Styles.ConfirmBorder) || muted == sgr(Styles.DialogTitle) {
		t.Fatalf("DialogNote %q is empty or styled like the border or the question", muted)
	}
	return muted
}

// rawContent returns a rendered content line without its left side and the
// padding after it, with its styling kept: it starts with the line's own
// style, if any.
func rawContent(t *testing.T, line string) string {
	t.Helper()
	lead := Styles.ConfirmBorder.Render("│") + " "
	if !strings.HasPrefix(line, lead) {
		t.Fatalf("line %q does not start with the side", line)
	}
	return strings.TrimPrefix(line, lead)
}

// isMuted reports whether a rendered content line is drawn as a note: it
// starts with the note style, and an item line carries it nowhere.
func isMuted(t *testing.T, line, muted string) bool {
	t.Helper()
	rest := rawContent(t, line)
	starts, anywhere := strings.HasPrefix(rest, muted), strings.Contains(rest, muted)
	if starts != anywhere {
		t.Fatalf("line %q carries the note style other than at its start", line)
	}
	return starts
}

// TestConfirmItemsStandApart renders the prune confirmation with styles and
// checks that item lines are drawn in the normal text color and the notes
// muted, without changing the text.
func TestConfirmItemsStandApart(t *testing.T) {
	body := []string{
		"3 stopped containers will be removed:",
		"  fresh  created",
		"  old  exited",
		"  tmp  exited",
		"Their volumes are kept.",
	}
	for _, dark := range []bool{true, false} {
		withStyles(t, NewStyles(dark))
		muted := noteStyle(t)

		v := NewConfirm("Prune stopped containers?", body...).View(80)
		lines, _ := dialogLines(t, v)
		content := confirmContent(t, v)
		// Question, blank, then the body as given.
		if got := content[2:]; !slices.Equal(got, body) {
			t.Fatalf("dark=%v: body %q, want %q", dark, got, body)
		}
		for i, e := range body {
			l := lines[3+i] // top edge, question, blank
			if got, want := isMuted(t, l, muted), !isItem(e); got != want {
				t.Errorf("dark=%v: line %q muted: %v, want %v", dark, e, got, want)
			}
		}
	}
}

// TestConfirmNoteColorFollowsEntry checks that each wrapped line takes its
// entry's color, and that both kinds of count line are muted: the one the
// dialog adds when the body is capped and an indented one a view gives.
func TestConfirmNoteColorFollowsEntry(t *testing.T) {
	withStyles(t, NewStyles(true))
	muted := noteStyle(t)

	longItem := "  " + strings.TrimSpace(strings.Repeat("item-name ", 10))
	longNote := strings.TrimSpace(strings.Repeat("note ", 25))
	v := NewConfirm("Delete?", longItem, longNote, "  … and 4 more").View(80)
	lines, _ := dialogLines(t, v)
	content := confirmContent(t, v)
	for i, c := range content[2:] {
		l := lines[3+i]
		isNote := strings.HasPrefix(c, "note") || strings.Contains(c, "… and")
		if got := isMuted(t, l, muted); got != isNote {
			t.Errorf("line %q muted: %v, want %v", c, got, isNote)
		}
	}

	capped := NewConfirm("Delete?", slices.Repeat([]string{"  item"}, maxConfirmLines+3)...).View(80)
	lines, _ = dialogLines(t, capped)
	last := lines[len(lines)-2]
	if !strings.Contains(ansi.Strip(last), "… and 4 more") || !isMuted(t, last, muted) {
		t.Errorf("count line of a capped body %q is not a muted count", last)
	}
	if isMuted(t, lines[len(lines)-3], muted) {
		t.Errorf("item line %q before the count is muted", lines[len(lines)-3])
	}
}

// TestConfirmContainsUntrustedText checks that escape sequences in a name
// reach neither the terminal nor the right side: control sequences are
// cleaned away, and every content line ends its styles with a full reset
// before the padding and side.
func TestConfirmContainsUntrustedText(t *testing.T) {
	for _, dark := range []bool{true, false} {
		withStyles(t, NewStyles(dark))
		v := NewConfirm("Delete \x1b]0;pwned\x07\x1b[31mweb?", "  a\x1b[41mb", "note \x9b2J\u202eend").View(80)
		for _, bad := range []string{"\x07", "\x1b]", "\x1b[31m", "\x1b[41m", "\x9b", "\u202e"} {
			if strings.Contains(v, bad) {
				t.Errorf("dark=%v: output contains %q", dark, bad)
			}
		}
		lines, _ := dialogLines(t, v)
		tail := ansi.ResetStyle + " " + Styles.ConfirmBorder.Render("│")
		for _, l := range lines[1 : len(lines)-1] {
			if !strings.HasSuffix(l, tail) {
				t.Errorf("dark=%v: content line %q does not reset its styles before the side", dark, l)
			}
		}
	}
}

func TestFitInputKeepsCursorVisible(t *testing.T) {
	in := textinput.New()
	in.SetValue("abcdefghijklmnopqrstuvwxyz")
	in.CursorEnd()
	FitInput(&in, 10)
	if got := in.Position(); got != 26 {
		t.Fatalf("cursor moved to %d, want 26", got)
	}
	if v := ansi.Strip(in.View()); !strings.Contains(v, "z") {
		t.Errorf("the end of the text is not shown: %q", v)
	}
}

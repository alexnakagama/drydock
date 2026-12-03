package components

import (
	"strings"
	"testing"

	"charm.land/bubbles/v2/key"
	"github.com/charmbracelet/x/ansi"

	"github.com/alexnakagama/drydock/internal/ui/keys"
)

// closeHint is a pre-styled right text shaped like the help dialog's close
// hint: two keycaps and a description.
func closeHint() string {
	return Styles.FooterKey.Render("?") + " " + Styles.FooterKey.Render("esc") + " " + Styles.FooterDesc.Render("close")
}

// A bottom edge shows its pre-styled right text whole or not at all, never
// restyled, and is exactly as wide as asked.
func TestEdgeLineBottomRenderedHint(t *testing.T) {
	st := Styles
	hint := closeHint()
	plainHint := ansi.Strip(hint)
	for _, w := range []int{60, 20, 8} {
		got := EdgeLine(w, "╰", "╯", "", hint, true, st.DialogBorder, st.FrameTitle)
		plain := ansi.Strip(got)
		if n := ansi.StringWidth(plain); n != w {
			t.Errorf("width %d: edge %q is %d cells", w, plain, n)
		}
		if !strings.HasPrefix(plain, "╰─") || !strings.HasSuffix(plain, "─╯") {
			t.Errorf("width %d: edge %q lacks its corners", w, plain)
		}
		shown := strings.Contains(plain, plainHint)
		if want := w >= ansi.StringWidth(plainHint)+6; shown != want {
			t.Errorf("width %d: hint shown = %v, want %v: %q", w, shown, want, plain)
		}
		if shown && !strings.Contains(got, hint) {
			t.Errorf("width %d: hint restyled: %q", w, got)
		}
		if !shown && (strings.Contains(plain, "close") || strings.Contains(plain, "esc") || strings.Contains(plain, "…")) {
			t.Errorf("width %d: part of the hint shown: %q", w, plain)
		}
	}
	if got := ansi.Strip(EdgeLine(60, "╰", "╯", "", hint, true, st.DialogBorder, st.FrameTitle)); !strings.HasSuffix(got, " ?   esc  close ─╯") {
		t.Errorf("bottom edge %q does not end with the close keycaps", got)
	}
}

// EdgeLine draws the title and the dashes in the styles it is given, and
// never panics or overflows at any width.
func TestEdgeLineStylesAndWidths(t *testing.T) {
	st := Styles
	got := EdgeLine(30, "╭", "╮", "help", "", false, st.DialogBorder, st.FrameTitle)
	for _, want := range []string{st.DialogBorder.Render("╭─ "), st.FrameTitle.Render("help")} {
		if !strings.Contains(got, want) {
			t.Errorf("top edge %q lacks %q", got, want)
		}
	}
	if strings.Contains(got, st.FrameBorder.Render("╭─ ")) && st.FrameBorder.Render("x") != st.DialogBorder.Render("x") {
		t.Errorf("top edge %q is drawn in the frame's border style", got)
	}
	for w := -2; w <= 40; w++ {
		for _, rendered := range []bool{false, true} {
			got := ansi.Strip(EdgeLine(w, "╰", "╯", "title", closeHint(), rendered, st.DialogBorder, st.FrameTitle))
			if n := ansi.StringWidth(got); n != max(w, 0) {
				t.Errorf("width %d rendered=%v: edge %q is %d cells", w, rendered, got, n)
			}
		}
	}
}

// edgeKeys keeps whole keys only, dropping trailing ones until they fit the
// room EdgeLine gives a rendered right text.
func TestEdgeKeys(t *testing.T) {
	confirm := []key.Binding{keys.Confirm.Yes, keys.Input.Cancel}
	prompt := []key.Binding{keys.Input.Submit, keys.Input.Cancel}
	for _, tc := range []struct {
		name     string
		width    int
		bindings []key.Binding
		want     string // the stripped result
	}{
		{"confirm full at 40", 40, confirm, " y  confirm   esc  cancel"},
		{"prompt full at 40", 40, prompt, " enter  apply   esc  cancel"},
		{"confirm cancel dropped at 30", 30, confirm, " y  confirm"},
		{"prompt cancel dropped at 30", 30, prompt, " enter  apply"},
		{"confirm nothing at 10", 10, confirm, ""},
		{"prompt nothing at 10", 10, prompt, ""},
		{"confirm exact fit", 25 + 6, confirm, " y  confirm   esc  cancel"},
		{"confirm one short", 25 + 5, confirm, " y  confirm"},
		{"first exact fit", 11 + 6, confirm, " y  confirm"},
		{"first one short", 11 + 5, confirm, ""},
		{"negative width", -3, confirm, ""},
		{"no bindings", 40, nil, ""},
		{"disabled skipped", 40, []key.Binding{key.NewBinding(key.WithKeys("x"), key.WithHelp("x", "gone"), key.WithDisabled()), keys.Input.Cancel}, " esc  cancel"},
		{"no help skipped", 40, []key.Binding{key.NewBinding(key.WithKeys("x")), keys.Input.Cancel}, " esc  cancel"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := edgeKeys(tc.width, tc.bindings...)
			if plain := ansi.Strip(got); plain != tc.want {
				t.Fatalf("edgeKeys(%d) = %q, want %q", tc.width, plain, tc.want)
			}
			if got != "" && ansi.StringWidth(got) > tc.width-6 {
				t.Errorf("edgeKeys(%d) is %d cells, more than the edge's room", tc.width, ansi.StringWidth(got))
			}
		})
	}
}

// edgeKeys cleans each binding's key and description, so control sequences
// or line breaks in help text never reach the terminal.
func TestEdgeKeysCleansText(t *testing.T) {
	b := key.NewBinding(key.WithKeys("x"), key.WithHelp("a\x1b[2J\x1b]0;t\x07", "b\nc\rd"))
	got := edgeKeys(60, b)
	if got == "" {
		t.Fatal("edgeKeys dropped a binding that fits")
	}
	plain := ansi.Strip(got)
	if strings.ContainsAny(plain, "\x1b\x07\n\r") {
		t.Errorf("edgeKeys(%q) leaks control characters: %q", b.Help(), plain)
	}
	if strings.Contains(got, "\x1b[2J") || strings.Contains(got, "\x1b]0;") {
		t.Errorf("edgeKeys kept a raw escape sequence: %q", got)
	}
	edge := ansi.Strip(EdgeLine(60, "╰", "╯", "", got, true, Styles.DialogBorder, Styles.FrameTitle))
	if n := ansi.StringWidth(edge); n != 60 || strings.Count(edge, "\n") != 0 {
		t.Errorf("edge %q is %d cells or spans lines", edge, n)
	}
}

// edgeKeys never cuts a key: at every width the result is a whole prefix of
// the full hints, and fits the edge it is drawn on.
func TestEdgeKeysNeverCut(t *testing.T) {
	full := ansi.Strip(edgeKeys(200, keys.Confirm.Yes, keys.Input.Cancel))
	whole := map[string]bool{"": true, " y  confirm": true, full: true}
	for w := -2; w <= 60; w++ {
		got := edgeKeys(w, keys.Confirm.Yes, keys.Input.Cancel)
		plain := ansi.Strip(got)
		if !whole[plain] {
			t.Errorf("width %d: %q is not a whole set of keys", w, plain)
		}
		if strings.Contains(plain, "…") {
			t.Errorf("width %d: %q has an ellipsis", w, plain)
		}
		edge := ansi.Strip(EdgeLine(w, "╰", "╯", "", got, true, Styles.DialogBorder, Styles.FrameTitle))
		if n := ansi.StringWidth(edge); n != max(w, 0) {
			t.Errorf("width %d: edge %q is %d cells", w, edge, n)
		}
		if got != "" && !strings.Contains(edge, plain) {
			t.Errorf("width %d: EdgeLine dropped keys %q that edgeKeys said fit", w, plain)
		}
	}
}

// EdgeTitleRoom is the widest title EdgeLine shows whole, for plain and
// pre-styled right texts, including ones EdgeLine shortens or leaves out.
func TestEdgeTitleRoom(t *testing.T) {
	st := Styles
	for _, rc := range []struct {
		text     string
		rendered bool
	}{
		{"", false},
		{"3/12", false},
		{"14-20/80 · 25%", false},
		{"1-20/2000 · 1% · a very long position", false},
		{closeHint(), true},
	} {
		for w := 0; w <= 60; w++ {
			// The widest title of x's that EdgeLine draws whole, between a
			// space after the left corner's dash and a space before a dash.
			widest := 0
			for n := 1; n <= w; n++ {
				title := strings.Repeat("x", n)
				plain := ansi.Strip(EdgeLine(w, "╭", "╮", title, rc.text, rc.rendered, st.FrameBorder, st.FrameTitle))
				if strings.HasPrefix(plain, "╭─ "+title+" ─") {
					widest = n
				}
			}
			if got := EdgeTitleRoom(w, rc.text, rc.rendered); got != widest {
				t.Errorf("width %d, right %q: EdgeTitleRoom = %d, EdgeLine shows titles up to %d", w, ansi.Strip(rc.text), got, widest)
			}
		}
	}
}

// An edge segment without a left corner, as the detail pane's part of the
// frame's top edge, starts with its dash, keeps its title (or cuts it with
// an ellipsis) and is exactly as wide as asked.
func TestEdgeLineWithoutLeftCorner(t *testing.T) {
	st := Styles
	for _, tc := range []struct {
		name  string
		width int
		title string
		want  string
	}{
		{"title", 16, "web", "─ web ─────────╮"},
		{"no title", 8, "", "───────╮"},
		{"long title", 12, "a-very-long-name", "─ a-ver… ──╮"},
		{"title filling the room", 12, "abcdef", "─ abcdef ──╮"},
		{"narrowest", 4, "web", "───╮"},
		{"too narrow", 3, "web", "───"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := ansi.Strip(EdgeLine(tc.width, "", "╮", tc.title, "", false, st.FrameBorder, st.FrameTitle))
			if w := ansi.StringWidth(got); w != tc.width {
				t.Errorf("edge %q is %d cells wide, want %d", got, w, tc.width)
			}
			if got != tc.want {
				t.Errorf("edge %q, want %q", got, tc.want)
			}
		})
	}
}

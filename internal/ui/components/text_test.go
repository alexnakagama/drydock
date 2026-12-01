package components

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// cell is one printed character of a rendered line and the background
// color in effect when it was printed ("" for none), as its SGR parameters
// (for example "48;5;238").
type cell struct {
	r       rune
	bg      string
	reverse bool
}

// cells replays the SGR sequences in s and returns each printed character
// with the background in effect for it. Sequences other than SGR are
// skipped.
func cells(t *testing.T, s string) []cell {
	t.Helper()
	var out []cell
	bg, reverse := "", false
	for len(s) > 0 {
		if strings.HasPrefix(s, "\x1b[") {
			end := strings.IndexAny(s[2:], "@ABCDEFGHIJKLMNOPQRSTUVWXYZ[\\]^_`abcdefghijklmnopqrstuvwxyz{|}~")
			if end < 0 {
				t.Fatalf("unterminated escape sequence in %q", s)
			}
			params, final := s[2:2+end], s[2+end]
			s = s[3+end:]
			if final != 'm' {
				continue
			}
			ps := strings.Split(params, ";")
			for i := 0; i < len(ps); i++ {
				switch p := ps[i]; {
				case p == "" || p == "0":
					bg, reverse = "", false
				case p == "7":
					reverse = true
				case p == "27":
					reverse = false
				case p == "49":
					bg = ""
				case p == "38" || p == "48":
					n := 2 // 5;N
					if i+1 < len(ps) && ps[i+1] == "2" {
						n = 4 // 2;R;G;B
					}
					if i+n >= len(ps) {
						t.Fatalf("truncated extended color in %q", params)
					}
					if p == "48" {
						bg = strings.Join(ps[i:i+n+1], ";")
					}
					i += n
				case len(p) == 2 && (p[0] == '4') && p[1] >= '0' && p[1] <= '7',
					len(p) == 3 && strings.HasPrefix(p, "10") && p[2] >= '0' && p[2] <= '7':
					bg = p
				}
			}
			continue
		}
		if s[0] == 0x1b {
			t.Fatalf("unexpected escape sequence in %q", s)
		}
		r := []rune(s)[0]
		out = append(out, cell{r, bg, reverse})
		s = s[len(string(r)):]
	}
	return out
}

// fieldBg returns the SGR parameters DialogField sets for its background.
func fieldBg(t *testing.T) string {
	t.Helper()
	open, _, ok := strings.Cut(Styles.DialogField.Render("x"), "x")
	if !ok || !strings.HasPrefix(open, "\x1b[") || !strings.HasSuffix(open, "m") {
		t.Fatalf("DialogField renders %q, want a single SGR before the text", open)
	}
	return strings.TrimSuffix(strings.TrimPrefix(open, "\x1b["), "m")
}

// A field draws its prompt, placeholder and typed text on the keycap
// background, focused and blurred, on both palettes. The only cell without
// it is the focused cursor, a reverse-video block that keeps its look.
func TestStyleFieldBackground(t *testing.T) {
	saved := Styles
	t.Cleanup(func() { Styles = saved })
	for _, dark := range []bool{true, false} {
		Styles = NewStyles(dark)
		want := fieldBg(t)
		if want == "" {
			t.Fatalf("dark=%v: DialogField has no background", dark)
		}

		check := func(name, view, text string) {
			t.Helper()
			cs := cells(t, view)
			var got strings.Builder
			for i, c := range cs {
				got.WriteRune(c.r)
				if c.reverse {
					continue // the cursor block
				}
				if c.bg != want {
					t.Errorf("dark=%v %s: cell %d %q has background %q, want %q in %q", dark, name, i, c.r, c.bg, want, view)
				}
			}
			if got.String() != text {
				t.Errorf("dark=%v %s: text %q, want %q", dark, name, got.String(), text)
			}
		}

		in := NewInput("> ", "e.g. redis:7")
		StyleField(&in)
		in.Focus()
		check("focused placeholder", in.View(), "> e.g. redis:7")

		in.SetValue("web")
		check("focused text", in.View(), "> web ")
		in.SetCursor(1)
		check("focused text, cursor inside", in.View(), "> web")

		in.Blur()
		check("blurred text", in.View(), "> web")
		in.SetValue("")
		check("blurred placeholder", in.View(), "> e.g. redis:7")

		// Only the placeholder and prompt keep their own foreground; the
		// field changes no text and no other style attribute.
		plain := NewInput("> ", "e.g. redis:7")
		field := NewInput("> ", "e.g. redis:7")
		StyleField(&field)
		ps, fs := plain.Styles(), field.Styles()
		if ps.Focused.Prompt.GetForeground() != fs.Focused.Prompt.GetForeground() ||
			ps.Focused.Placeholder.GetForeground() != fs.Focused.Placeholder.GetForeground() ||
			ps.Focused.Text.GetForeground() != fs.Focused.Text.GetForeground() ||
			ps.Focused.Prompt.GetBold() != fs.Focused.Prompt.GetBold() {
			t.Errorf("dark=%v: StyleField changes a foreground or attribute", dark)
		}
		if ps.Cursor != fs.Cursor {
			t.Errorf("dark=%v: StyleField changes the cursor style", dark)
		}
		if ansi.Strip(plain.View()) != ansi.Strip(field.View()) {
			t.Errorf("dark=%v: field text %q differs from input text %q", dark, ansi.Strip(field.View()), ansi.Strip(plain.View()))
		}
	}
}

// StyleInput leaves an input without a background, so the command bar,
// filter and log search are unaffected by the field styling.
func TestStyleInputHasNoBackground(t *testing.T) {
	in := NewInput("> ", "hint")
	in.Focus()
	in.SetValue("x")
	in.Blur()
	for i, c := range cells(t, in.View()) {
		if c.bg != "" {
			t.Errorf("cell %d %q has background %q, want none", i, c.r, c.bg)
		}
	}
}

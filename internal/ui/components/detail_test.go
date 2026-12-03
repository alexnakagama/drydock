package components

import (
	"bytes"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
)

// wantRow is one expected pane line: content after the left margin,
// padded with spaces to the pane's width.
func wantRow(content string, width int) string {
	s := " " + content
	return s + strings.Repeat(" ", max(width-ansi.StringWidth(s), 0))
}

// wantRule is the expected plain rule line for title in a pane width
// cells wide (a one-cell margin on each side).
func wantRule(title string, width int) string {
	inner := width - 2
	return " ── " + title + " " + strings.Repeat("─", inner-3-ansi.StringWidth(title)-1) + " "
}

func vals(ss ...string) []DetailValue {
	out := make([]DetailValue, len(ss))
	for i, s := range ss {
		out[i] = PlainValue(s)
	}
	return out
}

// plainDetail renders secs and strips the styling.
func plainDetail(t *testing.T, secs []DetailSection, width, height int) []string {
	t.Helper()
	lines := RenderDetail(secs, width, height)
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = ansi.Strip(l)
	}
	return out
}

// checkShape fails unless lines are exactly height lines of exactly width
// cells.
func checkShape(t *testing.T, lines []string, width, height int) {
	t.Helper()
	if len(lines) != height {
		t.Fatalf("got %d lines, want %d: %q", len(lines), height, lines)
	}
	for i, l := range lines {
		if n := ansi.StringWidth(l); n != width {
			t.Errorf("line %d %q is %d cells, want %d", i, ansi.Strip(l), n, width)
		}
	}
}

func TestRenderDetailLayout(t *testing.T) {
	const w = 30
	container := DetailSection{Title: "Container", Fields: []DetailField{
		{Label: "STATE", Values: []DetailValue{TonedValue("● Up 5 minutes", ToneGood)}},
		{Label: "IMAGE", Values: vals("nginx:1.27")},
		{Label: "CREATED", Values: vals("2 days ago")},
	}}
	tags := DetailSection{Title: "Image", Fields: []DetailField{
		{Label: "ID", Values: vals("3f2a")},
		{Label: "TAGS", Values: vals("app:1.0", "app:latest")},
	}}
	users := DetailSection{Title: "Used by", Fields: []DetailField{{Values: vals("● web", "○ old")}}}
	blank := strings.Repeat(" ", w)

	for _, tc := range []struct {
		name   string
		secs   []DetailSection
		height int
		want   []string
	}{
		{
			// Labels are padded to the section's widest label (CREATED),
			// so every value starts at the same column.
			name:   "aligned labels",
			secs:   []DetailSection{container},
			height: 5,
			want: []string{
				wantRule("Container", w),
				wantRow("STATE    ● Up 5 minutes", w),
				wantRow("IMAGE    nginx:1.27", w),
				wantRow("CREATED  2 days ago", w),
				blank,
			},
		},
		{
			// Each section aligns on its own widest label, and a blank line
			// separates sections. Extra values go on their own lines, in
			// the value column, without the label.
			name:   "multi-value fields and per-section alignment",
			secs:   []DetailSection{container, tags},
			height: 9,
			want: []string{
				wantRule("Container", w),
				wantRow("STATE    ● Up 5 minutes", w),
				wantRow("IMAGE    nginx:1.27", w),
				wantRow("CREATED  2 days ago", w),
				blank,
				wantRule("Image", w),
				wantRow("ID    3f2a", w),
				wantRow("TAGS  app:1.0", w),
				wantRow("      app:latest", w),
			},
		},
		{
			name:   "multi-value continuation",
			secs:   []DetailSection{tags},
			height: 4,
			want: []string{
				wantRule("Image", w),
				wantRow("ID    3f2a", w),
				wantRow("TAGS  app:1.0", w),
				wantRow("      app:latest", w),
			},
		},
		{
			// A section without labels starts its values at the left.
			name:   "unlabelled section",
			secs:   []DetailSection{users},
			height: 3,
			want: []string{
				wantRule("Used by", w),
				wantRow("● web", w),
				wantRow("○ old", w),
			},
		},
		{
			name: "no value",
			secs: []DetailSection{{Title: "Volume", Fields: []DetailField{
				{Label: "SCOPE"},
				{Label: "DRIVER", Values: vals("")},
				{Label: "USED", Values: []DetailValue{}},
			}}},
			height: 4,
			want: []string{
				wantRule("Volume", w),
				wantRow("SCOPE   -", w),
				wantRow("DRIVER  -", w),
				wantRow("USED    -", w),
			},
		},
		{
			name:   "section without fields or title",
			secs:   []DetailSection{{}, {Title: "Next"}},
			height: 3,
			want: []string{
				" " + strings.Repeat("─", w-2) + " ",
				blank,
				wantRule("Next", w),
			},
		},
		{
			name:   "empty section list",
			secs:   nil,
			height: 3,
			want:   []string{blank, blank, blank},
		},
		{
			name: "truncation",
			secs: []DetailSection{{Title: "A section title far too long to fit", Fields: []DetailField{
				{Label: "MOUNTPOINT", Values: vals("/var/lib/docker/volumes/data/_data")},
			}}},
			height: 2,
			want: []string{
				" ── A section title far to… ─ ",
				// 28 inner cells: 10 for the label, 2 for the gap, 16 for
				// the value, cut with an ellipsis.
				wantRow("MOUNTPOINT  /var/lib/docker…", w),
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := plainDetail(t, tc.secs, w, tc.height)
			checkShape(t, RenderDetail(tc.secs, w, tc.height), w, tc.height)
			if len(got) != len(tc.want) {
				t.Fatalf("got %d lines, want %d:\n%s", len(got), len(tc.want), strings.Join(got, "\n"))
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Errorf("line %d:\n got %q\nwant %q", i, got[i], tc.want[i])
				}
			}
		})
	}
}

// When the lines do not fit, the first height-1 are shown, then `+N more`
// counting every line not shown, blank lines and rules included.
func TestRenderDetailMore(t *testing.T) {
	const w = 30
	many := make([]string, 40)
	for i := range many {
		many[i] = "c" + strconv.Itoa(i)
	}
	secs := []DetailSection{
		{Title: "Image", Fields: []DetailField{{Label: "ID", Values: vals("3f2a")}}},
		{Title: "Used by", Fields: []DetailField{{Values: vals(many...)}}},
	}
	total := 1 + 1 + 1 + 1 + 40 // rule, ID, blank, rule, 40 users

	for _, tc := range []struct {
		height int
		more   int // 0: no `+N more` line
	}{
		{height: 20, more: total - 19},
		{height: 5, more: total - 4},
		{height: 2, more: total - 1},
		{height: 1, more: total},
		{height: total - 1, more: 2},
		{height: total}, // fits exactly
		{height: total + 3},
	} {
		got := plainDetail(t, secs, w, tc.height)
		checkShape(t, RenderDetail(secs, w, tc.height), w, tc.height)
		last := got[len(got)-1]
		if tc.more == 0 {
			if strings.Contains(strings.Join(got, "\n"), "more") {
				t.Errorf("height %d: unexpected more line: %q", tc.height, got)
			}
			continue
		}
		if want := wantRow("+"+strconv.Itoa(tc.more)+" more", w); last != want {
			t.Errorf("height %d: last line %q, want %q", tc.height, last, want)
		}
		// The lines before it are the pane's first lines, unchanged.
		full := plainDetail(t, secs, w, total)
		for i := 0; i < tc.height-1; i++ {
			if got[i] != full[i] {
				t.Errorf("height %d: line %d %q, want %q", tc.height, i, got[i], full[i])
			}
		}
	}
}

func TestRenderDetailHeightZero(t *testing.T) {
	secs := []DetailSection{{Title: "A", Fields: []DetailField{{Label: "X", Values: vals("y")}}}}
	for _, h := range []int{0, -1} {
		if got := RenderDetail(secs, 30, h); got == nil || len(got) != 0 {
			t.Errorf("height %d: got %q, want an empty, non-nil slice", h, got)
		}
	}
}

// At any width, even one narrower than a section's label column, every
// line is exactly width cells, and nothing panics. The value keeps at least
// one cell for as long as the labels can give way.
func TestRenderDetailNarrow(t *testing.T) {
	secs := []DetailSection{{Title: "Container", Fields: []DetailField{
		{Label: "CREATED", Values: vals("2 days ago")},
		{Label: "TAGS", Values: vals("a", "b")},
		{Label: "中文", Values: vals("中文中文")},
	}}}
	for w := -1; w <= 40; w++ {
		lines := RenderDetail(secs, w, 8)
		checkShape(t, lines, max(w, 0), 8)
	}

	// 8 cells: a 6-cell inner width for a 7-cell label column and a gap.
	got := plainDetail(t, secs, 8, 5)
	for i, want := range []string{
		" ────── ",
		" CR…  … ", // the value keeps one cell
		" TA…  a ", // TAGS is cut to the 3-cell label column too
		"      b ",
	} {
		if got[i] != want {
			t.Errorf("width 8 line %d: got %q, want %q", i, got[i], want)
		}
	}
	// Too narrow for a label cell, the gap and a value cell: the labels
	// and the gap go, and the value takes the whole width.
	got = plainDetail(t, secs, 5, 5)
	if want := " 2 … "; got[1] != want {
		t.Errorf("width 5: got %q, want %q", got[1], want)
	}
}

// Every label, title and value is cleaned: control sequences are replaced,
// so they cannot reach the terminal, and line breaks become spaces.
func TestRenderDetailCleansText(t *testing.T) {
	const w = 40
	evil := "a\x1b[2Jb"
	secs := []DetailSection{{Title: "T" + evil, Fields: []DetailField{
		{Label: "L" + evil, Values: []DetailValue{PlainValue("v" + evil), TonedValue("line\nbreak\u009b31m", ToneGood)}},
	}}}
	out := strings.Join(RenderDetail(secs, w, 4), "\n")
	for _, bad := range []string{"\x1b[2J", "\u009b", "\n" + "break"} {
		if strings.Contains(out, bad) {
			t.Errorf("output holds %q: %q", bad, out)
		}
	}
	plain := ansi.Strip(out)
	for _, want := range []string{"Ta\uFFFD[2Jb", "La\uFFFD[2Jb", "va\uFFFD[2Jb", "line break\uFFFD31m"} {
		if !strings.Contains(plain, want) {
			t.Errorf("output lacks %q: %q", want, plain)
		}
	}
	checkShape(t, RenderDetail(secs, w, 4), w, 4)
}

// colorSGR matches an SGR sequence; sgrSetsColor reports whether its
// parameters set a foreground or background color.
var colorSGR = regexp.MustCompile("\x1b\\[([0-9;:]*)m")

func sgrSetsColor(s string) bool {
	for _, m := range colorSGR.FindAllStringSubmatch(s, -1) {
		for p := range strings.SplitSeq(m[1], ";") {
			p, _, _ = strings.Cut(p, ":")
			n, err := strconv.Atoi(p)
			if err != nil {
				continue
			}
			if n >= 30 && n <= 38 || n >= 40 && n <= 48 || n >= 90 && n <= 97 || n >= 100 && n <= 107 {
				return true
			}
		}
	}
	return false
}

// With color, labels are muted, toned values carry their tone and the note
// is muted. Without color, no color reaches the terminal, and the text is
// the same as with color.
func TestRenderDetailStyles(t *testing.T) {
	saved := Styles
	t.Cleanup(func() { Styles = saved })

	many := make([]DetailValue, 10)
	for i := range many {
		many[i] = PlainValue("x" + strconv.Itoa(i))
	}
	secs := []DetailSection{{Title: "Container", Fields: []DetailField{
		{Label: "STATE", Values: []DetailValue{TonedValue("● Up", ToneGood)}},
		{Label: "STOPPED", Values: []DetailValue{TonedValue("○ db", ToneDim)}},
		{Label: "MEM", Values: []DetailValue{TonedValue(Bar(0.5, 10), ToneWarn)}},
		{Label: "MORE", Values: many},
	}}}
	const w, h = 40, 8

	for _, dark := range []bool{true, false} {
		Styles = NewStyles(dark)
		st := Styles
		lines := RenderDetail(secs, w, h)
		out := strings.Join(lines, "\n")
		for name, want := range map[string]string{
			"label":       st.DetailLabel.Render("STATE"),
			"running":     st.RowGood.Render("● Up"),
			"exited":      st.RowDim.Render("○ db"),
			"meter":       st.RowWarn.Render(Bar(0.5, 10)),
			"title":       st.HelpSection.Render("Container"),
			"rule":        st.HelpRule.Render("── "),
			"more":        st.DetailNote.Render("+" + strconv.Itoa(1+3+10-(h-1)) + " more"),
			"plain value": "  x0",
		} {
			if !strings.Contains(out, want) {
				t.Errorf("dark=%v: %s %q missing from %q", dark, name, want, out)
			}
		}
		if st.DetailLabel.Render("x") == "x" || st.DetailNote.Render("x") == "x" {
			t.Errorf("dark=%v: detail styles render plain text", dark)
		}
		// The muted color: the same as the help overlay's rule.
		if st.DetailLabel.GetForeground() != st.HelpRule.GetForeground() ||
			st.DetailNote.GetForeground() != st.HelpRule.GetForeground() {
			t.Errorf("dark=%v: detail label or note is not muted", dark)
		}
		if strings.Contains(out, st.RowGood.Render("x0")) {
			t.Errorf("dark=%v: a plain value is toned", dark)
		}

		// Without color.
		env := []string{"NO_COLOR=1", "TERM=xterm-256color"}
		prof := colorprofile.Env(env)
		if prof > colorprofile.Ascii {
			t.Fatalf("NO_COLOR gives profile %v, want Ascii or less", prof)
		}
		var buf bytes.Buffer
		cw := &colorprofile.Writer{Forward: &buf, Profile: prof}
		if _, err := cw.Write([]byte(out)); err != nil {
			t.Fatal(err)
		}
		if !sgrSetsColor(out) {
			t.Fatalf("dark=%v: colored output sets no color, the check is broken", dark)
		}
		if sgrSetsColor(buf.String()) {
			t.Errorf("dark=%v: no-color output sets a color: %q", dark, buf.String())
		}
		if got, want := ansi.Strip(buf.String()), ansi.Strip(out); got != want {
			t.Errorf("dark=%v: no-color text differs:\n got %q\nwant %q", dark, got, want)
		}
		checkShape(t, strings.Split(buf.String(), "\n"), w, h)
	}
}

// sgrOpenAtEnd replays the SGR sequences of line and reports whether a
// style is still in effect after its last character.
func sgrOpenAtEnd(line string) bool {
	open := false
	for _, m := range colorSGR.FindAllStringSubmatch(line, -1) {
		open = m[1] != "" && m[1] != "0"
	}
	return open
}

// The root joins pane lines between frame borders, so no line may leave a
// style in effect, and the padding after a toned value is never styled.
func TestRenderDetailNoStyleBleed(t *testing.T) {
	saved := Styles
	t.Cleanup(func() { Styles = saved })
	secs := []DetailSection{
		{Title: "Container", Fields: []DetailField{
			{Label: "STATE", Values: []DetailValue{TonedValue("● Up", ToneGood), TonedValue(strings.Repeat("x", 80), ToneBad)}},
			{Label: "IMAGE", Values: vals("nginx")},
		}},
		{Title: strings.Repeat("Long title ", 10)},
	}
	for _, dark := range []bool{true, false} {
		Styles = NewStyles(dark)
		for _, w := range []int{8, 20, 40} {
			for _, h := range []int{2, 4, 10} {
				for i, l := range RenderDetail(secs, w, h) {
					if sgrOpenAtEnd(l) {
						t.Errorf("dark=%v %dx%d line %d leaves a style open: %q", dark, w, h, i, l)
					}
				}
			}
		}
		line := RenderDetail(secs, 40, 4)[1]
		if want := Styles.RowGood.Render("● Up") + strings.Repeat(" ", 40-1-5-2-4); !strings.HasSuffix(line, want) {
			t.Errorf("dark=%v: toned value %q is not closed before its padding (want suffix %q)", dark, line, want)
		}
	}
}

// Wide runes and invalid UTF-8 never break the width: a wide rune that
// does not fit before the ellipsis leaves a padded cell, and each invalid
// sequence is drawn as one U+FFFD.
func TestRenderDetailUnusualText(t *testing.T) {
	sec := func(title string, label string, v ...string) []DetailSection {
		return []DetailSection{{Title: title, Fields: []DetailField{{Label: label, Values: vals(v...)}}}}
	}
	for _, tc := range []struct {
		name  string
		secs  []DetailSection
		width int
		want  []string
	}{
		{
			// 7 inner cells: label 1, gap 2, value 4. 中文中文 is cut to
			// 中…, 3 cells, and padded.
			name: "wide value", secs: sec("T", "L", "中文中文"), width: 9,
			want: []string{" ── T ── ", " L  中…  "},
		},
		{
			// room 3: the wide title is cut to 中….
			name: "wide title cut", secs: sec("中文", "L", "v"), width: 10,
			want: []string{" ── 中… ─ ", " L  v     "},
		},
		{
			// room 2: 中文 cut would be a bare …, so the rule has no title.
			name: "wide title dropped", secs: sec("中文", "L", "v"), width: 9,
			want: []string{" ─────── ", " L  v    "},
		},
		{
			name: "narrow title kept", secs: sec("abc", "L", "v"), width: 9,
			want: []string{" ── a… ─ ", " L  v    "},
		},
		{
			name: "invalid UTF-8", secs: sec("T\xff", "L\xe4\xb8", "a\xffb", "\xe4\xb8"), width: 12,
			want: []string{" ── T\uFFFD ──── ", " L\uFFFD  a\uFFFDb    ", "     \uFFFD      "},
		},
		{
			// Blank text counts as none: the value shows "-", the title
			// is dropped and a blank label takes no column.
			name: "blank text", secs: sec("  ", " \t", "\n", " ", "\r\n"), width: 8,
			want: []string{" ────── ", " -      ", " -      ", " -      "},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lines := RenderDetail(tc.secs, tc.width, len(tc.want))
			checkShape(t, lines, tc.width, len(tc.want))
			for i, l := range lines {
				if !utf8.ValidString(l) {
					t.Errorf("line %d is not valid UTF-8: %q", i, l)
				}
				if got := ansi.Strip(l); got != tc.want[i] {
					t.Errorf("line %d:\n got %q\nwant %q", i, got, tc.want[i])
				}
			}
		})
	}
}

// Every width and height, the `+N more` line at narrow widths included,
// gives exactly height lines of exactly width cells, and the note is cut
// like any other text.
func TestRenderDetailSizes(t *testing.T) {
	secs := []DetailSection{
		{Title: "Container", Fields: []DetailField{
			{Label: "STATE", Values: []DetailValue{TonedValue("● Up 5 minutes", ToneGood)}},
			{Label: "WORKING DIR", Values: vals("/srv/中文/app", "\xffbad", "")},
		}},
		{Title: "Used by", Fields: []DetailField{{Values: vals("● web", "○ old", "● api")}}},
	}
	for w := 0; w <= 40; w++ {
		for h := 0; h <= 6; h++ {
			lines := RenderDetail(secs, w, h)
			checkShape(t, lines, w, h)
			if h == 0 || w < 3 {
				continue
			}
			// 10 lines in all (rule, 4 field lines, blank, rule, 3 users):
			// every height here cuts.
			last := ansi.Strip(lines[h-1])
			note := Truncate("+"+strconv.Itoa(10-(h-1))+" more", w-2)
			if want := " " + note + strings.Repeat(" ", w-2-ansi.StringWidth(note)) + " "; last != want {
				t.Errorf("%dx%d: last line %q, want %q", w, h, last, want)
			}
		}
	}
}

// A value's tail stays whole when the value is cut: its text is cut
// instead, padding first. A tail too wide to leave the text two cells cuts
// the joined value from its end.
func TestRenderDetailKeepsTail(t *testing.T) {
	const w = 22 // inner 20, no label column
	for _, tc := range []struct {
		name       string
		text, tail string
		want       string
	}{
		{"fits", "data → /d", " (ro)", "data → /d (ro)"},
		{"text cut", "data → /var/lib/postgresql/data", " (ro)", "data → /var/li… (ro)"},
		{"padding trimmed", "net" + strings.Repeat(" ", 20), " 172.30.100.200", "net 172.30.100.200"},
		{"name cut", "a_long_network_name", " 172.30.100.200", "a_lo… 172.30.100.200"},
		{"tail too wide", "x", " 2001:db8:aaaa:bbbb::1", "x 2001:db8:aaaa:bbb…"},
		{"no tail", "data → /var/lib/postgresql/data", "", "data → /var/lib/pos…"},
		{"control in tail", "n", " \x1b[2J1.2.3.4", "n " + Clean("\x1b[2J") + "1.2.3.4"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			secs := []DetailSection{{Title: "Mounts", Fields: []DetailField{{Values: []DetailValue{PlainValueTail(tc.text, tc.tail)}}}}}
			checkShape(t, RenderDetail(secs, w, 2), w, 2)
			got := plainDetail(t, secs, w, 2)[1]
			if want := wantRow(tc.want, w); got != want {
				t.Errorf("line %q, want %q", got, want)
			}
		})
	}
}

// Only the shown lines are laid out, and the `+N more` count still covers
// every value, however many a field holds.
func TestRenderDetailManyValues(t *testing.T) {
	many := make([]string, 10000)
	for i := range many {
		many[i] = "c" + strconv.Itoa(i)
	}
	secs := []DetailSection{{Title: "Used by", Fields: []DetailField{{Values: vals(many...)}}}}
	if n := len(layoutDetail(secs, 4)); n != 4 {
		t.Errorf("laid out %d lines, want 4", n)
	}
	got := plainDetail(t, secs, 30, 5)
	if want := wantRow("+"+strconv.Itoa(10001-4)+" more", 30); got[4] != want {
		t.Errorf("last line %q, want %q", got[4], want)
	}
	if want := wantRow("c2", 30); got[3] != want {
		t.Errorf("line 3 %q, want %q", got[3], want)
	}
}

func TestDetailLineCount(t *testing.T) {
	secs := []DetailSection{
		{Title: "A", Fields: []DetailField{{Label: "X", Values: vals("1", "2")}, {Label: "Y"}}},
		{Title: "B"},
	}
	// rule, 1, 2, -, blank, rule
	if got := detailLineCount(secs); got != 6 {
		t.Errorf("detailLineCount = %d, want 6", got)
	}
	if got := len(layoutDetail(secs, 100)); got != 6 {
		t.Errorf("layoutDetail laid out %d lines, want 6", got)
	}
	if got := detailLineCount(nil); got != 0 {
		t.Errorf("detailLineCount(nil) = %d, want 0", got)
	}
}

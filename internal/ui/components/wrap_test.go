package components

import (
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestWrapBreaks(t *testing.T) {
	tests := []struct {
		name  string
		text  string
		width int
		want  []int // nil: only the invariants are checked
	}{
		{"empty", "", 10, []int{0}},
		{"shorter than a row", "abc", 10, []int{0}},
		{"exact multiple", strings.Repeat("a", 20), 10, []int{0, 10}},
		{"remainder", strings.Repeat("a", 25), 10, []int{0, 10, 20}},
		{"one over", strings.Repeat("a", 11), 10, []int{0, 10}},
		{"ascii width 1", "abc", 1, []int{0, 1, 2}},
		{"width below 1 counts as 1", "abc", 0, []int{0, 1, 2}},
		{"cjk crossing the edge starts the next row", "abc世def", 4, []int{0, 3, 7}},
		{"cjk filling a row exactly", "世世世", 4, []int{0, 4}},
		{"cjk at width 1 has its own row", "世a世", 1, []int{0, 2, 3}},
		{"emoji with variation selector crossing the edge", "abc⚠️def", 4, nil},
		{"cjk plus combining mark crossing the edge", "abc世́def", 4, []int{0, 3, 7}},
		{"zwj emoji", "ab👨‍👩‍👧‍👦cd", 3, nil},
		{"replacement character", "ab�cd�e", 2, nil},
		{"zero-width space stays with its row", "abc\u200bdef", 3, nil},
		{"tab and other controls", "a\tb\x1fc", 2, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := WrapBreaks(tt.text, tt.width)
			if tt.want != nil && !slices.Equal(got, tt.want) {
				t.Errorf("WrapBreaks(%q, %d) = %v, want %v", tt.text, tt.width, got, tt.want)
			}
			checkWrapBreaks(t, tt.text, tt.width, got)
		})
	}
}

// checkWrapBreaks checks what every result must satisfy: it starts at 0,
// strictly increases, the rows cut with ansi.Cut join into the original text,
// and no row is wider than width unless it holds a single cluster.
func checkWrapBreaks(t *testing.T, text string, width int, breaks []int) {
	t.Helper()
	width = max(width, 1)
	if len(breaks) == 0 || breaks[0] != 0 {
		t.Fatalf("breaks %v do not start at 0", breaks)
	}
	var joined strings.Builder
	for k, b := range breaks {
		end := 1 << 30
		if k+1 < len(breaks) {
			end = breaks[k+1]
			if end <= b {
				t.Fatalf("breaks %v are not increasing", breaks)
			}
		}
		row := ansi.Cut(text, b, end)
		joined.WriteString(row)
		if w := ansi.StringWidth(row); w > width && clusters(row) > 1 {
			t.Errorf("row %d %q is %d cells wide, over %d, with several clusters", k, row, w, width)
		}
	}
	if joined.String() != text {
		t.Errorf("rows joined = %q, want %q (breaks %v)", joined.String(), text, breaks)
	}
}

func clusters(s string) int {
	n := 0
	for s != "" {
		c, _ := ansi.FirstGraphemeCluster(s, ansi.GraphemeWidth)
		if c == "" {
			break
		}
		s = s[len(c):]
		n++
	}
	return n
}

// The ASCII fast path and the cluster walk must agree.
func TestWrapBreaksFastPathAgrees(t *testing.T) {
	text := strings.Repeat("abcdefghij", 7) + "k"
	for _, width := range []int{1, 2, 3, 7, 10, 70, 71, 100} {
		fast := WrapBreaks(text, width)
		slow := WrapBreaks(text+"\u200b", width) // not printable ASCII: walks clusters
		if !slices.Equal(fast, slow) {
			t.Errorf("width %d: fast %v, slow %v", width, fast, slow)
		}
	}
}

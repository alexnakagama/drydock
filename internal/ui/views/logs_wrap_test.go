package views

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
	"github.com/moby/moby/api/types/container"

	"github.com/alexnakagama/drydock/internal/docker/dockerfake"
	settings "github.com/alexnakagama/drydock/internal/prefs"
	"github.com/alexnakagama/drydock/internal/ui/components"
	"github.com/alexnakagama/drydock/internal/ui/keys"
	"github.com/alexnakagama/drydock/internal/ui/uitest"
)

// prefsView returns a logs view w x h with no stream, using prefs (nil for
// the defaults).
func prefsView(t *testing.T, w, h int, prefs *Prefs) *logsView {
	t.Helper()
	lv := newLogsView(nil, "id", "web", logsConfig{}, prefs)
	t.Cleanup(lv.Close)
	lv.SetSize(w, h)
	return lv
}

// rowsOf returns the rows the view draws, without styling or trailing
// blanks.
func rowsOf(lv *logsView) []string {
	rows := strings.Split(ansi.Strip(lv.View()), "\n")
	for i, r := range rows {
		rows[i] = strings.TrimRight(r, " ")
	}
	return rows
}

// digits returns n printable cells: 0123456789 repeated.
func digits(n int) string {
	return strings.Repeat("0123456789", n/10+1)[:n]
}

// numbered returns "line 1" to "line n".
func numbered(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("line %d", i+1)
	}
	return out
}

// press sends each key to the view, as the root does.
func press(lv *logsView, names ...string) {
	for _, n := range names {
		lv.Update(uitest.KeyPress(n))
	}
}

// stamped returns a raw line recorded at t.
func stamped(text string, t time.Time) rawLine { return rawLine{text: text, time: t.UnixNano()} }

var logDay = time.Date(2026, 11, 28, 10, 15, 2, 123456789, time.UTC)

// Spec "Long line wrapped": a 200-cell line takes rows of 80, 80 and 40.
func TestLogsWrapLongLine(t *testing.T) {
	t.Parallel()
	lv := prefsView(t, 80, 6, &Prefs{LogsWrap: true})
	s := digits(200)
	lv.append(raws(s))
	rows := rowsOf(lv)
	if want := []string{s[:80], s[80:160], s[160:], "", "", ""}; !slices.Equal(rows, want) {
		t.Errorf("rows = %q, want %q", rows, want)
	}
	if got := scrollPos(lv.ScrollPosition()); got != "1-1/1" {
		t.Errorf("position %s, want 1-1/1", got)
	}
}

// Spec "Short lines unchanged".
func TestLogsWrapShortLinesUnchanged(t *testing.T) {
	t.Parallel()
	plain := prefsView(t, 80, 10, nil)
	wrapped := prefsView(t, 80, 10, &Prefs{LogsWrap: true})
	for _, lv := range []*logsView{plain, wrapped} {
		lv.append(raws(numbered(40)...))
	}
	if a, b := lv0(plain), lv0(wrapped); a != b {
		t.Errorf("wrapped view differs from the plain one:\n%s\nvs\n%s", b, a)
	}
	if a, b := scrollPos(plain.ScrollPosition()), scrollPos(wrapped.ScrollPosition()); a != b {
		t.Errorf("position %s while wrapping, %s otherwise", b, a)
	}
}

func lv0(lv *logsView) string { return strings.Join(rowsOf(lv), "\n") }

// Spec "No sideways scrolling": the right key does nothing while wrapping.
func TestLogsWrapNoSideways(t *testing.T) {
	t.Parallel()
	lv := prefsView(t, 40, 6, &Prefs{LogsWrap: true})
	lv.append(raws(digits(100)))
	before := lv0(lv)
	press(lv, "right", "right")
	if after := lv0(lv); after != before {
		t.Errorf("view changed on the right key:\n%s\nto\n%s", before, after)
	}
	// Switching wrap off again must not reveal a sideways offset.
	press(lv, "w")
	if rows := rowsOf(lv); !strings.HasPrefix(rows[0], digits(100)[:30]) {
		t.Errorf("first row after unwrapping %q starts at a sideways offset", rows[0])
	}
}

// Spec "Scrolling by rows": the down key moves one screen row, which can be the
// middle of a wrapped line.
func TestLogsWrapScrollsByRows(t *testing.T) {
	t.Parallel()
	lv := prefsView(t, 80, 4, &Prefs{LogsWrap: true})
	s := digits(200)
	lv.append(raws(s, s, s))
	press(lv, "g", "j")
	if lv.pager.Top() != 0 || lv.pager.TopRow() != 1 {
		t.Fatalf("after j: top line %d row %d, want line 0 row 1", lv.pager.Top(), lv.pager.TopRow())
	}
	if rows := rowsOf(lv); rows[0] != s[80:160] {
		t.Errorf("first row %q, want the second row of the line", rows[0])
	}
	if lv.follow {
		t.Error("still following after scrolling up")
	}
}

// Spec "Toggling keeps the place": paused with line 120 at the top, w and w again
// keep line 120 first, starting with its first row.
func TestLogsWrapToggleKeepsPlace(t *testing.T) {
	t.Parallel()
	p := &Prefs{}
	lv := prefsView(t, 80, 10, p)
	lv.append(raws(numbered(500)...))
	press(lv, "g")
	for range 119 {
		press(lv, "j")
	}
	if rows := rowsOf(lv); rows[0] != "line 120" || lv.follow {
		t.Fatalf("setup: first row %q, following %v", rows[0], lv.follow)
	}
	press(lv, "w")
	if !p.LogsWrap || !lv.pager.Wrapping() {
		t.Fatal("w did not turn wrapping on")
	}
	if rows := rowsOf(lv); rows[0] != "line 120" || lv.pager.TopRow() != 0 || lv.follow {
		t.Errorf("wrapping on: first row %q row %d following %v, want line 120 first, paused", rows[0], lv.pager.TopRow(), lv.follow)
	}
	press(lv, "w")
	if rows := rowsOf(lv); rows[0] != "line 120" || lv.follow || lv.pager.Wrapping() {
		t.Errorf("wrapping off: first row %q following %v, want line 120 first, paused", rows[0], lv.follow)
	}
}

// Spec "Toggling while following": the newest line stays at the bottom.
func TestLogsWrapToggleWhileFollowing(t *testing.T) {
	t.Parallel()
	lv := prefsView(t, 40, 6, nil)
	lines := make([]string, 30)
	for i := range lines {
		lines[i] = fmt.Sprintf("%02d %s", i, digits(95))
	}
	lv.append(raws(lines...))
	newest := lines[29]
	for _, on := range []bool{true, false} {
		press(lv, "w")
		if !lv.follow || !lv.pager.AtBottom() {
			t.Fatalf("wrap %v: following %v, at bottom %v", on, lv.follow, lv.pager.AtBottom())
		}
		rows := rowsOf(lv)
		last := rows[len(rows)-1]
		if on && (last == "" || !strings.HasSuffix(newest, last)) {
			t.Errorf("wrapping: last row %q is not the end of the newest line", last)
		}
		if !on && !strings.HasPrefix(last, "29 ") {
			t.Errorf("not wrapping: last row %q is not the newest line", last)
		}
		if got := lv.Indicators()[0]; got != "following" {
			t.Errorf("wrap %v: state %q, want following", on, got)
		}
	}
}

// Spec "Styling kept on wrapped rows": a search match split across two rows is
// highlighted on both.
func TestLogsWrapStylingAcrossRows(t *testing.T) {
	lv := prefsView(t, 78, 6, &Prefs{LogsWrap: true})
	text := strings.Repeat("a", 75) + "error tail"
	lv.append(raws(text))
	search(lv, "error")

	var buf bytes.Buffer
	prof := colorprofile.Env([]string{"NO_COLOR=1", "TERM=xterm-256color"})
	if _, err := (&colorprofile.Writer{Forward: &buf, Profile: prof}).Write([]byte(lv.View())); err != nil {
		t.Fatal(err)
	}
	rows := strings.Split(buf.String(), "\n")
	underlined := func(row string) bool {
		for _, m := range sgrRE.FindAllStringSubmatch(row, -1) {
			if slices.Contains(strings.Split(m[1], ";"), "4") {
				return true
			}
		}
		return false
	}
	if sgrRE.ReplaceAllString(rows[0], "") == "" || !underlined(rows[0]) || !underlined(rows[1]) {
		t.Errorf("match split over two rows is not underlined on both:\n%q\n%q", rows[0], rows[1])
	}
	// The part of the second row after the match is not.
	if strings.Contains(sgrRE.ReplaceAllString(rows[1], ""), "or tail") && strings.HasSuffix(strings.TrimRight(rows[1], " "), "tail\x1b[m") {
		t.Errorf("text after the match is styled as part of it: %q", rows[1])
	}
	if got := strings.TrimRight(ansi.Strip(strings.Join(rows[:2], "")), " "); got != text {
		t.Errorf("rows joined = %q, want %q", got, text)
	}
}

// A line with a wide character next to a zero-width one gets the row count
// WrapBreaks gives, not ceil(width / window width); every case agrees with
// WrapBreaks, with and without the timestamp column.
func TestLogsRowsMatchWrapBreaks(t *testing.T) {
	t.Parallel()
	lines := []string{
		"",
		"short",
		"世世世",
		"世́世́世́世́世́",
		strings.Repeat("⚠️", 12),
		"ab世cd世ef世gh世",
		"👨‍👩‍👧‍👦 family 👨‍👩‍👧‍👦 and more family text",
		strings.Repeat("�", 9),
		digits(100),
		digits(80),
		digits(81),
	}
	for _, stamps := range []bool{false, true} {
		for _, w := range []int{1, 2, 3, 4, 5, 7, 10, 26, 30, 80} {
			lv := prefsView(t, w, 5, &Prefs{LogsWrap: true, LogsTimestamps: stamps})
			lv.append(slices.Collect(func(yield func(rawLine) bool) {
				for i, l := range lines {
					if !yield(rawLine{text: l, time: []int64{0, logDay.UnixNano()}[i%2]}) {
						return
					}
				}
			}))
			for i := range lines {
				l := lv.shownLine(i)
				text := l.text
				if stamps {
					text = stampPrefix(l.time) + text
				}
				if got, want := lv.rows(i), len(components.WrapBreaks(text, w)); got != want {
					t.Errorf("stamps %v width %d line %q: rows = %d, WrapBreaks gives %d", stamps, w, lines[i], got, want)
				}
			}
		}
	}
	// The case the shortcut would get wrong: three 2-cell characters in a
	// 3-cell window take three rows, not ceil(6/3) = 2.
	lv := prefsView(t, 3, 5, &Prefs{LogsWrap: true})
	lv.append(raws("世世世"))
	if got := lv.rows(0); got != 3 {
		t.Errorf("rows of 世世世 in 3 cells = %d, want 3", got)
	}
}

// A wider terminal can bring the newest line into view of a paused view,
// which then follows again.
func TestLogsWidenResumesFollowing(t *testing.T) {
	t.Parallel()
	lv := prefsView(t, 20, 5, &Prefs{LogsWrap: true})
	long := make([]string, 10)
	for i := range long {
		long[i] = digits(30) // two rows at 20 cells, one at 40
	}
	lv.append(raws(long...))
	press(lv, "k")
	if lv.follow || lv.Indicators()[0] != "paused" {
		t.Fatalf("one row up: following %v, state %q; want paused", lv.follow, lv.Indicators()[0])
	}
	lv.SetSize(40, 5)
	if !lv.follow || lv.Indicators()[0] != "following" {
		t.Errorf("after widening: following %v, state %q; want following", lv.follow, lv.Indicators()[0])
	}
	// A paused view that is still far from the end stays paused.
	lv.SetSize(20, 5)
	press(lv, "g")
	lv.SetSize(40, 5)
	if lv.follow {
		t.Error("a view at the top resumed following after widening")
	}
}

// Spec "Timestamps shown".
func TestLogsTimestampsShown(t *testing.T) {
	t.Parallel()
	lv := prefsView(t, 80, 5, nil)
	lv.append([]rawLine{stamped("GET /health 200", logDay)})
	if got := rowsOf(lv)[0]; got != "GET /health 200" {
		t.Errorf("timestamps off: row %q (spec \"Timestamps hidden by default\")", got)
	}
	press(lv, "t")
	if got, want := rowsOf(lv)[0], "2026-11-28T10:15:02.123Z GET /health 200"; got != want {
		t.Errorf("row = %q, want %q", got, want)
	}
	_, spans := lv.shownStyled(0)
	if len(spans) != 1 || spans[0] != (components.Span{Start: 0, End: 24, Kind: components.KindLogTime}) {
		t.Errorf("spans = %+v, want the time dimmed", spans)
	}
	if !lv.prefs.LogsTimestamps {
		t.Error("the setting was not changed")
	}
}

// Spec "Application timestamp still dimmed".
func TestLogsTimestampsKeepApplicationTimeDimmed(t *testing.T) {
	t.Parallel()
	lv := prefsView(t, 80, 5, &Prefs{LogsTimestamps: true})
	lv.append([]rawLine{stamped("[2026-11-28 10:15:02] started", logDay)})
	text, spans := lv.shownStyled(0)
	want := []components.Span{
		{Start: 0, End: 24, Kind: components.KindLogTime},
		{Start: 25, End: 25 + len("[2026-11-28 10:15:02]"), Kind: components.KindLogTime},
	}
	if !slices.Equal(spans, want) {
		t.Errorf("spans = %+v, want %+v", spans, want)
	}
	if text != "2026-11-28T10:15:02.123Z [2026-11-28 10:15:02] started" {
		t.Errorf("text = %q", text)
	}
}

// A line with no recorded time starts with blank space of the same width.
func TestLogsTimestampsBlankWithoutTime(t *testing.T) {
	t.Parallel()
	lv := prefsView(t, 80, 5, &Prefs{LogsTimestamps: true})
	lv.append([]rawLine{{text: "continued"}, stamped("recorded", logDay)})
	rows := rowsOf(lv)
	if want := strings.Repeat(" ", 25) + "continued"; rows[0] != want {
		t.Errorf("row 0 = %q, want %q", rows[0], want)
	}
	if want := "2026-11-28T10:15:02.123Z recorded"; rows[1] != want {
		t.Errorf("row 1 = %q, want %q", rows[1], want)
	}
	if _, spans := lv.shownStyled(0); len(spans) != 0 {
		t.Errorf("a line without a time has spans %+v", spans)
	}
}

// Spec "Output kept when toggling": the same lines, no stream reopened.
func TestLogsTimestampsToggleKeepsLines(t *testing.T) {
	t.Parallel()
	lv := prefsView(t, 80, 10, nil)
	in := make([]rawLine, 300)
	for i := range in {
		in[i] = stamped(fmt.Sprintf("line %d", i), logDay.Add(time.Duration(i)*time.Second))
	}
	lv.append(in)
	ctx, batches := lv.ctx, lv.batches
	before := lv0(lv)
	press(lv, "t")
	if on := lv0(lv); on == before || !strings.Contains(on, "2026-11-28T10:20:") {
		t.Errorf("column not shown:\n%s", on)
	}
	press(lv, "t")
	if after := lv0(lv); after != before {
		t.Errorf("after two toggles:\n%s\nwant\n%s", after, before)
	}
	if lv.lines.Len() != 300 || lv.ctx != ctx || ctx.Err() != nil || lv.batches != batches {
		t.Error("toggling touched the stream or the kept lines")
	}
}

// Spec "Search ignores the column".
func TestLogsTimestampsSearchIgnoresColumn(t *testing.T) {
	t.Parallel()
	lv := prefsView(t, 80, 10, &Prefs{LogsTimestamps: true})
	lv.append([]rawLine{stamped("plain", logDay), stamped("on 2026-11-28 we ship", logDay), stamped("again", logDay)})
	search(lv, "2026-11-28")
	if len(lv.matches) != 1 || curLine(lv) != 2 {
		t.Fatalf("matches %v, current %d; want only line 2", lv.matches, curLine(lv))
	}
	// The highlight lies on the text, after the column.
	text, spans := lv.shownStyled(1)
	var hit components.Span
	for _, sp := range spans {
		if sp.Kind == components.KindMatchCurrent {
			hit = sp
		}
	}
	if got := text[hit.Start:hit.End]; got != "2026-11-28" || hit.Start < stampWidth {
		t.Errorf("highlight covers %q at %d, want the text's own date after the column", got, hit.Start)
	}
	for _, i := range []int{0, 2} {
		for _, sp := range func() []components.Span { _, s := lv.shownStyled(i); return s }() {
			if sp.Kind == components.KindMatch || sp.Kind == components.KindMatchCurrent {
				t.Errorf("line %d is highlighted: %+v", i+1, sp)
			}
		}
	}
}

// Spec "Column wraps with the line": 70 cells of text and the 25-cell column
// take two rows, of 25+55 and 15 cells.
func TestLogsTimestampColumnWraps(t *testing.T) {
	t.Parallel()
	lv := prefsView(t, 80, 5, &Prefs{LogsWrap: true, LogsTimestamps: true})
	s := digits(70)
	lv.append([]rawLine{stamped(s, logDay)})
	want := []string{"2026-11-28T10:15:02.123Z " + s[:55], s[55:], "", "", ""}
	if got := rowsOf(lv); !slices.Equal(got, want) {
		t.Errorf("rows = %q, want %q", got, want)
	}
}

// The column counts for sideways scrolling: the end of a 100-cell line can
// be reached.
func TestLogsTimestampColumnScrollsSideways(t *testing.T) {
	t.Parallel()
	lv := prefsView(t, 80, 5, &Prefs{LogsTimestamps: true})
	s := digits(100)
	lv.append([]rawLine{stamped(s, logDay)})
	for range 20 {
		press(lv, "right")
	}
	// 25 cells of column and 100 of text, in 80: 45 cells scroll away.
	if got, want := rowsOf(lv)[0], s[20:]; got != want {
		t.Errorf("row = %q, want %q", got, want)
	}
	// Turning the column off keeps the offset within the narrower content.
	press(lv, "t")
	if got, want := rowsOf(lv)[0], s[20:]; got != want {
		t.Errorf("without the column: row = %q, want %q", got, want)
	}
}

// Wrap and timestamps follow the shared settings: a change made elsewhere
// reaches the view at its next update and resize.
func TestLogsViewReadsSharedSettings(t *testing.T) {
	t.Parallel()
	p := &Prefs{}
	lv := prefsView(t, 20, 5, p)
	lv.append([]rawLine{stamped(digits(30), logDay)})
	if lv.pager.Wrapping() || lv.stamps {
		t.Fatal("setup: the view wraps or shows timestamps")
	}
	p.LogsWrap = true
	lv.Update(nil)
	if !lv.pager.Wrapping() {
		t.Error("the view did not start wrapping at its next update")
	}
	p.LogsTimestamps = true
	lv.SetSize(20, 5)
	if !lv.stamps {
		t.Error("the view did not show timestamps at its next resize")
	}
	p.LogsWrap, p.LogsTimestamps = false, false
	lv.Wheel(0, 0)
	if lv.pager.Wrapping() || lv.stamps {
		t.Error("the view kept its settings after they were turned off")
	}
}

// Without prefs the view has its own: w and t still work.
func TestLogsViewWithoutPrefs(t *testing.T) {
	t.Parallel()
	lv := prefsView(t, 20, 5, nil)
	lv.append(raws(digits(30)))
	if cmd := lv.Update(uitest.KeyPress("w")); cmd != nil {
		t.Errorf("w returned a command with nothing to save: %v", cmd)
	}
	if !lv.pager.Wrapping() {
		t.Error("w did not turn wrapping on")
	}
}

// Spec "New log lines while paused".
func TestLogsPausedCounter(t *testing.T) {
	t.Parallel()
	state := func(lv *logsView) string { return lv.Indicators()[0] }
	more := func(lv *logsView, n int) {
		lv.Update(logLinesMsg{view: lv.id, lines: raws(numbered(n)...)})
	}

	lv := prefsView(t, 80, 10, nil)
	more(lv, 100)
	press(lv, "g")
	if got := state(lv); got != "paused" {
		t.Fatalf("paused with nothing new: state %q, want paused", got)
	}
	more(lv, 42)
	if got := state(lv); got != "paused · 42 new" {
		t.Errorf("state %q, want paused · 42 new", got)
	}
	// The count keeps growing, and scrolling about does not reset it.
	press(lv, "j", "j")
	more(lv, 8)
	if got := state(lv); got != "paused · 50 new" {
		t.Errorf("state %q, want paused · 50 new", got)
	}
	press(lv, "G")
	if got := state(lv); got != "following" {
		t.Errorf("after G: state %q, want following", got)
	}
	more(lv, 5)
	press(lv, "g")
	if got := state(lv); got != "paused" {
		t.Errorf("paused again: state %q, want the count to start from zero", got)
	}

	// The stream ends: `ended` takes over.
	more(lv, 3)
	if got := state(lv); got != "paused · 3 new" {
		t.Fatalf("state %q, want paused · 3 new", got)
	}
	lv.Update(logLinesMsg{view: lv.id, end: true})
	if got := state(lv); got != "ended" {
		t.Errorf("after the stream ended: state %q, want ended", got)
	}
}

// Spec "Matches-only count": 10 lines arrive, 2 match.
func TestLogsPausedCounterMatchesOnly(t *testing.T) {
	t.Parallel()
	lv := searchView(t, 200, 10, 20, 150)
	search(lv, "error")
	press(lv, "f")
	if lv.shownLen() != 3 {
		t.Fatalf("matches-only shows %d lines, want 3", lv.shownLen())
	}
	// Three matching lines fit the window: nothing to scroll, so scroll the
	// window out of the way to pause.
	lv.SetSize(80, 2)
	press(lv, "g")
	if lv.follow {
		t.Fatal("setup: still following")
	}
	in := raws(numbered(10)...)
	in[3].text += " error"
	in[7].text += " error"
	lv.Update(logLinesMsg{view: lv.id, lines: in})
	if got := lv.Indicators()[0]; got != "paused · 2 new" {
		t.Errorf("state %q, want paused · 2 new", got)
	}
	// The count is of arrivals, so leaving matches-only mode counts them all.
	press(lv, "f")
	if lv.follow {
		t.Fatal("setup: leaving matches-only mode resumed following")
	}
	if got := lv.Indicators()[0]; got != "paused · 10 new" {
		t.Errorf("full mode: state %q, want paused · 10 new", got)
	}
}

// The count survives lines being dropped from the front.
func TestLogsPausedCounterWithDrops(t *testing.T) {
	t.Parallel()
	lv := newLogsView(nil, "id", "web", logsConfig{maxLines: 30}, nil)
	t.Cleanup(lv.Close)
	lv.SetSize(80, 10)
	lv.append(raws(numbered(30)...))
	press(lv, "g")
	lv.append(raws(numbered(12)...))
	if got := lv.Indicators()[0]; got != "paused · 12 new" {
		t.Errorf("state %q, want paused · 12 new", got)
	}
}

// Spec "Wheel in wrapped logs": three rows per step, nothing sideways, and
// following resumes at the end.
func TestLogsWheelInWrappedLogs(t *testing.T) {
	t.Parallel()
	lv := prefsView(t, 20, 5, &Prefs{LogsWrap: true})
	s := digits(200) // 10 rows
	lv.append(raws(s, "after one", "after two"))
	press(lv, "g")
	lv.Wheel(1, 0)
	if lv.pager.Top() != 0 || lv.pager.TopRow() != 3 {
		t.Fatalf("after one step: line %d row %d, want line 0 row 3", lv.pager.Top(), lv.pager.TopRow())
	}
	if rows := rowsOf(lv); rows[0] != s[60:80] {
		t.Errorf("first row %q, want the fourth row of the line", rows[0])
	}
	before := lv0(lv)
	lv.Wheel(0, 1)
	lv.Wheel(0, -3)
	if after := lv0(lv); after != before || lv.pager.TopRow() != 3 {
		t.Errorf("a sideways wheel step scrolled:\n%s\nto\n%s", before, after)
	}
	if lv.follow {
		t.Error("following while scrolled near the top")
	}
}

func TestLogsWheelResumesFollowingInWrappedLogs(t *testing.T) {
	t.Parallel()
	lv := prefsView(t, 20, 4, &Prefs{LogsWrap: true})
	lines := make([]string, 10)
	for i := range lines {
		lines[i] = fmt.Sprintf("%d%s", i, digits(29)) // two rows
	}
	lv.append(raws(lines...))
	press(lv, "k", "k") // two rows above the end
	if lv.follow || lv.Indicators()[0] != "paused" {
		t.Fatalf("setup: following %v, state %q", lv.follow, lv.Indicators()[0])
	}
	lv.Wheel(1, 0)
	if !lv.follow || lv.Indicators()[0] != "following" {
		t.Errorf("after the wheel: following %v, state %q; want following", lv.follow, lv.Indicators()[0])
	}
	rows := rowsOf(lv)
	if last := rows[len(rows)-1]; last != lines[9][20:] {
		t.Errorf("last row %q, want the last row of the newest line %q", last, lines[9][20:])
	}
	// Up again pauses.
	lv.Wheel(-1, 0)
	if lv.follow {
		t.Error("still following after a wheel step up")
	}
}

// Dragging the scrollbar to the bottom while wrapping resumes following.
func TestLogsSeekInWrappedLogs(t *testing.T) {
	t.Parallel()
	lv := prefsView(t, 20, 5, &Prefs{LogsWrap: true})
	lines := make([]string, 50)
	for i := range lines {
		lines[i] = digits(45) // three rows
	}
	lv.append(raws(lines...))
	lv.Seek(0)
	if lv.follow || lv.pager.Top() != 0 || lv.pager.TopRow() != 0 {
		t.Errorf("Seek(0): line %d row %d following %v; want the top, paused", lv.pager.Top(), lv.pager.TopRow(), lv.follow)
	}
	lv.Seek(0.5)
	if lv.follow {
		t.Error("following in the middle")
	}
	lv.Seek(1)
	if !lv.follow || !lv.pager.AtBottom() || lv.Indicators()[0] != "following" {
		t.Errorf("Seek(1): following %v, at bottom %v, state %q; want following", lv.follow, lv.pager.AtBottom(), lv.Indicators()[0])
	}
	if got := scrollPos(lv.ScrollPosition()); !strings.HasSuffix(got, "/50") {
		t.Errorf("position %s", got)
	}
}

// Search state and wrapping together: leaving matches-only mode while
// wrapping keeps the reader's place by lines, not rows.
func TestLogsMatchesOnlyEndsInWrapMode(t *testing.T) {
	t.Parallel()
	lv := prefsView(t, 20, 5, &Prefs{LogsWrap: true})
	lines := make([]string, 100)
	for i := range lines {
		lines[i] = fmt.Sprintf("line %d", i+1)
		if (i+1)%25 == 0 {
			lines[i] += " " + digits(30) + " error"
		}
	}
	lv.append(raws(lines...))
	search(lv, "error")
	press(lv, "f") // matches only
	press(lv, "g", "j")
	lv.Back() // clears the search and the narrowing
	// Whatever line was on top of the narrowed view is on top again.
	if lv.matchesOnly || lv.shownLen() != 100 {
		t.Fatalf("matchesOnly %v shown %d", lv.matchesOnly, lv.shownLen())
	}
	if rows := rowsOf(lv); !strings.HasPrefix(rows[0], "line 25 ") {
		t.Errorf("first row %q, want the line the narrowed view had at its top", rows[0])
	}
}

// Spec "Logs sections": the logs view reports its keys in this order, with
// the keys that do not apply as disabled copies and the real keymap untouched.
func TestLogsKeyHelp(t *testing.T) {
	t.Parallel()
	lv := prefsView(t, 80, 10, nil)
	lv.append(raws(numbered(5)...))
	want := func(search, wrapping, ended bool) []string {
		var out []string
		entry := func(k, d string, enabled bool) {
			if !enabled {
				k = "-" + k
			}
			out = append(out, k+" "+d)
		}
		if ended {
			entry("r", "reopen", true)
		}
		entry("G", "follow", true)
		entry("/", "search", true)
		entry("n", "next match", search)
		entry("N", "previous match", search)
		entry("f", "matches only", search)
		entry("w", "wrap", true)
		entry("t", "timestamps", true)
		for _, b := range []struct{ k, d string }{{"↑/k", "up"}, {"↓/j", "down"}, {"pgup", "page up"}, {"pgdn", "page down"}, {"g", "top"}} {
			entry(b.k, b.d, true)
		}
		entry("←", "scroll left", !wrapping)
		entry("→", "scroll right", !wrapping)
		return out
	}
	checkHelp(t, "no search", lv.KeyHelp(), want(false, false, false))

	search(lv, "line")
	checkHelp(t, "search applied", lv.KeyHelp(), want(true, false, false))

	press(lv, "w")
	checkHelp(t, "wrapping", lv.KeyHelp(), want(true, true, false))

	lv.Back()
	lv.ended = true
	checkHelp(t, "ended, no search, wrapping", lv.KeyHelp(), want(false, true, true))

	// The package keymaps were not touched by the disabled copies.
	for _, b := range []interface{ Enabled() bool }{keys.Logs.Next, keys.Logs.Prev, keys.Logs.MatchesOnly, keys.Pager.Left, keys.Pager.Right} {
		if !b.Enabled() {
			t.Error("a package-level binding was disabled")
		}
	}
}

// logsEngine returns an engine with a running container web whose log holds
// a short line recorded at logDay and a 200-cell one.
func logsEngine(t *testing.T) (*dockerfake.Service, string) {
	t.Helper()
	f := dockerfake.New()
	id := f.AddContainer(ctr(cid(0), "web", "nginx", container.StateRunning, "Up"))
	f.WriteLogAt(id, false, logDay, "GET /health 200\n")
	f.WriteLogAt(id, false, logDay.Add(time.Second), digits(200)+"\n")
	return f, id
}

// Spec "Log wrapping and timestamps remembered": after w and t the file has
// the logs group, and a fresh start opens logs wrapped with timestamps.
func TestLogsWrapAndTimestampsRemembered(t *testing.T) {
	path := stateFile(t)
	f, _ := logsEngine(t)
	e, saver := startSaved(t, f, 100, 14, path)
	e.openLogs()
	e.until("backlog", func() bool { return strings.Contains(e.screen(), "GET /health 200") })
	if strings.Contains(e.screen(), "2026-11-28") {
		t.Fatalf("timestamps shown before t:\n%s", e.screen())
	}
	e.press("w")
	e.waitSaved(path, settings.Settings{Sort: settings.SortName, LogsWrap: true})
	e.press("t")
	e.waitSaved(path, settings.Settings{Sort: settings.SortName, LogsWrap: true, LogsTimestamps: true})
	e.quitSaved(saver)

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Logs map[string]any `json:"logs"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatal(err)
	}
	if want := map[string]any{"wrap": true, "timestamps": true}; !maps.Equal(file.Logs, want) {
		t.Errorf("logs group = %v, want %v\n%s", file.Logs, want, data)
	}

	e2, _ := startSaved(t, f, 100, 14, path)
	e2.openLogs()
	e2.until("timestamps and wrapping", func() bool {
		s := e2.screen()
		return strings.Contains(s, "2026-11-28T10:15:02.123Z GET /health 200") &&
			strings.Contains(s, digits(200)[75:150])
	})
	// A third press of each turns both off and saves that.
	e2.press("w", "t")
	e2.waitSaved(path, settings.Defaults())
}

// Spec "Timestamp column" end to end: the engine's time reaches the column,
// and toggling it does not read the stream again.
func TestLogsTimestampsFromEngine(t *testing.T) {
	f, id := logsEngine(t)
	e := newEnv(t, f, 100, 12)
	lv := e.openLogs()
	e.until("backlog", func() bool { return strings.Contains(e.screen(), "GET /health 200") })
	e.press("t")
	e.until("column", func() bool { return strings.Contains(e.screen(), "2026-11-28T10:15:02.123Z GET /health 200") })
	e.press("t")
	e.until("column gone", func() bool { return !strings.Contains(e.screen(), "2026-11-28") })
	if lv.lines.Len() != 2 {
		t.Errorf("%d lines kept, want the same 2", lv.lines.Len())
	}
	// A line written now still arrives, with a time of its own.
	f.WriteLog(id, false, "fresh\n")
	e.until("fresh line", func() bool { return e.lastContentLine() == "fresh" })
	e.press("t")
	e.until("fresh line stamped", func() bool {
		return strings.Contains(e.lastContentLine(), " fresh") && strings.HasPrefix(e.lastContentLine(), "20")
	})
}

// Spec "Logs view" menu scenarios: with a search, the menu lists the
// search keys between search and the toggles.
func TestMenuLogsWithSearch(t *testing.T) {
	e, _, _ := logEnv(t, 5, nil)
	e.resize(100, 24)
	e.openLogs()
	e.until("backlog", func() bool { return e.lastContentLine() == "line 4" })
	e.press("/")
	e.typeText("line")
	e.press("enter")
	e.until("search applied", func() bool { return slices.Contains(e.pills(), "/line 5/5") })
	e.openMenu()
	e.wantEntries("search applied", "follow", "search", "next match", "previous match", "matches only", "wrap", "timestamps")
}

// Spec "Logs keys that do not apply" and the footer: with no search the
// footer offers neither n, N nor f, and while wrapping neither sideways key.
func TestLogsFooterHidesKeysThatDoNotApply(t *testing.T) {
	for _, width := range []int{80, 200} {
		e, _, _ := logEnv(t, 5, nil)
		e.resize(width, 12)
		e.openLogs()
		e.until("backlog", func() bool { return e.lastContentLine() == "line 4" })
		hidden := []string{"next match", "previous match", "matches only"}
		for _, h := range hidden {
			if strings.Contains(e.footer(), h) {
				t.Errorf("width %d: footer lists %q with no search: %q", width, h, e.footer())
			}
		}
		if width == 200 {
			for _, want := range []string{"follow", "search", "wrap", "timestamps", "scroll left", "scroll right"} {
				if !strings.Contains(e.footer(), want) {
					t.Errorf("width %d: footer lacks %q: %q", width, want, e.footer())
				}
			}
			e.press("w")
			for _, h := range []string{"scroll left", "scroll right"} {
				if strings.Contains(e.footer(), h) {
					t.Errorf("width %d: footer lists %q while wrapping: %q", width, h, e.footer())
				}
			}
			// With a search the search keys appear.
			e.press("/")
			e.typeText("line")
			e.press("enter")
			for _, want := range []string{"next match", "previous match", "matches only"} {
				if !strings.Contains(e.footer(), want) {
					t.Errorf("width %d: footer lacks %q with a search: %q", width, want, e.footer())
				}
			}
		}
	}
}

// Spec "Logs sections" and "Logs keys that do not apply" in the overlay: the
// keys are listed, the ones that do not apply too (dimmed).
func TestLogsHelpOverlay(t *testing.T) {
	e, _, _ := logEnv(t, 5, nil)
	e.resize(100, 40)
	e.openLogs()
	e.until("backlog", func() bool { return e.lastContentLine() == "line 4" })
	e.press("w", "?")
	s := e.screen()
	for _, want := range [][2]string{{"n", "next match"}, {"N", "previous match"}, {"f", "matches only"}, {"w", "wrap"}, {"t", "timestamps"}, {"←", "scroll left"}, {"→", "scroll right"}, {"/", "search"}, {"G", "follow"}} {
		if !hasHelpEntry(s, want[0], want[1]) {
			t.Errorf("help lacks %q %q:\n%s", want[0], want[1], s)
		}
	}
}

// Lines that arrive while paused and are then dropped are not counted: only
// lines still shown are.
func TestLogsPausedCounterIgnoresDroppedLines(t *testing.T) {
	t.Parallel()
	lv := newLogsView(nil, "id", "web", logsConfig{maxLines: 30}, nil)
	t.Cleanup(lv.Close)
	lv.SetSize(80, 10)
	lv.append(raws(numbered(30)...))
	press(lv, "g")
	lv.append(raws(numbered(40)...))
	if got := lv.Indicators()[0]; got != "paused · 30 new" {
		t.Errorf("state %q, want paused · 30 new", got)
	}
}

// Toggling wrap or the column with the window inside a wrapped line keeps that
// line on top and starts it at its first row.
func TestLogsToggleFromMidLine(t *testing.T) {
	t.Parallel()
	lv := prefsView(t, 20, 4, &Prefs{LogsWrap: true})
	lines := make([]string, 6)
	for i := range lines {
		lines[i] = fmt.Sprintf("%d%s", i, digits(59)) // three rows
	}
	lv.append(raws(lines...))
	press(lv, "g", "j")
	if lv.pager.Top() != 0 || lv.pager.TopRow() != 1 {
		t.Fatalf("setup: line %d row %d", lv.pager.Top(), lv.pager.TopRow())
	}
	press(lv, "w")
	if lv.pager.Top() != 0 || lv.pager.TopRow() != 0 || lv.follow {
		t.Errorf("after w: line %d row %d following %v; want line 0 row 0, paused", lv.pager.Top(), lv.pager.TopRow(), lv.follow)
	}
	press(lv, "w", "j")
	press(lv, "t")
	if lv.pager.Top() != 0 || lv.follow {
		t.Errorf("after t: line %d following %v; want line 0, paused", lv.pager.Top(), lv.follow)
	}
}

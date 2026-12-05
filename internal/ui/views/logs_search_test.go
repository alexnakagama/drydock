package views

import (
	"bytes"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/colorprofile"

	"github.com/alexnakagama/drydock/internal/ui/components"
	"github.com/alexnakagama/drydock/internal/ui/uitest"
)

// searchView returns a logs view 80x20 holding n lines "line i" (no stream),
// with "error" added to the lines whose numbers are in hits.
func searchView(t *testing.T, n int, hits ...int) *logsView {
	t.Helper()
	lv := newLogsView(nil, "id", "web", logsConfig{}, nil)
	t.Cleanup(lv.Close)
	lv.SetSize(80, 20)
	lines := make([]string, n)
	for i := range lines {
		lines[i] = fmt.Sprintf("line %d", i+1)
		if slices.Contains(hits, i+1) {
			lines[i] += " error"
		}
	}
	lv.append(raws(lines...))
	return lv
}

// search types text into the search input, as the user does, and applies it.
func search(lv *logsView, text string) {
	lv.handleKey(uitest.KeyPress("/"))
	for _, r := range text {
		lv.Update(uitest.KeyPress(string(r)))
	}
	lv.Update(uitest.KeyPress("enter"))
}

// curLine returns the 1-based line number of the current match, or 0.
func curLine(lv *logsView) int {
	if !lv.hasCur {
		return 0
	}
	return int(lv.cur-lv.lines.First()) + 1
}

// pill returns the search pill of the header.
func pill(lv *logsView) string {
	for _, p := range lv.Indicators() {
		if strings.HasPrefix(p, "/") {
			return p
		}
	}
	return ""
}

func TestLogsSearchShowsEveryLine(t *testing.T) {
	t.Parallel()
	lv := searchView(t, 500, 120, 300, 495)
	search(lv, "error")
	if lv.shownLen() != 500 {
		t.Fatalf("shown %d lines, want all 500", lv.shownLen())
	}
	// The matching lines are highlighted, the others are not.
	for i, wantKind := range map[int]components.SpanKind{119: components.KindMatch, 299: components.KindMatch, 494: components.KindMatchCurrent} {
		_, spans := lv.shownStyled(i)
		if len(spans) != 1 || spans[0].Kind != wantKind {
			t.Errorf("line %d spans = %+v, want one of kind %v", i+1, spans, wantKind)
		}
	}
	if _, spans := lv.shownStyled(0); len(spans) != 0 {
		t.Errorf("line 1 has spans %+v, want none", spans)
	}
}

func TestLogsSearchWithoutLinesWaits(t *testing.T) {
	t.Parallel()
	lv := newLogsView(nil, "id", "web", logsConfig{}, nil)
	t.Cleanup(lv.Close)
	lv.SetSize(80, 5)
	search(lv, "error")
	if got := lv.View(); !strings.Contains(got, "Waiting for log output…") {
		t.Errorf("full-mode search with no lines shows %q, want the waiting message", got)
	}
	lv.handleKey(uitest.KeyPress("f"))
	if got := lv.View(); !strings.Contains(got, `No lines match "error".`) {
		t.Errorf("matches-only search with no lines shows %q, want the no-match message", got)
	}
}

func TestLogsErasingSearchEndsMatchesOnly(t *testing.T) {
	t.Parallel()
	lv := searchView(t, 50, 10, 20)
	search(lv, "error")
	lv.handleKey(uitest.KeyPress("f"))
	if !lv.matchesOnly || lv.shownLen() != 2 {
		t.Fatalf("matchesOnly %v, shown %d; want on with 2 lines", lv.matchesOnly, lv.shownLen())
	}
	lv.handleKey(uitest.KeyPress("/"))
	for range "error" {
		lv.Update(uitest.KeyPress("backspace"))
	}
	if lv.matchesOnly || lv.shownLen() != 50 {
		t.Errorf("erased: matchesOnly %v, shown %d; want off with all 50 lines", lv.matchesOnly, lv.shownLen())
	}
	lv.Update(uitest.KeyPress("enter"))
	search(lv, "error")
	if lv.matchesOnly {
		t.Error("a later search starts in matches-only mode")
	}
}

func TestLogsEscEndsMatchesOnly(t *testing.T) {
	t.Parallel()
	lv := searchView(t, 50, 10, 20)
	search(lv, "error")
	lv.handleKey(uitest.KeyPress("f"))
	if !lv.Back() {
		t.Fatal("Back did not clear the search")
	}
	if lv.matchesOnly || lv.shownLen() != 50 || slices.Contains(lv.Indicators(), "matches only") {
		t.Errorf("after clearing: matchesOnly %v, shown %d, pills %q", lv.matchesOnly, lv.shownLen(), lv.Indicators())
	}
	search(lv, "error")
	if lv.matchesOnly {
		t.Error("a later search starts in matches-only mode")
	}
}

// Spec "Log search matches".
func TestLogsCurrentMatchOnSearch(t *testing.T) {
	t.Parallel()
	t.Run("search while following", func(t *testing.T) {
		lv := searchView(t, 500, 120, 300, 495)
		search(lv, "error")
		if got := curLine(lv); got != 495 {
			t.Errorf("current match is line %d, want 495", got)
		}
		if first, last, _, _ := lv.ScrollPosition(); first != 481 || last != 500 || !lv.follow {
			t.Errorf("window %d-%d, follow %v; want 481-500 following", first, last, lv.follow)
		}
	})
	t.Run("newest match above the window", func(t *testing.T) {
		lv := searchView(t, 500, 120, 300)
		search(lv, "error")
		if got := curLine(lv); got != 300 {
			t.Errorf("current match is line %d, want 300", got)
		}
		if first, last, _, _ := lv.ScrollPosition(); first > 300 || last < 300 || lv.follow {
			t.Errorf("window %d-%d, follow %v; want line 300 shown and paused", first, last, lv.follow)
		}
		if !slices.Contains(lv.Indicators(), "paused") {
			t.Errorf("indicators %q, want paused", lv.Indicators())
		}
	})
	t.Run("search while scrolled up", func(t *testing.T) {
		lv := searchView(t, 500, 50, 300)
		lv.handleKey(uitest.KeyPress("g"))
		search(lv, "error")
		// The input was opened with lines 1-20 shown: the newest match at
		// or above line 20 is none, so the oldest is current.
		if got := curLine(lv); got != 50 {
			t.Errorf("current match is line %d, want 50", got)
		}
		if first, last, _, _ := lv.ScrollPosition(); first > 50 || last < 50 || lv.follow {
			t.Errorf("window %d-%d, follow %v; want line 50 shown and paused", first, last, lv.follow)
		}
	})
	t.Run("anchor is the last shown line", func(t *testing.T) {
		lv := searchView(t, 500, 50, 300)
		lv.Seek(0.5) // a window around line 250
		_, last, _, _ := lv.ScrollPosition()
		search(lv, "error")
		if got := curLine(lv); got != 50 || last < 50 || last > 300 {
			t.Errorf("current match is line %d (window ended at %d), want 50, the newest at or above the window", got, last)
		}
	})
	t.Run("kept as lines arrive", func(t *testing.T) {
		lv := searchView(t, 500, 120, 300)
		search(lv, "error")
		lv.append(raws("more error", "more", "error again"))
		if got := curLine(lv); got != 300 {
			t.Errorf("current match is line %d, want 300 to stay", got)
		}
		if got := pill(lv); got != "/error 2/4" {
			t.Errorf("pill %q, want /error 2/4", got)
		}
	})
	t.Run("first match arrives", func(t *testing.T) {
		lv := searchView(t, 500)
		search(lv, "error")
		if got := pill(lv); got != "/error no match" {
			t.Fatalf("pill %q, want /error no match", got)
		}
		top := lv.pager.Top()
		lv.append(raws("an error"))
		if got := curLine(lv); got != 501 {
			t.Errorf("current match is line %d, want 501", got)
		}
		if got := pill(lv); got != "/error 1/1" {
			t.Errorf("pill %q, want /error 1/1", got)
		}
		if !lv.follow || lv.pager.Top() != top+1 {
			t.Errorf("follow %v, top %d (was %d): the view only follows the new line", lv.follow, lv.pager.Top(), top)
		}
	})
	t.Run("first match arrives while paused", func(t *testing.T) {
		lv := searchView(t, 500)
		search(lv, "error")
		lv.handleKey(uitest.KeyPress("g"))
		lv.append(raws("an error"))
		if got := curLine(lv); got != 501 || lv.pager.Top() != 0 || lv.follow {
			t.Errorf("current %d, top %d, follow %v; want 501, no scroll, paused", got, lv.pager.Top(), lv.follow)
		}
	})
	t.Run("current match dropped", func(t *testing.T) {
		lv := newLogsView(nil, "id", "web", logsConfig{maxLines: 10}, nil)
		t.Cleanup(lv.Close)
		lv.SetSize(80, 5)
		lv.append(raws("error a", "b", "error c", "d", "e", "f", "g", "h", "i", "j"))
		lv.anchor = 0
		lv.setSearch("error")
		if got := curLine(lv); got != 1 {
			t.Fatalf("current match is line %d, want 1", got)
		}
		lv.append(raws("k")) // drops "error a"
		if !lv.hasCur || lv.cur != 2 {
			t.Errorf("cur %d (has %v), want the remaining match, seq 2", lv.cur, lv.hasCur)
		}
		lv.append(raws("l", "m")) // drops "b" and "error c"
		if lv.hasCur || len(lv.matches) != 0 || pill(lv) != "/error no match" {
			t.Errorf("hasCur %v, matches %v, pill %q; want no match", lv.hasCur, lv.matches, pill(lv))
		}
	})
}

func TestLogsReopenKeepsSearch(t *testing.T) {
	t.Parallel()
	e, f, id := logEnv(t, 3, nil)
	lv := e.openLogs()
	e.until("backlog", func() bool { return lv.lines.Len() == 3 })
	e.press("/")
	e.typeText("again")
	e.press("enter")
	if lv.hasCur || lv.search != "again" {
		t.Fatalf("setup: search %q, hasCur %v", lv.search, lv.hasCur)
	}
	if err := f.ContainerStop(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	e.until("stream ended", func() bool { return lv.ended })
	if err := f.ContainerStart(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	f.WriteLog(id, false, "again and again\n")
	e.press("r")
	e.until("reopened", func() bool { return !lv.ended && lv.lines.Len() == 4 })
	if lv.search != "again" || !lv.hasCur || len(lv.matches) != 1 || lv.cur != lv.matches[0] {
		t.Errorf("search %q, hasCur %v, matches %v, cur %d; want the kept search with the new stream's match current",
			lv.search, lv.hasCur, lv.matches, lv.cur)
	}
	if got := pill(lv); got != "/again 1/1" {
		t.Errorf("pill %q, want /again 1/1", got)
	}
}

// Spec "Moving between log search matches".
func TestLogsMoveBetweenMatches(t *testing.T) {
	t.Parallel()
	setup := func(t *testing.T) *logsView {
		lv := searchView(t, 500, 50, 120, 300)
		lv.handleKey(uitest.KeyPress("g"))
		search(lv, "error")
		if got := curLine(lv); got != 50 {
			t.Fatalf("setup: current match is line %d, want 50", got)
		}
		return lv
	}
	shown := func(lv *logsView, line int) bool {
		first, last, _, _ := lv.ScrollPosition()
		return first <= line && line <= last
	}
	t.Run("next and previous", func(t *testing.T) {
		lv := setup(t)
		if cmd := lv.handleKey(uitest.KeyPress("n")); cmd != nil {
			t.Error("n without wrapping returned a status command")
		}
		if got := curLine(lv); got != 120 || !shown(lv, 120) || pill(lv) != "/error 2/3" {
			t.Errorf("after n: current %d, shown %v, pill %q", got, shown(lv, 120), pill(lv))
		}
		lv.handleKey(uitest.KeyPress("N"))
		if got := curLine(lv); got != 50 || !shown(lv, 50) || pill(lv) != "/error 1/3" {
			t.Errorf("after N: current %d, shown %v, pill %q", got, shown(lv, 50), pill(lv))
		}
	})
	t.Run("wrap to the oldest", func(t *testing.T) {
		lv := setup(t)
		lv.handleKey(uitest.KeyPress("n"))
		lv.handleKey(uitest.KeyPress("n"))
		if got := curLine(lv); got != 300 {
			t.Fatalf("current match is line %d, want 300", got)
		}
		cmd := lv.handleKey(uitest.KeyPress("n"))
		if got := curLine(lv); got != 50 || !shown(lv, 50) {
			t.Errorf("after wrapping: current %d, shown %v; want 50 shown", got, shown(lv, 50))
		}
		if cmd == nil {
			t.Error("wrapping returned no status command")
		}
	})
	t.Run("wrap to the newest", func(t *testing.T) {
		lv := setup(t)
		cmd := lv.handleKey(uitest.KeyPress("N"))
		if got := curLine(lv); got != 300 || !shown(lv, 300) || cmd == nil {
			t.Errorf("after wrapping back: current %d, shown %v, cmd %v; want 300 shown and a status", got, shown(lv, 300), cmd != nil)
		}
	})
	t.Run("moving pauses following", func(t *testing.T) {
		lv := searchView(t, 500, 120, 495)
		search(lv, "error")
		if curLine(lv) != 495 || !lv.follow {
			t.Fatalf("setup: current %d, follow %v", curLine(lv), lv.follow)
		}
		lv.handleKey(uitest.KeyPress("N"))
		if got := curLine(lv); got != 120 || !shown(lv, 120) || shown(lv, 500) || lv.follow {
			t.Errorf("after N: current %d, 120 shown %v, newest shown %v, follow %v", got, shown(lv, 120), shown(lv, 500), lv.follow)
		}
		if !slices.Contains(lv.Indicators(), "paused") {
			t.Errorf("indicators %q, want paused", lv.Indicators())
		}
		// Moving back to a match on the last screen resumes following.
		lv.handleKey(uitest.KeyPress("n"))
		if !lv.follow {
			t.Error("n to a match with the newest line shown did not resume following")
		}
	})
	t.Run("no search", func(t *testing.T) {
		lv := searchView(t, 100, 5)
		lv.handleKey(uitest.KeyPress("g"))
		for _, k := range []string{"n", "N", "f"} {
			if cmd := lv.handleKey(uitest.KeyPress(k)); cmd != nil || lv.matchesOnly || lv.pager.Top() != 0 || lv.hasCur {
				t.Errorf("%s without a search changed the view (cmd %v)", k, cmd != nil)
			}
		}
	})
	t.Run("no match", func(t *testing.T) {
		lv := searchView(t, 100)
		search(lv, "nothing")
		for _, k := range []string{"n", "N"} {
			if cmd := lv.handleKey(uitest.KeyPress(k)); cmd != nil {
				t.Errorf("%s with no match returned a status command", k)
			}
		}
	})
}

// Spec "Log matches-only mode".
func TestLogsMatchesOnlyMode(t *testing.T) {
	t.Parallel()
	lv := searchView(t, 500, 50, 120, 130, 200, 300, 400, 480)
	lv.handleKey(uitest.KeyPress("g"))
	search(lv, "error")
	lv.handleKey(uitest.KeyPress("n")) // current: line 120
	lv.handleKey(uitest.KeyPress("n")) // current: line 130
	if got := curLine(lv); got != 130 {
		t.Fatalf("setup: current match is line %d, want 130", got)
	}

	lv.handleKey(uitest.KeyPress("f"))
	if lv.shownLen() != 7 || !slices.Contains(lv.Indicators(), "matches only") {
		t.Errorf("shown %d lines, indicators %q; want 7 and the pill", lv.shownLen(), lv.Indicators())
	}
	if curLine(lv) != 130 || lv.shown(lv.curPos()) != "line 130 error" {
		t.Errorf("current match changed to line %d", curLine(lv))
	}
	if first, last, total, _ := lv.ScrollPosition(); first != 1 || last != 7 || total != 7 {
		t.Errorf("position %d-%d/%d, want 1-7/7", first, last, total)
	}
	// n and N work as in the full view.
	lv.handleKey(uitest.KeyPress("n"))
	if got := curLine(lv); got != 200 {
		t.Errorf("n in matches-only mode: current %d, want 200", got)
	}

	lv.handleKey(uitest.KeyPress("f"))
	if lv.shownLen() != 500 || curLine(lv) != 200 || slices.Contains(lv.Indicators(), "matches only") {
		t.Errorf("shown %d, current %d, indicators %q; want 500 lines, line 200 current, no pill",
			lv.shownLen(), curLine(lv), lv.Indicators())
	}
	if first, last, _, _ := lv.ScrollPosition(); first > 200 || last < 200 {
		t.Errorf("window %d-%d does not show the current match, line 200", first, last)
	}
}

func TestLogsMatchesOnlyWhileFollowing(t *testing.T) {
	t.Parallel()
	lv := searchView(t, 500, 495)
	search(lv, "error")
	lv.handleKey(uitest.KeyPress("f"))
	if !lv.follow || lv.shownLen() != 1 {
		t.Errorf("follow %v, shown %d; want following one match", lv.follow, lv.shownLen())
	}
	lv.append(raws("another error"))
	if lv.shownLen() != 2 || !lv.follow || curLine(lv) != 495 {
		t.Errorf("shown %d, follow %v, current %d; want 2 lines, following, line 495 current", lv.shownLen(), lv.follow, curLine(lv))
	}
}

// Spec "Log search position in the header".
func TestLogsSearchPill(t *testing.T) {
	t.Parallel()
	hits := make([]int, 0, 17)
	for i := range 17 {
		hits = append(hits, 10+i*20)
	}
	lv := searchView(t, 400, hits...)
	lv.handleKey(uitest.KeyPress("g"))
	search(lv, "error")
	lv.handleKey(uitest.KeyPress("n"))
	lv.handleKey(uitest.KeyPress("n"))
	if got := pill(lv); got != "/error 3/17" {
		t.Errorf("pill %q, want /error 3/17", got)
	}
	lv.Back()
	search(lv, "timeout")
	if got := pill(lv); got != "/timeout no match" {
		t.Errorf("pill %q, want /timeout no match", got)
	}
	if lv.shownLen() != 400 {
		t.Errorf("shown %d lines with no match, want all 400", lv.shownLen())
	}
}

// Spec "Highlighted log search matches": the current match's line is drawn
// in reverse video as well as underlined, with or without color.
func TestLogsCurrentMatchStyleWithoutColor(t *testing.T) {
	lv := searchView(t, 10, 3, 6)
	search(lv, "error")
	if curLine(lv) != 6 {
		t.Fatalf("current match is line %d, want 6", curLine(lv))
	}
	out := lv.View()

	var buf bytes.Buffer
	prof := colorprofile.Env([]string{"NO_COLOR=1", "TERM=xterm-256color"})
	if prof > colorprofile.Ascii {
		t.Fatalf("NO_COLOR gives profile %v, want Ascii or less", prof)
	}
	if _, err := (&colorprofile.Writer{Forward: &buf, Profile: prof}).Write([]byte(out)); err != nil {
		t.Fatal(err)
	}
	has := func(line string, attr string) bool {
		for _, m := range sgrRE.FindAllStringSubmatch(line, -1) {
			if slices.Contains(strings.Split(m[1], ";"), attr) {
				return true
			}
		}
		return false
	}
	for _, line := range strings.Split(buf.String(), "\n") {
		text := strings.TrimSpace(sgrRE.ReplaceAllString(line, ""))
		switch {
		case strings.HasPrefix(text, "line 6"):
			if !has(line, "7") || !has(line, "4") {
				t.Errorf("current match line %q is not reverse and underlined", line)
			}
		case strings.HasPrefix(text, "line 3"):
			if has(line, "7") || !has(line, "4") {
				t.Errorf("other match line %q must be underlined only", line)
			}
		case strings.HasPrefix(text, "line "):
			if has(line, "7") || has(line, "4") {
				t.Errorf("line %q without a match is styled", line)
			}
		}
	}
}

var sgrRE = regexp.MustCompile("\x1b\\[([0-9;]*)m")

func TestLogLineSpansCurrentKind(t *testing.T) {
	t.Parallel()
	l := newLogLine("ERR: retry after err")
	for _, current := range []bool{false, true} {
		kind := components.KindMatch
		if current {
			kind = components.KindMatchCurrent
		}
		spans := logLineSpans(l, "err", current)
		matches := 0
		for _, sp := range spans {
			switch sp.Kind {
			case kind:
				matches++
			case components.KindMatch, components.KindMatchCurrent:
				t.Errorf("current=%v: span %+v has the other match kind", current, sp)
			}
		}
		if matches != 2 {
			t.Errorf("current=%v: %d spans of kind %v, want 2 (%+v)", current, matches, kind, spans)
		}
	}
}

// Leaving matches-only mode by clearing the search keeps the reader's place.
func TestLogsClearingMatchesOnlyKeepsPlace(t *testing.T) {
	t.Parallel()
	lv := searchView(t, 500, 50, 100, 150, 200, 250, 300, 350, 400)
	lv.SetSize(80, 4)
	lv.handleKey(uitest.KeyPress("g"))
	search(lv, "error")
	lv.handleKey(uitest.KeyPress("f"))
	for range 5 {
		lv.handleKey(uitest.KeyPress("n")) // scrolls the 4-line window down the 8 matches
	}
	if lv.follow || lv.pager.Top() == 0 {
		t.Fatalf("setup: follow %v, top %d; want paused mid-way", lv.follow, lv.pager.Top())
	}
	top := lv.shownSeq(lv.pager.Top())
	if !lv.Back() {
		t.Fatal("Back did not clear")
	}
	if got := lv.shownSeq(lv.pager.Top()); got != top {
		t.Errorf("top line seq %d after clearing, want %d kept", got, top)
	}
}

// With no current match, a narrowing change that lands at the bottom follows.
func TestLogsNoMatchNarrowingResumesFollow(t *testing.T) {
	t.Parallel()
	lv := searchView(t, 500)
	lv.handleKey(uitest.KeyPress("g"))
	search(lv, "nothing")
	lv.handleKey(uitest.KeyPress("f"))
	if !lv.follow {
		t.Error("follow is off with an empty window at the bottom")
	}
}

func TestLogsBlankSearchShowsNoPill(t *testing.T) {
	t.Parallel()
	lv := searchView(t, 10)
	lv.handleKey(uitest.KeyPress("/"))
	lv.Update(uitest.KeyPress("space"))
	if got := pill(lv); got != "" {
		t.Errorf("pill %q for a blank search, want none", got)
	}
}

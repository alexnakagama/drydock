package views

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/moby/moby/api/types/container"

	"github.com/alexnakagama/drydock/internal/docker"
	"github.com/alexnakagama/drydock/internal/docker/dockerfake"
	"github.com/alexnakagama/drydock/internal/ui/components"
	"github.com/alexnakagama/drydock/internal/ui/uitest"
)

func TestLineRing(t *testing.T) {
	t.Parallel()
	r := newLineRing(10)
	for i := range 25 {
		if seq := r.Push(newLogLine(fmt.Sprint(i))); seq != uint64(i) {
			t.Fatalf("Push %d returned seq %d", i, seq)
		}
	}
	if r.Len() != 10 || r.First() != 15 {
		t.Fatalf("Len = %d, First = %d; want 10, 15", r.Len(), r.First())
	}
	for i := range 10 {
		if got, want := r.At(i).text, fmt.Sprint(15+i); got != want {
			t.Errorf("At(%d) = %q, want %q", i, got, want)
		}
	}
	if got := r.BySeq(20).text; got != "20" {
		t.Errorf("BySeq(20) = %q", got)
	}
}

// raws wraps texts as lines without a time.
func raws(texts ...string) []rawLine {
	out := make([]rawLine, len(texts))
	for i, t := range texts {
		out[i] = rawLine{text: t}
	}
	return out
}

// texts returns the text of each line.
func texts(lines []rawLine) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = l.text
	}
	return out
}

func TestLineWriter(t *testing.T) {
	t.Parallel()
	var got []string
	w := &lineWriter{max: 8, emit: func(l rawLine) bool { got = append(got, l.text); return true }}
	for _, chunk := range []string{"hel", "lo\nwor", "ld\r\n", "0123456789abcdefXY\n", "\x1b[31mr\n", "ééééé\n", "12345678", "9\n", "tail"} {
		if _, err := w.Write([]byte(chunk)); err != nil {
			t.Fatal(err)
		}
	}
	w.Flush()
	// "é" is two bytes: a chunk never splits it.
	want := []string{"hello", "world", "01234567", "89abcdef", "XY", "r", "éééé", "é", "12345678", "9", "tail"}
	if !slices.Equal(got, want) {
		t.Errorf("lines = %q, want %q", got, want)
	}

	// A consumer that goes away stops the writer.
	w = &lineWriter{max: 8, emit: func(rawLine) bool { return false }}
	if _, err := w.Write([]byte("a\nb\n")); !errors.Is(err, errStopped) {
		t.Errorf("Write after stop = %v", err)
	}
}

// writeAll feeds chunks to a lineWriter and returns what it emitted.
func writeAll(t *testing.T, max int, chunks ...string) []rawLine {
	t.Helper()
	var got []rawLine
	w := &lineWriter{max: max, emit: func(l rawLine) bool { got = append(got, l); return true }}
	for _, c := range chunks {
		if _, err := w.Write([]byte(c)); err != nil {
			t.Fatal(err)
		}
	}
	w.Flush()
	return got
}

// bytewise splits s into one-byte chunks.
func bytewise(s string) []string {
	out := make([]string, len(s))
	for i := range s {
		out[i] = s[i : i+1]
	}
	return out
}

// The logs view asks the engine for timestamps and keeps the times apart
// from the text, for TTY and non-TTY containers.
func TestLogsViewReadsEngineTimestamps(t *testing.T) {
	for _, tty := range []bool{false, true} {
		t.Run(fmt.Sprintf("tty=%v", tty), func(t *testing.T) {
			f := dockerfake.New()
			id := f.AddContainer(ctr(cid(0), "web", "nginx", container.StateRunning, "Up"))
			f.SetTTY(id, tty)
			at := time.Date(2026, 11, 28, 10, 15, 2, 123456789, time.UTC)
			f.WriteLogAt(id, false, at, "first\n")
			f.WriteLogAt(id, true, at.Add(time.Second), "\x1b[31msecond\x1b[0m\n")
			e := newEnv(t, f, 80, 12)
			lv := e.openLogs()
			e.until("backlog", func() bool { return lv.lines.Len() == 2 })

			for i, want := range []rawLine{{"first", at.UnixNano()}, {"second", at.Add(time.Second).UnixNano()}} {
				if l := lv.lines.At(i); l.text != want.text || l.time != want.time {
					t.Errorf("line %d = %q at %d, want %q at %d", i, l.text, l.time, want.text, want.time)
				}
			}
			if got := e.lastContentLine(); got != "second" {
				t.Errorf("shown last line %q: the timestamp must stay out of the text", got)
			}
		})
	}
}

// A continuation chunk is never parsed, even when it looks like a prefix.
func TestLineWriterContinuationNotParsed(t *testing.T) {
	t.Parallel()
	const stamp = "2026-11-28T10:15:02.123456789Z "
	got := writeAll(t, 40, stamp+strings.Repeat("a", 40)+stamp+"tail\n")
	want := []rawLine{{strings.Repeat("a", 40), time.Date(2026, 11, 28, 10, 15, 2, 123456789, time.UTC).UnixNano()}, {stamp + "tail", 0}}
	if !slices.Equal(got, want) {
		t.Errorf("lines = %+v, want %+v", got, want)
	}
}

func TestLineWriterTimestamps(t *testing.T) {
	t.Parallel()
	const stamp = "2026-11-28T10:15:02.123456789Z "
	at := time.Date(2026, 11, 28, 10, 15, 2, 123456789, time.UTC).UnixNano()
	long := strings.Repeat("x", 40<<10)

	tests := []struct {
		name string
		in   string
		max  int
		want []rawLine
	}{
		{"parsed", stamp + "hello\n", 1024, []rawLine{{"hello", at}}},
		{"several lines", stamp + "a\n" + stamp + "b\r\n", 1024, []rawLine{{"a", at}, {"b", at}}},
		{"empty message", stamp + "\n", 1024, []rawLine{{"", at}}},
		{"no final newline", stamp + "tail", 1024, []rawLine{{"tail", at}}},
		{"application timestamp without the engine's", "2026-11-28T10:15:02Z ERROR disk full\n", 1024,
			[]rawLine{{"2026-11-28T10:15:02Z ERROR disk full", 0}}},
		{"eight fractional digits", "2026-11-28T10:15:02.12345678Z hello\n", 1024,
			[]rawLine{{"2026-11-28T10:15:02.12345678Z hello", 0}}},
		{"offset instead of Z", "2026-11-28T10:15:02.123456789+01:00 hello\n", 1024,
			[]rawLine{{"2026-11-28T10:15:02.123456789+01:00 hello", 0}}},
		{"no space after the time", "2026-11-28T10:15:02.123456789Zhello\n", 1024,
			[]rawLine{{"2026-11-28T10:15:02.123456789Zhello", 0}}},
		{"impossible date", "2026-13-45T10:15:02.123456789Z hello\n", 1024,
			[]rawLine{{"2026-13-45T10:15:02.123456789Z hello", 0}}},
		{"unterminated prefix only", stamp, 1024, []rawLine{{"", at}}},
		{"zero time is blank", "0001-01-01T00:00:00.000000000Z hello\n", 1024, []rawLine{{"hello", 0}}},
		{"year out of range stays text", "2300-01-01T00:00:00.000000000Z hello\n", 1024,
			[]rawLine{{"2300-01-01T00:00:00.000000000Z hello", 0}}},
		{"tty line ending in CRLF", stamp + "hello\r\n", 1024, []rawLine{{"hello", at}}},
		{"shorter than the prefix", "short\nab", 1024, []rawLine{{"short", 0}, {"ab", 0}}},
		{"prefix only, cut short", stamp[:20] + "\n", 1024, []rawLine{{stamp[:20], 0}}},
		{"mid-line timestamp stays text", stamp + "head " + stamp + "tail\n", 1024,
			[]rawLine{{"head " + stamp + "tail", at}}},
		{"ansi after the prefix is cleaned", stamp + "\x1b[31mred\x1b[0m\n", 1024, []rawLine{{"red", at}}},
		{"long line: continuations have no time", stamp + long + "\n", 16 << 10, nil}, // checked below
		{"split lines keep the first chunk's time", stamp + "0123456789abcdefXY\n", 8,
			[]rawLine{{"01234567", at}, {"89abcdef", 0}, {"XY", 0}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := writeAll(t, tt.max, tt.in)
			// The same stream, one byte per write, gives the same lines.
			if bw := writeAll(t, tt.max, bytewise(tt.in)...); !slices.Equal(got, bw) {
				t.Errorf("byte by byte = %+v, in one write = %+v", bw, got)
			}
			if tt.want == nil {
				if len(got) != 3 || got[0].time != at || got[1].time != 0 || got[2].time != 0 {
					t.Fatalf("long line: %d chunks with times %v, want 3 with only the first stamped", len(got),
						[]int64{got[0].time, got[1].time})
				}
				var b strings.Builder
				for _, l := range got {
					b.WriteString(l.text)
				}
				if b.String() != long {
					t.Errorf("chunks do not join to the original text")
				}
				return
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("lines = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestCleanLogLine(t *testing.T) {
	t.Parallel()
	tests := map[string]string{
		"plain":                         "plain",
		"\x1b[1;31mERROR\x1b[0m failed": "ERROR failed",
		"title\x1b]0;evil\x07 after":    "title after",
		"bell\x07 and \x00nul":          "bell\ufffd and \ufffdnul",
		"tab\tsep":                      "tab sep",
		"bidi \u202eevil":               "bidi \ufffdevil",
		"crlf\r":                        "crlf",
		"bad \xc3\x1b[31mred":           "bad \ufffdred",
		"raw c1 \x9b31m":                "raw c1 \ufffd31m",
		"bytes \xff\xfe":                "bytes \ufffd",
	}
	for in, want := range tests {
		if got := cleanLogLine([]byte(in)); got != want {
			t.Errorf("cleanLogLine(%q) = %q, want %q", in, got, want)
		}
	}
}

// logEnv returns an env with a running container web (no TTY) whose log
// holds n lines "line 0" ... "line n-1".
func logEnv(t *testing.T, n int, cfg func(*logsConfig)) (*env, *dockerfake.Service, string) {
	t.Helper()
	f := dockerfake.New()
	id := f.AddContainer(ctr(cid(0), "web", "nginx", container.StateRunning, "Up"))
	for i := range n {
		f.WriteLog(id, i%2 == 1, fmt.Sprintf("line %d\n", i))
	}
	e := newEnv(t, f, 80, 12)
	if cfg != nil {
		cfg(&e.logsCfg)
	}
	return e, f, id
}

func (e *env) openLogs() *logsView {
	e.t.Helper()
	e.selectRow("web")
	e.press("l")
	e.until("logs view", func() bool { return len(e.logs) > 0 && strings.Contains(e.location(), "web > logs") })
	return e.logs[len(e.logs)-1]
}

func (e *env) lastContentLine() string {
	c := e.content()
	for i := len(c) - 1; i >= 0; i-- {
		if strings.TrimSpace(c[i]) != "" {
			return strings.TrimSpace(c[i])
		}
	}
	return ""
}

func TestLogsShowBacklogAndFollow(t *testing.T) {
	e, f, id := logEnv(t, 30, nil)
	lv := e.openLogs()
	e.until("backlog", func() bool { return e.lastContentLine() == "line 29" })
	if l, p := e.location(), e.pills(); l != "drydock > containers > web > logs" || !uitest.HasPills(p, "following") {
		t.Errorf("location %q, pills %q; want the logs of web, following", l, p)
	}
	// stdout and stderr both shown, demultiplexed (no frame headers).
	if got := e.content()[len(e.content())-2]; strings.TrimSpace(got) != "line 28" {
		t.Errorf("second-to-last line = %q", got)
	}

	f.WriteLog(id, false, "fresh output\n")
	e.until("new line at the bottom", func() bool { return e.lastContentLine() == "fresh output" })

	call := f.CallsTo(dockerfake.MethodContainerLogs)[0]
	if opts := call.Args[1].(docker.LogsOptions); !opts.Follow || opts.Tail != 1000 || !opts.Stdout || !opts.Stderr {
		t.Errorf("logs options = %+v", opts)
	}
	_ = lv
}

func TestLogsTTYContainer(t *testing.T) {
	f := dockerfake.New()
	id := f.AddContainer(ctr(cid(0), "web", "nginx", container.StateRunning, "Up"))
	f.SetTTY(id, true)
	f.WriteLog(id, false, "raw tty line\r\n")
	e := newEnv(t, f, 80, 12)
	e.openLogs()
	e.until("tty line", func() bool { return e.lastContentLine() == "raw tty line" })
}

func TestLogsInitialBacklogIsBounded(t *testing.T) {
	e, _, _ := logEnv(t, 1500, nil)
	lv := e.openLogs()
	e.until("backlog", func() bool { return e.lastContentLine() == "line 1499" })
	if lv.lines.Len() != 1000 || lv.lines.At(0).text != "line 500" {
		t.Errorf("kept %d lines starting at %q, want 1000 from line 500", lv.lines.Len(), lv.lines.At(0).text)
	}
}

func TestLogsRingBufferCap(t *testing.T) {
	e, f, id := logEnv(t, 0, func(c *logsConfig) { c.maxLines = 100 })
	lv := e.openLogs()
	for i := range 250 {
		f.WriteLog(id, false, fmt.Sprintf("line %d\n", i))
	}
	e.until("all lines", func() bool { return e.lastContentLine() == "line 249" })
	if lv.lines.Len() != 100 || lv.lines.At(0).text != "line 150" {
		t.Errorf("kept %d lines starting at %q, want 100 from line 150", lv.lines.Len(), lv.lines.At(0).text)
	}
}

func TestLogsBatching(t *testing.T) {
	t.Run("by size", func(t *testing.T) {
		e, _, id := logEnv(t, 450, nil)
		lv := newLogsView(e.st, id, "web", logsConfig{
			tail: 1000, maxLines: 10_000, batchLines: 200, batchInterval: time.Hour,
			maxLineLen: 1024, inspectTimeout: time.Second,
		}, nil)
		defer func() { lv.Close(); <-lv.done }()
		go lv.stream()
		for i, want := range []int{200, 200} {
			select {
			case b := <-lv.batches:
				if len(b.lines) != want || b.end {
					t.Fatalf("batch %d has %d lines (end %v), want %d", i, len(b.lines), b.end, want)
				}
			case <-time.After(waitTimeout):
				t.Fatalf("no batch %d", i)
			}
		}
		// The remaining 50 lines wait for the (hour-long) interval.
		select {
		case b := <-lv.batches:
			t.Errorf("unexpected early batch of %d lines", len(b.lines))
		case <-time.After(100 * time.Millisecond):
		}
	})
	t.Run("by time", func(t *testing.T) {
		e, f, id := logEnv(t, 0, nil)
		lv := newLogsView(e.st, id, "web", logsConfig{
			tail: 1000, maxLines: 10_000, batchLines: 200, batchInterval: 50 * time.Millisecond,
			maxLineLen: 1024, inspectTimeout: time.Second,
		}, nil)
		defer func() { lv.Close(); <-lv.done }()
		go lv.stream()
		start := time.Now()
		f.WriteLog(id, false, "a\n")
		f.WriteLog(id, false, "b\n")
		f.WriteLog(id, true, "c\n")
		var got []string
		deadline := time.After(waitTimeout)
		for len(got) < 3 {
			select {
			case b := <-lv.batches:
				got = append(got, texts(b.lines)...)
			case <-deadline:
				t.Fatalf("got only %q", got)
			}
		}
		if !slices.Equal(got, []string{"a", "b", "c"}) {
			t.Errorf("lines = %q", got)
		}
		if el := time.Since(start); el < 40*time.Millisecond {
			t.Errorf("batch flushed after %v, before the interval", el)
		}
	})
	t.Run("end flushes", func(t *testing.T) {
		f := dockerfake.New()
		id := f.AddContainer(ctr(cid(0), "old", "alpine", container.StateExited, "Exited"))
		f.WriteLog(id, false, "last words\n")
		e := newEnv(t, f, 80, 12)
		lv := newLogsView(e.st, id, "old", logsConfig{
			tail: 1000, maxLines: 10, batchLines: 200, batchInterval: time.Hour,
			maxLineLen: 1024, inspectTimeout: time.Second,
		}, nil)
		defer func() { lv.Close(); <-lv.done }()
		go lv.stream()
		select {
		case b := <-lv.batches:
			if !b.end || !slices.Equal(texts(b.lines), []string{"last words"}) || b.err != nil {
				t.Errorf("final batch = %+v", b)
			}
		case <-time.After(waitTimeout):
			t.Fatal("no final batch")
		}
	})
}

func TestLogsScrollPausesFollow(t *testing.T) {
	e, f, id := logEnv(t, 50, nil)
	e.openLogs()
	e.until("backlog", func() bool { return e.lastContentLine() == "line 49" })

	e.press("k", "k")
	if !slices.Contains(e.pills(), "paused") {
		t.Errorf("pills after scrolling up = %q", e.pills())
	}
	top := e.content()[0]
	f.WriteLog(id, false, "while paused\n")
	e.until("line received", func() bool { return e.logs[0].lines.Len() == 51 })
	if e.content()[0] != top || e.lastContentLine() == "while paused" {
		t.Errorf("view moved while paused:\n%s", e.screen())
	}

	e.press("G")
	if !slices.Contains(e.pills(), "following") || e.lastContentLine() != "while paused" {
		t.Errorf("after G:\n%s", e.screen())
	}
	f.WriteLog(id, false, "following again\n")
	e.until("followed", func() bool { return e.lastContentLine() == "following again" })
}

func TestLogsPausedViewStaysPutWhenLinesAreDropped(t *testing.T) {
	e, f, id := logEnv(t, 0, func(c *logsConfig) { c.maxLines = 20 })
	lv := e.openLogs()
	for i := range 20 {
		f.WriteLog(id, false, fmt.Sprintf("line %d\n", i))
	}
	e.until("lines", func() bool { return e.lastContentLine() == "line 19" })
	e.press("k") // window now starts one line earlier
	top := strings.TrimSpace(e.content()[0])
	for i := 20; i < 25; i++ {
		f.WriteLog(id, false, fmt.Sprintf("line %d\n", i))
	}
	e.until("dropped", func() bool { return lv.lines.First() == 5 })
	if got := strings.TrimSpace(e.content()[0]); got != top {
		t.Errorf("top line = %q, want %q to stay in place", got, top)
	}
}

func TestLogsSearchAndEscOrdering(t *testing.T) {
	f := dockerfake.New()
	id := f.AddContainer(ctr(cid(0), "web", "nginx", container.StateRunning, "Up"))
	for _, l := range []string{"starting", "ERROR: disk", "ok", "an error here", "done"} {
		f.WriteLog(id, false, l+"\n")
	}
	e := newEnv(t, f, 80, 12)
	lv := e.openLogs()
	e.until("backlog", func() bool { return e.lastContentLine() == "done" })

	e.press("/")
	e.typeText("error")
	e.press("enter")
	shownLines := func() []string {
		var shown []string
		for _, l := range e.content() {
			if s := strings.TrimSpace(l); s != "" {
				shown = append(shown, s)
			}
		}
		return shown
	}
	// A search highlights in place: every line stays shown.
	if want := []string{"starting", "ERROR: disk", "ok", "an error here", "done"}; !slices.Equal(shownLines(), want) {
		t.Errorf("shown with search = %q, want every line %q", shownLines(), want)
	}
	if !slices.Contains(e.pills(), "/error 2/2") {
		t.Errorf("pills = %q", e.pills())
	}
	// f narrows to the matches.
	e.press("f")
	if want := []string{"ERROR: disk", "an error here"}; !slices.Equal(shownLines(), want) {
		t.Errorf("shown in matches-only mode = %q, want %q", shownLines(), want)
	}
	if p := e.pills(); !slices.Contains(p, "/error 2/2") || !slices.Contains(p, "matches only") {
		t.Errorf("pills = %q", p)
	}
	// New lines are searched too.
	f.WriteLog(id, false, "another Error\n")
	f.WriteLog(id, false, "fine\n")
	e.until("new match", func() bool { return e.lastContentLine() == "another Error" })

	// Esc clears the search first; the view stays open and streaming.
	e.press("esc")
	if !strings.Contains(e.location(), "web > logs") || hasSearchPill(e) || slices.Contains(e.pills(), "matches only") {
		t.Errorf("after first esc: location %q, pills %q", e.location(), e.pills())
	}
	f.WriteLog(id, false, "still streaming\n")
	e.until("streaming", func() bool { return e.lastContentLine() == "still streaming" })

	// Esc again closes the view and stops the stream.
	e.press("esc")
	if l, p := e.location(), e.pills(); l != "drydock > containers" || len(p) == 0 {
		t.Errorf("after second esc: location %q, pills %q", l, p)
	}
	select {
	case <-lv.done:
	case <-time.After(waitTimeout):
		t.Fatal("log stream still running after the view was popped")
	}
	if r, _ := e.root().table.Selected(); r.Cells[0] != "web" {
		t.Errorf("selection = %v, want web", r.Cells)
	}
}

func TestLogsSearchTypesGlobalKeys(t *testing.T) {
	e, _, _ := logEnv(t, 3, nil)
	e.openLogs()
	e.press("/")
	e.typeText("q:?")
	if !e.logs[0].searching || e.logs[0].search != "q:?" {
		t.Errorf("search = %q (focused %v)", e.logs[0].search, e.logs[0].searching)
	}
	// Esc in the input clears the search and keeps the view.
	e.press("esc")
	if e.logs[0].search != "" || !strings.Contains(e.location(), "web > logs") {
		t.Errorf("after esc: search %q, location %q", e.logs[0].search, e.location())
	}
}

func TestLogsSearchTypesSwitchKeys(t *testing.T) {
	e, _, _ := logEnv(t, 3, nil)
	e.openLogs()
	e.press("/")
	e.typeText("3")
	e.press("tab")
	e.typeText("1")
	if !e.logs[0].searching || e.logs[0].search != "31" {
		t.Errorf("search = %q (focused %v), want 31", e.logs[0].search, e.logs[0].searching)
	}
	if h := e.location(); !strings.Contains(h, "web > logs") {
		t.Errorf("location = %q, want the logs view still open", h)
	}
}

func TestLogsPopCancelsStream(t *testing.T) {
	e, f, _ := logEnv(t, 5, nil)
	lv := e.openLogs()
	e.until("backlog", func() bool { return e.lastContentLine() == "line 4" })
	e.press("esc")
	select {
	case <-lv.done:
	case <-time.After(waitTimeout):
		t.Fatal("log stream still running after the view was popped")
	}
	if lv.ctx.Err() == nil {
		t.Error("view context not cancelled")
	}
	_ = f
}

func TestLogsStreamEndAndError(t *testing.T) {
	t.Run("container stops", func(t *testing.T) {
		e, f, id := logEnv(t, 2, nil)
		e.openLogs()
		e.until("backlog", func() bool { return e.lastContentLine() == "line 1" })
		if err := f.ContainerStop(t.Context(), id); err != nil {
			t.Fatal(err)
		}
		e.until("ended", func() bool { return slices.Contains(e.pills(), "ended") })
		if strings.Contains(e.statusLine(), "✗") {
			t.Errorf("status = %q, want no error for a normal end", e.statusLine())
		}
	})
	t.Run("engine error", func(t *testing.T) {
		e, f, _ := logEnv(t, 0, nil)
		f.SetError(dockerfake.MethodContainerLogs, errors.New("logs unavailable"))
		e.openLogs()
		e.waitStatus("logs web: logs unavailable")
		if !strings.Contains(e.screen(), "Could not read the logs of web: logs unavailable") {
			t.Errorf("screen:\n%s", e.screen())
		}
	})
}

func TestLogsGolden(t *testing.T) {
	e, _, _ := logEnv(t, 20, nil)
	e.openLogs()
	e.until("backlog", func() bool { return e.lastContentLine() == "line 19" })
	checkGolden(t, "logs_80x12.golden", e.screen())
}

func TestLogLineStoresLowerCaseOnlyWhenDifferent(t *testing.T) {
	t.Parallel()
	if l := newLogLine("all lower"); l.lower != "" || l.searchText() != "all lower" || l.size() != 9 {
		t.Errorf("lower-case line = %+v", l)
	}
	if l := newLogLine("ERROR x"); l.searchText() != "error x" || l.size() != 14 {
		t.Errorf("mixed-case line = %+v", l)
	}
}

func TestLogsByteCap(t *testing.T) {
	e, f, id := logEnv(t, 0, func(c *logsConfig) { c.maxBytes = 100 })
	lv := e.openLogs()
	for i := range 30 {
		f.WriteLog(id, false, fmt.Sprintf("line %02d\n", i)) // 7 bytes each
	}
	e.until("all lines", func() bool { return e.lastContentLine() == "line 29" })
	if lv.bytes > 100 || lv.lines.Len() != 14 || lv.lines.At(0).text != "line 16" {
		t.Errorf("kept %d lines (%d bytes) from %q, want 14 lines from line 16", lv.lines.Len(), lv.bytes, lv.lines.At(0).text)
	}
}

func TestLogsSearchSurvivesDroppedLines(t *testing.T) {
	for _, only := range []bool{false, true} {
		t.Run(fmt.Sprintf("matchesOnly=%v", only), func(t *testing.T) {
			e, f, id := logEnv(t, 0, func(c *logsConfig) { c.maxLines = 10 })
			lv := e.openLogs()
			e.press("/")
			e.typeText("hit")
			e.press("enter")
			if only {
				e.press("f") // no match yet: f narrows nothing, but is on
			}
			for i := range 30 {
				text := fmt.Sprintf("miss %d", i)
				if i%3 == 0 {
					text = fmt.Sprintf("hit %d", i)
				}
				f.WriteLog(id, false, text+"\n")
			}
			e.until("all lines", func() bool { return lv.lines.Len() == 10 && lv.lines.At(9).text == "miss 29" })
			// Kept lines are 20..29; the hits among them are 21, 24 and 27.
			var hits []string
			for _, seq := range lv.matches {
				if seq < lv.lines.First() {
					t.Errorf("match %d is older than the oldest kept line %d", seq, lv.lines.First())
				}
				hits = append(hits, lv.lines.BySeq(seq).text)
			}
			if want := []string{"hit 21", "hit 24", "hit 27"}; !slices.Equal(hits, want) {
				t.Errorf("matches = %q, want %q", hits, want)
			}
			var shown []string
			for i := range lv.shownLen() {
				shown = append(shown, lv.shown(i))
			}
			if only {
				if !slices.Equal(shown, hits) {
					t.Errorf("shown = %q, want the matches %q", shown, hits)
				}
			} else if len(shown) != 10 {
				t.Errorf("shown %d lines, want all 10", len(shown))
			}
		})
	}
}

// hasSearchPill reports whether the header shows a search pill.
func hasSearchPill(e *env) bool {
	return slices.ContainsFunc(e.pills(), func(p string) bool { return strings.HasPrefix(p, "/") })
}

func TestLogsPausedSearchStaysPutWhenMatchesAreDropped(t *testing.T) {
	for _, only := range []bool{false, true} {
		t.Run(fmt.Sprintf("matchesOnly=%v", only), func(t *testing.T) {
			pausedSearchStaysPut(t, only)
		})
	}
}

func pausedSearchStaysPut(t *testing.T, only bool) {
	e, f, id := logEnv(t, 0, func(c *logsConfig) { c.maxLines = 40 })
	lv := e.openLogs()
	for i := range 40 {
		f.WriteLog(id, false, fmt.Sprintf("hit %d\n", i))
	}
	e.until("lines", func() bool { return e.lastContentLine() == "hit 39" })
	e.press("/")
	e.typeText("hit")
	e.press("enter")
	if only {
		e.press("f")
	}
	e.press("k")
	top := strings.TrimSpace(e.content()[0])
	for i := 40; i < 45; i++ {
		f.WriteLog(id, false, fmt.Sprintf("hit %d\n", i))
	}
	e.until("dropped", func() bool { return lv.lines.First() == 5 })
	if got := strings.TrimSpace(e.content()[0]); got != top {
		t.Errorf("top line = %q, want %q", got, top)
	}
}

func TestLogsContentWidthShrinks(t *testing.T) {
	e, f, id := logEnv(t, 0, func(c *logsConfig) { c.maxLines = 3 })
	lv := e.openLogs()
	f.WriteLog(id, false, strings.Repeat("w", 200)+"\n")
	for i := range 3 {
		f.WriteLog(id, false, fmt.Sprintf("short %d\n", i))
	}
	e.until("lines", func() bool { return e.lastContentLine() == "short 2" })
	if lv.contentWidth != len("short 0") {
		t.Errorf("contentWidth = %d after the wide line was dropped", lv.contentWidth)
	}
}

func TestLogsVeryLongLineIsSplit(t *testing.T) {
	e, f, id := logEnv(t, 0, nil)
	lv := e.openLogs()
	f.WriteLog(id, false, strings.Repeat("x", 40_000)+"\n")
	e.until("split", func() bool { return lv.lines.Len() == 3 })
	for i, want := range []int{16 << 10, 16 << 10, 40_000 - 32<<10} {
		if got := len(lv.lines.At(i).text); got != want {
			t.Errorf("chunk %d is %d bytes, want %d", i, got, want)
		}
	}
}

func TestLogsReopenAfterRestart(t *testing.T) {
	e, f, id := logEnv(t, 2, nil)
	lv := e.openLogs()
	e.until("backlog", func() bool { return e.lastContentLine() == "line 1" })
	e.press("r") // not ended yet: ignored
	if lv.ended || lv.lines.Len() != 2 {
		t.Fatalf("r before the end changed the view: ended %v, %d lines", lv.ended, lv.lines.Len())
	}
	if err := f.ContainerStop(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	e.until("ended", func() bool { return slices.Contains(e.pills(), "ended") })
	if err := f.ContainerStart(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	e.press("r")
	e.until("following again", func() bool { return slices.Contains(e.pills(), "following") })
	f.WriteLog(id, false, "after restart\n")
	e.until("new output", func() bool { return e.lastContentLine() == "after restart" })
	var got []string
	for i := range lv.lines.Len() {
		got = append(got, lv.lines.At(i).text)
	}
	if want := []string{"line 0", "line 1", "after restart"}; !slices.Equal(got, want) {
		t.Errorf("lines = %q, want %q (no duplicates)", got, want)
	}
}

func TestLineWriterDoesNotSplitEscapes(t *testing.T) {
	var got []string
	w := &lineWriter{max: 100, emit: func(l rawLine) bool { got = append(got, l.text); return true }}
	// The colour code would straddle the 100-byte cut.
	in := strings.Repeat("a", 97) + "\x1b[31mred\x1b[0m\n"
	if _, err := w.Write([]byte(in)); err != nil {
		t.Fatal(err)
	}
	if want := []string{strings.Repeat("a", 97), "red"}; !slices.Equal(got, want) {
		t.Errorf("lines = %q, want %q", got, want)
	}
}

// styled renders text as one span of kind k, as the logs view does.
func styled(text string, k components.SpanKind) string {
	return components.RenderSpans(text, []components.Span{{Start: 0, End: len(text), Kind: k}})
}

// matchOpen returns the escape sequence that starts a search match. It is
// the only style with a background, so it appears nowhere else.
func matchOpen(t *testing.T) string {
	t.Helper()
	open, _, ok := strings.Cut(styled("x", components.KindMatch), "x")
	if !ok || open == "" {
		t.Fatal("search matches are not styled")
	}
	return open
}

func TestLogsColorsTimestampLevelAndMatches(t *testing.T) {
	f := dockerfake.New()
	id := f.AddContainer(ctr(cid(0), "web", "nginx", container.StateRunning, "Up"))
	f.WriteLog(id, false, "2026-11-28T10:15:02Z ERROR disk full\n")
	f.WriteLog(id, false, "level=warn msg=slow\n")
	f.WriteLog(id, false, "done\n")
	e := newEnv(t, f, 80, 12)
	e.openLogs()
	e.until("backlog", func() bool { return e.lastContentLine() == "done" })

	s := components.Styles
	raw := e.m.View().Content
	for name, want := range map[string]string{
		"timestamp dimmed": s.LogTime.Render("2026-11-28T10:15:02Z") + " " + s.LogError.Render("ERROR") + " disk full",
		"structured level": "level=" + s.LogWarn.Render("warn") + " msg=slow",
	} {
		if !strings.Contains(raw, want) {
			t.Errorf("%s: %q not in\n%q", name, want, raw)
		}
	}
	if strings.Contains(raw, matchOpen(t)) {
		t.Errorf("match styling without a search:\n%q", raw)
	}

	// A match inside the level takes the match style; the rest of the
	// level keeps the level color.
	e.press("/")
	e.typeText("rro")
	e.press("enter")
	e.until("search applied", func() bool { return slices.Contains(e.pills(), "/rro 1/1") })
	raw = e.m.View().Content
	// The only match is the current one.
	want := s.LogTime.Render("2026-11-28T10:15:02Z") + " " +
		s.LogError.Render("E") + styled("RRO", components.KindMatchCurrent) + s.LogError.Render("R") + " disk full"
	if !strings.Contains(raw, want) {
		t.Errorf("match over the level: %q not in\n%q", want, raw)
	}

	// Esc clears the search and its highlight.
	e.press("esc")
	e.until("search cleared", func() bool { return !hasSearchPill(e) })
	if raw := e.m.View().Content; strings.Contains(raw, matchOpen(t)) {
		t.Errorf("match styling left after Esc:\n%q", raw)
	}
}

func TestLogsHighlightsWhileTyping(t *testing.T) {
	f := dockerfake.New()
	id := f.AddContainer(ctr(cid(0), "web", "nginx", container.StateRunning, "Up"))
	f.WriteLog(id, false, "ERR: retry after err\n")
	e := newEnv(t, f, 80, 12)
	e.openLogs()
	e.until("backlog", func() bool { return e.lastContentLine() == "ERR: retry after err" })

	e.press("/")
	e.typeText("err")
	m := components.KindMatchCurrent // the only match is the current one
	want := styled("ERR", m) + ": retry after " + styled("err", m)
	e.until("both occurrences highlighted", func() bool { return strings.Contains(e.m.View().Content, want) })
}

// scrollPos formats a ScrollPosition result for comparison.
func scrollPos(first, last, total int, ok bool) string {
	if !ok {
		return "none"
	}
	return fmt.Sprintf("%d-%d/%d", first, last, total)
}

func TestLogsScrollPositionFollowing(t *testing.T) {
	t.Parallel()
	lv := newLogsView(nil, "id", "web", logsConfig{}, nil)
	t.Cleanup(lv.Close)
	lv.SetSize(80, 20)
	if got := scrollPos(lv.ScrollPosition()); got != "none" {
		t.Errorf("waiting for output: position %s, want none", got)
	}
	lines := make([]string, 500)
	for i := range lines {
		lines[i] = fmt.Sprintf("line %d", i)
	}
	lv.append(raws(lines...))
	if got := scrollPos(lv.ScrollPosition()); got != "481-500/500" {
		t.Errorf("following 500 lines: position %s, want 481-500/500", got)
	}
	lv.append(raws("line 500"))
	if got := scrollPos(lv.ScrollPosition()); got != "482-501/501" {
		t.Errorf("after a new line: position %s, want 482-501/501", got)
	}
	// Scrolling to the top pauses following and moves the window.
	lv.handleKey(uitest.KeyPress("g"))
	if got := scrollPos(lv.ScrollPosition()); got != "1-20/501" {
		t.Errorf("at the top: position %s, want 1-20/501", got)
	}
}

func TestLogsScrollPositionCountsMatches(t *testing.T) {
	t.Parallel()
	lv := newLogsView(nil, "id", "web", logsConfig{}, nil)
	t.Cleanup(lv.Close)
	lv.SetSize(80, 20)
	lines := make([]string, 500)
	for i := range lines {
		lines[i] = fmt.Sprintf("line %d", i)
		if i%70 == 0 && i > 0 {
			lines[i] += " needle"
		}
	}
	lv.append(raws(lines...))
	lv.anchor = lv.newestShownSeq() // as when the input is opened while following
	lv.setSearch("needle")
	if got := scrollPos(lv.ScrollPosition()); got != "481-500/500" {
		t.Errorf("search matching 7 lines: position %s, want every line counted, 481-500/500", got)
	}
	lv.handleKey(uitest.KeyPress("f"))
	if got := scrollPos(lv.ScrollPosition()); got != "1-7/7" {
		t.Errorf("matches-only search matching 7 lines: position %s, want 1-7/7", got)
	}
	lv.setSearch("nothing matches this")
	if got := scrollPos(lv.ScrollPosition()); got != "none" {
		t.Errorf("matches-only search matching no line: position %s, want none", got)
	}
	lv.handleKey(uitest.KeyPress("f"))
	if got := scrollPos(lv.ScrollPosition()); got != "481-500/500" {
		t.Errorf("full search matching no line: position %s, want 481-500/500", got)
	}
}

func TestLogsScrollPositionWithoutRoom(t *testing.T) {
	t.Parallel()
	lv := newLogsView(nil, "id", "web", logsConfig{}, nil)
	t.Cleanup(lv.Close)
	lv.append(raws("a", "b"))
	for _, size := range [][2]int{{0, 0}, {80, 0}, {0, 10}} {
		lv.SetSize(size[0], size[1])
		if got := scrollPos(lv.ScrollPosition()); got != "none" {
			t.Errorf("size %v: position %s, want none", size, got)
		}
	}
}

func TestLogsScrollPositionWhenLinesAreDropped(t *testing.T) {
	t.Parallel()
	lv := newLogsView(nil, "id", "web", logsConfig{maxLines: 30}, nil)
	t.Cleanup(lv.Close)
	lv.SetSize(80, 10)
	batch := func(from, n int) []string {
		out := make([]string, n)
		for i := range out {
			out[i] = fmt.Sprintf("line %d", from+i)
		}
		return out
	}
	lv.append(raws(batch(0, 50)...))
	if got := scrollPos(lv.ScrollPosition()); got != "21-30/30" {
		t.Errorf("following past the cap: position %s, want 21-30/30", got)
	}
	// Paused in the middle, dropped lines shift the window so the same
	// lines stay shown.
	lv.handleKey(uitest.KeyPress("g"))
	lv.handleKey(uitest.KeyPress("j"))
	lv.handleKey(uitest.KeyPress("j"))
	lv.handleKey(uitest.KeyPress("j")) // shows lines 4-13 of 30: "line 23".."line 32"
	lv.append(raws(batch(50, 2)...))   // drops "line 20" and "line 21"
	if got := scrollPos(lv.ScrollPosition()); got != "2-11/30" {
		t.Errorf("paused while lines drop: position %s, want 2-11/30", got)
	}
	if got := lv.shown(lv.pager.Top()); got != "line 23" {
		t.Errorf("first shown line %q, want line 23 to stay in place", got)
	}
}

// Spec "Following logs" (scrollbar): while following, the thumb ends on the
// content area's last line, also after new lines arrive.
func TestLogsScrollbarFollowing(t *testing.T) {
	e, f, id := logEnv(t, 500, nil)
	e.resize(100, 30)
	e.openLogs()
	e.until("backlog", func() bool { return e.lastContentLine() == "line 499" })
	ch := len(e.content())
	top, size := e.thumbLines()
	if size < 1 || top+size != ch {
		t.Errorf("following 500 lines: thumb at line %d, %d long, want it to end on line %d", top, size, ch)
	}
	for i := range 50 {
		f.WriteLog(id, false, fmt.Sprintf("more %d\n", i))
	}
	e.until("new lines", func() bool { return e.lastContentLine() == "more 49" })
	if top, size := e.thumbLines(); size < 1 || top+size != ch {
		t.Errorf("after new lines: thumb at line %d, %d long, want it to end on line %d", top, size, ch)
	}
	// Scrolled to the top, following pauses and the thumb moves to the top.
	e.press("g")
	if top, size := e.thumbLines(); size < 1 || top != 0 {
		t.Errorf("at the top: thumb at line %d, %d long, want it at line 0", top, size)
	}
}

// Spec "Searching logs" and "Matches-only logs" (scrollbar): a search
// matching 7 of 500 lines keeps the thumb sized for every line; matches-only
// mode, with the 7 shown, draws none; clearing the search brings it back.
func TestLogsScrollbarSearch(t *testing.T) {
	f := dockerfake.New()
	id := f.AddContainer(ctr(cid(0), "web", "nginx", container.StateRunning, "Up"))
	for i := range 500 {
		l := fmt.Sprintf("line %d", i)
		if i%70 == 0 && i > 0 {
			l += " needle"
		}
		f.WriteLog(id, false, l+"\n")
	}
	e := newEnv(t, f, 100, 30)
	e.openLogs()
	e.until("backlog", func() bool { return e.lastContentLine() == "line 499" })
	if _, size := e.thumbLines(); size == 0 {
		t.Fatal("setup: 500 lines draw no thumb")
	}
	e.press("/")
	e.typeText("needle")
	e.press("enter")
	e.until("search applied", func() bool { return slices.Contains(e.pills(), "/needle 7/7") })
	if _, size := e.thumbLines(); size == 0 {
		t.Error("search applied: no thumb, want one sized for every line")
	}
	e.press("f")
	e.until("matches only", func() bool { return e.lastContentLine() == "line 490 needle" })
	if pos := e.positionLine(); !strings.HasSuffix(pos, " 1-7/7 · 100%") {
		t.Fatalf("setup: position %q, want 7 matches", pos)
	}
	if _, size := e.thumbLines(); size != 0 {
		t.Errorf("matches-only search matching 7 lines: thumb %d long, want none", size)
	}
	e.press("esc")
	e.until("search cleared", func() bool { return e.lastContentLine() == "line 499" })
	if _, size := e.thumbLines(); size == 0 {
		t.Error("search cleared: no thumb")
	}
}

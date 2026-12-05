package views

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/moby/moby/api/pkg/stdcopy"

	"github.com/alexnakagama/drydock/internal/docker"
	"github.com/alexnakagama/drydock/internal/store"
	"github.com/alexnakagama/drydock/internal/ui"
	"github.com/alexnakagama/drydock/internal/ui/components"
	"github.com/alexnakagama/drydock/internal/ui/keys"
)

// logsConfig holds the logs view's limits and timings. Tests shrink them.
type logsConfig struct {
	// tail is the number of past lines requested when the view opens.
	tail int
	// maxLines and maxBytes cap the lines kept (by count and by total
	// size); the oldest lines are dropped first.
	maxLines int
	maxBytes int
	// batchLines and batchInterval bound a batch of lines sent to the UI:
	// a batch is flushed when it reaches batchLines, or batchInterval after
	// its first line, whichever comes first.
	batchLines    int
	batchInterval time.Duration
	// maxLineLen splits longer lines (in bytes), so a stream without
	// newlines cannot grow a line without bound.
	maxLineLen int
	// inspectTimeout bounds the call that finds whether the container has
	// a TTY.
	inspectTimeout time.Duration
}

func defaultLogsConfig() logsConfig {
	return logsConfig{
		tail:           1000,
		maxLines:       10_000,
		maxBytes:       32 << 20,
		batchLines:     200,
		batchInterval:  50 * time.Millisecond,
		maxLineLen:     16 << 10,
		inspectTimeout: 10 * time.Second,
	}
}

// rawLine is a line read from the stream: its cleaned text and the time the
// engine recorded for it, as Unix nanoseconds, or 0 when it has none (the
// continuation of a line split for length, or a line without a valid
// engine timestamp).
type rawLine struct {
	text string
	time int64
}

// logLinesMsg delivers a batch of log lines to the logs view that owns the
// stream. The last batch of a stream has end set.
type logLinesMsg struct {
	view  uint64
	lines []rawLine // text is display-safe
	end   bool
	// err is why the stream ended, if it failed; reason is its display
	// text.
	err    error
	reason string
}

// logsView follows a container's logs.
//
// The view owns the stream: it is opened when the view is pushed and
// closed (its context cancelled) when the view is closed. A goroutine reads
// the stream, splits it into lines and hands them, in batches, to a command
// the view keeps waiting on, so a chatty container cannot flood the update
// loop. At most maxLines lines, and maxBytes bytes of text, are kept.
type logsView struct {
	id          uint64
	st          *store.Store
	containerID string
	name        string
	cfg         logsConfig

	ctx     context.Context
	cancel  context.CancelFunc
	batches chan logLinesMsg
	// done is closed once every goroutine of the stream has exited.
	done chan struct{}

	lines   lineRing
	bytes   int // total size of the kept lines
	follow  bool
	ended   bool
	errText string

	// search is the applied search ("" for none); matches holds the
	// sequence numbers of the kept lines that contain it, in order. Every
	// kept line is shown while a search is applied, unless matchesOnly
	// narrows them to the matches.
	search      string
	needle      string // lower-cased search
	matches     []uint64
	matchesOnly bool
	// cur is the sequence number of the current match, valid when hasCur
	// (which holds exactly when there are matches). anchor is the newest
	// line that was shown when the search input was opened: a new search
	// text picks the newest match at or above it.
	cur       uint64
	hasCur    bool
	anchor    uint64
	searching bool // search input focused
	input     textinput.Model

	pager         components.Pager
	width, height int
	contentWidth  int
}

func newLogsView(st *store.Store, containerID, name string, cfg logsConfig) *logsView {
	// Unset limits take their defaults, so a partial config is safe.
	def := defaultLogsConfig()
	cfg.tail = cmp.Or(cfg.tail, def.tail)
	cfg.maxLines = cmp.Or(cfg.maxLines, def.maxLines)
	cfg.maxBytes = cmp.Or(cfg.maxBytes, def.maxBytes)
	cfg.batchLines = cmp.Or(cfg.batchLines, def.batchLines)
	cfg.batchInterval = cmp.Or(cfg.batchInterval, def.batchInterval)
	cfg.maxLineLen = cmp.Or(cfg.maxLineLen, def.maxLineLen)
	cfg.inspectTimeout = cmp.Or(cfg.inspectTimeout, def.inspectTimeout)
	ctx, cancel := context.WithCancel(context.Background())
	return &logsView{
		id:          nextViewID(),
		st:          st,
		containerID: containerID,
		name:        name,
		cfg:         cfg,
		ctx:         ctx,
		cancel:      cancel,
		batches:     make(chan logLinesMsg),
		done:        make(chan struct{}),
		lines:       newLineRing(cfg.maxLines),
		follow:      true,
		input:       components.NewInput("/", "search"),
	}
}

// Init starts the stream and the command that waits for its first batch.
func (v *logsView) Init() tea.Cmd {
	go v.stream()
	return v.wait()
}

// wait returns a command that delivers the next batch, or nothing once the
// view is closed.
func (v *logsView) wait() tea.Cmd {
	ctx, ch := v.ctx, v.batches
	return func() tea.Msg {
		select {
		case b := <-ch:
			return b
		case <-ctx.Done():
			return nil
		}
	}
}

// stream reads the log stream until it ends or the view is closed, and
// delivers its lines in batches. It closes v.done when it and the reader it
// starts have exited.
func (v *logsView) stream() {
	// The stream's state is read once: reopen replaces it, but only after
	// this stream has delivered its last batch.
	ctx, batches, done := v.ctx, v.batches, v.done
	defer close(done)
	lines := make(chan rawLine, v.cfg.batchLines)
	var readErr error
	readerDone := make(chan struct{})
	go func() {
		defer close(readerDone)
		defer close(lines)
		readErr = v.read(ctx, lines)
	}()
	// The reader exits promptly once ctx is cancelled: its stream is
	// closed and its sends give up.
	defer func() { <-readerDone }()

	var (
		batch []rawLine
		timer = time.NewTimer(time.Hour)
		flush <-chan time.Time // non-nil while a batch is pending
	)
	timer.Stop()
	defer timer.Stop()
	send := func(m logLinesMsg) bool {
		m.view = v.id
		select {
		case batches <- m:
			return true
		case <-ctx.Done():
			return false
		}
	}
	for {
		select {
		case l, ok := <-lines:
			if !ok {
				// readerDone is closed after lines, but readErr is written
				// before lines is closed, so reading it here is safe.
				msg := logLinesMsg{lines: batch, end: true}
				if readErr != nil && ctx.Err() == nil {
					msg.err, msg.reason = readErr, v.st.ErrorText(readErr)
				}
				send(msg)
				return
			}
			batch = append(batch, l)
			if len(batch) == 1 {
				timer.Reset(v.cfg.batchInterval)
				flush = timer.C
			}
			if len(batch) >= v.cfg.batchLines {
				timer.Stop()
				flush = nil
				if !send(logLinesMsg{lines: batch}) {
					return
				}
				batch = nil
			}
		case <-flush:
			flush = nil
			if !send(logLinesMsg{lines: batch}) {
				return
			}
			batch = nil
		case <-ctx.Done():
			return
		}
	}
}

// read opens the log stream and writes its lines to out until the stream
// ends or ctx is cancelled. It returns nil when the stream ended normally
// (for example because the container stopped) or the view was closed.
func (v *logsView) read(ctx context.Context, out chan<- rawLine) error {
	err := v.st.Do(ctx, func(ctx context.Context, svc docker.Service) error {
		ictx, cancel := context.WithTimeout(ctx, v.cfg.inspectTimeout)
		info, err := svc.ContainerInspect(ictx, v.containerID)
		cancel()
		if err != nil {
			return err
		}
		tty := info.Container.Config != nil && info.Container.Config.Tty

		rc, err := svc.ContainerLogs(ctx, v.containerID, docker.LogsOptions{
			Stdout: true, Stderr: true, Follow: true, Tail: v.cfg.tail, Timestamps: true,
		})
		if err != nil {
			return err
		}
		// Close errors are ignored: the stream is being abandoned either way.
		defer func() { _ = rc.Close() }()
		// Unblock a pending Read as soon as the view is closed.
		stop := context.AfterFunc(ctx, func() { _ = rc.Close() })
		defer stop()

		w := &lineWriter{max: v.cfg.maxLineLen, emit: func(line rawLine) bool {
			select {
			case out <- line:
				return true
			case <-ctx.Done():
				return false
			}
		}}
		if tty {
			_, err = io.Copy(w, rc)
		} else {
			// stdout and stderr are interleaved in the order the engine
			// sends their frames.
			// Each stream has its own writer, so an unfinished line on one
			// is never joined with a frame of the other.
			ew := &lineWriter{max: w.max, emit: w.emit}
			_, err = stdcopy.StdCopy(w, ew, rc)
			ew.Flush()
		}
		w.Flush()
		return err
	})
	if ctx.Err() != nil || errors.Is(err, io.EOF) {
		return nil
	}
	return err
}

// errStopped is returned by lineWriter.Write once its consumer is gone.
var errStopped = errors.New("log reader stopped")

// stampLen is the length of the engine's timestamp prefix: the fixed-width
// time (30 bytes, always nine fractional digits and a Z) and a space.
const stampLen = len("2006-01-02T15:04:05.000000000Z ")

// lineWriter splits what is written to it into lines and passes each,
// made safe for display, to emit. Lines longer than max bytes are split.
//
// The stream carries the engine's timestamp at the start of every line (see
// docker.LogsOptions.Timestamps). The writer strips it and passes the time
// along with the line. Writes can end anywhere, so a line's start is
// buffered until its prefix can be decided: once stampLen bytes are held, a
// newline arrives or Flush runs. A line that does not start with exactly the
// engine's form keeps its full text and has no time.
type lineWriter struct {
	max     int
	emit    func(rawLine) bool // false stops the writer
	partial []byte
	stopped bool
	// decided is whether the pending line's prefix has been dealt with;
	// time is the time found in it, for the first chunk emitted.
	decided bool
	time    int64
}

func (w *lineWriter) Write(p []byte) (int, error) {
	if w.stopped {
		return 0, errStopped
	}
	n := len(p)
	for len(p) > 0 {
		i := bytes.IndexByte(p, '\n')
		if i < 0 {
			w.partial = append(w.partial, p...)
			w.settle(false)
			if !w.splitLong() {
				return 0, errStopped
			}
			break
		}
		w.partial = append(w.partial, p[:i]...)
		p = p[i+1:]
		w.settle(true)
		if !w.splitLong() {
			return 0, errStopped
		}
		if !w.send(w.partial) {
			return 0, errStopped
		}
		w.partial = w.partial[:0]
		w.decided = false
	}
	if cap(w.partial) > 4*w.max {
		w.partial = append([]byte(nil), w.partial...)
	}
	return n, nil
}

// settle decides the pending line's prefix once it can be decided: when
// stampLen bytes are held, or the line is complete (final). An accepted
// prefix is removed from the pending bytes.
func (w *lineWriter) settle(final bool) {
	if w.decided || (!final && len(w.partial) < stampLen) {
		return
	}
	w.decided = true
	if t, ok := parseStamp(w.partial); ok {
		w.time = t
		w.partial = w.partial[:copy(w.partial, w.partial[stampLen:])]
	}
}

// parseStamp reads the engine's timestamp prefix from the start of b: the
// exact form 2006-01-02T15:04:05.000000000Z and a space, as Unix
// nanoseconds. Anything else is not accepted, so an application's own
// timestamp, which seldom has nine fractional digits, stays in the text.
func parseStamp(b []byte) (int64, bool) {
	if len(b) < stampLen || b[stampLen-1] != ' ' {
		return 0, false
	}
	for i, c := range b[:stampLen-1] {
		switch i {
		case 4, 7:
			if c != '-' {
				return 0, false
			}
		case 10:
			if c != 'T' {
				return 0, false
			}
		case 13, 16:
			if c != ':' {
				return 0, false
			}
		case 19:
			if c != '.' {
				return 0, false
			}
		case stampLen - 2:
			if c != 'Z' {
				return 0, false
			}
		default:
			if c < '0' || c > '9' {
				return 0, false
			}
		}
	}
	t, err := time.Parse("2006-01-02T15:04:05.000000000Z07:00", string(b[:stampLen-1]))
	if err != nil {
		return 0, false
	}
	if t.IsZero() {
		return 0, true // the engine recorded no time
	}
	// UnixNano is only defined for years 1678 to 2262.
	if t.Year() < 1700 || t.Year() > 2200 {
		return 0, false
	}
	return t.UnixNano(), true
}

// escLookback is how far before a cut splitLong looks for the start of an
// escape sequence; colour (SGR) sequences are much shorter.
const escLookback = 64

// splitLong emits leading chunks of the pending line while it is longer
// than max bytes, cutting at a UTF-8 character boundary so that no
// character is split.
func (w *lineWriter) splitLong() bool {
	// A line whose prefix is undecided is shorter than stampLen and is
	// split once it is decided.
	for w.decided && len(w.partial) > w.max {
		n := w.max
		for n > 0 && !utf8.RuneStart(w.partial[n]) {
			n--
		}
		if n == 0 {
			n = w.max // not UTF-8 text; cut anywhere
		}
		// Cut before an escape sequence that starts just before the cut,
		// so a colour code is not split in two (its tail would show as
		// text once the line is cleaned).
		from := max(n-escLookback, 0)
		if e := bytes.LastIndexByte(w.partial[from:n], '\x1b'); e >= 0 && from+e > 0 {
			n = from + e
		}
		if !w.send(w.partial[:n]) {
			return false
		}
		w.partial = w.partial[n:]
	}
	return true
}

// Flush emits a final line that has no newline.
func (w *lineWriter) Flush() {
	if (len(w.partial) > 0 || w.decided) && !w.stopped {
		// A line that held only its prefix is still a line, as it is
		// with a newline.
		w.settle(true)
		if w.splitLong() {
			w.send(w.partial)
		}
	}
	w.partial = nil
	w.decided = false
	w.time = 0
}

// send emits b as a line. The time found in the line's prefix goes with the
// first chunk only; the chunks that follow have none.
func (w *lineWriter) send(b []byte) bool {
	t := w.time
	w.time = 0
	if !w.emit(rawLine{text: cleanLogLine(b), time: t}) {
		w.stopped = true
		return false
	}
	return true
}

// cleanLogLine makes a raw log line safe to display: a trailing CR is
// dropped, invalid UTF-8 is replaced, ANSI sequences (colours) are removed,
// and any other control character is replaced.
//
// Invalid UTF-8 is replaced first and with U+FFFD, which is what a terminal
// shows for it anyway: a stray byte would otherwise be read together with a
// following escape sequence by the ANSI-aware width, cut and strip
// functions, both here and once the line is styled, and a raw 8-bit C1 byte
// (for example 0x9b, CSI) could reach the terminal.
func cleanLogLine(b []byte) string {
	s := string(bytes.TrimSuffix(b, []byte("\r")))
	if !utf8.ValidString(s) {
		s = strings.ToValidUTF8(s, "\uFFFD")
	}
	if strings.ContainsRune(s, '\x1b') || strings.ContainsRune(s, '\u009b') {
		s = ansi.Strip(s)
	}
	return components.Clean(s)
}

// lineRing keeps the most recent lines, up to a fixed capacity. Lines are
// numbered by a sequence number that increases with every line added.
type lineRing struct {
	buf   []logLine
	start int    // index in buf of the oldest line
	n     int    // number of lines kept
	next  uint64 // sequence number of the next line added
}

type logLine struct {
	text string
	// lower is text lower-cased for case-insensitive search, or "" when
	// that is text itself (the common case, which then costs nothing).
	lower string
	width int // display width of text, in cells
	// time is when the engine recorded the line, as Unix nanoseconds, or 0.
	time int64
}

func newLogLine(text string) logLine {
	l := logLine{text: text, width: ansi.StringWidth(text)}
	if lower := strings.ToLower(text); lower != text {
		l.lower = lower
	}
	return l
}

// searchText returns the lower-cased text.
func (l logLine) searchText() string {
	if l.lower != "" {
		return l.lower
	}
	return l.text
}

// size approximates the memory a line holds.
func (l logLine) size() int { return len(l.text) + len(l.lower) }

func newLineRing(capacity int) lineRing {
	return lineRing{buf: make([]logLine, max(capacity, 1))}
}

// Len returns the number of lines kept.
func (r *lineRing) Len() int { return r.n }

// Full reports whether a Push would need room made first.
func (r *lineRing) Full() bool { return r.n == len(r.buf) }

// First returns the sequence number of the oldest kept line.
func (r *lineRing) First() uint64 { return r.next - uint64(r.n) }

// At returns the i-th oldest kept line.
func (r *lineRing) At(i int) logLine { return r.buf[(r.start+i)%len(r.buf)] }

// BySeq returns the kept line with the given sequence number.
func (r *lineRing) BySeq(seq uint64) logLine { return r.At(int(seq - r.First())) }

// PopOldest removes and returns the oldest line. The ring must not be
// empty.
func (r *lineRing) PopOldest() logLine {
	l := r.buf[r.start]
	r.buf[r.start] = logLine{}
	r.start = (r.start + 1) % len(r.buf)
	r.n--
	return l
}

// Push adds a line, dropping the oldest if the ring is full, and returns
// the new line's sequence number.
func (r *lineRing) Push(l logLine) uint64 {
	if r.Full() {
		r.PopOldest()
	}
	r.buf[(r.start+r.n)%len(r.buf)] = l
	r.n++
	seq := r.next
	r.next++
	return seq
}

func (v *logsView) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case logLinesMsg:
		if msg.view != v.id {
			return nil
		}
		v.append(msg.lines)
		if !msg.end {
			return v.wait()
		}
		v.ended = true
		if msg.err != nil {
			v.errText = msg.reason
			return ui.Error("logs " + v.name + ": " + msg.reason)
		}
		return nil
	case tea.KeyPressMsg:
		if v.searching {
			return v.updateSearch(msg)
		}
		return v.handleKey(msg)
	case tea.PasteMsg:
		if v.searching {
			return v.updateSearch(msg)
		}
	case tea.BackgroundColorMsg:
		// The palette changed; the search input copied the old one.
		components.StyleInput(&v.input)
	default:
		if v.searching {
			return v.updateSearch(msg)
		}
	}
	return nil
}

func (v *logsView) handleKey(msg tea.KeyPressMsg) tea.Cmd {
	switch {
	case key.Matches(msg, keys.Logs.Search):
		v.anchor = v.newestShownSeq()
		v.searching = true
		v.input.SetValue(v.search)
		v.input.CursorEnd()
		v.layout()
		return v.input.Focus()
	case key.Matches(msg, keys.Logs.Follow):
		v.follow = true
		v.pager.GotoBottom()
		return nil
	case v.searchActive() && key.Matches(msg, keys.Logs.Next):
		return v.moveMatch(1)
	case v.searchActive() && key.Matches(msg, keys.Logs.Prev):
		return v.moveMatch(-1)
	case v.searchActive() && key.Matches(msg, keys.Logs.MatchesOnly):
		v.toggleMatchesOnly()
		return nil
	case v.ended && key.Matches(msg, keys.Logs.Reopen):
		return v.reopen()
	}
	if v.pager.Update(msg) {
		// Scrolling away from the newest line pauses auto-follow; coming
		// back to it (with G, or by scrolling down) resumes it.
		v.follow = v.pager.AtBottom()
	}
	return nil
}

// updateSearch handles a message while the search input is focused: Enter
// keeps the search and closes the input, Esc clears the search, and
// anything else edits it (the shown lines follow as it is typed).
func (v *logsView) updateSearch(msg tea.Msg) tea.Cmd {
	if kmsg, ok := msg.(tea.KeyPressMsg); ok {
		switch {
		case key.Matches(kmsg, keys.Input.Submit):
			v.stopSearching(false)
			return nil
		case key.Matches(kmsg, keys.Input.Cancel):
			v.stopSearching(true)
			return nil
		}
	}
	var cmd tea.Cmd
	v.input, cmd = components.UpdateInput(v.input, msg)
	v.setSearch(v.input.Value())
	return cmd
}

func (v *logsView) stopSearching(clear bool) {
	v.searching = false
	v.input.Blur()
	if clear {
		v.input.Reset()
		v.setSearch("")
	} else {
		v.setSearch(strings.TrimSpace(v.search))
	}
	v.layout()
}

// setSearch applies a search and recomputes the matching lines. The current
// match becomes the newest match at or above the anchor (the oldest if there
// is none), and the view scrolls to show it if it is off screen.
func (v *logsView) setSearch(s string) {
	if s == v.search {
		return
	}
	// The line at the top of a narrowed window, to keep the reader's place
	// when the narrowing ends.
	var topSeq uint64
	keepTop := v.narrowed() && !v.follow && v.shownLen() > 0
	if keepTop {
		topSeq = v.shownSeq(min(v.pager.Top(), v.shownLen()-1))
	}
	v.search = s
	v.needle = searchNeedle(s)
	v.matches = v.matches[:0:0]
	v.hasCur = false
	if v.needle == "" {
		v.matchesOnly = false
	} else {
		first := v.lines.First()
		for i := range v.lines.Len() {
			if strings.Contains(v.lines.At(i).searchText(), v.needle) {
				v.matches = append(v.matches, first+uint64(i))
			}
		}
	}
	if len(v.matches) > 0 {
		// The newest match at or above the anchor, else the oldest.
		n := sort.Search(len(v.matches), func(i int) bool { return v.matches[i] > v.anchor })
		v.cur, v.hasCur = v.matches[max(n-1, 0)], true
	}
	v.pager.SetTotal(v.shownLen())
	if keepTop && !v.narrowed() && topSeq >= v.lines.First() {
		v.pager.GotoTop()
		v.pager.ScrollBy(int(topSeq - v.lines.First()))
	}
	if v.follow {
		v.pager.GotoBottom()
	}
	v.showCur()
	if !v.hasCur {
		v.follow = v.pager.AtBottom()
	}
}

// moveMatch makes the match delta positions after the current one (-1 for
// the one before) the current match, wrapping at either end, and shows it.
// The wrap is reported in the status area.
func (v *logsView) moveMatch(delta int) tea.Cmd {
	if !v.hasCur {
		return nil
	}
	i := v.curPos() + delta
	var note string
	switch {
	case i >= len(v.matches):
		i, note = 0, "search wrapped to the oldest match"
	case i < 0:
		i, note = len(v.matches)-1, "search wrapped to the newest match"
	}
	v.cur = v.matches[i]
	v.showCur()
	if note == "" {
		return nil
	}
	return ui.Info(note)
}

// toggleMatchesOnly switches between every line and only the matching ones,
// keeping the current match shown.
func (v *logsView) toggleMatchesOnly() {
	v.matchesOnly = !v.matchesOnly
	v.pager.SetTotal(v.shownLen())
	if v.follow {
		v.pager.GotoBottom()
	}
	v.showCur()
	if !v.hasCur {
		v.follow = v.pager.AtBottom()
	}
}

// curPos returns the index of the current match in matches. It requires
// hasCur.
func (v *logsView) curPos() int {
	i, _ := slices.BinarySearch(v.matches, v.cur)
	return i
}

// showCur scrolls to the current match if it is off screen, and then sets
// following to whether the newest line is shown.
func (v *logsView) showCur() {
	if !v.hasCur {
		return
	}
	i := int(v.cur - v.lines.First())
	if v.narrowed() {
		i = v.curPos()
	}
	v.pager.ShowLine(i)
	v.follow = v.pager.AtBottom()
}

// newestShownSeq returns the sequence number of the last line shown, or of
// the newest line while following. With no lines it is 0.
func (v *logsView) newestShownSeq() uint64 {
	n := v.shownLen()
	if n == 0 {
		return 0
	}
	if v.follow {
		return v.lines.First() + uint64(v.lines.Len()) - 1
	}
	_, last, _ := v.pager.Visible()
	return v.shownSeq(min(max(last, 1), n) - 1)
}

// searchActive reports whether a search is applied: its matches are
// highlighted and n, N and f work.
func (v *logsView) searchActive() bool { return v.needle != "" }

// narrowed reports whether only the matching lines are shown.
func (v *logsView) narrowed() bool { return v.searchActive() && v.matchesOnly }

// shownLen returns the number of lines shown: all kept lines, or those
// matching the search in matches-only mode.
func (v *logsView) shownLen() int {
	if v.narrowed() {
		return len(v.matches)
	}
	return v.lines.Len()
}

// shownSeq returns the sequence number of the i-th shown line.
func (v *logsView) shownSeq(i int) uint64 {
	if v.narrowed() {
		return v.matches[i]
	}
	return v.lines.First() + uint64(i)
}

// shownLine returns the i-th shown line.
func (v *logsView) shownLine(i int) logLine {
	if v.narrowed() {
		return v.lines.BySeq(v.matches[i])
	}
	return v.lines.At(i)
}

// shown returns the text of the i-th shown line.
func (v *logsView) shown(i int) string { return v.shownLine(i).text }

// shownStyled returns the text of the i-th shown line and the spans that
// style it: its timestamp, level and search matches. They are computed
// here, when the line is drawn, so only the visible lines are scanned and
// kept lines hold no extra memory.
func (v *logsView) shownStyled(i int) (string, []components.Span) {
	l := v.shownLine(i)
	current := v.hasCur && v.shownSeq(i) == v.cur
	return l.text, logLineSpans(l, v.needle, current)
}

// append adds lines, dropping the oldest beyond the caps. While following,
// the view stays on the newest line; otherwise it stays on the lines the
// user is looking at.
func (v *logsView) append(lines []rawLine) {
	droppedShown := 0
	widthGone := false
	dropOldest := func() {
		oldest := v.lines.First()
		wasMatch := len(v.matches) > 0 && v.matches[0] == oldest
		if wasMatch {
			v.matches = v.matches[1:]
			if v.hasCur && v.cur == oldest {
				// The current match was the oldest: the next one takes over.
				v.cur, v.hasCur = 0, len(v.matches) > 0
				if v.hasCur {
					v.cur = v.matches[0]
				}
			}
		}
		if !v.narrowed() || wasMatch {
			droppedShown++
		}
		l := v.lines.PopOldest()
		v.bytes -= l.size()
		widthGone = widthGone || l.width >= v.contentWidth
	}
	for _, raw := range lines {
		l := newLogLine(raw.text)
		l.time = raw.time
		for v.lines.Len() > 0 && (v.lines.Full() || v.bytes+l.size() > v.cfg.maxBytes) {
			dropOldest()
		}
		seq := v.lines.Push(l)
		v.bytes += l.size()
		if v.searchActive() && strings.Contains(l.searchText(), v.needle) {
			v.matches = append(v.matches, seq)
			if !v.hasCur {
				// The first match becomes current; the view does not scroll
				// for it.
				v.cur, v.hasCur = seq, true
			}
		}
		v.contentWidth = max(v.contentWidth, l.width)
	}
	if widthGone {
		// The widest line may have been dropped.
		v.contentWidth = 0
		for i := range v.lines.Len() {
			v.contentWidth = max(v.contentWidth, v.lines.At(i).width)
		}
	}
	v.pager.SetContentWidth(v.contentWidth)
	if v.follow {
		v.pager.SetTotal(v.shownLen())
		v.pager.GotoBottom()
		return
	}
	// Shift before updating the total, so the clamp does not move the
	// window first.
	v.pager.ScrollBy(-droppedShown)
	v.pager.SetTotal(v.shownLen())
}

func (v *logsView) View() string {
	if v.width <= 0 || v.height <= 0 {
		return ""
	}
	var body string
	if v.shownLen() == 0 {
		var msg string
		switch {
		case v.narrowed():
			msg = "No lines match " + components.Quote(v.search) + "."
		case v.errText != "":
			msg = "Could not read the logs of " + v.name + ": " + v.errText
		case v.ended:
			msg = "No log output."
		default:
			msg = "Waiting for log output…"
		}
		h := v.pager.Height()
		msg = components.Styles.Empty.Render(components.Truncate(components.Clean(msg), v.width))
		body = lipgloss.Place(v.width, h, lipgloss.Center, lipgloss.Center, msg)
		if h == 0 {
			body = ""
		}
	} else {
		body = v.pager.ViewStyled(v.shownStyled)
	}
	if !v.searching {
		return body
	}
	input := components.Fit(v.input.View(), v.width)
	if body == "" {
		return input
	}
	return body + "\n" + input
}

// layout sizes the pager: the whole view, minus the search input line
// while it is open.
func (v *logsView) layout() {
	h := v.height
	if v.searching {
		h--
	}
	v.pager.SetSize(v.width, max(h, 0))
	v.input.SetWidth(max(v.width-2, 1))
	if v.follow {
		v.pager.GotoBottom()
	}
}

func (v *logsView) SetSize(w, h int) {
	v.width, v.height = max(w, 0), max(h, 0)
	v.layout()
}

var (
	_ ui.Scroller = (*logsView)(nil)
	_ ui.Wheeler  = (*logsView)(nil)
	_ ui.Seeker   = (*logsView)(nil)
)

// Wheel scrolls three lines per vertical wheel step and sideways as the
// left and right keys do (ui.Wheeler). Like the scrolling keys, it then
// sets following to whether the newest line is shown: scrolling away from it
// pauses following and scrolling back to it resumes it. It does nothing
// while the search input is focused.
func (v *logsView) Wheel(dy, dx int) {
	if v.searching {
		return
	}
	v.pager.Wheel(dy, dx)
	v.follow = v.pager.AtBottom()
}

// Seek scrolls to fraction f of the shown lines (ui.Seeker): 0 shows the
// oldest kept line and 1 the newest. Like Wheel, it then sets following to
// whether the newest line is shown, so 1 resumes following and 0 pauses it
// unless every line fits the window. It does nothing while the search input
// is focused.
func (v *logsView) Seek(f float64) {
	if v.searching {
		return
	}
	v.pager.Seek(f)
	v.follow = v.pager.AtBottom()
}

// ScrollPosition reports the shown window of lines (see ui.Scroller). In
// matches-only mode it counts the matching lines only, since those are the
// lines the pager holds.
func (v *logsView) ScrollPosition() (first, last, total int, ok bool) {
	if v.width <= 0 || v.pager.Height() <= 0 || v.shownLen() == 0 {
		return 0, 0, 0, false
	}
	first, last, total = v.pager.Visible()
	return first, last, total, true
}

func (v *logsView) Crumbs() []string { return []string{v.name, "logs"} }

func (v *logsView) Indicators() []string {
	var ind []string
	switch {
	case v.ended:
		ind = append(ind, "ended")
	case v.follow:
		ind = append(ind, "following")
	default:
		ind = append(ind, "paused")
	}
	if strings.TrimSpace(v.search) != "" {
		pill := "/" + v.search
		if v.searchActive() {
			if v.hasCur {
				pill += fmt.Sprintf(" %d/%d", v.curPos()+1, len(v.matches))
			} else {
				pill += " no match"
			}
		}
		ind = append(ind, pill)
		if v.narrowed() {
			ind = append(ind, "matches only")
		}
	}
	return ind
}

func (v *logsView) KeyHelp() []key.Binding {
	if v.ended {
		return []key.Binding{keys.Logs.Reopen, keys.Logs.Follow, keys.Logs.Search, keys.Pager.Up, keys.Pager.Down,
			keys.Pager.PageUp, keys.Pager.PageDown, keys.Pager.Top, keys.Pager.Left, keys.Pager.Right}
	}
	return []key.Binding{keys.Logs.Follow, keys.Logs.Search, keys.Pager.Up, keys.Pager.Down,
		keys.Pager.PageUp, keys.Pager.PageDown, keys.Pager.Top, keys.Pager.Left, keys.Pager.Right}
}

func (v *logsView) InputFocused() bool { return v.searching }

// Back clears an applied search; with none, the view is popped.
func (v *logsView) Back() bool {
	if v.search == "" {
		return false
	}
	v.input.Reset()
	v.setSearch("")
	return true
}

// reopen starts a new stream after the previous one ended, for example
// because the container was restarted. The kept lines are replaced by the
// new stream's backlog, which includes the previous output, so nothing is
// shown twice; the search is kept.
func (v *logsView) reopen() tea.Cmd {
	v.cancel() // the ended stream's context
	v.ctx, v.cancel = context.WithCancel(context.Background())
	v.batches = make(chan logLinesMsg)
	v.done = make(chan struct{})
	v.lines = newLineRing(v.cfg.maxLines)
	v.bytes, v.contentWidth = 0, 0
	v.matches = v.matches[:0:0]
	v.cur, v.hasCur = 0, false
	v.ended, v.errText = false, ""
	v.follow = true
	v.pager.SetContentWidth(0)
	v.pager.SetTotal(0)
	v.pager.GotoBottom()
	return v.Init()
}

// Close stops the stream. Its goroutines exit promptly afterwards.
func (v *logsView) Close() { v.cancel() }

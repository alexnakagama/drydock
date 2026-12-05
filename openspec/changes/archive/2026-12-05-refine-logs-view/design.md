# Design

## Context

See proposal.md for the motivation and the specs for the required behavior. These parts of the current code shape the approach:

- `internal/ui/views/logs.go`: lines live in a `lineRing` (at most 10 000, numbered by an increasing sequence number) with a byte cap. The search keeps `matches []uint64` (the sequence numbers of matching kept lines), and the pager holds either every line or only the matches (`shownLen`/`shownLine`). `append` keeps the matches up to date and shifts the window by the lines dropped from the front. `follow` is set to `pager.AtBottom()` after every scroll.
- `internal/ui/components/pager.go`: a window of `height` lines starting at `top`, with sideways scrolling `left`. `ViewStyled` renders each line with `RenderSpans` and cuts it with `ansi.Cut`, which keeps the styling that started left of the cut. The pager does not own the lines. It only knows how many there are and how wide the widest is.
- `internal/ui/views/logs_spans.go`: the spans of a line (timestamp, level, matches) are computed at draw time, for visible lines only, over the line's plain text.
- `views.Prefs` is shared through the views and saved with `p.save()`. The containers view creates logs views through the `newLogs` closure (`containers.go:316`), which does not pass the prefs today.
- The engine adds a timestamp to the start of each log message when `timestamps=true` is requested, in the daemon's fixed-width layout `2006-01-02T15:04:05.000000000Z07:00` (`jsonmessage.RFC3339NanoFixed`: always nine fractional digits; UTC, so it ends in `Z`), then a space. It does this for TTY and non-TTY containers.

## Goals / Non-Goals

**Goals:**
- Keep the stream, the caps and the batching exactly as they are. The new modes change only how kept lines are drawn and how the window moves.
- Draw cost stays proportional to the window, not to the number of kept lines, in every mode. Building an index over all lines on every append or resize is not allowed.
- All text shown is still exactly the cleaned line text. Wrapping and the timestamp column only cut text or add a prefix (the "Content coloring keeps text unchanged" requirement).

**Non-Goals:**
- Word-aware wrapping (breaking at spaces) and indenting continuation rows.
- Wrapping in the inspect view. The pager's wrap mode is generic, but only the logs view turns it on in this change.
- Showing timestamps in local time, or as relative times.

## Decisions

### 1. Read engine timestamps always and strip them on arrival

`docker.LogsOptions` gains `Timestamps bool`, which the SDK maps to `client.ContainerLogsOptions.Timestamps`. The logs view always sets it.

The `lineWriter` tracks whether the pending bytes start a new line. `Write` receives arbitrary chunks (raw `io.Copy` reads for TTY containers), so a read can end in the middle of the prefix. While a line's prefix is undecided, the writer only buffers. It decides once the pending line holds 31 bytes (the fixed prefix's 30 bytes and the space), or a newline arrives, or `Flush` runs, whichever comes first, and always before `splitLong` cuts anything. The decision accepts only the engine's exact shape: `\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}\.\d{9}Z ` checked byte by byte, then `time.Parse` with the fixed layout. If it is accepted, the prefix is stripped and the time is kept as Unix nanoseconds. Otherwise the line keeps its full text and time 0. Checking the exact nine-digit `Z` form keeps an application's own leading RFC 3339 timestamp, which almost never has nine fractional digits, in the text if an engine ignores the option. Chunks that `splitLong` cuts from a long line are continuations: they get time 0 (blank column) and nothing is parsed from them.

The channel and `logLinesMsg` carry `rawLine{text string; time int64}` instead of `string`. `logLine` gains `time int64`, which adds 8 bytes per line and nothing to `size()`.

*Alternative:* reopen the stream with or without timestamps when `t` is pressed. Rejected: it reloads only the last 1000 lines, so a paused view would lose its place and any older lines, and it costs an engine round trip per toggle. The spec requires that toggling not reopen the stream.

*Alternative:* keep the timestamp inside the text and hide it when drawing. Rejected: search, width and level detection would all have to skip it.

### 2. The timestamp column is a drawing-time prefix

When timestamps are on, `shownStyled` returns `prefix + text`, where `prefix` is the 24-character time (`2006-01-02T15:04:05.000Z`, from `time.Unix(0, t).UTC()`) plus one space, or 25 spaces for time 0. The spans are shifted by `len(prefix)`, and a `KindLogTime` span covering the time comes first. The level and timestamp scanners still run on the original text, so an application's own leading timestamp is still dimmed. Search spans are computed on the original text, so the column can never match.

The content width is `maxTextWidth + 25` while timestamps are on. `contentWidth` keeps tracking the text alone, and the column is added when it is passed to the pager, so toggling never rescans.

### 3. Search keeps every line and tracks the current match by sequence number

`matches` keeps its meaning. The pager's line list depends on a new `matchesOnly bool`. When it is false, the pager holds every kept line even while a search is applied, and `shownLen`/`shownLine` use `searchActive() && matchesOnly` where they use `searchActive()` today. The `append` drop logic follows the same condition, so the window shift stays correct in both modes.

Dropping is split into two separate jobs. `dropOldest` always pops `matches[0]` when it equals the dropped sequence number, in both modes, and updates `cur` (below). Only the count of dropped *shown* lines, used to shift the window, depends on the mode. In full mode every dropped line counts. In matches-only mode only a dropped match counts. If the condition were applied to both jobs, a search in full mode would never trim `matches`, and `lines.BySeq` would index dropped lines.

Every place that uses `searchActive()` is checked for which meaning it needs. "A search is applied" stays `searchActive()`: highlights, the pill, `n`/`N`/`f` being enabled, and `Back`. "Lines are narrowed" becomes `searchActive() && matchesOnly`: `shownLen`, `shownLine`, the dropped-shown count, the paused counter, and the `No lines match …` message in `View()`, so a full-mode search with no lines yet still says `Waiting for log output…`. `setSearch` turns `matchesOnly` off whenever the needle becomes empty, whether by Esc, an empty Enter, or erasing the input while typing.

The current match is `cur uint64` with `hasCur bool`:
- **Anchor**: when `/` opens the input, the view records `anchor`, the sequence number of the last shown line, or the newest line while following. Every `setSearch` sets `cur` to the newest match whose sequence number is at most `anchor`, found by binary search in `matches` because they are sorted. If there is none, `cur` is the oldest match.
- **`n`/`N`**: they move by one position in `matches`. At either end they wrap and return an informational status through a new exported `ui.Info(text)` command (the root already has `statusInfo`, used today only by the root itself) ("search wrapped to the oldest match" or "…newest match").
- **Dropping**: in `append`, when `matches[0]` is dropped and it equals `cur`, `cur` becomes the new `matches[0]`, or `hasCur` becomes false.
- **First match arriving**: in `append`, when a match is added while `!hasCur`, it becomes `cur`. The view does not scroll for it: following continues, and a paused window stays where it is.
- **Reopen**: `reopen` keeps the search and clears `matches`, `cur`/`hasCur` and the paused counter. The new stream's matches then pick a current match by the rule above.
- **Header position**: `<current>/<total>` is the index of `cur` in `matches`, found by binary search, plus one, over `len(matches)`.
- **Showing a match**: it converts `cur` to its index among the shown lines: `cur - lines.First()` in full mode, or its index in `matches` in matches-only mode. If that line is not visible, the pager calls `ShowLine(i)`, which puts the line about a third of the way down the window, clamped. Then `follow = pager.AtBottom()`. `ShowLine` is added to the pager with the search (task 3.2) for line mode, and wrap mode extends it (task 4.2).

Matches get a new span kind, `KindMatchCurrent` in `components/spans.go` with its own case in `SpanKind.style()`, used for the occurrences on the line `cur` (a per-line flag passed to `logLineSpans`). `Styles.SearchMatchCurrent` is the match style with `Reverse(true)` added, so it differs from other matches with or without color.

*Alternative:* the current match is an occurrence within a line rather than a line. Rejected: the specs talk about lines, `n` would then need a cursor inside a line, and the scenarios gain nothing from it.

### 4. Wrap mode in the pager, addressed by (line, row)

`Pager` gains `SetWrap(rows func(i int) int)` (nil turns wrap off) and keeps `topRow`, the first visible row within line `top`. `rows(i)` returns the number of screen rows line `i` takes at the current width, always at least 1. In wrap mode:

- `ScrollBy(n)`, page keys and `Wheel(dy, _)` move by rows, walking line by line with `rows(i)`. Sideways keys and `dx` do nothing.
- `AtBottom` walks forward from `(top, topRow)` and stops after `height` rows. `GotoBottom` walks back from the last line until `height` rows are filled. Both cost O(height).
- `Seek(f)`: `f >= 1` is `GotoBottom`. Otherwise it is line `round(f × (total-1))` at row 0, then clamped to the bottom position. Seeking by lines matches the line-based scrollbar.
- `Visible()` applies the spec's rule ("Scroll position in wrapped logs"): the first line whose first row is shown, and the last line whose last row is shown. When no line is shown whole, it reports the top line for both.
- `ShiftLines(n)` is a new method for `append`. It moves `top` by whole lines and keeps `topRow`, or resets it to 0 when the top line itself was dropped. In non-wrap mode it is `ScrollBy`.
- `SetSize` keeps `top` and clamps `topRow` to `rows(top)-1`. Turning wrap on or off keeps `top` with `topRow = 0`, or calls `GotoBottom` while following.
- **Clamp**: in wrap mode the line-based `maxTop()` (`total - height`) is wrong when lines take several rows: 3 lines of 30 rows in a 20-row window give `maxTop = 0`. `clamp()` therefore branches. In wrap mode the maximum position is the one `GotoBottom` computes, and `(top, topRow)` is clamped to it in (line, row) order. `SetTotal`, `SetContentWidth`, `SetSize` and `ShiftLines` all end in this clamp. The bottom position is computed by a backward walk of O(height) rows, only when the clamp may need it, i.e. when fewer than `height` rows lie below `(top, topRow)`.
- **Sideways state**: `SetWrap` sets `left = 0`. `render` ignores `left` in wrap mode, so no stale sideways offset can cut wrapped rows.
- **Following after a resize**: widening the terminal, or turning wrap or timestamps on or off, can bring the bottom into view on its own. The logs view re-derives `follow = pager.AtBottom()` after every `SetSize`, `SetWrap` and column toggle, as it does after scroll keys, and resets the paused counter when that makes it true.

Rows come from a shared helper, `components.WrapBreaks(text string, width int) []int`. It walks grapheme clusters with the same width function the `ansi` package uses for `StringWidth` and `Cut`, and returns the cell offset where each row starts. A cluster that would cross the row's right edge starts the next row. A row always holds at least one cluster, so a cluster wider than the whole row (a 2-cell character at width 1) gets a row of its own. That row is wider than the window, and `Fit` cuts it when it is drawn, as a too-wide line is cut today. Rendering a wrapped line cuts the styled string with `ansi.Cut(styled, b[k], b[k+1])` for each row. The breaks fall between clusters, so a cut never splits a character, and styling carries across rows as it does for sideways cuts today.

`rows(i)` in the logs view has a fast path: a line whose display width fits the window takes 1 row. A wider line that is all ASCII (every byte below 0x80, recorded as `ascii bool` in `logLine` when it is built) takes `ceil(width / w)` rows, since every character is one cell. Any other line calls `len(WrapBreaks(...))`. Comparing the width with the rune count would not be safe: a wide rune next to a zero-width one (`⚠️`, or `世` plus a combining mark) gives equal counts while a cluster can still be pushed to the next row. The timestamp column's width is added to each line's width while it is shown.

*Alternative:* the view expands lines into a slice of rows and the pager stays line-based. Rejected: up to 10 000 lines of up to 16 KiB each would be re-expanded on every append and resize, and the line-based position and scrollbar would be lost.

*Alternative:* a prefix-sum index of rows per line. Rejected: it must be rebuilt on every resize and shifted on every drop, and the O(height) walks are enough for every operation.

### 5. New-lines counter

The view keeps `pausedAt`, the sequence number the next line had when following was paused, set by `setFollow(false)` and ignored while following. `newWhilePaused()` derives the count from it: the lines that arrived since (`lines.next - pausedAt`), or in matches-only mode the matches at or above `pausedAt` (a binary search). Deriving it, instead of counting in `append`, keeps it right when matches-only mode is toggled or lines are dropped while paused. `Indicators()` renders `paused · <n> new` when it is above zero and the stream is open; `ended` takes over. Every place that changes `follow` goes through `setFollow`, so following again forgets the count.

### 6. Keys, help, footer, menu

`keys.Logs` gains `Next` (`n`, "next match"), `Prev` (`N`, "previous match"), `MatchesOnly` (`f`, "matches only"), `Wrap` (`w`, "wrap") and `Timestamps` (`t`, "timestamps"). `MatchesOnly`, `Wrap` and `Timestamps` are added to `toggleBindings()`, so the help overlay lists them under `Toggles`. `KeyHelp()` order: (`Reopen` when ended), `Follow`, `Search`, `Next`, `Prev`, `MatchesOnly`, `Wrap`, `Timestamps`, then the pager keys. `Next`, `Prev` and `MatchesOnly` are disabled copies while no search is applied, and `Left`/`Right` are disabled copies while wrapping. The footer already hides disabled bindings, the help overlay dims them, and the menu leaves them out, so the existing machinery gives the specified behavior. `t` is also the containers view's stats key. Keys are per view and the logs view never sees `Containers.Stats`, so they do not clash. The key tests that check each keymap for duplicates and reserved global keys cover `n`, `N`, `f`, `w` and `t`.

### 7. Remembered wrap and timestamps

`prefs.Settings` gains `LogsWrap` and `LogsTimestamps` (zero value = off = default). The file gains a `logs` group with `wrap` and `timestamps` booleans under format version 1, decoded like the other groups (a missing or mistyped value means the default). `views.Prefs` gains the same two fields. `newLogs` passes `v.prefs` to `newLogsView`. The logs view reads `prefs.LogsWrap`/`LogsTimestamps` in `SetSize` and at the start of `Update`, and applies any change, so a toggle in one logs view reaches another one on the stack when it is next shown. `w`/`t` flip the pref and return `prefs.save()`.

## Risks / Trade-offs

- [Partial messages over 16 KiB: the engine prefixes each partial message with its own timestamp, so a second timestamp can appear in the middle of a long line] → Only a timestamp at the start of a line is parsed, so a mid-line one stays visible as text. This is rare, and it is shown, not lost. A test with the fake engine documents it. This rests on how the daemon is understood to behave; task 7.2 checks it against a real engine.
- [An engine or log driver that ignores `timestamps`] → Lines that do not start with the exact nine-digit `Z` form keep their text and time 0, so the column is blank and nothing else changes. Residual risk: if such an engine runs an application that itself prints that exact form at the start of its lines, that timestamp moves into the column and disappears from the text while the column is off. This needs the engine to ignore the option and the application to use the daemon's own layout, so it is accepted.
- [A prefix split across reads] → The writer buffers until the prefix can be decided (§1). A test feeds the writer one byte at a time.
- [`WrapBreaks` disagreeing with the terminal on a cluster's width] → It uses the same width function as `ansi.StringWidth`/`ansi.Cut`, which already decide every cut and width in the app. A table test covers CJK, emoji with ZWJ, combining marks and U+FFFD.
- [Wrap-mode scrolling cost with many very long lines] → Each step is O(rows walked). The slow path of `rows(i)` runs only for lines with wide or zero-width characters that are wider than the window. A benchmark with a window of such lines bounds a page-down render.
- [The wrapped position fallback] → When no line is shown whole and the top line is the newest, the position reads `N-N/N · 100%` while the view may still be paused above that line's last row. This only happens with one line taller than the window, and the header still shows `paused`.
- [Changing what `/` does surprises existing users] → Matches-only mode is one key away and named in the footer and menu. The README explains the change.
- [Golden snapshots] → The only logs golden (`views/testdata/logs_80x12.golden`) has no search applied, and timestamps and wrap are off by default, so it should not change. Any golden that does change is reviewed before it is regenerated.

## Migration Plan

No data migration. Old settings files have no `logs` group, so both settings read as off. Older drydock versions ignore the new group. Rollback is reverting the change.

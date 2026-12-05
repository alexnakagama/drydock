# Proposal

## Why

The logs view is the screen people spend the most time in, and it has changed least since the first release. The list views gained styling, stats meters, bulk marks, a detail pane, mouse support and an action menu. The logs view only gained coloring. Four gaps remain:

- A search (`/`) hides every line that does not match, so the lines around an error disappear just when they are needed.
- Long lines (JSON, stack traces) are cut at the right edge and have to be read by scrolling sideways eight cells at a time.
- There is no way to see when a line was written unless the application prints its own timestamp.
- While following is paused, nothing says that new output arrived.

## What Changes

- **Search highlights in place**: `/` no longer narrows the view. Every line stays shown, every match is highlighted as now, and the view moves to the *current match*, which gets a stronger highlight. `n` moves to the next (newer) match and `N` to the previous (older) one, wrapping around at either end with a status message. The header pill reads `/<text> <current>/<total>`, for example `/error 3/17`, or `/<text> no match`.
- **Matches only (`f`)**: the old narrowing behavior stays available as a toggle that applies while a search is applied. Clearing the search turns it off.
- **Wrap (`w`)**: a toggle that wraps long lines onto as many screen rows as they need, instead of cutting them at the right edge. While it is on, sideways scrolling is off. The wrapped text is exactly the line's text, split at cell boundaries.
- **Timestamps (`t`)**: a toggle that shows the time the engine received each line, in a dimmed column at the start of each line, as `2026-11-28T10:15:02.123Z` (UTC, milliseconds). The engine's timestamps are always read with the logs, so the toggle needs no new stream and works on output already shown. Search does not look in this column.
- **New lines while paused**: while following is paused, the header pill reads `paused · <n> new`, counting the lines that arrived since following stopped (only matching lines in matches-only mode). It disappears when following resumes.
- **Remembered**: wrap and timestamps are saved with the other remembered settings, both off by default. The search and matches-only mode are not saved.
- **Keys everywhere they are listed**: the new keys are in the footer (in priority order), the help overlay (`n`, `N` under `Logs`; `w`, `t`, `f` under `Toggles`), and the action menu (only when they apply). The mouse wheel and scrollbar keep working in wrap mode.
- Unchanged: the logs stream, its caps (1000-line backlog, 10 000 kept lines, 32 MiB), reopening with `r`, `G` to follow, Esc clearing the search first, line coloring, and how the logs view is opened.

Out of scope, possibly later changes: combined logs for a Compose project; choosing how far back to read (`--since`, a larger backlog); regular-expression search; local-time timestamps; copying lines to the clipboard; saving logs to a file.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `container-management`: the "Container logs" requirement now describes search that highlights in place, and new requirements cover moving between matches, matches-only mode, wrapping, engine timestamps and the new-lines count while paused.
- `tui-navigation`: the help overlay's logs scenario, the logs scroll position and the frame scrollbar while searching, the highlighted-match requirement (current match), and the "Content coloring keeps text unchanged" requirement for wrapping.
- `action-menu`: the logs view's menu entries.
- `saved-preferences`: wrap and timestamps become remembered settings, off by default.
- `mouse-input`: the wheel requirement for the logs and inspect views points to a new requirement: in wrap mode, wheel steps scroll screen rows and sideways steps do nothing.

## Impact

- `internal/docker`: `LogsOptions` gains `Timestamps`, passed to the SDK. The fake engine records a time for each log entry and prefixes it when asked, in the daemon's fixed-width layout.
- `internal/ui/views/logs.go`: lines keep their engine time (an `int64`, not text). Search keeps every line shown and tracks the current match by sequence number. A matches-only flag reuses today's narrowing code path. Wrap and timestamps flags, and a count of lines added while paused, are added. `logs_spans.go` marks the occurrences on the current match's line with a new span kind.
- `internal/ui/components/pager.go`: an optional wrap mode, in which the window's top is a line and a row within it. Scrolling, page keys, wheel, `AtBottom`, `GotoBottom` and `Seek` work in rows, without a prefix-sum index. `Visible` still reports log lines, so the position text and the scrollbar keep counting lines.
- `internal/ui/components/spans.go` and `styles.go`: the `KindMatchCurrent` span kind, its `style()` case, and a style for it that is readable without color.
- `internal/ui/keys`: `Logs` gains `Next` (`n`), `Prev` (`N`), `MatchesOnly` (`f`), `Wrap` (`w`) and `Timestamps` (`t`). The last three are classified as toggles.
- `internal/prefs` and `views.Prefs`: `LogsWrap` and `LogsTimestamps`, stored as a `logs` group (`wrap`, `timestamps`) under format version 1. The containers view passes its `*Prefs` to the logs views it opens.
- README: the logs keys and the remembered-settings list.
- No new dependency.

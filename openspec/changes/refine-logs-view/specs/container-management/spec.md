# Spec Delta

## MODIFIED Requirements

### Requirement: Container logs
The containers view SHALL open a logs view for the selected container when the user presses `l`, showing recent output (stdout and stderr) and following new output live until the view is closed.

#### Scenario: Follow logs
- **WHEN** the user opens logs for `web` and `web` writes a new line
- **THEN** the new line appears at the bottom of the logs view without user action

#### Scenario: Initial backlog is bounded
- **WHEN** the user opens logs for a container with a very long history
- **THEN** only the most recent lines (at most 1000) are loaded initially

#### Scenario: Scrolling pauses auto-follow
- **WHEN** the user scrolls up in the logs view
- **THEN** the view stops auto-scrolling until the user returns to the bottom (with `G`)

#### Scenario: Search within logs
- **WHEN** the user presses `/` in the logs view and types `error`
- **THEN** every log line is still shown, each occurrence of `error` (case-insensitive) is highlighted, and the view shows the current match (see "Log search matches")

#### Scenario: Esc clears log search first
- **WHEN** a log search is active and the user presses Esc
- **THEN** the search is cleared and the logs view stays open, still streaming

#### Scenario: Closing logs stops streaming
- **WHEN** no log search is active and the user presses Esc in the logs view
- **THEN** drydock stops reading the container's log stream and returns to the containers view

## ADDED Requirements

### Requirement: Log search matches
While a log search is applied, the lines containing the search text (case-insensitively) SHALL be its matches, in line order, and one of them SHALL be the current match. Each time the search text changes, the current match SHALL be the newest match at or above the line that was last shown when the search input was opened (the newest line while following), or the oldest match if none is. If the current match is not on screen, the view SHALL scroll so that it is.

#### Scenario: Search while following
- **WHEN** the logs view is following in an area 20 lines tall, 500 lines are kept, lines 120, 300 and 495 contain `error`, and the user types `/error`
- **THEN** line 495 is the current match, the newest line is still shown, and the view is still following

#### Scenario: Newest match above the window
- **WHEN** the logs view is following in an area 20 lines tall, 500 lines are kept, only lines 120 and 300 contain `error`, and the user types `/error`
- **THEN** line 300 is the current match, the view scrolls up to show it, and following is paused

#### Scenario: Search while scrolled up
- **WHEN** the view shows lines 1 to 20 of 500, lines 50 and 300 contain `error`, and the user types `/error`
- **THEN** line 50 is the current match, the view scrolls to show it, and following stays paused

#### Scenario: Current match kept as lines arrive
- **WHEN** line 300 is the current match and new lines that contain the search text arrive
- **THEN** line 300 stays the current match and the match count grows

#### Scenario: First match arrives
- **WHEN** a search for `error` is applied with no match and a line containing `error` arrives
- **THEN** that line becomes the current match, the header shows `/error 1/1`, and the view does not scroll for it

#### Scenario: Current match dropped
- **WHEN** the current match is the oldest kept line and new output drops it from the kept lines
- **THEN** the oldest remaining match becomes the current match, or there is none if no match remains

### Requirement: Moving between log search matches
While a log search is applied and the search input is closed, `n` SHALL make the next newer match the current match and `N` the next older one, scrolling the view to show it. From the newest match `n` SHALL wrap to the oldest, and from the oldest `N` SHALL wrap to the newest, showing a status message that the search wrapped. Moving to a match that leaves the newest line off screen SHALL pause following.

#### Scenario: Next match
- **WHEN** the matches are lines 50, 120 and 300, line 50 is the current match, and the user presses `n`
- **THEN** line 120 is the current match and is shown

#### Scenario: Previous match
- **WHEN** line 120 is the current match and the user presses `N`
- **THEN** line 50 is the current match and is shown

#### Scenario: Wrap to the oldest match
- **WHEN** line 300 is the newest match and the current match, and the user presses `n`
- **THEN** line 50 is the current match, it is shown, and the status area says the search wrapped to the oldest match

#### Scenario: Moving pauses following
- **WHEN** the view is following, the current match is on screen, and the user presses `N` to move to a match above the window
- **THEN** that match is shown, the newest line is not, and the header shows the view as paused

#### Scenario: Without a search
- **WHEN** no log search is applied and the user presses `n` or `N`
- **THEN** nothing happens

### Requirement: Log search position in the header
While a log search is applied, the logs view's search pill SHALL read `/<text> <current>/<total>`, where `<total>` is the number of matching kept lines and `<current>` is the 1-based position of the current match among them, or `/<text> no match` when no kept line matches.

#### Scenario: Position shown
- **WHEN** a search for `error` has 17 matches and the third oldest is the current match
- **THEN** the header shows `/error 3/17`

#### Scenario: No match
- **WHEN** a search for `timeout` matches no kept line
- **THEN** the header shows `/timeout no match`, every line is still shown, and following is unchanged

### Requirement: Log matches-only mode
While a log search is applied, `f` SHALL toggle matches-only mode, in which only the matching lines are shown, as the logs search did before this change. In matches-only mode the header SHALL show a `matches only` pill, and the current match, `n` and `N` SHALL work as in the full view, and `No lines match "<text>".` SHALL be shown when nothing matches. Clearing the search SHALL turn matches-only mode off. Without a search, `f` SHALL do nothing.

#### Scenario: Narrow to matches
- **WHEN** a search for `error` matching 7 of 500 lines is applied and the user presses `f`
- **THEN** only the 7 matching lines are shown and the header shows a `matches only` pill

#### Scenario: Back to every line
- **WHEN** matches-only mode is on and the user presses `f`
- **THEN** all 500 lines are shown again, the current match is unchanged and shown

#### Scenario: Erasing the search text ends matches-only
- **WHEN** matches-only mode is on, the user reopens the search input with `/` and erases all its text
- **THEN** every line is shown, and matches-only mode is off when a new search is typed

#### Scenario: No lines yet in the full view
- **WHEN** a search is applied in the full view and no line has arrived yet
- **THEN** the view shows `Waiting for log output…`

#### Scenario: Clearing the search ends matches-only
- **WHEN** matches-only mode is on and the user presses Esc
- **THEN** the search is cleared, every line is shown, and a later search starts with matches-only mode off

### Requirement: Log line wrapping
The logs view SHALL toggle wrapping with `w`. While wrapping is on, a line wider than the content area SHALL be shown on as many screen rows as it needs, split at cell boundaries, so that the rows read in order are exactly the line's text; a wide character that does not fit at the end of a row SHALL start the next row. Sideways scrolling SHALL be off while wrapping is on. The setting SHALL apply to every logs view of the session.

#### Scenario: Long line wrapped
- **WHEN** wrapping is on, the content area is 80 cells wide, and a line is 200 cells wide
- **THEN** the line is shown on three rows of 80, 80 and 40 cells, and nothing is cut off

#### Scenario: Short lines unchanged
- **WHEN** wrapping is on and every line fits the content area
- **THEN** the view looks as it does with wrapping off

#### Scenario: No sideways scrolling
- **WHEN** wrapping is on and the user presses the right arrow key
- **THEN** nothing scrolls, the footer does not offer the sideways keys, and the help overlay lists them dimmed

#### Scenario: Scrolling by rows
- **WHEN** wrapping is on and the user presses the down arrow key
- **THEN** the view scrolls down by one screen row, which can be the middle of a wrapped line

#### Scenario: Toggling keeps the place
- **WHEN** wrapping is off, the view is paused with line 120 at the top, and the user presses `w`
- **THEN** line 120 is still the first line shown, starting with its first row

#### Scenario: Toggling while following
- **WHEN** the view is following and the user presses `w`
- **THEN** the newest line is still shown at the bottom and the view is still following

#### Scenario: Styling kept on wrapped rows
- **WHEN** wrapping is on and a search match or a level token is split across two rows
- **THEN** both parts keep their styling

### Requirement: Log timestamps
The logs view SHALL toggle a timestamp column with `t`. While it is on, each line SHALL start with the time the engine recorded for it, in UTC as `YYYY-MM-DDTHH:MM:SS.mmmZ`, dimmed, and one space. A line with no recorded time, or the continuation of a line split for length, SHALL start with blank space of the same width. Toggling SHALL not reopen the stream and SHALL apply to lines already shown, in every logs view of the session.

#### Scenario: Timestamps shown
- **WHEN** the engine recorded a line `GET /health 200` at 10:15:02.123456789 UTC on 2026-11-28 and the user presses `t`
- **THEN** the line reads `2026-11-28T10:15:02.123Z GET /health 200`, with the time dimmed

#### Scenario: Timestamps hidden by default
- **WHEN** the user opens a logs view and has never turned timestamps on
- **THEN** each line shows only the container's output, as before this change

#### Scenario: Application timestamp still dimmed
- **WHEN** timestamps are on and the container's own line starts with `[2026-11-28 10:15:02] started`
- **THEN** both the engine's time and `[2026-11-28 10:15:02]` are dimmed

#### Scenario: Output kept when toggling
- **WHEN** a logs view shows 300 lines and the user presses `t` twice
- **THEN** the same 300 lines are shown, and no line is read from the engine twice

### Requirement: Timestamp column and search
The timestamp column SHALL count as part of each line for its width, wrapping and sideways scrolling. A log search SHALL match only the container's text, never the column.

#### Scenario: Search ignores the column
- **WHEN** timestamps are on and the user searches for `2026-11-28`
- **THEN** only lines whose own text contains `2026-11-28` match

#### Scenario: Column wraps with the line
- **WHEN** timestamps and wrapping are on, the content area is 80 cells wide, and a line's own text is 70 cells wide
- **THEN** the line takes two rows: the 25-cell column and the first 55 cells of its text, then the remaining 15 cells

### Requirement: New log lines while paused
While following is paused and the stream is open, the logs view's state pill SHALL read `paused · <n> new`, where `<n>` is the number of lines shown in the view (only matching lines in matches-only mode) that arrived since following was paused, or `paused` when none arrived. The count SHALL reset when following resumes.

#### Scenario: Lines arrive while paused
- **WHEN** the user scrolls up in the logs view and 42 lines arrive
- **THEN** the header shows `paused · 42 new`

#### Scenario: Following resumes
- **WHEN** the header shows `paused · 42 new` and the user presses `G`
- **THEN** the newest line is shown and the header shows `following`

#### Scenario: Matches-only count
- **WHEN** matches-only mode is on, following is paused, and 10 lines arrive of which 2 match
- **THEN** the header shows `paused · 2 new`

#### Scenario: Stream ended
- **WHEN** the stream ends while following is paused
- **THEN** the header shows `ended`

# Spec Delta

## MODIFIED Requirements

### Requirement: Help overlay
The application SHALL show a help overlay listing the global keys and every key of the active view when the user presses `?`, and close it on `?` or Esc. Keys whose action does not apply to the current selection SHALL still be listed, visibly dimmed.

Each key SHALL be drawn as a keycap, as in the footer: the key's text padded by one cell on each side, on the keycap background. A dimmed key SHALL be drawn as a keycap too, on the keycap background, but in the muted color and not bold, with its description in the muted color too. Within one column of the overlay, the descriptions SHALL start at the same cell.

The keys SHALL be listed in sections, in this order: `Global` (the global keys); a section titled with the view's name holding the view's actions; `Toggles`, holding the keys that switch a mode of the view; `Marking`, holding the marking keys in views that support marking; and `Navigation`, holding the keys that move the selection or scroll. A section with no keys SHALL be left out. Within a section, keys SHALL keep the order in which the view reports them. The help of every list view (containers, images, volumes, projects, networks) SHALL list the list navigation keys (up, down, top, bottom, page up, page down) in its `Navigation` section.

The overlay's top edge SHALL carry the title `help` at its left. Its bottom edge SHALL carry the `?` and `esc` keycaps followed by `close` at its right. There SHALL be no separate close-hint line inside the overlay.

#### Scenario: Open help
- **WHEN** the user presses `?` in the images view
- **THEN** an overlay lists the global keybindings and the images view keybindings

#### Scenario: Close help
- **WHEN** the help overlay is open and the user presses `?` or Esc
- **THEN** the overlay closes and the images view is unchanged

#### Scenario: Inapplicable key is dimmed, not hidden
- **WHEN** a stopped container is selected and the user presses `?`
- **THEN** the overlay lists `x shell` dimmed alongside the other container keys, with `x` drawn on the keycap background in the muted color

#### Scenario: Keys as keycaps
- **WHEN** a running container is selected and the user presses `?`
- **THEN** `l` is drawn as a keycap on the keycap background, followed on the same line by `logs` in the description column

#### Scenario: Containers sections
- **WHEN** the user presses `?` in the containers view
- **THEN** the overlay shows the sections `Global`, `Containers`, `Toggles`, `Marking` and `Navigation`, with `a`, `t` and `o` under `Toggles`, `space` and `ctrl+a` under `Marking`, and `↑/k`, `↓/j`, `g`, `G`, `pgup` and `pgdn` under `Navigation`

#### Scenario: Logs sections
- **WHEN** the user presses `?` in a logs view
- **THEN** `/ search`, `n next match` and `N previous match` are listed under `Logs`; `G follow`, `f matches only`, `w wrap` and `t timestamps` under `Toggles`; the scrolling keys under `Navigation`; and there is no `Marking` section

#### Scenario: Logs keys that do not apply
- **WHEN** no log search is applied, wrapping is on, and the user presses `?` in a logs view
- **THEN** `n`, `N` and `f` are listed dimmed, and so are the sideways scrolling keys

#### Scenario: View with only navigation keys
- **WHEN** the user presses `?` in an inspect view
- **THEN** the overlay shows the `Global` and `Navigation` sections only

#### Scenario: Title and close hint on the border
- **WHEN** the help overlay is open
- **THEN** its top edge starts with `╭─ help `, its bottom edge ends with the `?` and `esc` keycaps and `close` before `─╯`, and no line inside the overlay reads `? or esc to close`

#### Scenario: No color
- **WHEN** the terminal shows no color and the help overlay is open
- **THEN** every key is still separated from its description by the keycap's padding, and every section title still sits on its rule

### Requirement: Highlighted log search matches
While a log search is active, the logs view SHALL highlight every occurrence of the search text on the shown lines, case-insensitively, with a highlight background and an underline, so matches are visible without color. A match's highlight SHALL take precedence over its timestamp or level color. The occurrences on the current match's line (see "Log search matches") SHALL be drawn with a stronger highlight than the others, distinct without color too.

#### Scenario: Every occurrence highlighted
- **WHEN** the user searches for `err` and a shown line reads `ERR: retry after err`
- **THEN** both `ERR` and `err` are highlighted

#### Scenario: Search clears the highlight
- **WHEN** the user clears the log search with Esc
- **THEN** no text in the logs view is highlighted as a match

#### Scenario: Highlight without color
- **WHEN** `NO_COLOR` is set, or the terminal supports text attributes but not color, and a log search is active
- **THEN** each match is still underlined

#### Scenario: Current match stands out
- **WHEN** a search for `err` is applied, and the current match and another matching line are both shown
- **THEN** the occurrences on the current match's line use the current-match highlight and those on the other line use the regular match highlight

#### Scenario: Current match without color
- **WHEN** `NO_COLOR` is set and a log search is applied
- **THEN** the occurrences on the current match's line are shown in reverse video as well as underlined, and other occurrences are underlined only

### Requirement: Content coloring keeps text unchanged
Coloring in the inspect and logs views SHALL only add styling. The characters shown, line widths, truncation, wrapping, horizontal scrolling and what search matches SHALL be identical to the uncolored output, on light and dark palettes and on terminals without color.

#### Scenario: Plain text identical
- **WHEN** the inspect or logs view is rendered and its styling is stripped
- **THEN** the result is identical to the same view rendered without content coloring

#### Scenario: Light palette
- **WHEN** the terminal reports a light background
- **THEN** inspect and log coloring uses the light palette's colors, and every colored token remains readable against the background

#### Scenario: Wrapped lines
- **WHEN** wrapping is on in the logs view and the view is rendered with its styling stripped
- **THEN** every row holds the same text as the same view rendered without content coloring

### Requirement: Scroll position in detail views
The logs and inspect views SHALL report which of their lines are shown, as `<first>-<last>/<total> · <percent>%`, where `<first>` and `<last>` are the 1-based numbers of the first and last lines shown, `<total>` is the number of lines the view has, and `<percent>` is `<last>` × 100 / `<total>` rounded down. It SHALL be shown where a list view's position is shown, and not at all while the view has no lines shown.

#### Scenario: Middle of an inspection
- **WHEN** the inspect view has 40 lines and shows lines 13 to 24
- **THEN** the position reads `13-24/40 · 60%`

#### Scenario: Everything fits
- **WHEN** the inspect view has 8 lines and its area is 12 lines tall
- **THEN** the position reads `1-8/8 · 100%`

#### Scenario: Following logs
- **WHEN** the logs view is following 500 lines in an area 20 lines tall and a new line arrives
- **THEN** the position changes from `481-500/500 · 100%` to `482-501/501 · 100%`

#### Scenario: Searching logs
- **WHEN** the logs view shows lines 481 to 500 of 500 and a search that matches 7 of them is applied
- **THEN** the position still counts every line and reads `481-500/500 · 100%`

#### Scenario: Matches-only logs
- **WHEN** the logs view has 500 lines, a search matches 7 of them, and matches-only mode is on with all 7 shown
- **THEN** the position counts only the matching lines and reads `1-7/7 · 100%`

#### Scenario: No lines
- **WHEN** the inspect view is loading, or the logs view shows `Waiting for log output…`
- **THEN** no position is shown

#### Scenario: Without a frame
- **WHEN** the terminal is too small for the frame and the inspect view shows lines 1 to 5 of 40
- **THEN** `1-5/40 · 12%` is shown at the right of the tab strip

### Requirement: Frame scrollbar
While the frame is drawn and the top view has more lines than it shows (see "Scrollbar lines"), the scroll track SHALL show a thumb drawn as `┃` in the accent color over the content area's lines; otherwise the track SHALL be the plain border. The track SHALL be the frame's right side, or the divider while the detail pane is shown (see "Scrollbar beside the detail pane"). Without a frame no scrollbar SHALL be drawn.

#### Scenario: Long list
- **WHEN** the frame's content area is 21 lines tall, and the containers view lists 40 rows and its body shows 20 of them
- **THEN** the frame's right side shows a thumb 10 lines long (21 × 20 ÷ 40, rounded down), and the rest of the side is the plain border

#### Scenario: Everything fits
- **WHEN** the frame is drawn and the containers view lists 3 rows in a body that shows 20
- **THEN** the frame's right side is the plain border on every line, with no thumb

#### Scenario: Searching logs
- **WHEN** the frame is drawn, the logs view's area is 20 lines tall, it has 500 lines, and a search that matches 7 of them is applied
- **THEN** a thumb is drawn, sized for 20 shown of 500

#### Scenario: Matches-only logs
- **WHEN** the frame is drawn, the logs view has 500 lines, a search matches 7 of them, and matches-only mode is on with all 7 shown
- **THEN** no thumb is drawn

#### Scenario: No lines yet
- **WHEN** the frame is drawn and the inspect view is loading
- **THEN** no thumb is drawn

#### Scenario: Without color
- **WHEN** the terminal shows no color and a long list is shown in the frame
- **THEN** the thumb's `┃` is still drawn, distinct from the border's `│`

## ADDED Requirements

### Requirement: Scroll position in wrapped logs
While the logs view wraps lines, its scroll position SHALL still count lines, not screen rows: `<first>` SHALL be the first line whose first row is shown, and `<last>` the last line whose last row is shown. When no line is shown whole, both SHALL be the line at the top of the window.

#### Scenario: Wrapped logs
- **WHEN** wrapping is on, the logs view has 500 lines, line 101 is cut at the top of the window with its last row shown, lines 102 to 110 are shown whole, and only the first row of line 111 is shown
- **THEN** the position reads `102-110/500 · 22%`

#### Scenario: One line taller than the window
- **WHEN** wrapping is on and the window shows rows 3 to 22 of line 40, which has 30 rows, of 500 lines
- **THEN** the position reads `40-40/500 · 8%`

#### Scenario: Wrapped end of the output
- **WHEN** wrapping is on and the last row of the newest line is at the bottom of the window
- **THEN** `<last>` is the newest line, the percentage is 100%, and the scrollbar thumb is at the bottom end of the track

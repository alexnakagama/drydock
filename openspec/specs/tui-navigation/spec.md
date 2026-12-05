# tui-navigation Specification

## Purpose

Defines the drydock application shell: how the user moves between full-screen resource views, issues commands, filters lists, gets help, confirms destructive actions, and sees feedback about what is happening.

## Requirements

### Requirement: Full-screen single-view layout
The application SHALL occupy the full terminal and display exactly one resource view at a time, with a header showing the current breadcrumb (see "Breadcrumb placement"), a resource tab strip below the header, a main content area, and a footer line showing the key hints relevant to the active view. The footer line SHALL also hold the status area. There SHALL be no separate status line; references to the "status line" in other capabilities mean this status area.

#### Scenario: Application starts on the containers view
- **WHEN** the user launches drydock on a terminal 100 columns wide and 30 lines tall and the Docker engine is reachable
- **THEN** the containers view is displayed full-screen with the breadcrumb `drydock > containers`: `drydock` as the brand mark in the header and `containers` as the frame title. The `containers` tab is highlighted in the tab strip, and its key hints are in the footer

#### Scenario: Terminal resize
- **WHEN** the terminal window is resized
- **THEN** the layout re-renders to the new dimensions without losing the current view, selection, or filter

#### Scenario: No separate status line
- **WHEN** the terminal is 100 columns wide and 30 lines tall
- **THEN** the last line is the footer line, the line above it belongs to the content area or the frame around it, and the content area is one line taller than it would be with a separate status line

### Requirement: Command bar for switching resources
The application SHALL open a command bar in the footer line when the user presses `:`, accept a resource command (`containers`, `images`, `volumes`, `projects`, `networks`, and the short aliases `co`, `im`, `vol`, `pr`, `net`), and on Enter replace the view stack with the requested resource view.

#### Scenario: Switch to images
- **WHEN** the user types `:images` and presses Enter
- **THEN** the images view is displayed and the breadcrumb reads `drydock > images`

#### Scenario: Alias is accepted
- **WHEN** the user types `:vol` and presses Enter
- **THEN** the volumes view is displayed

#### Scenario: Switch to projects
- **WHEN** the user types `:pr` and presses Enter
- **THEN** the projects view is displayed and the breadcrumb reads `drydock > projects`

#### Scenario: Switch to networks
- **WHEN** the user types `:net` and presses Enter
- **THEN** the networks view is displayed and the breadcrumb reads `drydock > networks`

#### Scenario: Unknown command
- **WHEN** the user types `:foo` and presses Enter
- **THEN** the current view remains displayed and an error message stating that `foo` is an unknown command is shown in the status area

#### Scenario: Cancel the command bar
- **WHEN** the command bar is open and the user presses Esc
- **THEN** the command bar closes and the current view is unchanged

### Requirement: Drill-down view stack
The application SHALL maintain a stack of views: opening a detail or related view (logs, inspect, related containers) pushes onto the stack, and pressing Esc pops back to the previous view, restoring its selection, filter and marked rows. When the active view has a filter applied, Esc clears the filter first instead of popping. Otherwise, when the active view has marked rows, Esc clears the marks instead of popping.

#### Scenario: Drill into logs and back
- **WHEN** the user opens the logs of container `web` from the containers view and then presses Esc
- **THEN** the containers view is displayed again with `web` still selected

#### Scenario: Breadcrumb reflects depth
- **WHEN** the user drills into the logs of container `web`
- **THEN** the breadcrumb reads `drydock > containers > web > logs`

#### Scenario: Esc at the root view
- **WHEN** the stack holds only a single root view and the user presses Esc with no filter active and no row marked
- **THEN** nothing happens and the application does not exit

#### Scenario: Esc with filter and marks
- **WHEN** a drill-down has a filter applied and two marked rows, and the user presses Esc three times
- **THEN** the first press clears the filter, the second clears the marks, and the third returns to the previous view

### Requirement: List filtering
Every resource list view SHALL support an incremental, case-insensitive text filter opened with `/`, matching against the row's displayed name and image/reference columns, and in a containers view also its PROJECT or SERVICE column when shown; Esc clears an active filter.

#### Scenario: Filter narrows the list
- **WHEN** the user presses `/` in the containers view and types `pos`
- **THEN** only rows whose name or image contains `pos` (case-insensitive) are listed, and the active filter is shown in the header

#### Scenario: Filter by Compose project
- **WHEN** the containers view shows the PROJECT column and the user filters by `myapp`
- **THEN** every container of project `myapp` is listed, whatever its name or image

#### Scenario: Clear the filter
- **WHEN** a filter is active and the user presses Esc
- **THEN** the filter is cleared and all rows are listed again

### Requirement: Keyboard navigation in lists
Every list view SHALL let the user move the selection with the arrow keys and `j`/`k`, jump to the first and last row with `g`/`G`, and keep the selection on the same resource when the list is refreshed.

#### Scenario: Selection survives refresh
- **WHEN** container `db` is selected and a new container is created that sorts above it
- **THEN** after the list refreshes the selection remains on `db`

#### Scenario: Selected resource disappears
- **WHEN** the selected resource is removed from the engine
- **THEN** the selection moves to the nearest remaining row, or the view shows an empty-state message if no rows remain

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
- **THEN** the overlay shows the sections `Global`, `Containers`, `Toggles`, `Marking` and `Navigation`, with `a`, `t`, `o` and `O` under `Toggles`, `space` and `ctrl+a` under `Marking`, and `↑/k`, `↓/j`, `g`, `G`, `pgup` and `pgdn` under `Navigation`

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

### Requirement: Help section titles
Each section of the help overlay SHALL start with its title on a rule drawn in the muted color (as the content frame's edges are), as `── <title> ─…`, extending to the width of the section's column. Sections SHALL be separated by one blank line within a column.

#### Scenario: Section title rule
- **WHEN** the user presses `?` in the volumes view
- **THEN** the `Global` section starts with a line reading `── Global ` followed by dashes to the column's width

### Requirement: Help overlay columns
The help overlay's sections SHALL be laid out in columns, in section order, never splitting a section. It SHALL use the fewest columns that fit the body (the content area with its frame or rule) and the terminal's width; if none fits the height, the lowest layout that fits the width, fewer columns on a tie; if none fits the width, one column. It stays centered over the body and clipped when larger.

#### Scenario: Tall terminal
- **WHEN** the user presses `?` in the containers view on a 100×50 terminal
- **THEN** all sections are stacked in a single column

#### Scenario: 80×24 terminal
- **WHEN** a running container is selected and the user presses `?` on an 80×24 terminal
- **THEN** the sections are laid out in more than one column, every key of the containers view and every global key is visible, and the overlay's bottom edge is on screen

#### Scenario: Section never split
- **WHEN** the help overlay is laid out in more than one column
- **THEN** each section's title and all its keys are in the same column

#### Scenario: Narrow terminal
- **WHEN** the terminal is 40 columns wide and the user presses `?`
- **THEN** no line of the screen is wider than 40 cells

### Requirement: Confirmation for destructive actions
The application SHALL require an explicit confirmation before any destructive action (delete, prune), showing what will be affected; only an explicit confirm key (`y`) proceeds, and any other key cancels. The confirmation dialog SHALL be drawn with a border in the error color, so it is visibly different from non-destructive dialogs such as text prompts and the help overlay. Its top edge SHALL carry the label `⚠ confirm`, so it reads as destructive without color too. The question naming the action SHALL be the dialog's first content line, in bold.

#### Scenario: Confirm a delete
- **WHEN** the user requests deletion of container `web` and presses `y` in the confirmation dialog
- **THEN** the deletion is performed

#### Scenario: Cancel a delete
- **WHEN** the user requests deletion of container `web` and presses `n` or Esc in the confirmation dialog
- **THEN** no deletion is performed and the dialog closes

#### Scenario: Destructive dialog stands out
- **WHEN** the confirmation dialog for deleting container `web` is open
- **THEN** its border uses the error color, while a text prompt (for example the image pull prompt) uses the accent color

#### Scenario: Destructive label without color
- **WHEN** `NO_COLOR` is set and the confirmation dialog for deleting container `web` is open
- **THEN** its top edge reads `╭─ ⚠ confirm ─` followed by dashes to the corner, and its first content line is `Delete container web?`

### Requirement: Status and error feedback
The application SHALL report the outcome of every user-triggered action in a status area at the left of the footer line: a transient success message on completion, and an error message containing the engine's error text on failure, without crashing or leaving the current view.

#### Scenario: Action fails
- **WHEN** the user stops a container and the engine returns an error
- **THEN** the status area shows an error including the engine's message, and the view stays usable

#### Scenario: Long-running action in progress
- **WHEN** an action takes longer than an instant (for example, pulling an image)
- **THEN** the status area shows an in-progress indicator until the action completes or fails, and the UI remains responsive

### Requirement: Quit
The application SHALL exit cleanly and restore the terminal when the user presses `q` (outside text input) or Ctrl+C.

#### Scenario: Quit from any view
- **WHEN** the user presses `q` while no text input is focused
- **THEN** the application exits with status 0 and the terminal is restored to its previous state

#### Scenario: Ctrl+C inside an overlay
- **WHEN** a confirmation dialog, prompt, or the command bar is open and the user presses Ctrl+C
- **THEN** the application exits with status 0 and the terminal is restored

### Requirement: Text input takes precedence over global keys
While a text input is focused (command bar, prompt, list filter, or log search), or while the run form is the top view, the application SHALL treat every printable key, including `q`, `:`, and `?`, as text for that input or as a key of that form, rather than as a global command. For every requirement that refers to a text input being focused (including tab and digit switching, the `m` and `v` keys, the footer's input group and the mouse's focus rules), the run form being the top view SHALL count as a focused text input, whichever of its fields is focused.

#### Scenario: Typing global keys into a filter
- **WHEN** the user presses `/` in the images view and types `quay?`
- **THEN** the filter text is `quay?`, the application does not quit, and the help overlay does not open

#### Scenario: Typing global keys into the run form
- **WHEN** the run form is open with NAME focused and the user types `q:?2`
- **THEN** NAME reads `q:?2`, the application does not quit, neither the command bar nor the help overlay opens, and the view does not switch to images

#### Scenario: Global keys on a run form toggle field
- **WHEN** the run form is open with REMOVE focused and the user presses `m`, then `2`
- **THEN** the mouse setting is unchanged, the view does not switch to images, and REMOVE is unchanged

### Requirement: Resource tab strip
The application SHALL show a tab strip listing `containers`, `images`, `volumes`, `projects` and `networks` in that order, each with its 1-based number and its count, highlighting the resource the current view stack belongs to. The count SHALL follow the name in parentheses, so it cannot be mistaken for the number. Container, image, volume and network counts are engine totals independent of a view's mode toggle: every container, running or stopped, and every image object including dangling ones. The projects count is the number of Compose projects drydock derives from the containers' labels. The projects tab SHALL be shown even when that count is 0. Counts SHALL be omitted until the first engine data has loaded. While no frame is drawn, the top view's position SHALL be shown at the right of the tab strip; while the frame is drawn, it is shown in the frame's top edge instead and the tab strip SHALL use the full width.

#### Scenario: Counts shown
- **WHEN** the engine has 12 containers (running or stopped) belonging to 3 Compose projects, 34 images, 5 volumes and 6 networks
- **THEN** the tab strip shows `1 containers (12)`, `2 images (34)`, `3 volumes (5)`, `4 projects (3)` and `5 networks (6)`

#### Scenario: No Compose project
- **WHEN** no container carries a Compose project label
- **THEN** the tab strip shows `4 projects (0)`

#### Scenario: Counts not yet loaded
- **WHEN** drydock has started and the first engine data has not loaded
- **THEN** the tab strip shows `1 containers`, `2 images`, `3 volumes`, `4 projects` and `5 networks`, with no parentheses

#### Scenario: Count independent of the running-only mode
- **WHEN** the engine has 12 containers of which 5 are running, and the containers view lists only running containers
- **THEN** the tab strip shows `containers (12)` and the list position reports 5 listed rows

#### Scenario: Highlight follows the root of a drill-down
- **WHEN** the user drills from the images view into the containers using image `nginx:1.27`
- **THEN** the `images` tab remains highlighted

#### Scenario: Counts update live
- **WHEN** a new volume is created in the engine
- **THEN** the volumes count in the tab strip increases by one without user action

#### Scenario: Narrow terminal
- **WHEN** the terminal is too narrow for the full tab labels
- **THEN** the tab strip shows each resource's first short alias (`co`, `im`, `vol`, `pr`, `net`), or its full name if it has none, with their numbers and parenthesized counts instead, for example `1 co (12)`

#### Scenario: Position wins over tabs when space is short
- **WHEN** no frame is drawn and the terminal is too narrow for both the tab strip and the list position indicator
- **THEN** the position indicator is shown in full and the tab strip is clipped

#### Scenario: Position in the frame
- **WHEN** the frame is drawn and the containers view has the third of 12 rows selected
- **THEN** `3/12` is shown in the frame's top edge and not on the tab strip line

#### Scenario: Very short terminal
- **WHEN** the terminal is fewer than 5 lines tall
- **THEN** the tab strip is not shown, and the header and footer line keep the lines they had without it

### Requirement: Switching resources with tab keys
The application SHALL switch to the resource numbered `1`, `2`, `3`, `4` or `5` when that key is pressed, and to the next or previous resource (wrapping) on `Tab` or `Shift+Tab`, replacing the view stack as the command bar does. When the target is the active resource and its root view is the only view on the stack, the key SHALL do nothing. These keys SHALL be ignored while a text input is focused or an overlay is open.

#### Scenario: Jump by number
- **WHEN** the user presses `2` in the containers view
- **THEN** the images view is displayed and the breadcrumb reads `drydock > images`

#### Scenario: Jump to projects
- **WHEN** the user presses `4` in the containers view
- **THEN** the projects view is displayed and the breadcrumb reads `drydock > projects`

#### Scenario: Jump to networks
- **WHEN** the user presses `5` in the containers view
- **THEN** the networks view is displayed and the breadcrumb reads `drydock > networks`

#### Scenario: Cycle with Tab
- **WHEN** the volumes view is active and the user presses `Tab`
- **THEN** the projects view is displayed

#### Scenario: Cycle from projects to networks
- **WHEN** the projects view is active and the user presses `Tab`
- **THEN** the networks view is displayed

#### Scenario: Tab wraps around
- **WHEN** the networks view is active and the user presses `Tab`
- **THEN** the containers view is displayed

#### Scenario: Cycle backwards
- **WHEN** the containers view is active and the user presses `Shift+Tab`
- **THEN** the networks view is displayed

#### Scenario: Switch from a drill-down
- **WHEN** the user is in `drydock > containers > web > logs` and presses `3`
- **THEN** the logs view is closed and the volumes view becomes the only view on the stack

#### Scenario: Pressing the active tab's number at the root
- **WHEN** the containers view is the only view on the stack, with filter `web` and all-mode on, and the user presses `1`
- **THEN** nothing changes: the filter, selection and mode are kept

#### Scenario: Pressing the active tab's number from a drill-down
- **WHEN** the user is in `drydock > containers > web > logs` and presses `1`
- **THEN** the stack is replaced by a fresh containers root view

#### Scenario: Digits typed into a filter
- **WHEN** the user presses `/` in the images view and types `2`
- **THEN** the filter text is `2` and the view does not change

#### Scenario: Digits typed into log search
- **WHEN** the user is searching in a logs view and types `3`
- **THEN** the search text contains `3` and the view does not change

#### Scenario: Help lists the switching keys compactly
- **WHEN** the user presses `?`
- **THEN** the overlay lists the resource-switching keys as a single entry

### Requirement: State-colored rows
Resource list views SHALL color each row by its resource's state so state is visible without reading the status column: running containers in a success color; paused and restarting containers in a warning color; exited, created and dead containers, dangling images, and volumes and networks not used by any container dimmed. Other rows SHALL use the default color. Muted cells excepted. The selected row SHALL be rendered with the selection highlight alone, without its state color.

#### Scenario: Running and exited containers differ
- **WHEN** the containers view lists all containers, with `web` running and `worker` exited
- **THEN** the `web` row's NAME, IMAGE and STATUS cells are rendered in the success color and the `worker` row is dimmed

#### Scenario: Dangling image dimmed
- **WHEN** the images view lists all images including a dangling `<none>:<none>` image
- **THEN** the dangling row is dimmed and tagged images use the default color

#### Scenario: Unused volume dimmed
- **WHEN** the volumes view lists volume `cache` that no container mounts
- **THEN** the `cache` row is dimmed

#### Scenario: Unused network dimmed
- **WHEN** the networks view lists network `old-net`, to which no container is attached
- **THEN** the `old-net` row is dimmed

#### Scenario: Selected row stays distinct
- **WHEN** the selection is on a dimmed row
- **THEN** the row is rendered with the selection highlight, distinguishable from unselected rows

#### Scenario: Other container states use the default color
- **WHEN** the containers view lists a container in the `removing` state
- **THEN** its row uses the default color

### Requirement: Footer hints fit the terminal width
The footer SHALL never cut a key hint in the middle. Its line SHALL hold a left group with the top view's hints and a right-aligned group with the global hints (`: command`, `. actions`, `? help`, `q quit`), at least two cells apart. The view's hints SHALL be kept in priority order while they fit, and while any was left out the `? help` hint SHALL read `? more`. When the global group alone does not fit, `: command` SHALL be left out first, then `q quit`, then `. actions`.

#### Scenario: Wide terminal
- **WHEN** the terminal is wide enough for every hint of the containers view
- **THEN** the footer shows all of them at the left and `: command`, `. actions`, `? help` and `q quit` at the right

#### Scenario: Narrow terminal
- **WHEN** the terminal is 60 columns wide in the containers view
- **THEN** the footer shows the highest-priority container hints that fit at the left, and `: command`, `. actions`, `? more` and `q quit` at the right, and no hint is cut off

#### Scenario: Non-list views fit too
- **WHEN** the terminal is 60 columns wide in a logs view
- **THEN** the global hints are shown at the right and no hint is cut off

#### Scenario: Very narrow terminal
- **WHEN** the terminal is too narrow for all four global hints
- **THEN** `: command` is left out first, then `q quit`, then `. actions`, and `? help` or `? more` is shown as long as it fits

#### Scenario: Input focused
- **WHEN** a filter, log search or prompt has the keyboard
- **THEN** the right group shows the input keys (`enter`, `esc`) in place of the global hints, and the view's hints are not shown

### Requirement: Footer hides inapplicable actions
The footer SHALL omit hints for actions that do not apply to the selected row, and SHALL label toggle actions by what they would do. For containers, `s` SHALL read `stop` for a running container, `start` for a created or exited one, and be omitted in any other state. Pressing an omitted key SHALL behave as before. While listed rows are marked, the hints of the bulk keys SHALL instead describe the marked rows, as the bulk-selection capability specifies.

#### Scenario: Stopped container
- **WHEN** an exited container is selected
- **THEN** the footer omits `x shell` and shows `s start`

#### Scenario: Running container
- **WHEN** a running container is selected
- **THEN** the footer shows `x shell` and `s stop`

#### Scenario: Paused container
- **WHEN** a paused container is selected
- **THEN** the footer omits both `s` and `x shell`

#### Scenario: Unused image
- **WHEN** an image used by no container is selected
- **THEN** the footer omits `enter containers`

#### Scenario: Empty list
- **WHEN** the list shows no rows
- **THEN** the footer omits every hint that acts on a selected row

#### Scenario: Hidden key still works
- **WHEN** an exited container is selected and the user presses `x`
- **THEN** the status area shows the existing error that the container must be running

### Requirement: List position indicator
Every resource list view SHALL show the selected row's position and the number of rows listed, as `<selected>/<listed>`, with `<selected>` 0 when no row is listed. Whenever a filter is applied it SHALL also show the number of rows before filtering, as `<selected>/<listed> of <total>`. While the view has marked rows, the position SHALL be followed by ` · <n> marked`, and by `, <h> hidden` when `h` of them are not listed.

#### Scenario: Unfiltered list
- **WHEN** the containers view lists 12 rows and the third is selected
- **THEN** the position reads `3/12`

#### Scenario: Filtered list
- **WHEN** a filter narrows 12 rows to 5 and the first is selected
- **THEN** the position reads `1/5 of 12`

#### Scenario: Filter matches nothing
- **WHEN** a filter matches none of 12 rows
- **THEN** the position reads `0/0 of 12`

#### Scenario: Filter matches every row
- **WHEN** a filter matches all 12 rows and the first is selected
- **THEN** the position reads `1/12 of 12`

#### Scenario: Empty list without filter
- **WHEN** the list has no rows and no filter is applied
- **THEN** the position reads `0/0`

#### Scenario: Position follows the selection
- **WHEN** the user presses `j` with row 3 of 12 selected
- **THEN** the position reads `4/12`

#### Scenario: Marked rows
- **WHEN** the containers view lists 12 rows, the third is selected and 4 rows are marked
- **THEN** the position reads `3/12 · 4 marked`

#### Scenario: Hidden marked rows
- **WHEN** a filter narrows 12 rows to 5, the first is selected, and 4 rows are marked of which 1 is not listed
- **THEN** the position reads `1/5 of 12 · 4 marked, 1 hidden`

#### Scenario: Marks cleared
- **WHEN** the user clears the marks with Esc
- **THEN** the position no longer shows a marked count

### Requirement: List columns fit their content
In resource list views, a column that can grow SHALL be no wider than its widest listed cell or its header, whichever is wider, and no narrower than its minimum width. Width left over once every such column fits its content SHALL go to the last column if that column can grow, and otherwise SHALL be left blank after the last column, so that no gap opens between columns. Columns SHALL be re-measured whenever the listed rows change.

#### Scenario: Short names do not take extra width
- **WHEN** the containers view lists containers named `db`, `web` and `worker` on a 120-column terminal
- **THEN** the NAME column is only as wide as its minimum width, and the remaining width goes to the PORTS column, not to NAME or IMAGE

#### Scenario: Long value widens its column
- **WHEN** a container whose image reference is 40 cells wide is listed and the terminal has room
- **THEN** the IMAGE column is 40 cells wide and that reference is shown untruncated

#### Scenario: Filter re-measures columns
- **WHEN** a filter hides the only row with a long image reference
- **THEN** the IMAGE column shrinks to fit the rows still listed

#### Scenario: Spare width after a fixed last column
- **WHEN** the images view lists references no wider than 30 cells on a 120-column terminal
- **THEN** the REPOSITORY:TAG column is 30 cells wide, the ID, SIZE, CREATED and IN USE columns follow it directly, and the remaining width is blank after IN USE

#### Scenario: Spare width before IN USE
- **WHEN** the volumes view lists volumes whose mountpoints are 40 cells wide on a 120-column terminal
- **THEN** the MOUNTPOINT column is 40 cells wide, IN USE follows it directly, and the remaining width is blank after IN USE

### Requirement: Selected row marker
The selected row in a list view SHALL be shown with a highlighted background and a marker in the leftmost column, so the selection is visible even on a terminal without color. Unselected rows SHALL leave that column blank.

#### Scenario: Marker on the selected row
- **WHEN** the containers view lists `db`, `web` and `worker` with `web` selected
- **THEN** the `web` row starts with the marker `▌`, and the `db` and `worker` rows start with a blank column

#### Scenario: Marker follows the selection
- **WHEN** the user presses `j` with `web` selected and `worker` below it
- **THEN** the marker moves to the `worker` row

### Requirement: Container state glyphs
The containers view SHALL begin each STATUS cell with a glyph for the container's state: `●` for running, `◐` for paused or restarting, `○` for exited, created or dead, and a blank for any other state. The glyph SHALL be shown on the selected row too, where the row has no state color.

#### Scenario: Glyphs by state
- **WHEN** the containers view lists `web` (running), `frozen` (paused) and `worker` (exited)
- **THEN** their STATUS cells begin with `●`, `◐` and `○` respectively

#### Scenario: Glyph on the selected row
- **WHEN** the selection is on the running container `web`
- **THEN** its STATUS cell still begins with `●`

#### Scenario: Other states have no glyph
- **WHEN** the containers view lists a container in the `removing` state
- **THEN** its STATUS cell begins with a blank in place of a glyph

### Requirement: Dialogs fit their content
Confirmation and prompt dialogs SHALL be only as wide as their content, but no narrower than 40 cells and no wider than 60 cells, border included. They SHALL never be wider than the terminal. A prompt's title SHALL be shown on the dialog's top edge, and the prompt SHALL be wide enough for its title there, within those bounds. A prompt's title wider than its top edge allows SHALL be truncated with an ellipsis.

#### Scenario: Short confirmation
- **WHEN** the user requests deletion of container `web` on an 80-column terminal
- **THEN** the confirmation dialog is 40 cells wide, centered, not spanning the terminal

#### Scenario: Long content capped
- **WHEN** a confirmation lists an image reference 90 cells long on a 120-column terminal
- **THEN** the dialog is 60 cells wide and the reference is truncated with an ellipsis

#### Scenario: Narrow terminal
- **WHEN** the terminal is 30 columns wide
- **THEN** the dialog fits within 30 columns

#### Scenario: Prompt title on the top edge
- **WHEN** the user opens the image pull prompt on an 80-column terminal
- **THEN** the dialog's top edge reads `╭─ Pull image (anonymous) ─` followed by dashes to the corner, and no title line is shown inside the dialog

#### Scenario: Prompt title truncated
- **WHEN** a prompt whose title is wider than its top edge allows is open on a 30-column terminal
- **THEN** the title on the top edge ends with an ellipsis and the edge is exactly as wide as the dialog

### Requirement: Confirmation text is never cut off
A confirmation's title and body text wider than the dialog SHALL wrap at spaces, so the description of a destructive action and what it affects are not cut off. The title SHALL take at most two lines, with the rest cut with an ellipsis. A single word wider than the dialog SHALL be shortened in the middle with an ellipsis, keeping its start and end.

#### Scenario: Long sentence wraps
- **WHEN** the confirmation for deleting volume `cache-data` says `Volume cache-data (local driver) and all its data will be removed.` on an 80-column terminal
- **THEN** the dialog is 60 cells wide and the sentence is shown in full, wrapped across lines

#### Scenario: Similar long names stay distinguishable
- **WHEN** the confirmations for deleting two volumes whose names are wider than the dialog and differ only in their last characters are shown
- **THEN** each dialog shows the end of its volume's name

### Requirement: Centered empty-list message
When a resource list view has no rows to list, it SHALL show its empty-list message, including any hint such as how to show all containers, centered in the list area below the column headers. The message SHALL be drawn in the muted color. When the hint names a key, that key SHALL be drawn as a keycap, like the footer's (see "Footer keycaps").

#### Scenario: No running containers
- **WHEN** the containers view lists only running containers, none are running, and 2 are stopped
- **THEN** the message `No running containers (2 stopped; press a to show all).` is shown centered horizontally and vertically in the list area, with `a` drawn as a keycap

#### Scenario: No tagged images
- **WHEN** the images view lists only tagged images, there are none, and 1 image is dangling
- **THEN** the message `No tagged images (1 dangling; press a to show all).` is shown centered in the list area, with `a` drawn as a keycap

#### Scenario: No filter matches
- **WHEN** a filter matches no rows
- **THEN** the no-match message is shown centered in the list area

#### Scenario: Message without a key
- **WHEN** the volumes view has no volumes
- **THEN** `No volumes.` is shown centered in the list area, with no keycap

#### Scenario: Keycap without color
- **WHEN** the terminal shows no color and the containers view shows the no-running-containers message
- **THEN** the key is still separated from the words around it by the keycap's padding

### Requirement: Framed content area
On terminals at least 12 lines tall and 40 columns wide, the application SHALL draw the content area inside a rounded border, from the line below the tab strip to the line above the footer line. The content area SHALL be 2 lines shorter than the frame, and 2 columns narrower unless the detail pane is shown (see "Detail pane width"). On smaller terminals no frame SHALL be drawn, and the content area SHALL fill the space between the tab strip and the footer line.

#### Scenario: Tall terminal
- **WHEN** the terminal is 100 columns wide and 30 lines tall
- **THEN** a rounded frame spans the full width from the third line to the line above the footer line, and the content area inside it is 98 columns wide and 2 lines shorter than the frame

#### Scenario: Beside the detail pane
- **WHEN** the terminal is 160 columns wide and 30 lines tall, and the detail pane is shown
- **THEN** the content area is 98 columns wide, left of the divider, and 2 lines shorter than the frame

#### Scenario: Short terminal
- **WHEN** the terminal is 11 lines tall
- **THEN** no frame is drawn and the content area starts directly below the tab strip

#### Scenario: Narrow terminal
- **WHEN** the terminal is 39 columns wide and 30 lines tall
- **THEN** no frame is drawn, and a horizontal rule is drawn below the tab strip

#### Scenario: Frame without color
- **WHEN** the terminal shows no color
- **THEN** the frame is still drawn with its border glyphs

### Requirement: Frame title
The frame's top edge SHALL show, near its left end, the breadcrumb of every view on the stack without the leading `drydock` segment, joined by ` > `. Near the right end of the edge, or of the list's part while the detail pane is shown, it SHALL show the top view's position (see "List position indicator" and "Scroll position in detail views"). When both do not fit, the position SHALL be shown in full and the title shortened as "Frame title shortening" specifies.

#### Scenario: List view
- **WHEN** the frame is drawn, the containers view is on top, and the third of 12 rows is selected
- **THEN** the top edge reads `containers` at its left and `3/12` at its right

#### Scenario: Detail view
- **WHEN** the frame is drawn and the logs view of container `web` is on top
- **THEN** the title reads `containers > web > logs`

#### Scenario: Drill-down from another resource
- **WHEN** the frame is drawn and the containers of image `nginx:1.27` are on top
- **THEN** the title reads `images > nginx:1.27 > containers`

#### Scenario: Position wins over the title
- **WHEN** the frame is drawn and is too narrow for both the title and the position
- **THEN** the position is shown in full and the title is shortened with an ellipsis

### Requirement: Rule below the tab strip without a frame
On terminals at least 12 lines tall but narrower than 40 columns, where no frame is drawn, the application SHALL draw a horizontal rule on the line below the resource tab strip, taking one line from the content area. On terminals shorter than 12 lines the rule SHALL NOT be drawn.

#### Scenario: Tall, narrow terminal
- **WHEN** the terminal is 30 columns wide and 30 lines tall
- **THEN** a rule is drawn on the third line, below the tab strip, and the content area is one line shorter than it would be without the rule

#### Scenario: Short terminal
- **WHEN** the terminal is 80 columns wide and 11 lines tall
- **THEN** neither a rule nor a frame is drawn

### Requirement: Right-aligned number columns
The CPU column of the containers view, the SIZE and IN USE columns of the images view, the IN USE column of the volumes and networks views, and the RUNNING column of the projects view SHALL be right-aligned: each cell and the column header end at the column's right edge. A cell wider than its column SHALL be cut at its end with an ellipsis, as in other columns.

#### Scenario: Sizes line up
- **WHEN** the images view lists images of size `7.8MB`, `52.3MB` and `187MB`
- **THEN** the last character of each SIZE cell, and of the `SIZE` header, is in the same column

#### Scenario: CPU values line up
- **WHEN** stats are shown and the containers view lists CPU values `0.4%`, `12.5%` and `100.0%`
- **THEN** their `%` signs, and the end of the `CPU` header, are in the same column

#### Scenario: Other columns unchanged
- **WHEN** the images view is shown
- **THEN** the REPOSITORY:TAG, ID and CREATED columns are left-aligned, as before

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

### Requirement: Colors adapt to the terminal background
The application SHALL choose its colors for the terminal's background: a palette for dark backgrounds or a palette for light backgrounds. Until the terminal reports its background, or if it never does, the dark palette SHALL be used. Changing the palette SHALL not change any text shown.

#### Scenario: Light terminal
- **WHEN** the terminal reports a light background color
- **THEN** the light palette is used for every styled element, including text inputs that were created before the background was reported (list filter, command bar), and dimmed rows remain readable against the background

#### Scenario: Terminal does not report its background
- **WHEN** the terminal does not answer the background color query
- **THEN** the dark palette is used

### Requirement: Active context in the header
When the active Docker context is not `default`, the header SHALL show `ctx:<name>` immediately before the connection state, so the engine that actions apply to is always visible. With the `default` context the header SHALL be unchanged. When the header is too narrow for both, the context indicator SHALL be dropped before the connection state is shortened to its symbol.

#### Scenario: Named context
- **WHEN** drydock runs with context `colima` on an 100-column terminal
- **THEN** the right side of the header reads `ctx:colima` followed by the connection state

#### Scenario: Default context
- **WHEN** drydock runs with the `default` context
- **THEN** the header shows no context indicator

#### Scenario: Narrow terminal
- **WHEN** drydock runs with context `colima` on a terminal too narrow for the breadcrumb, the context indicator and the full connection state
- **THEN** the context indicator is omitted and the full connection state is kept while it fits; only then is the connection state shortened to its symbol

#### Scenario: Long or unusual context name
- **WHEN** the active context's name is wider than 20 terminal cells or contains terminal control characters
- **THEN** the indicator shows the name truncated with an ellipsis and with control characters replaced, never altering the terminal

### Requirement: Colored inspection JSON
Every inspect view SHALL color its JSON by token type: object keys in the accent color, string values in the success color, numbers and the literals `true`, `false` and `null` in the warning color, and the punctuation `{ } [ ] : ,` dimmed. Coloring SHALL not change the text shown or the result of horizontal scrolling.

#### Scenario: Key and value colors differ
- **WHEN** an inspect view shows the line `  "Image": "nginx:1.27",`
- **THEN** `"Image"` is rendered in the accent color, `"nginx:1.27"` in the success color, and `:` and `,` dimmed

#### Scenario: Numbers and literals
- **WHEN** an inspect view shows the lines `"RestartCount": 0,`, `"Running": true,` and `"Args": null,`
- **THEN** `0`, `true` and `null` are rendered in the warning color

#### Scenario: Quotes and colons inside strings
- **WHEN** an inspect view shows a string value that contains `\"`, `:`, `{` or `,`
- **THEN** the whole string, through its closing quote, is rendered in the string color and nothing inside it is treated as punctuation or as a key

#### Scenario: Horizontal scrolling keeps colors aligned
- **WHEN** the user scrolls an inspect view right so that a line starts in the middle of a string value
- **THEN** the visible part of the string keeps the string color, and the visible text is the same as without coloring

#### Scenario: Every inspect view is colored
- **WHEN** the user opens the inspect view of a container, an image, a volume or a network
- **THEN** its JSON is colored by token type

### Requirement: Container state in inspection
In a container's inspect view, the string value of the `Status` key directly inside the top-level `State` object SHALL be rendered in the color the container's row takes in the containers list for that state, instead of the string color. Any other `Status` key SHALL use the string color.

#### Scenario: Running container
- **WHEN** the user inspects a running container
- **THEN** the value `"running"` of `State.Status` is rendered in the success color

#### Scenario: Exited container
- **WHEN** the user inspects an exited container
- **THEN** the value `"exited"` of `State.Status` is dimmed

#### Scenario: Other Status keys
- **WHEN** a container's inspection holds `State.Health.Status` with the value `"healthy"`
- **THEN** that value uses the string color

### Requirement: Dimmed log timestamps
The logs view SHALL dim a timestamp at the very start of a log line: an ISO 8601 date and time (date, `T` or a space, then `HH:MM:SS`, with optional fractional seconds and zone), optionally enclosed in square brackets. Text elsewhere on the line SHALL not be treated as a timestamp.

#### Scenario: RFC 3339 timestamp
- **WHEN** a log line reads `2026-11-28T10:15:02.123Z GET /health 200`
- **THEN** `2026-11-28T10:15:02.123Z` is dimmed and the rest of the line uses the default color

#### Scenario: Bracketed timestamp with a space
- **WHEN** a log line reads `[2026-11-28 10:15:02] started`
- **THEN** `[2026-11-28 10:15:02]` is dimmed

#### Scenario: Zone after a space
- **WHEN** a log line reads `[2026-11-28 10:15:02 +0100] started`
- **THEN** `[2026-11-28 10:15:02 +0100]` is dimmed

#### Scenario: Timestamp not at the start
- **WHEN** a log line reads `request at 2026-11-28T10:15:02Z failed`
- **THEN** no part of the line is dimmed as a timestamp

### Requirement: Colored log levels
The logs view SHALL color the first log-level token within the first 512 bytes of each line: `ERROR`, `ERR`, `FATAL`, `PANIC`, `CRIT` and `CRITICAL` in the error color, `WARN` and `WARNING` in the warning color, `DEBUG` and `TRACE` dimmed. `INFO` and every other word SHALL keep the default color. Only the token itself SHALL be colored, not the whole line.

#### Scenario: Uppercase level word
- **WHEN** a log line reads `2026-11-28T10:15:02Z ERROR connection refused`
- **THEN** `ERROR` is rendered in the error color and `connection refused` uses the default color

#### Scenario: Only the first level token
- **WHEN** a log line reads `WARN retrying after ERROR`
- **THEN** `WARN` is rendered in the warning color and `ERROR` uses the default color

#### Scenario: Info keeps the default color
- **WHEN** a log line reads `INFO server listening on :8080`
- **THEN** no part of the line is colored as a level

### Requirement: Log level recognition
An uppercase level word SHALL be recognized as a whole word, not as part of a longer word made of ASCII letters, digits and `_`. A level word in any other case SHALL be recognized only as the value of `level=` or `lvl=`, as a JSON `"level"` value, or alone inside square brackets.

#### Scenario: Part of a longer word
- **WHEN** a log line reads `ERRORS_TOTAL=3`
- **THEN** no part of the line is colored as a level

#### Scenario: Lowercase in prose
- **WHEN** a log line reads `finished with no error`
- **THEN** no part of the line is colored as a level

#### Scenario: Structured lowercase levels
- **WHEN** log lines read `level=error msg="boom"`, `{"level":"warn","msg":"slow"}` and `[debug] cache miss`
- **THEN** `error` is rendered in the error color, `warn` in the warning color, and `debug` dimmed

#### Scenario: Bracketed tag before the level
- **WHEN** a log line reads `[main] [error] boom`
- **THEN** `error` is rendered in the error color and `[main]` uses the default color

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

### Requirement: Footer keycaps
Each key in the footer SHALL be drawn as a keycap: the key's text padded by one cell on each side, on a subtle background distinct from the terminal's, followed by a space and the hint's description in the muted color. The keycap background SHALL come from the active palette. Without color, the padding SHALL still separate the key from its description. Hints quoted elsewhere in the specs are written without keycap padding.

#### Scenario: Hint as a keycap
- **WHEN** the containers view's footer shows the logs hint
- **THEN** it reads ` l  logs`, with ` l ` drawn on the keycap background and `logs` in the muted color

#### Scenario: Light terminal
- **WHEN** the terminal reports a light background color
- **THEN** keycaps use the light palette's keycap background and remain readable

#### Scenario: No color
- **WHEN** the terminal shows no color
- **THEN** the footer text is the same as with color, with the key and its description still separated by the keycap's padding

### Requirement: Status area in the footer line
The status area SHALL be the left part of the footer line. While there is a status to show, it SHALL replace the view's hints there, and the right group SHALL stay visible while the status fits beside it with at least two cells between them. When it does not fit, the right group SHALL be left out and the status SHALL use the full line, shortened with an ellipsis only if wider than that.

#### Scenario: Success message with global hints
- **WHEN** the terminal is 100 columns wide, the containers view is on top, and a container was just stopped
- **THEN** the footer line shows the success message at its left in place of the containers hints, and `: command`, `. actions`, `? help` and `q quit` at its right

#### Scenario: Long error
- **WHEN** an action fails with an engine error longer than the room left beside the global hints
- **THEN** the footer line shows only the error, across the full width, and the global hints are hidden until the error expires

#### Scenario: Status expires
- **WHEN** a success message expires
- **THEN** the footer line shows the top view's hints again

#### Scenario: Engine unreachable
- **WHEN** the engine is disconnected with a reason and no other status is shown
- **THEN** the footer line's status area shows why the engine is unreachable

### Requirement: Command bar in the footer line
While the command bar is open, its input SHALL be shown in the footer line's left part, and the right group SHALL show the input keys (`enter`, `esc`) as keycaps in place of the global hints. No status SHALL be shown while the command bar is open. When the input would be under 10 cells wide beside the keycaps, the keycaps SHALL be left out and the input SHALL use the full line.

#### Scenario: Open the command bar
- **WHEN** the user presses `:` in the containers view
- **THEN** the footer line shows the command bar's input at its left and the `enter` and `esc` keycaps at its right, and the containers hints are not shown

#### Scenario: Status hidden while typing
- **WHEN** an error is shown and the user opens the command bar
- **THEN** the footer line shows the command bar instead of the error

#### Scenario: Narrow command bar
- **WHEN** the terminal is 30 columns wide and the command bar is open
- **THEN** the footer line shows only the command bar's input, across the full line

### Requirement: Dialog keys on the bottom edge
Confirmation and prompt dialogs SHALL show their keys as keycaps at the right of the bottom edge, with no key hint line inside the dialog. A confirmation SHALL show `y confirm` then `esc cancel`; a prompt SHALL show `enter apply` then `esc cancel`. When both do not fit, the cancel key SHALL be left out; when even the first does not fit, the edge SHALL show no keys. No key SHALL be cut.

#### Scenario: Confirmation keys
- **WHEN** the confirmation dialog for deleting container `web` is open on an 80-column terminal
- **THEN** its bottom edge ends with the `y` keycap, `confirm`, the `esc` keycap and `cancel`, and no line inside the dialog shows key hints

#### Scenario: Prompt keys
- **WHEN** the volume create prompt is open on an 80-column terminal
- **THEN** its bottom edge ends with the `enter` keycap, `apply`, the `esc` keycap and `cancel`

#### Scenario: Narrow dialog drops the cancel key
- **WHEN** a confirmation dialog is open on a 30-column terminal
- **THEN** its bottom edge shows the `y` keycap and `confirm` and does not show `esc`

#### Scenario: Any other key still cancels
- **WHEN** the confirmation dialog for deleting container `web` is open and the user presses `x`
- **THEN** no deletion is performed and the dialog closes

### Requirement: Confirmation items stand apart from notes
In a confirmation body, each entry that lists an affected item (an entry indented by two spaces, such as `  old  exited`, but not a `… and N more` line) SHALL be drawn in the normal text color. Every other body entry, including any `… and N more` line, SHALL be drawn in the muted color. An entry that wraps keeps its color on every line. The body's text SHALL NOT change.

#### Scenario: Prune lists items
- **WHEN** the prune confirmation lists `3 stopped containers will be removed:`, the items `  fresh  created`, `  old  exited` and `  tmp  exited`, and `Their volumes are kept.`
- **THEN** the three item lines are drawn in the normal text color and the two other lines in the muted color

#### Scenario: Count line of a long list
- **WHEN** a bulk delete lists fewer targets than are marked and its body ends with the entry `  … and 4 more`
- **THEN** that line is drawn in the muted color, like the notes, although it is indented

#### Scenario: Text unchanged without color
- **WHEN** `NO_COLOR` is set and the prune confirmation is open
- **THEN** its body shows the same lines, in the same order and with the same indentation, as it does with color

### Requirement: Prompt input field
A prompt dialog's input line SHALL be drawn on the keycap background across the dialog's full content width, so it reads as a text field. Its prompt marker, typed text, placeholder and cursor SHALL keep their colors, and editing SHALL behave as before.

#### Scenario: Empty prompt
- **WHEN** the image pull prompt is open and nothing has been typed
- **THEN** the input line shows `> ` and the placeholder `e.g. redis:7` on the keycap background, which extends to the dialog's inner right edge

#### Scenario: Field without color
- **WHEN** `NO_COLOR` is set and a prompt is open
- **THEN** the input line shows the same text as with color, and the dialog is still recognizable by its title on the top edge and its keys on the bottom edge

### Requirement: Muted secondary columns
Resource list views SHALL draw the cells of their secondary columns in the muted color on every unselected row, whatever the row's state color: PORTS (containers), ID and CREATED (images), DRIVER and MOUNTPOINT (volumes), DRIVER, SCOPE and SUBNET (networks), and WORKING DIR (projects). Other columns SHALL keep the row's color. Column headers SHALL not change.

#### Scenario: Running container's ports
- **WHEN** stats are off and the containers view lists running container `web` with ports `8080->80/tcp`
- **THEN** `web`'s NAME, IMAGE and STATUS cells are drawn in the success color, and its PORTS cell in the muted color

#### Scenario: Image ID and age
- **WHEN** the images view lists the tagged image `nginx:1.27`
- **THEN** its REPOSITORY:TAG cell uses the default color, and its ID and CREATED cells are drawn in the muted color

#### Scenario: Volume mount point
- **WHEN** the volumes view lists volume `data`, which a container mounts
- **THEN** its NAME cell uses the default color, and its DRIVER and MOUNTPOINT cells are drawn in the muted color

#### Scenario: Network details
- **WHEN** the networks view lists network `app-net`, to which a container is attached
- **THEN** its NAME and IN USE cells use the default color, and its DRIVER, SCOPE and SUBNET cells are drawn in the muted color

#### Scenario: Project working directory
- **WHEN** the projects view lists a running project `myapp`
- **THEN** its WORKING DIR cell is drawn in the muted color and its other cells keep the row's color

#### Scenario: Dimmed row
- **WHEN** the images view lists a dangling image
- **THEN** its whole row, secondary cells included, is drawn in the muted color, as before

#### Scenario: Selected row
- **WHEN** the selection is on the running container `web`
- **THEN** the `web` row is drawn with the selection highlight alone, its PORTS cell included

### Requirement: Muted units in number columns
In the containers view's CPU and MEM columns and the images view's SIZE column, every character of an unselected row's cell other than the digits `0`-`9` and the decimal point SHALL be drawn in the muted color. The digits and decimal points SHALL keep the cell's color. A cell without any digit, a cell drawn in a usage color, and a memory bar SHALL keep their color unchanged.

#### Scenario: Memory usage
- **WHEN** stats are shown and running `web`'s MEM cell reads `512.3MiB / 2GiB` at a usage level of 25%
- **THEN** `512.3` and `2` are drawn in the success color, and `MiB`, ` / ` and `GiB` in the muted color

#### Scenario: CPU percent sign
- **WHEN** stats are shown and running `web`'s CPU cell reads `12.5%` at a usage level below 70%
- **THEN** `12.5` is drawn in the success color and `%` in the muted color

#### Scenario: Image size
- **WHEN** the images view lists `nginx:1.27` with SIZE `187MB`
- **THEN** `187` uses the default color and `MB` is drawn in the muted color

#### Scenario: High usage stays loud
- **WHEN** running `db`'s CPU cell reads `95.0%` at a usage level of 95%
- **THEN** the whole cell, `%` included, is drawn in the error color

#### Scenario: Placeholder
- **WHEN** stats are shown and exited `old`'s CPU cell shows `-`
- **THEN** the `-` is drawn in its row's color

#### Scenario: Memory bar
- **WHEN** a MEM cell with a memory bar is drawn at a usage level of 25%
- **THEN** the bar is drawn in the row's color, not in the muted color

#### Scenario: Selected row
- **WHEN** the selection is on `web`, whose MEM cell reads `512.3MiB / 2GiB`
- **THEN** the cell is drawn with the selection highlight alone, units included

### Requirement: Table styling keeps text unchanged
Muted secondary columns and muted units SHALL only add styling. The text of every row, the column widths and alignment, truncation and the list filter SHALL be the same as without them, on light and dark palettes and on terminals without color.

#### Scenario: Styling stripped
- **WHEN** any resource list view is rendered and its styling is stripped
- **THEN** the result is identical to the same view rendered without muted columns and units

#### Scenario: Truncated secondary cell
- **WHEN** a MOUNTPOINT cell is wider than its column and is cut with an ellipsis
- **THEN** the cut text and the ellipsis are both drawn in the muted color

#### Scenario: Light palette
- **WHEN** the terminal reports a light background
- **THEN** secondary cells and units use the light palette's muted color and remain readable

### Requirement: Breadcrumb placement
The breadcrumb SHALL be `drydock` followed by the breadcrumb segments of every view on the stack, joined by ` > `. While no frame is drawn, the header SHALL show the whole breadcrumb. While the frame is drawn, the header SHALL show only `drydock`, as the brand mark, and the frame title the rest. References to "the breadcrumb" in other capabilities mean this location, wherever it is drawn.

#### Scenario: Breadcrumb without a frame
- **WHEN** the user launches drydock on a terminal 100 columns wide and 10 lines tall
- **THEN** the header reads `drydock > containers` at its left

#### Scenario: Resize across the frame threshold
- **WHEN** the logs view of container `web` is on top and the terminal is resized from 100x30 to 100x10
- **THEN** the header changes from `drydock` followed by the view's pills to `drydock > containers > web > logs` followed by the same pills, and the frame title `containers > web > logs` is no longer drawn

### Requirement: Frame title shortening
When the frame title does not fit beside the position, its leading segments SHALL be replaced, from the first one on, by a single `…` segment, keeping at least the last segment. If even that does not fit, the remaining text SHALL be shortened with an ellipsis at its end, and the title left out when fewer than 2 cells are left for it.

#### Scenario: Leading segments give way first
- **WHEN** the frame is drawn, the logs view of container `web` is on top, and the room left beside the position fits `… > web > logs` but not `containers > web > logs`
- **THEN** the title reads `… > web > logs`

#### Scenario: Last segment shortened
- **WHEN** the frame is drawn and is too narrow for the position and even `… > ` followed by the last segment
- **THEN** the position is shown in full and the title is shortened with an ellipsis at its end, or left out when fewer than 2 cells are left for it

### Requirement: Header brand mark
The header's left side SHALL start with `drydock` drawn bold in the accent color, as the brand mark, whether or not the rest of the breadcrumb follows it. Without a frame, the remaining breadcrumb segments SHALL follow as before: earlier segments muted and the last one bold in the accent color.

#### Scenario: Framed root view
- **WHEN** the frame is drawn and the networks view is the only view on the stack
- **THEN** the header's left side reads `drydock` in bold accent, and not `drydock > networks`

#### Scenario: Unframed drill-down
- **WHEN** no frame is drawn and the inspect view of volume `pgdata` is on top
- **THEN** the header's left side reads `drydock > volumes > pgdata > inspect`, with `drydock` and `inspect` bold in the accent color and `volumes` and `pgdata` muted

### Requirement: Header mode pills
The top view's mode indicators (for example `running`, `all`, `stats`, `following` and an applied filter `/pos`) SHALL be shown in the header after the brand mark or breadcrumb, without brackets, each drawn as a pill: the text padded by one cell on each side, on a background distinct from the header bar. Without color, the padding SHALL still separate the pills from each other and from the breadcrumb. The sort order is not a pill (see list-sorting).

#### Scenario: Containers view with stats sorted by memory
- **WHEN** the containers view lists all containers with stats on, sorted by MEM
- **THEN** the header shows the pills `all` and `stats`, in that order, with no `[` or `]` and no `sort mem` pill, and the MEM title reads `MEM ▼`

#### Scenario: Following logs
- **WHEN** the logs view of container `web` is following on a framed terminal
- **THEN** the header reads `drydock` followed by the pill `following`

#### Scenario: Without color
- **WHEN** the terminal shows no color and the containers view lists running containers with stats on
- **THEN** the header reads `drydock` followed by ` running ` and ` stats `, each padded by one cell, so the words stay apart

### Requirement: Header fits the terminal width
The header's left side SHALL fit the room its right side leaves, as "Active context in the header" specifies that room. A pill SHALL never be cut in the middle: while the left side is too wide, whole pills SHALL be dropped from the last one first, except that an applied filter's pill SHALL be dropped only after every other pill. Only once no pill is left SHALL the brand mark or breadcrumb be shortened with an ellipsis at its end.

#### Scenario: Pills dropped from the end
- **WHEN** the header has room for the breadcrumb and the `all` pill but not for the `stats` pill after it
- **THEN** the header shows `all` and no part of `stats`

#### Scenario: Filter pill kept longest
- **WHEN** the containers view has the pills `running`, `stats` and `/pos`, and the header has room for only two of them
- **THEN** the header shows `running` and `/pos`, and not `stats`

#### Scenario: Breadcrumb shortened last
- **WHEN** no frame is drawn and the header has too little room for even the breadcrumb `drydock > containers > web > logs`
- **THEN** no pill is shown and the breadcrumb is shortened with an ellipsis at its end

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

### Requirement: Scrollbar lines
For a list view, the lines a scrollbar counts SHALL be the rows listed, after any filter, and the lines shown SHALL be the rows its body shows. For the logs and inspect views, they SHALL be the lines their scroll position counts (see "Scroll position in detail views"). The column header, the filter input and the empty-list message SHALL not count.

#### Scenario: Filtered list
- **WHEN** the frame is drawn and a filter narrows 60 rows to 15, all shown
- **THEN** no thumb is drawn

#### Scenario: Filter narrows a long list
- **WHEN** the frame is drawn, the list's body shows 20 rows and a filter narrows 200 rows to 40
- **THEN** a thumb is drawn, sized for 20 shown of 40

### Requirement: Scrollbar thumb size and position
The thumb's length SHALL be the content area's height × lines shown ÷ lines in total, rounded down, and at least one line. The thumb SHALL be at the top end of the track if and only if the first line is shown, and at the bottom end if and only if the last line is shown, whenever the track has at least two lines more than the thumb. In between, its position SHALL follow how far the view is scrolled, and SHALL never move up while the view scrolls down.

#### Scenario: Top of the output
- **WHEN** the frame's content area is 20 lines tall and the inspect view shows lines 1 to 20 of 100
- **THEN** the thumb is 4 lines long and starts on the content area's first line

#### Scenario: End of the output
- **WHEN** the same view shows lines 81 to 100 of 100
- **THEN** the thumb ends on the content area's last line

#### Scenario: One line from the top
- **WHEN** the same view shows lines 2 to 21 of 100
- **THEN** the thumb does not start on the content area's first line

#### Scenario: Very long output
- **WHEN** the frame's content area is 10 lines tall and the inspect view shows 9 of 2000 lines
- **THEN** the thumb is one line long

#### Scenario: Following logs
- **WHEN** the logs view is following and new lines arrive
- **THEN** the thumb stays at the bottom end of the track

### Requirement: Scrollbar beside the detail pane
While the detail pane is shown, the list's scroll track SHALL be the divider between the list and the pane, and the frame's right side SHALL be the plain border on every line.

#### Scenario: Long list beside the detail pane
- **WHEN** the detail pane is shown, the frame's content area is 21 lines tall, and the containers view lists 40 rows and its body shows 20 of them
- **THEN** the divider shows a thumb 10 lines long, and the frame's right side is the plain border on every line

#### Scenario: Pane shown, everything fits
- **WHEN** the detail pane is shown and the containers view lists 3 rows in a body that shows 20
- **THEN** neither the divider nor the frame's right side shows a thumb

### Requirement: Detail pane key in the help overlay
In every list view, the help overlay SHALL list `v` with the description `details` in its `Toggles` section, after the view's own toggles. It SHALL never be dimmed. The logs and inspect views SHALL NOT list it. The footer SHALL NOT show it.

#### Scenario: Containers help
- **WHEN** the user presses `?` in the containers view
- **THEN** the `Toggles` section lists `a`, `t`, `o`, `O` and then `v details`

#### Scenario: Volumes help
- **WHEN** the user presses `?` in the volumes view sorted by NAME, whose only toggles are the sort keys
- **THEN** the `Toggles` section lists `o sort in use`, `O reverse` and then `v details`

#### Scenario: Logs help
- **WHEN** the user presses `?` in a logs view
- **THEN** `v` is not listed

#### Scenario: Not in the footer
- **WHEN** the containers view is on top and no overlay is open
- **THEN** the footer does not show `v`

### Requirement: Action menu key in the help overlay
The help overlay SHALL list `.` with the description `actions` in its `Global` section in every view, after `?` and before `m`.

#### Scenario: Listed in Global
- **WHEN** the containers view is on top and the user presses `?`
- **THEN** the `Global` section lists `.` with `actions`, between `? help` and `m mouse`

#### Scenario: Listed in views without actions
- **WHEN** an inspect view is on top and the user presses `?`
- **THEN** the `Global` section still lists `. actions`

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

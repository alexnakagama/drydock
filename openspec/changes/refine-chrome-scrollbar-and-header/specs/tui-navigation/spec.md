# Spec Delta

## MODIFIED Requirements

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

### Requirement: Frame title
The frame's top edge SHALL show, near its left end, the breadcrumb without its leading `drydock` segment: the breadcrumb segments of every view on the stack, joined by ` > `. The top view's position (see "List position indicator" and "Scroll position in detail views") SHALL be shown near the right end. When both do not fit, the position SHALL be shown in full and the title shortened as "Frame title shortening" specifies.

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

## ADDED Requirements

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
The top view's mode indicators (for example `running`, `all`, `stats`, `sort mem`, `following` and an applied filter `/pos`) SHALL be shown in the header after the brand mark or breadcrumb, without brackets, each drawn as a pill: the text padded by one cell on each side, on a background distinct from the header bar. Without color, the padding SHALL still separate the pills from each other and from the breadcrumb.

#### Scenario: Containers view with stats sorted by memory
- **WHEN** the containers view lists all containers with stats on, sorted by MEM
- **THEN** the header shows the pills `all`, `stats` and `sort mem`, in that order, with no `[` or `]`

#### Scenario: Following logs
- **WHEN** the logs view of container `web` is following on a framed terminal
- **THEN** the header reads `drydock` followed by the pill `following`

#### Scenario: Without color
- **WHEN** the terminal shows no color and the containers view lists running containers with stats on
- **THEN** the header reads `drydock` followed by ` running ` and ` stats `, each padded by one cell, so the words stay apart

### Requirement: Header fits the terminal width
The header's left side SHALL fit the room its right side leaves, as "Active context in the header" specifies that room. A pill SHALL never be cut in the middle: while the left side is too wide, whole pills SHALL be dropped from the last one first, except that an applied filter's pill SHALL be dropped only after every other pill. Only once no pill is left SHALL the brand mark or breadcrumb be shortened with an ellipsis at its end.

#### Scenario: Pills dropped from the end
- **WHEN** the header has room for the breadcrumb and the `all` and `stats` pills but not for the `sort mem` pill after them
- **THEN** the header shows `all` and `stats` and no part of `sort mem`

#### Scenario: Filter pill kept longest
- **WHEN** the containers view has the pills `running`, `stats` and `/pos`, and the header has room for only two of them
- **THEN** the header shows `running` and `/pos`, and not `stats`

#### Scenario: Breadcrumb shortened last
- **WHEN** no frame is drawn and the header has too little room for even the breadcrumb `drydock > containers > web > logs`
- **THEN** no pill is shown and the breadcrumb is shortened with an ellipsis at its end

### Requirement: Frame scrollbar
While the frame is drawn and the top view has more lines than it shows (see "Scrollbar lines"), the frame's right side SHALL be a scroll track over the content area's lines: the frame's border with a thumb drawn as `┃` in the accent color. Otherwise the right side SHALL be the plain border. Without a frame no scrollbar SHALL be drawn.

#### Scenario: Long list
- **WHEN** the frame's content area is 21 lines tall, and the containers view lists 40 rows and its body shows 20 of them
- **THEN** the frame's right side shows a thumb 10 lines long (21 × 20 ÷ 40, rounded down), and the rest of the side is the plain border

#### Scenario: Everything fits
- **WHEN** the frame is drawn and the containers view lists 3 rows in a body that shows 20
- **THEN** the frame's right side is the plain border on every line, with no thumb

#### Scenario: Searching logs
- **WHEN** the frame is drawn, the logs view has 500 lines and a search matches 7 of them, all shown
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

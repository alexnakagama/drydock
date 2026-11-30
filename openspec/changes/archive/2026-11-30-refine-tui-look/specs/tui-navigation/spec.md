# Spec Delta

## ADDED Requirements

### Requirement: Framed content area
On terminals at least 12 lines tall and 40 columns wide, the application SHALL draw the content area inside a rounded border, on the line below the resource tab strip, down to the line above the status line. The content area SHALL be 2 columns narrower and 2 lines shorter than the frame. On smaller terminals no frame SHALL be drawn, and the content area SHALL fill the space between the tab strip and the status line as it would without a frame.

#### Scenario: Tall terminal
- **WHEN** the terminal is 100 columns wide and 30 lines tall
- **THEN** a rounded frame spans the full width from the third line to the line above the status line, and the content area inside it is 98 columns wide and 2 lines shorter than the frame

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
The frame's top edge SHALL show, near its left end, the top view's own breadcrumb segments joined by ` > `. The top view's position (see "List position indicator" and "Scroll position in detail views") SHALL be shown near the right end. When both do not fit, the position SHALL be shown in full and the title shortened with an ellipsis, or left out if no room is left for it.

#### Scenario: List view
- **WHEN** the frame is drawn, the containers view is on top, and the third of 12 rows is selected
- **THEN** the top edge reads `containers` at its left and `3/12` at its right

#### Scenario: Detail view
- **WHEN** the frame is drawn and the logs view of container `web` is on top
- **THEN** the title reads `web > logs`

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
- **WHEN** the logs view has 500 lines and a search matches 7 of them, all shown
- **THEN** the position counts only the matching lines and reads `1-7/7 · 100%`

#### Scenario: No lines
- **WHEN** the inspect view is loading, or the logs view shows `Waiting for log output…`
- **THEN** no position is shown

#### Scenario: Without a frame
- **WHEN** the terminal is too small for the frame and the inspect view shows lines 1 to 5 of 40
- **THEN** `1-5/40 · 12%` is shown at the right of the tab strip

## MODIFIED Requirements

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
- **THEN** the tab strip is not shown, and the header, status line and footer keep the lines they had without it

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

## REMOVED Requirements

### Requirement: Rule below the tab strip
**Reason**: On terminals at least 12 lines tall and 40 columns wide, the frame's top edge takes the rule's line. The rule remains only for tall terminals narrower than 40 columns, where no frame is drawn.
**Migration**: See "Framed content area" and "Rule below the tab strip without a frame".

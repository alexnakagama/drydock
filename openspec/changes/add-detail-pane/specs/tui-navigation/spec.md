# Spec Delta

## MODIFIED Requirements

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

### Requirement: Frame scrollbar
While the frame is drawn and the top view has more lines than it shows (see "Scrollbar lines"), the scroll track SHALL show a thumb drawn as `┃` in the accent color over the content area's lines; otherwise the track SHALL be the plain border. The track SHALL be the frame's right side, or the divider while the detail pane is shown (see "Scrollbar beside the detail pane"). Without a frame no scrollbar SHALL be drawn.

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

## ADDED Requirements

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
- **THEN** the `Toggles` section lists `a`, `t`, `o` and then `v details`

#### Scenario: Volumes help
- **WHEN** the user presses `?` in the volumes view, which has no toggles of its own
- **THEN** the overlay has a `Toggles` section holding `v details` only

#### Scenario: Logs help
- **WHEN** the user presses `?` in a logs view
- **THEN** `v` is not listed

#### Scenario: Not in the footer
- **WHEN** the containers view is on top and no overlay is open
- **THEN** the footer does not show `v`

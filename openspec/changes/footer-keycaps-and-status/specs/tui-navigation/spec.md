# Spec Delta

## ADDED Requirements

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
- **THEN** the footer line shows the success message at its left in place of the containers hints, and `: command`, `? help` and `q quit` at its right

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

## MODIFIED Requirements

### Requirement: Full-screen single-view layout
The application SHALL occupy the full terminal and display exactly one resource view at a time, with a header showing the current breadcrumb, a resource tab strip below the header, a main content area, and a footer line showing the key hints relevant to the active view. The footer line SHALL also hold the status area. There SHALL be no separate status line; references to the "status line" in other capabilities mean this status area.

#### Scenario: Application starts on the containers view
- **WHEN** the user launches drydock and the Docker engine is reachable
- **THEN** the containers view is displayed full-screen with the breadcrumb `drydock > containers` in the header, the `containers` tab highlighted in the tab strip, and its key hints in the footer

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

### Requirement: Status and error feedback
The application SHALL report the outcome of every user-triggered action in a status area at the left of the footer line: a transient success message on completion, and an error message containing the engine's error text on failure, without crashing or leaving the current view.

#### Scenario: Action fails
- **WHEN** the user stops a container and the engine returns an error
- **THEN** the status area shows an error including the engine's message, and the view stays usable

#### Scenario: Long-running action in progress
- **WHEN** an action takes longer than an instant (for example, pulling an image)
- **THEN** the status area shows an in-progress indicator until the action completes or fails, and the UI remains responsive

### Requirement: Footer hints fit the terminal width
The footer SHALL never cut a key hint in the middle. Its line SHALL hold a left group with the top view's hints and a right-aligned group with the global hints (`: command`, `? help`, `q quit`), at least two cells apart. The view's hints SHALL be kept in priority order while they fit, and while any was left out the `? help` hint SHALL read `? more`. When the global group alone does not fit, `: command` SHALL be left out first, then `q quit`.

#### Scenario: Wide terminal
- **WHEN** the terminal is wide enough for every hint of the containers view
- **THEN** the footer shows all of them at the left and `: command`, `? help` and `q quit` at the right

#### Scenario: Narrow terminal
- **WHEN** the terminal is 60 columns wide in the containers view
- **THEN** the footer shows the highest-priority container hints that fit at the left, and `: command`, `? more` and `q quit` at the right, and no hint is cut off

#### Scenario: Non-list views fit too
- **WHEN** the terminal is 60 columns wide in a logs view
- **THEN** the global hints are shown at the right and no hint is cut off

#### Scenario: Very narrow terminal
- **WHEN** the terminal is too narrow for all three global hints
- **THEN** `: command` is left out first and then `q quit`, and `? help` or `? more` is shown as long as it fits

#### Scenario: Input focused
- **WHEN** a filter, log search or prompt has the keyboard
- **THEN** the right group shows the input keys (`enter`, `esc`) in place of the global hints, and the view's hints are not shown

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

### Requirement: Framed content area
On terminals at least 12 lines tall and 40 columns wide, the application SHALL draw the content area inside a rounded border, on the line below the resource tab strip, down to the line above the footer line. The content area SHALL be 2 columns narrower and 2 lines shorter than the frame. On smaller terminals no frame SHALL be drawn, and the content area SHALL fill the space between the tab strip and the footer line as it would without a frame.

#### Scenario: Tall terminal
- **WHEN** the terminal is 100 columns wide and 30 lines tall
- **THEN** a rounded frame spans the full width from the third line to the line above the footer line, and the content area inside it is 98 columns wide and 2 lines shorter than the frame

#### Scenario: Short terminal
- **WHEN** the terminal is 11 lines tall
- **THEN** no frame is drawn and the content area starts directly below the tab strip

#### Scenario: Narrow terminal
- **WHEN** the terminal is 39 columns wide and 30 lines tall
- **THEN** no frame is drawn, and a horizontal rule is drawn below the tab strip

#### Scenario: Frame without color
- **WHEN** the terminal shows no color
- **THEN** the frame is still drawn with its border glyphs

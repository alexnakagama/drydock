# mouse-input Specification

## Purpose

Lets the user scroll, select rows, switch resources, run footer actions and move through long content with the mouse, as a complement to the keyboard that never bypasses its confirmations or input rules.

## Requirements

### Requirement: Mouse reporting
While the mouse is turned on, drydock SHALL ask the terminal to report button presses, button releases, motion while a button is held, and wheel steps. It SHALL NOT ask for motion while no button is held. While the mouse is turned off, it SHALL ask for no mouse events. A terminal that reports no mouse events SHALL leave every keyboard behavior unchanged.

#### Scenario: Mouse on
- **WHEN** drydock runs with the mouse turned on
- **THEN** clicks, drags and wheel steps reach drydock

#### Scenario: Mouse off
- **WHEN** the mouse is turned off
- **THEN** drydock asks the terminal for no mouse events, and a drag in the terminal selects text as it does outside drydock

#### Scenario: Back from a shell
- **WHEN** the mouse is on, the user opens a container shell with `x`, and exits it
- **THEN** clicks and wheel steps reach drydock again

### Requirement: Wheel moves the selection in lists
In a list view (containers, images, volumes, projects, networks), each wheel step down over the content area SHALL move the selection one row down, and each step up one row up, exactly as the down and up keys do. The list SHALL scroll to keep the selection shown. Horizontal wheel steps SHALL do nothing in a list view.

#### Scenario: Wheel down
- **WHEN** the containers view has its first row selected and the user turns the wheel down one step over the list
- **THEN** the second row is selected and the detail pane, when shown, shows it

#### Scenario: Wheel at the end
- **WHEN** the last row is selected and the user turns the wheel down
- **THEN** the selection stays on the last row

#### Scenario: Wheel scrolls a long list
- **WHEN** the list's body shows rows 1 to 20 of 40, row 20 is selected, and the user turns the wheel down one step
- **THEN** row 21 is selected and the body shows rows 2 to 21

### Requirement: Wheel scrolls logs and inspect
In the logs and inspect views, each wheel step down over the content area SHALL scroll the output three lines down, and each step up three lines up, without scrolling past either end. Each horizontal wheel step SHALL scroll sideways as the left and right arrow keys do. A logs view that wraps lines follows "Wheel in wrapped logs" instead. In the logs view, scrolling away from the newest line SHALL pause following, and scrolling back to it SHALL resume following, as the scrolling keys do.

#### Scenario: Wheel in inspect
- **WHEN** the inspect view shows lines 1 to 20 of 100 and the user turns the wheel down one step
- **THEN** the view shows lines 4 to 23

#### Scenario: Wheel near the top
- **WHEN** the inspect view shows lines 2 to 21 of 100 and the user turns the wheel up one step
- **THEN** the view shows lines 1 to 20

#### Scenario: Wheel pauses following
- **WHEN** the logs view is following and the user turns the wheel up one step
- **THEN** the view shows older lines, the header no longer indicates `following`, and new lines do not move the view

#### Scenario: Wheel resumes following
- **WHEN** following is paused three lines above the newest line and the user turns the wheel down one step
- **THEN** the newest line is shown and the header indicates `following`

#### Scenario: Horizontal wheel
- **WHEN** an inspect view's lines are wider than the content area and the user pushes the wheel right one step
- **THEN** the view scrolls right as one press of the right arrow key does

### Requirement: Wheel outside the content area
Wheel steps over the header, the tab strip, the frame's edges, the detail pane or the footer line SHALL do nothing.

#### Scenario: Wheel over the detail pane
- **WHEN** the detail pane is shown and the user turns the wheel over it
- **THEN** neither the selection nor the pane changes

#### Scenario: Wheel over the footer
- **WHEN** the user turns the wheel over the footer line
- **THEN** nothing changes

### Requirement: Click selects a row
In a list view, a left-button press on a row of the list's body SHALL select that row, as moving to it with the keyboard does. A press on the column header, the filter input, the empty-list message, or a blank line below the last row SHALL not change the selection; only a press on a sortable title acts (see list-sorting). A press on the row already selected SHALL do nothing. Marks SHALL not change.

#### Scenario: Click a row
- **WHEN** the containers view lists `web`, `db` and `cache` with `web` selected, and the user clicks the line showing `cache`
- **THEN** `cache` is selected and the detail pane, when shown, shows `cache`

#### Scenario: Click in a scrolled list
- **WHEN** the list's body shows rows 11 to 30 and the user clicks the body's first line
- **THEN** row 11 is selected

#### Scenario: Click the column header
- **WHEN** the user clicks the line holding the column titles
- **THEN** the selection does not change

#### Scenario: Click the gap between titles
- **WHEN** the user clicks a blank cell between two column titles
- **THEN** neither the order nor the selection changes

#### Scenario: Click below the rows
- **WHEN** the list has 3 rows in a body of 20 lines and the user clicks the tenth body line
- **THEN** the selection does not change

#### Scenario: Click keeps marks
- **WHEN** two rows are marked and the user clicks a third row
- **THEN** the third row is selected and the same two rows are still marked

### Requirement: Click switches resources
A left-button press on a tab of the tab strip SHALL switch to that tab's resource, as pressing its number key does. When that resource is active and its root view is the only view on the stack, the press SHALL do nothing. A press between two tabs, or beside the tabs, SHALL do nothing.

#### Scenario: Click a tab
- **WHEN** the containers view is shown and the user clicks the `3 volumes (5)` tab
- **THEN** the volumes view is shown and the `volumes` tab is highlighted

#### Scenario: Click a tab from a drill-down
- **WHEN** the user has drilled from images into the containers using an image and clicks the `images` tab
- **THEN** the stack is replaced by the images view, as pressing `2` does

#### Scenario: Click the active tab
- **WHEN** the containers view is the only view and the user clicks the `containers` tab
- **THEN** nothing changes, and the view keeps its filter and selection

#### Scenario: Short tab labels
- **WHEN** the terminal is too narrow for the full labels and the user clicks `2 im (34)`
- **THEN** the images view is shown

### Requirement: Click runs a footer hint
A left-button press on a hint shown in the footer line, on its keycap or on its description, SHALL act exactly as pressing that hint's key at that moment, with the same routing to an open overlay or a focused input. A press on the space between hints, on the status area or on the command bar's input SHALL do nothing. Only hints shown at the moment of the press SHALL respond.

#### Scenario: Click a view action
- **WHEN** a running container is selected and the user clicks `l logs` in the footer
- **THEN** the logs view of that container opens, as pressing `l` does

#### Scenario: Destructive action still confirms
- **WHEN** a container is selected and the user clicks `d delete` in the footer
- **THEN** the delete confirmation opens and nothing is deleted until the user confirms it

#### Scenario: Click the help hint
- **WHEN** the user clicks `? help` in the footer
- **THEN** the help overlay opens

#### Scenario: Close help from the footer
- **WHEN** the help overlay is open and the user clicks `esc close` in the footer
- **THEN** the help overlay closes

#### Scenario: Status shown
- **WHEN** the status area shows a message where view hints are otherwise shown, and the user clicks it
- **THEN** nothing changes

#### Scenario: Dropped hint
- **WHEN** the terminal is too narrow for `: command` and it is left out of the footer
- **THEN** no part of the footer line opens the command bar

### Requirement: Click on the scrollbar
While a scrollbar thumb is drawn, a left-button press on line N of the H lines of the scroll track SHALL scroll the view to the point (N − 1) ÷ (H − 1) of its range: the track's first line shows the first line and its last line shows the last. In a list view, the selection SHALL move to the row at that point. A press on the track with no thumb drawn SHALL do nothing.

#### Scenario: Click the bottom of the track
- **WHEN** the inspect view shows lines 1 to 20 of 100 and the user clicks the track's last line
- **THEN** the view shows lines 81 to 100

#### Scenario: Click the middle of a list's track
- **WHEN** the containers view lists 101 rows in a body showing 20, the track is 21 lines, and the user clicks its 11th line
- **THEN** row 51 is selected and shown

#### Scenario: Track beside the detail pane
- **WHEN** the detail pane is shown and the user clicks the divider's first line
- **THEN** the list's first row is selected

#### Scenario: Seek pauses following
- **WHEN** the logs view is following and the user clicks the track's first line
- **THEN** the oldest kept line is shown and following is paused

#### Scenario: No thumb
- **WHEN** every row fits in the body and the user clicks the frame's right side
- **THEN** nothing changes

### Requirement: Drag on the scrollbar
After a left-button press on the scroll track that scrolled the view (see "Click on the scrollbar"), moving with the button held SHALL keep scrolling the view as a press on the track's line level with the pointer would, with lines above or below the track counting as its first or last line, until the button is released.

#### Scenario: Drag the thumb
- **WHEN** the user presses on the track's first line and moves to its last line with the button held
- **THEN** the view follows the pointer and ends showing its last line

#### Scenario: Drag beyond the track
- **WHEN** the user drags from the track to a line below the frame
- **THEN** the view shows its last line and stays there until the button is released

#### Scenario: Release ends the drag
- **WHEN** the user releases the button after a drag and then moves the pointer
- **THEN** the view does not scroll

### Requirement: Mouse follows the keyboard's focus rules
While an overlay (command bar, help, confirmation, prompt or action menu) is open or an input is focused, wheel steps and presses SHALL do nothing except on a footer hint or an open action menu (see action-menu). Right presses SHALL act only on list rows (see action-menu); middle and other buttons never act. Presses on the header, the frame's edges other than the scroll track, the breadcrumb and the detail pane SHALL do nothing.

#### Scenario: Confirmation open
- **WHEN** the delete confirmation is open and the user clicks a row behind it
- **THEN** the selection does not change and the confirmation stays open

#### Scenario: Filtering
- **WHEN** the filter input is focused and the user turns the wheel over the list
- **THEN** the selection does not change and the filter input stays focused

#### Scenario: Right click
- **WHEN** the user right-clicks a row
- **THEN** that row is selected and the action menu opens for it

#### Scenario: Right click while filtering
- **WHEN** the filter input is focused and the user right-clicks a row
- **THEN** nothing changes and no menu opens

#### Scenario: Middle click
- **WHEN** the user middle-clicks a row
- **THEN** nothing changes

#### Scenario: Click the detail pane
- **WHEN** the detail pane is shown and the user clicks inside it
- **THEN** nothing changes

### Requirement: Toggling the mouse
In every view, pressing `m` while no text input is focused and no overlay is open SHALL turn the mouse off if it is on and on if it is off, for the rest of the session. While a text input is focused, `m` SHALL be typed into it. Each toggle SHALL show an informational status message, without the success or error glyph, naming the new state.

#### Scenario: Turn the mouse off
- **WHEN** the mouse is on and the user presses `m`
- **THEN** drydock asks the terminal for no mouse events and the status area says the mouse is off

#### Scenario: Turn the mouse back on
- **WHEN** the mouse is off and the user presses `m`
- **THEN** clicks and wheel steps reach drydock again and the status area says the mouse is on

#### Scenario: In the logs view
- **WHEN** the logs view is on top and the user presses `m`
- **THEN** the mouse is toggled

#### Scenario: Typing in a filter
- **WHEN** the filter input is focused and the user types `m`
- **THEN** `m` is added to the filter and the mouse setting does not change

### Requirement: Mouse key in the help overlay
The help overlay SHALL list `m` with the description `mouse` in its `Global` section in every view. The footer SHALL NOT show it.

#### Scenario: Help lists the key
- **WHEN** the user presses `?` in the inspect view
- **THEN** the `Global` section lists `m mouse`

#### Scenario: Not in the footer
- **WHEN** the containers view is on top and no overlay is open
- **THEN** the footer does not show `m`

### Requirement: Wheel in wrapped logs
While the logs view wraps lines, each wheel step over the content area SHALL scroll three screen rows instead of three lines, and horizontal wheel steps SHALL do nothing. Following SHALL pause and resume as it does for the other wheel steps.

#### Scenario: Wheel in wrapped logs
- **WHEN** the logs view wraps lines, a 10-row line is at the top of the window starting with its first row, and the user turns the wheel down one step
- **THEN** the window starts with that line's fourth row

#### Scenario: Horizontal wheel in wrapped logs
- **WHEN** the logs view wraps lines and the user pushes the wheel right one step
- **THEN** nothing scrolls

#### Scenario: Wheel resumes following in wrapped logs
- **WHEN** the logs view wraps lines, following is paused two rows above the end, and the user turns the wheel down one step
- **THEN** the last row of the newest line is shown at the bottom and the header shows `following`

# Spec Delta

## MODIFIED Requirements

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

# Spec Delta

## MODIFIED Requirements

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

## ADDED Requirements

### Requirement: Action menu key in the help overlay
The help overlay SHALL list `.` with the description `actions` in its `Global` section in every view, after `?` and before `m`.

#### Scenario: Listed in Global
- **WHEN** the containers view is on top and the user presses `?`
- **THEN** the `Global` section lists `.` with `actions`, between `? help` and `m mouse`

#### Scenario: Listed in views without actions
- **WHEN** an inspect view is on top and the user presses `?`
- **THEN** the `Global` section still lists `. actions`

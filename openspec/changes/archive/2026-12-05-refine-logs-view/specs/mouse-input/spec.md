# Spec Delta

## MODIFIED Requirements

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

## ADDED Requirements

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

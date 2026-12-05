# Spec Delta

## MODIFIED Requirements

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

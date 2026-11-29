# Spec Delta

## MODIFIED Requirements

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

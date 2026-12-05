# list-sorting Specification

## Purpose

Lets the user choose, reverse and see the row order of every resource list view, using rules that every view shares: a natural direction for each column, ties broken by name, and rows with no value always last.

## Requirements

### Requirement: Sortable columns
Each list view SHALL be sortable by these columns only, which also make up the order `o` cycles through:
- containers: NAME, CPU, MEM
- images: REPOSITORY:TAG, SIZE, CREATED, IN USE
- volumes: NAME, IN USE
- networks: NAME, IN USE
- projects: PROJECT, STATE

Every other column SHALL NOT be sortable.

#### Scenario: Images columns
- **WHEN** the images view is sorted by REPOSITORY:TAG and the user presses `o` four times
- **THEN** the rows are sorted by SIZE, then CREATED, then IN USE, then REPOSITORY:TAG again

#### Scenario: Unsortable column
- **WHEN** the user cycles the volumes view's order with `o`
- **THEN** only NAME and IN USE are ever chosen, never DRIVER or MOUNTPOINT

### Requirement: Default order
When drydock starts and no sort order has been saved for a view, that view SHALL be sorted by its first sortable column (NAME, REPOSITORY:TAG or PROJECT) A→Z.

#### Scenario: First run
- **WHEN** drydock starts with no saved settings and the user opens the volumes view
- **THEN** the volumes are listed by name A→Z and the NAME title carries `▲`

### Requirement: Cycling the sort column
Pressing `o` in a list view SHALL sort by the next sortable column, wrapping from the last column back to the first, in that column's natural direction. The footer hint for `o` SHALL read `sort ` followed by the next column's label: `name`, `cpu` or `mem` in containers; `name`, `size`, `created` or `in use` in images; `name` or `in use` in volumes and networks; `name` or `state` in projects.

#### Scenario: Hint names the next column
- **WHEN** the images view is sorted by REPOSITORY:TAG
- **THEN** the footer hint reads `o sort size`

#### Scenario: Choosing a column resets the direction
- **WHEN** the images view is sorted by SIZE reversed (smallest first) and the user presses `o`
- **THEN** the rows are sorted by CREATED, newest first

#### Scenario: Empty list
- **WHEN** the volumes view lists no rows and the user presses `o`
- **THEN** the order changes to IN USE and the empty-list message is still shown

### Requirement: Natural direction
Each sortable column SHALL have a natural direction: names A→Z; SIZE, IN USE, CPU and MEM largest first; CREATED newest first; project STATE most active first.

#### Scenario: Largest image first
- **WHEN** the images view is sorted by SIZE and `postgres:16` is 430 MB, `redis:7` 117 MB and `alpine:3` 8 MB
- **THEN** the rows are listed as `postgres:16`, `redis:7`, `alpine:3`

#### Scenario: Newest image first
- **WHEN** the images view is sorted by CREATED and `app:2` was created 2 hours ago and `app:1` 3 days ago
- **THEN** `app:2` is listed before `app:1`

### Requirement: Activity order of project states
Sorting by project STATE SHALL order projects running, partial, exited in the natural direction, and exited, partial, running reversed. Projects in the same state SHALL be ordered as the tie rule says.

#### Scenario: Projects by state
- **WHEN** the projects view is sorted by STATE and `blog` is exited, `shop` partial and `myapp` running
- **THEN** the rows are listed as `myapp`, `shop`, `blog`

### Requirement: Reversing the order
Pressing `O` in a list view SHALL reverse the direction of the current sort column and keep the column. Pressing it again SHALL restore the natural direction. The footer SHALL show the hint `O reverse` after the `o` hint, and SHALL drop it before every other view hint when the footer is too narrow.

#### Scenario: Unused volumes first
- **WHEN** the volumes view is sorted by IN USE and the user presses `O`
- **THEN** volumes with IN USE 0 are listed first and the IN USE title carries `▲`

#### Scenario: Reverse twice
- **WHEN** the images view is sorted by SIZE and the user presses `O` twice
- **THEN** the rows are listed largest first again

#### Scenario: Reverse names
- **WHEN** the networks view is sorted by NAME and the user presses `O`
- **THEN** the networks are listed Z→A

#### Scenario: Narrow footer
- **WHEN** the footer of the volumes view is too narrow for every view hint
- **THEN** `O reverse` is left out first, and help still lists `O`

### Requirement: Ties and rows without a value
Rows that compare equal on the sort column SHALL be ordered by name A→Z (reference A→Z in images, project name in projects), then by ID, in either direction. Rows whose sorted cell shows no value (`-`) SHALL come after every row with a value, in either direction.

#### Scenario: Ties keep name order when reversed
- **WHEN** the volumes view is sorted by IN USE reversed and `cache` and `data` both show IN USE 0
- **THEN** `cache` is listed before `data`

#### Scenario: Placeholders last when reversed
- **WHEN** the containers view is in "all" mode, sorted by CPU reversed, exited `old` shows `-` and running `web` shows `0.0%`
- **THEN** `old` is listed after `web`

### Requirement: Dangling images under the default column
While the images view is sorted by REPOSITORY:TAG, dangling images SHALL be listed after every tagged image, in either direction. Under any other column, dangling images SHALL be ordered like every other image.

#### Scenario: Dangling last by reference
- **WHEN** dangling images are shown and the images view is sorted by REPOSITORY:TAG reversed
- **THEN** the tagged images are listed Z→A, followed by the `<none>:<none>` rows

#### Scenario: Dangling by size
- **WHEN** dangling images are shown, the images view is sorted by SIZE, and a dangling image is the largest
- **THEN** that `<none>:<none>` row is listed first

### Requirement: Sort marker in the column title
The title of the column the rows are sorted by SHALL be followed by a space and `▲` when values grow down the list (A→Z, smallest, oldest, or exited projects first) or `▼` when they shrink. The marker SHALL be shown under every order, including the default, and with or without color. No other title SHALL carry a marker.

#### Scenario: Default order marker
- **WHEN** the containers view is sorted by NAME in its natural direction
- **THEN** the NAME title reads `NAME ▲` and no other title has a marker

#### Scenario: Descending marker
- **WHEN** the images view is sorted by SIZE in its natural direction
- **THEN** the SIZE title reads `SIZE ▼`

#### Scenario: Column width includes the marker
- **WHEN** the volumes view is sorted by IN USE and every IN USE value is one digit wide
- **THEN** the IN USE column is wide enough to show `IN USE ▼` in full

### Requirement: Clicking a column title
With the mouse turned on, a left-button press on the title of a sortable column SHALL sort by that column in its natural direction, and a press on the title of the column already sorted on SHALL reverse its direction, as `O` does. A title is the cells its text and marker are drawn on; a press on any other cell of the title line, including blank cells inside a wide column or the alignment padding before a right-aligned title, SHALL do nothing. The selection and marks SHALL not change.

#### Scenario: Click to sort by size
- **WHEN** the images view is sorted by REPOSITORY:TAG and the user clicks the `SIZE` title
- **THEN** the rows are sorted by SIZE, largest first, and the title reads `SIZE ▼`

#### Scenario: Click the sorted title
- **WHEN** the images view is sorted by SIZE and the user clicks `SIZE ▼`
- **THEN** the rows are sorted smallest first and the title reads `SIZE ▲`

#### Scenario: Click beside a right-aligned title
- **WHEN** the images view's SIZE column is wider than `SIZE`, and the user clicks a blank cell left of the right-aligned `SIZE` title
- **THEN** the order does not change

#### Scenario: Click an unsortable title
- **WHEN** the user clicks the `MOUNTPOINT` title in the volumes view
- **THEN** the order, the selection and the marks do not change

#### Scenario: Click while filtering
- **WHEN** the filter input is focused and the user clicks the `SIZE` title
- **THEN** the order does not change and the filter input stays focused

#### Scenario: Click saves the order
- **WHEN** the user clicks the `SIZE` title in the images view and does not quit
- **THEN** within a second the settings file records the images sorted by SIZE

#### Scenario: Mouse turned off
- **WHEN** the mouse is turned off with `m`
- **THEN** drydock receives no clicks and the order changes only with `o` and `O`

### Requirement: Re-sorting keeps the selection
Whenever the rows are re-sorted, because the user changed the order or because the values sorted on changed, the selected resource SHALL stay selected and marked rows SHALL stay marked. A filter SHALL keep applying to the re-sorted rows.

#### Scenario: Selection follows the image
- **WHEN** `redis:7` is selected, in the third row, and the user sorts the images view by SIZE, which moves it to the first row
- **THEN** `redis:7` is still selected

#### Scenario: Live change of IN USE
- **WHEN** the volumes view is sorted by IN USE and a container mounting `pgdata` is created elsewhere
- **THEN** `pgdata` moves to its new position without user input and stays selected if it was

#### Scenario: Filter kept
- **WHEN** the images filter `red` is applied and the user presses `o`
- **THEN** only images matching `red` are listed, in the new order

### Requirement: Order kept per view
Each kind of list view SHALL keep its own sort column and direction for the rest of the session: reopening it with a number key, `Tab`, a click on a tab or the command bar SHALL show it in the order it was left in. Every containers view, including drill-downs, SHALL share one order. The order SHALL be saved between runs, as the saved-preferences capability specifies.

#### Scenario: Images order kept when switching
- **WHEN** the user sorts images by CREATED, switches to volumes, and returns with `2`
- **THEN** the images view is sorted by CREATED

#### Scenario: Independent views
- **WHEN** the volumes view is sorted by IN USE and the user opens the networks view for the first time this run, with nothing saved
- **THEN** the networks view is sorted by NAME

### Requirement: Sort keys in help
The help overlay of every list view SHALL list `o`, with the same description as its footer hint, and `O`, described as `reverse`, in its `Toggles` section.

#### Scenario: Help in the projects view
- **WHEN** the projects view is sorted by PROJECT and the user presses `?`
- **THEN** the `Toggles` section lists `o sort state` and `O reverse`

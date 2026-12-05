# bulk-selection Specification

## Purpose

Lets the user mark several rows in a resource list view and act on all of them with one key press, with one confirmation for deletes and one report of the outcome, while never acting on rows the user cannot see.

## Requirements

### Requirement: Views that support marking
The containers views (the root view and every drill-down), the images view, the volumes view and the networks view SHALL support marking rows. The projects view, logs views and inspect views SHALL NOT; in them `Space` and `Ctrl+A` SHALL do nothing.

#### Scenario: Marking in a drill-down
- **WHEN** the user opens the containers using image `nginx:1.27` and presses `Space`
- **THEN** the selected container is marked

#### Scenario: No marking in the projects view
- **WHEN** the user presses `Space` in the projects view
- **THEN** no row is marked and nothing else changes

### Requirement: Mark and unmark a row
In a view that supports marking, `Space` SHALL toggle the mark of the selected row and then move the selection down one row, staying put on the last row. With no row listed, `Space` SHALL do nothing.

#### Scenario: Mark and move down
- **WHEN** the containers view lists `api`, `db` and `web`, `api` is selected and the user presses `Space`
- **THEN** `api` is marked and `db` is selected

#### Scenario: Unmark
- **WHEN** `db` is marked and selected and the user presses `Space`
- **THEN** `db` is no longer marked

#### Scenario: Last row
- **WHEN** the last listed row is selected and the user presses `Space`
- **THEN** the row is marked and stays selected

### Requirement: Mark every listed row
`Ctrl+A` SHALL mark every listed row that can be marked. When every such listed row is already marked, it SHALL unmark them instead. Rows hidden by a filter or the `a` toggle SHALL keep their mark state either way.

#### Scenario: Mark all
- **WHEN** a filter lists 3 of 10 containers, none marked, and the user presses `Ctrl+A`
- **THEN** the 3 listed containers are marked and the other 7 are not

#### Scenario: Unmark all
- **WHEN** every listed row is marked and the user presses `Ctrl+A`
- **THEN** every listed row is unmarked

#### Scenario: Partly marked
- **WHEN** 2 of 5 listed rows are marked and the user presses `Ctrl+A`
- **THEN** all 5 listed rows are marked

### Requirement: Marks keys ignored while typing
`Space` and `Ctrl+A` SHALL be typed into a focused filter, prompt or command bar, never mark rows.

#### Scenario: Space in the filter
- **WHEN** the filter input is focused and the user presses `Space`
- **THEN** a space is added to the filter text and no row is marked

### Requirement: Mark glyph
A marked row SHALL show `✓` in the gutter cell between the selection marker column and the first column, on the selected row as well as on the others. An unmarked row SHALL leave that cell blank. The mark SHALL be readable without color.

#### Scenario: Marked rows
- **WHEN** `db` and `web` are marked and `web` is selected
- **THEN** the `db` row starts with a blank cell followed by `✓`, and the `web` row starts with `▌` followed by `✓`

#### Scenario: No color
- **WHEN** `NO_COLOR` is set and `db` is marked
- **THEN** the `db` row still shows `✓`

### Requirement: Marks follow their resource
Marks SHALL be kept by resource identity, so a marked row stays marked when the list refreshes, re-sorts, changes columns (the stats toggle) or changes what it lists (the `a` toggle or a filter). A mark SHALL be dropped when its resource disappears from the engine, or, in a drill-down, when it leaves the drill-down's scope (for example a container detached from the network the drill-down lists).

#### Scenario: Survives a state change
- **WHEN** marked container `web` stops
- **THEN** `web` is still marked

#### Scenario: Survives re-sorting
- **WHEN** the view is sorted by CPU, `worker` is marked, and a stats refresh moves `worker` to another row
- **THEN** `worker` is still marked in its new position

#### Scenario: Container leaves a drill-down's scope
- **WHEN** marked container `web` is listed in the drill-down of network `app_net` and is disconnected from `app_net`
- **THEN** `web` is no longer listed or marked in that drill-down

#### Scenario: Resource removed
- **WHEN** marked container `old` is removed from the engine
- **THEN** its mark is gone, and if `old` is recreated under the same name it is not marked

### Requirement: Marks belong to one view
Each view SHALL keep its own marks. Marks SHALL be dropped when their view leaves the stack: switching resources (but not pressing the number of the active resource at its root view, which changes nothing), reopening a resource with the command bar, or closing a drill-down. A view below a drill-down SHALL keep its marks while the drill-down is open. Marks SHALL NOT be saved between runs.

#### Scenario: Drill-down does not share marks
- **WHEN** `web` is marked in the root containers view and the user opens a drill-down listing `web`
- **THEN** `web` is not marked in the drill-down

#### Scenario: Back from a drill-down
- **WHEN** images `a` and `b` are marked, the user opens the containers using `a` and then presses Esc
- **THEN** images `a` and `b` are still marked

#### Scenario: Switching resources
- **WHEN** volumes are marked and the user presses `1` then `3`
- **THEN** the volumes view has no marked row

### Requirement: Clear marks with Esc
When no text input is focused, no filter is applied and the view has marked rows, Esc SHALL unmark every row of the view, listed or hidden, and SHALL NOT go back. With a filter applied, Esc SHALL clear the filter first and keep the marks.

#### Scenario: Esc clears marks
- **WHEN** 3 containers are marked, no filter is applied, and the user presses Esc in a drill-down
- **THEN** no row is marked and the drill-down stays open

#### Scenario: Filter cleared first
- **WHEN** a filter is applied, 2 rows are marked, and the user presses Esc
- **THEN** the filter is cleared and both rows are still marked

### Requirement: Bulk keys act on listed marked rows
While at least one listed row is marked, the bulk keys of a view SHALL act on every listed marked row instead of the selected row, which SHALL be included only if it is marked. Marked rows hidden by a filter or the `a` toggle SHALL NOT be acted on. With no row marked, every key SHALL act on the selected row as before.

#### Scenario: Selected row not marked
- **WHEN** `api` and `db` are marked, `web` is selected and unmarked, and the user presses `r`
- **THEN** `api` and `db` are restarted and `web` is not

#### Scenario: Hidden marked row
- **WHEN** `api`, `db` and `web` are marked and a filter hides `web`, and the user presses `s`
- **THEN** only `api` and `db` are acted on

### Requirement: Every marked row hidden
When rows are marked but none of them is listed, a bulk key SHALL NOT act on any row, the selected one included, and SHALL show an error saying how many marked rows are hidden and that Esc clears the filter, or the marks when no filter is applied.

#### Scenario: All marks hidden
- **WHEN** `web` and `db` are marked, a filter hides both, and the user presses `d`
- **THEN** no dialog opens, nothing is removed, and the status line shows an error that 2 marked rows are hidden

### Requirement: Keys that ignore marks
Keys that open a view or work on one row (`l` logs, `i` inspect, `x` shell, `Enter`), and keys with a scope of their own (`P` prune, `a`, `t`, `o`, `O`, `/`, image `p` pull, volume `c` create), SHALL behave the same whether or not rows are marked.

#### Scenario: Logs with marks
- **WHEN** `api` and `db` are marked, `web` is selected, and the user presses `l`
- **THEN** the logs of `web` open

#### Scenario: Prune with marks
- **WHEN** one stopped container is marked and the user presses `P`
- **THEN** the prune preview lists every stopped container in the view's scope, as without marks

#### Scenario: Sort with marks
- **WHEN** `api` and `db` are marked and the user presses `O`
- **THEN** the order is reversed and `api` and `db` stay marked

### Requirement: Bulk start and stop containers
With marked containers listed, `s` SHALL stop every listed marked running container when at least one is running; otherwise it SHALL start every listed marked created or exited container. The others SHALL be skipped. When no listed marked container can be stopped or started, `s` SHALL show an error and act on none.

#### Scenario: Mixed states stop
- **WHEN** marked `api` and `web` are running and marked `old` is exited, and the user presses `s`
- **THEN** `api` and `web` are stopped, `old` is not started, and the result counts 1 skipped

#### Scenario: All stopped start
- **WHEN** marked `api` is exited and marked `db` is created, and the user presses `s`
- **THEN** both are started

#### Scenario: Paused never stopped
- **WHEN** marked `web` is running and marked `cache` is paused, and the user presses `s`
- **THEN** `web` is stopped and `cache` is skipped

#### Scenario: Nothing applies
- **WHEN** every listed marked container is paused or dead and the user presses `s`
- **THEN** the status line shows an error and no container is acted on

### Requirement: Bulk pause and unpause containers
With marked containers listed, `p` SHALL pause every listed marked running container when at least one is running; otherwise it SHALL unpause every listed marked paused container. The others SHALL be skipped. When no listed marked container can be paused or unpaused, `p` SHALL show an error and act on none.

#### Scenario: Pause the running ones
- **WHEN** marked `api` is running, marked `cache` is paused and marked `old` is exited, and the user presses `p`
- **THEN** `api` is paused, and `cache` and `old` are skipped

#### Scenario: Unpause
- **WHEN** marked `api` and `cache` are paused and the user presses `p`
- **THEN** both are unpaused

### Requirement: Bulk restart containers
With marked containers listed, `r` SHALL restart every listed marked container that is not paused, and skip the paused ones. When every listed marked container is paused, `r` SHALL show an error and act on none.

#### Scenario: Restart skips paused
- **WHEN** marked `api` is running, marked `old` is exited and marked `cache` is paused, and the user presses `r`
- **THEN** `api` and `old` are restarted and `cache` is skipped

### Requirement: Bulk delete containers
With marked containers listed, `d` SHALL ask for confirmation once and, if confirmed, remove every listed marked container, keeping their volumes. Running, paused and restarting containers SHALL be force-removed, as a single delete does, and the dialog SHALL say which ones.

#### Scenario: Delete marked containers
- **WHEN** marked `old` is exited and marked `web` is running, and the user presses `d` and confirms
- **THEN** the dialog says that `web` will be force-removed and volumes are kept, and both containers are removed

#### Scenario: Cancelled
- **WHEN** the user presses `d` with 3 containers marked and then presses `n`
- **THEN** no container is removed and the 3 containers stay marked

#### Scenario: Already gone
- **WHEN** a marked container is removed by another client after the dialog opened and the user confirms
- **THEN** it is counted as already gone, not as a failure

### Requirement: Bulk delete images
With marked image rows listed, `d` SHALL ask for confirmation once and, if confirmed, remove the marked rows one after another, each with the rules of a single delete: a reference whose image keeps other references is only untagged, and an image used by a container is refused by the engine. When every reference of an image is marked, the image itself SHALL be removed.

#### Scenario: Untag and remove
- **WHEN** image `nginx` has tags `1.27` and `latest`, only `nginx:1.27` is marked, and the user confirms `d`
- **THEN** the dialog says `nginx:1.27` will only be untagged, and the image stays tagged as `nginx:latest`

#### Scenario: Every tag marked
- **WHEN** `nginx:1.27` and `nginx:latest` both refer to one image, both are marked, and the user confirms `d`
- **THEN** both tags are removed and so is the image, without reporting a change of references

#### Scenario: Image moved meanwhile
- **WHEN** marked `app:dev` is retagged to another image after the dialog opened and the user confirms
- **THEN** `app:dev` is not removed and is reported as failed, and the other marked images are still removed

### Requirement: Bulk delete volumes
With marked volumes listed, `d` SHALL ask for confirmation once and, if confirmed, remove every listed marked volume without force, checking each against the snapshot as a single delete does. The dialog SHALL name the marked volumes that are mounted by a container, which the engine will refuse to remove.

#### Scenario: Volume in use
- **WHEN** marked `cache` is unused, marked `pgdata` is mounted by `db`, and the user confirms `d`
- **THEN** the dialog warns that `pgdata` is in use, `cache` is removed, and `pgdata` is reported as failed

### Requirement: Bulk delete networks
With marked networks listed, `d` SHALL ask for confirmation once and, if confirmed, remove every listed marked network without force, checking each as a single delete does. The dialog SHALL name the marked networks that have containers attached.

#### Scenario: Network with running container
- **WHEN** marked `old_net` has no container and marked `app_net` has a running container attached, and the user confirms `d`
- **THEN** `old_net` is removed and `app_net` is refused by the engine and reported as failed

### Requirement: Built-in networks cannot be marked
Built-in networks (`bridge`, `host`, `none` and the Swarm ingress network) SHALL NOT be marked. `Space` on one SHALL show an error and still move the selection down; `Ctrl+A` SHALL skip them, and treat the listed rows as all marked when every other listed network is marked.

#### Scenario: Space on bridge
- **WHEN** `bridge` is selected and the user presses `Space`
- **THEN** `bridge` is not marked, an error says built-in networks cannot be marked, and the next row is selected

#### Scenario: Mark all networks
- **WHEN** the networks view lists `bridge`, `host`, `none` and `app_net` and the user presses `Ctrl+A`
- **THEN** only `app_net` is marked

### Requirement: Bulk confirmation dialog
A bulk delete dialog SHALL have a title that counts the targets, such as `Delete 4 containers?`, and SHALL list at most 10 of them by name in the view's order, one per line, followed by `… and N more` when there are more. Warnings (force removal, untag only, in use) SHALL name the affected rows, listing at most 3 and counting the rest.

#### Scenario: Long list
- **WHEN** 25 containers are marked and the user presses `d`
- **THEN** the dialog title reads `Delete 25 containers?`, it lists 10 names, then `… and 15 more`

#### Scenario: One marked row
- **WHEN** exactly one container is marked and the user presses `d`
- **THEN** the dialog is titled `Delete 1 container?` and acts on that container, not on the selected row

### Requirement: Bulk action outcome
A bulk action SHALL carry on past failures. On success, the status line SHALL report how many rows were acted on and how many were skipped, for example `stopped 3 containers, 1 skipped`. When any row fails, it SHALL show an error that counts the outcomes, names the failed rows (at most 3) and shows the first error.

#### Scenario: All succeed
- **WHEN** the user restarts 4 marked containers and all succeed
- **THEN** the status line shows `restarted 4 containers`

#### Scenario: Some fail
- **WHEN** 3 marked volumes are deleted and `pgdata` fails because it is in use
- **THEN** the status line shows an error counting 2 removed and 1 failed, naming `pgdata` and the engine's error

### Requirement: Marks kept after an action
Bulk actions SHALL NOT clear the marks. A row stays marked until the user unmarks it, presses Esc to clear the marks, or its resource disappears.

#### Scenario: Stop then delete
- **WHEN** the user marks `api` and `web`, presses `s` to stop them, then presses `d`
- **THEN** the delete dialog lists `api` and `web`

### Requirement: Bulk footer hints
While listed rows are marked, the footer hint of each bulk key SHALL name its action and the number of rows it would act on, for example `s stop 3` or `d delete 4`, and SHALL be hidden when no listed marked row can take the action. Hints of keys that ignore marks SHALL follow the selected row as before.

#### Scenario: Stop count
- **WHEN** marked `api` and `web` are running and marked `old` is exited
- **THEN** the footer shows `s stop 2`, `p pause 2`, `r restart 3` and `d delete 3`

#### Scenario: Paused only
- **WHEN** every listed marked container is paused
- **THEN** the footer shows `p unpause N` and hides `s` and `r`

### Requirement: Marking keys in help
The help overlay of each view that supports marking SHALL list `Space` (mark) and `Ctrl+A` (mark all), never dimmed. The footer SHALL NOT show hints for them, so the footer of a view with no marked row is unchanged.

#### Scenario: Help lists marking keys
- **WHEN** the user presses `?` in the volumes view
- **THEN** the help lists `space` mark and `ctrl+a` mark all

#### Scenario: Footer without marks
- **WHEN** no row is marked in the containers view
- **THEN** the footer shows the same hints as before this change

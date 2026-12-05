# Spec Delta

## MODIFIED Requirements

### Requirement: Container list
The containers view SHALL list containers with the columns NAME, IMAGE, STATUS, and PORTS, sorted by name A→Z unless another order is chosen with `o` or `O` (see "Stats sort cycle" and list-sorting), showing only running containers by default. While stats are shown (see "Stats toggle"), the PORTS column SHALL be replaced by the CPU and MEM columns. While the Compose column is shown (see "Compose column"), it SHALL follow NAME.

#### Scenario: Default list shows running containers
- **WHEN** the engine has running containers `web` and `db` and a stopped container `old`
- **THEN** the containers view lists `db` and `web` and does not list `old`

#### Scenario: Ports column
- **WHEN** container `web` publishes host port 8080 to container port 80/tcp
- **THEN** its PORTS cell shows `8080->80/tcp`

#### Scenario: Ports column deduplicates address families
- **WHEN** `web` publishes 8080->80/tcp on both IPv4 and IPv6
- **THEN** its PORTS cell shows `8080->80/tcp` once

#### Scenario: Exposed but unpublished port
- **WHEN** container `db` exposes port 5432/tcp without publishing it
- **THEN** its PORTS cell shows `5432/tcp`

#### Scenario: No containers
- **WHEN** there are no containers to show
- **THEN** the view shows an empty-state message instead of an empty table

#### Scenario: Columns while stats are shown
- **WHEN** stats are shown and no container carries a Compose project label
- **THEN** the columns are NAME, IMAGE, STATUS, CPU and MEM, and no PORTS column is shown

#### Scenario: Columns with Compose containers
- **WHEN** a container carries a Compose project label and stats are not shown
- **THEN** the root containers view's columns are NAME, PROJECT, IMAGE, STATUS and PORTS

### Requirement: Stats toggle
The containers view SHALL switch between showing the PORTS column and showing the CPU and MEM stats columns when the user presses `t`. Stats SHALL be off when drydock starts, unless saved settings turn them on (see saved-preferences). While stats are shown, the header SHALL indicate `stats`. The footer hint for `t` SHALL name what pressing it would show: `stats` while stats are off and `ports` while they are on. Turning stats off SHALL reset a CPU or MEM order to name A→Z.

#### Scenario: Turn stats on
- **WHEN** stats are off and the user presses `t` in a containers view
- **THEN** the PORTS column is replaced by CPU and MEM, the header indicates `stats`, the footer hint reads `t ports`, and the rows stay sorted by name

#### Scenario: Turn stats off
- **WHEN** stats are on and the user presses `t`
- **THEN** the CPU and MEM columns are replaced by PORTS, the header no longer indicates `stats`, and the footer hint reads `t stats`

#### Scenario: Turn stats off while sorted by CPU
- **WHEN** the rows are sorted by CPU and the user presses `t`
- **THEN** stats are turned off, the rows are sorted by name A→Z, the NAME title reads `NAME ▲`, and the footer hint reads `o sort cpu`

#### Scenario: Turn stats off while sorted by name reversed
- **WHEN** stats are on, the rows are sorted by name Z→A, and the user presses `t`
- **THEN** stats are turned off and the rows stay sorted Z→A

#### Scenario: Off at startup
- **WHEN** drydock starts with no saved settings
- **THEN** the containers view shows the PORTS column and no stats are read from the engine

#### Scenario: On at startup when saved
- **WHEN** drydock starts and the saved settings have stats on
- **THEN** the containers view shows CPU and MEM and stats are read from the engine

#### Scenario: Help lists the toggle
- **WHEN** the user opens help in a containers view
- **THEN** the `t` key is listed

#### Scenario: Narrow footer
- **WHEN** the footer is too narrow for every hint of the containers view
- **THEN** the `O` hint is dropped first, the `o` hint next and the `t` hint after it, before the other view hints, and help still lists all three

### Requirement: Stats sort cycle
The containers view SHALL change the sort order when the user presses `o`, cycling name → CPU → MEM → name, each in its natural direction (see list-sorting). The order SHALL be name when drydock starts, unless saved settings choose another (see saved-preferences). Choosing CPU or MEM while stats are off SHALL turn stats on, as `t` would. Choosing name SHALL leave stats as they are. The footer hint for `o` SHALL name the order the next press would choose: `sort cpu`, `sort mem` or `sort name`.

#### Scenario: Sort by CPU from the default view
- **WHEN** stats are off, the rows are sorted by name, and the user presses `o`
- **THEN** stats are turned on, the rows are sorted by CPU, and the footer hints read `o sort mem` and `t ports`

#### Scenario: CPU to MEM
- **WHEN** the rows are sorted by CPU and the user presses `o`
- **THEN** the rows are sorted by MEM and the footer hint reads `o sort name`

#### Scenario: MEM back to name
- **WHEN** the rows are sorted by MEM and the user presses `o`
- **THEN** the rows are sorted by name A→Z, stats stay on, and the footer hint reads `o sort cpu`

#### Scenario: Reversed MEM back to name
- **WHEN** the rows are sorted by MEM reversed and the user presses `o`
- **THEN** the rows are sorted by name A→Z, not Z→A

#### Scenario: Name order at startup
- **WHEN** drydock starts with no saved settings
- **THEN** the containers view is sorted by name and the footer hint reads `o sort cpu`

#### Scenario: Saved order at startup
- **WHEN** drydock starts and the saved sort order is CPU
- **THEN** the containers view shows stats, is sorted by CPU, and the footer hint reads `o sort mem`

#### Scenario: Help lists the sort key
- **WHEN** the user opens help in a containers view
- **THEN** the `o` and `O` keys are listed

### Requirement: Stats sort order
While sorted by CPU or MEM in the natural direction, rows with a value SHALL come first, largest first; reversed, smallest first. CPU SHALL compare the value shown in the CPU cell (one decimal) and MEM the memory usage. Rows with equal values SHALL be in name order. Rows whose sorted cell shows `-` SHALL come after every row with a value, in name order, in either direction.

#### Scenario: Largest CPU first
- **WHEN** the rows are sorted by CPU and `api` shows `41.2%`, `worker` `38.0%` and `db` `2.1%`
- **THEN** the rows are listed as `api`, `worker`, `db`

#### Scenario: Smallest CPU first when reversed
- **WHEN** the rows are sorted by CPU reversed and `api` shows `41.2%`, `worker` `38.0%` and `db` `2.1%`
- **THEN** the rows are listed as `db`, `worker`, `api`

#### Scenario: Largest memory first
- **WHEN** the rows are sorted by MEM and `db` uses 1.2 GiB, `api` 300 MiB and `web` 20 MiB
- **THEN** the rows are listed as `db`, `api`, `web`

#### Scenario: Equal shown values use name order
- **WHEN** the rows are sorted by CPU and `web` and `cache` both show `0.0%`
- **THEN** `cache` is listed before `web`

#### Scenario: Placeholders last
- **WHEN** "all" mode is active, the rows are sorted by CPU, `old` is exited, and running `web` shows `0.0%`
- **THEN** `old` is listed after `web`

#### Scenario: MEM not reported
- **WHEN** the rows are sorted by MEM and the engine reports no memory usage for running `api`
- **THEN** `api` is listed after every container that shows a MEM value

#### Scenario: Engine connection lost
- **WHEN** the rows are sorted by CPU and the engine connection is lost
- **THEN** every stats cell shows `-` and the rows are in name order until stats values return

### Requirement: Sort order shared and saved
The sort column and its direction SHALL apply to every containers view for the rest of the session, including the root containers view, a containers view reopened with the command bar, and containers views opened by drill-down from an image, a volume, a network or a project. They SHALL be saved between runs, as the saved-preferences capability specifies.

#### Scenario: Drill-down keeps the sort
- **WHEN** the rows are sorted by CPU and the user opens the containers using an image with `Enter` in the images view
- **THEN** that containers view shows stats and is sorted by CPU

#### Scenario: Reopening keeps the sort
- **WHEN** the rows are sorted by MEM, the user switches to images, and then returns with `:containers`
- **THEN** the containers view is sorted by MEM

#### Scenario: Direction kept
- **WHEN** the rows are sorted by name Z→A and the user opens the containers of a project with `Enter` in the projects view
- **THEN** that containers view is sorted by name Z→A

#### Scenario: Saved between runs
- **WHEN** the user quits while sorted by CPU and starts drydock again
- **THEN** the containers view shows stats and is sorted by CPU

## REMOVED Requirements

### Requirement: Stats sort indicator
**Reason**: The sorted column's title now carries a `▲`/`▼` marker in every list view (list-sorting, "Sort marker in the column title"), so a separate `sort cpu`/`sort mem` header pill is redundant.
**Migration**: Look for the marker on the CPU or MEM title, for example `CPU ▼`, instead of the `sort cpu` pill.

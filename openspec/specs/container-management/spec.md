# container-management Specification

## Purpose

Defines how users view and operate on Docker containers in drydock: listing, lifecycle actions, deletion, logs, inspection, and opening an interactive shell inside a container.

## Requirements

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

### Requirement: Toggle stopped containers
The containers view SHALL toggle between running-only and all containers when the user presses `a`, and indicate the current mode in the header. The root containers view SHALL start in the mode last chosen with `a` in a root containers view, as the saved-preferences capability specifies, and in running-only mode when none was saved.

#### Scenario: Show all
- **WHEN** the user presses `a` in the running-only mode
- **THEN** stopped containers such as `old` are listed with their exited status, and the header indicates "all"

#### Scenario: Root view starts in the saved mode
- **WHEN** the user last chose all containers with `a` in the root containers view, in this run or an earlier one, and the root containers view is opened
- **THEN** it lists stopped containers too and the header indicates "all"

#### Scenario: Drill-down views start in all mode
- **WHEN** a containers view is opened by drill-down from an image or a volume
- **THEN** it starts in "all" mode, and `a` toggles it as usual

### Requirement: Start and stop
The containers view SHALL, on `s`, stop the selected container when it is running and start it when it is `created` or `exited`, and reflect the new state in the list when the action completes. For any other state (such as paused or restarting) it SHALL report that the action is unavailable.

#### Scenario: Stop a running container
- **WHEN** `web` is running and the user presses `s`
- **THEN** drydock stops `web`, and on completion the status area reports success; in running-only mode `web` leaves the list, and in "all" mode its row shows an exited status

#### Scenario: Start a stopped container
- **WHEN** "all" mode is active, `old` is stopped, and the user presses `s` on it
- **THEN** drydock starts `old` and its row shows a running status

#### Scenario: Paused container
- **WHEN** the selected container is paused and the user presses `s`
- **THEN** no action is sent to the engine and the status area states that start/stop is unavailable for a paused container and that `p` unpauses it

### Requirement: Restart
The containers view SHALL restart the selected container when the user presses `r`.

#### Scenario: Restart a container
- **WHEN** the user presses `r` on `web`
- **THEN** drydock restarts `web` and reports success in the status area

### Requirement: Delete container
The containers view SHALL delete the selected container after confirmation when the user presses `d`; for a running, paused, or restarting container the confirmation SHALL name that state and state it will be force-removed.

#### Scenario: Delete a stopped container
- **WHEN** the user presses `d` on stopped container `old` and confirms
- **THEN** `old` is removed and disappears from the list

#### Scenario: Delete a running container
- **WHEN** the user presses `d` on running container `web`
- **THEN** the confirmation states that `web` is running and will be force-removed, and on confirm the container is stopped and removed

#### Scenario: Volumes are not removed
- **WHEN** a container with named volumes is deleted
- **THEN** its named volumes are left in place

### Requirement: Container logs
The containers view SHALL open a logs view for the selected container when the user presses `l`, showing recent output (stdout and stderr) and following new output live until the view is closed.

#### Scenario: Follow logs
- **WHEN** the user opens logs for `web` and `web` writes a new line
- **THEN** the new line appears at the bottom of the logs view without user action

#### Scenario: Initial backlog is bounded
- **WHEN** the user opens logs for a container with a very long history
- **THEN** only the most recent lines (at most 1000) are loaded initially

#### Scenario: Scrolling pauses auto-follow
- **WHEN** the user scrolls up in the logs view
- **THEN** the view stops auto-scrolling until the user returns to the bottom (with `G`)

#### Scenario: Search within logs
- **WHEN** the user presses `/` in the logs view and types `error`
- **THEN** every log line is still shown, each occurrence of `error` (case-insensitive) is highlighted, and the view shows the current match (see "Log search matches")

#### Scenario: Esc clears log search first
- **WHEN** a log search is active and the user presses Esc
- **THEN** the search is cleared and the logs view stays open, still streaming

#### Scenario: Closing logs stops streaming
- **WHEN** no log search is active and the user presses Esc in the logs view
- **THEN** drydock stops reading the container's log stream and returns to the containers view

### Requirement: Container inspect
The containers view SHALL open a scrollable inspect view showing the container's full engine inspection data as pretty-printed JSON when the user presses `i`.

#### Scenario: Inspect a container
- **WHEN** the user presses `i` on `web`
- **THEN** the inspect view shows `web`'s inspection JSON, scrollable, with breadcrumb `drydock > containers > web > inspect`

### Requirement: Interactive shell
The containers view SHALL, when the user presses `x` on a running container, suspend the TUI and give the terminal to an interactive shell inside the container (trying `/bin/bash`, then `/bin/sh`), and restore the TUI in the same view when the shell exits.

#### Scenario: Shell into a container
- **WHEN** the user presses `x` on running container `web`
- **THEN** the TUI is suspended and the user is in an interactive shell inside `web`; on `exit`, the containers view is restored with `web` selected

#### Scenario: Container is not running
- **WHEN** the user presses `x` on a stopped container
- **THEN** no shell is started and the status area states the container must be running

#### Scenario: No shell available
- **WHEN** the container has neither `/bin/bash` nor `/bin/sh`
- **THEN** no shell is started, the TUI is not suspended, and the status area reports that no shell could be started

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

### Requirement: Stats setting shared and saved
The stats setting SHALL apply to every containers view for the rest of the session, including the root containers view, a containers view reopened with the command bar, and containers views opened by drill-down from an image or a volume. It SHALL be saved between runs, as the saved-preferences capability specifies.

#### Scenario: Drill-down keeps stats on
- **WHEN** stats are on and the user opens the containers using an image with `Enter` in the images view
- **THEN** that containers view shows CPU and MEM

#### Scenario: Reopening keeps stats on
- **WHEN** stats are on, the user switches to images, and then returns with `:containers`
- **THEN** the containers view shows CPU and MEM

#### Scenario: Saved between runs
- **WHEN** the user quits with stats on and starts drydock again
- **THEN** stats are on

### Requirement: CPU column
The CPU cell SHALL show the container's CPU usage over the latest sampling interval as a percentage with one decimal, computed the way `docker stats` computes it: the change in the container's CPU time divided by the change in the host's CPU time, multiplied by the number of online CPUs and by 100. Usage across several cores SHALL add up, so values above `100.0%` are possible.

#### Scenario: One full core
- **WHEN** a container uses one full core on a 4-core host during the sampling interval
- **THEN** its CPU cell shows `100.0%`

#### Scenario: Several cores
- **WHEN** a container uses two full cores on an 8-core host during the sampling interval
- **THEN** its CPU cell shows `200.0%`

#### Scenario: Idle container
- **WHEN** a running container uses no CPU during the sampling interval
- **THEN** its CPU cell shows `0.0%`

### Requirement: MEM column
The MEM cell SHALL show the container's memory usage and memory limit, separated by ` / `, in binary units (B, KiB, MiB, GiB, TiB). Usage SHALL exclude the inactive page cache the way `docker stats` excludes it: the `inactive_file` statistic on cgroup v2 hosts, and `total_inactive_file` on cgroup v1 hosts, each subtracted only when it is smaller than the raw usage.

#### Scenario: Usage and limit
- **WHEN** a container uses 512.3 MiB after excluding inactive page cache and its limit is 2 GiB
- **THEN** its MEM cell shows `512.3MiB / 2GiB`

#### Scenario: Page cache excluded
- **WHEN** a container's raw memory usage is 900 MiB, 400 MiB of which is inactive page cache
- **THEN** its MEM cell shows a usage of `500MiB`

#### Scenario: No limit set
- **WHEN** a container has no memory limit
- **THEN** its MEM cell shows the host memory the engine reports as the limit, as `docker stats` does

### Requirement: Stats placeholders
A stats cell SHALL show `-` when there is no value to show: for a container whose state is not `running` (paused and restarting included), for a running container before its first sample with a CPU interval arrives, and for a value the engine does not report (for example memory on a host without the memory controller). While drydock is disconnected from the engine, every stats cell SHALL show `-`; once reconnected, values SHALL resume without user action.

#### Scenario: Stopped container in all mode
- **WHEN** stats are on, "all" mode is active, and `old` is exited
- **THEN** its CPU and MEM cells show `-`

#### Scenario: Paused container
- **WHEN** stats are on and a listed container is paused
- **THEN** its CPU and MEM cells show `-` and no stats are read for it

#### Scenario: First second after turning stats on
- **WHEN** the user turns stats on
- **THEN** CPU cells show `-` until the first sample with a CPU interval arrives, and then show values without user input

#### Scenario: Memory not reported
- **WHEN** the engine reports no memory usage for a running container
- **THEN** its MEM cell shows `-` and its CPU cell still shows a value

#### Scenario: Engine connection lost
- **WHEN** stats are on and the engine connection is lost
- **THEN** every CPU and MEM cell shows `-`, and once the connection is back the cells show current values again within 3 seconds

### Requirement: Live stats updates
While stats are shown, the CPU and MEM cells SHALL refresh about once per second without user input. A container that starts SHALL get values, and a container that stops SHALL show `-`, without the user toggling stats again. Refreshing SHALL keep the selected container selected.

#### Scenario: Values refresh
- **WHEN** stats are on and a container's CPU usage changes
- **THEN** its CPU cell shows the new value within 2 seconds

#### Scenario: Container started while stats are shown
- **WHEN** stats are on and a container is started with the `docker` CLI
- **THEN** its row appears and its CPU and MEM cells show values within 3 seconds

#### Scenario: Selection kept
- **WHEN** stats are on and the user has selected `web`
- **THEN** `web` stays selected as the stats refresh

### Requirement: Stats are read only while shown
drydock SHALL read stats from the engine only while a containers view with stats on is the current view, and only for the running containers that view lists, whether or not a filter hides them. When stats are turned off, or another view is shown in front of or in place of the containers view, drydock SHALL stop reading stats; when the containers view is shown again with stats on, reading SHALL resume.

#### Scenario: Stats off
- **WHEN** stats are off
- **THEN** drydock reads no stats from the engine

#### Scenario: Another resource shown
- **WHEN** stats are on and the user switches to the images view
- **THEN** drydock stops reading stats, and resumes when the user switches back to containers

#### Scenario: Logs opened on top
- **WHEN** stats are on and the user opens the logs of a container
- **THEN** drydock stops reading stats while the logs view is shown, and resumes when the user goes back

#### Scenario: Only listed containers
- **WHEN** stats are on in a drill-down view listing the 2 containers that use an image, and 10 other containers are running
- **THEN** drydock reads stats for those 2 containers only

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

### Requirement: Live re-sorting
While sorted by CPU or MEM, the containers view SHALL sort the rows again each time the stats refresh, without user input. The selected container SHALL stay selected when its row moves.

#### Scenario: Rows reorder as usage changes
- **WHEN** the rows are sorted by CPU, `api` is listed above `worker`, and `worker`'s CPU usage rises above `api`'s
- **THEN** `worker` is listed above `api` within 2 seconds

#### Scenario: Selection follows the container
- **WHEN** the rows are sorted by CPU, the user has selected `api`, and `api` moves from the first row to the second
- **THEN** `api` stays selected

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

### Requirement: Pause and unpause
The containers view SHALL, on `p`, pause the selected container when it is running and unpause it when it is paused, without asking for confirmation, and reflect the new state in the list when the action completes. For any other state it SHALL report that the action is unavailable without calling the engine.

#### Scenario: Pause a running container
- **WHEN** `web` is running and the user presses `p`
- **THEN** drydock pauses `web`, the status area reports success, and its row shows a paused status

#### Scenario: Unpause a paused container
- **WHEN** `web` is paused and the user presses `p`
- **THEN** drydock unpauses `web`, the status area reports success, and its row shows a running status

#### Scenario: Stopped container
- **WHEN** "all" mode is active, `old` is exited, and the user presses `p` on it
- **THEN** no action is sent to the engine and the status area states that pause/unpause is unavailable for an exited container

#### Scenario: Engine refuses to pause
- **WHEN** the engine cannot pause `web` (for example, it lacks cgroup freezer support) and the user presses `p`
- **THEN** the status area shows the engine's error and `web` stays running

#### Scenario: Stats after unpausing
- **WHEN** stats are on, `web` is paused, and the user unpauses it
- **THEN** its CPU and MEM cells show values again without the user toggling stats

### Requirement: Pause footer hint
The footer hint for `p` SHALL name what pressing it would do: `pause` on a running container and `unpause` on a paused one. In any other state, or with no container selected, the hint SHALL be omitted from the footer and listed dimmed in help.

#### Scenario: Running container selected
- **WHEN** the selected container is running
- **THEN** the footer shows `p pause`

#### Scenario: Paused container selected
- **WHEN** the selected container is paused
- **THEN** the footer shows `p unpause`

#### Scenario: Exited container selected
- **WHEN** the selected container is exited
- **THEN** the footer shows no `p` hint, and help lists `p` dimmed

### Requirement: Prune stopped containers
The containers view SHALL, when the user presses `P`, show a confirmation listing every stopped container (state `exited`, `created` or `dead`) in the view's scope, and on confirm remove exactly those containers without force, keeping their volumes, and report how many were removed.

#### Scenario: Prune stopped containers
- **WHEN** the root containers view is shown, `old` and `tmp` are exited, `web` is running, and the user presses `P`
- **THEN** the confirmation lists `old` and `tmp` and states that their volumes are kept; on confirm both are removed, `web` is kept, and the status area reports 2 containers removed

#### Scenario: Created and dead containers are included
- **WHEN** `new` is created, `broken` is dead, `web` is running, and the user presses `P`
- **THEN** the confirmation lists `new` and `broken` with their states and not `web`, and on confirm both are removed

#### Scenario: Hidden stopped containers are included
- **WHEN** running-only mode is active, `old` is exited, and the user presses `P`
- **THEN** the confirmation lists `old` even though the list does not show it

#### Scenario: Filter does not narrow the scope
- **WHEN** a `/` filter matching only `web` is applied, `old` is exited, and the user presses `P`
- **THEN** the confirmation lists `old`

#### Scenario: Drill-down scope
- **WHEN** the user opened the containers using image `nginx` by drill-down, exited container `old` uses `nginx`, exited container `other` does not, and the user presses `P`
- **THEN** the confirmation lists `old` and not `other`, and on confirm only `old` is removed

#### Scenario: Paused and restarting containers are kept
- **WHEN** `web` is paused, `worker` is restarting, and the user prunes
- **THEN** neither `web` nor `worker` is listed in the confirmation or removed

#### Scenario: Volumes are kept
- **WHEN** a pruned container mounts named volume `pgdata`
- **THEN** `pgdata` is left in place after the prune

#### Scenario: Container started after the preview
- **WHEN** the confirmation lists `old` and `old` is started before the user confirms
- **THEN** on confirm `old` is not removed, and the status area reports that its removal failed, naming `old`

#### Scenario: Container already gone
- **WHEN** the confirmation lists `old` and `old` is removed with the `docker` CLI before the user confirms
- **THEN** on confirm the status area reports it as already gone, not as a failure

#### Scenario: Nothing to prune
- **WHEN** no container in the view's scope is stopped and the user presses `P`
- **THEN** no confirmation is shown and the status area states there is nothing to prune

#### Scenario: Containers still loading
- **WHEN** the first snapshot has not loaded and the user presses `P`
- **THEN** no confirmation is shown and the status area states that containers are still loading

### Requirement: Shell uses drydock's engine
When opening a shell with `x`, the application SHALL point the `docker` CLI at the same engine drydock is connected to, with the same TLS settings, whatever context or `DOCKER_HOST` the CLI would otherwise use. No context selection from the environment SHALL be passed to the CLI. An engine reached through `ssh://` SHALL be given to the CLI as the full endpoint, including user and port.

#### Scenario: Shell under a named context
- **WHEN** drydock runs with context `colima` and the user presses `x` on running container `web`
- **THEN** the shell opens in `web` on the engine of `colima`, even if `DOCKER_CONTEXT` or the CLI config names another context

#### Scenario: Shell under a TLS context
- **WHEN** drydock runs with a context whose TCP endpoint uses TLS with stored certificates, and the user presses `x` on running container `web`
- **THEN** the `docker` CLI connects to that endpoint with the context's certificates and verification setting, and the shell opens in `web`

#### Scenario: Shell on an ssh engine
- **WHEN** drydock is connected to `ssh://me@build-box:2222` through `DOCKER_HOST` and the user presses `x` on running container `web`
- **THEN** the shell opens in `web` on that remote engine as `me` over port 2222, even if the CLI config names another context

#### Scenario: Context changed while drydock runs
- **WHEN** drydock runs with context `colima`, the context's endpoint is changed with `docker context update` (or the context is removed), and the user presses `x` on running container `web`
- **THEN** no shell is opened, and the status line reports that the context changed since startup (or cannot be read) and suggests restarting drydock

#### Scenario: Shell under DOCKER_HOST
- **WHEN** drydock runs with the `default` context, `DOCKER_HOST` set to a TCP endpoint and `DOCKER_TLS_VERIFY` and `DOCKER_CERT_PATH` set
- **THEN** the `docker` CLI connects to that endpoint with the same TLS settings, and the shell opens

### Requirement: Compose column
While at least one container in the engine carries a non-empty `com.docker.compose.project` label, every containers view SHALL show a Compose column: SERVICE, showing the `com.docker.compose.service` label, in a project's containers drill-down, and PROJECT, showing the project label, in every other containers view. A container without the label SHALL show `-`. Whether the column is shown SHALL NOT depend on the listed rows, the `a` mode or the filter.

#### Scenario: No Compose container
- **WHEN** no container in the engine carries a Compose project label
- **THEN** no containers view shows a PROJECT or SERVICE column

#### Scenario: Container outside any project
- **WHEN** the PROJECT column is shown and container `redis` has no project label
- **THEN** its PROJECT cell shows `-`

#### Scenario: Column stays when the Compose containers are hidden
- **WHEN** the only Compose container is exited and the root containers view lists running containers only
- **THEN** the PROJECT column is still shown

#### Scenario: Column appears with the first Compose container
- **WHEN** the containers view shows no PROJECT column and `docker compose up` creates the first Compose container
- **THEN** the PROJECT column appears without user input

#### Scenario: Service column in a project drill-down
- **WHEN** the user opens the containers of project `myapp`, whose container `myapp-web-1` is labeled with service `web`
- **THEN** the view shows a SERVICE column with `web` for `myapp-web-1` and no PROJECT column

#### Scenario: Image drill-down shows the project
- **WHEN** the PROJECT column is shown and the user opens the containers using image `nginx:1.27`
- **THEN** that drill-down shows the PROJECT column

### Requirement: Containers view fits 100 columns
On a terminal 100 columns wide, every column of a containers view SHALL be shown, none cut off at the right edge, in both the ports and the stats layouts, with or without the Compose column.

#### Scenario: Compose column with stats on a 100-column terminal
- **WHEN** the terminal is 100 columns wide, the PROJECT column is shown and stats are shown
- **THEN** the NAME, PROJECT, IMAGE, STATUS, CPU and MEM headers are all shown in full

#### Scenario: Compose column with ports on a 100-column terminal
- **WHEN** the terminal is 100 columns wide, the PROJECT column is shown and stats are not shown
- **THEN** the NAME, PROJECT, IMAGE, STATUS and PORTS headers are all shown in full

### Requirement: Stats usage colors
While stats are shown, a CPU or MEM cell SHALL be drawn in the warning color when its usage level (see "CPU usage level" and "Memory usage level") is at least 70%, and in the error color when it is at least 90%. Below 70%, or when the cell has no usage level, it SHALL keep its row's color, units aside (see "Muted units in number columns"). Only that cell changes color; the rest of the row keeps the row's color. A cell showing `-` SHALL have no usage color.

#### Scenario: Normal usage keeps the row color
- **WHEN** running `web` has a memory usage level of 25%
- **THEN** the digits of its MEM cell are drawn in the same color as the NAME cell of its row, and its units are muted

#### Scenario: Warning threshold
- **WHEN** running `api` has a memory usage level of exactly 70%
- **THEN** its MEM cell, units included, is drawn in the warning color and its other cells keep the row's color

#### Scenario: Error threshold
- **WHEN** running `db` has a CPU usage level of 95%
- **THEN** its CPU cell, `%` included, is drawn in the error color

#### Scenario: Placeholder cells
- **WHEN** stats are on, "all" mode is active, and `old` is exited
- **THEN** its CPU and MEM cells show `-` with no usage color

#### Scenario: Selected row
- **WHEN** the selection is on `db`, whose CPU usage level is 95%
- **THEN** the `db` row is drawn with the selection highlight alone, like any selected row, and its CPU cell text is unchanged

### Requirement: CPU usage level
A CPU cell's usage level SHALL be the value it shows divided by the host's capacity: the number of online CPUs the engine reports for the container's latest sample, times 100%. A CPU cell showing `-` SHALL have no usage level.

#### Scenario: Several cores on a multi-core host
- **WHEN** a container's CPU cell shows `280.0%` on a 4-core host
- **THEN** its CPU usage level is 70% and the cell is drawn in the warning color

#### Scenario: One full core on a large host
- **WHEN** a container's CPU cell shows `100.0%` on a 16-core host
- **THEN** its CPU usage level is 6.25% and the cell keeps the row's color

#### Scenario: Single-core host
- **WHEN** a container's CPU cell shows `92.0%` on a 1-core host
- **THEN** the cell is drawn in the error color

### Requirement: Memory usage level
A MEM cell's usage level SHALL be the memory usage divided by the memory limit, both as reported in bytes, not as rounded in the cell's text. When the reported limit is zero, or the cell shows `-`, the cell SHALL have no usage level. A usage above the limit SHALL count as a level of 100%.

#### Scenario: Usage against the limit
- **WHEN** a container's MEM cell shows `922MiB / 1GiB` (922 MiB of 1024 MiB)
- **THEN** its memory usage level is about 90.04% and the cell is drawn in the error color

#### Scenario: Zero limit reported
- **WHEN** the engine reports a memory usage but a limit of zero for a running container
- **THEN** its MEM cell shows its usual text with no usage color and no memory bar

### Requirement: Memory usage bar
While stats are shown, each MEM cell with a usage level SHALL also show a bar of that level, 2 cells after the widest listed MEM text and at most 10 cells wide. The bar SHALL use only width the column leaves blank, so column widths do not change. It SHALL be shown only when the MEM column is wider than its minimum width and at least 5 cells remain for it.

#### Scenario: 100-column terminal
- **WHEN** the terminal is 100 columns wide and tall enough for the content frame, and stats are shown, even if every listed MEM text is short (for example `52KiB / 1GiB`)
- **THEN** no memory bar is shown, because every column is at its minimum width

#### Scenario: 100-column terminal without the frame
- **WHEN** the terminal is 100 columns wide but too short for the content frame, stats are shown, and the widest listed MEM text is `999.9MiB / 2GiB`
- **THEN** no memory bar is shown, since the 2 cells the smaller NAME minimum frees leave only 4 cells after that text and the 2-cell gap, fewer than the 5 a bar needs

#### Scenario: Wide terminal
- **WHEN** the MEM column is wider than its minimum width and has 12 or more cells after its widest text
- **THEN** each MEM cell with a usage level shows a 10-cell bar, 2 cells after the end of the widest MEM text

#### Scenario: Bars start at the same column
- **WHEN** bars are shown and `db` shows `999.9MiB / 2GiB` while `redis` shows `8.1MiB / 1GiB`
- **THEN** both bars start at the same column

#### Scenario: Narrow spare width
- **WHEN** the MEM column is wider than its minimum width but has only 4 cells left after its widest text and the 2-cell gap
- **THEN** no bar is shown on any row

#### Scenario: No bar without a usage level
- **WHEN** bars are shown and a listed container's MEM cell shows `-` or has a zero limit
- **THEN** that row shows no bar, and the other rows' bars are unaffected

#### Scenario: Filtering changes the alignment
- **WHEN** bars are shown and a filter hides the row with the widest MEM text
- **THEN** the bars of the remaining rows start 2 cells after the widest MEM text among the rows still listed

### Requirement: Memory bar drawing
A memory bar of width W SHALL show the usage level as a filled part followed by an empty part. The filled part uses full blocks (`█`) and at most one partial block (`▏▎▍▌▋▊▉`) for the last eighth-cell, rounded to the nearest eighth (a half rounds up). The empty part uses `░`. A level of 0 SHALL draw only `░`, and a level of 100% or more only `█`. The bar SHALL be drawn in its cell's color, including the warning and error usage colors.

#### Scenario: Quarter usage
- **WHEN** a 10-cell bar is drawn for a memory usage level of 25%
- **THEN** it reads `██▌░░░░░░░`

#### Scenario: Full usage
- **WHEN** a 10-cell bar is drawn for a container using more memory than its limit
- **THEN** it reads `██████████`

#### Scenario: Bar on a warning cell
- **WHEN** a bar is drawn for a MEM cell with a usage level of 80%
- **THEN** the bar is drawn in the warning color, like the cell's text

#### Scenario: Bar on the selected row
- **WHEN** the selection is on a row with a memory bar
- **THEN** the bar is still drawn, with the selection highlight alone

### Requirement: Stats meters keep text unchanged
Usage colors SHALL only add styling. The CPU and MEM text, the column widths, truncation and the filter SHALL be the same as without usage colors and memory bars, on light and dark palettes and on terminals without color. The memory bar SHALL be the only text the meters add, and the list filter SHALL NOT match it.

#### Scenario: Styling stripped
- **WHEN** the containers view is rendered with stats on and its styling is stripped
- **THEN** the result is identical to the same view rendered without usage colors, apart from any memory bars

#### Scenario: Without color
- **WHEN** the terminal shows no color (for example with `NO_COLOR` set) and bars are shown
- **THEN** the CPU and MEM text is the same as with color, and each bar shows its level with its `█`, partial and `░` glyphs

#### Scenario: Light palette
- **WHEN** the terminal reports a light background
- **THEN** a MEM cell at 80% is drawn in the light palette's warning color and a CPU cell at 95% in its error color

#### Scenario: Filter ignores bars
- **WHEN** bars are shown and the user filters with `█`
- **THEN** no row matches the filter

### Requirement: Log search matches
While a log search is applied, the lines containing the search text (case-insensitively) SHALL be its matches, in line order, and one of them SHALL be the current match. Each time the search text changes, the current match SHALL be the newest match at or above the line that was last shown when the search input was opened (the newest line while following), or the oldest match if none is. If the current match is not on screen, the view SHALL scroll so that it is.

#### Scenario: Search while following
- **WHEN** the logs view is following in an area 20 lines tall, 500 lines are kept, lines 120, 300 and 495 contain `error`, and the user types `/error`
- **THEN** line 495 is the current match, the newest line is still shown, and the view is still following

#### Scenario: Newest match above the window
- **WHEN** the logs view is following in an area 20 lines tall, 500 lines are kept, only lines 120 and 300 contain `error`, and the user types `/error`
- **THEN** line 300 is the current match, the view scrolls up to show it, and following is paused

#### Scenario: Search while scrolled up
- **WHEN** the view shows lines 1 to 20 of 500, lines 50 and 300 contain `error`, and the user types `/error`
- **THEN** line 50 is the current match, the view scrolls to show it, and following stays paused

#### Scenario: Current match kept as lines arrive
- **WHEN** line 300 is the current match and new lines that contain the search text arrive
- **THEN** line 300 stays the current match and the match count grows

#### Scenario: First match arrives
- **WHEN** a search for `error` is applied with no match and a line containing `error` arrives
- **THEN** that line becomes the current match, the header shows `/error 1/1`, and the view does not scroll for it

#### Scenario: Current match dropped
- **WHEN** the current match is the oldest kept line and new output drops it from the kept lines
- **THEN** the oldest remaining match becomes the current match, or there is none if no match remains

### Requirement: Moving between log search matches
While a log search is applied and the search input is closed, `n` SHALL make the next newer match the current match and `N` the next older one, scrolling the view to show it. From the newest match `n` SHALL wrap to the oldest, and from the oldest `N` SHALL wrap to the newest, showing a status message that the search wrapped. Moving to a match that leaves the newest line off screen SHALL pause following.

#### Scenario: Next match
- **WHEN** the matches are lines 50, 120 and 300, line 50 is the current match, and the user presses `n`
- **THEN** line 120 is the current match and is shown

#### Scenario: Previous match
- **WHEN** line 120 is the current match and the user presses `N`
- **THEN** line 50 is the current match and is shown

#### Scenario: Wrap to the oldest match
- **WHEN** line 300 is the newest match and the current match, and the user presses `n`
- **THEN** line 50 is the current match, it is shown, and the status area says the search wrapped to the oldest match

#### Scenario: Moving pauses following
- **WHEN** the view is following, the current match is on screen, and the user presses `N` to move to a match above the window
- **THEN** that match is shown, the newest line is not, and the header shows the view as paused

#### Scenario: Without a search
- **WHEN** no log search is applied and the user presses `n` or `N`
- **THEN** nothing happens

### Requirement: Log search position in the header
While a log search is applied, the logs view's search pill SHALL read `/<text> <current>/<total>`, where `<total>` is the number of matching kept lines and `<current>` is the 1-based position of the current match among them, or `/<text> no match` when no kept line matches.

#### Scenario: Position shown
- **WHEN** a search for `error` has 17 matches and the third oldest is the current match
- **THEN** the header shows `/error 3/17`

#### Scenario: No match
- **WHEN** a search for `timeout` matches no kept line
- **THEN** the header shows `/timeout no match`, every line is still shown, and following is unchanged

### Requirement: Log matches-only mode
While a log search is applied, `f` SHALL toggle matches-only mode, in which only the matching lines are shown, as the logs search did before this change. In matches-only mode the header SHALL show a `matches only` pill, and the current match, `n` and `N` SHALL work as in the full view, and `No lines match "<text>".` SHALL be shown when nothing matches. Clearing the search SHALL turn matches-only mode off. Without a search, `f` SHALL do nothing.

#### Scenario: Narrow to matches
- **WHEN** a search for `error` matching 7 of 500 lines is applied and the user presses `f`
- **THEN** only the 7 matching lines are shown and the header shows a `matches only` pill

#### Scenario: Back to every line
- **WHEN** matches-only mode is on and the user presses `f`
- **THEN** all 500 lines are shown again, the current match is unchanged and shown

#### Scenario: Erasing the search text ends matches-only
- **WHEN** matches-only mode is on, the user reopens the search input with `/` and erases all its text
- **THEN** every line is shown, and matches-only mode is off when a new search is typed

#### Scenario: No lines yet in the full view
- **WHEN** a search is applied in the full view and no line has arrived yet
- **THEN** the view shows `Waiting for log output…`

#### Scenario: Clearing the search ends matches-only
- **WHEN** matches-only mode is on and the user presses Esc
- **THEN** the search is cleared, every line is shown, and a later search starts with matches-only mode off

### Requirement: Log line wrapping
The logs view SHALL toggle wrapping with `w`. While wrapping is on, a line wider than the content area SHALL be shown on as many screen rows as it needs, split at cell boundaries, so that the rows read in order are exactly the line's text; a wide character that does not fit at the end of a row SHALL start the next row. Sideways scrolling SHALL be off while wrapping is on. The setting SHALL apply to every logs view of the session.

#### Scenario: Long line wrapped
- **WHEN** wrapping is on, the content area is 80 cells wide, and a line is 200 cells wide
- **THEN** the line is shown on three rows of 80, 80 and 40 cells, and nothing is cut off

#### Scenario: Short lines unchanged
- **WHEN** wrapping is on and every line fits the content area
- **THEN** the view looks as it does with wrapping off

#### Scenario: No sideways scrolling
- **WHEN** wrapping is on and the user presses the right arrow key
- **THEN** nothing scrolls, the footer does not offer the sideways keys, and the help overlay lists them dimmed

#### Scenario: Scrolling by rows
- **WHEN** wrapping is on and the user presses the down arrow key
- **THEN** the view scrolls down by one screen row, which can be the middle of a wrapped line

#### Scenario: Toggling keeps the place
- **WHEN** wrapping is off, the view is paused with line 120 at the top, and the user presses `w`
- **THEN** line 120 is still the first line shown, starting with its first row

#### Scenario: Toggling while following
- **WHEN** the view is following and the user presses `w`
- **THEN** the newest line is still shown at the bottom and the view is still following

#### Scenario: Styling kept on wrapped rows
- **WHEN** wrapping is on and a search match or a level token is split across two rows
- **THEN** both parts keep their styling

### Requirement: Log timestamps
The logs view SHALL toggle a timestamp column with `t`. While it is on, each line SHALL start with the time the engine recorded for it, in UTC as `YYYY-MM-DDTHH:MM:SS.mmmZ`, dimmed, and one space. A line with no recorded time, or the continuation of a line split for length, SHALL start with blank space of the same width. Toggling SHALL not reopen the stream and SHALL apply to lines already shown, in every logs view of the session.

#### Scenario: Timestamps shown
- **WHEN** the engine recorded a line `GET /health 200` at 10:15:02.123456789 UTC on 2026-11-28 and the user presses `t`
- **THEN** the line reads `2026-11-28T10:15:02.123Z GET /health 200`, with the time dimmed

#### Scenario: Timestamps hidden by default
- **WHEN** the user opens a logs view and has never turned timestamps on
- **THEN** each line shows only the container's output, as before this change

#### Scenario: Application timestamp still dimmed
- **WHEN** timestamps are on and the container's own line starts with `[2026-11-28 10:15:02] started`
- **THEN** both the engine's time and `[2026-11-28 10:15:02]` are dimmed

#### Scenario: Output kept when toggling
- **WHEN** a logs view shows 300 lines and the user presses `t` twice
- **THEN** the same 300 lines are shown, and no line is read from the engine twice

### Requirement: Timestamp column and search
The timestamp column SHALL count as part of each line for its width, wrapping and sideways scrolling. A log search SHALL match only the container's text, never the column.

#### Scenario: Search ignores the column
- **WHEN** timestamps are on and the user searches for `2026-11-28`
- **THEN** only lines whose own text contains `2026-11-28` match

#### Scenario: Column wraps with the line
- **WHEN** timestamps and wrapping are on, the content area is 80 cells wide, and a line's own text is 70 cells wide
- **THEN** the line takes two rows: the 25-cell column and the first 55 cells of its text, then the remaining 15 cells

### Requirement: New log lines while paused
While following is paused and the stream is open, the logs view's state pill SHALL read `paused · <n> new`, where `<n>` is the number of lines shown in the view (only matching lines in matches-only mode) that arrived since following was paused, or `paused` when none arrived. The count SHALL reset when following resumes.

#### Scenario: Lines arrive while paused
- **WHEN** the user scrolls up in the logs view and 42 lines arrive
- **THEN** the header shows `paused · 42 new`

#### Scenario: Following resumes
- **WHEN** the header shows `paused · 42 new` and the user presses `G`
- **THEN** the newest line is shown and the header shows `following`

#### Scenario: Matches-only count
- **WHEN** matches-only mode is on, following is paused, and 10 lines arrive of which 2 match
- **THEN** the header shows `paused · 2 new`

#### Scenario: Stream ended
- **WHEN** the stream ends while following is paused
- **THEN** the header shows `ended`

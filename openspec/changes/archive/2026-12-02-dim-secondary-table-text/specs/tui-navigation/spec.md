# Spec Delta

## ADDED Requirements

### Requirement: Muted secondary columns
Resource list views SHALL draw the cells of their secondary columns in the muted color on every unselected row, whatever the row's state color: PORTS (containers), ID and CREATED (images), DRIVER and MOUNTPOINT (volumes), DRIVER, SCOPE and SUBNET (networks), and WORKING DIR (projects). Other columns SHALL keep the row's color. Column headers SHALL not change.

#### Scenario: Running container's ports
- **WHEN** stats are off and the containers view lists running container `web` with ports `8080->80/tcp`
- **THEN** `web`'s NAME, IMAGE and STATUS cells are drawn in the success color, and its PORTS cell in the muted color

#### Scenario: Image ID and age
- **WHEN** the images view lists the tagged image `nginx:1.27`
- **THEN** its REPOSITORY:TAG cell uses the default color, and its ID and CREATED cells are drawn in the muted color

#### Scenario: Volume mount point
- **WHEN** the volumes view lists volume `data`, which a container mounts
- **THEN** its NAME cell uses the default color, and its DRIVER and MOUNTPOINT cells are drawn in the muted color

#### Scenario: Network details
- **WHEN** the networks view lists network `app-net`, to which a container is attached
- **THEN** its NAME and IN USE cells use the default color, and its DRIVER, SCOPE and SUBNET cells are drawn in the muted color

#### Scenario: Project working directory
- **WHEN** the projects view lists a running project `myapp`
- **THEN** its WORKING DIR cell is drawn in the muted color and its other cells keep the row's color

#### Scenario: Dimmed row
- **WHEN** the images view lists a dangling image
- **THEN** its whole row, secondary cells included, is drawn in the muted color, as before

#### Scenario: Selected row
- **WHEN** the selection is on the running container `web`
- **THEN** the `web` row is drawn with the selection highlight alone, its PORTS cell included

### Requirement: Muted units in number columns
In the containers view's CPU and MEM columns and the images view's SIZE column, every character of an unselected row's cell other than the digits `0`-`9` and the decimal point SHALL be drawn in the muted color. The digits and decimal points SHALL keep the cell's color. A cell without any digit, a cell drawn in a usage color, and a memory bar SHALL keep their color unchanged.

#### Scenario: Memory usage
- **WHEN** stats are shown and running `web`'s MEM cell reads `512.3MiB / 2GiB` at a usage level of 25%
- **THEN** `512.3` and `2` are drawn in the success color, and `MiB`, ` / ` and `GiB` in the muted color

#### Scenario: CPU percent sign
- **WHEN** stats are shown and running `web`'s CPU cell reads `12.5%` at a usage level below 70%
- **THEN** `12.5` is drawn in the success color and `%` in the muted color

#### Scenario: Image size
- **WHEN** the images view lists `nginx:1.27` with SIZE `187MB`
- **THEN** `187` uses the default color and `MB` is drawn in the muted color

#### Scenario: High usage stays loud
- **WHEN** running `db`'s CPU cell reads `95.0%` at a usage level of 95%
- **THEN** the whole cell, `%` included, is drawn in the error color

#### Scenario: Placeholder
- **WHEN** stats are shown and exited `old`'s CPU cell shows `-`
- **THEN** the `-` is drawn in its row's color

#### Scenario: Memory bar
- **WHEN** a MEM cell with a memory bar is drawn at a usage level of 25%
- **THEN** the bar is drawn in the row's color, not in the muted color

#### Scenario: Selected row
- **WHEN** the selection is on `web`, whose MEM cell reads `512.3MiB / 2GiB`
- **THEN** the cell is drawn with the selection highlight alone, units included

### Requirement: Table styling keeps text unchanged
Muted secondary columns and muted units SHALL only add styling. The text of every row, the column widths and alignment, truncation and the list filter SHALL be the same as without them, on light and dark palettes and on terminals without color.

#### Scenario: Styling stripped
- **WHEN** any resource list view is rendered and its styling is stripped
- **THEN** the result is identical to the same view rendered without muted columns and units

#### Scenario: Truncated secondary cell
- **WHEN** a MOUNTPOINT cell is wider than its column and is cut with an ellipsis
- **THEN** the cut text and the ellipsis are both drawn in the muted color

#### Scenario: Light palette
- **WHEN** the terminal reports a light background
- **THEN** secondary cells and units use the light palette's muted color and remain readable

## MODIFIED Requirements

### Requirement: State-colored rows
Resource list views SHALL color each row by its resource's state so state is visible without reading the status column: running containers in a success color; paused and restarting containers in a warning color; exited, created and dead containers, dangling images, and volumes and networks not used by any container dimmed. Other rows SHALL use the default color. Muted cells excepted. The selected row SHALL be rendered with the selection highlight alone, without its state color.

#### Scenario: Running and exited containers differ
- **WHEN** the containers view lists all containers, with `web` running and `worker` exited
- **THEN** the `web` row's NAME, IMAGE and STATUS cells are rendered in the success color and the `worker` row is dimmed

#### Scenario: Dangling image dimmed
- **WHEN** the images view lists all images including a dangling `<none>:<none>` image
- **THEN** the dangling row is dimmed and tagged images use the default color

#### Scenario: Unused volume dimmed
- **WHEN** the volumes view lists volume `cache` that no container mounts
- **THEN** the `cache` row is dimmed

#### Scenario: Unused network dimmed
- **WHEN** the networks view lists network `old-net`, to which no container is attached
- **THEN** the `old-net` row is dimmed

#### Scenario: Selected row stays distinct
- **WHEN** the selection is on a dimmed row
- **THEN** the row is rendered with the selection highlight, distinguishable from unselected rows

#### Scenario: Other container states use the default color
- **WHEN** the containers view lists a container in the `removing` state
- **THEN** its row uses the default color

### Requirement: Centered empty-list message
When a resource list view has no rows to list, it SHALL show its empty-list message, including any hint such as how to show all containers, centered in the list area below the column headers. The message SHALL be drawn in the muted color. When the hint names a key, that key SHALL be drawn as a keycap, like the footer's (see "Footer keycaps").

#### Scenario: No running containers
- **WHEN** the containers view lists only running containers, none are running, and 2 are stopped
- **THEN** the message `No running containers (2 stopped; press a to show all).` is shown centered horizontally and vertically in the list area, with `a` drawn as a keycap

#### Scenario: No tagged images
- **WHEN** the images view lists only tagged images, there are none, and 1 image is dangling
- **THEN** the message `No tagged images (1 dangling; press a to show all).` is shown centered in the list area, with `a` drawn as a keycap

#### Scenario: No filter matches
- **WHEN** a filter matches no rows
- **THEN** the no-match message is shown centered in the list area

#### Scenario: Message without a key
- **WHEN** the volumes view has no volumes
- **THEN** `No volumes.` is shown centered in the list area, with no keycap

#### Scenario: Keycap without color
- **WHEN** the terminal shows no color and the containers view shows the no-running-containers message
- **THEN** the key is still separated from the words around it by the keycap's padding

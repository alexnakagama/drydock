# detail-pane Specification

## Purpose

Shows the selected row of a list view in a pane beside the list on wide terminals, so a resource's details can be read without opening another view.

## Requirements

### Requirement: Detail pane shown on wide terminals
While the pane is turned on, the frame is drawn, the terminal is at least 139 columns wide, and the top view is a list view (containers, images, volumes, networks or projects, drill-downs included), the frame SHALL be split into the list on the left and a detail pane on the right. Otherwise the frame SHALL be drawn as it is without a pane, and the content area SHALL keep its full width.

#### Scenario: Wide terminal
- **WHEN** the pane is on, the terminal is 160 columns wide and 30 lines tall, and the containers view is on top
- **THEN** the frame holds the containers list on the left and a detail pane on the right

#### Scenario: Terminal too narrow
- **WHEN** the pane is on and the terminal is 138 columns wide
- **THEN** no pane is drawn and the list takes the frame's full width

#### Scenario: Detail view on top
- **WHEN** the pane is on, the terminal is 160 columns wide, and the logs view of container `web` is on top
- **THEN** no pane is drawn and the logs take the frame's full width

#### Scenario: Back to the list
- **WHEN** the pane is on, the terminal is 160 columns wide, and the user closes a logs view with Esc
- **THEN** the containers view below it is shown with the pane

#### Scenario: No frame
- **WHEN** the pane is on and the terminal is 160 columns wide but 11 lines tall
- **THEN** no frame and no pane are drawn

### Requirement: Detail pane width
While the pane is shown, the pane's width, between the divider and the frame's right side, SHALL be the frame's inner width (the terminal width minus 2) minus 99, but no more than 60 columns. The list SHALL take the rest, left of the divider, and so SHALL never be narrower than 98 columns.

#### Scenario: Narrowest split
- **WHEN** the pane is shown on a 139-column terminal
- **THEN** the list is 98 columns wide and the pane 38

#### Scenario: Medium terminal
- **WHEN** the pane is shown on a 160-column terminal
- **THEN** the list is 98 columns wide and the pane 59

#### Scenario: Wide terminal
- **WHEN** the pane is shown on a 200-column terminal
- **THEN** the pane is 60 columns wide and the list 137

### Requirement: Detail pane borders
While the pane is shown, a vertical divider `│` SHALL separate the list from the pane on every content line. It SHALL meet the frame's top edge at `┬` and its bottom edge at `┴`, in the frame's border style. The list's part of the top edge SHALL show the frame title and position as "Frame title" specifies, with the position next to `┬`. The pane's part SHALL carry the pane title (see "Detail pane title").

#### Scenario: Top edge
- **WHEN** the pane is shown in the containers view, the second of 3 rows is selected, and its container is named `web`
- **THEN** the top edge reads `containers` and `2/3` over the list, then `┬`, then `web` as the pane's title, ending in `╮`

#### Scenario: Without color
- **WHEN** the terminal shows no color and the pane is shown
- **THEN** the divider, `┬` and `┴` are still drawn

### Requirement: Detail pane title
The pane's part of the frame's top edge SHALL show the selected row's name as its title, shortened with `…` when it does not fit. With no row selected it SHALL have no title.

#### Scenario: Long name
- **WHEN** the selected container's name is wider than the pane
- **THEN** the pane title is cut and ends in `…`, and the edge still ends in `╮`

#### Scenario: No selection
- **WHEN** the pane is shown and the list has no rows
- **THEN** the pane's part of the top edge has no title

### Requirement: Detail pane content layout
The pane SHALL show the selected row as labelled fields grouped in sections. Each section SHALL start with its title on a short rule, styled like the help overlay's section titles. Each field SHALL show its label in the muted color, and the labels of a section SHALL line up so the values start at the same column. A field with several values (such as several tags or mounts) SHALL show one value per line under one label. A field with no value SHALL show `-`.

#### Scenario: Sectioned fields
- **WHEN** the pane shows a running container
- **THEN** its fields are grouped under section titles on rules, with muted labels and values aligned in one column per section

#### Scenario: Several values
- **WHEN** the pane shows an image with tags `app:1.0` and `app:latest`
- **THEN** the TAGS field shows `app:1.0` on its first line and `app:latest` on the next, aligned with it

### Requirement: Container details
For a selected container, the pane SHALL show: the state glyph and status text, the image, when it was created, its published ports, its Compose project and service when it has them, each network it is attached to with its IP address, and each mount as its source (a volume name or host path) and destination, marked read-only when it is. While stats are shown, it SHALL also show CPU and MEM as the list shows them, with a memory meter when a limit is known.

#### Scenario: Running container
- **WHEN** container `web`, running image `nginx:1.27`, publishing `0.0.0.0:8080->80/tcp`, attached to network `bridge` at `172.17.0.2`, is selected
- **THEN** the pane shows `● Up 5 minutes`, `nginx:1.27`, the port mapping and `bridge 172.17.0.2`

#### Scenario: Compose container
- **WHEN** a container of Compose project `shop`, service `db`, is selected
- **THEN** the pane shows project `shop` and service `db`

#### Scenario: Read-only mount
- **WHEN** the selected container mounts volume `data` at `/var/lib/data` read-only
- **THEN** the pane lists `data → /var/lib/data (ro)`

#### Scenario: Stats on
- **WHEN** stats are shown and the selected container uses 12.5% CPU and 64 MiB of a 512 MiB limit
- **THEN** the pane shows the same CPU and MEM text as the list, with a memory meter

#### Scenario: Stats off
- **WHEN** stats are not shown
- **THEN** the pane shows no CPU or MEM field

### Requirement: Image details
For a selected image, the pane SHALL show its short ID, every tag (or `<none>` for a dangling image), its size, when it was created, and the containers created from it, each with its state glyph, up to the pane's height.

#### Scenario: Image in use
- **WHEN** image `nginx:1.27`, used by containers `web` (running) and `old` (exited), is selected
- **THEN** the pane lists `○ old` and `● web`, sorted by name, under the image's users

#### Scenario: Unused image
- **WHEN** an image no container uses is selected
- **THEN** its users field shows `-`

### Requirement: Volume details
For a selected volume, the pane SHALL show its driver, scope, mountpoint, when it was created when the engine reports it, and the containers that mount it, each with its state glyph.

#### Scenario: Volume in use
- **WHEN** volume `data`, mounted by container `db`, is selected
- **THEN** the pane shows its driver, its mountpoint and `● db`

### Requirement: Network details
For a selected network, the pane SHALL show its short ID, driver, scope, whether it is internal, each subnet with its gateway, and the containers attached to it, each with its state glyph.

#### Scenario: Bridge network
- **WHEN** network `bridge` with subnet `172.17.0.0/16` and gateway `172.17.0.1` is selected
- **THEN** the pane shows `172.17.0.0/16` with gateway `172.17.0.1`

### Requirement: Compose project details
For a selected Compose project, the pane SHALL show its state, its running count as the list shows it, its working directory, and each of its service containers with its state glyph and service name. One-off containers SHALL be listed after them, marked as one-off.

#### Scenario: Partly running project
- **WHEN** project `shop`, whose `web` container runs and whose `db` container is exited, is selected
- **THEN** the pane shows state `partial`, `1/2`, `● web` and `○ db`, each with its service

### Requirement: Detail pane fits its content
Every pane line SHALL fit the pane's width: a longer value SHALL be cut and end in `…`. When the sections take more lines than the pane has, the pane SHALL show its first lines, one fewer than its height, followed by a last line reading `+N more` in the muted color, where N is the number of section lines not shown. The pane SHALL NOT scroll.

#### Scenario: Long mountpoint
- **WHEN** a volume's mountpoint is wider than the pane's value column
- **THEN** it is cut and ends in `…`

#### Scenario: Many users
- **WHEN** an image used by 40 containers is selected in a pane 20 lines tall
- **THEN** the pane shows its first 19 lines followed by a `+N more` line, 20 lines in total, N being the number of lines not shown

### Requirement: Detail pane follows the selection and updates live
The pane SHALL always show the row selected in the list. It SHALL change as soon as the selection moves, and SHALL update with every change drydock receives from the engine, as the list does, without extra engine requests. When no row is selected (an empty list, or a filter that matches nothing), the pane SHALL show `Nothing selected` in the muted color.

#### Scenario: Moving the selection
- **WHEN** the pane is shown and the user presses `j`
- **THEN** the pane shows the newly selected row

#### Scenario: Container stops
- **WHEN** the selected container stops while the pane shows it
- **THEN** the pane's state glyph and status change with the list's row

#### Scenario: Filter matches nothing
- **WHEN** a filter leaves no rows listed
- **THEN** the pane shows `Nothing selected`

### Requirement: Detail pane text is sanitized
Every value from the engine shown in the pane, including names, tags, labels, paths and network fields, SHALL be cleaned of terminal control sequences before it is drawn, as in the list.

#### Scenario: Control sequence in a label
- **WHEN** the selected container's Compose project label contains an escape sequence
- **THEN** the pane shows the label with the control characters replaced, and the terminal's state is not changed

### Requirement: Toggling the detail pane
In every list view, pressing `v` while no text input is focused and no overlay is open SHALL turn the pane on if it is off, and off if it is on. The change SHALL apply to every view for the rest of the session. While a text input is focused, `v` SHALL be typed into it. In the logs and inspect views, `v` SHALL do nothing.

#### Scenario: Hide and show
- **WHEN** the pane is shown in the containers view and the user presses `v`, then `v` again
- **THEN** the pane is hidden and the list takes the frame's full width, then the pane is shown again

#### Scenario: Applies across views
- **WHEN** the user hides the pane in the containers view and switches to images with `2`
- **THEN** the images view is shown without the pane

#### Scenario: Typing in a filter
- **WHEN** the filter input is focused and the user types `v`
- **THEN** `v` is added to the filter and the pane does not change

#### Scenario: Detail view
- **WHEN** the logs view is on top and the user presses `v`
- **THEN** nothing changes

### Requirement: Detail pane needs a wide terminal
When `v` turns the pane on while the terminal is narrower than 139 columns, the status area SHALL show an informational message, without the success or error glyph, saying the pane needs a terminal at least 139 columns wide. Turning it on on a terminal wide enough but too short for the frame SHALL show no message.

#### Scenario: Too narrow
- **WHEN** the pane is off, the terminal is 120 columns wide, and the user presses `v`
- **THEN** the pane is turned on, no pane is drawn, and the status area says the pane needs at least 139 columns

#### Scenario: Too short
- **WHEN** the pane is off, the terminal is 160 columns wide and 11 lines tall, and the user presses `v`
- **THEN** the pane is turned on, no pane is drawn, and no status message is shown

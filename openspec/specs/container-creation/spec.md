# container-creation Specification

## Purpose

TBD - created by archiving change add-run-container. Update Purpose after archive.

## Requirements

### Requirement: Open the run form
The images view SHALL, when the user presses `r` with an image row selected, open a run form for that row's image as a new view on the stack, whose breadcrumb segments are the row's name (as the images view names it in messages) followed by `run`. With no row selected, `r` SHALL do nothing. The images view's footer SHALL show `r run`, omitted while no row is selected, and its help overlay SHALL list `r` with the description `run`, dimmed while no row is selected. Esc in the form SHALL close it and return to the images view with its selection, filter and marks unchanged.

#### Scenario: Open the form
- **WHEN** the images view has `nginx:1.27` selected and the user presses `r`
- **THEN** a run form for `nginx:1.27` is shown and the frame title reads `images > nginx:1.27 > run`

#### Scenario: Nothing selected
- **WHEN** the images view lists no rows and the user presses `r`
- **THEN** nothing happens and the footer shows no `r run` hint

#### Scenario: Leave the form
- **WHEN** the run form is open and the user presses Esc
- **THEN** no container is created and the images view is shown with the same row selected

### Requirement: Run form fields
The run form SHALL show the image it runs, followed by six fields in this order, each on its own line with its label: NAME, PORTS, ENV, VOLUMES (text fields, initially empty, each showing a placeholder with an example entry), RESTART (one of `no`, `on-failure`, `unless-stopped`, `always`, initially `no`) and REMOVE (on or off, initially off, described as removing the container when it exits). Exactly one field SHALL be focused, initially NAME, and the focused field SHALL be marked so that it is visible without color. Tab and Down SHALL focus the next field and Shift+Tab and Up the previous one, wrapping around. On RESTART, Space and Right SHALL move to the next value and Left to the previous one, wrapping around; on REMOVE, Space, Left and Right SHALL toggle it. Text fields SHALL edit as prompts do, including paste, and SHALL accept at least 4096 characters each. When the content area is too short to show every line, the focused field SHALL stay shown.

#### Scenario: Initial state
- **WHEN** the run form opens
- **THEN** NAME is focused, the text fields are empty, RESTART reads `no` and REMOVE is off

#### Scenario: Move between fields
- **WHEN** NAME is focused and the user presses Shift+Tab
- **THEN** REMOVE is focused

#### Scenario: Cycle the restart policy
- **WHEN** RESTART is focused and reads `no`, and the user presses Right twice
- **THEN** RESTART reads `unless-stopped`

### Requirement: Run form keeps the keyboard
While the run form is the top view, every printable key SHALL go to the form: typed into the focused text field, or ignored on RESTART and REMOVE except for their own keys. `q`, `:`, `?`, `m`, `v`, the digit keys and Tab SHALL NOT quit, open the command bar or help, toggle the mouse or the detail pane, or switch resources. Ctrl+C SHALL still quit. The footer SHALL treat the form as a focused text input: its right group shows the input keys (`enter`, `esc`) and no view hints are shown. The form itself SHALL show, in the muted color below its fields, a line naming its other keys: `tab/↓ next field`, `shift+tab/↑ previous field` and `space change` (the last only while RESTART or REMOVE is focused).

#### Scenario: Typing a digit
- **WHEN** PORTS is focused and the user types `3`
- **THEN** PORTS reads `3` and the view does not switch to volumes

#### Scenario: Typing `q` on a toggle field
- **WHEN** REMOVE is focused and the user presses `q`
- **THEN** the application does not quit and REMOVE is unchanged

#### Scenario: Tab on a toggle field
- **WHEN** RESTART is focused and the user presses Tab
- **THEN** REMOVE is focused and the view does not switch to volumes

#### Scenario: Footer while the form is open
- **WHEN** the run form is open
- **THEN** the footer's right group shows `enter` and `esc` and no images view hints are shown

### Requirement: Run input syntax
On Enter, the run form SHALL read its fields as follows, after trimming surrounding spaces:
- NAME: empty, so that the engine generates a name, or a name of 2 to 255 characters that starts with a letter or digit and continues with letters, digits, `_`, `.` or `-` (the engine's own rule for container names).
- PORTS, ENV and VOLUMES: entries separated by spaces. A pair of single or double quotes groups text that contains spaces into one entry, and the quotes are not part of the entry. An unclosed quote is an error.
- A PORTS entry: `[host-ip:]host-port:container-port[/proto]` or `container-port[/proto]`. Ports are 1-65535 (a host port may be 0, meaning engine-chosen), `proto` is `tcp`, `udp` or `sctp` (default `tcp`), and an IPv6 host IP is written in square brackets and SHALL carry no zone (`%eth0`). A bare `container-port` publishes on an engine-chosen host port. Port ranges SHALL be rejected.
- An ENV entry: `KEY=value`, where KEY is not empty and contains no `=`. The value may be empty. An entry without `=` SHALL be rejected. When a KEY repeats, the last value SHALL win.
- A VOLUMES entry: `source:target` or `source:target:ro` (or `:rw`). The target SHALL be an absolute path. The source SHALL be an absolute host path, or a volume name, which uses the named volume and creates it if it does not exist. Neither the source nor the target may contain `:` or a control character.

#### Scenario: Quoted environment value
- **WHEN** ENV reads `JAVA_OPTS="-Xmx1g -Xms256m" DEBUG=1` and the user presses Enter
- **THEN** the container is created with `JAVA_OPTS=-Xmx1g -Xms256m` and `DEBUG=1` in its environment

#### Scenario: Published ports
- **WHEN** PORTS reads `8080:80 127.0.0.1:5432:5432 53/udp` and the user runs the image
- **THEN** container port 80/tcp is published on host port 8080 on every address, 5432/tcp on 127.0.0.1:5432, and 53/udp on a host port the engine chooses

#### Scenario: Volume and bind mount
- **WHEN** VOLUMES reads `pgdata:/var/lib/postgresql/data /srv/conf:/etc/app:ro` and the user runs the image
- **THEN** the named volume `pgdata` is mounted at `/var/lib/postgresql/data` and the host directory `/srv/conf` is mounted read-only at `/etc/app`

### Requirement: Invalid input stays in the form
When a field does not follow the run input syntax, the form SHALL NOT contact the engine. It SHALL show an error line below the fields, in the error color and starting with `✗` so that it is visible without color, which names the field and the offending entry. It SHALL focus that field and keep every value as typed. When NAME is the name of a container in the latest snapshot, the form SHALL report that the name is in use, without contacting the engine. When REMOVE is on and RESTART is not `no`, the form SHALL report that a container removed on exit cannot have a restart policy, without contacting the engine. Editing any field SHALL clear the error line.

#### Scenario: Port range
- **WHEN** PORTS reads `8000-8010:8000-8010` and the user presses Enter
- **THEN** no request reaches the engine, the error line says that port ranges are not supported, PORTS is focused and still reads `8000-8010:8000-8010`

#### Scenario: Environment entry without a value
- **WHEN** ENV reads `HOME` and the user presses Enter
- **THEN** no request reaches the engine and the error line asks for `KEY=value`

#### Scenario: Name in use
- **WHEN** a container named `web` exists, NAME reads `web` and the user presses Enter
- **THEN** no request reaches the engine and the error line says the name `web` is in use

#### Scenario: Remove with a restart policy
- **WHEN** REMOVE is on, RESTART reads `always` and the user presses Enter
- **THEN** no request reaches the engine and the error line explains that the two options cannot be combined

### Requirement: Run creates and starts the container
On Enter with valid input, the form SHALL create a container from the image with the given name, environment, published ports, mounts, restart policy and removal on exit, and the image's own command, entrypoint and other configuration. It SHALL then start the container, without attaching to it or allocating a TTY. While the run is in progress, the status area SHALL show an in-progress indicator, and a second Enter SHALL be ignored. The run SHALL use the image the selected row showed when the form opened: when the row's reference names a different image by the time the run starts, nothing SHALL be created and the form SHALL say that the reference has moved. The new container SHALL record the row's reference as its image, as `docker run` does, so the containers view's IMAGE column shows that reference rather than an image ID, when the row has one.

#### Scenario: Run with defaults
- **WHEN** the form for `redis:7` is submitted with every field at its initial value
- **THEN** a container with an engine-generated name is created from `redis:7` and started, and it is listed as running with image `redis:7`

#### Scenario: Tag moved meanwhile
- **WHEN** the form for `app:latest` is open, `app:latest` is retagged to another image, and the user presses Enter
- **THEN** no container is created and the form's error line says that `app:latest` now refers to a different image

### Requirement: Engine failures stay in the form
When the engine refuses to create or start the container, the form SHALL stay open with every value kept, show the engine's error text on its error line, and also report the failure in the status area. When the container was created but could not be started, the form SHALL remove that container, forcibly and with its anonymous volumes, before reporting, so that submitting again does not fail on its name and no volumes are orphaned. A container the engine has already removed (as it does for one created with REMOVE on), or is removing, SHALL count as removed. If the removal otherwise fails, the error line SHALL say that the container was left behind and name it. If the user has left the form before the result arrives, the status area SHALL still report the outcome.

#### Scenario: Host port in use
- **WHEN** host port 8080 is in use, PORTS reads `8080:80`, and the user presses Enter
- **THEN** the form stays open with PORTS still reading `8080:80`, the error line shows the engine's error, the status area shows the same failure, and no container from this run remains

#### Scenario: Retry after fixing
- **WHEN** a run with NAME `web` failed to start because its host port was in use, and the user changes the port and presses Enter
- **THEN** a container named `web` is created and started

#### Scenario: Engine unreachable
- **WHEN** the engine is not connected and the user presses Enter on valid input
- **THEN** the form stays open and its error line says that the engine is not connected

### Requirement: Successful run shows the new container
When the container has started, the status area SHALL report success, naming the container. If the run form is still the top view, it SHALL be replaced on the stack by a containers view listing the containers (running and stopped) created from the image, the same view Enter opens from the images view, with the new container selected as soon as it is listed, unless the user has moved the selection before then, by keyboard or mouse. Esc in that view SHALL return to the images view. If the user has left the form before the result arrives, no view SHALL be opened.

#### Scenario: Run succeeds
- **WHEN** the form for `nginx:1.27` is submitted with NAME `web` and the container starts
- **THEN** the status area reports that `web` was started, the frame title reads `images > nginx:1.27 > containers`, and `web` is selected once it appears

#### Scenario: Form left before the result
- **WHEN** the user submits the form and presses Esc before the run completes
- **THEN** the images view stays on top and the status area reports the outcome when it arrives

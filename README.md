<p align="center">
  <img src="assets/drydock-logo.jpg" alt="drydock logo" width="400">
</p>

# drydock

[![CI](https://github.com/alexnakagama/drydock/actions/workflows/ci.yml/badge.svg?branch=master)](https://github.com/alexnakagama/drydock/actions/workflows/ci.yml)

A terminal UI for managing a local Docker engine: containers, images,
volumes, Compose projects and networks, with live updates from the engine's
event stream.

drydock lists, filters and acts on containers (start, stop, pause, restart,
delete, logs, inspect, shell, prune), images (pull, run, delete, inspect, prune),
volumes (create, delete, inspect, prune), Compose projects (start, stop,
restart) and networks (delete, inspect, prune). It is pre-1.0: key bindings
and behavior may still change between minor versions.

## Install

### Prebuilt binaries

Each [GitHub Release](https://github.com/alexnakagama/drydock/releases)
publishes a `tar.gz` archive per platform (Linux and macOS, `amd64` and
`arm64`) and a `checksums.txt` file with their SHA-256 sums. The binaries are
built with cgo disabled and need no libraries beyond the operating system.

Download an archive and the checksums file, verify the archive, and install
the binary. Set `VERSION` to the release you want (without the leading `v`),
and `OS`/`ARCH` to your platform:

```sh
VERSION=0.19.0
OS=linux      # linux or darwin
ARCH=amd64    # amd64 or arm64
archive="drydock_${VERSION}_${OS}_${ARCH}.tar.gz"
base="https://github.com/alexnakagama/drydock/releases/download/v${VERSION}"

# Each step runs only if the previous one succeeded: a failed download or a
# checksum mismatch stops before anything is installed.
# On macOS, replace `sha256sum -c -` with `shasum -a 256 -c -`.
curl -fsSLO "$base/$archive" &&
  curl -fsSLO "$base/checksums.txt" &&
  awk -v f="$archive" '$2 == f' checksums.txt | sha256sum -c - &&
  tar -xzf "$archive" drydock &&
  sudo install -m 0755 drydock /usr/local/bin/drydock &&
  drydock -version
```

If the checksum check fails, do not install the binary. The checksums detect a corrupted or tampered download, but they are
published next to the archives, so they do not prove who built the release.
Release binaries are not signed.

**macOS:** the binaries are not signed or notarized. If you downloaded the
archive with a browser, Gatekeeper quarantines the binary and refuses to run
it. After verifying the checksum and installing, remove the quarantine
attribute from the installed binary:

```sh
sudo xattr -d com.apple.quarantine /usr/local/bin/drydock
```

Downloads made with `curl` are not quarantined and need no extra step (the
command then reports that the attribute does not exist, which is harmless).

### With Go

With Go 1.27 or newer:

```sh
go install github.com/alexnakagama/drydock/cmd/drydock@latest
```

This installs into `$(go env GOPATH)/bin`, which must be on your `PATH`.

## Requirements

- **Linux or macOS.** Linux is the primary platform. On macOS, the unit
  tests run in CI, but drydock is not tested against a real engine there.
  Windows is not supported.
- **Access to a Docker engine.** drydock talks to the engine directly
  through the Docker Engine Go SDK, using the endpoint of the active Docker
  context (see [Docker contexts](#docker-contexts) below). With the `default`
  context, the endpoint is `DOCKER_HOST` (with `DOCKER_TLS_VERIFY` and
  `DOCKER_CERT_PATH` for TLS), or the default local socket
  `unix:///var/run/docker.sock`. Your user needs permission to use that
  socket, usually through membership in the `docker` group:

  ```sh
  sudo usermod -aG docker "$USER"   # then log out and back in
  ```

  Membership in the `docker` group is equivalent to root access on the
  host. For a less privileged setup, use
  [rootless Docker](https://docs.docker.com/engine/security/rootless/) and
  point `DOCKER_HOST` at its socket:

  ```sh
  export DOCKER_HOST="unix://$XDG_RUNTIME_DIR/docker.sock"
  ```
- **For `ssh://` endpoints: `ssh` on `PATH` and a remote `docker` CLI.**
  drydock runs `ssh <host> docker system dial-stdio`, as the `docker` CLI
  does, so the OpenSSH client must be installed locally and the remote host
  needs the `docker` CLI, version 18.09 or newer. Authentication must be
  non-interactive (an agent, an unencrypted key or a hardware key that needs
  no prompt), and the host key must already be in `known_hosts`: drydock
  never asks for a password, passphrase or host-key confirmation.
- **The `docker` CLI on `PATH`**, only for the exec-shell feature. drydock
  hands the terminal to `docker exec -it` to open a shell in a container.
  Everything else works without the CLI.

### Docker contexts

drydock selects the active Docker context once, at startup, with the same
precedence as the `docker` CLI:

1. the `-context <name>` flag;
2. the `DOCKER_CONTEXT` environment variable;
3. the `default` context, when `DOCKER_HOST` is set;
4. the `currentContext` in the CLI config file, `$DOCKER_CONFIG/config.json`
   (`~/.docker/config.json` when `DOCKER_CONFIG` is unset);
5. otherwise, the `default` context.

The `default` context uses `DOCKER_HOST`, `DOCKER_TLS_VERIFY` and
`DOCKER_CERT_PATH`, or the default local socket. Any other context uses the
docker endpoint, TLS certificates and TLS verification setting stored for it
by `docker context create`, under `$DOCKER_CONFIG/contexts`.

An endpoint of the form `ssh://[user@]host[:port]` (from `DOCKER_HOST` or from
a context, for example `docker context create remote --docker
host=ssh://me@build-box`) is reached over SSH. TLS settings do not apply to
it and are ignored. The endpoint accepts no password, no path (other than a
trailing `/`), no query and no fragment; the port must be 1-65535 and the
user and host cannot start with `-`. An invalid endpoint makes drydock exit
before connecting.

The exec-shell feature runs the `docker` CLI, which makes its own ssh
connection without the options below. It runs in your terminal, so it can
prompt for a password or passphrase there.

#### SSH options

For `ssh://` endpoints drydock runs:

```sh
ssh -T -o BatchMode=yes -o ConnectTimeout=10 \
    -o ServerAliveInterval=15 -o ServerAliveCountMax=3 \
    [-l user] [-p port] -- host docker system dial-stdio
```

Options given with `-o` on the command line win over `~/.ssh/config`, so for
drydock's connections these four override your own `BatchMode`,
`ConnectTimeout`, `ServerAliveInterval` and `ServerAliveCountMax`; the user
and port in the endpoint likewise override `User` and `Port`. `-T`
prevents a `RequestTTY` setting from corrupting the stream. Everything else
in `~/.ssh/config` (`ProxyJump`, `IdentityFile`, `ControlMaster` and so on)
applies as usual.

drydock opens one ssh process per connection to the engine, and a busy
session opens several (requests, events, logs and stats streams). To avoid a
full handshake each time, enable connection sharing for that host:

```
Host build-box
    ControlMaster auto
    ControlPath ~/.ssh/cm-%C
    ControlPersist 10m
```

A persisted master process outlives drydock by design; stop it with
`ssh -O exit build-box`.

drydock exits with status 1, before connecting and without falling back to
another engine, when:

- the selected context does not exist (run `docker context ls` to list them);
- the CLI config file (read only when no flag, `DOCKER_CONTEXT` or
  `DOCKER_HOST` selects a context) or the context's stored files cannot be
  read or are malformed (the message names the file);
- the context's docker endpoint (or `DOCKER_HOST`) is an invalid `ssh://`
  URL.

`-version` and `-h` never read the CLI config or the context store, so they
work even when those files are broken.

> **Behavior change:** earlier versions of drydock ignored `docker context`
> settings and used only `DOCKER_HOST` or the default socket. A
> `currentContext` set in the CLI config (for example by `docker context use`)
> is now honored. To get the previous behavior, run `drydock -context default`.

> **Behavior change:** an `ssh://` endpoint used to make drydock exit with an
> "unsupported" error. It is now connected over SSH, so a context or
> `DOCKER_HOST` that points at a remote host will open a session there
> instead of failing.

## Build and run

Running `drydock` first checks that the engine is reachable (waiting at most
5 seconds, or 30 seconds for an `ssh://` endpoint). If it cannot be reached,
drydock prints the endpoint it tried and why (engine not running, permission
denied, ssh authentication or host key failure, or timeout) and exits with
status 1. Otherwise it opens the full-screen terminal UI on the containers view.
`q` or Ctrl+C quits with status 0 and restores the terminal.

Building from source needs **Go 1.27** or newer. Run from a checkout:

```sh
go run ./cmd/drydock
```

Build a binary:

```sh
go build -o drydock ./cmd/drydock
./drydock
```

Install into `$(go env GOPATH)/bin`:

```sh
go install ./cmd/drydock
```

## Using drydock

The breadcrumb tells you where you are: `drydock` followed by every view
you have opened, for example `drydock > containers` or
`drydock > containers > web > logs` for a container's logs. The header
starts with `drydock` in bold as the brand mark. On terminals with a frame
around the view (see below), the header shows only the brand mark and the
frame's top edge shows the rest of the breadcrumb. On smaller terminals the
header shows the whole breadcrumb, with the last segment in bold.

After the breadcrumb, the header shows the current view's modes as pills,
each padded by one cell on a subtle background: `running` or `all`,
`stats` in a containers view, `tagged` or `all` in the
images view, `following`, `paused` or `ended` in the logs view, `matches only`
in the logs view's matches-only mode, and an applied filter or log search,
such as `/pos`. Without color the padding
still keeps the pills apart. When the header is too narrow, whole pills are
dropped from the last one, with the filter's pill kept until it is the only
one left; a pill is never cut in the middle. Only once no pill is left is
the breadcrumb shortened with `…`.

The connection state is on the right of the header
(`● connected`). When the active Docker context is not `default`, the
connection state is preceded by `ctx:<name>`, for example
`ctx:colima ● connected`, so you always see which engine your actions
apply to. With the `default` context there is no indicator. Names wider
than 20 terminal cells are cut with `…`, and control characters in them are
replaced, so a name can never alter the terminal. When fewer than 10
columns would be left for the breadcrumb and pills, the context indicator is
dropped first, keeping the full connection state; only if they are still
that short is the state shortened to its symbol (`●`).

On terminals at least 5 lines tall, a tab strip below the header lists the
resources as pills with their counts in parentheses, for example `1 containers
(12)`, `2 images (34)`, `3 volumes (5)`, `4 projects (3)` and `5 networks
(6)`, and fills the pill of the one the current view belongs to. On narrow
terminals the tabs use short aliases instead, for example `1 co (12)` or `5
net (6)`. Counts appear once the first snapshot has loaded. The container,
image, volume and network counts are engine totals: every container whatever
the `a` toggle, every image object, dangling ones included, and every network,
built-in ones included. The projects count is the number of distinct Compose
project names among the containers' labels; the projects tab is shown even
when it is `(0)`.

On terminals at least 12 lines tall and 40 columns wide, the view below the
tab strip is drawn inside a rounded frame, for example
`╭─ containers ──────── 3/12 ─╮`. The frame's top edge shows the breadcrumb
without `drydock` at the left, as its title (`containers`, or
`containers > web > logs` for a container's logs, or
`images > nginx:1.27 > containers` for the containers using an image), and
the view's position at the right. List views show the selected row and how
many rows are listed: `3/12`, or `3/5 of 12` while a filter is applied. The
number after `of` counts the rows of the current view, so with `a` off it can
be lower than the tab count. The logs and inspect views show which lines are
on screen, how many there are, and how far down the last shown line is, as
`13-24/40 · 60%` (counting lines, not screen rows, when the logs view wraps);
in the logs view's matches-only mode (`f`) they count
matching lines only, and they show nothing while there are no lines yet. When the title and
the position do not both fit, the position is shown in full and the title
gives way from the front: its leading segments are replaced by `…`, as in
`… > web > logs` and then `… > logs`, and only then is the last segment
shortened with `…`, or left out when there is almost no room.

While the view has more rows or lines than fit, the frame's right side is a
scrollbar: the plain `│` border with a thumb drawn as `┃` in the accent
color, as long as the share of the rows or lines in view, and at the top or
bottom end only while the first or last one is in view. When everything
fits, the right side is the plain border.

While the frame is drawn and the terminal is at least 139 columns wide, list
views (containers, images, volumes, projects and networks, drill-downs
included) split the frame in two: the list on the left, keeping at least 98
columns, and a detail pane on the right, 38 to 60 columns wide, showing the
selected row. A divider `│`
separates them and meets the frame's edges at `┬` and `┴`; the pane's part
of the top edge carries the selected row's name, for example
`╭─ containers ── 2/3 ─┬─ web ──────╮`. While the pane is shown, the list's
scrollbar is drawn on the divider and the frame's right side is the plain
border. The pane groups the row's details into short titled sections of
labelled fields, from the data drydock already holds, with no extra engine
requests:

- a container: its state and status, image, creation time and ports; its
  Compose project and service; each network with its IP address; each mount
  as `source → destination`, marked `(ro)` when read-only; and, while stats
  are on, CPU and MEM with a memory meter when a limit is known;
- an image: its ID, every tag (`<none>` when dangling), size, creation time,
  and the containers using it;
- a volume: its driver, scope, mountpoint, creation time, and the containers
  using it;
- a network: its ID, driver, scope, whether it is internal, each subnet with
  its gateway, and the containers attached to it;
- a Compose project: its state, running count, working directory, and each
  container with its service, one-off containers listed after them.

The pane follows the selection and updates live with the list, and shows
`Nothing selected` when no row is listed. It does not scroll: a value too
wide ends in `…`, and when the fields do not fit, the last line reads
`+N more`. `v` hides or shows the pane in every list view, and the choice is
remembered (see [Remembered settings](#remembered-settings)). Turning it on in
a narrower terminal says how wide the terminal must be. Logs and inspect
views never show the pane.

On smaller terminals there is no frame and no scrollbar, and the position is
shown at the right of the tab strip instead (below 5 lines, where there is no
tab strip, it is not shown); on terminals at least 12 lines tall but
narrower than 40 columns, a thin rule separates the tab strip from the list.
The frame's glyphs, the scrollbar's included, stay visible without color.

List columns are as wide as their content needs; spare width goes to the last
column when it can grow (such as PORTS or MEM), and is otherwise left blank at
the end of the row. Number columns are right-aligned so their values line up:
CPU in the containers view, SIZE and IN USE in the images view, IN USE in the
volumes and networks views, and RUNNING in the projects view.

Rows are colored by state. Running containers are green. Paused and restarting
containers are orange. Exited, created and dead containers, dangling images,
and volumes and networks no container uses are dimmed. The containers view
also starts each STATUS cell with a state glyph: `●` running, `◐` paused or
restarting, `○` exited, created or dead. The selected row is highlighted and
marked with `▌` in its leftmost column, without its state color; its glyph
still shows its state. Colors follow the terminal's light or dark background,
and the marker and glyphs keep the selection and states readable without color
(for example with `NO_COLOR` set).

Inspect views color their JSON by token: keys, strings, numbers (with `true`,
`false` and `null`) and punctuation each have their own color. In a
container's inspection, the value of `State.Status` takes the color of the
container's row, so `"running"` is green, `"paused"` orange and `"exited"`
dimmed.

The logs view dims a timestamp at the start of a line, such as
`2026-11-28T10:15:02.123Z` or `[2026-11-28 10:15:02 +0100]`. It colors the
first log level found in the first 512 bytes of a line: `ERROR`, `ERR`,
`FATAL`, `PANIC`, `CRIT` and `CRITICAL` in bold red, `WARN` and `WARNING` in
orange, and `DEBUG` and `TRACE` dimmed. `INFO` keeps the default color. A
level in uppercase is recognized as a whole word anywhere in that window. In
any other case it is recognized only as the value of `level=` or `lvl=`, as a
JSON `"level"` value, or alone in square brackets (`level=error`, `lvl=Warn`,
`"level":"error"`, `[debug]`), so prose like "no error" is not colored. While
a log search is applied, every match on the shown lines is highlighted and
underlined, and the current match is drawn in reverse video, so matches stay
visible without color. Coloring never changes the text shown, line widths or
horizontal scrolling.

The footer line holds the current view's key hints at the left and the
global keys (`: command`, `. actions`, `? help`, `q quit`) at the right. Each key is drawn
as a keycap: padded by one cell on a subtle background, followed by its
description. The view's hints are only the keys that apply to the selected
row, most important first. For example, `x shell` appears only on a running
container, and `s` reads `stop` on a running container, `start` on an exited
or created one, and is hidden otherwise. When the hints do not fit the
terminal width, the view's hints are dropped from the end until the rest
fits, and `? help` reads `? more`; the global keys stay. On very narrow
terminals `: command` is left out first, then `q quit`, then `. actions`. No hint is ever cut
in the middle. `?` always lists every key of the current view, drawn as the
same keycaps, with the ones that do not apply right now dimmed. After the
global keys, it groups the view's keys into its actions, toggles (such as
`t stats` or `G follow`, and `v details` in every list view), marking and
navigation; every list view lists its
navigation keys (`↑/k`, `↓/j`, `g`, `G`, `pgup`, `pgdn`) there too.

Status messages (an error, the progress of a long action such as a pull, a
success message, or why the engine is unreachable) are shown in the status
area at the left of the footer line, in place of the view's hints, until
they expire. The global keys stay at the right while the message fits beside
them; a longer message takes the whole line. While the command bar is open,
its input takes the left of the footer line, with the `enter` and `esc` keys
at the right.

In a containers view, `p` reads `pause` on a running container and `unpause`
on a paused one, and is hidden for any other state or when nothing is
selected.

Switching resources replaces the whole view stack, closing any drill-down
(for example the containers using an image). `Tab`/`Shift+Tab` wrap around.
Pressing a resource's number while already at its top level does nothing, so
its filter and selection are kept; `:name` always reopens it fresh. A view
reopened this way, or with a number or `Tab`, starts with no filter and the
first row selected, but the containers and images views start in the `a`
mode you last chose in them (see [Remembered settings](#remembered-settings)).
The switching keys are ignored while typing in a filter, a prompt or the
command bar.

In a containers view, `t` replaces the PORTS column with live CPU and MEM
columns, and pressing it again brings PORTS back. The setting applies to
every containers view, drill-downs included, and is remembered for the next
run (see [Remembered settings](#remembered-settings)); the first time you run
drydock, stats are off. The values match `docker stats`:
CPU is summed across cores, so a container using two full cores shows
`200.0%`, and MEM is usage and limit with the inactive page cache excluded,
for example `512.3MiB / 2GiB`. Values refresh about once a second. A `-`
means there is no value to show: the container is not running (paused
containers included), its first sample has not arrived yet, the engine does
not report that value, or drydock is disconnected from the engine. Stats are
read from the engine only while a containers view with stats on is on
screen, and only for the running containers of that view, including those a
`/` filter hides.

A CPU or MEM cell turns the warning color when its usage reaches 70% and the
error color at 90%. CPU is measured against the host's capacity (the number
of online CPUs × 100%), so on a 4-core host `280.0%` is 70%; MEM is usage
against the memory limit. A `-` cell, or a MEM cell whose limit the engine
reports as zero, keeps its row's color. On terminals wide enough that the MEM
column has spare room, each MEM cell with a value also shows a bar of usage
against the limit after its text, for example `512.3MiB / 2GiB  ██▌░░░░░░░`,
with the bars aligned across rows. At 100 columns there is no bar inside the
frame; on a 100-column terminal too short for the frame, only a short MEM
text leaves room for one. The CPU
and MEM text itself never changes, so with `NO_COLOR` set the values read the
same, and the bars still show their level uncolored. The selected row shows
its bar with the selection highlight alone.

`o` cycles the row order of a containers view through name, CPU and MEM, and
back to name, and `O` reverses the direction of the current column. CPU and
MEM sort largest first (CPU on the value shown, MEM on memory usage), name
sorts A to Z, ties fall back to name order, and rows showing `-` come last,
in name order, in either direction. Choosing CPU or MEM turns stats on if they
are off, and cycling back to name leaves them on. The sorted column's title
carries a marker, `▲` for ascending and `▼` for descending, for example
`NAME ▲` or `CPU ▼`. The rows re-sort
each time the values refresh, and the selected container stays selected as
its row moves. Like stats, the order applies to every containers view and is
remembered for the next run; a remembered CPU or MEM order starts with stats
on. Turning stats off with `t` brings back the name order when the order is
CPU or MEM, and keeps a name order, reversed or not. On narrow terminals, the
`O` hint is the first footer hint dropped, then `o`, then `t`; `?` still
lists all three.

> **Behavior change:** the `sort cpu` and `sort mem` pill in the header of a
> containers view is gone. The order now shows as the `▲`/`▼` marker on the
> sorted column's title, in every list view.

The other list views sort the same way, with `o` moving to the next column
and `O` reversing it (the footer hint names the column `o` will pick):

| View     | `o` cycles through                    | Natural direction                                    |
|----------|---------------------------------------|------------------------------------------------------|
| Images   | REPOSITORY:TAG, SIZE, CREATED, IN USE | A to Z; largest first; newest first; most used first |
| Volumes  | NAME, IN USE                          | A to Z; most used first                              |
| Networks | NAME, IN USE                          | A to Z; most used first                              |
| Projects | PROJECT, STATE                        | A to Z; running, partial, exited                     |

Every view starts sorted by name, A to Z. Ties on another column are ordered by
name and never reversed, rows with no value come last in both directions, and in the images
view dangling images stay last while the order is REPOSITORY:TAG, in either
direction. With the mouse on, a click on a sortable column's title sorts by
that column, and a click on the title of the column already sorted reverses it
(see [Mouse](#mouse)). Each view's order is remembered for the next run (see
[Remembered settings](#remembered-settings)).

The projects view (`4` or `:projects`) lists one row per Compose project,
derived from the `com.docker.compose.project` label Docker Compose puts on
every container it creates, sorted by name by default (see above). drydock does not read Compose
files or run the `docker compose` CLI. The columns are PROJECT, RUNNING
(running/total service containers), STATE (`running` when every service
container is running, `exited` when every one is exited, created or dead,
`partial` otherwise, for example with one container paused) and WORKING
DIR, with your home directory shown as `~`. A project disappears once its
last container is removed. Containers created by
`docker compose run` (one-off containers) are listed in the project's
drill-down but are not counted in RUNNING or STATE and are never acted on.

`Enter` opens the project's containers, where `P` prunes only that project's
stopped containers. `s` stops the project's running service containers or,
when none is running, starts its created and exited ones; `r` restarts every
service container that is not paused. Paused containers are never touched;
press `p` on the container to unpause it first. The containers are acted on
in parallel, without confirmation; when some fail, the status area names them
and shows the first error. Start only starts containers that already exist:
unlike `docker compose up`, it does not create services whose containers were
removed, and it does not follow `depends_on` ordering.

While any container in the engine belongs to a Compose project, every
containers view shows a column after NAME: PROJECT in the root containers view
and in the image, volume and network drill-downs, and SERVICE in a project's
drill-down. Containers without the label show `-`. The column is shown
whatever the `a` toggle and the filter, and `/` also matches it. With no
Compose container the column is not shown.

The networks view (`5` or `:networks`) lists every network, sorted by name by
default, with the columns NAME, DRIVER, SCOPE, SUBNET and IN USE. SUBNET shows the
first IPv4 subnet (or the first subnet when there is no IPv4 one), followed
by `+N` when the network has N more, or `-` when it has none. IN USE counts
the containers attached to the network, running or stopped; networks with
none are dimmed. `Enter` opens the attached containers; `P` there prunes only
the stopped ones, as in any containers view. `i` shows the network's
inspection JSON.

The built-in networks, `bridge`, `host`, `none` and the Swarm ingress
network, are listed like any other but cannot be deleted: `d` is not shown
for them, and pressing it only reports an error. On any other network, `d`
asks for confirmation and names the attached containers. With a running
container attached, the engine refuses the removal; with only stopped ones,
the network is removed and those containers will not start until they are
reconnected to a network. Removal is never forced.

`P` in the networks view lists the networks that are not built-in and that
no container uses, running or stopped, and on confirmation removes exactly
those. This differs from `docker network prune`, which removes every network
with no active endpoints, in practice every network without a running or
paused container attached: a network whose only users are stopped
containers, such as the `<project>_default` network of a stopped Compose
project, is removed by `docker network prune` but kept by drydock, so those
containers can still start.

Marking rows: in the containers views (the root view and every drill-down) and in the
images, volumes and networks views, `Space` marks or unmarks the selected
row and moves the selection down one row. `Ctrl+A` marks every listed row,
or unmarks them all when every listed row is already marked. A marked row
shows `✓` next to the selection marker, on the selected row too, so marks
stay visible without color. The projects, logs and inspect views have no
marks, and `Space` typed into a filter, a prompt or the command bar is just
a space.

Marks belong to one view: a drill-down starts with no marks, the view below
it keeps its own while the drill-down is open, and switching resources or
closing a drill-down drops them. They are never saved. A mark follows its
resource across refreshes, re-sorting, the stats toggle, the `a` toggle and
filter changes, and is dropped when the resource is removed from the engine
(a container recreated under the same name is not marked) or leaves a
drill-down's scope. While rows are marked, the list position (in the frame's
top edge, or next to the tabs without a frame) adds the count, as
`3/12 · 4 marked`, or `1/5 of 12 · 4 marked, 1 hidden` when a filter or the
`a` toggle hides some of them. `Esc` clears an applied
filter first, then the marks, and only then goes back.

While any listed row is marked, `s`, `p`, `r` and `d` act on the listed
marked rows instead of the selected row, which is included only if it is
marked. Marked rows that are hidden are never acted on; when every marked
row is hidden, the key reports how many are hidden and does nothing, rather
than acting on the selected row. In the containers views, `s` stops the
marked running containers or, when none is running, starts the marked
created and exited ones; `p` pauses the marked running containers or, when
none is running, unpauses the marked paused ones; `r` restarts every marked
container that is not paused. The other marked containers are skipped and
counted, for example `stopped 3 containers, 1 skipped`, and the footer hints
say what each key would do and to how many rows (`s stop 2`, `d delete 3`).
These run in parallel without confirmation, like the project actions.

`d` asks for confirmation once for all the marked rows. The dialog counts
them, lists up to 10 by name (fewer when its warnings need the room, then
`… and N more`), and names the containers
that will be force-removed (running, paused or restarting ones, as with a
single delete; their volumes are kept), the image tags that will only be
untagged because other references remain, and the volumes and networks
that are in use and that the engine will refuse to remove. Each row is
removed with the same checks as a single delete. When every tag of an image
is marked, the image itself is removed. A bulk action carries on past
failures: the status area counts the outcomes, names the failed rows and
shows the first error, and a row another client removed meanwhile counts
as already gone. Marks are kept after an action, so you can stop marked
containers and then delete them.

Built-in networks cannot be marked: `Space` on one reports an error and
still moves down, and `Ctrl+A` skips them. Keys that open a view or work on
one row (`Enter`, `l`, `i`, `x`) and keys with a scope of their own (`P`,
`a`, `t`, `o`, `O`, `/`, image `p` pull and `r` run, volume `c` create) ignore marks.

`Ctrl+A` is the prefix key of GNU screen (and of some tmux setups), so
inside such a multiplexer it may never reach drydock; mark rows one by one
with `Space` there, or send the prefix twice (`Ctrl+A a` in screen).

Global keys and list navigation:

| Key               | Action                                                        |
|-------------------|---------------------------------------------------------------|
| `1`-`5`           | Switch to containers/images/volumes/projects/networks (no-op if already there) |
| `Tab`/`Shift+Tab` | Switch to the next/previous resource                          |
| `:`               | Command bar: `containers`, `images`, `volumes`, `projects`, `networks` (`co`, `im`, `vol`, `pr`, `net`) |
| `/`               | Filter the list (case-insensitive); Esc clears it             |
| `j`/`k`, arrows   | Move the selection; `g`/`G` jump to the first/last row        |
| `Space`           | Mark or unmark the selected row and move down (see marking rows above) |
| `Ctrl+A`          | Mark every listed row, or unmark them all                     |
| `v`               | Show or hide the detail pane in list views (needs the frame and 139 columns) |
| `Esc`             | Clear the filter (or the log search), then the marks, otherwise go back to the previous view |
| `.`               | Action menu: the current view's actions (see [Action menu](#action-menu)) |
| `m`               | Turn the mouse on or off (see [Mouse](#mouse))                |
| `?`               | Help                                                          |
| `q`               | Quit (Ctrl+C quits from anywhere, even inside a text input)   |

Actions in the resource views. Delete and prune ask for confirmation first.
Container prune removes only the stopped (exited, created or dead) containers
in the view's scope: every container in the root view, or only the containers
using that image, volume or network, or belonging to that project, in a
drill-down, including ones hidden by `a` or a `/` filter. Running, paused and
restarting containers are never removed, and the pruned containers' volumes
are kept:

| View       | Keys                                                               |
|------------|--------------------------------------------------------------------|
| Containers | `s` start/stop, `p` pause/unpause, `r` restart, `d` delete, `l` logs, `i` inspect, `x` shell, `a` all/running, `P` prune stopped, `t` stats/ports, `o` sort name/CPU/MEM, `O` reverse |
| Images     | `Enter` containers using it, `p` pull, `r` run, `d` delete, `i` inspect, `P` prune dangling, `a` all/tagged, `o` sort, `O` reverse |
| Volumes    | `Enter` containers using it, `c` create, `d` delete, `i` inspect, `P` prune unused, `o` sort, `O` reverse |
| Projects   | `Enter` containers, `s` start/stop, `r` restart, `o` sort, `O` reverse |
| Networks   | `Enter` containers attached to it, `i` inspect, `d` delete (not on built-in networks), `P` prune unused, `o` sort, `O` reverse |
| Logs       | `G` follow, `/` search, `n`/`N` next/previous match, `f` matches only, `w` wrap, `t` timestamps, `r` reopen an ended stream |

Flags:

| Flag              | Description                                              |
|-------------------|----------------------------------------------------------|
| `-context <name>` | Use the named Docker context (see [Docker contexts](#docker-contexts)). |
| `-version`        | Print version information and exit.                      |
| `-h`              | Show usage and exit.                                     |

### Action menu

`.` opens a menu over the body that lists every action and toggle of the
current view that applies right now, each with its key, so a hint the footer
had no room for is still one keypress away. It lists what the footer would
show with unlimited room: for a running container, `l logs`, `s stop`,
`p pause`, `x shell`, `i inspect`, `r restart`, `d delete`, `a all/running`,
`/ filter`, `P prune stopped`, `t stats`, `o sort cpu` and `O reverse`. Keys that do not
apply (`x shell` on an exited container) are left out, and so are navigation,
marking and global keys. With rows marked, bulk entries read as the footer
does (`delete 3`), and the top edge of the menu shows the selected row's name
and `· N marked`. In a view with no actions, such as inspect, `.` shows
`no actions here` instead.

`j`/`k` or the arrows move the cursor (wrapping at the ends) and `g`/`G` jump
to the first/last entry. `Enter` runs the entry under the cursor, and so does
the entry's own key (`r` restarts), unless the menu uses that key itself
(`j`, `k`, `g`, `G`, `.`, `Esc`, `Enter`, `Home`, `End` and the arrows). Running an entry closes the menu and acts
as pressing its key, so `d delete` still asks for confirmation. `Esc` or `.`
closes the menu without running anything; other keys do nothing. With the
mouse on, a right click on a row selects it and opens its menu, and a click
on an entry runs it (see [Mouse](#mouse)).

### Running a container

`r` in the images view opens a run form for the selected image (nothing
happens with no row selected). The form is a view of its own, shown as
`images > nginx:1.27 > run`, with six fields:

| Field   | Syntax | Example |
|---------|--------|---------|
| NAME    | Optional. 2 to 255 characters: a letter or digit, then letters, digits, `_`, `.` or `-`. Empty lets the engine generate a name. | `web` |
| PORTS   | `[host-ip:]host-port:container-port[/proto]`, or `container-port[/proto]` to publish on a host port the engine chooses. `proto` is `tcp` (default), `udp` or `sctp`. Put an IPv6 host IP in brackets, without a zone. Port ranges are not supported. | `8080:80 127.0.0.1:5432:5432 53/udp` |
| ENV     | `KEY=value`; the value may be empty. When a key repeats, the last value wins. | `JAVA_OPTS="-Xmx1g -Xms256m" DEBUG=1` |
| VOLUMES | `source:target[:ro]` (or `:rw`). The target is an absolute path. The source is an absolute path on the engine's host (a bind mount) or a volume name, which is created if it does not exist. | `pgdata:/var/lib/postgresql/data /srv/conf:/etc/app:ro` |
| RESTART | `no` (default), `on-failure`, `unless-stopped` or `always`. | |
| REMOVE  | Off by default. When on, the engine removes the container when it exits. It cannot be combined with a restart policy other than `no`. | |

PORTS, ENV and VOLUMES take several entries separated by spaces. Single or
double quotes group an entry that contains spaces and are not part of the
entry; inside double quotes, `\"` and `\\` stand for a quote and a backslash.
An unclosed quote is an error. Each text field holds up to 4096 characters.

The form takes every printable key, so `q`, `:`, `?`, `.`, `m`, `v` and the digits
are typed into the focused field (or ignored on RESTART and REMOVE) instead of
quitting or switching views; `Ctrl+C` still quits. `Tab` or `↓` moves to the
next field and `Shift+Tab` or `↑` to the previous one, wrapping around. On
RESTART, `Space` or `→` picks the next value and `←` the previous one; on
REMOVE, `Space`, `←` and `→` toggle it. `Enter` runs the container and `Esc`
closes the form without creating anything.

The container is created with the image's own command, entrypoint and
configuration, then started detached, without a TTY. As `docker run` does, it
records the row's reference (`nginx:1.27`) as its image. If that reference has
been moved to another image since the form opened, nothing is created and the
form says so.

drydock checks the input before it contacts the engine. A mistake, a name that
another container already uses, or REMOVE combined with a restart policy is
shown below the fields on a line that starts with `✗`, with the offending field
focused and every value kept; editing a field clears the line. An engine
failure is shown the same way and in the status area. When the engine creates
the container but cannot start it, for example because the host port is in
use, drydock force-removes that container and its anonymous volumes, so fixing
the form and pressing `Enter` again does not hit a name conflict. If that
removal fails, the error line says the container was left behind and names it.

Bind sources are paths on the engine's host, not on the machine running
drydock; this matters with a remote [Docker context](#docker-contexts).

On success, the status area reports the container's name and the form is
replaced by the image's containers view (`images > nginx:1.27 > containers`,
the view `Enter` opens), with the new container selected once it is listed,
unless you have moved the selection meanwhile. `Esc` there returns to the
images view. If you leave the form before the result arrives, the status area
still reports the outcome and no view is opened.

Other `docker run` options (networks, resource limits, labels, a custom
command or entrypoint, an interactive TTY and so on) are not available; use
`docker run` for those.

### Logs

The logs view streams a container's output, starting with its last 1 000 lines
and keeping at most the newest 10 000 (and 32 MiB of text).
Scrolling up pauses following, and the header then reads `paused`, or
`paused · 42 new` once lines have arrived since (only matching lines in
matches-only mode); `G` or scrolling back to the newest line resumes it.

- `/` opens the search, which applies as you type; Enter keeps it and Esc
  clears it. Every line stays shown and each occurrence of the text is
  highlighted in place (case-insensitively). The search matches the
  container's own text, never the timestamp column. One match is the current
  one, and the header shows its position as `/error 3/7`, or `/error no match`.
  When the search starts, the current match is the newest one at or above the
  line last shown (the newest line while following), or the oldest one if
  there is none, and the view scrolls to show it. A first match that arrives
  later becomes current without scrolling.
- `n` and `N` move to the next newer and the next older match, wrapping around
  at the ends with a status message. They do nothing without a search.
- `f` narrows the view to the matching lines; pressing it again shows every
  line. The header shows a `matches only` pill while it is on. Esc clears the
  search and, with it, matches-only mode. `f` does nothing without a search.
- `w` wraps long lines onto several rows instead of scrolling them sideways,
  so `←` and `→` do nothing while it is on. The wheel and the page keys then
  scroll by rows.
- `t` shows the time the engine recorded for each line, in UTC as
  `2026-11-28T10:15:02.123Z`, as a dimmed column that counts toward the
  line's width. A line without a recorded time, or the continuation of a line split
  for length, gets blank space of the same width. Turning it on or off does
  not reopen the stream.

- `G` follows the newest line again, and `r` reopens the stream once it has
  ended, replacing the kept lines with the new backlog and keeping the search.

`w` and `t` apply to every logs view and are remembered (see
[Remembered settings](#remembered-settings)); a search is not.

### Mouse

drydock uses the mouse while it is turned on, which it is by default:

- The wheel moves the selection one row per step in the list views, and
  scrolls the logs and inspect views three lines per step (sideways with a
  horizontal wheel). While the logs view wraps lines, a step scrolls three
  screen rows and the horizontal wheel does nothing. Scrolling the logs up pauses following, and scrolling
  back to the newest line resumes it, as the keys do.
- A click on a row selects it, and the detail pane follows.
- A right click on a row selects it and opens its action menu (see
  [Action menu](#action-menu)). With the menu open, a click on an entry runs
  it, the wheel moves its cursor (without wrapping), and a click outside the menu
  closes it.
- A click on the title of a sortable column sorts by it, and a click on the
  title of the column already sorted reverses it, as `O` does. Only the cells
  the title text is drawn on respond, not the gaps or blank space around it,
  and neither the selection nor the marks change.
- A click on a tab switches to that resource, as its number key does.
- A click on a footer hint, its keycap or its description, acts as pressing
  that key: `l logs` opens the logs, and `d delete` asks for confirmation as
  `d` does.
- A click on the scrollbar jumps to that point of the list or the output,
  and dragging along it keeps scrolling until the button is released.

While a dialog, the help or the command bar is open, or a filter or search
is being typed, only footer hints (and an open action menu) respond to the
mouse, as only the keys they name would. The wheel and clicks over the detail
pane, the header and the frame's edges do nothing, and so do right clicks
outside list rows and middle clicks.

While drydock captures the mouse, a plain drag no longer selects text in
the terminal. Most terminals still select with Shift held while dragging. To
get plain selection back, press `m`: the status area reads
`mouse off: drag selects text`. `m` turns the mouse on again, and the choice
is remembered for the next run (see
[Remembered settings](#remembered-settings)). `m` is listed under `Global`
in `?`, but not in the footer.

### Remembered settings

drydock remembers a few display choices across runs, saving them each time
you change one, with no command and no file to edit:

- `t`: stats on or off in the containers views;
- `o` and `O`: the sort column and direction of each list view (containers,
  images, volumes, networks and projects);
- `a` in the root containers view: running containers only, or all;
- `a` in the images view: dangling images hidden or shown;
- `v`: the detail pane shown or hidden;
- `m`: the mouse on or off;
- `w` and `t` in the logs view: line wrapping and timestamps.

Nothing else is saved: not filters, log searches, marks, the selection or the current
view, and not the `a` mode of a containers drill-down (the containers using
an image, volume, network or project), which always starts showing all
containers. The first time you run drydock it starts with stats off, sorted
by name in every view, running containers only, dangling images hidden, the detail pane
shown, the mouse on, and logs neither wrapped nor timestamped. A setting the file does not record, such as the mouse
or the logs settings in a file saved by an earlier version, takes its
default. A remembered
CPU or MEM sort always starts with stats on. The root
containers view and the images view start in the remembered `a` mode
whenever they are opened, including with `:containers`, `:images`, a number
or `Tab`, and pressing `a` there updates it.

The settings live in `$XDG_STATE_HOME/drydock/state.json`, or
`~/.local/state/drydock/state.json` when `XDG_STATE_HOME` is unset or not an
absolute path, on Linux and macOS alike. When `HOME` is unset, the home
directory comes from the user database; when no home directory can be found
either, nothing is saved, without a warning. drydock creates the directory
with mode 0700 and the file with mode 0600, and replaces the file as a whole
on each save, so an interrupted save leaves the previous settings. Delete the
file to reset every setting. If `state.json` is a symbolic link, the next save
replaces the link with a regular file; to keep the settings in another place,
such as a dotfiles repository, link the `drydock` directory instead.

With every setting at its default, the file reads:

```json
{
  "version": 1,
  "containers": {
    "stats": false,
    "sort": "name",
    "reverse": false,
    "all": false
  },
  "images": {
    "all": false,
    "sort": "name",
    "reverse": false
  },
  "volumes": {
    "sort": "name",
    "reverse": false
  },
  "networks": {
    "sort": "name",
    "reverse": false
  },
  "projects": {
    "sort": "name",
    "reverse": false
  },
  "layout": {
    "detail": true
  },
  "input": {
    "mouse": true
  },
  "logs": {
    "wrap": false,
    "timestamps": false
  }
}
```

`sort` is the sort column of its view: `name`, `cpu` or `mem` for containers;
`name`, `size`, `created` or `inuse` for images; `name` or `inuse` for volumes
and networks; `name` or `state` for projects. `reverse` is `true` when the
order is the opposite of the column's natural direction. A missing or unknown
`sort` gives name A to Z for that view and ignores its `reverse`. The sort
keys are optional and the file version stays 1, so an earlier drydock still
reads `containers.sort` and ignores the rest; an earlier drydock that saves
afterwards drops the new keys. `containers.all` is the root containers
view's `a` mode, `images.all` the images view's, `layout.detail` whether
the detail pane is shown, `input.mouse` whether the mouse is on, and
`logs.wrap` and `logs.timestamps` whether the logs view wraps lines and shows
timestamps.

The file is read once, when the terminal UI starts: `-version`, `-h` and
startup errors never touch it. Several drydock instances do not see each
other's changes; the file holds the settings of whichever saved last. On
quit, drydock waits up to 2 seconds for a save still in progress.

Problems with the file never stop drydock. When it is not a regular file,
cannot be read, is larger than 64 KiB, is not valid, or was written by a newer
drydock, drydock starts with the defaults and shows `saved settings ignored`
with the file's path in the status area. An ignored file is replaced by the
next change, except one written by a newer drydock, which is never
overwritten: changes then last only until you quit. A setting with a value
this version does not know takes its default, without a warning. When a save
fails, for example because the directory is read-only, the status area shows
`settings not saved` and the reason once per session; the setting still
applies until you quit, and later changes are still saved when possible.

## Development

```sh
go build ./...
gofmt -l .
go vet ./...
golangci-lint run ./...
go test -race ./...
```

Linting uses [golangci-lint](https://golangci-lint.run/) v2 with the
configuration in `.golangci.yml`. CI pins the version (see
`GOLANGCI_LINT_VERSION` in `.github/workflows/ci.yml`); use the same one
locally to get the same results. To also lint the integration tests:

```sh
golangci-lint run --build-tags integration ./...
```

Integration tests run against a real engine and are opt-in, behind the
`integration` build tag. They create labeled test resources and remove them
afterwards.

```sh
go test -tags integration ./...
```

CI (`.github/workflows/ci.yml`) runs all of the above on every push to
`master` and every pull request: lint, unit tests with `-race` on Linux and
macOS, the integration tests on Linux, and a cross-compile of every release
target with GoReleaser.

## Releasing

Releases are cut from `master` by pushing a semver tag:

```sh
git switch master && git pull --ff-only
git tag vX.Y.Z && git push origin vX.Y.Z
```

The tag push starts `.github/workflows/release.yml`. It runs the full CI
suite on the tagged commit, refuses tags whose commit is not on `master`,
checks that the binary reports exactly `drydock vX.Y.Z`, and then publishes a
GitHub Release with GoReleaser (configuration in `.goreleaser.yaml`): the
four archives, `checksums.txt` and a changelog generated from the commits
since the previous tag. Tags with a pre-release suffix, such as
`v0.2.0-rc.1`, are marked as pre-releases.

If the workflow fails before the `goreleaser release` step, nothing is
published. Delete the tag
(`git tag -d vX.Y.Z && git push --delete origin vX.Y.Z`), fix the problem on
`master`, and tag again.

If it fails during or after that step, a GitHub Release may already be public.
Delete the release and its tag
(`gh release delete vX.Y.Z --cleanup-tag --yes && git tag -d vX.Y.Z`), fix the
problem, and prefer releasing the next patch version over reusing the tag:
users or the Go module proxy may already have fetched it.

To check the release configuration locally without publishing anything:

```sh
goreleaser check
goreleaser release --snapshot --clean
```

## License

MIT. See [LICENSE](LICENSE).

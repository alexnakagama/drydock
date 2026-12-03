# Proposal

## Why

On a wide terminal, most of the frame is empty. A list with a few rows fills a few lines on the left, and the rest of the width is spare columns or blank space. Meanwhile, seeing a row's mounts, networks, all of an image's tags, or which containers use a volume takes a drill-down or a full inspect view. A detail pane for the selected row puts that space to use. It also gives drydock the split-view look of a finished TUI. Earlier changes listed it as out of scope four times. With the chrome now refined, it is the most visible piece still missing.

## What Changes

- **Detail pane in list views**: on terminals at least 139 columns wide where the frame is drawn, the frame is split in two. The list keeps at least 98 columns on the left, the width every containers layout is sized for. The detail pane on the right shows the selected row. The pane is 38 to 60 columns wide; the list takes the rest.
- **Pane borders**: a vertical divider separates the list from the pane. It joins the frame's top and bottom edges with `┬` and `┴`. The pane's part of the top edge carries the selected row's name as its title, for example `┬─ web ──…─╮`. The list's part keeps the breadcrumb and the position.
- **Scrollbar moves to the divider**: while the pane is shown, the list's scrollbar is drawn on the divider, at the list's right edge. The frame's outer right side is then the plain border.
- **Content for each resource**, from data drydock already holds, as labelled fields in short titled sections:
  - container: state glyph and status, image, created, ports, Compose project and service, networks with their IP addresses, mounts, and CPU and MEM with a memory meter while stats are on
  - image: ID, every tag, size, created, and the containers using it with their states
  - volume: driver, scope, mountpoint, created, and the containers using it
  - network: ID, driver, scope, internal flag, subnets and gateways, and the containers attached to it
  - Compose project: state, running count, working directory, and each container with its service and state
- **Live content**: the pane follows the selection and updates with every snapshot and stats batch, like the list. It makes no extra engine requests.
- **Long content is cut**: a value too wide for the pane ends in `…`. When the fields do not fit the pane's height, the last line reads `+N more` and the rest is cut. The pane does not scroll.
- **`v` toggles the pane**: a new global key, active in every list view, shows or hides the pane. It is listed under `Toggles` in the help overlay and is not shown in the footer. Turning the pane on while the terminal is narrower than 139 columns shows a short informational status message saying how wide the terminal must be.
- **Remembered across runs**: whether the pane is shown is saved with the other remembered settings. It defaults to shown.
- Logs and inspect views, the header, the tab strip, the footer, dialogs and every existing key binding stay as they are. Terminals narrower than 139 columns look exactly as they do now.

Out of scope: scrolling or focusing the pane, a pane in the logs or inspect views, a pane below the list on narrow terminals, mouse interaction, configurable pane width, extra engine requests (such as a full inspect) to fill the pane, history or sparklines, and user-configurable themes.

## Capabilities

### New Capabilities
- `detail-pane`: the split frame on wide terminals, the pane's border and title, what it shows for each resource, how it fits its content, live updates, and the `v` toggle.

### Modified Capabilities
- `saved-preferences`: whether the detail pane is shown becomes a remembered setting, with "shown" as its default.
- `tui-navigation`: the frame scrollbar is drawn on the divider while the pane is shown, and the help overlay's `Toggles` section lists `v` in list views.

## Impact

- `internal/ui`: a new optional view interface for views that provide details. The root splits the frame, draws the divider and the pane, sizes the top view to the list's width, handles `v`, and adds it to the help overlay. `render.go`'s frame code and the scrollbar placement change.
- `internal/ui/components`: a renderer for labelled detail fields and sections, sharing the help overlay's section-rule style and the existing `Bar` meter.
- `internal/ui/views`: the containers, images, volumes, networks and projects views each build their details from their snapshot and, for containers, the stats they already hold. `Prefs` gains the pane setting, and `Resources` also returns the option that wires the toggle into the root.
- `internal/ui/keys`: a new global `v` binding, reserved so no view can bind it.
- `internal/prefs`: `Settings` gains `HideDetail`, so the zero value means "shown". The file gains a `layout.detail` field under the same format version 1: older drydock versions ignore it, and a file without it reads as the default.
- `cmd/drydock`: passes the new option to `ui.New`.
- Golden snapshots: new 140- and 160-column snapshots. The existing 80- and 100-column goldens do not change.
- README: key table and screenshot description.

# Proposal

## Why

Only the containers view can be re-sorted, and only by name, CPU or MEM. The images, volumes, networks and projects views each have one fixed order, so the questions users bring to them ("which images take the most space?", "which volumes are unused?", "which projects are only partly up?") need scanning by eye. The sort that does exist is shown as a header pill, away from the column it sorts on.

## What Changes

- Every list view gets a sort order chosen from its sortable columns:
  - containers: NAME, CPU, MEM (unchanged)
  - images: REPOSITORY:TAG, SIZE, CREATED, IN USE
  - volumes: NAME, IN USE
  - networks: NAME, IN USE
  - projects: PROJECT, STATE
- `o` cycles through the view's sortable columns in every list view, as it does today in containers. The footer hint names the next order (`o sort size`).
- New key `O` reverses the current order. Choosing a column with `o` or a click starts it in that column's natural direction: names A→Z; sizes, counts, CPU and MEM largest first; CREATED newest first; project STATE running → partial → exited. Ties are always broken by name A→Z, whatever the direction. Rows with no value (`-`) always come last.
- The sorted column's title carries `▲` (ascending) or `▼` (descending), always, including the default order. **BREAKING (visual):** the `sort cpu` / `sort mem` header pill is removed, because the column marker replaces it.
- With the mouse on, clicking a sortable column's title sorts by it, and clicking the sorted column's title again reverses it. Clicks on other titles still do nothing.
- In the images view, dangling images stay grouped last only under the default REPOSITORY:TAG order. Under other orders they sort with every other image.
- Each view's sort column and direction are remembered across runs. Existing settings files keep working: the current `containers.sort` values `name`/`cpu`/`mem` mean the same thing. An older drydock reading a newer file ignores the new keys, as it already does for unknown keys, and still reads `containers.sort` with its old meaning. The file format version does not change.
- Rows re-sort live when the values they are sorted on change, and the selection stays on the same resource. Marks and filters are unaffected.
- Help lists `o` and `O` under `Toggles` in every list view. The action menu lists them as well.
- Out of scope: sorting containers by STATUS or creation time. Adding a column to the containers `o` cycle would break its saved and documented name → CPU → MEM behavior. It can be a follow-up change.

## Capabilities

### New Capabilities
- `list-sorting`: choosing, reversing, showing and clicking the sort order of every list view; the order rules (direction, ties, rows without a value, dangling images) that all views share; the sort keys in help.

### Modified Capabilities
- `container-management`: the container list's order, reversal of the CPU/MEM orders, what turning stats off does to a reversed order, and removal of the `sort cpu`/`sort mem` header indicator.
- `volume-management`: volume list order.
- `network-management`: network list order.
- `compose-projects`: projects list order.
- `saved-preferences`: the set of remembered settings (the sort column and direction of each list view), its defaults, and compatibility with earlier versions.
- `mouse-input`: a click on a sortable column title sorts instead of doing nothing.
- `tui-navigation`: the header pills no longer include `sort …`; help `Toggles` sections now include `o`/`O` before `v details`.
- `action-menu`: the menu entries include the sort keys (containers `reverse`; images with no row).
- `bulk-selection`: `O` is a key that ignores marks.

## Impact

- `internal/ui/views`: a shared sort model (column, direction, comparators) used by `containers.go`, `images.go`, `volumes.go`, `networks.go` and `projects.go`; `resources.go` `Prefs` grows per-view sort fields; `mouse.go` handles header clicks.
- `internal/ui/components/table.go`: column titles carry the sort marker, and the table reports which column a header click hit.
- `internal/ui/keys`: a new `Reverse` (`O`) binding and a `Sort` binding for each list view.
- `internal/prefs`: new optional keys `containers.reverse`, `images.sort`/`reverse`, `volumes.sort`/`reverse`, `networks.sort`/`reverse` and `projects.sort`/`reverse`. The format version stays 1.
- Golden screen tests change wherever a sorted column title is drawn (every list view) and wherever the `sort …` pill was drawn.
- README key tables.

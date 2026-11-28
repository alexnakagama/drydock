# Proposal

## Why

Every action in drydock works on the one selected row. Prune is the only way to act on many at once, and it is all-or-nothing within a scope: it removes every stopped container, dangling image or unused volume, so it can't express "stop these three containers" or "delete these four old images". Doing that today means selecting and acting on each row in turn, with one confirmation per delete. Marking several rows and acting on them together is the most common multi-step task drydock still lacks.

## What Changes

- **Marking rows**: in the containers (root and drill-down), images, volumes and networks views, `Space` marks or unmarks the selected row and moves the selection down one row. `Ctrl+A` marks every listed row, or unmarks them all when every listed row is already marked. Marks belong to one view instance: switching resources or closing a drill-down drops them, and they are never saved.
- **Mark glyph**: a marked row shows `✓` in the gutter cell next to the selection marker, so marks stay visible without color, on the selected row too.
- **Marks follow their resource**: marks are kept by resource ID across live updates, re-sorting, the stats toggle, the `a` toggle and filter changes. A mark is dropped when its resource disappears from the engine.
- **Hidden marks are never acted on**: a marked row that a `/` filter or the `a` toggle hides stays marked, but actions apply only to marked rows that are listed. When every marked row is hidden, the action is refused with a message saying so, instead of falling back to the selected row.
- **Bulk actions**: while any listed row is marked, the per-row action keys act on the listed marked rows instead of the selected row:
  - containers: `s` stops the marked running containers or, when none is running, starts the marked created and exited ones; `p` pauses the marked running containers or, when none is running, unpauses the marked paused ones; `r` restarts every marked container that is not paused; `d` deletes them, force-removing running, paused and restarting ones as a single delete does. Rows that can't take the action are skipped and counted in the result.
  - images, volumes and networks: `d` deletes the marked rows, with the same per-row rules and safety checks as a single delete (an image tag is untagged when other references remain; volumes are identity-checked against the snapshot before removal, networks are removed by ID).
  - Keys that open a view or work on one row (`l`, `i`, `x`, `Enter`), and keys with a scope of their own (`P`, `a`, `t`, `o`, image `p` pull, volume `c` create), ignore marks.
- **Confirmation**: a bulk delete asks once. The dialog counts the targets, lists at most 10 of them by name (with `… and N more` for the rest), and says which containers will be force-removed, which images will only be untagged, and which volumes or networks are in use. `s`, `p` and `r` run without confirmation, as they do for a single row and for Compose projects.
- **Outcome**: bulk actions run in parallel (deletes of images run in order) and carry on past failures. The status line reports counts, for example `stopped 3 containers, 1 skipped`, or names the failed rows and the first error.
- **Built-in networks** (`bridge`, `host`, `none`, ingress) can't be marked: `Space` reports an error and `Ctrl+A` skips them.
- **Position indicator**: while rows are marked, the position next to the tabs adds the count, as `3/12 · 4 marked`, or `3/5 of 12 · 4 marked, 1 hidden` when some are hidden.
- **Esc**: Esc still clears an applied filter first. With no filter applied, it then clears the view's marks, and only with neither does it go back.
- **Footer and help**: while rows are marked, bulk hints carry the number of rows they would act on (`s stop 3`, `d delete 4`) and are hidden when no marked row can take the action. The help overlay lists `Space` and `Ctrl+A` in each view that supports marking. The footer gets no marking hints, so a view with no marked row has the same footer as before.

Out of scope: marking Compose projects (their `s`/`r` already act on all their containers), marking a range with a single key, inverting the marks, bulk inspect or bulk logs, marks shared between views or saved between runs, and making `P` act only on marked rows.

## Capabilities

### New Capabilities

- `bulk-selection`: marking rows in the resource list views, how marks follow resources, hidden marks, which keys act on the marked rows, the bulk action rules for containers, images, volumes and networks, the bulk confirmation dialog, and how bulk outcomes are reported.

### Modified Capabilities

- `tui-navigation`: "Footer hides inapplicable actions" says that, while rows are marked, the hints of the bulk keys follow the marked rows. "Drill-down view stack" changes so that Esc clears marks after the filter and before popping, and a view revealed again keeps its marks. "List position indicator" gains the marked and hidden counts. "Selected row marker" is unchanged: the mark uses the gutter cell after the marker column, which stays blank on unselected rows.

## Impact

- `internal/ui/keys/keys.go`: a shared `Mark` (`space`) and `MarkAll` (`ctrl+a`) binding pair used by the four views, included in their help lists.
- `internal/ui/components/table.go`: marks stored by row key, the mark glyph in the gutter, dropping marks whose rows are gone in `SetRows`, and helpers that return the listed marked rows and the hidden count.
- `internal/ui/view.go` / `internal/ui/render.go`: an optional interface through which a view reports its marked and hidden counts, shown after the position.
- `internal/ui/views/containers.go`, `images.go`, `volumes.go`, `networks.go`: mark handling, `Back` clearing marks, bulk action dispatch, bulk confirmation bodies, relabelled footer hints; `parallel.go` / `removal.go` reused for the outcomes.
- `README.md`: a section on marking and the new keys in the key tables.
- Tests: table marking and gutter rendering, the Esc order, every bulk action including skipped and hidden rows, image tag grouping, built-in networks, footer labels; new golden snapshots with marked rows. Existing goldens should not change, since a view with no marks renders as before.
- No new dependencies, and no changes to the store or the engine layer: bulk actions are built from the same engine calls as single-row actions.

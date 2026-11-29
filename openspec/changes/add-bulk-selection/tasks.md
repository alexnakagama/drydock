# Tasks

## 1. Mark storage and rendering in the table

- [x] 1.1 Add `keys.Mark` (`space`, help `mark`) and `keys.MarkAll` (`ctrl+a`, help `mark all`) to `internal/ui/keys/keys.go`; in `keys_test.go`, assert that a bubbletea v2 space key press matches `Mark`, and that neither key collides with any `Containers`, `Images`, `Volumes`, `Networks`, `Table` or reserved switching key; verify `go test ./internal/ui/keys/` passes.
- [x] 1.2 Add the mark set to `components.Table` with `ToggleMark`, `MarkAllListed(can)`, `ClearMarks() bool`, `KeepMarks(func(key string) bool)`, `Marked()` (in `visible` order) and `MarkCounts() (marked, hidden int)` as in design.md; table-driven tests in `table_test.go` covering toggle-and-move-down, last row staying put, an empty table, mark all / unmark all / partly marked, `can` excluding rows, marks surviving `SetRows` and filter changes, `KeepMarks` pruning, and hidden counts under a filter; verify `go test ./internal/ui/components/` passes.
- [x] 1.3 Draw `✓` in gutter cell 1 of marked rows (selected and unselected) with a new `Styles.Mark` that follows the light/dark palette and is plain under `NO_COLOR`; add render tests for a marked unselected row, a marked selected row, a table narrower than the gutter, and `NO_COLOR`; verify every existing golden in `internal/ui/...` still passes without `-update`.

## 2. Shell: Esc, position and help

- [x] 2.1 Add the optional `ui.Marker` interface (`Marks() (marked, hidden int)`) to `internal/ui/view.go`, and extend `positionView`/`formatPosition` in `render.go` to append ` · N marked` and `, H hidden`; unit-test `formatPosition` for the spec scenarios "Marked rows", "Hidden marked rows" and no marks; verify `go test ./internal/ui/` passes.
- [x] 2.2 Make `helpView` append `keys.Mark` and `keys.MarkAll` to the view section when the top view implements `ui.Marker`, never dimmed and never in the footer; add model tests with a test view implementing `Marker` (help lists both, footer unchanged) and one not implementing it (neither listed); verify `go test ./internal/ui/` passes.

## 3. Marking in the four views

- [ ] 3.1 Containers view: handle `Mark`/`MarkAll` in `handleKey` after `table.Update`, implement `ui.Marker`, make `Back()` clear the filter then the marks, and call `table.KeepMarks` from `refresh()` with "the container still exists in the snapshot and in the view's scope"; tests for marking in the root and a drill-down, marks surviving a state change, re-sort under CPU order, the stats toggle and the `a` toggle, dropping on removal (including a recreated name getting a new ID), the Esc order (filter → marks → pop), a revealed view keeping its marks, and `Space` typed into a focused filter; verify `go test ./internal/ui/views/ -run Containers` passes.
- [ ] 3.2 Images, volumes and networks views: the same mark handling, `Marker`, `Back()` and snapshot-based `KeepMarks`; networks refuse `Space` on built-in rows with an error while still moving down, and pass `!isBuiltinNetwork` to `MarkAllListed`; tests for each view's marking and Esc, both "Built-in networks cannot be marked" scenarios, and the switching-resources scenario (marks gone after `1` then `3`); verify `go test ./internal/ui/views/` passes.
- [ ] 3.3 Confirm the projects, logs and inspect views ignore `Space` and `Ctrl+A` (spec "No marking in the projects view"), with a test for the projects view; verify the test passes.

## 4. Bulk dispatch and shared helpers

- [ ] 4.1 Add a `gone error` option to `parallelAction` (counted as "already gone" in the summary, like `removal`) and a `bulkBody` helper listing at most 10 lines then `… and N more`; extend `parallel_test.go` with gone counting and add tests for `bulkBody` at 9, 10 and 25 items; verify `go test ./internal/ui/views/ -run 'Parallel|Bulk'` passes.
- [ ] 4.2 Add a shared dispatch helper used by every marking view's `handleKey`: with listed marks, call the bulk method; with marks but none listed, return the "N marked rows are hidden; press esc to clear the filter or the marks" error; with no marks, fall through to the single-row code; tests for each branch, including "Every marked row hidden" never acting on the selected row and "Keys that ignore marks" (`l`, `i`, `x`, `Enter`, `P`) behaving the same with marks; verify the tests pass.

## 5. Container bulk actions

- [ ] 5.1 Implement the target functions for `s`, `p` and `r` from design.md (stop if any running else start; pause if any running else unpause; restart all but paused) as plain functions with table-driven tests for every scenario in "Bulk start and stop containers", "Bulk pause and unpause containers" and "Bulk restart containers", including the "nothing applies" errors; verify the tests pass.
- [ ] 5.2 Wire `s`, `p`, `r` to run their targets through `parallelAction` in one `ActionWith` with `projectActionTimeout`, reporting `stopped N containers[, M skipped]`; tests with the fake engine for success, skipped counts, a partial failure naming the failed containers and the first error, and marks kept afterwards (spec "Stop then delete"); verify the tests pass.
- [ ] 5.3 Implement bulk `d`: a `Delete N containers?` dialog via `bulkBody` with the force-removal warning naming the active containers (at most 3, via `listNames`) and "Their volumes are kept.", then parallel removal with per-container `Force` from the snapshot and NotFound counted as already gone; tests for the dialog text (1 container, 25 containers), cancel keeping marks, force flags per state, and already-gone counting; verify the tests pass.
- [ ] 5.4 Relabel the containers footer hints from the bulk target sets while marks are listed (`s stop N`, `p unpause N`, `r restart N`, `d delete N`, hidden when empty); tests for both "Bulk footer hints" scenarios and that the footer with no marks is unchanged; add golden snapshots `containers_marked_100x10.golden` (3 marked, one selected) and `containers_marked_filtered_100x10.golden` (with hidden marks in the position); verify `go test ./internal/ui/...` passes without `-update` after creating them.

## 6. Image, volume and network bulk delete

- [ ] 6.1 Images: group marked rows by image ID and plan each group (expected remaining references per step) as in design.md, describe each group in the dialog (untag only vs image removed, in-use warning), and plan references with `remainingRefs` rules, run groups in view order through `removal` inside one `ActionWith` with a new `imageBulkTimeout` (5 minutes), with per-step re-inspection; tests for "Untag and remove", "Every tag marked" (no spurious "references changed"), "Image moved meanwhile" (that group fails, others still removed), a dangling image removed by ID, and a parent pruned by an earlier group counting as already gone; verify the tests pass.
- [ ] 6.2 Volumes: bulk `d` dialog naming mounted volumes, then `removal` over `removeVolume` with `volumePruneTimeout`; tests for "Volume in use" and an identity-check mismatch reported as failed; verify the tests pass.
- [ ] 6.3 Networks: bulk `d` dialog naming networks with attached containers, then `removal` over `removeNetwork` with `networkPruneTimeout`; tests for "Network with running container" and a network already gone; verify the tests pass.
- [ ] 6.4 Relabel `d` to `d delete N` in the images, volumes and networks footers while marks are listed; extend `keyhelp_test.go` so the help of each marking view lists `space` and `ctrl+a`, and the projects help does not; verify `go test ./internal/ui/views/` passes.

## 7. Documentation

- [ ] 7.1 Update `README.md`: a "Marking rows" paragraph (Space/Ctrl+A, the `✓` glyph, marks per view, hidden marks never acted on, Esc order, position `· N marked`, which keys act on marks and the container `s`/`p`/`r` rules, one confirmation for deletes, built-in networks not markable, the `ctrl+a` multiplexer note), and `space mark`, `ctrl+a mark all` in the global/navigation key table; verify every key described matches `keys.go`.

## 8. Integration checks

- [ ] 8.1 Add an integration test (behind the `integration` tag) that creates three labeled containers, marks two, stops them with `s`, deletes them with `d`, and checks the third is untouched; verify `go test -tags integration ./internal/ui/views/ -run Bulk` passes against a real engine.
- [ ] 8.2 Run `gofmt -l .`, `go vet ./...`, `golangci-lint run ./...` (and with `--build-tags integration`) and `go test -race ./...`, and verify everything passes.
- [ ] 8.3 Run drydock against a real engine: mark containers across a filter and confirm hidden ones are skipped and counted; stop/start/restart/delete marked containers; delete two tags of one image together; try to mark `bridge`; check the position, footer labels, help, the Esc order, and a narrow (80x24) terminal; verify each matches the spec.
- [ ] 8.4 Run `openspec validate add-bulk-selection --strict` and verify it passes.

## Workflow follow-up

- Archive the change with `/opsx:archive` after review, which creates `openspec/specs/bulk-selection/spec.md` and syncs the `tui-navigation` delta.

# Design

## Context

See proposal.md for the motivation and `specs/bulk-selection/spec.md` for the behavior.

Each list view owns a `components.Table`. The table keeps all rows (`all`), the rows that pass the filter (`visible`), and a cursor. Its gutter is 2 cells wide: cell 0 holds `▌` on the selected row and cell 1 is always blank, then the first column starts. The containers layouts use exactly 98 cells plus that gutter, so the 100-column fit leaves no room to widen it.

Row keys are the container ID, the image row's key (`imageRow.key()`, the image ID and the reference joined by a NUL byte, since several rows share one image ID), the volume name and the network ID. `Table.SetRows` already keeps the selection on its key across refreshes. The `a` toggle and the drill-down predicates filter the list in the view before `SetRows`, while `/` filters inside the table. So a row hidden by `a` is not in the table at all, but a row hidden by `/` is in `all` and not in `visible`.

A view's action keys are matched in `handleKey` after `table.Update` has had first pick, and single-row actions go through `v.st.Action`/`ActionWith`. `parallelAction` (used by project actions) runs calls concurrently and reports `N verb, M failed (a, b): first error` in name order. `removal` runs removals in order and adds an "already gone" count. `KeyHelp()` feeds both the footer and the help overlay, which dims disabled bindings and leaves them out of the footer. Esc reaches `View.Back()`, and the root pops the view when `Back` returns false.

## Goals / Non-Goals

**Goals:**
- Mark state lives in one place (the table), keyed like the selection, so every view gets the same marking, gutter and pruning rules for free.
- Bulk actions reuse the single-row engine calls and safety checks (image reference re-inspection, the volume identity check) rather than introducing weaker bulk-only paths.
- A view with no marks behaves and renders exactly as today: no golden changes, no footer changes.

**Non-Goals:**
- A generic "bulk action" framework shared by all views. Each view builds its own target list and dialog; only the mark storage and outcome reporting are shared.
- Bulk actions in the projects view.

## Decisions

### Marks are stored in `components.Table`, keyed by row key

The table gains `marked map[string]struct{}` plus methods: `ToggleMark(can func(Row) bool) (refused bool)` (toggles the selected row's key and moves down one row; when `can` is not nil and refuses the row, the mark is left alone, the cursor still moves, and it returns true so the view can report the refusal), `MarkAllListed(can func(Row) bool)`, `ClearMarks()`, `Marked() []Row` (marked rows in `visible` order, so in the view's order) and `MarkCounts() (marked, hidden int)`.

`SetRows` does not drop marks whose key is missing from the new rows. A row hidden by the `a` toggle is never passed to `SetRows`, so pruning there would drop its mark, which contradicts "marks survive the `a` toggle". Instead, views prune explicitly against the snapshot through `table.KeepMarks(func(key string) bool)`, called from `refresh()` with "does this resource still exist in the snapshot (within the view's scope)". The hidden count is then `len(marked) - len(marked ∩ visible)`, which covers both the `/` filter and the `a` toggle.

Alternatives: storing marks in each view (four copies of the same code, and the table needs them to draw the gutter anyway), or keying marks by row index (breaks on every refresh and re-sort).

Keys are IDs, so a container recreated under the same name gets a new ID and is not marked (spec "Resource removed"). Volume rows are keyed by name, and names can be reused. A volume removed and recreated between two snapshots would keep its mark. That's harmless because the delete path re-checks identity (driver, creation time, labels) against the snapshot before removing, the same as a single delete. Image row keys contain the image ID, so a tag that moves to another image is a new row and is not marked; the removal step still re-inspects the reference against the image ID. Network IDs are never reused.

### The mark glyph uses gutter cell 1

`gutter()` writes `✓` (styled with a new `Styles.Mark`, plain under `NO_COLOR`) into cell 1 for marked rows, on the selected row too, inside the selection highlight. This keeps both layouts at 100 columns and leaves cell 0 to the selection marker, so "Selected row marker" is unchanged. On a table narrower than the gutter, the selection marker wins.

`✓` (U+2713) has East Asian Width "neutral" and renders 1 cell wide in common terminal fonts. `ansi.StringWidth` agrees, so alignment is computed correctly either way.

### Keys and dispatch

`keys.Mark` (`space`, help `mark`) and `keys.MarkAll` (`ctrl+a`, help `mark all`) are new shared bindings. In bubbletea v2 the space key's string is `"space"`; a unit test pins it. The table does not match them: `Table.Update` stays navigation-only. Each marking view matches them in `handleKey` after `table.Update`, which already consumes every key while the filter is focused, so typing a space in the filter keeps working (spec "Marks keys ignored while typing"). Overlays and the command bar take keys before the view, as today.

The bulk keys are matched in the same place. When `len(table.Marked()) > 0` the view calls its bulk method. When there are marks but none are listed, it returns the "hidden" error. Otherwise it falls through to the existing single-row code. The other keys never look at marks.

The networks view passes `can = !isBuiltinNetwork` to `MarkAllListed` and passes the same `can` to `ToggleMark`, showing `ui.Error` when it returns `refused` (the table has already moved the cursor), so a run of `Space` presses is not blocked by `bridge`.

### Esc: filter, then marks, then pop

Each marking view's `Back()` becomes `table.Back() || table.ClearMarks()`. `ClearMarks` returns whether there was anything to clear. `table.Back()` already clears the filter first, so the order in the spec falls out with no root-model change.

### Position and help through an optional `ui.Marker` interface

`ui.Marker { Marks() (marked, hidden int) }` is detected by type assertion, like `Positioner`. `positionView` appends ` · N marked` (and `, H hidden`) when `marked > 0`. `helpView` appends `keys.Mark` and `keys.MarkAll` to the view section for views implementing `Marker`, so they're listed in help but never reach the footer, which reads only `KeyHelp()`. The projects view does not implement `Marker`.

Alternative: adding the marking bindings to `KeyHelp()` with a "help only" flag. That would need a new concept in the footer code and changes every view's `KeyHelp` tests.

### Footer labels

With listed marks, `KeyHelp()` builds the bulk bindings from the bulk target sets instead of the selected row: `s stop N` / `s start N`, `p pause N` / `p unpause N`, `r restart N`, `d delete N`, each disabled when its target set is empty. The target-set functions are the same ones the bulk methods use, so the hint and the action can't disagree.

### Container bulk actions: one target function per key, parallel execution

`bulkStartStop(marked)` returns `(verb, targets, skipped)`: stop the running ones if any, otherwise start the created and exited ones. `bulkPause` mirrors it for running or paused containers. `bulkRestart` returns all but the paused ones. They run through `parallelAction` (at most 8 at once) inside one `ActionWith` with `projectActionTimeout`, as project actions do, since a stop waits up to each container's own stop timeout. The success detail is `stopped 3 containers` plus `, 1 skipped` when there are skipped rows. On failure, `parallelAction`'s summary is used as is.

Delete also runs in parallel (under the same `projectActionTimeout`), because force-removing running containers is slow one by one, with per-container `Force: isActive(state)` decided from the snapshot when the dialog opened, as a single delete does. A NotFound error counts as "already gone" rather than failed. For that, `parallelAction` gains an optional `gone error` field mirroring `removal`, so the summary reads `3 removed, 1 already gone`.

### Image bulk delete: plan per image, run in order

Deleting several references of one image one by one breaks the single-delete safety check. After `nginx:1.27` is untagged, `nginx:latest` is now the last reference, so "untag only" flips to "remove" and the check reports "references changed". The bulk path therefore groups marked rows by image ID and plans each group up front:

- the expected remaining references after each step are what `remainingRefs` gives for the group's image after the references removed so far, so the engine's rule that removing the last tag of a repository also removes that repository's digests is respected (a plain "snapshot minus marked" would not match the references the engine reports);
- each step re-inspects its reference (when it is not the ID) and checks that it still points to the group's image ID and that its current references equal the expected remaining set plus itself; otherwise that step fails with the single-delete message and the rest of the group is skipped (reported as not attempted);
- the dialog describes the group outcome: "only untagged" when references remain after the last marked one, "image removed" otherwise.

Groups run one after another, in the view's order, using `removal` (sequential) inside one `ActionWith` with a new `imageBulkTimeout` of 5 minutes (the default action timeout is sized for one removal), because removing an image can also remove untagged parents (`PruneChildren: true`) that another group refers to. Removal of one group's parent then shows as "already gone" for the other, not as a failure.

### Volume and network bulk delete: sequential `removal` with the existing checks

Both reuse `removeVolume` (identity check, then remove without force) and `removeNetwork` (ID validation, then remove without force; network IDs are never reused, so it has no identity check) inside a `removal` run under `ActionWith` with `volumePruneTimeout` and `networkPruneTimeout` respectively (5 minutes each), the bounds the prunes of those views already use for removing a list one by one. Sequential is fine at the counts involved and keeps the engine from racing on shared state. Their "already gone" sentinels map to the `gone` count.

### Bulk dialog body

A shared helper `bulkBody(lines []string, max int)` lists at most 10 target lines then `… and N more`. Warnings use `listNames` (at most 3 names) so they always fit. The existing wrapping rules ("Confirmation text is never cut off") apply to every line. The dialog has no height limit today and content beyond the terminal height is cut by `padLines`. Capping the list at 10 keeps the dialog within 24 lines with the title and warnings.

## Risks / Trade-offs

- [`ctrl+a` is taken by some terminal multiplexers (screen's prefix)] → Space marking still works key by key. The README documents it. A second binding can be added later without changing the spec's behavior.
- [A bulk `s` with mixed states does something the user didn't expect, such as stopping when they wanted to start the exited ones] → It follows the same "stop if any running" rule as projects, and the footer label (`s stop 2`) says what it will do before the key is pressed.
- [Marks hidden by the `a` toggle are invisible but count in the header] → The position shows `, N hidden`, and Esc after clearing the filter removes all marks.
- [Image group planning drifts from the engine when another client changes tags mid-run] → Each step re-inspects and stops that group on any mismatch, so a concurrent change can only cause a reported failure, never a removal the dialog did not describe.
- [Parallel force-delete of many containers loads the engine] → Bounded at `maxParallelActions` (8), as project actions are.

## Migration Plan

No data or config migration. With no marks, every view behaves and renders as before, so existing goldens should pass unchanged. A failing golden is a regression to fix, not a snapshot to update. Rollback is reverting the change.

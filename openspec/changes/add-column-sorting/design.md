# Design

## Context

The only sort that can be changed today lives in `internal/ui/views`:

- `sortOrder` (`sortName`/`sortCPU`/`sortMem`) and its `next`/`label`/`setting` helpers are in `resources.go`. `Prefs.Sort` holds it, with the invariant "a non-name sort implies Stats".
- `containersView.setRows` sorts with `containerOrder(...)`. `effectiveSort` falls back to name while stats are off. `sortApplied` drives the `sort cpu`/`sort mem` header pill and the `o` hint.
- The images, volumes and networks views each sort in a hard-coded `slices.SortFunc` in `refresh()`. Projects come pre-sorted from `store.Projects()`.
- `components.Table` measures each column's natural width from `Clean(c.Title)` and the cells. `RowAtLine(0)` is the header, which every caller currently ignores.
- Mouse presses inside the content area reach a top view only through `ui.LineClicker.ClickLine(y)`, which carries no x coordinate.
- `internal/prefs` writes a fixed `fileFormat` struct (version 1). `decode` reads each field on its own, ignores unknown keys, and gives an unknown value its default.

See proposal.md for motivation and specs/ for the required behavior.

## Goals / Non-Goals

**Goals:**
- One sort model that all five list views share, so direction, ties and placeholders behave the same everywhere.
- Containers keep their observable behavior, apart from reversal, the marker and the removed pill.
- No settings format version bump, and no regression for files written by earlier versions.

**Non-Goals:**
- Sorting by more than one column at once, or sorting the logs and inspect views.
- Sorting containers by STATUS or creation time (left for a follow-up; see proposal).
- Horizontal scrolling or hiding columns.

## Decisions

### 1. A shared `sortState` value per view kind

```go
type sortState struct {
    col     int  // index into the view's sortable-column table
    reverse bool // true = opposite of the column's natural direction
}
```

Each view kind declares a static table of `sortColumn` entries:

```go
type sortColumn[R any] struct {
    title   string            // column title the marker attaches to, e.g. "SIZE"
    label   string            // footer/help label, e.g. "size"
    setting string            // value in the settings file, e.g. "size"
    desc    bool              // natural direction is descending
    less    func(a, b R) int  // ascending comparison of the column's values
    has     func(R) bool      // false → row shows "-" → always last (nil = always has)
}
```

A single generic `sortRows[R](rows []R, cols []sortColumn[R], st sortState, tie func(a, b R) int)` builds the comparator. Each column's `key` returns a column-specific comparator rather than a value union (`func(a, b R) int`, ascending, plus `has func(R) bool` for the no-value rule), because Go has no single comparable union of int64, float64 and string. Rows without a value go last. The primary key is compared ascending or descending depending on `desc != reverse`. `tie` (name, then ID) is never reversed, except when the sorted column *is* the name column, where reversal applies to the name itself and the ID breaks the remaining ties. Comparators use `cmp.Compare`, which keeps NaN ordering total as `byStat` does now.

*Alternative:* a `sort.Interface` per view. Rejected: it would duplicate the placeholder and tie rules five times, and those rules are exactly what the spec makes common.

The containers view keeps `shownStats`/`shownCPU`, so the CPU key is the value the cell shows. `containerOrder`/`byStat` become two `sortColumn` entries. `effectiveSort` stays and now returns a `sortState`, so a CPU or MEM order still falls back to name A→Z whenever stats are off.

### 2. Where the order is applied

- images, volumes and networks: replace the hard-coded `SortFunc` in `refresh()` with `sortRows`. Images keep the dangling grouping as an outer comparator applied only when `st.col == 0`.
- projects: sort `v.snap.Projects()` in the view instead of relying on the store's name order. The store keeps returning names in order, which the tie rule relies on anyway.
- Re-sorting on data change is already free: every view rebuilds and re-sorts its rows on each snapshot or stats message and then reselects by row key (`Table.SetRows` + `Select`). Marks are keyed by resource. No new mechanism is needed.
- A sort change (`o`, `O`, header click) calls a per-view `applySort()`. It calls `Table.SetColumns(titleWith(cols, st))`, which drops the rows as its contract says, and then `refresh()`, which calls `SetRows` and reselects. The same `applySort()` runs at construction, so the default order shows its marker from the first frame. The images, volumes and networks views do not call `SetColumns` today, so this adds the call there; the containers view already rebuilds its columns on the stats toggle and folds the marker into that path.

### 3. Shared state lives in `Prefs`

`Prefs.Sort sortOrder` becomes `Prefs.ContainersSort sortState`, plus `ImagesSort`, `VolumesSort`, `NetworksSort` and `ProjectsSort`. `Prefs` is already shared by every view of a session, and every containers view (root and drill-downs) reads the same field, which gives "Order kept per view" and "Sort order shared and saved". The stats invariant becomes: `ContainersSort.col ∈ {cpu, mem}` ⇒ `Stats`. `toggleStats` off resets `ContainersSort` to `{name, false}` only when the column is CPU or MEM.

### 4. Keys

- `keys.Containers.Sort` (`o`) already exists. Add `Sort` to the images, volumes, networks and projects key maps, and add a `Reverse` binding (`O`, help `reverse`) to all five. `O` is unused in every view (only `P` is taken).
- Each view's `ShortHelp`/key list appends `o` then `O`. `O` is the last hint so the footer drops it first. The containers order then reads `…, stats, sort, reverse`, and dropping from the end gives `O`, then `o`, then `t`, as the modified "Narrow footer" scenario requires.
- Both keys go in the `Toggles` help group. `keys.KindOf` classifies by key, so `o` is already a toggle, but `Reverse` (`O`) must be added to `toggleBindings()` in `keys.go`, or help would file it under the view's actions.

### 5. Marker in the title

Rather than having the table know about sorting, each view rebuilds its `[]components.Column` with the sorted column's title set to `title + " ▲"` or `title + " ▼"` whenever the sort changes (views already call `SetColumns` on the stats toggle). For flex columns, natural width already includes `Clean(c.Title)`, so the column widens to fit the marker. Fixed-width columns do not grow, so every *sortable fixed* column's `Width` must leave room for `title + 2`. That means `IN USE` goes from 6 to 8 cells in images, volumes and networks. The others already fit: `SIZE` 9 ≥ 6, `CREATED` 16 ≥ 9, `CPU` 7 ≥ 5, `STATE` 9 ≥ 7. The width is reserved whether or not the column is sorted, so columns never jump when the order changes. Together these satisfy "Column width includes the marker". For right-aligned number columns the marker belongs to the title, so `IN USE ▼` stays right-aligned as a whole.

*Alternative:* a `SortedCol`/`Desc` field on `Table`. Rejected: it adds a concept the table otherwise never needs, and the column-rebuild path already exists.

Risk to "Containers view fits 100 columns": NAME's minimum width is 16–18 and MEM is a flex column of at least 15, so `NAME ▲` and `MEM ▼` fit without widening anything. CPU is fixed at 7 ≥ `CPU ▼` (5). The containers layouts therefore keep their widths, and the 100-column tests are re-run to confirm it.

### 6. Header clicks

Add an optional interface in `internal/ui/view.go`:

```go
type HeaderClicker interface {
    // ClickHeader handles a left press on line 0 of the view's area at
    // column x (0-based within that area). It returns the command a key
    // press would (the settings save), or nil when nothing changed.
    ClickHeader(x int) tea.Cmd
}
```

The root's `click` already passes `ev.Y - s.content.y` to `ClickLine`. Before that, when that line is the table's title line, it calls `ClickHeader(ev.X - s.content.x)` if the top view implements it. The view decides whether its line is the title (`Table.RowAtLine` already documents line 0 as the header). When the detail pane is shown, the table area starts at `content.x`, so x needs no other offset. A test with the pane shown covers this. `mouseBlocked` still applies, so a press while filtering or with an overlay open does nothing.

`components.Table` gains `TitleAt(x int) (int, bool)`, which returns the column whose *drawn title text* covers x. It uses the same `widths()`, leading marker column and alignment that `renderLine` uses, so the right-alignment padding before `SIZE ▼` and the blank cells after `CREATED ▼` inside a wider column return false, as do the gaps between columns and the marker column. A title cut short by `Fit` covers only the cells it is drawn on. The view maps the column index to a `sortColumn` (non-sortable → nil), then applies "same column → reverse, else natural direction".

### 7. Settings file

The format version stays at 1. New optional fields, all written on every save as today:

```json
"containers": { "stats": true, "sort": "mem", "reverse": false, "all": false },
"images":     { "all": false, "sort": "size", "reverse": false },
"volumes":    { "sort": "inuse", "reverse": true },
"networks":   { "sort": "name", "reverse": false },
"projects":   { "sort": "state", "reverse": false }
```

`prefs.Settings` gains `SortReverse bool` for containers and a `ViewSort{Sort string; Reverse bool}` for each other view. The zero `ViewSort` (`Sort == ""`) means name A→Z, so `Defaults()` and the existing `Settings{...}` literals in tests stay valid. When a view's `sort` is missing or unknown, `decode` also clears its `reverse`, so a bad value always gives name A→Z. The setting values are `name`/`cpu`/`mem` (unchanged), `name`/`size`/`created`/`inuse` and `name`/`state`. `decode` validates each against the view's set, so unknown values fall back to name A→Z, as the "Unrecognized values" requirement says. An earlier drydock ignores the new groups and keys (unknown keys are skipped) and still reads `containers.sort` with its old meaning. That is the "Sort settings readable by earlier versions" requirement, and the reason not to bump the version: a bump would make an earlier drydock treat the whole file as newer and stop saving.

`prefs` stays UI-agnostic: it validates strings only. Mapping a string to a column index happens in `views/resources.go` (`prefsFrom`/`toSettings`), as `sortFromSetting` does today.

### 8. Header pill removal

`containersView` stops appending `sort <label>` to its indicators. `sortApplied` stays as the source for the `o` hint and the title marker.

## Risks / Trade-offs

- [Golden tests churn: every list screen changes its sorted title] → Update the goldens in the same task as each view, review the diffs by eye, and confirm that only title lines and pill lines changed.
- [An earlier drydock saving after a newer one drops the new keys (it rewrites the whole file)] → Accepted. This already happens with "Several instances" (last save wins), and the result is still a valid file that loads with name A→Z defaults.
- [`ColumnAt` drifting from `renderLine` geometry] → Both use `widths()`. A table test renders a header and checks that `ColumnAt` returns the column for every x inside each title and false in gaps.
- [Re-sorting on every stats tick for IN USE/SIZE views is wasted work] → Lists hold at most a few hundred rows, and these views re-sort only on snapshot changes, not on stats ticks.
- [Users relying on the `sort cpu` pill] → Pre-1.0 (README says bindings and behavior may change). Mention it in the README changes section.

## Migration Plan

No data migration. Existing `state.json` files load unchanged, and the first save after upgrading adds the new keys. Rolling back to an earlier drydock is safe for the same reason.

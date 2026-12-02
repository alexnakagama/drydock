# Design

## Context

See proposal.md for the motivation. The specs are `specs/tui-navigation/spec.md` and `specs/container-management/spec.md`.

All row coloring is in `internal/ui/components/table.go`:

- `renderLine` builds a row's plain line and returns each cell's byte range (`cellRange`). A right-aligned cell's range includes its leading padding.
- `rowSpans` covers an unselected row's line with spans. It uses a cell's `CellTones` kind where one is set, and the row's `Tone` kind everywhere else. Adjacent spans of the same kind are merged.
- `View` draws the selected row with `Styles.TableSelected` over the untoned line, and every other row with `RenderSpans(line, rowSpans(...))`.
- `meterCells` builds a MEM cell's text before `renderLine` runs: the cleaned text padded to `textMax[c]`, `meterGap` spaces, then `Bar(...)`. So the bar sits inside the cell's range.
- `emptyLines` draws `emptyText` with `Styles.Empty` (muted, italic) and centers it with `lipgloss.Place`.

`KindStateDim` renders with `Styles.RowDim`, which is the palette's muted foreground. That is exactly the muted color the specs ask for.

Golden files (`internal/ui/testdata`, `internal/ui/views/testdata`) hold plain text, so styling alone never changes them.

## Goals / Non-Goals

**Goals:**
- Two declarative column options, so views say which columns are quiet and the table does all the coloring.
- Muting only ever adds spans to unselected rows. Selected-row rendering and the plain line are untouched.

**Non-Goals:**
- A general "rich cell" API (cells carrying their own spans). Nothing needs it yet.
- Muting the IN USE or RUNNING count columns, or the STATUS text (`Up 3 hours`).

## Decisions

### 1. Two column options: `Muted` and `MuteUnits`

Add two fields to `components.Column`:

- `Muted bool`: the whole cell range, including alignment padding and a truncation ellipsis, is a `KindStateDim` span on unselected rows.
- `MuteUnits bool`: inside the cell's text, runs of bytes other than ASCII `0`-`9` and `.` are `KindStateDim`. Digit runs, and everything outside the text (padding, the meter gap and bar), keep the cell's normal kind.

These are column-level flags because "which columns are secondary" is a fixed property of each view's layout, like `Align` and `Meter`. Alternative considered: views set `CellTones = ToneDim` per row. That works for `Muted`, but every view would have to rebuild the slice on each refresh. It also cannot express a span inside a cell, and it would make the usage-color precedence below harder to read.

Column assignments, in each view's column slices:

| View | `Muted` | `MuteUnits` |
|---|---|---|
| containers (all four layouts) | PORTS | CPU, MEM |
| images | ID, CREATED | SIZE |
| volumes | DRIVER, MOUNTPOINT | |
| networks | DRIVER, SCOPE, SUBNET | |
| projects | WORKING DIR | |

### 2. Precedence in `rowSpans`

For each cell of an unselected row, the first matching rule wins:

1. The cell has a known `CellTones` entry (a usage color): the whole cell is in that kind, as now. High usage stays loud, units included.
2. The column is `Muted`: the whole cell is `KindStateDim`.
3. The column is `MuteUnits` and the cell's text holds at least one digit: digit and `.` runs are in the row's kind, and the other runs of the text are `KindStateDim`.
4. Otherwise the row's kind, as now.

On a `ToneDim` row, rules 2 and 3 produce the same kind as the row, and the merge step folds them into one span. So a dimmed row renders exactly as before. `TestRenderSpansMatchesStyleRender` keeps holding for rows with no muted columns.

### 3. Where a `MuteUnits` cell's text lies

`renderLine` records a third offset per cell: `cellRange{start, end, text}`. Here `text` is the byte offset where the cell's drawn content begins, after a right-aligned cell's padding.

`rowSpans` scans `[text, end)` for a cell without a bar. For a cell with a bar this frame (`bars[c] > 0` and `r.HasMeter`), it scans only `[text, text + len(Clean(r.Cells[c])))`, the bytes of the row's own value. `meterCells` builds `Fit(Clean(v), textMax) + gap + Bar`, so the padding, the gap and the bar all come after those bytes and keep the cell's normal kind. A bar is only drawn when the column is wider than every listed value, so a cell with a bar is never truncated.

The value-length bound is not used for cells without a bar, because `Fit` can make a truncated cell longer in bytes than its value. Cutting an ASCII value one cell over the width yields `w-1` bytes plus the 3-byte `…`. Scanning to `end` keeps the whole ellipsis in one muted run, so span boundaries never fall inside a rune. Trailing padding spaces in the scan are muted too, which is invisible because muting sets only a foreground.

`rowSpans` needs the columns' flags and the bar widths, so it becomes a `Table` method (`t.rowSpans(r, lineLen, ranges, bars)`), called from `View` at its one call site. It loops over every range, not only over `CellTones` as it does now, because a row without cell tones can still have muted cells. A truncated cell's ellipsis is a non-digit and is muted. A cut line can make a range run past the line's end; the scan clamps it, as `add` does now.

The scan works on bytes. Digits and `.` are ASCII, and every other byte of a multi-byte rune is outside that set, so a multi-byte rune is always muted whole, never split.

### 4. Empty-list hint with a keycap

Add `Table.SetEmptyHint(before, key, after string)`. `SetEmptyText(s)` stays and is equivalent to `SetEmptyHint(s, "", "")`. `emptyLines` renders `Styles.Empty.Render(before) + Styles.FooterKey.Render(key) + Styles.Empty.Render(after)` when `key != ""`, and centers the result with `lipgloss.Place`, which measures ANSI-aware widths.

If the plain width (`before + " " + key + " " + after`) is wider than the table, `emptyLines` falls back to today's path: it truncates the plain text `before + key + after` with no keycap. A keycap cut in half would look broken, and this only happens below about 60 columns.

The no-match message takes the existing path and has no key.

The containers view (`containers.go:965`) calls `SetEmptyHint(fmt.Sprintf("No running containers (%d stopped; press ", hidden), "a", " to show all).")`, and the images view (`images.go:316`) does the same. The key text comes from `keys` bindings (`Help().Key` of the `a` toggle), not a literal, so a rebinding later stays in sync.

Alternative considered: parsing `press X` out of the text. Rejected because it is fragile and hides the key's source.

### 5. No new styles

Muted cells reuse `KindStateDim` / `Styles.RowDim`, and the keycap reuses `Styles.FooterKey`. Both already exist for the dark and light palettes, so `Restyle` on a palette change needs no new work.

## Risks / Trade-offs

- [Running rows lose some green] On a running container, only NAME, IMAGE and STATUS stay in the success color. → The state glyph and the STATUS text still carry the state, and the spec's "State-colored rows" scenario is updated to say so.
- [Muted on muted for dimmed rows] Secondary cells on dimmed rows cannot get quieter than muted. → Accepted: a dimmed row reads as inactive as a whole, which is the point.
- [Empty-message text changes] The keycap's padding adds two cells to the stripped text (`press  a  to show`). → Only the two `a`-hint messages change. Their tests in `containers_test.go` and `images_test.go` are updated, and no golden file contains them.
- [Span count per row grows] A MEM cell like `512.3MiB / 2GiB` adds about four spans. → It is bounded by the visible rows times a handful of spans, which is negligible next to the stats refresh.

## Migration Plan

None. This is a styling-only change with no saved state. To roll back, revert the commit.

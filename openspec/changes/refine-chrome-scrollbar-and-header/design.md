# Design

## Context

All three pieces live in the root's chrome, in `internal/ui/render.go`:

- `render` draws the frame. Its sides are one pre-rendered `│` (`side`), appended to every content line: `side + line + ResetStyle + side`. Every content line is exactly `cw` cells (`padLines`).
- `headerView` builds the left side as `Breadcrumb(earlier segments + " > ") + Crumb(last)` plus `" " + Indicator("[" + ind + "]")` per indicator, and fits it with `fitBar`, which cuts the whole left side with `…` at its end. The right side (context, connection) shrinks first while the gap is under 10 cells.
- `frameTop` joins only `m.top().Crumbs()` and hands it to `components.EdgeLine`, which shortens the title at its end.
- `positionText` asks the top view for `Positioner.Position()` (lists) or `Scroller.ScrollPosition()` (logs, inspect).

`components.Table` already has everything a scrollbar needs, unexported: `offset`, `bodyHeight()` (area minus the header line and the filter input) and `len(t.visible)`.

## Goals / Non-Goals

**Goals:**
- One place computes the thumb (pure function, table-tested), one place draws it (`render`).
- Views report numbers, never glyphs: no view knows the frame exists.

**Non-Goals:**
- Aligning the thumb with the table's body rows. The track covers the whole content area (see Decision 2).
- Changing `components.EdgeLine`'s general shortening rule; the front-shortening is done before calling it.

## Decisions

### 1. A `Windower` interface for lists; `Scroller` reused for pagers

```go
// Windower is implemented by list views that can report which of their
// listed rows are shown. first is 1-based; shown is 0 while nothing is listed.
type Windower interface {
    Window() (first, shown, listed int)
}
```

`components.Table.Window()` returns `offset+1`, `min(bodyHeight(), len(visible)-offset)` and `len(visible)`. The five list views pass it through, as they already do for `Position`. For logs and inspect, `ScrollPosition()` already gives `first, last, total, ok`, and `shown = last - first + 1`. The root builds one `scrollWindow{first, shown, total}` from whichever the top view implements, `Windower` before `Scroller`, and draws no thumb when the view implements neither, `ok` is false, `total == 0` or `shown >= total`.

*Alternative:* extend `Positioner` with the window. Rejected: it would change five signatures and every `Position` test for data only the frame uses, and `Positioner` is about the selection, not the viewport.

### 2. The track covers the whole content area

The thumb is placed over all `ch` content lines, not just the table's body rows. With one column-header line in ~20, the thumb is off by under a line, and the root does not need to know the table's layout (header line, filter input at the bottom, an empty-list message). Logs and inspect have no column header, so for them the track is exact, except while the logs search input is open: it takes the content area's last line (`logs.go` `layout`), so the thumb's bottom end lands on the input line. The end pinning still holds.

*Alternative:* a track over the body rows only. Rejected: it needs the views to report a vertical offset as well, and is wrong whenever the filter input is open.

### 3. Thumb geometry is one pure function

```go
// thumb returns the thumb's first line and length on a track of h lines.
func thumb(h, first, shown, total int) (top, size int)
```

- `size = max(1, h*shown/total)`, capped at `h`.
- `maxOff = total - shown`, `off = first - 1`, `room = h - size`.
- `off == 0` gives `top = 0`; `off == maxOff` gives `top = room`; otherwise `top = clamp(round(off*room/maxOff), 1, room-1)` when `room >= 2`, and plain `round(off*room/maxOff)` otherwise.

Pinning the ends makes "at the top end iff the first line is shown" exact. The clamp to `[1, room-1]` keeps a view one line off either end from looking finished. The mapping rises with `off`, so the thumb never moves up while the view scrolls down. Integer arithmetic only: `(2*off*room + maxOff) / (2*maxOff)` for the rounding.

### 4. Sides drawn per line

`render` keeps the left `side` as it is and picks the right side per content line `i`: the thumb (`Styles.ScrollThumb.Render("┃")`, accent foreground) when `top <= i < top+size`, otherwise `side`. Overlays are placed after the body is built, so a dialog still covers the frame as today.

### 5. Breadcrumb split and frame title

A `Model.crumbs()` helper returns every stack view's `Crumbs()`, cleaned and cut to 40 cells each as `headerView` does today. `headerView` uses `["drydock"] + crumbs()` while `!showFrame()`, and only the brand otherwise. `frameTop` uses `crumbs()`.

Front-shortening goes in a small pure function, `fitTitle(segs []string, room int) string`. It returns the full join when it fits; otherwise it tries `"… > " + join(segs[k:])` for `k = 1 .. len-1` and returns the first that fits. Failing that, it returns `"… > " + last`, or just `last` when there is one segment, for `EdgeLine` to cut at its end as today. `room` is the title room `EdgeLine` computes (`avail` in `edge.go`, after the right text has been shortened or left out). It is factored out of `EdgeLine` as `components.EdgeTitleRoom(width, rightText, rightRendered)` so the two cannot drift.

*Alternative:* a `…` in the middle of the path (`containers > … > logs`). Rejected: the root segment is already shown by the highlighted tab, so dropping it first loses nothing.

### 6. Pills and header fitting

New style `HeaderPill`: `Foreground(p.warn).Background(p.keycap).Padding(0, 1)`. That is the indicator's current color on the footer keycap's background, which differs from the bar in both palettes (235/238 dark, 255/252 light). Pills are separated by one bar-colored space, as indicators are now.

`headerView` builds the left side as `brandOrBreadcrumb` plus pills, measures it against `gap` (computed exactly as today, after the right side's own shrinking), and drops pills from the end while it is too wide, skipping the filter pill until it is the only one left. The filter indicator is recognized by its leading `/`, as every view builds it (`containers.go` `Indicators`); a view's `Indicators()` contract gains that rule in its doc comment.

This breaks one invariant on purpose: today every span of the header line carries the bar background (`render.go` `headerView` doc, `styles.go` header comment), and `checkOnBar` in `model_test.go` enforces it. Pills sit on the keycap background instead. The invariant becomes "every span is on the bar background or is a `HeaderPill`", and the gaps between pills and their surrounding spaces stay on the bar. With no pill left, `fitBar` cuts the breadcrumb as today. A pill's text keeps today's `Truncate(Clean(ind), 30)`.

### 7. Tests read the location, not the header

About 160 test lines in 18 files read `header()` (`grep -rn 'header()' internal/ui | grep _test.go`). Many run framed (the views harness at 80x12, 80x14, 100x12 and 80x24; the root at 80x24 and 100x30), and many match a location without the `drydock > ` prefix (`Contains(e.header(), "web > logs")`). The test helpers gain `location()`, which returns the header's breadcrumb when unframed and `"drydock > " + <frame title>` when framed, read from the screen, and `pills()`, which returns the header's pill texts. Every `header()` call is audited: a location check moves to `location()`, an indicator check (`[following]`, `[all]`, `[stats]`) to `pills()`, and only checks of the header line itself (context, connection, width fitting) keep `header()`.

### 8. Golden files move with the code that changes them

Frame titles change in task group 3, the thumb in group 2 and the header in group 4, and each touches framed goldens (`logs_80x12`, `inspect_*_80x14`, and others). Each group regenerates the goldens it changes with `go test ./internal/ui ./internal/ui/views -update` (only those two packages define `-update`; `./internal/ui/...` would fail in `components`), in a commit of its own after the group's code commit, so every group ends with `go test ./...` green.

## Risks / Trade-offs

- [Thumb off by up to one line in lists (the column header) and in logs while searching (the input line)] → Accepted (Decision 2). The position text stays exact.
- [Users who read the location in the header lose it there on framed terminals] → It is one line below, in the frame's top edge, with the full path; the active tab shows the root.
- [Golden churn in about a dozen files hides an accidental change] → Regenerate per task group in a commit separate from the code (Decision 8), and review each diff by eye: group 2 may change only the right border, group 3 only the frame's top edge, group 4 only line 1.
- [`┃` (U+2503) renders narrow-but-heavy in some fonts] → Same box-drawing block as `│╭╮╰╯`, which are already required. No new width risk.
- [The pill background is close to the bar on some terminals] → The padding still separates the pills, as the spec requires for no color.

## Migration Plan

None: no saved state, flags or key bindings change. Rollback is a revert.

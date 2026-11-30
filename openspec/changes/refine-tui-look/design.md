# Design

## Context

See proposal.md (Why). The current layout is built in `internal/ui/render.go`:

- `chromeLines()` counts the header, the tab strip (from 5 lines), the rule (from 12 lines), the status line and the footer.
- `contentSize()` gives views the full width and whatever height is left.
- `render()` stacks those lines and composites any overlay over the body (the rule plus the content).
- `tabsView()` right-aligns the top view's position (from the `Positioner` interface in `view.go`) on the tab line.

Views never draw chrome. They render exactly the size `SetSize` gives them.

Column layout lives in `components.Table.widths()`. It water-fills spare width into flex columns up to their natural width, then gives the rest to the last flex column. `meterWidths()` relies on that leftover reaching MEM, the last stats column, to draw memory bars.

`Pager` (`components/pager.go`) already tracks `top`, `total` and `height`, so the logs and inspect views have everything needed for a line range.

All four containers layouts fill exactly 100 columns at their minimum widths, gutter and gaps included. The spec requires every column to be fully visible at 100 columns.

## Goals / Non-Goals

**Goals:**
- The frame, its title and the position are drawn by the root model only. No view learns about the frame: it gets a smaller `SetSize` and nothing else.
- Below the frame thresholds, the chrome (tab strip, rule or none, position on the tab line) is byte-for-byte what it is today; only the column changes of D5-D7 can alter table lines there. Only goldens at 12 or more lines tall and 40 or more columns wide change because of the frame. Goldens of any size can still change because of column alignment.
- Monochrome-safe: the frame, title and position read the same with styling stripped.

**Non-Goals:**
- Making the frame or its thresholds configurable.
- A scrollbar, or a horizontal-scroll indicator in pagers.
- Right-aligning a flex column. No flex column needs it, and alignment inside leftover width is ambiguous.

## Decisions

### D1. The frame is drawn in `render()` around the content, by hand

`render()` gets a `showFrame()` check: `m.height >= minRuleHeight && m.width >= minFrameWidth`, with `minFrameWidth = 40`. When it holds:

- `chromeLines()` counts 2 lines for the frame (top and bottom edges) instead of 1 for the rule.
- `contentSize()` returns `m.width-2`.
- `render()` builds the body as follows:
  - top edge: `╭─ <title> ─…─ <position> ─╮`
  - each content line, padded with `padLines` to `m.width-2`, between `│` and `│`
  - bottom edge: `╰─…─╯`

The overlay is still composited over the whole body, edges included, as it is over the rule today. A tall dialog (the help overlay at 80×24) may cover the frame's edges instead of being cut.

- **Why by hand:** lipgloss's `Border` cannot put text in an edge, and the top edge is where the title and position go. The edges are three short strings, so a hand-built frame is simpler than drawing a lipgloss border and then overwriting its top line.
- **Alternative rejected: views frame themselves.** That would repeat the frame in seven views, and the position, which the root already owns, would need passing back down.
- **Alternative rejected: top and bottom edges only, no sides.** That keeps the full width, but it reads as two rules, not a panel. The chosen frame costs 2 columns, which D5 pays for.

The `showRule()` check becomes `m.showTabs() && m.height >= minRuleHeight && !m.showFrame()`. That keeps today's rule only on tall terminals narrower than 40 columns.

### D2. The top edge: title left, position right, position wins

`frameTop(width, title, pos string)` lays out `╭─ ` + title + ` ` + `─`×n + ` ` + pos + ` ─╮`.

- **Title:** the top view's `Crumbs()`, each cleaned and truncated to 40 cells as the header does, joined by ` > `.
- **Position:** `positionView()` (D3).
- **When they do not fit:** the position keeps its full width, and the title gets what is left, shortened with `components.Truncate`. Below 2 cells the title and its padding are dropped. The edge is always exactly `width` cells.
- **Styles:** the edges use a new `FrameBorder` style (the muted color, like `Rule`), the title a new `FrameTitle` style (bold, accent), and the position the existing `Position` style.

### D3. One `positionView()`, rendered in the frame or on the tab line

`positionView()` already returns the styled position, or "" if there is none. It gains a second source: a new optional interface in `view.go`:

```go
// Scroller is implemented by detail views that show a window of lines.
type Scroller interface {
	// ScrollPosition returns the 1-based first and last shown lines and the
	// number of lines, or ok false while no line is shown.
	ScrollPosition() (first, last, total int, ok bool)
}
```

`formatScroll(first, last, total)` returns `"%d-%d/%d · %d%%"`, with the percent computed as `last*100/total` (integer division rounds down).

`tabsView()` passes `""` instead of the position while `showFrame()` holds. The tab strip then gets `m.width-1` cells, which is its existing no-position path.

### D4. `Pager.Visible()` backs the scroll position

`Pager.Visible() (first, last, total int)` returns `top+1`, `min(top+height, total)` and `total`. The logs view's `ScrollPosition` returns ok false when `shownLen() == 0` or the pager height is 0. The inspect view returns ok false while it is loading, failed, or has no lines. Because the logs pager's total is already the number of matching lines during a search, the scroll position counts matches with no extra code.

### D5. NAME minimum width shrinks by 2 in the containers layouts

`containerColumns` and `statsColumns`: NAME 20 → 18. `composeContainerColumns` and `composeStatsColumns`: NAME 18 → 16. Each layout's minimum total drops from 100 to 98, which fits the frame at 100 columns. NAME was chosen because it is a flex column: real names longer than the minimum still grow it whenever there is room. Its minimum only matters on a full 100-column screen.

- **Alternative rejected: shrinking STATUS (24).** STATUS is fixed, and `Up 2 hours (healthy)` plus the glyph already needs about 22 cells, so it would be cut more often.
- **Consequence:** with no frame on a 100-column terminal (fewer than 12 lines), the 2 freed cells go to MEM, and a short MEM text can show a bar. The container-management delta records this.

### D6. Leftover width: to the last column only if it is flex

In `widths()`, replace `ws[flex[len(flex)-1]] += extra` with:

```go
if last := len(t.cols) - 1; t.cols[last].Flex {
	ws[last] += extra
}
```

Otherwise the leftover is dropped. `renderLine` already `Fit`s the line to the table width, so the leftover shows as trailing blanks, and the selection bar still spans the full width.

- The containers views (last column PORTS or MEM) and the projects view (WORKING DIR) keep today's widths, so meter bars behave as before.
- The images, volumes and networks views (last column fixed) lose the gap.

### D7. `Column.Align` with right alignment in `renderLine`

`Column` gains an `Align` field of type `Align` (`AlignLeft`, the zero value, or `AlignRight`). In `renderLine`, a right-aligned cell narrower than its width is written as `strings.Repeat(" ", w-width) + v`. A wider cell goes through `Fit` as today (cut at its end with an ellipsis). The header uses the same `renderLine`, so it is aligned too. The cell ranges cover the padded cell, so cell tones (CPU usage colors) still cover their cell. The filter reads the cleaned cell from `lowered`, so alignment never reaches it.

The columns set to `AlignRight` are CPU (both stats layouts), images SIZE and IN USE, volumes IN USE, networks IN USE, and projects RUNNING. All of them are fixed-width (D6 and the Non-Goals).

## Risks / Trade-offs

- [At 80×24 the list loses one row, since the frame's bottom edge adds a line, and 2 columns] → This is the accepted price of the frame. The thresholds keep small terminals frameless, so the frame never takes space where it is scarcest.
- [Box-drawing glyphs in fonts or terminals that render them double-width] → The same glyphs (`╭╮╰╯│─`) are already used by every dialog and the rule, so any such terminal is already broken today.
- [Golden churn hides an unintended change] → Regenerate the goldens in two separate commits: first the column changes (D5–D7), reviewed on their own, then the frame (D1–D4). Each diff then shows one kind of change.
- [The help overlay's stacked-or-side-by-side choice measured the body as content plus rule] → It measures the full body height (content plus frame edges, or plus rule) through one helper used by both `render()` and `helpView()`.
- [Content renders inside `│ … │`, and a view's line with a trailing escape sequence could leak style into the right border] → Every content line is `Fit`ted by `padLines` before the right border is added, and each styled span already ends with a full reset (the header relies on the same thing).

## Migration Plan

No data or settings change. Rollback means reverting the commits.

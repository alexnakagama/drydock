# Proposal

## Why

The 2026-11-25 styling pass gave drydock a header bar, tab pills and a selection bar. Three rough spots remain:

- The list sits under a bare `────` rule, with nothing marking where it ends, and its position (`3/12`) floats at the far right of the tab line, away from the list it describes.
- When a view has spare width, the last flex column takes all of it even when it is not the last column. In the images view, REPOSITORY:TAG grows to about 50 cells on a 100-column terminal and pushes ID, SIZE, CREATED and IN USE to the right edge. Volumes and networks have the same gap before IN USE. Number columns are left-aligned, so `52.3MB` and `187MB`, or `0.4%` and `12.5%`, do not line up.
- The logs and inspect views give no sign of where you are in a long output, or how long it is.

## What Changes

- **Framed content area**: on terminals at least 12 lines tall and 40 columns wide, the content area is drawn inside a rounded border. Its top edge replaces the rule below the tab strip. The top edge carries the top view's title at the left and its position at the right, for example `╭─ containers ──────── 3/12 ─╮`. The frame takes 2 columns and 1 more line (the bottom edge) from the content area. Below either threshold there is no frame, and the chrome is exactly as it is today (apart from the column changes below): the rule from 12 lines up, and the position on the tab line.
- **Position moves into the frame**: while the frame is drawn, the list position (`3/12`, `1/5 of 12 · 4 marked`) is shown in the frame's top edge instead of on the tab line, and the tab strip gets the full width. The position's format does not change.
- **Spare width trails the row**: width left over once every flex column fits its content goes to the last column only when that column is a flex column (PORTS, MEM, WORKING DIR). Otherwise the spare width is left blank after the last column. Fixed columns no longer get pushed to the right edge.
- **Right-aligned number columns**: CPU (containers), SIZE and IN USE (images), IN USE (volumes, networks) and RUNNING (projects) are right-aligned to the column's right edge, headers included. All of these are fixed-width columns. MEM stays left-aligned: its memory bar is placed relative to the end of the widest MEM text, and that placement does not change.
- **Scroll position in logs and inspect**: these views report which lines are shown, as `<first>-<last>/<total> · <percent>%`, for example `13-24/40 · 60%`. It is shown where a list's position is shown: in the frame, or on the tab line without one. Nothing is shown while the view has no lines (loading, an error, or no log output).
- To keep every containers layout fully visible at 100 columns inside the frame, the NAME column's minimum width shrinks by 2 cells in each of the four layouts.

The data, key bindings, view stack, header and footer do not change. The status line already shows `✗`, an animated spinner and `✓` (see `statusView`), so it is not part of this change.

Out of scope: dimmed secondary text inside cells, footer keycaps, a header brand mark, a scrollbar column, a horizontal scroll indicator in pagers, frames around dialogs other than the ones they already have, user-configurable themes, and any ASCII fallback for the border glyphs.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `tui-navigation`:
  - The "Rule below the tab strip" requirement is replaced by a framed content area whose top edge plays the rule's part.
  - The "Resource tab strip" requirement's "position wins over tabs" scenario applies only while there is no frame.
  - "List columns fit their content" changes where leftover width goes.
  - New requirements cover the frame's title and position, right-aligned number columns, and the scroll position of the logs and inspect views.
- `container-management`: the "Memory usage bar" requirement's 100-column scenario now applies to a terminal tall enough for the frame. On a shorter 100-column terminal, the 2 cells the smaller NAME minimum frees go to MEM, so a short MEM text there can show a small bar.

## Impact

- `internal/ui/render.go`: frame drawing, `chromeLines`/`contentSize` (the frame takes 2 columns and 2 lines, and the rule's line is reused for the top edge), the position moving from `tabsView` into the frame, and the help overlay's height check.
- `internal/ui/view.go`: a new optional `Scroller` interface for views that report a scroll position.
- `internal/ui/components/table.go`: the leftover-width rule in `widths()`, a `Column.Align` field, and right alignment in `renderLine` (rows and header).
- `internal/ui/components/pager.go`: a method reporting the visible line range.
- `internal/ui/views/{containers,images,volumes,networks,projects}.go`: alignment on the number columns, and a NAME minimum width 2 cells smaller in the containers layouts.
- `internal/ui/views/{logs,inspect}.go`: implement `Scroller`.
- `internal/ui/components/styles.go`: frame border and frame title styles.
- Every golden snapshot of at least 12 lines is regenerated, and so are the narrower table snapshots whose column alignment changes. Tests that assert the position on the tab line, or exact column widths, need updating.
- No new dependencies.

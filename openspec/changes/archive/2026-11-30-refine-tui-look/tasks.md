# Tasks

## 1. Column alignment and leftover width

- [x] 1.1 Add `Align` (`AlignLeft` zero value, `AlignRight`) to `components.Column`, and right-pad-left narrower cells in `renderLine` (rows and header) per design D7. Verify with new `table_test.go` cases: a right-aligned cell and its header end at the column's right edge, a too-wide right-aligned cell is cut at its end with `…`, cell tones still cover the whole padded cell, and the filter does not match the padding.
- [x] 1.2 Change `widths()` so leftover width goes to the last column only when it is flex, and is otherwise left as trailing blanks (D6). Verify with `table_test.go` cases: fixed last column → spare width after it and no gap between columns; flex last column → unchanged widths. Also check that the existing meter tests (`containers_meters_test.go`, `table_test.go` meter cases) still pass unchanged.
- [x] 1.3 Set `Align: AlignRight` on CPU (both stats layouts), images SIZE and IN USE, volumes IN USE, networks IN USE and projects RUNNING. Lower NAME's minimum width by 2 in all four containers layouts (D5). Verify with `go test ./internal/ui/...`: the "Containers view fits 100 columns" tests still pass, and new view tests check the "Sizes line up" and "CPU values line up" scenarios.
- [x] 1.4 Add a test for the new "100-column terminal without the frame" memory-bar scenario (100×10, widest MEM text `999.9MiB / 2GiB`, no bar). Regenerate the goldens with `go test ./internal/ui/... -update`, review the diff (only alignment and spare-width moves), and commit it on its own as design.md's Risks section asks.

## 2. Scroll position for detail views

- [x] 2.1 Add `Pager.Visible() (first, last, total int)` (D4). Verify with `pager_test.go` cases: top of a long buffer, middle, bottom, and content shorter than the height.
- [x] 2.2 Add the `Scroller` interface to `internal/ui/view.go`, and implement `ScrollPosition` in the logs view (ok false when nothing is shown, matches counted during a search) and the inspect view (ok false while loading, failed or empty). Verify with `logs_test.go` and `inspect_test.go` cases covering the "Following logs", "Searching logs" and "No lines" scenarios.
- [x] 2.3 Add `formatScroll` and make `positionView()` fall back to `Scroller` when the top view is not a `Positioner` (D3). Verify with `model_test.go` cases: `13-24/40 · 60%`, `1-8/8 · 100%`, and `1-5/40 · 12%` on the tab line of a terminal too small for the frame.

## 3. Framed content area

- [x] 3.1 Add `FrameBorder` and `FrameTitle` to `StyleSet` in both palettes (D2). Verify with `styles_test.go`: both palettes define them, and changing palettes changes no text.
- [x] 3.2 Add `showFrame()`, update `showRule()`, `chromeLines()` and `contentSize()`, and draw the frame's edges and sides in `render()` with overlays composited over the whole body (D1). Verify with `model_test.go` cases: at 100×30 the content is 98 wide and 2 lines shorter than the frame; at 80×11 there is no frame and no rule; at 39×30 there is a rule and no frame; with styling stripped the frame glyphs remain.
- [x] 3.3 Implement `frameTop` with the title from the top view's crumbs and the position on the right, where the position wins and the title is truncated or dropped (D2). Make `tabsView()` leave the position out while the frame is drawn. Verify with `model_test.go` cases for the "List view", "Detail view", "Position wins over the title" and "Position in the frame" scenarios. Update every existing test that expects the position on the tab line at 12 or more lines and 40 or more columns.
- [x] 3.4 Measure the help overlay's available height through the same body-height helper `render()` uses. Verify that the 80×24 help overlay test still chooses the same stacked or side-by-side layout, and that a confirmation dialog at 80×24 is still centered over the body.
- [x] 3.5 Regenerate the goldens with `go test ./internal/ui/... -update`. Review the diff: only snapshots of at least 12 lines and 40 columns gain the frame, and the rest are unchanged from task 1.4. Commit the result on its own.
- [x] 3.6 Update README.md's layout section (around the tab strip and "thin rule" paragraphs and the marked-rows note): the frame and its thresholds, the position in the frame's top edge, the scroll position in logs and inspect, and right-aligned number columns. Also adjust the memory-bar note that says "at 100 columns there is no bar" to cover the short-terminal case. Verify by reading the section against the specs.

## 4. Integration checks

- [x] 4.1 Run `go vet ./...`, `golangci-lint run --build-tags integration ./...` and `go test -race ./...`, and verify all pass.
- [x] 4.2 Run drydock against a local engine at 80×24, 100×30, 100×10 and 39×30 in dark and light terminals, and with `NO_COLOR=1`. Open containers (stats on), images, logs (follow, then search) and inspect. Verify the frame, title, position, right-aligned columns and scroll position look as the specs describe.

## Workflow follow-up

- Archive the change with `/opsx:archive` once it is merged.

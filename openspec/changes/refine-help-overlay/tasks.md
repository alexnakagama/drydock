# Tasks

## 1. Binding classification

- [x] 1.1 Add `Kind`, `KindOf` and `ListNavigation` to `internal/ui/keys/keys.go` (design D1), with doc comments that explain the toggle-first rule and the `Logs.Follow`/`Table.Bottom` key overlap. Verify with `keys_test.go`:
  - A table test asserts `KindOf` for every binding of the keymaps with a `Bindings()` method (`Global`, `Table`, `Pager`, `Containers`, `Images`, `Volumes`, `Networks`, `Projects`), plus `Logs.Follow`, `Logs.Search`, `Logs.Reopen`, `Mark` and `MarkAll`, listed explicitly (`LogsMap` has no `Bindings()`).
  - A disabled copy with relabeled help classifies the same as the original.
  - No `KindAction` binding's key list equals a toggle's or a navigation binding's, apart from the documented overlap.

## 2. Styles

- [x] 2.1 In `internal/ui/components/styles.go`, remove `HelpKey`, add `HelpKeyDim`, `HelpRule` and `DialogBorder`, and change `HelpSection` (D6). Verify with `styles_test.go`: in both palettes, `ansi.Strip(HelpKeyDim.Render("x")) == " x "`, `HelpKeyDim` has no background, and `go build ./...` passes once the help code is updated in group 3.

## 3. Help overlay

- [x] 3.1 Add `edgeLine` and make `frameTop` a wrapper over it (D5). With `rightRendered`, the right text is pre-styled: it is never passed through `Truncate` or the `Position` style, and it is left out whole when it does not fit. Verify that the existing `frameTop` tests and every golden pass unchanged (`go test ./internal/ui/...`). Add tests for the bottom edge at widths 60, 20 and 8: the close hint is shown whole or not at all, and the edge is exactly the given width.
- [x] 3.2 Add `helpSections()` (D2). Verify with `model_test.go` cases:
  - Containers (a `Marker` and `Positioner`): sections `Global, Containers, Toggles, Marking, Navigation`, with `a`, `t`, `o` under Toggles and the six list navigation keys under Navigation.
  - Logs: `Logs` holds `/ search`, `Toggles` holds `G follow`, Navigation holds the pager keys, and there is no Marking section and no `G bottom` entry.
  - Inspect: `Global, Navigation` only.
  - A `Positioner` without `Marker` (the test `listView`): no Marking section.
  - The existing "switch keys once" and "marker without KeyHelp" cases still hold.
- [x] 3.3 Add `renderColumn` and `layoutHelp` (D3, D4). Verify with pure table tests:
  - Descriptions in one column start at the same cell across sections.
  - A section is never split.
  - The containers sections give 1 column at width 100 and height 47, and more than 1 column, with the dialog within 80 wide and 21 high, at width 80 and height 21.
  - When no layout fits the height, the lowest one that fits the width is chosen, preferring fewer columns.
  - At width 40 every line is at most 40 cells.
  - For `maxW` and `maxH` in {0, 1, 3, 5}, there is no panic and every line is at most `max(maxW, 0)` cells.
- [x] 3.4 Rewrite `helpView` to use 3.1-3.3 and draw the hand-made border with the `help` title and the `? esc close` keycaps on the bottom edge. Remove `helpKeyWidth` and the close-hint line. Verify with `model_test.go`:
  - The rendered overlay matches the regex `regexp.QuoteMeta(FooterKey.Render("l")) + " +logs"`. The fill spaces between the keycap and the description depend on the column's widest key, so do not assert exact adjacency.
  - It matches `QuoteMeta(HelpKeyDim.Render("x")) + " +" + QuoteMeta(FooterDesc.Render("shell"))` on a stopped row.
  - The top line starts with `╭─ help `.
  - The plain bottom line ends with ` ?   esc  close ─╯`.
  - No line contains `? or esc to close`.
  - `TestTinyTerminalDoesNotPanic` still passes.
- [x] 3.5 Update the existing help tests for the new entry format (keycap, fill to the column's key width, space, description) and layout:
  - `model_test.go`: `TestHelpDimsDisabledKeys`, `TestHelpListsSwitchKeysOnce`, the marking tests around lines 2940-3000, and `TestHelpMarkerWithoutKeyHelp`.
  - `views/root_test.go`:
    - `TestHelpListsInapplicableKeys`.
    - `TestHelpFitsAt80x24`: look for the bottom edge's `close ─╯` instead of the hint line. The old `╰` check also matches the content frame. Look for the `Toggles` and `Navigation` sections too.
    - `TestHelpLayoutFollowsSpace`: at 80×24, `Global` and `Containers` are in the same column (D4), so change `sameLine` to look for `Global` and `Toggles` on one line. That is true at 80×24 and false at 100×50 and 40×24. Replace the 100×40 row with 100×50: at 100×40 the 37-high dialog exactly equals the 37-line body, which is too fragile to pin. Every line stays within the terminal width.
  - `views/keyhelp_test.go` around lines 246 and 338.
  - `views/containers_stats_test.go:136` (`"t          ports"`) and `views/containers_sort_view_test.go:167` (`"o          sort cpu"`): use regexes `t +ports` and `o +sort cpu`.
  - Run `grep -rnE '"[^"]*[^ ] {4,}[a-z][^"]*"' --include='*_test.go' internal/ui` to catch any other fixed help padding.
  - `views/bulk_delete_test.go`'s `space`/`ctrl+a` regexes, if the fill no longer matches ` +`.
  Prefer regexes like `x +shell` over exact padding where the padding is not what the test checks. Verify that `go test ./internal/ui/...` passes and that no golden file changed (`git status internal/ui/testdata internal/ui/views/testdata` is clean).

## 4. Docs and integration

- [x] 4.1 Update README.md's sentence on `?` (end of the footer paragraph, around line 252) to say the overlay groups keys into the view's actions, toggles, marking and navigation, with keys that do not apply dimmed. Verify by reading it against the spec delta.
- [x] 4.2 Run `go vet ./...`, `golangci-lint run --build-tags integration ./...` and `go test -race ./...`, and verify all pass.
- [x] 4.3 Run drydock against a local engine and open `?` in each of the 5 list views and in the logs and inspect views:
  - at 130×40, 100×30, 80×24 and 40×24
  - in dark and light terminals, and with `NO_COLOR=1`

  Verify the sections, the dimmed keys on a stopped container, the border title and close hint, that the keycaps match the footer's, and that the overlay is never wider than the terminal.

## Workflow follow-up

- Archive the change with `/opsx:archive` after review.

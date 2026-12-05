# Tasks

Test placement: `internal/ui/*_test.go` is `package ui`, and `views` imports `ui`, so root tests use stub views (as `listView`, `markView` and `mouseList` do in `model_test.go` and `mouse_test.go`) with `KeyHelp` fixtures. Behaviour that depends on real views (exact entries, actions reaching the fake service) is tested in `internal/ui/views` through the harness (`harness_test.go`), using only the exported API: key presses, mouse messages and the rendered screen.

## 1. Key binding

- [x] 1.1 Add `keys.Global.Menu` (`.`, help `. actions`), with a doc comment saying it is reserved and matched after the overlay and input checks. List it in `Global.Bindings()` between `Help` and `Mouse`, and keep it out of `switchKeys`. Update the tests that pin the global list:
  - `TestKindOf`'s global count
  - the hand-written global lists in `TestSwitchKeysReserved` and `TestMarkKeysDistinct`
  - `TestMouseKeyReserved`, which asserts that `Mouse` comes right after `Help`; change it to assert the order `Help, Menu, Mouse`

  Add `TestMenuKeyReserved`, modelled on `TestMouseKeyReserved`, which checks `.` against every view keymap, the marking keys and `RunForm`. Verify that the new test fails when a view keymap temporarily binds `.`, and that `go test ./internal/ui/keys/... ./internal/ui/...` passes as committed. `TestKeyPressCoversEveryBinding` must still pass, since `.` is a printable rune.

## 2. Menu component

- [x] 2.1 Add `components.MenuEntry`, `MenuRows`, `MenuWindow` and `MenuView` (design §4), drawn through `dialogBox`, `EdgeLine` and `edgeKeys`, with `enter run` and `esc close` on the bottom edge and the width computed by the menu, not by `dialogWidth`. Verify with `components/menu_test.go` cases:
  - every output line, with ANSI stripped, has the same width, which is at most `maxW` and at most 60
  - three short entries give a total width of 30, the room the bottom-edge keys need, not 40
  - the keycaps start in one column
  - the cursor line, and only that line, carries `selectionMarker` in gutter cell 0
  - `MenuRows(8) == 6`, `MenuRows(2) == 1` and `MenuRows(0) == 1`
  - `MenuWindow(12, 6, 0, 6) == 1`, `MenuWindow(12, 0, 1, 6) == 0` and `MenuWindow(12, 3, 1, 6) == 1`
  - an empty entry list draws one `no actions` line
  - at `maxW = 24` a long description is shortened with `…` while its keycap stays whole, and the bottom edge keeps `enter run` but drops `esc close`
  - at `maxW = 30` both keys are kept, since they need exactly 24 cells
  - at `maxW = 16` the bottom edge shows no keys
  - a title with control characters is cleaned, and a long title is shortened without widening the menu
  - the same entries render identically under the light and the dark palette once ANSI is stripped

## 3. Root: state, opening, keys (package `ui`, stub views)

- [x] 3.1 Add `overlayMenu` and the `menuOf`, `menuCursor`, `menuKey` and `menuFirst` fields, along with these helpers:
  - `menuEntries()`: the enabled `KindAction` and `KindToggle` bindings of `top().KeyHelp()` that have help text, in order
  - `menuTitle()`: the `Detailer.Detail()` title, followed by ` · N marked` when `Marker.Marks()` gives marked minus hidden greater than 0; `N marked` alone with no title; otherwise the last crumb, capitalized as `helpSections` names the view
  - `syncMenu()` (design §1), called at the end of `Update` while the menu is open

  Verify with `menu_test.go` (package `ui`), using a stub view whose `KeyHelp` returns fixtures:
  - disabled bindings, navigation bindings and bindings without help are left out
  - action and toggle bindings keep their order
  - the titles `web`, `web · 3 marked`, `3 marked` and `Logs` come from stubs that are a `Detailer`, a `Detailer` and `Marker`, a `Marker` with no selection, and a view with crumbs `{"web","logs"}`
- [x] 3.2 In `handleKey`, match `keys.Global.Menu` right after `Global.Mouse` (design §3): with entries, open the menu with the cursor on entry 0 and `menuOf = topID()`; with none, show the `statusInfo` message `no actions here`. Verify with package-`ui` tests:
  - `.` opens the menu over a stub with entries
  - `.` over a stub with only navigation bindings opens nothing and shows the message with no `✓`/`✗` glyph
  - `.` with the stub's input focused reaches the stub as a key
  - `.` with help open leaves help open
- [x] 3.3 Add `handleMenuKey` to `handleOverlayKey` (design §2). `runMenuEntry` closes the menu, then returns `m.handleKey(keyPress(e.key))`. Verify with package-`ui` tests on a recording stub:
  - `j` on the last entry wraps to the first, and `k` on the first wraps to the last
  - `g` and Home move to the first entry, and `G` and End to the last
  - with an entry whose first key is `G`, `G` moves the cursor and does not send `G` to the view
  - Enter sends the cursor entry's key to the view, and the menu is closed when it arrives
  - an entry's key (`r`) sends `r` to the view
  - Esc closes the menu without sending anything, and so does `.`
  - an unlisted key (`x`) sends nothing and keeps the menu open
  - `q` does not quit
  - Ctrl+C quits
  - Enter with no entries sends nothing
  - a stub action that returns `ui.Confirm` opens the confirmation once the menu has closed
- [x] 3.4 Live entries and closing on a view change. Verify with package-`ui` tests:
  - a stub whose `KeyHelp` changes between messages: with the cursor on key `s` relabelled from `stop` to `start`, the cursor stays on `s`
  - the cursor's key disappears: the cursor takes the same index, clamped
  - every entry disappears: `no actions` is drawn and Enter sends nothing
  - a `pushMsg` from the top view that lands while the menu is open: the menu closes, and the footer never shows the pushed view's input keys with the menu open

## 4. Root: drawing, footer, help

- [x] 4.1 Draw the menu in `overlayView` through `MenuView`, with `maxW = m.width` and `rows = MenuRows(m.bodyHeight())`, reading `menuCursor` and `menuFirst` without changing them. Extract `placeOffset` from `place`, and add `screen.bodyRect` and `menuRect()` (design §5). Verify:
  - every existing golden is unchanged by this task alone
  - a package-`ui` test at 80×24, 100×30, 160×30 (pane shown) and 80×6 checks that `menuRect()`'s top-left cell holds `╭` and that each shown entry's line (`menuRect.y + 1 + i - menuFirst`) contains that entry's description in the rendered screen
  - at 80×6 the cursor's entry is drawn
  - a golden `menu_80x24.golden` of a stub's menu is added, after review
- [x] 4.2 Footer (design §7): add `. actions` to `globalGroup` between `: command` and `? help`, with drop rank 2, and move `? help` to 3. Add the `overlayMenu` case first in `footerLayout`, with the right group `enter run`, `esc close` and no view hints. Verify:
  - `go test ./internal/ui/...` passes after regenerating only `root_80x24`, `root_100x30`, `root_detail_140x30`, `root_detail_160x30` and `confirm_80x24`, and `git diff --word-diff` shows changes in their footer lines only
  - the existing footer tests, updated for the fourth global hint, pin the drop order `: command`, `q quit`, `. actions`, then `? help`
  - the footer hit for `. actions` carries the key `.`
  - with the menu open, the footer shows `enter run` and `esc close` and no view hint, and a status still shows at the left
- [x] 4.3 Help overlay: verify that the package-`ui` help tests list `. actions` in `Global` between `? help` and `m mouse`, also for a stub with no actions, and that the 80×24 help layout still fits (the existing fit tests pass).

## 5. Mouse

- [x] 5.1 Add `RowAt(y int) bool` to `ui.LineClicker`, with a doc comment saying it reports whether line y shows a row and changes nothing. Implement it in the containers, images, volumes, projects and networks views through `Table.RowAtLine`, returning false while the filter input is focused. Add it to the `mouseList` stub in `internal/ui/mouse_test.go`, so that stub still satisfies `LineClicker` and the existing click tests keep clicking. Verify with a views test for each of the five views: true on a body line with a row, false on the header line, on a blank line and while filtering, and the selection is unchanged after each call.
- [x] 5.2 In `handleMouse` (design §6), with the menu open: a left press on a footer hit goes to `clickFooter`; a left press on an entry line runs it; a press on the menu's border does nothing; every other press closes the menu; a wheel step inside moves the cursor without wrapping and updates `menuFirst`. With the menu closed, a right press on a row (`RowAt`, then `ClickLine`) opens the menu; a right press elsewhere, or while blocked, does nothing. Verify with package-`ui` tests on `mouseList`, at coordinates from `screen()`, `menuRect()` and the footer hits:
  - right-click a row other than the selected one: it is selected and the menu is open
  - right-click the selected row: the menu opens
  - right-click the column header: nothing changes
  - right-click while filtering: nothing changes
  - left-click an entry: its key reaches the view and the menu is closed
  - left-click a row behind the menu: the menu closes and the selection is unchanged
  - right-click outside the menu: it closes
  - click the menu's border: nothing changes
  - left-click `esc close` in the footer: the menu closes
  - left-click a footer gap: the menu closes
  - right-click `enter run` in the footer: the menu closes and nothing runs
  - wheel down on the last entry, or up on the first: the cursor stays
  - wheel down on a 12-entry menu in a short body: `menuFirst` follows the cursor, and the next click hits the entry drawn there
  - middle-click a row: nothing changes
  - with the mouse off, a right-click does nothing

  Update the existing "right click does nothing" test to the new behavior.

## 6. Real views end to end (package `views`, harness)

- [x] 6.1 Through the harness, check the rendered menu for real views. These spec scenarios cannot be checked in package `ui`. Verify:
  - running container: the entries read, in order, `logs`, `stop`, `pause`, `shell`, `inspect`, `restart`, `delete`, `all/running`, `filter`, `prune stopped`, `stats`, `sort cpu`
  - exited container: `start`, and no `pause` or `shell`
  - paused container: `unpause`, and no `start`/`stop` or `shell`
  - 3 marked containers: `delete 3` and the title `<selected> · 3 marked`
  - images with no row: `pull`, `filter`, `all/tagged`, `prune dangling`
  - logs, open and ended: `follow`, `search`; then `reopen`, `follow`, `search`
  - inspect: `.` shows `no actions here`
  - `.` then `r` on a running container restarts it through the fake service
  - `.`, `j` to `delete`, then Enter opens the confirmation and the fake service records no delete until `y`
  - a container that exits while its menu is open turns `stop` into `start` in the next frame
  - right-clicking a container row opens its menu (with `withMouse()`)

## 7. Docs

- [ ] 7.1 Update the README:
  - add `.` (action menu, global) to the key table
  - add a short "Action menu" paragraph: what it lists, Enter or the entry's key to run, Esc or `.` to close, right-click a row to open it
  - add right-click to the "Mouse" section

  Verify that the documented keys match `keys.Global`, and that every key named in the menu paragraph exists in `internal/ui/keys`.

## 8. Integration checks

- [ ] 8.1 Run `go test ./...`, `go vet ./...` and the project's lint as CI runs it, and confirm that they all pass. Confirm that no golden changed beyond those reviewed in 4.1 and 4.2 (`git status internal/ui/testdata internal/ui/views/testdata`), and run `openspec validate add-action-menu --strict`.

## Workflow follow-up

- Archive the change with `/opsx:archive` after the PR is merged.

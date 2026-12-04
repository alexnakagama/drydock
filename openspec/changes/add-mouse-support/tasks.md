# Tasks

## 1. Remembered setting

- [x] 1.1 Add `NoMouse bool` to `prefs.Settings` (zero value = on; `Defaults()` unchanged) and an `input` group with a positive `mouse` field to `fileFormat`/`encode`/`decode`. `encode` writes `!NoMouse`, `decode` sets `NoMouse` only from a present boolean field, and the format version stays 1. Update the exact-JSON expectations in `prefs/save_test.go` for the new group. Verify with new `load_test.go`/`save_test.go` cases: round-trip both ways, a missing `input` group reads as on, `"mouse": "no"` reads as on, `"mouse": false` reads as off, and a file with only `layout.detail: false` keeps the pane hidden with the mouse on. Run `go test ./internal/prefs/...`.
- [x] 1.2 Add `NoMouse` to `views.Prefs` (`prefsFrom`, `toSettings`) and extend `resources_test.go` with a `NoMouse: true` round-trip. Verify `go test ./internal/prefs/... ./internal/ui/views/...` passes with the existing literals unchanged.

## 2. Key binding

- [x] 2.1 Add `keys.Global.Mouse` (`m`, help `m mouse`) and list it in `Global.Bindings()` after `Help`. Keep it out of `switchKeys`. Update `TestKindOf`'s global count and the hand-written global lists in `TestSwitchKeysReserved` and `TestMarkKeysDistinct`. Add `TestMouseKeyReserved`, which checks `m` against every view keymap and the marking keys. Verify the new test fails when a view keymap temporarily binds `m`, and passes as committed.
- [x] 2.2 Add `keyPress(s string) tea.KeyPressMsg` in `internal/ui` (design §3). Verify with a table test over every binding of every keymap with a `Bindings()` method, plus `Input.Submit`, `Input.Cancel`, `Logs.Follow`, `Logs.Search`, `Logs.Reopen`, `Mark` and `MarkAll`, asserting `keyPress(k).String() == k` and `key.Matches(keyPress(k), b)` for each of their keys.

## 3. Components

- [x] 3.1 `Table`: add `Wheel(dy)`, `RowAtLine(y) (int, bool)`, `SelectIndex(i)` and `Seek(f)` (design §4). Verify with `table_test.go` cases:
  - wheel down and up, clamped at both ends, scrolling a 40-row table with a 20-row body
  - `RowAtLine` gives none for the header line (0), the row for lines 1..n in a scrolled table (offset 10, line 1 gives index 10), none below the last row, and none on the filter input line
  - `SelectIndex` keeps marks
  - `Seek(0)`, `Seek(0.5)` and `Seek(1)` on 101 rows select indexes 0, 50 and 100, and keep the selection shown
  - every method is a no-op on an empty table
- [x] 3.2 `Pager`: add `Wheel(dy, dx)` (3 lines per step, `horizontalStep` per sideways step, clamped) and `Seek(f)` (`top = round(f × maxTop)`). Verify with `pager` tests: 100 lines with a height of 20, wheel down from the top shows 4–23, wheel up from 2–21 shows 1–20, `Seek(1)` shows 81–100, `Seek(0)` shows 1–20, horizontal steps clamp at the content width, and everything is a no-op with fewer lines than the height.

## 4. Views

- [x] 4.1 Add the `Wheeler`, `LineClicker` and `Seeker` interfaces to `internal/ui/view.go` with doc comments. Implement all three in the containers, images, volumes, projects and networks views by delegating to their table, and do nothing while the filter input is focused. Add `var _` assertions. Verify with a views test per list view: `ClickLine` on a body line selects that row and `Detail()` reports it, `Wheel(1)` moves the selection, `Seek(1)` selects the last listed row, and nothing changes while filtering.
- [x] 4.2 Implement `Wheeler` and `Seeker` in the inspect view (pager delegation) and in the logs view (pager delegation, then `follow = pager.AtBottom()`). Neither implements `LineClicker`. Verify with `logs_test.go` cases: wheel up while following pauses following and the `following` indicator disappears, wheel down back to the bottom resumes it, `Seek(0)` pauses following, and `Seek(1)` resumes it. Add an inspect test for `Wheel(1)` showing lines 4–23.

## 5. Root geometry and hit regions

- [x] 5.1 Add the `screen` geometry (design §1): the tab line, the content rectangle, the scroll track's column and lines, the pane rectangle and the footer line, with lines beyond the terminal's height reported absent. Make `render()` take its offsets from it. Verify that every existing golden (`root_80x24`, `root_100x30`, `confirm_80x24`, `root_detail_140x30`, `root_detail_160x30` and the views goldens) is unchanged when the golden tests run without regenerating. Add a table test that checks `screen` against the rendered lines at 80×24, 100×30, 140×30, 160×30, 39×24 (rule, no frame) and 80×4 (no tabs): the content rectangle's top-left cell holds the first content line, and the track column holds `│` or `┃`.
- [x] 5.2 Add `tabHits()` (design §2). Verify with tests at full and short labels and with a strip cut by `Fit`: the cells of each hit, read back from the rendered tab line with ANSI stripped, contain that tab's label, and no hit covers the separating spaces.
- [x] 5.3 Make `layoutFooter` also return the hits of the hints it draws, carrying each hint's first key, and route `footerView` through the shared `footerLayout()`. Verify:
  - all existing footer tests pass unchanged
  - a new test asserts, for the normal, help-open, input-focused, command-bar and status-shown modes at 80 and 160 columns, that each hit's cells hold that hint's text and that no hits exist over a status or the command bar's input
  - when `: command` is dropped, no hit carries `:`

## 6. Mouse routing and toggle

- [ ] 6.1 Add `WithMouse(on bool, onToggle func(bool) tea.Cmd)` and the `mouse`/`onMouse`/`dragging` fields to `Model`. With no option the mouse is **off**, so existing model tests are unaffected. Set `MouseMode = tea.MouseModeCellMotion` in `View()` while it is on. Verify with model tests on the `View().MouseMode` value with the option on, off and absent.
- [ ] 6.2 Implement `handleMouse` (design §5) for wheel, left clicks on rows, tabs and footer hints, and ignored buttons. Verify with model tests that send `tea.MouseClickMsg`/`tea.MouseWheelMsg` at coordinates taken from `screen`, `tabHits()` and the footer hits:
  - wheel over the list moves the selection, and wheel over the pane, the header and the footer does not
  - a click on a row selects it, a click on the header row does not
  - a click on a tab switches resources, and on the active sole tab it does nothing
  - a footer `d delete` click opens the confirmation, a `? help` click opens help, and an `esc close` click closes it
  - with a confirmation open, a row click changes nothing
  - with the filter focused, wheel changes nothing
  - right and middle clicks change nothing
  - no mouse message reaches `broadcast` (a recording view sees none)
- [ ] 6.3 Implement scrollbar press and drag (design §5 step 7, §6): a press on the track with a thumb starts a drag and seeks, motion while dragging seeks to the clamped line, and a release or motion with no button ends it. Verify with model tests: 101 rows and a 21-line track, a click on line 11 selects row 51; a drag from the first to a line below the frame ends on the last row; a click on the divider with the pane shown seeks the list; with no thumb, a track press changes nothing; after a release, motion does nothing.
- [ ] 6.4 Handle `m` in `handleKey` after the overlay and input checks: flip `mouse`, end any drag, run `onMouse`, and show a `statusInfo` message naming the new state (design §7). Verify with model tests: toggle off and on changes `View().MouseMode` and shows the message with no `✓`/`✗` glyph, `m` with a focused filter reaches the view, `m` with help open does not toggle, `m` in a logs view toggles, and mouse messages are ignored while off.
- [ ] 6.5 Check the help overlay with `m mouse` added to `Global`. Verify that the help tests list it in `Global` for containers, logs and inspect, that the footer output is unchanged, and that the help goldens and the 80×24 help layout still fit. Regenerate only the help goldens that change, and only by the added line, after reviewing their diff.

## 7. Wiring and docs

- [ ] 7.1 Add `Prefs.mouseOption()` returning `ui.WithMouse(!p.NoMouse, …)`, whose callback sets `NoMouse` and returns `p.save()`. Return it from `views.Resources` alongside the detail option, in whatever form `Resources` uses for its options after the detail-pane change. Pass it to `ui.New` in `cmd/drydock/main.go`, and update every `Resources` caller in tests. Add a `withMouse()` opt-in to the views harness. Verify with a `saved_prefs_test.go` case: with default settings the model's `View().MouseMode` is cell motion; pressing `m` turns it off and the written file has `"input": {"mouse": false}`; a fresh harness from that file starts with the mouse off.
- [ ] 7.2 Update the README: the key table (`m` toggles the mouse, global), a short "Mouse" section (what wheel, click and drag do, Shift-drag to select text while the mouse is on, `m` to turn it off), and the remembered-settings list and settings-file example. Verify that the documented keys match `keys.Global` and that the `state.json` example matches `encode` output.

## 8. Integration checks

- [ ] 8.1 Run `go test ./...`, `go vet ./...` and the project's lint as CI runs it, and confirm they all pass and that no golden changed beyond those reviewed in 6.5 (`git status internal/ui/testdata internal/ui/views/testdata`).
- [ ] 8.2 Run drydock against a real engine at 160×40 and 100×30. Check: wheel in containers and logs (following pauses and resumes), click a row (the pane follows), click each tab, click `l logs` and `d delete` in the footer (the confirmation appears), click and drag the scrollbar in a long list and in inspect, open and exit a shell with `x` and check the mouse still works, toggle `m` and check that plain drag selects text, and restart to check the setting is kept. Record the result in the PR description.

## Workflow follow-up

- Archive the change with `/opsx:archive` after the PR is merged.

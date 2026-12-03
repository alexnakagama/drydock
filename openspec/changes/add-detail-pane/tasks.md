# Tasks

## 1. Remembered setting

- [x] 1.1 Add `HideDetail bool` to `prefs.Settings` (zero value = shown; `Defaults()` unchanged) and the positive `layout.detail` field to `fileFormat`/`encode`/`decode` (`encode` writes `!HideDetail`; `decode` sets `HideDetail` only from a present boolean field; format version stays 1). Update the exact-JSON expectations in `prefs/save_test.go` for the new `layout` group. Verify with new `load_test.go`/`save_test.go` cases: round-trip both ways, missing `layout` group reads as shown, `"detail": "yes"` reads as shown, `"detail": false` reads as hidden, and an old file with only `containers`/`images` still loads its other settings. Run `go test ./internal/prefs/...`; existing `Settings{…}` literals must pass unchanged.
- [x] 1.2 Add `HideDetail` to `views.Prefs` (`prefsFrom`, `toSettings`). Extend `resources_test.go` with a `HideDetail: true` round-trip. Verify `go test ./internal/prefs/... ./internal/ui/views/...` passes, with the existing `resources_test`/`saved_prefs_test` literals unchanged.

## 2. Key binding

- [x] 2.1 Add `keys.Global.Detail` (`v`, help `v details`). Keep it out of `switchKeys` and out of `Global.Bindings()`, so `TestSwitchHelpMatchesSwitchKeys` and `TestKindOf`'s 6-binding count hold. Add `TestDetailKeyReserved`, which checks `v` against every view keymap and the marking keys, and add `Global.Detail` to the hand-written global lists in `TestSwitchKeysReserved` and `TestMarkKeysDistinct`. Verify the new test fails when a view keymap temporarily binds `v`, and passes as committed.

## 3. Detail renderer component

- [x] 3.1 Add `components.DetailSection`, `DetailField`, `DetailValue` (plain or toned text) and `RenderDetail(secs, width, height) []string` in `internal/ui/components/detail.go`: section rule like the help overlay, muted labels padded per section, one line per value, `-` for no value, `Truncate` with `…`, blank line between sections, `+N more` last line when cut, `Clean` on all text, exactly `height` lines of `width` cells; verify with table tests in `detail_test.go` covering alignment, multi-value fields, truncation, the `+N more` count, an empty section list, height 0/1 and width below the label column
- [x] 3.2 Add a styling test for `RenderDetail`. With color, labels carry the muted style and toned values (a running glyph) carry their tone escape. With the no-color styles, the output has no SGR color escapes, and the plain text is byte-identical to the colored output with ANSI stripped. Verify it passes.

## 4. Root layout and toggle

- [x] 4.1 Add the `Detailer` interface to `internal/ui/view.go`, the `WithDetailPane(shown bool, onToggle func(bool) tea.Cmd)` option, and `detail`/`onDetail` fields on `Model`. With no option the pane is **off**, and toggling does not save. Verify it compiles and that existing `go test ./internal/ui/... ./internal/ui/views/...` passes unchanged.
- [x] 4.2 Implement the split geometry: `minListWidth`, `minPaneWidth`, `maxPaneWidth`, `paneShown()` (false on an empty stack) and `paneWidths()`. Make `contentSize()` return the list width while the pane is shown. Move `push`'s and `replace`'s `SetSize` to after the view is on the stack, keeping `SetSize` before `Init`. Add `resizeTop()` after `pop`, tab switches, the toggle and `WindowSizeMsg`. Verify with a model test using a fake `Detailer` view that records `SetSize`:
  - widths 138/139/160/200 give no pane, 98+38, 98+59 and 137+60
  - after push (Detailer over non-Detailer and the reverse), pop, replace via tab switch, toggle and resize, the top view's recorded width equals `contentSize()`
  - `replace` does not panic with the pane on
- [x] 4.3 Draw the split frame in `render()`. Give `frameTop`/`framePathTop` a right-corner parameter (existing callers pass `╮`). The top edge is `framePathTop(listWidth+2, …, "┬")` + the pane part (`EdgeLine(paneWidth+1, "", "╮", title, …)`), or a new edge-segment helper in `components/edge.go`, with its own test, if `EdgeLine` cannot take an empty left corner. Then come the list lines, the divider track, the pane lines and a plain right side, and a bottom edge with `┴`. Leave the no-pane branch untouched. Verify:
  - a test asserts every body line, both edges included, is exactly `width` cells at 139, 160 and 200 columns
  - new goldens `root_detail_140x30.golden` and `root_detail_160x30.golden`
  - the `root_80x24`, `root_100x30` and `confirm_80x24` goldens are unchanged (run the golden tests without regenerating)
- [x] 4.4 Move the scrollbar thumb onto the divider while the pane is shown; verify with a render test: 40 rows, 20 shown, pane on → thumb glyphs on the divider column and none on the right side; pane off → thumb on the right side as before
- [x] 4.5 Add a `statusInfo` kind: transient with the success TTL, muted, no glyph. Handle `v` in `handleKey`, after the overlay and input-focus checks, only when the top is a `Detailer`; otherwise pass it to the view. On `v`: flip the setting, `resizeTop()`, run `onDetail`, and, when the pane was turned on and `width < 139`, show the info status `details need a terminal at least 139 columns wide`. Verify with model tests:
  - toggle on and off at 160 columns
  - `v` with a focused filter reaches the view
  - `v` with the help overlay open does not toggle
  - `v` on a non-`Detailer` top changes nothing and calls no callback
  - the status text at 120×30, with no `✓` or `✗` glyph
  - no status at 160×11
- [x] 4.6 Add `v details` to the help overlay's `Toggles` section (after the view's own toggles, never dimmed) when the top is a `Detailer`, and not to the footer; verify with help tests for containers (`a`,`t`,`o`,`v`), volumes (Toggles holds only `v`) and logs (no `v`), and that footer output is unchanged

## 5. View details

- [x] 5.1 Containers: implement `Detail()` (Container, Compose, Network, Mounts, Usage sections per design §7, `containerGlyph` and row tones, `FormatPorts` per mapping, `humanAge` with an injectable `now`, sanitized values, Usage only while stats are shown, meter via `components.Bar` when a limit is known); networks sorted by name; verify with `containers_detail_test.go` covering a running compose container with ports, two networks (assert their sorted order) and a read-only mount, a stopped container, stats on vs off, no selection, and a label holding an escape sequence
- [x] 5.2 Images: implement `Detail()` (ID, TAGS or `<none>`, SIZE, CREATED, Used by with glyphs); verify with tests for a multi-tag image used by a running and an exited container, an unused image (`-`) and a dangling image
- [x] 5.3 Volumes: implement `Detail()` (DRIVER, SCOPE, MOUNTPOINT, CREATED parsed from RFC 3339 and passed to `humanAge` as `.Unix()`, or shown raw when it does not parse, Used by); verify with tests for an in-use volume, an unused one, and an unparsable `CreatedAt`
- [x] 5.4 Networks: implement `Detail()` (ID, DRIVER, SCOPE, INTERNAL, SUBNET/GATEWAY per IPAM config, Attached); verify with tests for a bridge network with one subnet, a network with two configs, and one without IPAM data
- [x] 5.5 Projects: implement `Detail()` from the cached `v.shown` summaries, not `snap.Projects()`: STATE, RUNNING, WORKING DIR, Services with glyph and service, and a One-off section only when one is present. Verify with tests for a partial project (running `web` plus exited `db` gives `partial`, `1/2`) and a project with a one-off container.
- [x] 5.6 Add `var _ ui.Detailer = (*xView)(nil)` assertions for the five list views and confirm logs, inspect and exec views do not implement it; verify `go vet ./...` and `go build ./...` pass

## 6. Wiring and docs

- [x] 6.1 Change `views.Resources` to return `([]ui.Resource, ui.Option)`, the option being a new `Prefs.detailOption()` method that returns `ui.WithDetailPane(!p.HideDetail, …)`, whose callback sets `HideDetail` and returns `p.save()`. In `cmd/drydock/main.go:275`, assign the two results first, then call `ui.New(res, initialResource, append(opts, detail)...)`. Update every `Resources` caller in tests. Add a `withDetailPane()` opt-in to the views harness (`harness_test.go`) that passes `e.prefs.detailOption()` to `ui.New`. Verify with a `saved_prefs_test.go` case on that harness: with default settings, the pane is drawn at 160×30; pressing `v` hides it and the written file has `"layout": {"detail": false}`; a fresh harness started from that file starts with the pane hidden.
- [x] 6.2 Update README: the key table (`v` toggle details, global, list views), the remembered-settings list and the settings-file example; verify the README's described keys match `keys.Global` and that the state.json example matches `encode` output

## 7. Integration checks

- [ ] 7.1 Run `go test ./...`, `go vet ./...` and the project's lint (as CI runs it) and confirm all pass, and that no existing golden file changed (`git status internal/ui/testdata internal/ui/views/testdata` shows only the new files)
- [ ] 7.2 Run drydock against a real engine at 160×40 and 120×40: pane present and live (start/stop a container, toggle stats), `v` hides/shows, the narrow-terminal status appears at 120, restart keeps the setting; record the result in the PR description

## Workflow follow-up

- Archive the change with `/opsx:archive` after the PR is merged.

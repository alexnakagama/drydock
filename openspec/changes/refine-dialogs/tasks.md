# Tasks

## 1. Shared edge drawing

- [x] 1.1 Move `edgeLine` and `frameTopMinTitle` from `internal/ui/render.go` to a new `internal/ui/components/edge.go` as `EdgeLine` and `EdgeMinTitle` (design §1), with the body unchanged. Update `frameTop` and `helpDialog` to call `components.EdgeLine`. Verify with `go build ./...`.
- [x] 1.2 Move `edgeLine`'s tests from `internal/ui/help_test.go` to `internal/ui/components/edge_test.go`, adjusting the names. Verify that `go test ./internal/ui/...` passes and that no golden file changes (`git status internal/ui/testdata internal/ui/views/testdata` is clean).
- [x] 1.3 Add `edgeKeys(width int, bindings ...key.Binding) string` in `components` (design §5): keycaps joined by two spaces, trailing bindings dropped until they fit `width - 6`, `""` when even the first does not fit. Verify with a table test: full keys at width 40, cancel dropped at width 30, `""` at width 10, and no key ever cut in the middle.

## 2. Styles

- [ ] 2.1 In `internal/ui/components/styles.go`, add `ConfirmBorder` (error-color foreground), `DialogNote` (muted foreground) and `DialogField` (keycap background) for both palettes. Verify with `styles_test.go` cases checking each color in dark and light.
- [ ] 2.2 Add `StyleField(in *textinput.Model)` in `internal/ui/components/text.go` (design §7): `StyleInput` plus the keycap background on the prompt, text, placeholder and cursor-text styles, focused and blurred. Verify with a test that renders a field's input and finds the keycap background on the prompt, the placeholder and typed text.

## 3. Confirmation dialog

- [ ] 3.1 Add `isItem(entry string) bool` (an entry whose cleaned text starts with two spaces) with a doc comment stating the convention (design §4). An entry that starts with `… and ` after its indent is not an item, so `bulkBody`'s `"  … and 4 more"` is drawn muted. Verify with a unit test covering `"  old  exited"` (item), `"Their volumes are kept."` (note), `" x"` (note), `""` (note), `"  … and 4 more"` (note) and `"… and 4 more"` (note).
- [ ] 3.2 Rewrite `Confirm.View` on the hand-drawn box (design §2-§5): the `⚠ confirm` label on the top edge in `ConfirmBorder`, the question in `DialogTitle` (at most 2 lines), a blank line when there is a body, the body with items plain and notes and `… and N more` in `DialogNote` (each wrapped line styled by its owning entry), and `edgeKeys(w, keys.Confirm.Yes, keys.Input.Cancel)` on the bottom edge. The question and body entries set the width as before, but the hint no longer does. Pass the question through `Clean` as now. Remove `confirmHint`. Verify that the tests from 3.3 pass.
- [ ] 3.3 Update the confirmation tests in `internal/ui/components/table_test.go` (`TestConfirm*`, around lines 247-360 and 1200-1240). In `TestConfirmViewCapsWrappedBody` the body count becomes `len(lines) - 4` (top edge, title, blank, bottom edge) and the `… and 5 more` line is at `len(lines) - 2`, no longer `len(lines) - 4`. The hint-line assertion becomes a bottom-edge check for `y`/`confirm`/`esc`/`cancel`. Add assertions that the top edge contains `⚠ confirm`, that every line is exactly the dialog width at widths 30, 40, 80 and 120, and that a 30-wide dialog shows `y confirm` without `esc`. Verify with `go test ./internal/ui/components/`.
- [ ] 3.4 Add a test that renders the prune confirmation with styles and checks that item lines carry no muted foreground and note lines do, and that the `ansi.Strip`ped body text matches the entries as given. Verify with `go test ./internal/ui/components/`.

## 4. Prompt dialog

- [ ] 4.1 Change `Prompt.inner` to count `titleWidth + 3` and the input's prompt plus placeholder, no longer the hint (design §6). Switch `NewPrompt` and `Restyle` to `StyleField`. Verify that the existing `SetMaxWidth` and scroll tests still pass.
- [ ] 4.2 Rewrite `Prompt.View` on the hand-drawn box: the title, passed through `Clean`, on the top edge in `DialogBorder`/`FrameTitle`, one content line holding the input padded to the inner width with `DialogField`, and `edgeKeys(w, keys.Input.Submit, keys.Input.Cancel)` on the bottom edge. Remove `promptHint`. Verify with a test that the pull prompt is 3 lines tall at 80 columns, its top edge starts `╭─ Pull image (anonymous) ─`, its bottom edge shows `enter`/`apply`/`esc`/`cancel`, and that at 30 columns the title ends in `…` with every line 30 cells wide.
- [ ] 4.3 Check that the prompt tests in `table_test.go` and `internal/ui/model_test.go` (placeholder cleaning, typing, Esc, Enter) still pass and update the ones that measure the old 7-line layout: `checkPromptWindow` (`len(lines) != 7` becomes 3, and the input line is `lines[1]`, not `lines[3]`) and `TestDialogsWideRunes` (`len(lines) != 7` becomes 3), both in `table_test.go`. Verify with `go test ./internal/ui/...`.

## 5. Cleanup and snapshots

- [ ] 5.1 Remove `Styles.Dialog`, `Styles.ConfirmDialog` and `Styles.DialogHint`, and update `styles_test.go:223`, which compares `DialogBorder` with `Dialog`'s border color, to compare against the palette's accent directly. Verify that `go vet ./...` and `go build ./...` report no references.
- [ ] 5.2 Add a test in `internal/ui/views` that opens each confirmation (container, image, volume and network delete, bulk delete of containers, images, volumes and networks, and the container, image, volume and network prunes) and checks that each body entry listing an item starts with two spaces and that no note does (design risk §1). Verify with `go test ./internal/ui/views/`.
- [ ] 5.3 Regenerate `internal/ui/testdata/confirm_80x24.golden` and `internal/ui/views/testdata/containers_prune_80x24.golden` with the project's golden update flag. Review the diff: only the dialog's edges, the removed hint and blank lines, and the dialog's vertical position change. Verify that `go test ./...` passes without the flag.
- [ ] 5.4 Update the doc comments that describe the old layout: `Confirm.View`, `Prompt.View`, `ui.Confirm` in `internal/ui/view.go` (which mentions `any other key cancels`, still true), and the `DialogBorder` comment in `styles.go` ("the help dialog's" becomes "the help and prompt dialogs'"). Verify with `grep -rn "confirmHint\|promptHint\|enter submit" internal/` returning nothing.

- [ ] 5.5 Update the view tests that look for the old hint text on the screen. In `internal/ui/views/containers_test.go` (`openConfirm`) and `internal/ui/views/bulk_dispatch_test.go` (the two "a dialog opened" checks), wait for or check a text that is unchanged, such as `⚠ confirm`, instead of `y confirm`, which a keycap renders as `y  confirm`. In `internal/ui/views/bulk_delete_test.go` (`TestBulkDialogWarningsShownWithLongList`), change the `local … and \d+ more y confirm` pattern to one that expects the count line to be the last body line before the dialog's bottom edge. Verify that `go test ./internal/ui/views/` passes, and that the negative checks still fail when a dialog is opened (for example by temporarily removing the filter in one case).

## 6. Integration check

- [ ] 6.1 Run `go test ./...` and `go vet ./...`, then launch drydock against a local engine at 80x24 and 30x20. Open a container delete, an image prune and the pull and create-volume prompts, and confirm that each matches the spec scenarios (labels, keycaps, item colors, field background), including with `NO_COLOR=1`.

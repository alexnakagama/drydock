# Proposal

## Why

The 2026-12-01 changes drew footer keys as keycaps and gave the help overlay its title and close keys on its border. The confirmation and text-prompt dialogs still use the older look. Their key hint is a plain grey line (`y confirm · any other key cancels`, `enter submit · esc cancel`) inside the box, with a blank padding line above it. The title is bold text inside the box. In a confirmation, the list of affected items looks the same as the notes around it. In a prompt, nothing marks where the input field is apart from the `> ` prompt. Every delete and prune goes through these dialogs, so they are the next most visible inconsistency.

## What Changes

- **Keys on the bottom edge**: both dialogs show their keys as keycaps on the bottom border, the way the help overlay shows its close keys. A confirmation shows `y confirm` and `esc cancel`. A prompt shows `enter apply` and `esc cancel`, using the same key descriptions as the command bar. The hint line inside the box and the blank line above it are removed, so a confirmation is two lines shorter. A prompt also loses its title line and the blank line below it, so it is four lines shorter (3 lines instead of 7). On a dialog too narrow for both keys, the cancel key is left out first. Key behavior does not change: in a confirmation only `y` confirms and every other key still cancels.
- **Label on the top edge**: a confirmation's top border reads `╭─ ⚠ confirm ───╮`. The `⚠` marks it as destructive even without color, and the error-colored border stays. A prompt's top border carries the prompt's title, for example `╭─ Pull image (anonymous) ───╮`, truncated with an ellipsis when it does not fit. This replaces the bold title line inside the prompt.
- **The confirmation's question stays inside**: the question (`Delete container web?`) stays as the dialog's first line, in bold, and still wraps over at most two lines. It is not moved onto the border, because an edge holds only one line, and the existing requirement that a confirmation's text is never cut off still applies.
- **Affected items stand apart**: in a confirmation body, item lines (the indented entries that list containers, images, volumes or networks, such as `  old  exited`) are drawn in the normal text color. The surrounding notes (`Their volumes are kept.`) and the `… and 3 more` count lines, including the indented one a bulk delete adds, are drawn in the muted color. The text does not change.
- **Prompt input field**: the prompt's input line is drawn on the keycap background across the dialog's full content width, so it reads as a field. Its `> ` prompt, text, placeholder and cursor keep their current colors and behavior.
- The dialogs keep their width bounds (40 to 60 cells, never wider than the terminal), their centering, and their body line cap. A prompt is now also wide enough for its title on the top edge, within those bounds.

The help overlay, the footer, key bindings and the text of every dialog's title and body do not change.

Out of scope: moving the confirmation's question onto the border, a typed API that separates items from notes (see design.md), mouse support, scrolling inside dialogs, a header brand mark, and user-configurable themes.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `tui-navigation`:
  - "Confirmation for destructive actions" adds the `⚠ confirm` label on the top edge and the keys on the bottom edge. The `y`-only rule and the error-colored border are unchanged.
  - "Dialogs fit their content" now says a prompt's title is shown on the top edge, and that a prompt is wide enough for it within the existing bounds.
  - New requirements "Dialog keys on the bottom edge", "Confirmation items stand apart from notes" and "Prompt input field" cover the rest.

"Confirmation text is never cut off" and "Help overlay" are unchanged.

## Impact

- `internal/ui/render.go`: `edgeLine` and `frameTopMinTitle` move to `internal/ui/components` (exported as `EdgeLine`), because the dialogs are rendered there. `frameTop` and `helpDialog` call the moved function.
- `internal/ui/components/prompt.go`: `Prompt.View` and `Confirm.View` draw their own box with `EdgeLine` (like `helpDialog`) instead of `Styles.Dialog`/`Styles.ConfirmDialog`. `confirmHint` and `promptHint` are replaced by keycap hints built from `keys.Confirm.Yes`, `keys.Input.Submit` and `keys.Input.Cancel`. `Prompt.inner` counts the title's width on the edge instead of the hint's.
- `internal/ui/components/text.go`: the prompt's input gets a field variant of `StyleInput` with the keycap background.
- `internal/ui/components/styles.go`: `ConfirmBorder` (error color, for the hand-drawn confirmation edges) and `DialogNote` (muted) are added, and `DialogField` (keycap background) as well. `Dialog`, `ConfirmDialog` and `DialogHint` are removed once nothing uses them.
- Tests: the dialog tests in `internal/ui/components/table_test.go` assert on the hint line, `confirmHint` and the dialogs' line counts and line positions: `TestConfirmViewCapsWrappedBody` (`len(lines) - 6`, `len(lines) - 4`, `confirmHint`), `checkPromptWindow` (7 lines, input on `lines[3]`) and `TestDialogsWideRunes` (7 lines). They need updating. `TestConfirmDialog` in `internal/ui/model_test.go` only checks the question text, so it is unaffected.
- View tests that wait for or look for the hint text `y confirm` on the screen: a keycap is drawn as ` y ` plus a space plus `confirm`, so the stripped text is `y  confirm` (two spaces) and those checks no longer match. They are `openConfirm` in `internal/ui/views/containers_test.go`, the two "a dialog opened" checks in `internal/ui/views/bulk_dispatch_test.go` (which would silently stop checking anything) and the `local … and \d+ more y confirm` pattern in `internal/ui/views/bulk_delete_test.go`.
- Golden snapshots: `internal/ui/testdata/confirm_80x24.golden` and `internal/ui/views/testdata/containers_prune_80x24.golden` are regenerated. Goldens strip styling, so only the edges and the two removed lines change.
- `ConfirmLines`/`MaxConfirmLines` and the callers that size bulk lists with them do not change. The dialogs only get shorter.
- No new dependencies.

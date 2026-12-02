# Design

## Context

See proposal.md for the motivation. The current state that shapes the approach:

- `components.Prompt.View` and `components.Confirm.View` (`internal/ui/components/prompt.go`) build their box with lipgloss styles (`Styles.Dialog`, `Styles.ConfirmDialog`: a rounded border plus 1 cell of padding, so `dialogChrome = 4`). Inside the box they draw a bold title line, a blank line, the body, a blank line and a grey hint line (`confirmHint`, `promptHint`).
- The help overlay (`helpDialog` in `internal/ui/render.go`) draws its box by hand: `edgeLine` makes the top and bottom edges, and each content line is `│ ` + fitted text + ` │`. `edgeLine` takes an already rendered right text (`rightRendered`), which it never shortens and leaves out whole when it does not fit. The help overlay uses this for its keycap close hint.
- `edgeLine` lives in package `ui`, but the dialogs live in package `components`, which `ui` imports. The dialogs cannot call it where it is.
- Confirmation bodies are `[]string` entries built by the views. By convention, entries that list affected items start with two spaces: `"  "+name+"  "+state` in container delete and prune, `containerLines` in images, `bulkBody` lines in bulk deletes, the image prune rows, and so on. Notes never start with spaces, except the count line `bulkBody` adds (`"  … and %d more"`), which is a note.
- `wrapText` wraps each entry. `ansi.Wordwrap` keeps an entry's leading spaces on its first line only.
- Golden snapshots strip styling (`ansi.Strip`), so they show only the text and box drawing.

## Goals / Non-Goals

**Goals:**
- One edge-drawing routine for the frame, the help overlay and both dialogs.
- Keep the dialog sizing rules: 40-60 cells, terminal-bounded, `MaxConfirmLines`, `ConfirmLines`. Views that size their lists with them need no changes.

**Non-Goals:**
- Changing `ui.Confirm`'s signature or any view's body text.
- Restyling the help overlay or the command bar.

## Decisions

### 1. Move `edgeLine` into `components` as `EdgeLine`

`edgeLine` and `frameTopMinTitle` move to a new `internal/ui/components/edge.go` and are exported as `EdgeLine` and `EdgeMinTitle`. The function body does not change, apart from dropping the `components.` qualifiers. `frameTop` and `helpDialog` in `render.go` call `components.EdgeLine`. `edgeLine`'s tests move with it.

*Alternative*: render the dialog in package `ui` and keep `components.Confirm` and `Prompt` as plain state. That moves a large amount of wrapping and sizing code across packages and its tests with it. Moving one pure function is the smaller change.

### 2. Hand-drawn box, same chrome width

Both dialogs build their box like `helpDialog`: `EdgeLine(w, "╭", "╮", label, "", false, border, Styles.FrameTitle)`, then each content line as `border("│") + " " + Fit(line, inner) + ansi.ResetStyle + " " + border("│")`, then `EdgeLine(w, "╰", "╯", "", keys, true, border, Styles.FrameTitle)`. Here `w = inner + dialogChrome`. The side and padding still take 4 cells, so `dialogChrome`, `dialogWidth`, `minDialogWidth` and `maxDialogWidth` stay as they are. `border` is the new `Styles.ConfirmBorder` (error color) for a confirmation and the existing `Styles.DialogBorder` (accent) for a prompt. The existing "destructive dialog stands out" scenario still holds.

*Alternative*: keep lipgloss's border and splice the edges into its output. lipgloss draws a title-less top edge, and replacing it after rendering means measuring styled text. That is fragile, and the help overlay already avoided it.

### 3. Confirmation: label on the edge, question inside

The top edge carries the fixed label `⚠ confirm`. A prompt's edge title is passed through `Clean` first, because `EdgeLine` expects plain text that is already safe. The question stays as the first content line(s) in `Styles.DialogTitle`, wrapped by `confirmTitle` (at most 2 lines). One blank line follows when there is a body. An edge holds one line and `EdgeLine` truncates, so putting the question there would break "Confirmation text is never cut off" for long names. `⚠` is U+26A0 without a variation selector, so terminals draw it in text presentation, one cell wide. `ansi.StringWidth` measures it as 1.

*Alternative considered*: derive a short verb label (`delete`, `prune`) from the question. That means parsing the views' free text, or adding a parameter to `ui.Confirm` and changing every caller, all for a label that repeats the question.

### 4. Item vs note by the two-space indent

`confirmBody` already tracks which entry each wrapped line belongs to (`owner`). An entry whose cleaned text starts with two spaces is an item, and all its lines are drawn plain (normal text color). Every other entry is drawn in the new `Styles.DialogNote` (muted), and so is the `… and N more` line. Two producers make that line: `confirmBody` itself (unindented) and `bulkBody` in `views/parallel.go` (`"  … and %d more"`, indented like an item). `isItem` therefore returns false for an entry that, after its indent, starts with `… and `. The style is applied per line after wrapping and truncation, so widths are measured on plain text. The classification is a small function, `isItem(entry string) bool`, with its own test.

*Alternative*: a typed body (`[]components.ConfirmEntry{Text, Item bool}`) through `ui.Confirm`. It is more explicit, but it changes about 13 call sites and `bulkDialogBody` for no visible difference. Every current item already follows the indent convention. The function's doc comment records the convention, and a test in `views` covers the producers (see tasks). The one indented non-item, `bulkBody`'s count line, is excluded by `isItem`.

### 5. Keys as keycaps on the bottom edge, with a fallback

A helper `edgeKeys(width int, bindings ...key.Binding) string` renders each binding's help as `FooterKey(key) + " " + FooterDesc(desc)`, joined by two spaces, the same as the footer. It drops trailing bindings until the result fits the edge's room (`width - 6`, the same room `EdgeLine` allows a rendered right text). It returns `""` when not even the first fits. The confirmation passes `keys.Confirm.Yes` and `keys.Input.Cancel`, and the prompt passes `keys.Input.Submit` and `keys.Input.Cancel`. Built from the bindings, the hint stays in sync with the keymap: the prompt now reads `enter apply`, matching the command bar, where before it read `enter submit`. Doing the fallback here rather than in `EdgeLine` keeps `EdgeLine`'s all-or-nothing contract, which the help overlay relies on.

At the 40-cell minimum, the room is 34. The confirmation keys take 25 cells and the prompt keys 27, so both fit whenever the terminal allows the minimum width.

### 6. Prompt sizing counts the edge title

`Prompt.inner` measures `max(titleWidth + 3, promptWidth + placeholderWidth)` instead of including the hint. The `+ 3` is the gap between an edge's title room and the dialog's inner width (`EdgeLine` allows a title `w - 7` cells, and `w = inner + 4`). The prompt body is one line: the input. That makes the prompt 3 lines tall (edge, field, edge), down from 7.

### 7. The input field on the keycap background

`text.go` gets `StyleField(in *textinput.Model)`. It builds on `StyleInput` and adds `Background(keycap)` to the focused and blurred text, placeholder and prompt styles, and to the cursor's text style. `Prompt` uses it (in `NewPrompt` and `Restyle`) instead of `StyleInput`. In `View`, the input's output is padded to the inner width with `Styles.DialogField` (keycap background), so the field spans the content width even when the text is short. The command bar, filter and log search keep `StyleInput`.

*Risk handled*: textinput's inner renders reset SGR between segments, so a single outer background would stop after the first reset. Setting the background on each segment style avoids this. A test checks the field's background on the rendered line (see tasks).

### 8. Remove unused styles

`Styles.Dialog`, `Styles.ConfirmDialog` and `Styles.DialogHint` are removed once nothing references them. `styles_test.go` is updated to match. `DialogTitle` stays for the confirmation's question.

## Risks / Trade-offs

- [The two-space convention is implicit; a future view could write an unindented item, or a note starting with spaces] → `isItem`'s doc comment states the rule, and a test in `views` builds each confirmation (container, image, volume and network delete, bulk delete and prune) and checks that the item lines are indented and the notes are not, apart from the count line. A mismatch only changes a line's color, never its text.
- [`⚠` may be drawn two cells wide in some terminal and font setups] → it is used only in the edge label, where `EdgeLine` gives it one cell. In such terminals the top edge would be one cell too wide and would overlap the corner. The project already accepts Unicode-only glyphs (`●`, `◐`, rounded corners) with no ASCII fallback, and U+26A0 without VS16 is text presentation in common terminals.
- [A confirmation gets 2 lines shorter and a prompt 4, which changes where they center] → this is visible only in the two goldens being regenerated. `place` centers whatever height it is given.
- [Prompt hint wording changes from `submit` to `apply`] → this follows the keymap's own help text, which the command bar already shows. No spec or README mentions `enter submit`.

## Migration Plan

None. This is a rendering-only change with no stored state. To roll back, revert the change.

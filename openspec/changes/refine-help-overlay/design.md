# Design

## Context

`helpView` (`internal/ui/render.go:776`) builds the overlay in one function. It renders a `Global` section and one view section. Each entry is `HelpKey` (or `FooterDesc` when the binding is disabled) applied to the key text, which is `Fit` to `helpKeyWidth = 10`. Marking keys are appended for `Marker` views. A `? or esc to close` line is added at the end. The whole thing goes through `st.Dialog.Render`. The function picks stacked or side by side by comparing the stacked height with `m.bodyHeight()`. `overlayView` returns the string and `render` centers it over the body with `place`, which clips.

Views report their bindings through `KeyHelp()`. These are copies with relabeled help and `SetEnabled(false)` for keys that do not apply. A disabled copy keeps its `Keys()`. List views report only their actions and `keys.Table.Filter`, never the navigation keys. `logsView` and `inspectView` report `keys.Pager` bindings. `keys.Logs.Follow` has the same keys as `keys.Table.Bottom` (`G`, `end`): the logs view lists Follow instead of Bottom.

`frameTop(width, title, pos)` already draws `╭─ title ──── pos ─╮` with truncation rules, in the `FrameBorder` and `FrameTitle` styles.

## Goals / Non-Goals

**Goals:**
- No view changes. Grouping and the extra navigation keys are decided by the root and the `keys` package, from what `KeyHelp()` already returns.
- The layout is pure functions of (sections, width, height) that can be tested without a model.
- The footer and its tests are not touched.

**Non-Goals:**
- Scrolling inside the overlay when it is clipped.
- Changing any key binding, its help text, or which bindings a view disables.

## Decisions

### D1. Classify bindings in the `keys` package by their key list

Add to `keys`:

```go
type Kind int
const (KindAction Kind = iota; KindToggle; KindNavigation)
func KindOf(b key.Binding) Kind
```

`KindOf` compares `b.Keys()` with `slices.Equal` against two package-level lists, toggles first:
- toggles: `Containers.ToggleAll`, `Containers.Stats`, `Containers.Sort`, `Images.ToggleAll`, `Logs.Follow`
- navigation: `Table.Up`, `Down`, `Top`, `Bottom`, `PageUp`, `PageDown`, `Pager.Left`, `Pager.Right`

Anything else is an action. The one collision is `Logs.Follow` and `Table.Bottom` (also `Pager.Bottom`), which share `G`/`end`. No view lists both: the logs view lists Follow, and the inspect view lists `Pager.Bottom`. Key lists cannot tell them apart, so a binding whose keys match both a toggle and a navigation binding is a toggle only when its help description is the toggle's (`follow`), and navigation otherwise. Follow is a mode (the logs breadcrumb shows `[following]`). No view relabels either binding, and a test pins both descriptions. Checking toggles first with no tie-break would put the inspect view's `G bottom` under `Toggles`, which the spec forbids.

- **Why key lists, not help text:** views relabel help (`s stop`, `o sort mem`, bulk labels), but never change keys. A disabled copy keeps its keys too.
- **Alternative considered:** an optional `KeyGroups()` interface on views. It is more explicit, but it touches all seven views and duplicates their `KeyHelp` ordering. The key-list rule covers every current binding, and a test pins it (D6).

Add `keys.ListNavigation() []key.Binding` returning `Table.Up, Down, Top, Bottom, PageUp, PageDown`, in that order.

### D2. Sections are built by the root

A `helpSection` is `{title string; entries []helpEntry}`, and a `helpEntry` is `{key, desc string; enabled bool}`, with the text already `Clean`ed. `helpSections()` returns, in order:

1. `Global`, from `keys.Global.Bindings()`, as today.
2. The view name (the capitalized last crumb, as today), holding the `KeyHelp()` bindings with `KindAction`.
3. `Toggles`, holding the `KindToggle` ones.
4. `Marking`, holding `keys.Mark` and `keys.MarkAll` (forced enabled on copies, as today) when the top view is a `Marker`.
5. `Navigation`, holding the `KindNavigation` ones from `KeyHelp()`. When the top view is a `Positioner`, it also holds every `keys.ListNavigation()` binding whose key list is not already present.

Bindings without help text are skipped, as today. Sections with no entries are dropped. Order inside a section follows `KeyHelp()`.

### D3. Rendering a column

`renderColumn(secs []helpSection) (lines []string, width int)`:

- The key column is `kw = max(StringWidth(key)) + 2` over every entry in the column, so descriptions line up across the column's sections (spec: "same cell within one column").
- An entry is the keycap (`FooterKey.Render(key)` or `HelpKeyDim.Render(key)`), then spaces up to `kw`, then one space, then the description (plain when enabled, `FooterDesc` when dimmed). The fill is outside the keycap, so the chip hugs the key, as in the footer.
- The column width is the widest of `kw + 1 + descWidth` over its entries and `3 + titleWidth + 2` over its titles (`── T ─` at minimum).
- A section title line is `HelpRule.Render("── ") + HelpSection.Render(title) + HelpRule.Render(" " + dashes)` with dashes filling to the column width.
- Sections are separated by one empty line.

### D4. Column packing

`layoutHelp(secs []helpSection, maxW, maxH int) []string` (the dialog's inner lines):

- For `n` from 1 to `len(secs)`, split the sections into at most `n` contiguous runs, minimizing the tallest run. With at most 5 sections, this tries all 2^(k-1) split points. Ties go to the split with the later breaks (left-heavier: the left columns are the fuller ones), so the result is deterministic.
- The dialog's size for a split is `sum(colWidths) + 4*(cols-1) + 4` wide (gap of `helpColumnGap = 4`, and border plus 1 cell of padding on each side) and `tallest + 2` high (top and bottom edges).
- Choose the smallest `n` whose dialog fits `maxW` × `maxH`. Otherwise choose the lowest-height split among those that fit `maxW`, with fewer columns on a tie. Otherwise use one column.
- Columns are joined with `lipgloss.JoinHorizontal(lipgloss.Top, …)`, each column padded to its width plus the gap except the last.

The caller passes `m.width` and `m.bodyHeight()`, the same bounds as today.

Estimates for the spec scenarios (containers view, running row):
- Global: 7 lines. Containers: 10. Toggles: 4. Marking: 3. Navigation: 7.
- Stacked: 35 lines, so the dialog is 37 high. It fits the 100×50 body.
- At 80×24 (21-line body), two columns `[Global, Containers] | [Toggles, Marking, Navigation]` give 18 lines (dialog 20 high), about 25 + 4 + 20 + 4 = 53 cells wide.
- The tests assert the outcome, not these numbers.

### D5. Border drawn by hand, reusing `frameTop`

`lipgloss` borders cannot carry text, so the help dialog is drawn like the content frame, with one helper:

```go
// edgeLine draws one horizontal edge, exactly width cells wide.
// left and right are its corners ("╭","╮" or "╰","╯").
// title is plain text, truncated like frameTop's title.
// right is either plain text (truncated, in the Position style)
// or, with rightRendered, pre-styled text that is never truncated or restyled
// and is left out whole when it does not fit.
func edgeLine(width int, left, right, title, rightText string, rightRendered bool, border, titleStyle lipgloss.Style) string
```

- `frameTop(width, title, pos)` becomes `edgeLine(width, "╭", "╮", title, pos, false, FrameBorder, FrameTitle)`, so the content frame's output is byte-for-byte unchanged.
- The help top edge is `edgeLine(w, "╭", "╮", "help", "", false, DialogBorder, FrameTitle)`.
- The help bottom edge is `edgeLine(w, "╰", "╯", "", closeHint, true, DialogBorder, FrameTitle)`. Here `closeHint` is `FooterKey("?") + " " + FooterKey("esc") + " " + FooterDesc("close")`, measured with `ansi.StringWidth`.
- Each inner line is `│ ` + `Fit(line, w-4)` + reset + ` │`.

The help dialog uses a new `DialogBorder` style (accent, the same color as `Dialog`'s border) for its edges. The `help` title uses `FrameTitle` (bold accent), like the frame's title. `DialogTitle` stays as it is, because the prompt and confirm dialogs share it.

Degenerate sizes: when `maxW < 4` or `maxH < 2` there is no room for a border. `helpView` then returns the bare sections, each line `Fit` to `max(maxW, 0)`, and `place` clips them as today. `Fit` and `edgeLine` are never called with a negative width. `TestTinyTerminalDoesNotPanic` (`model_test.go:960`) opens `?` at 0×0, 1×1, 10×2, 20×3 and 5×40, and must stay green.

- **Alternative considered:** keep `st.Dialog.Render` and put the hint as the last inner line. It is simpler, but it misses the "title and close hint on the border" goal and keeps the extra line.

### D6. Styles

In `styles.go`:
- Remove `HelpKey`. Use `FooterKey` for enabled keys.
- Add `HelpKeyDim`: `Foreground(muted).Padding(0, 1)`, with no background, so it is still padded without color.
- `HelpSection` becomes `Bold(true).Foreground(accent)`, with no underline.
- Add `HelpRule` (`Foreground(muted)`, for the section rules, as in the spec's "muted color") and `DialogBorder` (`Foreground(accent)`, for the help dialog's edges and sides).
- `DialogTitle` does not change.

The light palette needs no new colors.

## Risks / Trade-offs

- [A future binding shares keys with a toggle or navigation binding and lands in the wrong section] → `keys_test.go` gets a table test asserting `KindOf` for every binding of each keymap with a `Bindings()` method (Global, Table, Pager, Containers, Images, Volumes, Networks, Projects), plus `Logs.Follow`, `Logs.Search`, `Logs.Reopen`, `Mark` and `MarkAll`, listed explicitly. It also gets a test that no action binding's key list equals a toggle's or navigation binding's (with `Logs.Follow`/`Table.Bottom` the one documented exception).
- [Adding navigation keys makes list-view help taller] → Column packing absorbs it. The 80×24 scenario is tested. Below that, clipping behaves as today.
- [Hand-drawn border leaks a style into the right side] → Each inner line is `Fit` and followed by `ansi.ResetStyle` before ` │`, as the content frame does.
- [The width estimate is wrong for relabeled long descriptions, such as bulk delete labels] → Widths are measured from the actual entries every render. Nothing is hard-coded.

## Migration Plan

No data or settings change. Rollback means reverting the commits.

# Design

## Context

See proposal.md for the motivation. The bottom of the screen is drawn by three functions in `internal/ui/render.go`:

- `render` appends `statusView()` and `footerView()` as the last two lines. `baseChromeLines = 3` counts the header, the status line and the footer, and `chromeLines`, `contentSize` and `bodyHeight` are built on it.
- `statusView` returns a full-width line. While the command bar is open, that line is the command bar's input (`m.command`, sized to `m.width-2` on resize in `model.go`). Otherwise it is the error, the in-progress indicator and the success message joined by `  ·  `, or the reason the engine is unreachable.
- `footerView` picks the bindings for the mode: input keys while the command bar or a prompt is open or the top view has an input focused, `?`/`esc close` while help is open, and otherwise the view's `KeyHelp()` through `fitHints`. `fitHints` keeps everything when it fits, or else drops the global hints and appends `? more` (`moreHint`).
- `hints` renders `FooterKey` + space + `FooterDesc` for each enabled binding that has help.

The status's lifetime (`setStatus`/`armStatus`: a TTL that starts once the status is visible, held back while a task runs) is decided in `model.go`, not by rendering. This change keeps it as it is.

## Goals / Non-Goals

**Goals:**
- One footer line with a left slot and a right group, built from small pure functions that can be tested without a model.
- The rest of the render pipeline (frame, overlays, help height check) keeps working only through `chromeLines`, `contentSize` and `bodyHeight`.

**Non-Goals:**
- Changing when a status appears, how long it lasts, or its text.
- Changing which bindings a view reports or their priority order.

## Decisions

### 1. Footer layout as left slot + right group

`footerView` builds two things:

- **right group** (`[]string` of rendered hints): the input keys (`keys.Input.Submit`, `keys.Input.Cancel`) while the command bar or a prompt is open or the top view has an input focused; `?` and `esc close` while help is open; otherwise the global hints `keys.Global.Command`, `keys.Global.Help`, `keys.Global.Quit`.
- **left slot** (a string): the command bar's input while it is open; otherwise the status text, if any; otherwise the view's hints, in the normal mode only. In input and help modes the left slot is empty unless there is a status.

Line = `" " + left + padding + right + " "`. The right group is right-aligned with one trailing space, which matches the header's padding, and it is at least 2 cells from the left slot.

*Alternative considered*: keep a separate status line and only restyle the footer. That is rejected because the blank line was half of the problem.

### 2. Fitting order

A pure function `layoutFooter(width int, left leftSlot, right []hint) string` decides the fit:

1. **Status in the left slot**: if `2 (edges) + status + 2 (gap) + rightWidth <= width`, show both. Otherwise drop the right group and `Fit` the status to the full line (ellipsis only when wider than the line). This keeps a long engine error readable, which matters more than the global hints for its 15 s.
2. **View hints in the left slot**: the room is `width - 2 (edges) - rightWidth - 2 (gap)`. Keep leading view hints while they fit (as `fitHints` does today). If any was dropped, the help hint in the right group is swapped for `moreHint` (`? more`), which has the same width as `? help`, so the room does not change.
3. **Right group too wide on its own**: drop `: command`, then `q quit`, and keep `?` while it fits. Input-mode groups (`enter`, `esc`) are only two hints; drop `enter` before `esc`. In help mode, drop `esc close` before `?`. The spec states the global group's order only; these two orders are a design choice.
4. **Command bar**: it always gets `width - 2 - rightWidth - 2`. When that is below 10 cells, the right group is dropped and the input gets the full line.

Hints are kept whole or dropped; the only text that is ever cut is a status that is wider than the full line, which matches today's behavior.

*Alternative considered*: show the status beside the view hints, with the view hints dropped first. That is rejected because the status changes the left slot's width every few seconds, so hints would flicker in and out as messages come and go.

### 3. `statusView` becomes `statusText`

`statusView` stops handling the command bar and stops fitting to the width. It returns the joined status parts with no leading space, or "" when there is nothing to show. The command bar moves into the left slot logic. The function name changes so that any old caller that still expects a full line fails to compile.

### 4. Command bar width

A helper `commandWidth()` computes the left slot's width for the command-bar mode (point 4 above). Whether the bubbles v2 textinput's `SetWidth` counts its prompt and cursor is not settled. The implementation checks `ansi.StringWidth(m.command.View())` against the left room with a long input, and subtracts whatever the measurement shows. It is called on `WindowSizeMsg` in place of `m.width-2`, and again when the command bar opens. Because the keycap padding is part of the style, its width does not depend on the palette, so the width does not have to be recomputed on `BackgroundColorMsg`.

### 5. Keycap style

- Add `keycap color.Color` to `palette`: dark `238`, light `252`. That is 3 steps from the header bar (`235`/`255`) on the grey ramp and far from the selection (`24`/`153`). One step (237/254) was too faint to read as a chip on the light palette.
- `FooterKey` becomes `Bold(true).Foreground(p.accent).Background(p.keycap).Padding(0, 1)`. `FooterDesc` is unchanged.
- `hints` keeps the shape `FooterKey.Render(key) + " " + FooterDesc.Render(desc)`. The hint separator `hintSep` stays two spaces. Each hint grows by 2 cells.
- The help overlay reuses `FooterDesc` for dimmed rows but does not use `FooterKey`, so it does not change.

*Alternative considered*: brackets (`[l]`) instead of a background. That is rejected because it adds noise in color mode. The padding alone already reads as a chip without color.

### 6. Chrome arithmetic

`baseChromeLines` becomes 2 (header and footer line). `render` appends only `footerView()` after the body. On a terminal shorter than the chrome, `lines[:min(len, height)]` still shows the header first. Nothing else reads the line count directly. `bodyHeight` and the help overlay's side-by-side check use `contentSize`, so they pick up the extra line on their own.

## Risks / Trade-offs

- [A status hides the view's hints for up to 15 s after an error] → The global `? help` stays visible in the common case, and the status expires on its own. While a task runs, the hints are hidden for its whole duration. This is accepted: actions on the same rows are usually not useful mid-pull, and `?` still lists every key.
- [Keycaps make each hint 2 cells wider, so fewer view hints fit] → `? more` signals the drop, and the global group no longer disappears. At 100 columns the containers view keeps its top 4–5 hints.
- [Long tasks combined with errors, such as `✗ … · ⠋ pulling … (+2 more)`, are more likely to push out the global hints] → This is by design (Decision 2.1). The status wins.
- [Golden churn: every snapshot changes] → Regenerate them in one task, and review the diff on a small sample (root 80x24, containers 100x10, logs 80x12) before accepting the rest.
- [Disconnected engine: the reason shows in the status area for as long as the engine is down, hiding view hints] → This matches the old status line's precedence. Most actions fail while disconnected anyway.

## Migration Plan

This is a UI-only change, with no saved state or flags. A rollback is a revert of the commit.

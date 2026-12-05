# Design

## Context

See proposal.md for why the menu is needed. Most of what it needs is already in the code:

- **Views report their applicable actions.** `View.KeyHelp()` returns copies of a view's bindings in priority order. Bindings that do not apply are disabled. State-dependent ones are relabelled (`stop` or `start`, `sort mem`), and bulk keys are relabelled while listed rows are marked (`bulkHint`, `bulkDeleteHint`). The footer draws exactly these through `hintSlot`, and `helpSections` sorts them with `keys.KindOf` into actions, toggles and navigation.
- **A hint can already be turned into a key press.** Footer clicks call `clickFooter`, which builds `keyPress(bindingKey(b))` and passes it to `handleKey`. `TestKeyPressCoversEveryBinding` guarantees that `keyPress` can build every bound key.
- **Overlays are an enum.** `overlayNone`, `overlayCommand`, `overlayHelp`, `overlayConfirm` and `overlayPrompt` are routed by `handleKey`, which calls `handleOverlayKey` while one is open, and are drawn by `overlayView`, which `render` centres over the body with `place`. `canOpenDialog` and `canChangeStack` refuse while any overlay is open, so the stack and the top view cannot change under one.
- **Dialogs share a frame.** `components.Confirm` and `components.Prompt` draw through `dialogBox` and `EdgeLine`, with keys on the bottom edge drawn by `edgeKeys`.
- **The mouse is routed by geometry.** `handleMouse` hit-tests against `m.screen()`, the same geometry `render` uses. `mouseBlocked()` makes every region except the footer inert while an overlay is open or an input is focused, and `click` ignores every button except the left one.
- **Global keys are reserved.** `keys.Global.Mouse` and `keys.Global.Detail` are reserved by tests (`TestMouseKeyReserved` and friends) that check them against every view keymap. `.` is bound nowhere today.

## Goals / Non-Goals

**Goals:**
- One source of truth for what applies. The menu reads `KeyHelp()`, so it can never disagree with the footer or the help overlay, and views need no new code.
- Running an entry is exactly a key press, so every existing rule applies unchanged: confirmations, `Foreground`, origin tagging, and bulk dispatch.
- The menu's hit area comes from the same arithmetic that places it on screen.

**Non-Goals:**
- A per-view menu API, menu-only actions, or icons.
- Anchoring the menu at the pointer or the row.

## Decisions

### 1. Entries are derived, not stored

`m.menuEntries()` calls `m.top().KeyHelp()` and keeps each binding that is enabled, has help text, and whose `keys.KindOf` is `KindAction` or `KindToggle`, in `KeyHelp` order. That is the footer's filter (`hint` returns "" for a disabled binding or one without help), restricted to the two kinds the help overlay calls actions and toggles. Each entry is `{key: bindingKey(b), keycap: h.Key, desc: h.Desc}`, all cleaned.

The model stores `menuOf uint64` (the id of the view the menu was opened on), `menuCursor int`, `menuKey string` (the key of the entry under the cursor) and `menuFirst int` (the first entry of the scroll window, decision 4). Entries are recomputed whenever they are used, never cached. That is how the menu stays live (spec "Menu stays live").

All of the menu's state is updated in `Update`, never in `View()`. `syncMenu()` runs at the end of `Update` for every message while the menu is open, and again inside each menu key or mouse handler before it acts. It closes the menu when `topID() != menuOf`. Otherwise it recomputes the entries, puts the cursor back on the index of `menuKey` if that key is still listed (or clamps the old index into range and updates `menuKey`), and recomputes `menuFirst` with `components.MenuWindow` (decision 4). `View()` and `menuRect()` only read these fields, so rendering stays free of side effects, and hit-testing always uses the window the last frame drew.

*Alternative considered:* snapshotting the entries when the menu opens. That is simpler, but a container that stops while the menu is open would still offer `stop`, and running it would do something other than the label says. Rejected.

*Alternative considered:* a new optional `Actioner` interface for views. That is more control (ordering, separators, destructive flags) at the cost of touching every view and duplicating `KeyHelp`'s state logic. Rejected for this change; it can be added later without changing the spec.

### 2. Running an entry goes through `handleKey`

`runMenuEntry(e)` closes the menu (`overlay = overlayNone`, cursor reset), then returns `m.handleKey(keyPress(e.key))`. Because the overlay is already closed, the press goes through the normal path: the focused-input check (none), the global keys, then the top view. View keys never collide with global keys (reserved by tests), so the press always reaches the view. A destructive action returns `ui.Confirm`, whose `confirmMsg` passes `canOpenDialog` because no overlay is open any more.

Direct key runs (spec "Running an entry") are matched in `handleMenuKey` after the menu's own keys: Ctrl+C has already been handled by `handleKey`, then come up/down/top/bottom (`keys.Table.Up`, `Down`, `Top`, `Bottom`, which already carry `k`, `j`, `g`, `home`, `G` and `end`), Enter (`keys.Input.Submit`), and close (`keys.Global.Back`, `keys.Global.Menu`). Only then is the press compared, by `String()`, with each entry's `key`. Comparing strings, not `key.Matches` against the binding, is deliberate. An entry is runnable by its first key only, the one shown on its keycap, so an entry whose binding also carries a menu key (`Logs.Follow` with `G`, `end`) is never run by accident. Since `Logs.Follow`'s first key is `G`, it is only runnable through the cursor, which is what the spec's "Entry key used by the menu" scenario pins.

*Alternative considered:* calling the view's action directly. That would need a table from binding to function in every view. Rejected for the same reason as footer clicks in the mouse change.

### 3. Opening

`handleKey` matches `keys.Global.Menu` right after `keys.Global.Mouse`, so after the overlay and focused-input checks. If `menuEntries()` is empty, it sets the `statusInfo` message `no actions here`. Otherwise it sets `overlay = overlayMenu`, `menuCursor = 0` and `menuKey = entries[0].key`. It also records `menuOf = topID()`. Most stack changes are refused while an overlay is open (`canChangeStack`, `canOpenDialog`, and tab and command keys go to the overlay), but `pushMsg` checks only `fromTop` (`model.go`, `case pushMsg`). So a push already in flight, such as `l` followed quickly by `.`, can land while the menu is open. `syncMenu` then closes the menu (decision 1) instead of offering the new view's actions under the old title. `pushMsg`'s guard is deliberately left alone: tightening it would change when in-flight pushes are dropped under the existing dialogs. Asynchronous results still reach views through `broadcast`, which is exactly what keeps the entries live.

### 4. `components.Menu`

Free functions next to `Confirm` and `Prompt`, with no component state, because all state lives in the model (decision 1):

```go
type MenuEntry struct{ Key, Keycap, Desc string }
// MenuWindow returns the first entry to show so that cursor is visible in
// a window of rows entries (at least 1), scrolling minimally from first.
func MenuWindow(n, cursor, first, rows int) int
// MenuRows is how many entry lines a menu gets inside maxH lines: maxH-2,
// but at least 1.
func MenuRows(maxH int) int
func MenuView(title string, entries []MenuEntry, cursor, first, maxW int, rows int) string
```

It draws through `dialogBox`, with `EdgeLine` edges in `Styles.DialogBorder`. The title is shortened by `EdgeLine`. The bottom edge is `edgeKeys(w, runKey, keys.Input.Cancel)`, where `runKey` is a copy of `keys.Input.Submit` relabelled `run` and `Cancel` relabelled `close`. `edgeKeys` already drops the second key first. Each line is the gutter (the table's `selectionMarker` in `Styles.SelectionMarker` on the cursor line, a space elsewhere), the description, padding, and the keycap in `Styles.FooterKey`, right-aligned to a shared column. The cursor line uses `Styles.TableSelected`. The menu computes its own width and does not use `dialogWidth`, whose 40-cell minimum would make a three-entry menu much wider than its content. The total width is `min(max(entryW + dialogChrome, keysW + 6), 60, maxW)`. Here `entryW` is gutter + widest description + a 2-cell gap + widest keycap. `keysW` is the width of `enter run` and `esc close` joined (24 cells, since `FooterKey` pads each keycap by one cell), and 6 is the corners plus the dashes `edgeKeys` reserves. The title never widens the menu; `EdgeLine` shortens it. A description is shortened with an ellipsis before a keycap is ever cut. `MenuView` shows `rows` entries starting at `first`. Because `MenuRows` never returns less than 1, a body under 3 lines still shows the cursor's entry and lets `place` clip the border. An empty entry list draws one muted `no actions` line.

### 5. Shared placement for drawing and clicks

`place` currently computes the dialog offset inline. That arithmetic is extracted into `placeOffset(width, height, dw, dh) (x, y int)`, which `place` calls. `screen` gains `bodyRect rect`; its existing `body` field is the `bodyKind` that `render` switches on, and it stays. `bodyRect` is the lines `render` places dialogs over. It is `m.width` wide and `bodyHeight()` tall, and starts at `content.y - 1` for the frame, pane and rule bodies, or at `content.y` for a bare body. `m.menuRect()` renders the menu with the stored `menuCursor` and `menuFirst` (cheap, at most a dozen lines), measures it, and returns `rect{bodyRect.x + x, bodyRect.y + y, dw, dh}` clipped to `bodyRect`. An entry's line is `menuRect.y + 1 + (i - menuFirst)`. Because `render` and `menuRect` both go through `placeOffset` and the same `MenuView` call, a click can never be tested against a menu drawn somewhere else.

### 6. Mouse

`handleMouse` changes in `click` and `wheel`:

- **Menu open** (checked before `mouseBlocked`), following the spec's rule that footer hints respond to the left button only:
  - A left press on a footer *hit* goes to `clickFooter`.
  - A left press inside `menuRect` on an entry line runs that entry; a press on the menu's border or edges does nothing.
  - Every other press closes the menu. That covers any right press, a left press outside the menu, and a left press on the footer line where no hit is drawn (gaps, status).
  - A wheel step inside `menuRect` moves the cursor by one without wrapping, then updates `menuFirst`; wheel steps elsewhere do nothing.
- **Right press, menu closed**: if `mouseBlocked()` is false, the press is inside `content`, and the top view is a `LineClicker` whose `ClickLine` lands on a row, open the menu as `.` would. `ClickLine` returns whether the selection *changed*, not whether a row is there, so a right-click on the already-selected row would look like a miss. `LineClicker` is therefore extended with `RowAt(y int) bool`, implemented by the five list views through the existing `Table.RowAtLine`, and the root calls `RowAt` first and `ClickLine` second. Middle and other buttons still do nothing.

*Alternative considered:* changing `ClickLine` to return whether a row was hit. That changes the existing contract and its tests. A separate method is smaller and clearer.

### 7. Footer and help

`globalGroup` lists its hints in the order `: command`, `. actions`, `? help`, `q quit`, adding `hintRank{b: keys.Global.Menu, drop: 2}`. `? help` moves to `drop: 3`, so the order of leaving out is `: command` (0), `q quit` (1), `. actions` (2), then `? help` (3). The drop ranks are only an order, so renumbering is safe. `footerLayout` gets a case for `overlayMenu` that uses a right group of `enter run` and `esc close`, built from the same relabelled copies the menu's bottom edge uses, with no view hints. That case is the first in the `switch`, before the `InputFocused` case, so the menu's keys are shown even if a view with a focused input arrived on top in the instant before `syncMenu` closes the menu. `keys.Global.Bindings()` returns `Command, SwitchHelp, Help, Menu, Mouse, Back, Quit, ForceQuit`, which puts `.` between `?` and `m` in the help overlay's Global section.

## Risks / Trade-offs

- **[The footer loses 13 cells for view hints at every width (the 11-cell hint plus a 2-cell separator).]** → Accepted: the menu exists precisely so that hints the footer drops stay reachable, and `? more` still signals that some were dropped. At 60 columns at least the first container hint (`l logs`) still fits; a test pins it.
- **[Every root golden changes in its footer line.]** → They are regenerated once, and the reviewer checks that the diff touches only the footer line (`git diff --word-diff` on the goldens).
- **[`KindOf` decides what is listed, so a future binding misclassified as navigation would vanish from the menu.]** → The same misclassification would already put it in the wrong help section. A test asserts the exact menu entries for each view in a few states.
- **[Recomputing entries on every render calls `KeyHelp()` one more time per frame.]** → `KeyHelp()` is already called on every render for the footer, and is cheap by contract.
- **[A label can be stale for one frame. Enter or a click acts on the state at the moment of the event, so a container that exits between the last frame and the press makes `stop` run as `start`.]** → This is the same race a direct key press has against the footer, and the window is one frame (the store's next snapshot redraws the menu). Running an entry is always exactly its key press. The menu never promises more than the keyboard does.
- **[While rows are marked, non-bulk entries (`logs`, `inspect`, `shell`) still act on the selected row.]** → The title names both the selected row and the mark count (`web · 3 marked`), and the bulk entries carry their counts (`delete 3`), so each entry's target is visible.
- **[A view's action could open something that fails because the menu closed first.]** → No: closing the menu only changes overlay state; the press then sees exactly the state a direct key press would.

## Migration Plan

No data or settings change. Rollback is reverting the change; `.` was unbound before.

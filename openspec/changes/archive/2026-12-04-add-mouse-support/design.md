# Design

## Context

The root model (`internal/ui`) owns the screen. `render()` stacks the header, the optional tab strip, the body (the frame, the frame split by the detail pane, a rule, or bare content), and the footer line, then cuts the result to the terminal's height. The geometry is spread across small helpers: `showTabs`, `showFrame`, `showRule`, `chromeLines`, `contentSizeFor`, `paneShownFor`, `paneWidths` and `scrollWindow`. `tabsView` and `layoutFooter` decide which tab labels and footer hints fit, but they only return strings.

Keys are routed by `handleKey`: Ctrl+C first, then an open overlay, then a focused input, then the global keys (`v`, `:`, `?`, `q`, `esc`, tab switching), then the top view. Non-key messages that the root does not recognise are broadcast to every view on the stack. A mouse message would therefore reach every view today if it were enabled. It is not enabled: `View()` sets `AltScreen` and leaves `MouseMode` at its zero value, `MouseModeNone`.

Bubble Tea v2 (`charm.land/bubbletea/v2` v2.1.2) reports `MouseClickMsg`, `MouseReleaseMsg`, `MouseMotionMsg` and `MouseWheelMsg`, each with zero-based `X`, `Y` and `Button`. `MouseModeCellMotion` asks for presses, releases, wheel steps and motion while a button is held. That is exactly what the spec asks for. Bubble Tea turns mouse reporting off before `tea.ExecProcess` hands the terminal to a shell and on again after, so the `x` shell needs no extra work.

Views do not react to selection changes: moving the cursor changes `Table` state only, and `KeyHelp`, `Detail` and `Position` read that state at render time. Selecting a row by any route therefore needs no notification. The one view with a rule tied to scrolling is the logs view: after any pager movement it sets `follow = pager.AtBottom()`.

## Goals / Non-Goals

**Goals:**
- One description of the screen's geometry, used by both drawing and hit-testing, so a click can never land on a region drawn somewhere else.
- A mouse action that has a key equivalent runs through the same code as the key: the same view method, or the same `handleKey` routing.
- No change to any rendered byte. Every existing golden stays as it is.

**Non-Goals:**
- Hover state, double-click timing, or any per-region styling for the mouse.
- Mouse support inside dialogs or the detail pane.

## Decisions

### 1. A `screen` geometry value, shared by `render` and hit-testing

A new unexported `screen` struct is computed by `m.screen()` from the model's state. It holds, as absolute zero-based cells: the tab strip's line (or -1), the content area's rectangle (`x, y, w, h`), the scroll track's column and its line range (or none, when no frame is drawn), the detail pane's rectangle (or none), and the footer's line. Lines at or beyond `m.height` are reported as absent, because `render` cuts them.

`render` is changed to take its offsets from `screen` where it currently re-derives them. The output stays byte-identical, and the existing goldens prove that. Hit-testing reads the same struct.

*Alternative considered:* recording hit regions while rendering into fields of the model. `View()` would then mutate state, and a click arriving before the next frame after a resize would be tested against the previous frame's regions. Rejected: computing the geometry on demand from the same state that `render` uses has neither problem, and it is cheap.

### 2. Tabs and footer hints report their cells

`tabLabels` is split so that the rendered pills and each pill's width are available. A new `m.tabHits()` returns, for each tab that is at least partly visible after `tabsView` fits the strip, the cell range it occupies on the tab line and its resource index. It accounts for the leading space, the one-space joins, the short-label fallback, and the cut made by `Fit`, which can leave a pill partly visible. A partly visible pill counts for the cells it shows.

`layoutFooter` returns a slice of `footerHit{x0, x1 int; key string}` alongside the line, one per hint it actually draws. The status and the command bar's input produce no hits. To make this possible, `footerHint` and the left part's view hints carry the key string they stand for: the binding's first key from `Keys()`, not its help label, because labels like `1-5/tab` or `↑/k` are not keys. `footerView` becomes a thin wrapper over a `footerLayout()` that returns both, so drawing and hit-testing cannot disagree.

### 3. Footer clicks become key presses

A click on a footer hit builds a `tea.KeyPressMsg` for the hit's key string and passes it to `handleKey`, unchanged. Every rule then applies for free: an open overlay gets the key first, a focused input types it, a destructive action opens its confirmation, and a dimmed or hidden action is not in the footer at all.

`keyPress(s string) tea.KeyPressMsg` maps the key strings drydock binds (single printable runes, `enter`, `esc`, `tab`, `shift+tab`, `space`, `up`, `down`, `left`, `right`, `home`, `end`, `pgup`, `pgdown`, and `ctrl+<letter>`) to a message whose `String()` equals `s`. That equality is what `key.Matches` compares. A table test walks every binding of every keymap with a `Bindings()` method, plus the bindings shown only in the footer (`Input.Submit`, `Input.Cancel`), and asserts that `keyPress(k).String() == k` for each of their keys. A binding added later with an unsupported key therefore fails the test, not the user's click.

*Alternative considered:* calling the action directly through a table from binding to function. That duplicates the dispatch in every view's `handleKey`. Rejected.

### 4. Three optional view interfaces

Following `Positioner`, `Windower`, `Scroller` and `Detailer`:

```go
// Wheeler scrolls by wheel steps: dy rows or lines (positive is down),
// dx horizontal steps (positive is right).
type Wheeler interface{ Wheel(dy, dx int) }

// LineClicker selects whatever the view draws on content line y (0-based
// within the view's area). It reports whether the selection changed.
type LineClicker interface{ ClickLine(y int) bool }

// Seeker scrolls to fraction f in [0, 1] of its scroll range: 0 shows the
// first line, 1 the last. A list selects the row at that point.
type Seeker interface{ Seek(f float64) }
```

`components.Table` gains `Wheel(dy)` (a `move(dy)`), `RowAtLine(y) (int, bool)` and `SelectIndex(i)`, and `Seek(f)`. `RowAtLine` maps line 0 to the column header, lines 1 to `bodyHeight()` to `offset+y-1` when that row exists, and the filter input line to none. `Seek` selects the row `round(f × (listed − 1))` and lets `clampOffset` scroll. `components.Pager` gains `Wheel(dy, dx)`, which scrolls by `3×dy` lines and `dx×horizontalStep` columns with clamping, and `Seek(f)`, which sets `top = round(f × maxTop)`.

The five list views implement all three interfaces by delegating to their table, and refuse while their filter input is focused (the root already checks this; the guard is cheap). The inspect view implements `Wheeler` and `Seeker`. The logs view implements both and, after each, applies its existing rule `follow = pager.AtBottom()`. The logs view's search input line is not part of the pager, so clicks there are ignored by having no `LineClicker`.

*Alternative considered:* translating wheel steps into synthetic up and down key presses. That needs no view code, but a pager would scroll one line per step, while the spec asks for three. Three key presses per step would also pass three times through view routing that may change, for example a future key that consumes `down`. Rejected in favor of explicit, separately tested methods.

*Alternative considered:* a single `Mouse(msg)` method on views. Each view would then redo hit-testing against its own layout. Rejected, because the root owns the geometry.

### 5. Routing in the root

`Update` gains a `tea.MouseMsg` case, handled by `handleMouse`. It never reaches `broadcast`.

1. If the mouse is off, ignore the message. This guards against events already queued when it was turned off.
2. `MouseReleaseMsg` ends a drag and returns.
3. `MouseMotionMsg`: while dragging with the left button, seek the top view to the pointer's line, clamped to the track (decision 6). Otherwise ignore it.
4. Footer line: a left press on a footer hit runs decision 3. Anything else on the footer is ignored. This is the only region checked while an overlay is open or an input is focused.
5. If an overlay is open or `top().InputFocused()`, ignore the message.
6. `MouseWheelMsg` inside the content rectangle goes to a `Wheeler` top view. Up and down give `dy` ±1, left and right give `dx` ±1.
7. A left `MouseClickMsg` on a tab hit calls `switchTab(i)`. On the scroll track, while `scrollWindow()` reports a thumb, it starts a drag and seeks. Inside the content rectangle it calls `ClickLine(y − content.y)` on a `LineClicker`. Anywhere else it does nothing.
8. Buttons other than left, and wheel steps outside the content rectangle, are ignored.

The content rectangle excludes the detail pane, so the pane gets neither wheel steps nor clicks.

### 6. Track position to fraction

For a press or drag on track line `n` (0-based, clamped to `[0, h−1]`, where `h` is the track's height), the root seeks to `f = n / (h − 1)`, or 0 when `h` is 1. The ends of the track then map to the first and last line, as the spec's scenarios require. The thumb drawn afterwards is computed by the existing `thumb()` from the new window, so it lands where `thumb()`'s own rounding puts it. The design does not try to make the thumb's top match the pointer exactly.

*Alternative considered:* grabbing the thumb at the point clicked and moving it by relative offsets, as GUI scrollbars do. That is more state for a one-column track, where it is barely noticeable. Rejected.

### 7. The `m` toggle and its setting

`keys.Global.Mouse` binds `m` with help `mouse`. It is added to `Global.Bindings()` after `?`, so the help overlay lists it under `Global`. The footer's `globalGroup` is unchanged, so the footer does not show it. The key is checked in `handleKey` beside `v`, after the overlay and input checks, so a focused input still types `m`. The reserved-keys test gains `m`, so no view can bind it.

`ui.WithMouse(on bool, onToggle func(bool) tea.Cmd)` mirrors `WithDetailPane`. `toggleMouse` flips `m.mouse`, ends any drag, runs `onToggle` (the save), and sets a `statusInfo` message: `mouse on` or `mouse off: drag selects text`. `View()` sets `v.MouseMode = tea.MouseModeCellMotion` while `m.mouse` is true.

In `internal/prefs`, `Settings.NoMouse` is inverted so that the zero value means "on", as `HideDetail` does. The file gains a group `"input": {"mouse": true}` written with every save, and read the same way `layout.detail` is read: a missing group or a non-boolean value gives the default. The format version stays 1. Older versions ignore the unknown key, and their files read as "on". `views.Prefs` and `Resources` gain the field and the option, wired in `cmd/drydock` like the detail pane.

*Alternative considered:* starting with the mouse off to keep plain terminal selection by default. Rejected: clicking and scrolling are what the change is for, the toggle is one key and is remembered, and most terminals still select text with Shift held while an application captures the mouse. The README documents both.

## Risks / Trade-offs

- [Capturing the mouse breaks the plain drag-to-select that users rely on to copy container IDs] → Shift-drag selects in most terminals, `m` turns capture off and the choice is remembered, and the README and the toggle's status message say so.
- [Geometry drift: a later layout change moves something on screen without updating hit-testing] → Decision 1 makes `render` read the same `screen` value. Tests click the centre of every region in the 80-, 100-, 140- and 160-column layouts used by the goldens and check the outcome. One test also asserts that every footer hit's cells hold that hint's rendered text.
- [`keyPress` cannot express a future key, so its footer hint would do nothing when clicked] → The table test over all keymaps fails as soon as such a binding is added.
- [Terminals that send several wheel events per notch make the list move several rows] → Accepted: the same terminals scroll other TUIs the same way, and one row per event keeps the behavior predictable.
- [A drag that ends outside the terminal never delivers a release] → The next press, a key-free toggle, or turning the mouse off resets the drag state. A motion event with no button held also ends it.
- [Clicking `q quit` in the footer quits without a confirmation] → This matches pressing `q`, which also needs no confirmation. The spec makes footer clicks identical to keys on purpose.

## Migration Plan

No migration is needed. The settings file stays at format version 1. A file without `input` reads as "mouse on", and older drydock versions ignore the new key. Rolling back to an older binary drops mouse support and keeps every other setting.

## Open Questions

- The exact wording of the two status messages can be adjusted during implementation without changing the spec, which only requires that they name the new state.

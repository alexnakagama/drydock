# Proposal

## Why

drydock can only be used from the keyboard. Its chrome now looks like it can be clicked: tabs are drawn as pills, footer hints as keycaps, and the frame has a scrollbar thumb. Rows are drawn with a selection bar. Clicking any of them does nothing, and turning the mouse wheel over a list does nothing either. Six earlier changes left mouse interaction out of scope, including click targets for keycaps and mouse use of the scrollbar. With the look settled, it is the largest interaction gap left.

## What Changes

- **Mouse reporting on by default**: drydock asks the terminal for mouse clicks, button motion and wheel events. A terminal that does not report the mouse keeps working as it does now.
- **Wheel scrolling**: over the content area, the wheel moves the selection in list views (containers, images, volumes, projects, networks), one row per wheel step. In the logs and inspect views it scrolls the output by three lines per step, and horizontal wheel steps scroll sideways. In the logs view, scrolling up pauses following and scrolling back to the newest line resumes it, exactly as the arrow keys do.
- **Click a row to select it**: a left click on a list row selects that row, and the detail pane follows. Clicks on the column header, the filter input, the empty-list message or blank lines below the rows do nothing.
- **Click a tab to switch**: a left click on a tab pill switches to that resource, as its number key does, including doing nothing when it is already the only view.
- **Click a footer hint to run it**: a left click on a footer hint, its keycap or its description, acts exactly like pressing its key. A destructive action still opens its confirmation, and the confirmation's own keys are still needed to proceed.
- **Click or drag the scrollbar**: a left press on the frame's scroll track, or on the divider while the detail pane is shown, jumps the list or the output to that point. Dragging with the button held keeps moving it until the button is released.
- **Mouse follows keyboard rules**: while an overlay (command bar, help, confirmation, prompt) is open or a text input is focused, clicks and wheel steps in the body and on tabs do nothing, as the global keys do. Footer hint clicks still act as their key presses and go through the same routing.
- **`m` toggles the mouse**: a new global key, active in every view, turns mouse reporting off and on. While it is off, the terminal's own text selection works without a modifier. Each toggle shows a short informational status message. `m` is listed in the help overlay's `Global` section and is not shown in the footer.
- **Remembered across runs**: whether the mouse is on is saved with the other remembered settings. It defaults to on.
- Key bindings, the layout, colors, dialogs, and every golden snapshot of a rendered screen stay as they are.

Out of scope: right- and middle-button actions, context menus, double-click to open or drill down, clicking inside dialogs (the confirmation's and the help overlay's bodies and edges), clicking breadcrumbs, scrolling or clicking the detail pane, marking or selecting a range by dragging, resizing the detail pane, hover effects, scrolling inside the help overlay (it does not scroll), and a command-line flag for the mouse.

## Capabilities

### New Capabilities
- `mouse-input`: what mouse events drydock asks the terminal for; what a wheel step, a left click and a drag do over each part of the screen; when the mouse is ignored; and the `m` toggle.

### Modified Capabilities
- `saved-preferences`: whether the mouse is on becomes a remembered setting, with "on" as its default.

## Impact

- `internal/ui`: the root sets the view's mouse mode, routes mouse messages by screen region (content, scroll track, tabs, footer), translates wheel steps into the top view's scroll keys, and turns footer clicks into the clicked hint's key press. `render.go` exposes the geometry it already computes: the content area's origin, the scroll track's column, each tab's cells and each footer hint's cells. Two new optional view interfaces cover selecting the row at a content line and seeking to a point of the scroll range.
- `internal/ui/components`: `Table` gains selecting the row drawn on a given body line and seeking to a fraction of the rows. `Pager` gains seeking to a fraction of the lines.
- `internal/ui/views`: the five list views, the logs view and the inspect view implement the two new interfaces by delegating to their table or pager. The logs view keeps its follow rule when seeking. `Prefs` gains the mouse setting, and `Resources` also returns the option that wires the toggle into the root.
- `internal/ui/keys`: a new global `m` binding, reserved so no view can bind it, and listed in `Global.Bindings()`.
- `internal/prefs`: `Settings` gains `NoMouse`, so the zero value means "on". The file gains an `input.mouse` field under the same format version 1: older drydock versions ignore it, and a file without it reads as the default.
- `cmd/drydock`: passes the new option to `ui.New`.
- No new dependency: Bubble Tea v2 already reports click, release, motion and wheel messages, and `tea.View.MouseMode` turns them on.
- README: the key table, and a note on text selection while the mouse is on (most terminals select with Shift held) or off (`m`).

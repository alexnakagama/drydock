# Proposal

## Why

Every action in drydock is a single key you have to remember. The footer is supposed to help, but it trims view hints to fit the width ("Footer hints fit the terminal width"), so at 80 columns, or with the detail pane open, some actions never appear in it. The only other way to find them is the help overlay, which lists every key for reading but cannot run any of them. Users need a way to see, and run, what applies to the selected row without memorizing keys. The pieces this needs are already in place: views report their applicable actions with state-aware labels in `KeyHelp`, the root already turns a hint into a key press for footer clicks, and dialogs and mouse routing are settled.

## What Changes

- **Action menu**: a new global key, `.`, opens a small menu dialog over the body listing the actions that apply now in the top view. These are the same entries, with the same labels, that the footer would show for the view's action and toggle keys if it had unlimited room: disabled entries are left out, and the state labels (`stop` or `start`, `pause` or `unpause`, `sort mem`) and the bulk labels (`delete 3`) carry over. Each entry shows its key as a keycap, so the menu also teaches the shortcuts.
- **Menu title**: the top edge names what the actions apply to. In a list view that is the selected row's name, with ` · N marked` added while listed rows are marked, since bulk entries act on the marks and the others on the selected row. In a view with no rows (logs) it is the view's name. The bottom edge carries `enter run` and `esc close` as keycaps, like the other dialogs.
- **Menu keys**: `↑`/`k` and `↓`/`j` move the cursor (wrapping at the ends), `g`/`home` and `G`/`end` jump to the first and last entry, Enter runs the entry under the cursor, Esc or `.` closes the menu, and Ctrl+C quits. Pressing the key of an entry runs that entry directly, unless the menu uses that key itself. Other keys do nothing, and the menu stays open.
- **Running an entry presses its key**: the menu closes, then the entry's key is pressed through the same routing as a keyboard press. So a destructive action still opens its confirmation, `l` opens logs, and `/` focuses the filter. Running an entry behaves exactly like pressing its key.
- **Live entries**: if another view lands on top while the menu is open, the menu closes. Otherwise the list follows the view's state (a container that stops while the menu is open turns `stop` into `start`). The cursor stays on the same key when that key is still listed. When nothing applies any more, the menu shows a muted `no actions` line, and Enter does nothing.
- **Nothing to show**: pressing `.` in a view with no applicable action (inspect, or a list with no row selected and no action that needs none) opens no menu. The status area shows a short informational `no actions here`.
- **Mouse**: right-clicking a list row selects it and opens the menu for it. A left click on a menu entry runs it. The wheel over the menu moves its cursor. Any other press closes the menu without acting on what is under it, except a left click on a footer hint, which still acts as that hint's key press.
- **Discoverability**: `.` is listed as `. actions` in the help overlay's `Global` section and in the footer's global group. When the global group does not fit, it is left out after `: command` and `q quit`, so `? help` remains the last global hint dropped.
- **Text input wins**: while a text input is focused or the run form is on top, `.` is typed like any other key, as the existing rule for global keys says.

Out of scope: anchoring the menu next to the clicked row (it is centred like every other dialog), submenus, a fuzzy search inside the menu, grouping or reordering entries beyond the view's own `KeyHelp` order, marking destructive entries specially (they still confirm), navigation and marking keys in the menu, and configurable key bindings.

## Capabilities

### New Capabilities
- `action-menu`: opening the menu with `.`, which entries it lists and how they are labelled, its title and keys, running an entry as its key press, staying live while open, and its mouse interaction.

### Modified Capabilities
- `tui-navigation`: the footer's global group gains `. actions`, with its place in the drop order, and the help overlay's `Global` section lists `. actions`.
- `mouse-input`: right-clicking a row opens the action menu, and clicks and wheel steps act on an open action menu. This is an exception to "Mouse follows the keyboard's focus rules", which today makes every right-button press and every press behind an overlay do nothing.

## Impact

- `internal/ui/keys`: a new global binding `Global.Menu` (`.`, help `. actions`), reserved so no view can bind it, and listed in `Global.Bindings()`.
- `internal/ui/components`: new menu drawing functions (`MenuEntry`, `MenuView`, `MenuWindow`, `MenuRows`) that render the entries, cursor and scroll window with `dialogBox` and `EdgeLine`. Hit-testing stays in the root.
- `internal/ui`: a new `overlayMenu`. The root builds the entries from the top view's `KeyHelp()` (enabled `KindAction` and `KindToggle` bindings) on every render and key, handles the menu's keys, and runs an entry by closing the menu and passing `keyPress(bindingKey(b))` to `handleKey`. That is the path footer clicks already use. `handleMouse` gains the right-click and open-menu cases, using the menu's rectangle from the shared `screen` geometry. The footer's global group gains `. actions`, and the open menu gets its own right group.
- `internal/ui/views`: no change to what views report. Views already report applicable, state-labelled bindings in `KeyHelp`, and titles come from `Detailer.Detail()`, `Marker.Marks()` and `Crumbs()`. The five list views gain one small method, `RowAt(y)`, which says whether a content line shows a row, so a right-click on the already-selected row opens the menu.
- Goldens: the root goldens (`root_80x24`, `root_100x30`, `root_detail_140x30`, `root_detail_160x30`, `confirm_80x24`) change only in the footer line, where `. actions` is added. A new `menu_80x24` golden is added. View goldens are unchanged, since views do not draw the footer.
- README: the key table, and a short note on the action menu and right-click.
- No new dependency.

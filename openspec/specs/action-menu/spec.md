# action-menu Specification

## Purpose

Lets users see and run every action that applies in the current view from a small menu, without remembering its key, while teaching each action's key as they go.

## Requirements

### Requirement: Open the action menu
Pressing `.` while no overlay is open and no text input is focused SHALL open the action menu over the body when the top view has at least one applicable action. Otherwise no menu SHALL open, and the status area SHALL show the informational message `no actions here`, without the success or error glyph.

#### Scenario: Open in the containers view
- **WHEN** a running container `web` is selected and the user presses `.`
- **THEN** the action menu opens over the body, centred like the other dialogs

#### Scenario: Nothing applies
- **WHEN** an inspect view is on top and the user presses `.`
- **THEN** no menu opens and the status area shows `no actions here` without a glyph

#### Scenario: Typed into a focused input
- **WHEN** the filter input of the images view is focused and the user presses `.`
- **THEN** the filter text gains `.` and no menu opens

#### Scenario: Another overlay is open
- **WHEN** the help overlay is open and the user presses `.`
- **THEN** no menu opens and the help overlay stays open

### Requirement: Menu entries
The menu SHALL list, in the order the top view reports them, the view's action and toggle keys that the footer would show if it had unlimited room: an entry per key whose action applies now, with the same description the footer would use. Keys whose action does not apply SHALL be left out. Navigation keys, marking keys and global keys SHALL NOT be listed.

#### Scenario: Running container
- **WHEN** a running container is selected and the menu is open
- **THEN** it lists `logs`, `stop`, `pause`, `shell`, `inspect`, `restart`, `delete`, `all/running`, `filter`, `prune stopped`, `stats`, `sort cpu` and `reverse`, in that order

#### Scenario: Exited container
- **WHEN** an exited container is selected and the menu is open
- **THEN** it lists `start` in place of `stop`, and lists neither `pause` nor `shell`

#### Scenario: Marked rows
- **WHEN** three listed containers are marked and the menu is open
- **THEN** the delete entry reads `delete 3`, as the footer's bulk hint does

#### Scenario: Logs view
- **WHEN** a logs view whose stream is still open and has no search applied is on top and the menu is open
- **THEN** it lists `follow`, `search`, `wrap` and `timestamps`, in that order, and none of the scrolling keys

#### Scenario: Logs view with a search
- **WHEN** a logs view whose stream is still open has a search applied and the menu is open
- **THEN** it lists `follow`, `search`, `next match`, `previous match`, `matches only`, `wrap` and `timestamps`, in that order

### Requirement: Entry keys shown as keycaps
Each entry SHALL show its description at the left and, right-aligned in a column shared by every entry, its key as a keycap drawn as the footer draws keycaps. The entry under the cursor SHALL be drawn with the selection highlight and the selected-row marker, so it is visible without color.

#### Scenario: Keycap column
- **WHEN** the menu for a running container is open
- **THEN** each line shows the action's description followed by its key (`l`, `s`, …) on the keycap background, and all keys start in the same column

#### Scenario: Cursor without color
- **WHEN** the terminal shows no color and the menu is open
- **THEN** the entry under the cursor is marked in the leftmost column and no other entry is

### Requirement: Menu edges
The top edge SHALL carry at its left the selected row's name in a list view, followed by ` · N marked` while N listed rows are marked; `N marked` alone when no row is selected; otherwise the top view's name. The bottom edge SHALL carry the `enter` keycap with `run`, then the `esc` keycap with `close`, at its right, leaving out the close key first when both do not fit, as the other dialogs do.

#### Scenario: Selected row named
- **WHEN** container `web` is selected, no row is marked, and the menu is open
- **THEN** the top edge reads `web`

#### Scenario: Marked rows counted
- **WHEN** image `redis:7` is selected, two listed images are marked, and the menu is open
- **THEN** the top edge reads `redis:7 · 2 marked`, since the bulk entries act on the marked rows and the others on the selected row

#### Scenario: View without rows
- **WHEN** the menu is opened in a logs view
- **THEN** the top edge reads `Logs`

### Requirement: Moving in the menu
While the menu is open, `↑` or `k` SHALL move the cursor up and `↓` or `j` down, wrapping from either end to the other. `g` or Home SHALL move it to the first entry, and `G` or End to the last. The cursor SHALL start on the first entry.

#### Scenario: Wrap at the bottom
- **WHEN** the cursor is on the last entry and the user presses `j`
- **THEN** the cursor moves to the first entry

#### Scenario: Jump to the last entry
- **WHEN** the menu is open and the user presses `G`
- **THEN** the cursor moves to the last entry

### Requirement: Running an entry
Enter SHALL run the entry under the cursor. Pressing the key of a listed entry SHALL run that entry, unless the menu uses that key itself (to move, run or close). Running an entry SHALL close the menu and then act exactly as pressing the entry's key with no overlay open. A destructive action therefore still opens its confirmation.

#### Scenario: Run with Enter
- **WHEN** the cursor is on `logs` for container `web` and the user presses Enter
- **THEN** the menu closes and the logs view for `web` opens

#### Scenario: Run by key
- **WHEN** the menu for a running container is open and the user presses `r`
- **THEN** the menu closes and the container is restarted, as pressing `r` in the containers view does

#### Scenario: Destructive entry confirms
- **WHEN** the user runs the `delete` entry for container `web`
- **THEN** the menu closes and the delete confirmation for `web` opens, and nothing is deleted until the user presses `y`

#### Scenario: Entry key used by the menu
- **WHEN** a logs view's menu is open and the user presses `G`
- **THEN** the cursor moves to the last entry and `follow` is not run

#### Scenario: Filter entry
- **WHEN** the user runs the `filter` entry in the images view
- **THEN** the menu closes and the filter input is focused

### Requirement: Closing the menu
Esc or `.` SHALL close the menu without running anything. Any key the menu neither uses nor lists SHALL do nothing and leave the menu open. Ctrl+C SHALL quit, as everywhere.

#### Scenario: Close with Esc
- **WHEN** the menu is open and the user presses Esc
- **THEN** the menu closes and the view is unchanged

#### Scenario: Unlisted key
- **WHEN** the menu for an exited container is open and the user presses `x`
- **THEN** no shell opens and the menu stays open

#### Scenario: Global key ignored
- **WHEN** the menu is open and the user presses `q`
- **THEN** drydock does not quit and the menu stays open

### Requirement: Menu stays live
While the menu is open, its entries SHALL follow the top view's state as it changes. The cursor SHALL stay on the entry with the same key when that key is still listed, and otherwise stay at the same position, clamped to the list. When no entry applies any more, the menu SHALL show a muted `no actions` line, and Enter SHALL do nothing. When another view becomes the top view, the menu SHALL close.

#### Scenario: Another view arrives on top
- **WHEN** the user presses `l` and then `.` before the logs view opens, and the logs view then opens
- **THEN** the menu closes, so it never offers one view's actions under another view's title

#### Scenario: Container stops while the menu is open
- **WHEN** the menu for running container `web` is open with the cursor on `stop`, and `web` exits
- **THEN** the entry reads `start` and the cursor stays on it

#### Scenario: Entry disappears under the cursor
- **WHEN** the cursor is on `shell` and the container stops
- **THEN** `shell` is no longer listed and the cursor is on the entry that took its position

#### Scenario: Selected row removed
- **WHEN** the menu is open in the images view and the selected image is removed by another client, leaving no row
- **THEN** the menu lists only the actions that need no row (`pull`, `filter`, `all/tagged`, `prune dangling`, `sort size` and `reverse`, the last two when the images are sorted by REPOSITORY:TAG)

### Requirement: Menu fits the body
The menu SHALL be as wide as its widest entry and its bottom-edge keys need, at most 60 cells, and never wider than the terminal; a longer title is shortened. When its entries do not fit the body's height, it SHALL show a window of at least one entry that keeps the cursor visible. A description SHALL be shortened with an ellipsis before a keycap is cut.

#### Scenario: Narrow entries
- **WHEN** the menu of a projects view lists `containers`, `start` and `restart`
- **THEN** the menu is only as wide as those entries and its bottom-edge keys need, not a fixed dialog width

#### Scenario: Short terminal
- **WHEN** the body is 8 lines tall and the menu lists 12 entries
- **THEN** the menu shows as many entries as fit inside its border, including the one under the cursor, and moving the cursor past the last shown entry scrolls the window

### Requirement: Footer while the menu is open
While the menu is open, the footer's right group SHALL show `enter run` and `esc close` in place of the global hints, and the view's hints SHALL NOT be shown. A status message SHALL still be shown in the left part.

#### Scenario: Footer keys
- **WHEN** the menu is open on an 80-column terminal
- **THEN** the footer shows `enter run` and `esc close` at the right and no view hint

### Requirement: Right-click opens the menu for a row
With the mouse on, a right-button press on a list row SHALL select that row and open the action menu for it, as a left click followed by `.` would. It SHALL do nothing while an overlay is open or a text input is focused, except while the action menu is open, where it closes the menu.

#### Scenario: Right-click a row
- **WHEN** the containers view lists `db` and `web`, `db` is selected, and the user right-clicks `web`
- **THEN** `web` is selected and the action menu for `web` is open

#### Scenario: Right-click outside the rows
- **WHEN** the user right-clicks the column header of a list
- **THEN** nothing changes and no menu opens

### Requirement: Mouse on an open menu
With the mouse on and the menu open, a left press on an entry SHALL run it, a press on the menu's border SHALL do nothing, and a wheel step over the menu SHALL move its cursor one entry without wrapping. A left press on a footer hint SHALL act as its key press. Any other press outside the menu, including the rest of the footer line and any right press, SHALL close the menu without acting on what is under it.

#### Scenario: Click an entry
- **WHEN** the menu for container `web` is open and the user clicks `inspect`
- **THEN** the menu closes and the inspect view for `web` opens

#### Scenario: Click outside
- **WHEN** the menu is open and the user clicks a row behind it
- **THEN** the menu closes and the selection does not change

#### Scenario: Right click outside
- **WHEN** the menu is open and the user right-clicks anywhere outside it
- **THEN** the menu closes and nothing else changes

#### Scenario: Click a footer hint
- **WHEN** the menu is open and the user clicks `esc close` in the footer
- **THEN** the menu closes

#### Scenario: Click the footer's blank part
- **WHEN** the menu is open and the user clicks the footer line where no hint is drawn
- **THEN** the menu closes

#### Scenario: Wheel at the first entry
- **WHEN** the cursor is on the first entry and the user turns the wheel up over the menu
- **THEN** the cursor stays on the first entry

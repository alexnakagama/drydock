# Spec Delta

## MODIFIED Requirements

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

# Spec Delta

## MODIFIED Requirements

### Requirement: Menu entries
The menu SHALL list, in the order the top view reports them, the view's action and toggle keys that the footer would show if it had unlimited room: an entry per key whose action applies now, with the same description the footer would use. Keys whose action does not apply SHALL be left out. Navigation keys, marking keys and global keys SHALL NOT be listed.

#### Scenario: Running container
- **WHEN** a running container is selected and the menu is open
- **THEN** it lists `logs`, `stop`, `pause`, `shell`, `inspect`, `restart`, `delete`, `all/running`, `filter`, `prune stopped`, `stats` and `sort cpu`, in that order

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

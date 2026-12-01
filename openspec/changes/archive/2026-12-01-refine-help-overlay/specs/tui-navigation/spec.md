## MODIFIED Requirements

### Requirement: Help overlay
The application SHALL show a help overlay listing the global keys and every key of the active view when the user presses `?`, and close it on `?` or Esc. Keys whose action does not apply to the current selection SHALL still be listed, visibly dimmed.

Each key SHALL be drawn as a keycap, as in the footer: the key's text padded by one cell on each side, on the keycap background. A dimmed key SHALL be drawn with the same padding but without the keycap background, in the muted color, with its description in the muted color too. Within one column of the overlay, the descriptions SHALL start at the same cell.

The keys SHALL be listed in sections, in this order: `Global` (the global keys); a section titled with the view's name holding the view's actions; `Toggles`, holding the keys that switch a mode of the view; `Marking`, holding the marking keys in views that support marking; and `Navigation`, holding the keys that move the selection or scroll. A section with no keys SHALL be left out. Within a section, keys SHALL keep the order in which the view reports them. The help of every list view (containers, images, volumes, projects, networks) SHALL list the list navigation keys (up, down, top, bottom, page up, page down) in its `Navigation` section.

The overlay's top edge SHALL carry the title `help` at its left. Its bottom edge SHALL carry the `?` and `esc` keycaps followed by `close` at its right. There SHALL be no separate close-hint line inside the overlay.

#### Scenario: Open help
- **WHEN** the user presses `?` in the images view
- **THEN** an overlay lists the global keybindings and the images view keybindings

#### Scenario: Close help
- **WHEN** the help overlay is open and the user presses `?` or Esc
- **THEN** the overlay closes and the images view is unchanged

#### Scenario: Inapplicable key is dimmed, not hidden
- **WHEN** a stopped container is selected and the user presses `?`
- **THEN** the overlay lists `x shell` dimmed alongside the other container keys, with `x` drawn without the keycap background

#### Scenario: Keys as keycaps
- **WHEN** a running container is selected and the user presses `?`
- **THEN** `l` is drawn as a keycap on the keycap background, followed on the same line by `logs` in the description column

#### Scenario: Containers sections
- **WHEN** the user presses `?` in the containers view
- **THEN** the overlay shows the sections `Global`, `Containers`, `Toggles`, `Marking` and `Navigation`, with `a`, `t` and `o` under `Toggles`, `space` and `ctrl+a` under `Marking`, and `↑/k`, `↓/j`, `g`, `G`, `pgup` and `pgdn` under `Navigation`

#### Scenario: Logs sections
- **WHEN** the user presses `?` in a logs view
- **THEN** `/ search` is listed under `Logs`, `G follow` under `Toggles`, and the scrolling keys under `Navigation`, and there is no `Marking` section

#### Scenario: View with only navigation keys
- **WHEN** the user presses `?` in an inspect view
- **THEN** the overlay shows the `Global` and `Navigation` sections only

#### Scenario: Title and close hint on the border
- **WHEN** the help overlay is open
- **THEN** its top edge starts with `╭─ help `, its bottom edge ends with the `?` and `esc` keycaps and `close` before `─╯`, and no line inside the overlay reads `? or esc to close`

#### Scenario: No color
- **WHEN** the terminal shows no color and the help overlay is open
- **THEN** every key is still separated from its description by the keycap's padding, and every section title still sits on its rule

## ADDED Requirements

### Requirement: Help section titles
Each section of the help overlay SHALL start with its title on a rule drawn in the muted color (as the content frame's edges are), as `── <title> ─…`, extending to the width of the section's column. Sections SHALL be separated by one blank line within a column.

#### Scenario: Section title rule
- **WHEN** the user presses `?` in the volumes view
- **THEN** the `Global` section starts with a line reading `── Global ` followed by dashes to the column's width

### Requirement: Help overlay columns
The help overlay's sections SHALL be laid out in columns, in section order, never splitting a section. It SHALL use the fewest columns that fit the body (the content area with its frame or rule) and the terminal's width; if none fits the height, the lowest layout that fits the width, fewer columns on a tie; if none fits the width, one column. It stays centered over the body and clipped when larger.

#### Scenario: Tall terminal
- **WHEN** the user presses `?` in the containers view on a 100×50 terminal
- **THEN** all sections are stacked in a single column

#### Scenario: 80×24 terminal
- **WHEN** a running container is selected and the user presses `?` on an 80×24 terminal
- **THEN** the sections are laid out in more than one column, every key of the containers view and every global key is visible, and the overlay's bottom edge is on screen

#### Scenario: Section never split
- **WHEN** the help overlay is laid out in more than one column
- **THEN** each section's title and all its keys are in the same column

#### Scenario: Narrow terminal
- **WHEN** the terminal is 40 columns wide and the user presses `?`
- **THEN** no line of the screen is wider than 40 cells

# Spec Delta

## MODIFIED Requirements

### Requirement: Header mode pills
The top view's mode indicators (for example `running`, `all`, `stats`, `following` and an applied filter `/pos`) SHALL be shown in the header after the brand mark or breadcrumb, without brackets, each drawn as a pill: the text padded by one cell on each side, on a background distinct from the header bar. Without color, the padding SHALL still separate the pills from each other and from the breadcrumb. The sort order is not a pill (see list-sorting).

#### Scenario: Containers view with stats sorted by memory
- **WHEN** the containers view lists all containers with stats on, sorted by MEM
- **THEN** the header shows the pills `all` and `stats`, in that order, with no `[` or `]` and no `sort mem` pill, and the MEM title reads `MEM ▼`

#### Scenario: Following logs
- **WHEN** the logs view of container `web` is following on a framed terminal
- **THEN** the header reads `drydock` followed by the pill `following`

#### Scenario: Without color
- **WHEN** the terminal shows no color and the containers view lists running containers with stats on
- **THEN** the header reads `drydock` followed by ` running ` and ` stats `, each padded by one cell, so the words stay apart

### Requirement: Header fits the terminal width
The header's left side SHALL fit the room its right side leaves, as "Active context in the header" specifies that room. A pill SHALL never be cut in the middle: while the left side is too wide, whole pills SHALL be dropped from the last one first, except that an applied filter's pill SHALL be dropped only after every other pill. Only once no pill is left SHALL the brand mark or breadcrumb be shortened with an ellipsis at its end.

#### Scenario: Pills dropped from the end
- **WHEN** the header has room for the breadcrumb and the `all` pill but not for the `stats` pill after it
- **THEN** the header shows `all` and no part of `stats`

#### Scenario: Filter pill kept longest
- **WHEN** the containers view has the pills `running`, `stats` and `/pos`, and the header has room for only two of them
- **THEN** the header shows `running` and `/pos`, and not `stats`

#### Scenario: Breadcrumb shortened last
- **WHEN** no frame is drawn and the header has too little room for even the breadcrumb `drydock > containers > web > logs`
- **THEN** no pill is shown and the breadcrumb is shortened with an ellipsis at its end

### Requirement: Help overlay
The application SHALL show a help overlay listing the global keys and every key of the active view when the user presses `?`, and close it on `?` or Esc. Keys whose action does not apply to the current selection SHALL still be listed, visibly dimmed.

Each key SHALL be drawn as a keycap, as in the footer: the key's text padded by one cell on each side, on the keycap background. A dimmed key SHALL be drawn as a keycap too, on the keycap background, but in the muted color and not bold, with its description in the muted color too. Within one column of the overlay, the descriptions SHALL start at the same cell.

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
- **THEN** the overlay lists `x shell` dimmed alongside the other container keys, with `x` drawn on the keycap background in the muted color

#### Scenario: Keys as keycaps
- **WHEN** a running container is selected and the user presses `?`
- **THEN** `l` is drawn as a keycap on the keycap background, followed on the same line by `logs` in the description column

#### Scenario: Containers sections
- **WHEN** the user presses `?` in the containers view
- **THEN** the overlay shows the sections `Global`, `Containers`, `Toggles`, `Marking` and `Navigation`, with `a`, `t`, `o` and `O` under `Toggles`, `space` and `ctrl+a` under `Marking`, and `↑/k`, `↓/j`, `g`, `G`, `pgup` and `pgdn` under `Navigation`

#### Scenario: Logs sections
- **WHEN** the user presses `?` in a logs view
- **THEN** `/ search`, `n next match` and `N previous match` are listed under `Logs`; `G follow`, `f matches only`, `w wrap` and `t timestamps` under `Toggles`; the scrolling keys under `Navigation`; and there is no `Marking` section

#### Scenario: Logs keys that do not apply
- **WHEN** no log search is applied, wrapping is on, and the user presses `?` in a logs view
- **THEN** `n`, `N` and `f` are listed dimmed, and so are the sideways scrolling keys

#### Scenario: View with only navigation keys
- **WHEN** the user presses `?` in an inspect view
- **THEN** the overlay shows the `Global` and `Navigation` sections only

#### Scenario: Title and close hint on the border
- **WHEN** the help overlay is open
- **THEN** its top edge starts with `╭─ help `, its bottom edge ends with the `?` and `esc` keycaps and `close` before `─╯`, and no line inside the overlay reads `? or esc to close`

#### Scenario: No color
- **WHEN** the terminal shows no color and the help overlay is open
- **THEN** every key is still separated from its description by the keycap's padding, and every section title still sits on its rule

### Requirement: Detail pane key in the help overlay
In every list view, the help overlay SHALL list `v` with the description `details` in its `Toggles` section, after the view's own toggles. It SHALL never be dimmed. The logs and inspect views SHALL NOT list it. The footer SHALL NOT show it.

#### Scenario: Containers help
- **WHEN** the user presses `?` in the containers view
- **THEN** the `Toggles` section lists `a`, `t`, `o`, `O` and then `v details`

#### Scenario: Volumes help
- **WHEN** the user presses `?` in the volumes view sorted by NAME, whose only toggles are the sort keys
- **THEN** the `Toggles` section lists `o sort in use`, `O reverse` and then `v details`

#### Scenario: Logs help
- **WHEN** the user presses `?` in a logs view
- **THEN** `v` is not listed

#### Scenario: Not in the footer
- **WHEN** the containers view is on top and no overlay is open
- **THEN** the footer does not show `v`

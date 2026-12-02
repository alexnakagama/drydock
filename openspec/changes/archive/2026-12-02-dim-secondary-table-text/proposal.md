# Proposal

## Why

Earlier changes styled everything around the lists: the header, tabs, frame, footer, help overlay and dialogs. The table cells are still drawn in one weight. Every cell of a row is in the row's state color, or in the default color, so an image ID, a mount point or a `/tcp` suffix is as loud as the name you are looking for. Both `refine-tui-look` and `footer-keycaps-and-status` left "dimmed secondary text in table cells" out of scope. This change does that work: the cells that identify a row stand out, and the rest is quieter.

## What Changes

- **Muted secondary columns**: columns that describe a row, rather than identify it, are drawn in the muted color on unselected rows, whatever the row's state color:
  - containers: PORTS
  - images: ID and CREATED
  - volumes: DRIVER and MOUNTPOINT
  - networks: DRIVER, SCOPE and SUBNET
  - projects: WORKING DIR

  NAME, IMAGE, STATUS, the Compose column, the stats columns and the count columns keep the row's color. Column headers do not change.
- **Muted units in number columns**: in the containers view's CPU and MEM columns and the images view's SIZE column, the digits and decimal point keep the cell's color, and the rest of the text is muted: units (`MiB`, `GB`), the `%` sign and the ` / ` separator. For example, in `512.3MiB / 2GiB` only `512.3` and `2` stay bright. A cell without a digit, such as the `-` placeholder, keeps its color. The same goes for a cell drawn in a usage color (warning or error), so a high-usage cell stays loud. The memory bar keeps its cell's color.
- **Keycap in the empty-list hint**: when the empty-list message names a key (`No running containers (2 stopped; press a to show all).`, `No tagged images (1 dangling; press a to show all).`), that key is drawn as a footer keycap: padded by one cell on each side, on the keycap background. The rest of the message stays muted and italic, and still centered.
- **The selected row does not change**: it is drawn with the selection highlight alone, with no muted cells or units, as it is now for state and usage colors.
- **Only styling changes**: the text of every cell, the column widths and order, truncation and the list filter stay the same. The empty-list message gains the keycap's padding (one cell on each side of the key).

Out of scope: new or reordered columns, key bindings, the header, the loading messages' text, user-configurable themes, and muting inside cells of other columns (for example the `ago` in CREATED, which is already muted as a whole).

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `tui-navigation`: new requirements for muted secondary columns, muted units in number columns, and that table styling leaves the text unchanged. "State-colored rows" changes, since secondary cells and units no longer take the row's state color. "Centered empty-list message" changes, since a hint's key is now drawn as a keycap.
- `compose-projects`: "Project rows colored by state" changes, since a project row's WORKING DIR cell is muted instead of taking the row's state color.
- `container-management`: "Stats usage colors" changes, since below the warning threshold a CPU or MEM cell's units are muted and only its digits keep the row's color.

## Impact

- `internal/ui/components/table.go`: column options for secondary and unit-muted columns; `rowSpans` adds muted spans for them; the empty-list message can draw a key as a keycap.
- `internal/ui/components/spans.go` and `styles.go`: no new kinds or styles. Muted cells reuse the dimmed-row kind, which is drawn in each palette's muted color, and the keycap reuses the footer's keycap style.
- `internal/ui/views/{containers,images,volumes,networks,projects}.go`: column definitions mark their secondary and unit columns. The containers and images views pass the hint's key separately from the empty-list text.
- Tests: table span tests, styles tests, and the empty-message tests in `table_test.go`, `containers_test.go` and `images_test.go`. Golden files are plain text, so only goldens that show a hint's keycap padding change, if any.
- No new dependencies and no data or engine changes.

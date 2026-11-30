# Spec Delta

## MODIFIED Requirements

### Requirement: Memory usage bar
While stats are shown, each MEM cell with a usage level SHALL also show a bar of that level, 2 cells after the widest listed MEM text and at most 10 cells wide. The bar SHALL use only width the column leaves blank, so column widths do not change. It SHALL be shown only when the MEM column is wider than its minimum width and at least 5 cells remain for it.

#### Scenario: 100-column terminal
- **WHEN** the terminal is 100 columns wide and tall enough for the content frame, and stats are shown, even if every listed MEM text is short (for example `52KiB / 1GiB`)
- **THEN** no memory bar is shown, because every column is at its minimum width

#### Scenario: 100-column terminal without the frame
- **WHEN** the terminal is 100 columns wide but too short for the content frame, stats are shown, and the widest listed MEM text is `999.9MiB / 2GiB`
- **THEN** no memory bar is shown, since the 2 cells the smaller NAME minimum frees leave only 4 cells after that text and the 2-cell gap, fewer than the 5 a bar needs

#### Scenario: Wide terminal
- **WHEN** the MEM column is wider than its minimum width and has 12 or more cells after its widest text
- **THEN** each MEM cell with a usage level shows a 10-cell bar, 2 cells after the end of the widest MEM text

#### Scenario: Bars start at the same column
- **WHEN** bars are shown and `db` shows `999.9MiB / 2GiB` while `redis` shows `8.1MiB / 1GiB`
- **THEN** both bars start at the same column

#### Scenario: Narrow spare width
- **WHEN** the MEM column is wider than its minimum width but has only 4 cells left after its widest text and the 2-cell gap
- **THEN** no bar is shown on any row

#### Scenario: No bar without a usage level
- **WHEN** bars are shown and a listed container's MEM cell shows `-` or has a zero limit
- **THEN** that row shows no bar, and the other rows' bars are unaffected

#### Scenario: Filtering changes the alignment
- **WHEN** bars are shown and a filter hides the row with the widest MEM text
- **THEN** the bars of the remaining rows start 2 cells after the widest MEM text among the rows still listed


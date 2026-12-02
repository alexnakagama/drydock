# Spec Delta

## MODIFIED Requirements

### Requirement: Stats usage colors
While stats are shown, a CPU or MEM cell SHALL be drawn in the warning color when its usage level (see "CPU usage level" and "Memory usage level") is at least 70%, and in the error color when it is at least 90%. Below 70%, or when the cell has no usage level, it SHALL keep its row's color, units aside (see "Muted units in number columns"). Only that cell changes color; the rest of the row keeps the row's color. A cell showing `-` SHALL have no usage color.

#### Scenario: Normal usage keeps the row color
- **WHEN** running `web` has a memory usage level of 25%
- **THEN** the digits of its MEM cell are drawn in the same color as the NAME cell of its row, and its units are muted

#### Scenario: Warning threshold
- **WHEN** running `api` has a memory usage level of exactly 70%
- **THEN** its MEM cell, units included, is drawn in the warning color and its other cells keep the row's color

#### Scenario: Error threshold
- **WHEN** running `db` has a CPU usage level of 95%
- **THEN** its CPU cell, `%` included, is drawn in the error color

#### Scenario: Placeholder cells
- **WHEN** stats are on, "all" mode is active, and `old` is exited
- **THEN** its CPU and MEM cells show `-` with no usage color

#### Scenario: Selected row
- **WHEN** the selection is on `db`, whose CPU usage level is 95%
- **THEN** the `db` row is drawn with the selection highlight alone, like any selected row, and its CPU cell text is unchanged

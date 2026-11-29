# Spec Delta

## MODIFIED Requirements

### Requirement: Toggle stopped containers
The containers view SHALL toggle between running-only and all containers when the user presses `a`, and indicate the current mode in the header. The root containers view SHALL start in the mode last chosen with `a` in a root containers view, as the saved-preferences capability specifies, and in running-only mode when none was saved.

#### Scenario: Show all
- **WHEN** the user presses `a` in the running-only mode
- **THEN** stopped containers such as `old` are listed with their exited status, and the header indicates "all"

#### Scenario: Root view starts in the saved mode
- **WHEN** the user last chose all containers with `a` in the root containers view, in this run or an earlier one, and the root containers view is opened
- **THEN** it lists stopped containers too and the header indicates "all"

#### Scenario: Drill-down views start in all mode
- **WHEN** a containers view is opened by drill-down from an image or a volume
- **THEN** it starts in "all" mode, and `a` toggles it as usual

### Requirement: Stats toggle
The containers view SHALL switch between showing the PORTS column and showing the CPU and MEM stats columns when the user presses `t`. Stats SHALL be off when drydock starts, unless saved settings turn them on, as the saved-preferences capability specifies. While stats are shown, the header SHALL indicate `stats`. The footer hint for `t` SHALL name what pressing it would show: `stats` while stats are off and `ports` while they are on. Turning stats off SHALL set the sort order back to name.

#### Scenario: Turn stats on
- **WHEN** stats are off and the user presses `t` in a containers view
- **THEN** the PORTS column is replaced by CPU and MEM, the header indicates `stats`, the footer hint reads `t ports`, and the rows stay sorted by name

#### Scenario: Turn stats off
- **WHEN** stats are on and the user presses `t`
- **THEN** the CPU and MEM columns are replaced by PORTS, the header no longer indicates `stats`, and the footer hint reads `t stats`

#### Scenario: Turn stats off while sorted by CPU
- **WHEN** the rows are sorted by CPU and the user presses `t`
- **THEN** stats are turned off, the rows are sorted by name, the header shows no sort indicator, and the footer hint reads `o sort cpu`

#### Scenario: Off at startup
- **WHEN** drydock starts with no saved settings
- **THEN** the containers view shows the PORTS column and no stats are read from the engine

#### Scenario: On at startup when saved
- **WHEN** drydock starts and the saved settings have stats on
- **THEN** the containers view shows CPU and MEM and stats are read from the engine

#### Scenario: Help lists the toggle
- **WHEN** the user opens help in a containers view
- **THEN** the `t` key is listed

#### Scenario: Narrow footer
- **WHEN** the footer is too narrow for every hint of the containers view
- **THEN** the `o` hint is dropped first and the `t` hint next, before the other view hints, and help still lists both

### Requirement: Stats sort cycle
The containers view SHALL change the sort order when the user presses `o`, cycling name → CPU → MEM → name. The sort order SHALL be name when drydock starts, unless saved settings choose another, as the saved-preferences capability specifies. Choosing CPU or MEM while stats are off SHALL turn stats on, as `t` would. Choosing name SHALL leave stats as they are. The footer hint for `o` SHALL name the order the next press would choose: `sort cpu`, `sort mem` or `sort name`.

#### Scenario: Sort by CPU from the default view
- **WHEN** stats are off, the rows are sorted by name, and the user presses `o`
- **THEN** stats are turned on, the rows are sorted by CPU, and the footer hints read `o sort mem` and `t ports`

#### Scenario: CPU to MEM
- **WHEN** the rows are sorted by CPU and the user presses `o`
- **THEN** the rows are sorted by MEM and the footer hint reads `o sort name`

#### Scenario: MEM back to name
- **WHEN** the rows are sorted by MEM and the user presses `o`
- **THEN** the rows are sorted by name, stats stay on, and the footer hint reads `o sort cpu`

#### Scenario: Name order at startup
- **WHEN** drydock starts with no saved settings
- **THEN** the containers view is sorted by name and the footer hint reads `o sort cpu`

#### Scenario: Saved order at startup
- **WHEN** drydock starts and the saved sort order is CPU
- **THEN** the containers view shows stats, is sorted by CPU, and the footer hint reads `o sort mem`

#### Scenario: Help lists the sort key
- **WHEN** the user opens help in a containers view
- **THEN** the `o` key is listed

## ADDED Requirements

### Requirement: Stats setting shared and saved
The stats setting SHALL apply to every containers view for the rest of the session, including the root containers view, a containers view reopened with the command bar, and containers views opened by drill-down from an image or a volume. It SHALL be saved between runs, as the saved-preferences capability specifies.

#### Scenario: Drill-down keeps stats on
- **WHEN** stats are on and the user opens the containers using an image with `Enter` in the images view
- **THEN** that containers view shows CPU and MEM

#### Scenario: Reopening keeps stats on
- **WHEN** stats are on, the user switches to images, and then returns with `:containers`
- **THEN** the containers view shows CPU and MEM

#### Scenario: Saved between runs
- **WHEN** the user quits with stats on and starts drydock again
- **THEN** stats are on

### Requirement: Sort order shared and saved
The sort order SHALL apply to every containers view for the rest of the session, including the root containers view, a containers view reopened with the command bar, and containers views opened by drill-down from an image or a volume. It SHALL be saved between runs, as the saved-preferences capability specifies.

#### Scenario: Drill-down keeps the sort
- **WHEN** the rows are sorted by CPU and the user opens the containers using an image with `Enter` in the images view
- **THEN** that containers view shows stats and is sorted by CPU

#### Scenario: Reopening keeps the sort
- **WHEN** the rows are sorted by MEM, the user switches to images, and then returns with `:containers`
- **THEN** the containers view is sorted by MEM

#### Scenario: Saved between runs
- **WHEN** the user quits while sorted by CPU and starts drydock again
- **THEN** the containers view shows stats and is sorted by CPU

## REMOVED Requirements

### Requirement: Stats setting applies to every containers view
**Reason**: The requirement said the stats setting is not saved between runs; it now is. Replaced by "Stats setting shared and saved", which keeps the session-wide scenarios and saves the setting.
**Migration**: None for users; the stats setting now persists across runs, and deleting the settings file restores the old start-up behavior.

### Requirement: Stats sort applies to every containers view
**Reason**: The requirement said the sort order is not saved between runs; it now is. Replaced by "Sort order shared and saved", which keeps the session-wide scenarios and saves the order.
**Migration**: None for users; the sort order now persists across runs, and deleting the settings file restores the old start-up behavior.

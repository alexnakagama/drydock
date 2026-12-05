# Spec Delta

## MODIFIED Requirements

### Requirement: Remembered settings
drydock SHALL remember, across runs, exactly these settings: whether the containers views show stats (`t`), the sort column and direction (`o`, `O`) of the containers, images, volumes, networks and projects views, whether the root containers view lists all containers or running ones only (`a` there), whether the images view shows dangling images (`a` there), whether the detail pane is turned on (`v`), whether the mouse is turned on (`m`), and whether the logs views wrap lines (`w` there) and show timestamps (`t` there). It SHALL NOT save filters, log searches, matches-only mode, marks, the selection, the active resource, or the `a` mode of a drill-down containers view.

#### Scenario: Stats remembered
- **WHEN** the user turns stats on with `t`, quits, and starts drydock again
- **THEN** the containers view shows CPU and MEM

#### Scenario: Sort remembered
- **WHEN** the user sorts the containers by MEM with `o`, quits, and starts drydock again
- **THEN** the containers view shows stats, is sorted by MEM, and the MEM title reads `MEM ▼`

#### Scenario: Reversed images order remembered
- **WHEN** the user sorts the images by SIZE with `o`, reverses it with `O`, quits, starts drydock again, and opens the images view
- **THEN** the images are sorted smallest first and the SIZE title reads `SIZE ▲`

#### Scenario: Root containers mode remembered
- **WHEN** the user presses `a` in the root containers view to list all containers, quits, and starts drydock again
- **THEN** the root containers view lists stopped containers too and the header indicates "all"

#### Scenario: Images mode remembered
- **WHEN** the user presses `a` in the images view to show dangling images, quits, starts drydock again, and opens the images view
- **THEN** dangling images are listed and the header indicates "all"

#### Scenario: Detail pane remembered
- **WHEN** the user hides the detail pane with `v`, quits, and starts drydock again on a terminal at least 139 columns wide
- **THEN** no detail pane is drawn

#### Scenario: Mouse remembered
- **WHEN** the user turns the mouse off with `m`, quits, and starts drydock again
- **THEN** drydock asks the terminal for no mouse events

#### Scenario: Log wrapping and timestamps remembered
- **WHEN** the user presses `w` and `t` in a logs view, quits, starts drydock again, and opens a container's logs
- **THEN** long lines wrap and each line starts with its timestamp

#### Scenario: Log search not remembered
- **WHEN** the user applies a search with matches-only mode on in a logs view, quits, starts drydock again, and opens the same container's logs
- **THEN** no search is applied and every line is shown

#### Scenario: Drill-down mode not remembered
- **WHEN** the root containers view is saved as running-only, the user opens the containers using an image, presses `a` there to list running containers only, quits, and starts drydock again
- **THEN** the root containers view lists running containers only, and the containers drill-down from an image starts in all mode

#### Scenario: Filter not remembered
- **WHEN** the user applies a `/` filter in the containers view, quits, and starts drydock again
- **THEN** the containers view has no filter applied

### Requirement: Defaults without saved settings
When no setting has been saved, drydock SHALL start with stats off, every list view sorted by its first column A→Z, the root containers view listing running containers only, the images view hiding dangling images, the detail pane turned on, the mouse turned on, and the logs views neither wrapping lines nor showing timestamps. A setting that is missing from the saved settings SHALL take its default, without affecting the settings that are present.

#### Scenario: First run
- **WHEN** drydock starts and nothing has been saved yet
- **THEN** the containers view shows the PORTS column, is sorted by name and lists running containers only, on a terminal at least 139 columns wide the detail pane is drawn, and clicks and wheel steps reach drydock

#### Scenario: Partly saved settings
- **WHEN** the saved settings record stats on and say nothing about the images view
- **THEN** drydock starts with stats on, dangling images hidden, and the images sorted by REPOSITORY:TAG A→Z

#### Scenario: Settings saved by an earlier version
- **WHEN** the saved settings were written by a drydock version without the detail pane, and record stats on
- **THEN** drydock starts with stats on and the detail pane turned on

#### Scenario: Settings saved before mouse support
- **WHEN** the saved settings were written by a drydock version without mouse support, and record the detail pane turned off
- **THEN** drydock starts with the detail pane turned off and the mouse turned on

#### Scenario: Settings saved before log settings
- **WHEN** the saved settings were written by a drydock version without the log settings, and record the mouse turned off
- **THEN** drydock starts with the mouse turned off, and logs views neither wrap lines nor show timestamps

#### Scenario: Settings saved before sorting in every view
- **WHEN** the saved settings were written by a drydock version that sorted only containers, and record the containers sorted by MEM
- **THEN** drydock starts with the containers sorted by MEM largest first, and the images, volumes, networks and projects views sorted by their first column A→Z

## ADDED Requirements

### Requirement: Sort settings readable by earlier versions
Saving the sort settings SHALL NOT change the settings file's format version, and a containers sort saved as name, CPU or MEM SHALL keep its meaning, so a drydock version that sorts only containers keeps reading it.

#### Scenario: Earlier version reads new sort settings
- **WHEN** this version saves the containers sorted by CPU and the images sorted by SIZE, and an earlier drydock that sorts only containers starts with that file
- **THEN** the earlier drydock starts sorted by CPU, ignores the images order, and shows no warning

### Requirement: Unknown sort column resets its direction
When a view's saved sort column is missing or unrecognized, that view SHALL start sorted by its first column A→Z, whatever direction is saved for it.

#### Scenario: Unknown column saved reversed
- **WHEN** the saved images order is `disk` reversed and the user opens the images view
- **THEN** the images are sorted by REPOSITORY:TAG A→Z and no warning is shown

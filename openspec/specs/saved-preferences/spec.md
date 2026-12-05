# saved-preferences Specification

## Purpose

Lets drydock start the way the user left it, by remembering a small set of display settings across runs without any file for the user to write, and without a broken or missing file ever stopping drydock from starting.

## Requirements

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

### Requirement: Sort implies stats when loaded
When the saved sort order is CPU or MEM, drydock SHALL start with stats on, even if the saved settings say stats are off.

#### Scenario: Inconsistent saved settings
- **WHEN** the saved settings record the CPU sort order with stats off
- **THEN** drydock starts with stats on and the containers sorted by CPU

### Requirement: Settings saved when changed
drydock SHALL save the remembered settings each time the user changes one of them, with no save command. A key press that changes no remembered setting, such as `a` in a drill-down, SHALL NOT save. When several changes are made in quick succession, the saved settings SHALL end up matching the last change.

#### Scenario: Saved without quitting
- **WHEN** the user presses `t` to turn stats on and does not quit
- **THEN** within a second the settings file records stats on

#### Scenario: Rapid changes
- **WHEN** the user presses `o` three times quickly, from name to CPU to MEM to name, and then quits
- **THEN** the next run starts sorted by name with stats on

### Requirement: Pending saves finish before exit
When the user quits, drydock SHALL wait for saves already started to finish before it exits, for at most 2 seconds in total, so a change made just before quitting is kept. A save still running after that time SHALL be abandoned, leaving the previous settings file intact.

#### Scenario: Quit right after a change
- **WHEN** the user presses `o` and then `q` immediately
- **THEN** the next run starts with the order chosen by `o`

#### Scenario: Slow save does not hold the exit
- **WHEN** a save is still running 2 seconds after the user quits
- **THEN** drydock exits without waiting longer, and the settings file holds either the previous settings or the new ones

### Requirement: Root views start in the remembered mode
The root containers view and the images view SHALL start in the remembered `a` mode whenever they are opened: at startup, with a resource number, with `Tab` or `Shift+Tab`, or with the command bar. Their filter and selection SHALL still start fresh. Pressing `a` in either view SHALL update the remembered mode for the rest of the session as well as for later runs.

#### Scenario: Reopening the containers view
- **WHEN** the user presses `a` in the root containers view to list all containers, switches to images, and returns with `:containers`
- **THEN** the containers view lists all containers and has no filter applied

#### Scenario: Reopening the images view
- **WHEN** the user shows dangling images with `a`, switches to volumes, and returns with `2`
- **THEN** the images view lists dangling images

### Requirement: Settings file location
drydock SHALL keep the remembered settings in the file `drydock/state.json` under `$XDG_STATE_HOME` when that variable is set to an absolute path, and under `.local/state` in the home directory otherwise, on every supported platform. The home directory SHALL be `$HOME` when set, and otherwise the one the user database records for the current user.

#### Scenario: XDG_STATE_HOME set
- **WHEN** `XDG_STATE_HOME` is `/tmp/state` and the user turns stats on
- **THEN** the settings are written to `/tmp/state/drydock/state.json`

#### Scenario: XDG_STATE_HOME unset
- **WHEN** `XDG_STATE_HOME` is unset, the home directory is `/home/me`, and the user turns stats on
- **THEN** the settings are written to `/home/me/.local/state/drydock/state.json`

#### Scenario: Relative XDG_STATE_HOME ignored
- **WHEN** `XDG_STATE_HOME` is `state`, the home directory is `/home/me`, and the user turns stats on
- **THEN** the settings are written to `/home/me/.local/state/drydock/state.json`

#### Scenario: HOME unset
- **WHEN** neither `XDG_STATE_HOME` nor `HOME` is set, the user database gives `/home/me` as the home directory, and the user turns stats on
- **THEN** the settings are written to `/home/me/.local/state/drydock/state.json`

#### Scenario: Missing directory created
- **WHEN** the `drydock` directory does not exist and the user changes a remembered setting
- **THEN** drydock creates the directory and saves the settings

### Requirement: Resetting and no location
Deleting the settings file SHALL reset every remembered setting to its default at the next start. When neither `XDG_STATE_HOME` nor the home directory can be determined, drydock SHALL run with the defaults and SHALL NOT save, without a warning.

#### Scenario: Reset by deleting the file
- **WHEN** stats were saved on, the user deletes the settings file and starts drydock
- **THEN** stats are off

#### Scenario: No location
- **WHEN** `XDG_STATE_HOME` and `HOME` are unset and the user database has no home directory, and the user turns stats on
- **THEN** stats toggle for the session, no warning is shown, and nothing is written

### Requirement: Settings file is private and never left half-written
drydock SHALL create the settings file readable and writable by the owner only, and its directory accessible by the owner only. A save SHALL replace the file as a whole, so that a crash or a full disk during a save leaves either the previous settings or the new ones, never a partial file.

#### Scenario: Permissions
- **WHEN** drydock creates the settings file and its directory
- **THEN** the file has mode 0600 and the directory mode 0700

#### Scenario: Interrupted save
- **WHEN** a save fails partway, for example because the disk is full
- **THEN** the settings file still holds the previous settings

### Requirement: Unusable settings file
When the settings file exists but is not a regular file, cannot be read, is larger than 64 KiB, is not valid, or was written by a newer version of drydock in a format this version does not know, drydock SHALL start with the defaults and show one warning in the status line saying the saved settings were ignored and naming the file. drydock SHALL NOT exit or wait because of it.

#### Scenario: Malformed file
- **WHEN** the settings file contains text that is not valid JSON and drydock starts
- **THEN** drydock opens the containers view with the defaults and the status line shows a warning naming the file

#### Scenario: Unreadable file
- **WHEN** the settings file exists but drydock lacks permission to read it
- **THEN** drydock starts with the defaults and shows the warning

#### Scenario: Not a regular file
- **WHEN** the settings path is a named pipe or a directory and drydock starts
- **THEN** drydock starts at once with the defaults and shows the warning, without reading from the path

#### Scenario: Missing format version
- **WHEN** the settings file is a JSON object with no format version, or a version below 1
- **THEN** drydock starts with the defaults and shows the warning

### Requirement: Unrecognized values
In a settings file that is otherwise usable, a setting or a group of settings with a value or JSON type this version does not recognize SHALL take its default, without making the other settings be ignored and without a warning. Keys this version does not know SHALL be ignored.

#### Scenario: Unknown value
- **WHEN** the saved sort order is `disk`, which this version does not know, and stats are saved on
- **THEN** drydock starts with stats on, sorted by name, and shows no warning

#### Scenario: Group of the wrong type
- **WHEN** the settings file's containers settings are a number instead of an object and its images settings show dangling images
- **THEN** drydock starts with the containers defaults, shows dangling images, and shows no warning

### Requirement: Newer settings file not overwritten
When the settings file was written by a newer version of drydock in a format this version does not know, drydock SHALL NOT save the settings for the rest of the session, so it never replaces settings it cannot represent. Changes the user makes SHALL still apply for the session.

#### Scenario: Newer file kept
- **WHEN** the settings file has a format version newer than this drydock knows and the user presses `t`
- **THEN** stats toggle for the session, and the settings file is left unchanged

### Requirement: Rewriting an invalid file
When the settings file was ignored because it could not be read or was not valid, the next change to a remembered setting SHALL replace it with the current settings.

#### Scenario: Malformed file replaced
- **WHEN** drydock started with the defaults because the settings file was malformed, and the user turns stats on
- **THEN** the settings file is replaced with valid settings recording stats on

### Requirement: Failed saves
When saving the settings fails, drydock SHALL show a warning in the status line saying the settings could not be saved and why, SHALL keep the changed setting for the session, and SHALL keep running. It SHALL show that warning at most once per session, even when saves succeed in between, while still trying to save on later changes.

#### Scenario: Read-only directory
- **WHEN** the settings directory is not writable and the user presses `t`
- **THEN** stats toggle, and the status line warns that the settings could not be saved

#### Scenario: One warning per session
- **WHEN** a save has already failed in this session and the user presses `o`
- **THEN** the sort order changes and no new warning is shown

#### Scenario: Failure after a success
- **WHEN** a save failed and showed the warning, a later save succeeded, and another save then fails
- **THEN** no new warning is shown

#### Scenario: Later save succeeds
- **WHEN** a save failed earlier in the session, the directory becomes writable, and the user presses `t`
- **THEN** the settings file is written with the current settings

### Requirement: Several instances
Each drydock instance SHALL read the settings once, at startup, and SHALL NOT pick up changes another running instance saves. When several instances save, the settings file SHALL hold the settings of whichever saved last, as a whole.

#### Scenario: Last save wins
- **WHEN** two drydock instances started with stats off are running, the first turns stats on, and then the second shows dangling images with `a` in the images view
- **THEN** the settings file records stats off and dangling images shown, and the first instance still shows stats

### Requirement: Settings read only when the UI starts
drydock SHALL read the settings file only once it is about to start the terminal UI. The `-version` and `-h` flags, invalid flags, an unusable Docker context and an unreachable engine SHALL make drydock exit without reading or writing the settings file.

#### Scenario: Version with a broken settings file
- **WHEN** the settings file is unreadable and drydock is started with `-version`
- **THEN** drydock prints its version and exits with status 0 without a warning

#### Scenario: Unreachable engine
- **WHEN** the engine cannot be reached at startup
- **THEN** drydock reports the connection error and exits with status 1 without reading the settings file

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

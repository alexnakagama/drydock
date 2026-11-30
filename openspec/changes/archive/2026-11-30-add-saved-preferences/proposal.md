# Proposal

## Why

drydock forgets every display choice when it quits. Someone who always watches CPU usage presses `o` on every start, and someone who always wants stopped containers listed presses `a` every time. The stats and sort settings are already shared by every view of a session (`views.Prefs`); the spec explicitly says they are not saved between runs. Remembering the last choice makes drydock start the way the user left it, with no file to write by hand.

## What Changes

- **Remembered settings**: drydock remembers, across runs, the last choice made with:
  - `t`: stats on or off in the containers views;
  - `o`: the containers sort order (name, CPU or MEM);
  - `a` in the root containers view: running-only or all containers;
  - `a` in the images view: dangling images hidden or shown.
  Nothing else is saved: filters, marks, the selection, the active resource, and the `a` mode of drill-down containers views, which still start in all mode.
- **Saved on change**: each press of one of those keys saves the new settings. There is no save command and no configuration file to edit.
- **Startup**: drydock starts with the saved settings. With no saved settings it starts as today: stats off, sorted by name, running containers only, dangling images hidden. A saved CPU or MEM sort starts with stats on.
- **Reopening a root view**: `:containers`, `1`, `Tab` and the other ways of opening the root containers or images view start it in the remembered `a` mode instead of always running-only or tagged-only. Its filter and selection still start fresh.
- **Where**: `$XDG_STATE_HOME/drydock/state.json`, or `~/.local/state/drydock/state.json` when `XDG_STATE_HOME` is unset or not an absolute path, on Linux and macOS alike. Deleting the file resets every setting.
- **Failures never block drydock**: a missing file means defaults. An unreadable or malformed file, or one written by a newer drydock, means defaults and one warning in the status line at startup. A failed save shows one warning per session; drydock keeps running and keeps the setting for the session.
- **Several instances**: each drydock reads the file once at startup; the last one to save wins. Running instances do not pick up each other's changes.
- **Quitting keeps the last change**: on quit, drydock waits up to 2 seconds for a save still in progress.
- The file is read only when the TUI is about to start: `-version`, `-h`, flag errors, context errors and an unreachable engine never touch it.

Out of scope: a user-edited configuration file, settings per Docker context, saving anything else (themes, keybindings, the last view, filters, marks), a reset flag or key, and syncing settings between running instances.

## Capabilities

### New Capabilities

- `saved-preferences`: which settings drydock remembers, when they are saved and loaded, where the file lives, its format, how an unusable or newer file and failed saves are handled, and how concurrent instances interact.

### Modified Capabilities

- `container-management`: "Stats toggle" and "Stats sort cycle" start from the saved settings instead of always off and name. "Stats setting applies to every containers view" and "Stats sort applies to every containers view" are replaced by "Stats setting shared and saved" and "Sort order shared and saved", which keep their session-wide scenarios and turn "Not saved between runs" into "Saved between runs" (a MODIFIED block cannot drop a scenario, so they are removed and re-added under new names). "Toggle stopped containers" makes the root containers view start in the saved mode.
- `image-management`: "Toggle dangling images" starts in the saved mode instead of always hiding dangling images.

## Impact

- New package `internal/prefs`: resolves the state file path from the environment, loads and validates the file, and saves it atomically (temporary file in the same directory, then rename), serializing saves so an older write never replaces a newer one.
- `internal/ui/views/resources.go`: `Prefs` gains the two `a` settings; `Resources` takes the loaded settings and a save function instead of creating an empty `Prefs`.
- `internal/ui/views/containers.go`, `images.go`: the root views start from and update the shared settings, and return a save command when `t`, `o` or `a` changes a remembered setting.
- `internal/ui/model.go`: a way to show a status message at startup (the load warning).
- `cmd/drydock/main.go`: loads the settings after flag parsing, passes them to the views; `deps` gains the state file location so tests never touch the real home directory.
- `README.md`: a section on what is remembered, where, and how to reset it; the "not saved" wording for `t` and `o` changes.
- Tests: path resolution, load and save round trips, malformed, partial, unknown-value and newer-version files, write failures, save ordering, startup from saved settings, root-view reopening, drill-downs unaffected, and the one-warning rules. Existing goldens should not change, since tests start without saved settings.
- No new dependencies (`encoding/json` from the standard library).

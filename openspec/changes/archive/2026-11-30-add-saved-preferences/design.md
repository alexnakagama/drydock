# Design

## Context

See proposal.md for the motivation and `specs/saved-preferences/spec.md` for the behavior.

`views.Resources(st)` creates one `*views.Prefs` (`Stats`, `Sort`) and hands it to every root view constructor; drill-downs receive the same pointer, so a change in any containers view applies everywhere for the session. `Prefs` documents an invariant: a `Sort` other than `sortName` implies `Stats`. `containersView.toggleStats` and `cycleSort` are the only writers of `Prefs`, and both run on the Bubble Tea update goroutine.

The `a` modes are not in `Prefs`: `containersView.all` is set by the constructor (false for the root view, true for drill-downs, whose `match` is non-nil) and flipped in `handleKey`; `imagesView.all` starts false. `:name`, the resource numbers and `Tab` call the resource's `New`, so they rebuild the root view from scratch.

Views report status through commands: `ui.Success(text)` and `ui.Error(text)` return a `statusMsg`. There is no warning kind; `statusError` has the longer time to live. The model has functional options (`ui.WithContext`) and an `Init` that batches the top view's `Init`.

`cmd/drydock/run` parses flags, returns early for `-version`, then resolves the context, builds the service and pings it before `runTUI` → `newModel` → `views.Resources(st)`. `deps` already injects the context resolution and service so tests do not touch the real environment.

## Goals / Non-Goals

**Goals:**
- All file I/O in one small package with no UI dependencies, testable against a temp directory.
- Views stay free of I/O: they update the shared `Prefs` and return a command; the write happens off the update goroutine.
- With no settings file (every existing test), drydock behaves and renders exactly as today.

**Non-Goals:**
- A general settings or configuration framework. The file holds four values; its schema is versioned so it can grow, but nothing is built for settings that do not exist yet.
- File locking or change notification between instances.

## Decisions

### A new package `internal/prefs` owns the file

It exports:

- `Settings{Stats bool; Sort string; ContainersAll, ImagesAll bool}`, the persisted values, with `Sort` one of `"name"`, `"cpu"`, `"mem"`. Strings rather than the views' `sortOrder` keep the file format independent of an unexported enum.
- `Path(env Env) (string, bool)`, where `Env{Getenv func(string) string; LookupHome func() string}`: `$XDG_STATE_HOME/drydock/state.json` when the variable is an absolute path, else `<home>/.local/state/drydock/state.json`, where home is `$HOME` when set and otherwise `LookupHome()` (the user database, `user.Current().HomeDir`, as `dockerctx.lookupHome` does, so drydock finds the same home directory as the context resolution); a relative or empty home gives `false`. Both functions are injected, so tests never read the real environment or user database. `os.UserConfigDir`/`os.UserCacheDir` are not used: Go has no state-directory helper, and on macOS they point under `~/Library`, which the proposal rejects.
- `Load(path string) (Settings, LoadResult)`: a missing file returns defaults and `LoadOK`. Otherwise it returns defaults and `LoadIgnored` (with the error, for the warning text) for a path that is not a regular file, a read error, a file over 64 KiB, invalid JSON, a top level that is not an object, or a `version` that is missing, not an integer, or below 1; and defaults and `LoadNewer` for a `version` above the one this build writes.

  `Load` must never block, since it runs before the TUI starts. It opens the path with `O_RDONLY|O_NONBLOCK` (so opening a FIFO with no writer returns at once), then `f.Stat()` on the open descriptor and rejects anything that is not a regular file before reading, which also closes the race between a separate `Stat` and `Open`. It reads through `io.LimitReader(f, 64<<10+1)` and treats more than 64 KiB as `LoadIgnored`, so a symlink to `/dev/zero` cannot make it read forever. Symlinks to regular files are followed when reading.
- `Saver`: built from the path and the load result; it is the only writer.

Alternative: putting the I/O in `cmd/drydock`. Rejected because the views need a save hook anyway, and keeping path, format and atomic-write logic together makes the edge cases testable in one place.

### File format: versioned JSON, decoded field by field

```json
{
  "version": 1,
  "containers": { "stats": true, "sort": "cpu", "all": false },
  "images": { "all": true }
}
```

Grouping by view leaves room for later settings without a format change. Decoding goes through `map[string]json.RawMessage` at each level, so a field or a whole group with the wrong JSON type (`"containers": 5`) or an unknown value (`"sort": "disk"`) takes its defaults without discarding the others and without a warning, as "Unrecognized values" requires. Unknown keys are ignored. Only the top level and `version` decide whether the file is usable. The writer always writes every field with `json.MarshalIndent`, so the file is readable if someone looks at it.

`Load` does not apply the sort-implies-stats invariant: `views` does it when it builds `Prefs` from `Settings`, which is where the invariant is already documented and enforced.

Alternative: TOML or YAML. Rejected: the file is not meant to be edited, and JSON needs no dependency.

### Atomic, private writes

A write does `os.MkdirAll(dir, 0o700)`, `os.CreateTemp(dir, ".state-*.json")` (mode 0600), writes the JSON, `Sync`, `Close`, then `os.Rename` over `state.json`; on any error after creating the temp file it removes it. Rename within one directory is atomic on Linux and macOS, so a crash or a full disk leaves the previous file. `MkdirAll` does not change the mode of a directory that already exists; drydock does not chmod directories it did not create.

If `state.json` is a symlink, the rename replaces the link with a regular file rather than writing through it. That is acceptable for a state file and avoids following links, but it breaks a dotfiles setup that links `state.json` into a repository; the README says so. A symlinked `drydock` directory keeps working, since `MkdirAll` and `CreateTemp` follow it.

### Save ordering: sequence numbers assigned on the update goroutine

`Saver.Prepare(s Settings) func() error` runs on the update goroutine when a setting changes: it increments a counter and returns a closure carrying that sequence number and a copy of `s`. The view wraps the closure in a `tea.Cmd`. Bubble Tea runs commands concurrently, so two quick presses can write out of order; the closure takes the saver's mutex and writes only if its sequence number is above the last one written, so the file always ends with the latest change (spec "Rapid changes").

Alternative: a single background writer goroutine with a channel. Rejected as more machinery (lifecycle, shutdown) for the same guarantee.

### Waiting for pending saves at exit

`runTUI` does not wait for commands still in flight when the program exits (see its doc comment), so a write prepared just before `q` could be lost when `main` reaches `os.Exit`, or never run at all if Bubble Tea exits before starting the command. So `Prepare` also records the settings and sequence number of the newest change in the saver. `Saver.Flush(timeout time.Duration)` marks the saver closed (closures that start afterwards return without writing) and, under the same mutex, writes the newest recorded settings if their sequence number is above the last one written, giving up after `timeout`. `runTUI` calls `saver.Flush(2 * time.Second)` after `p.Run()` returns and before stopping the store. The timeout bounds a slow disk: a write abandoned at that point leaves either the old file or the new one, because of the atomic rename. Flush shows no warning (the TUI is gone); its failure is silent, like an abandoned write.

### One warning per session for failed saves

The closure returns the write error only the first time a write fails in the session (an atomic flag in the `Saver`), and nil afterwards; later writes are still attempted. The view's command turns a non-nil error into `ui.Error("settings not saved: " + reason)`. Success shows nothing, so pressing `t` gives no new status noise. The flag is per session, not per failure streak: after a success, a later failure stays silent (spec "Failure after a success"), because a disk that fails intermittently would otherwise keep interrupting.

### `views` wiring

- Inside `views`, the package is imported as `settings "github.com/alexnakagama/drydock/internal/prefs"`, because `prefs` is already the name of the local in `Resources` and of parameters in `NewContainers`, `newContainersView`, `NewImages` and `newImagesView`; with the alias, none of them needs renaming.
- `Prefs` gains `ContainersAll` and `ImagesAll`, plus an unexported `saver` (the `*prefs.Saver`, nil when not saving). The shared pointer already reaches every view, so no constructor signature grows.
- `Resources(st *store.Store, initial prefs.Settings, saver *prefs.Saver)` builds `Prefs` from `initial` (mapping the sort string, applying sort-implies-stats) instead of `&Prefs{}`. Test callers pass `prefs.Settings{}` and nil, which is today's behavior.
- `Prefs.save() tea.Cmd` builds `Settings` from the current values and returns the command from `saver.Prepare`, or nil.
- `toggleStats` and `cycleSort` batch `v.prefs.save()` with their existing stats command.
- `newContainersView` drops its `all` parameter: after `orNewPrefs`, it sets `all = prefs.ContainersAll` when `match == nil` (the root view) and `all = true` otherwise. `match == nil` is the one test for "root view", used both there and in `handleKey`. On `a`, the root view sets `prefs.ContainersAll = v.all` and returns `prefs.save()`. A drill-down still starts in all mode and its `a` never touches `Prefs`. Test helpers that called `newContainersView(..., nil, false, ...)` lose the boolean.
- The images view starts with `all = prefs.ImagesAll`; `a` sets `prefs.ImagesAll` and returns `prefs.save()`.

Because `Resources` is the only place a root view's `New` gets its `Prefs`, reopening with `:containers`, a number or `Tab` reads the session value, which is what "Root views start in the remembered mode" asks for.

### Startup warning through a model option

`ui.WithStartupError(text string) Option` stores a message that `Model.Init` batches as `Error(text)`, so it shows once in the status line when the TUI starts and expires like any error. The load warning reads `saved settings ignored (<path>): <reason>`, using `docker.SanitizeText` on the path and reason, as other user-visible error text does. A `LoadNewer` file uses the reason `written by a newer drydock`.

### `cmd/drydock`

`deps` gains `prefsEnv prefs.Env` (default `os.Getenv` and the user-database lookup). `run` resolves the path and loads the settings after the connection check succeeds and before `runTUI`, so `-version`, `-h`, flag errors, context errors and an unreachable engine never touch the file (spec "Settings read only when the UI starts"). `runTUI` and `newModel` take a `startup` struct holding the loaded settings, the saver and the optional warning, and `runTUI` flushes the saver after `p.Run()`. The callers to update are `main.go` (`runTUI`, `newModel`), `main_test.go:499` (`newModel(st, svc)`, which passes a zero `startup`), and `resources_test.go` (`Resources(st)` in four places). Tests set `prefsEnv` to a temp `XDG_STATE_HOME` and a `LookupHome` that fails the test if called.

## Risks / Trade-offs

- [A persisted stats-on setting makes every start poll the engine for stats] → Stats are already read only while a containers view with stats on is on screen, and only for its running containers; the user can press `t` once to stop it.
- [Reopening the root containers view no longer always resets `a` to running-only] → This is the requested behavior; the spec records it and the README will say so.
- [Last-writer-wins across instances can drop a change made in another window] → Accepted for four cosmetic toggles; documented in the spec and README.
- [The startup warning can be hidden if another status message arrives right away] → It is shown with the error time to live at `Init`, before any user action; an engine connection change replacing it is rare and harmless.
- [The one save warning can be replaced by another status in the same instant (for example an engine action's result), and is then never shown] → Accepted: the setting still changes and later saves are still tried. Re-arming the warning from the model would need a status-shown callback for a rare case.
- [The two container-management requirements are removed and re-added under new names, so anything referring to "Stats setting applies to every containers view" or "Stats sort applies to every containers view" by name stops matching] → Only these specs refer to them; the archive step must sync the REMOVED and ADDED blocks together.
- [A file in a format a newer drydock wrote is never updated by an older one] → Intentional, so a downgrade cannot destroy newer settings; the user sees the warning and can delete the file to reset.

## Migration Plan

No migration: earlier versions wrote no file, so the first run of this version starts with the defaults, as before. Rolling back to an earlier version ignores the file. Deleting `state.json` resets every setting.

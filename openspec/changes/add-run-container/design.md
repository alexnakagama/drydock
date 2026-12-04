# Design

## Context

The proposal (Why) explains the motivation; the requirements are in `specs/container-creation/spec.md`. This section covers only the existing structure the design has to work within.

- **Dialogs are root overlays.** `ui.Prompt` and `ui.Confirm` ask the root model (`internal/ui/model.go`) to open an overlay. The overlay closes as soon as it is submitted (`handleOverlayKey`), and its callback's result is a fire-and-forget command. An overlay has no way to stay open while an engine call runs, or to show that call's error afterwards. Both of those are requirements here.
- **Views own their state, and the stack routes to them.** A view on top that reports `InputFocused()` receives every key except Ctrl+C (`handleKey`), and pastes too (`handleInput`). The mouse is already inert apart from footer hints (mouse-input, "Mouse follows the keyboard's focus rules"). Every view receives non-key messages through `broadcast`. Requests a view makes (`Push`, dialogs) carry its origin and are dropped once the view is no longer on top.
- **Actions.** `store.ActionWith` runs a function against the service with a timeout and returns a `store.ActionResultMsg`, which the root turns into a status message. Errors carry display-safe text (`Store.ErrorText`), so endpoint credentials never reach the screen.
- **Service rules** (`internal/docker/service.go`): option types belong to `package docker`, data types come from `github.com/moby/moby/api`, and every identifier is validated before it reaches the SDK (`validate.go`).
- **Precedents for check-then-act.** The images view's delete re-inspects the reference and refuses when it now points to another image. The volumes view's create rejects an existing name from the snapshot before calling the engine.

## Goals / Non-Goals

**Goals:**
- Parsing the input is a pure function from the form's raw strings to a `docker.ContainerCreateOptions` or a field-tagged error. It is table-tested and does not need the UI or an engine.
- The engine sees only input that passed drydock's checks. Every string that becomes part of a request path is validated, as it is today.
- The root model gains only small, general capabilities (`Pop`, `ReplaceTop`) and no knowledge of the form.
- The root's rendering is unchanged. Because the form counts as a focused text input, the footer shows the existing input group (`enter`, `esc`) and no view hints, exactly as for a filter (tui-navigation, "Footer hints fit the terminal width", scenario "Input focused"). The only existing output that changes is the images view's footer and help, which gain `r run`.

**Non-Goals:**
- A general-purpose form component for other views. The form is built for this one view; it can be extracted when a second user appears.
- Pulling a missing image, or creating from a reference that is not local.
- Showing the engine's create warnings (for example, a kernel without swap limit support). They are ignored, as they are for every other drydock action.

## Decisions

### 1. The run form is a pushed view, not a root overlay

`r` pushes a `runView` (`internal/ui/views/run.go`). The view holds the field inputs, the focus, the error line and the in-flight run, and it reports `InputFocused() == true` for as long as it is on top. As a result, the root sends it every key, Esc included, and blocks the mouse apart from footer hints (`model.go` `handleKey`, `mouse.go`), without any root change for routing. The view renders its form into the content area, inside the existing frame.

The cost is the footer: while the top view is input-focused, `footerLayout` (`render.go`) shows only the input group and never the view's `KeyHelp`. The form therefore does not depend on the footer for its own keys. It draws a muted key line below its fields instead (see §3). `KeyHelp` still returns the form's bindings, for consistency and for future use, but nothing renders them today.

*Alternative: an optional root interface that lets an input-focused view supply its own footer hints.* This would change the footer requirement for every input and add golden churn, for one view.

*Alternative: a multi-field overlay in the root (`ui.Form`).* This would need a new overlay kind, a way to keep the overlay open across an async result, and a route for that result back into the overlay. Each of those generalizes the root for one feature. A view already has all three for free: it owns state, it receives broadcasts, and it closes with the stack.

*Alternative: a chain of single-line prompts.* This cannot show an error next to the field it concerns, and loses everything typed when one step fails.

### 2. `ui.Pop()` and `ui.ReplaceTop(v)` commands

These are two new request messages, tagged with their origin like `pushMsg`. The root accepts one only when `fromTop(origin)` holds and no overlay is open. Otherwise `Pop` is dropped, and `ReplaceTop`'s view is closed without being shown (as a dropped `Push` view is today). `ReplaceTop` is `pop()` followed by `push(v)` in one update, without calling `setActive(true)` on the revealed view. The images view is not `Activatable`, so this changes nothing for the run form. It keeps `ReplaceTop` correct in general, though: for a containers view underneath, a brief activation would start and immediately stop its stats streams. After quit, a `replaceTopMsg` closes its view, as a `pushMsg` does (`model.go`, the quitting branch of `Update`). As with `Push`, a request without an origin (issued inside `tea.Sequence`, or by the root) is accepted by `fromTop(0)`. Views must use `tea.Batch`, as the `ui` package already documents. The form uses `Pop` for Esc, and `ReplaceTop` after a successful run.

*Alternative: let Esc fall through to the root's Back handling.* The root never sees Esc while a view has input focus, and changing that rule would affect the filter and the log search, which consume Esc themselves.

### 3. Field model

The form has four `textinput.Model` fields (made with `components.NewInput` and `StyleField`, so they look like the prompt's field) and two value fields: `restart` (an index into the four policies) and `remove bool`. Focus is an index from 0 to 5. Only the focused text input is `Focus()`ed, so only one cursor is drawn (static: `StyleInput` turns blinking off). A `tea.BackgroundColorMsg` restyles all four inputs with `StyleField`. `NewInput` caps input at 512 characters, which is too short for ENV or VOLUMES lists, so the form raises `CharLimit` to 4096 on its inputs. Input widths follow the content width: `fitInput` (`components/prompt.go`) is exported as `components.FitInput` and called for every input on `SetSize`, so a resize keeps each cursor visible.

Layout, top to bottom: `IMAGE  <name>` (static and muted; the row's `name()`), then one line for each field (`▌` in the selection marker column before the focused field, the label in a fixed 8-cell column, then the input or value), a blank line, the muted key line (`tab/↓ next field · shift+tab/↑ previous field`, plus `· space change` while RESTART or REMOVE is focused), and the error line. When the content area is shorter than those lines, the view scrolls by whole lines to keep the focused field (and the error line, when present) shown. There is no scrollbar: the view implements none of `Positioner`, `Scroller` or `Windower`.

Keys come from a new `keys.RunForm` map: `Submit` (enter), `Next` (tab, down), `Prev` (shift+tab, up), `Cancel` (esc), `CycleNext` (space, right) and `CyclePrev` (left). The cycle keys are used only on RESTART (which they move forward or back, wrapping) and REMOVE (which any of them toggles). `KeyHelp` returns Submit, Next, Prev and Cancel with the help texts `run`, `next field`, `previous field` and `cancel`. When a text field is focused, Space, Left and Right go to the text input, so they type a space or move the cursor there.

### 4. Parsing lives in `internal/docker` and is pure

`docker.ParseRunInput(RunInput) (ContainerCreateOptions, *RunInputError)`, in a new `internal/docker/runinput.go`. `RunInput` holds the raw strings plus the restart and remove values. `RunInputError` names the field (`Field` enum) and holds a message. The parser lives in `docker` rather than `views` because the validators it builds on (`ValidateVolumeName`, `ValidateImageRef`) and the API types are there, and because the SDK implementation re-validates the same options. The view only maps `Field` to a focus index.

- **Splitting:** a small splitter (`splitEntries`) on Unicode whitespace that honours `'…'` and `"…"` (no escapes inside single quotes; `\"` and `\\` inside double quotes) and reports an unclosed quote. No new dependency: `shlex`-style libraries bring variable expansion and comment handling that drydock does not want.
- **Ports:** the parser splits `[ip:]host:container[/proto]` itself. IPv6 is accepted only in brackets. The IP is parsed with `netip.ParseAddr`, and an address with a zone is rejected. The parser checks every port as a decimal integer in range itself (container 1–65535, host 0–65535) and the protocol against `tcp`/`udp`/`sctp`. `network.ParsePort` (api `types/network/port.go`) validates neither: it accepts port 0 and any protocol string. The checked values are turned into a `network.Port` with `network.PortFrom(num, proto)`. Anything containing `-` in a port position is rejected as a range. The result fills `ExposedPorts` and `PortBindings`; a bare container port gets a binding with an empty `HostPort` (engine-chosen), as `docker run -p 80` does.
- **Env:** `KEY=value` with a non-empty KEY and no NUL anywhere. Duplicates collapse to the last value, keeping first-seen order for a stable request.
- **Volumes:** split on `:` into 2 or 3 parts, where the third part is `ro` or `rw`. The target must be absolute (`path.IsAbs`, with forward slashes, since the engine is Linux). The source must be absolute, or else valid under `ValidateVolumeName` and free of `/`. Control characters are rejected. The result becomes `HostConfig.Binds` strings, which have the same semantics as `docker run -v`, including the engine creating a missing bind directory and a missing named volume.
  *Alternative: `HostConfig.Mounts`.* This would be typed, but a bind mount fails when the host path is missing, unlike `-v`, which users will expect.
- **Restart/remove:** `RestartPolicy{Name: mode}`. For `on-failure` the retry count is 0 (unlimited, the engine default). Remove on, combined with a policy other than `no`, is a `FieldRemove` error, checked here so that the engine's less clear message never appears.

### 5. `Service.ContainerCreate`

```go
// ContainerCreateOptions configures ContainerCreate.
type ContainerCreateOptions struct {
    Name         string // "" lets the engine generate one
    Image        string // reference or ID, recorded as the container's image
    Env          []string
    ExposedPorts network.PortSet
    PortBindings network.PortMap
    Binds        []string
    Restart      container.RestartPolicyMode
    AutoRemove   bool
}
ContainerCreate(ctx context.Context, opts ContainerCreateOptions) (string, error) // container ID
```

The SDK implementation validates `Name`, when not empty, with a new `ValidateContainerName`. This follows the engine's own name rule, `^[a-zA-Z0-9][a-zA-Z0-9_.-]+$`, so a name needs at least two characters, unlike `ValidateContainerID`, which also accepts one-character IDs. It validates `Image` with `ValidateImageRef`. Then it calls `client.ContainerCreate` with a `container.Config` (no `Tty`, no `OpenStdin`, no `Attach*`) and a `container.HostConfig`. Nothing else is set, so the image's command, entrypoint, working directory, user and healthcheck apply. The fake records the call, rejects a duplicate name with a conflict error (`cerrdefs.ErrConflict`), resolves the image with its existing resolver (tags and hex IDs, extended to `repo@sha256:` digest references so digest rows can be tested), adds a `created` container whose `Image` is the given reference and whose `ImageID` is resolved from its images, and emits a `create` event. `ContainerStart` already exists in both implementations.

### 6. Run sequence and the moved-tag check

The run is one command, `ui.Track("running "+name, cmd)`, where `name` is the row's display name (`imageRow.name()`, a short ID for a dangling image; `shortRef` for digest references). The engine only ever gets the real `ref`. `cmd` calls `st.Do` with a context bounded by a new `runTimeout` constant (2 minutes), derived from `context.Background()` as the exec and inspect views do. The store's own action timeout is private to it. It does the following:

1. When the row's ref is not its image ID: `ImageInspect(ref)`. If the inspected ID differs from the row's image ID, it fails with "`<ref>` now refers to a different image; nothing was created". The same check and wording as delete.
2. `ContainerCreate` with `Image: ref`. A digest or dangling row passes the digest reference or the ID, which is what that row addresses.
3. `ContainerStart(id)`. On failure, it calls `ContainerRemove(id, Force: true, RemoveVolumes: true)` with a fresh 10-second context derived from `context.Background()`, so a timed-out start still cleans up. `RemoveVolumes` removes only the anonymous volumes the image's `VOLUME` lines created for this container. Named volumes stay. A not-found error, or a conflict saying that removal is already in progress, counts as success: the engine removes an `AutoRemove` container itself when its start fails. It then reports the start error, plus "container `<name>` was left behind" if the removal really failed.

The command returns `tea.Batch(status, result)`:

- `status` is `ui.Success("run "+name+": started "+container)` or `ui.Error("run "+name+": "+reason)`. It is not origin-filtered, so the outcome is reported even after the form is gone.
- `result` is a `runResultMsg{form: id, containerID, name, err}`. `form` is the view's ID from the package-wide `nextViewID()` (`containers.go`), so a result never reaches a later form opened on the same image. On error, the form shows `✗ <reason>`, using `store.ErrorText` for engine errors, and focuses the field when the error is a `RunInputError`. On success, it issues `ui.ReplaceTop(containersDrillDown)`.

Before that command is built, the form runs the local checks synchronously: `ParseRunInput`, then the name check against `snap.Containers()` (the names without their leading `/`). If either fails, the command is never built.

Track's warning about batches does not apply: the blocking work finishes before the batch is returned.

*Alternative: `st.ActionWith`.* Its `ActionResultMsg` carries only a label and text, so the form could not match its own result reliably or receive the created container's ID.

### 7. Selecting the new container in the drill-down

This is a new `ContainersOption`, `WithPendingSelect(id string)`. On each `refresh`, while the pending ID is set: if a row with that key is listed, `table.Select(id)` is called and the pending ID is cleared. Any user input that changes the selection clears it first, so the user's choice always wins. The view compares `table.Selected()`'s key before and after each key press, `Wheel`, `ClickLine` and `Seek`, and clears the pending ID when the key differs. A refresh keeps the selection on the same key, so it is not mistaken for user input. The drill-down is the one `imagesView.showContainers` builds (all mode, filtered on the image ID), so a container that exits and is removed on exit is never selected, and nothing breaks.

### 8. Images view entry point

This adds `keys.Images.Run` (`r`, help `run`). It is inserted in `KeyHelp` after `inspect`, and disabled with no row selected, like `inspect`. It is also added to `ImagesMap.Bindings()` so that the help overlay lists it. `r` has no other meaning in the images view, and `KindOf` classifies it as an action.

## Risks / Trade-offs

- [Bind-mount sources are host paths on the engine's machine. With an `ssh://` or `tcp://` context, `/srv/conf` names a path on the remote host.] → The form's placeholder and the README say "host path on the engine's machine". That is the same semantics as `docker run -v` against a remote context.
- [Spaces separate list entries, so a path containing spaces must be quoted.] → The README documents quoting. An unclosed quote is reported, not guessed at.
- [The form re-implements a subset of `docker run`'s flag parsing, which can drift from the CLI's edge cases.] → The accepted grammar is small and documented. Anything outside it is rejected, not passed through.
- [Removing the container after a failed start differs from `docker run`, which leaves it `created`.] → This is deliberate: in a form you retry, so a leftover container would block the retry with a name conflict. The removal only targets the ID this run created.
- [The name check against the snapshot can race with another client creating the same name.] → The engine still refuses with a conflict, which the form shows like any other engine error.
- [A long-running create (a slow engine) leaves the user waiting with the form open.] → The in-progress indicator is shown, Esc leaves the form, and the outcome still reaches the status area. `runTimeout` bounds the wait.
- [The run's context derives from `context.Background()`, so quitting drydock mid-run does not cancel the request.] → The same is true of the exec and inspect views. The process exits anyway, and the engine finishes or abandons the request on its own side.
- [The engine's own behaviour on a failed start of an `AutoRemove` container (removing it itself) is taken from moby's daemon and was not verified in this repository.] → The cleanup treats not-found and removal-in-progress as success either way, and the integration test (task 2.3) covers a failed start with REMOVE on.

## Migration Plan

This is additive. There is no data or settings change, and saved preferences are untouched. To roll back, revert the change.

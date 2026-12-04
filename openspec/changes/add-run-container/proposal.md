# Proposal

## Why

drydock can start, stop, inspect, shell into and delete containers that already exist, but it cannot create one: the only way to get a new container is to leave for `docker run`. Of the day-to-day Docker workflows, this is the largest one drydock does not cover. The images view already lists the images a container would be created from, and the event stream already shows a new container live, so the missing piece is the form and the create call.

## What Changes

- In the images view, `r` on the selected image opens a **run form** for that image. The form is a view pushed onto the stack (breadcrumb `images > <image> > run`), not a dialog.
- The form has these fields:
  - **NAME** (optional; when empty, the engine generates one)
  - **PORTS** (`[host-ip:]host-port:container-port[/proto]`, or `container-port[/proto]` to publish on an engine-chosen host port)
  - **ENV** (`KEY=value` entries)
  - **VOLUMES** (`source:target[:ro]`, where the source is an absolute host path or a volume name)
  - **RESTART** (`no`, `on-failure`, `unless-stopped`, `always`)
  - **REMOVE** (remove the container when it exits)
- Entries in the list fields are separated by spaces, and quotes group an entry that contains spaces.
- Enter creates the container and starts it, detached. drydock checks the input before calling the engine. A mistake is shown inside the form, under the fields, with the field focused and every value kept. An engine failure is shown the same way and also in the status area.
- If the engine creates the container but cannot start it (for example, the host port is in use), drydock removes the container it just created, so fixing the form and pressing Enter again does not hit a name conflict.
- On success, the form is replaced by the image's containers drill-down (the view Enter opens), with the new container selected once it is listed. The status area reports the container's name.
- The run uses the image the row showed. If the row's tag has been moved to another image since, nothing is created, and the form says why.
- The `r run` hint is added to the images view's footer and help overlay.
- New `docker.Service` method `ContainerCreate`. The fake service implements it too.
- New root commands let a view pop itself, or replace itself with another view. A command is dropped when the view that issued it is no longer on top.

Out of scope for this change:

- networks, command or entrypoint override, resource limits, healthchecks, user and working directory, labels, and TTY or attached runs;
- port ranges, and `-e KEY` without a value (that form would copy drydock's own environment to the engine);
- running an image by a reference that is not local (pull first with `p`);
- mouse input inside the form, apart from footer hints.

## Capabilities

### New Capabilities
- `container-creation`: covers creating and starting a new container from an image: the run form, its fields and input syntax, validation, failure handling and what the user sees after a successful run.

### Modified Capabilities
- `tui-navigation`: "Text input takes precedence over global keys" now names the run form among the inputs that take every printable key, so `q`, `:`, `?`, digits and Tab do not act globally while it is open.

## Impact

- `internal/docker`: `Service.ContainerCreate` with a drydock-owned options type, its SDK implementation, input checks next to the existing validators, and an integration test against a real engine.
- `internal/docker/dockerfake`: `ContainerCreate` (name conflicts, `created` state, events) and a method constant.
- `internal/ui`: `Pop` and `ReplaceTop` commands (origin-tagged like `Push`) and their handling in the root model.
- `internal/ui/keys`: `Images.Run` (`r`) and a `RunForm` keymap.
- `internal/ui/views`: a new run form view and its input parsing; the images view's `r` key and hint; a containers view option to select a container once it is listed.
- `README.md`: a "Running a container" section.
- No new module dependencies: port parsing uses `github.com/moby/moby/api/types/network`, which drydock already requires.

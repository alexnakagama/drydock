# Design

## Context

The root model (`internal/ui`) owns the screen layout. `render()` draws the frame around the top view's `View()`. The frame's right side is the scroll track, built from the optional `Windower` and `Scroller` interfaces. `contentSize()` is the single source of the size every view on the stack gets through `SetSize`. Views (`internal/ui/views`) own their data: each list view holds the latest `store.Snapshot` and its `components.Table` selection. The containers view also holds the latest stats batch. Remembered settings live in `views.Prefs`, one pointer shared by every view. Changes are written through `Prefs.save()` and `prefs.Saver`. The root package does not know about prefs.

The widest containers layouts need 96 cells plus the 2-cell gutter, which is 98 columns: the content width of a 100-column terminal inside the frame. Below that, the table truncates cells.

## Goals / Non-Goals

**Goals:**
- Keep the root as the only owner of the layout. Views provide pane content but never draw the border, the divider or the split.
- Make the pane's content a pure function of state the view already holds, so live updates come for free and tests need no engine.
- Leave every layout narrower than 139 columns, and every existing golden, byte-identical.

**Non-Goals:**
- A focusable or scrollable pane, keyboard navigation inside it, or a pane for logs and inspect.
- Any new store index or engine call.

## Decisions

### 1. A `Detailer` interface, detected by type assertion

```go
// Detailer is implemented by list views that can describe their selected row.
type Detailer interface {
    // Detail returns the pane title (the selected row's name, "" when none)
    // and its sections. ok is false when no row is selected.
    Detail() (title string, secs []components.DetailSection, ok bool)
}
```

This follows the pattern of `Positioner`, `Windower`, `Marker` and `Activatable`. The root calls it at render time, so the pane always reflects the view's current snapshot, stats and selection. No message plumbing is needed, which is how "Live content" is met.

*Alternative considered:* a `DetailMsg` pushed by views on every change. It is more code, it can be stale for a frame, and it duplicates state the view already holds. Rejected.

*Alternative considered:* views render the pane themselves within their own `View()`. Every view would duplicate the split, and the root could not place the scrollbar on the divider. Rejected.

### 2. Data model for pane content: plain sections and fields

`components.DetailSection{Title string; Fields []DetailField}` and `DetailField{Label string; Values []DetailValue}`. A `DetailValue` is either plain text or text with a tone, used for state glyphs (`●` running in the running color) and for the meter (a pre-rendered `components.Bar` string with its tone). Labels are upper case, like column headers (`IMAGE`, `PORTS`). An empty `Values` slice renders as `-`.

`components.RenderDetail(secs, width, height) []string` lays the sections out:
- the section-title rule as in the help overlay (`── Network ──…`, muted)
- labels muted and padded to the widest label in the section
- values cut with `components.Truncate` (which adds `…`)
- one line per value
- a blank line between sections
- the `+N more` cut when the lines exceed `height`

It returns exactly `height` lines of exactly `width` cells, so the root can join them without measuring. It is a pure function with its own table tests.

Views call `docker.SanitizeText` (or `components.Clean`) on every engine string they put in a value. `RenderDetail` also runs `components.Clean` on every label and value. This is the same double-guard the help overlay uses for key help.

### 3. Split geometry lives in the root

New constants in `render.go`: `minListWidth = 98`, `minPaneWidth = 38` and `maxPaneWidth = 60`. The pane shows when `showFrame()`, the pane is turned on, and the top view implements `Detailer` — the "Detail pane shown on wide terminals" requirement's conditions — and `m.width-2-1-minListWidth >= minPaneWidth`, i.e. `width >= 139`. Then:

```
inner     = width - 2
paneWidth = min(maxPaneWidth, inner - 1 - minListWidth)
listWidth = inner - 1 - paneWidth
```

The pane's width is as the spec states, and the list never gets less than 98 columns.

`contentSize()` returns `listWidth` while the pane is shown. Because that now depends on the top view, `contentSize()` changes whenever the top changes. Three rules keep this safe:

- `paneShown()` returns false when `len(m.stack) == 0`. `replace` calls `m.Close()`, which sets `m.stack = nil` (model.go:244), before it sizes the new view. Without this guard, `m.top()` would panic there.
- `push` and `replace` size the new view only *after* it is on the stack (today they call `v.SetSize(m.contentSize())` before appending, model.go:576-602), so `contentSize()` answers for the view being sized. `Init` still runs after `SetSize`, as the `View` contract requires.
- A new `resizeTop()` re-sizes the top view after `pop`, after a tab switch, after the `v` toggle and on `WindowSizeMsg`. On `WindowSizeMsg` the existing loop still sizes every stacked view (with the top's answer); `resizeTop()` then runs last. A view below the top may hold a stale width, and is re-sized when it becomes the top.

`SetSize` is cheap, so `resizeTop` may call it unconditionally.

### 4. Frame drawing with the divider

`render()` gains a pane branch inside `case m.showFrame()`:
- Top edge: the list's part is `framePathTop(listWidth+2, …)` with `┬` as its right corner (`╭` + listWidth cells + `┬`). `frameTop` and `framePathTop` gain a `right` corner parameter, since `frameTop` hardcodes `╮` (render.go:358); every existing caller passes `╮`. The pane's part is `paneWidth` cells + `╮`, built by `components.EdgeLine(paneWidth+1, "", "╮", title, "", …)`. If `EdgeLine` cannot take an empty left corner, a small `edgeSegment` helper is added next to it in `components/edge.go`. The two parts total `listWidth+paneWidth+3 = width`. Nothing is stripped from rendered strings.
- Content lines: `│` + list line + reset + track + pane line + reset + `│`. `track` is the existing thumb logic computed against the list's lines. The outer right side is always the plain border.
- Bottom edge: `╰` + `─`×listWidth + `┴` + `─`×paneWidth + `╯`.

The no-pane branch is the current code, unchanged. That keeps existing goldens identical. A test asserts that every body line, the top and bottom edges included, is exactly `width` cells wide with the pane shown, at 139, 160 and 200 columns.

Overlays are still placed over the whole body afterwards, so a dialog may cover the pane, as it covers the frame today.

### 5. The `v` key is owned by the root, persisted through a callback option

`keys.Global.Detail = key.NewBinding(key.WithKeys("v"), key.WithHelp("v", "details"))` is a global binding. It is *not* added to `switchKeys`, because `TestSwitchHelpMatchesSwitchKeys` requires those to be exactly the switching keys. It is not added to `Global.Bindings()` either, so `TestKindOf`'s count of 6 holds; the help overlay lists it under Toggles instead. A new `TestDetailKeyReserved` checks `v` against every view keymap and the marking keys, the way `TestSwitchKeysReserved` does for the switch keys. `Global.Detail` is also added to the hand-written global lists in `TestSwitchKeysReserved` and `TestMarkKeysDistinct` (keys_test.go:45, 240). In `handleKey`, after the input-focus check, `v` is matched only when `m.top()` is a `Detailer`. Otherwise the key falls through to the view, which ignores it. That gives "does nothing in logs/inspect" without a special case.

The root stores `detail bool` and `onDetail func(bool) tea.Cmd`, set by a new option `ui.WithDetailPane(shown bool, onToggle func(bool) tea.Cmd)`. **With no option, the pane is off** and `v` still toggles it, without saving. The views test harness (`views/harness_test.go:120`) and many existing tests build `ui.New` without options at 160–200 columns and parse the screen (`headerTitles`, `uitest.Location`). They keep seeing today's layout. The real program always passes the option (§6), so users get the remembered value, which defaults to on. On toggle, the root flips `detail`, calls `resizeTop()` and runs `onDetail`.

If the toggle turns the pane on while `m.width < 139`, the root shows `details need a terminal at least 139 columns wide`. A terminal wide enough but too short for the frame gets no message. It uses a new `statusInfo` kind: transient like success, with the success TTL, drawn in the muted color and without a glyph. `statusSuccess` would prefix `✓` (render.go:618), and an error would be too loud. Adding the kind touches `statusText` and the status TTL switch only.

*Alternative considered:* each list view handles `v` like `t`/`a`. That would be five copies, and the root still has to know the state to split the frame. Rejected.

### 6. Persistence

- `prefs.Settings` gets **`HideDetail bool`**, stored as the inverse so that the zero value means "shown". So `Settings{}`, `Defaults()`, `views.Prefs{}` and `startup{}` (main.go:273, "a zero start uses the defaults") all keep meaning the defaults, and the existing literals such as `Settings{Stats: true, Sort: SortName}` in `load_test.go`, `saved_prefs_test.go`, `resources_test.go` and `main_test.go` stay correct unchanged. `Defaults()` does not change.
- The file format gets a new group with a positive field, `"layout": {"detail": true}`. `encode` writes `!HideDetail`. `decode` reads it with `decodeField` into a local `bool` and sets `HideDetail = !detail` only when the field is present and boolean. A missing group or field keeps the default, so files written by older versions load with the pane on. The exact-JSON expectations in `prefs/save_test.go:57-75` gain the `layout` group. The format version stays 1: older binaries ignore unknown keys (the existing load rule), so no version bump is needed and no file is rejected.
- `views.Prefs` gets `HideDetail bool`, filled by `prefsFrom` and written by `toSettings`.
- `views.Resources` changes to `Resources(st, initial, saver) ([]ui.Resource, ui.Option)`. The option is `prefs.detailOption()`, which returns `ui.WithDetailPane(!p.HideDetail, func(on bool) tea.Cmd { p.HideDetail = !on; return p.save() })`. The callback runs on the UI goroutine, inside `Update`, as `Prefs` requires. In `cmd/drydock/main.go:275`, the call `ui.New(views.Resources(...), initialResource, opts...)` must become two statements: assign `res, detail := views.Resources(...)`, then call `ui.New(res, initialResource, append(opts, detail)...)`. Go does not spread a multi-value call among other arguments.
- The views test harness gains an opt-in (`withDetailPane()`) that passes `e.prefs.detailOption()` to `ui.New`. Pane-on view tests and the save test use it; the default harness stays pane-off (§5).

### 7. Per-view `Detail()` implementations

Each view builds its sections from its `snap`, the selected row (`components.Table.Selected()`, mapped back to the resource the way each view's actions already do), and, for containers, the stats map it already keeps for the columns. The projects view uses its cached project summaries (`v.shown`, projects.go:216-221), never `snap.Projects()`, which rebuilds every summary, on each render. Sections:

| View | Sections → fields |
|---|---|
| containers | **Container**: STATE (glyph + status), IMAGE, CREATED, PORTS (`FormatPorts` split per mapping) · **Compose** (only with labels): PROJECT, SERVICE · **Network**: one line per network `name ip`, sorted by name (`NetworkSettings.Networks` is a map) · **Mounts**: `source → dest` (+ ` (ro)`) · **Usage** (only while stats shown): CPU, MEM, meter |
| images | **Image**: ID, TAGS, SIZE (`humanSize`), CREATED · **Used by**: `glyph name` per `snap.ImageUsers` |
| volumes | **Volume**: DRIVER, SCOPE, MOUNTPOINT, CREATED · **Used by**: per `snap.VolumeUsers` |
| networks | **Network**: ID, DRIVER, SCOPE, INTERNAL, then SUBNET and GATEWAY lines per IPAM config · **Attached**: per `snap.NetworkUsers` |
| projects | **Project**: STATE, RUNNING (`r/t`), WORKING DIR · **Services**: `glyph name  service` · **One-off** (only when any) |

State glyphs reuse `containerGlyph` (`views/containers.go`), and tones reuse the row-tone logic behind "State-colored rows". Times reuse `humanAge` (`views/images.go`, `… ago`). It takes the view's injectable `now`, so goldens stay stable. Views without a `now` field (containers, volumes) get one, defaulting to `time.Now`. `humanAge` takes Unix seconds. Volume `CreatedAt` is an RFC 3339 string, so it is parsed and passed as `.Unix()`; when it does not parse, the raw (sanitized) value is shown instead. User lists come from the snapshot sorted by name; tests do not assert any other order.

A drill-down containers view is the same type, so it gets the pane for free.

## Risks / Trade-offs

- [The `contentSize` now depends on the top view, so a missed `resizeTop` call leaves a view rendering at the wrong width] → Route every top change through `push`/`pop`/`replace`. Add a test that walks push, pop, switch, toggle and resize, and asserts that the top view's `SetSize` width matches `contentSize()` each time. `padLines` also cuts any overflow, so a missed call shows as a clipped line, not a corrupted frame.
- [Render cost: `Detail()` runs on every frame, including spinner ticks] → The work is a few map lookups and string builds for one row. `ImageUsers` and the other user lookups clone slices of a handful of elements. This is acceptable. Cache only if profiling says otherwise.
- [Users on 139–150-column terminals lose spare columns from flex columns such as PORTS and MEM] → The list keeps the 98 columns every layout is designed for. `v` hides the pane, and that choice is remembered.
- [The default-off `ui.New` (no option) differs from the program's default-on] → This is deliberate, to keep the existing screen-parsing tests valid. The wiring test in task 6.1 checks that the real `Resources` option turns the pane on with default settings.
- [A default of "on" changes what existing users see on wide terminals after upgrading] → This is intended, since it is the point of the change. It is called out in the README and the release notes, and `v` turns it off for good.
- [The `layout` group without a version bump means an older drydock rewrites the file without `layout`, resetting the pane to on] → This is acceptable for a pre-1.0 tool. Older binaries already drop unknown keys the same way.

## Migration Plan

No migration is needed. Old settings files load with the pane on. Rolling back to an older binary ignores the new field.

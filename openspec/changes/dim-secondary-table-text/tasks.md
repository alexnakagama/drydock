# Tasks

## 1. Table: muted columns and units

- [x] 1.1 Add `Muted bool` and `MuteUnits bool` to `components.Column` in `internal/ui/components/table.go`, with doc comments stating the precedence (design §1-§2). Add a `text` offset to `cellRange`, set by `renderLine` after a right-aligned cell's padding (design §3). Update the unkeyed `cellRange` literals in `TestRowSpans` (`table_test.go:1889`) to keyed ones. Verify with `go build ./...` and `go vet ./...`, and that a `renderLine` test finds `text == start + pad` for a right-aligned cell and `text == start` for a left-aligned one.
- [x] 1.2 Make `rowSpans` a `Table` method taking the frame's `bars` (design §3), and update its call in `View` (`table.go:852`) and in `TestRowSpans` (`table_test.go:1909`). Loop over every range, not just over `CellTones`, and revisit the `spans` capacity hint. Apply the four precedence rules (design §2). A `Muted` cell is one `KindStateDim` span. A `MuteUnits` cell is scanned over `[text, end)`, or over `[text, text+len(Clean(r.Cells[c])))` when it holds a bar: runs of `0-9`/`.` get the row's kind and other runs `KindStateDim`, and only when the value holds a digit. A known `CellTones` entry still covers the whole cell. Verify with new `TestRowSpans` cases: a muted column on a `ToneGood` row, `512.3MiB / 2GiB` on a `ToneGood` row (spans for `512.3`, `MiB / `, `2`, `GiB`), `-` unchanged, a `ToneBad` cell tone over a `MuteUnits` cell (one span), a `ToneDim` row merging into a single span, a right-aligned `187MB` with leading padding not muted, and a `MuteUnits` value one cell wider than its column, whose 3-byte `…` falls in one muted span.
- [x] 1.3 Add a `View` test for a table with a `MuteUnits` + `Meter` column showing a bar: the bar's glyphs are drawn in the row's kind, not `KindStateDim`. Add one for a truncated `Muted` cell whose `…` is muted. Verify with `go test ./internal/ui/components/`.
- [x] 1.4 Add a test that renders a table with `Muted`/`MuteUnits` columns and the same table without them, and checks that the two `ansi.Strip`ped views are identical and that the filter matches the same rows (spec "Table styling keeps text unchanged"). Verify with `go test ./internal/ui/components/`.

## 2. Table: empty-list keycap

- [x] 2.1 Add `Table.SetEmptyHint(before, key, after string)`, and make `SetEmptyText(s)` call `SetEmptyHint(s, "", "")`. In `emptyLines`, render `Styles.Empty(before) + Styles.FooterKey(key) + Styles.Empty(after)` when `key != ""` and the padded plain width fits the table. Otherwise fall back to the truncated plain `before+key+after` (design §4). The filter no-match message keeps its path. Verify with tests: a hint at width 100 is centered (using `messageAt` on the stripped text `press  a  to`), and `a` carries the keycap background. At width 30 the plain text is truncated with no keycap padding. Every line is exactly the table width in both cases. `TestTableEmptyMessageCentered` still passes unchanged.

## 3. Views

- [x] 3.1 Mark the columns in `internal/ui/views/containers.go` (all four layouts: PORTS `Muted`, CPU and MEM `MuteUnits`), `images.go` (ID, CREATED `Muted`; SIZE `MuteUnits`), `volumes.go` (DRIVER, MOUNTPOINT), `networks.go` (DRIVER, SCOPE, SUBNET) and `projects.go` (WORKING DIR), per the table in design §1. Verify that `go test ./internal/ui/...` passes with no golden changes, and that the existing `containers_meters_test.go` color assertions (for example `good+"web"`, `warn+"750MiB / 1GiB"` and `bad+" 380.0%"`) pass unchanged (`git status internal/ui/testdata internal/ui/views/testdata` is clean).
- [x] 3.2 Switch the two hint messages to `SetEmptyHint`: `containers.go:965` and `images.go:316`, taking the key from `keys.Containers.ToggleAll.Help().Key` and `keys.Images.ToggleAll.Help().Key`. Update `containers_test.go:136` and `images_test.go:223` to expect the stripped text with keycap padding (`press  a  to show all).`). Verify with `go test ./internal/ui/views/`.
- [x] 3.3 Add a view-level test per spec scenario, rendered with styles: running `web`'s PORTS is muted while NAME is in the success color; an image's ID and CREATED are muted while REPOSITORY:TAG is not; the selected row carries no muted foreground. Use the palette's muted color as the expected value, like the existing state-color tests. Add a projects-view case: running `myapp`'s PROJECT cell is in the success color and its WORKING DIR cell is muted (compose-projects delta). Verify with `go test ./internal/ui/views/`.

## 4. Integration check

- [x] 4.1 Run `go vet ./...` and `go test ./...`. Then launch drydock against a local engine at 100x30 with a running container that publishes a port, an exited container, a dangling image and stats on (`t`). Check by eye on a dark and a light terminal, and with `NO_COLOR=1`: muted PORTS/ID/CREATED/DRIVER/MOUNTPOINT/SUBNET/WORKING DIR, muted units in CPU/MEM/SIZE, a loud warning-level cell, an unchanged selected row, and the `a` keycap in the empty containers and images lists.

## Workflow follow-up

- Archive the change once implementation and review are done.

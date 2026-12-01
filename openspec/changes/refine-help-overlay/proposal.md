# Proposal

## Why

The 2026-12-01 change drew every footer key as a keycap, but the help overlay that `?` opens still uses the older look. Keys are bold accent text in a fixed 10-cell column. Keys that do not apply right now are plain grey text. Section titles are only bold and underlined. The close hint takes a line of its own. The overlay lists the view's keys in one flat run, so actions (`s stop`), modes (`t stats`, `a all/running`) and scrolling keys are mixed together. List views do not list their navigation keys (`↑/k`, `g`, `pgdn` …) at all, even though every list accepts them. Pressing `?` from the footer opens a dialog that looks like it belongs to a different app.

## What Changes

- **Keycaps in the overlay**: every key is drawn as the same keycap as the footer (the key padded by one cell on the keycap background). Descriptions line up in one column per overlay column.
- **Dimmed keycaps**: a key whose action does not apply right now is drawn without the keycap background, in the muted color, with its description muted too. It is still listed, as today.
- **Section headers with a rule**: each section starts with its title on a short rule, for example `── Containers ──────────`, drawn in the muted color like the frame's top edge. This replaces the bold, underlined title.
- **View keys grouped by kind**: the view's keys are split into up to four sections, in this order:
  - `<View>`, for example `Containers`: actions (logs, stop, delete, filter, prune …).
  - `Toggles`: keys that switch a mode of the view (`a all/running`, `a all/tagged`, `t stats`, `o sort …`, `G follow`).
  - `Marking`: `space mark` and `ctrl+a mark all`, in views that support marking.
  - `Navigation`: moving and scrolling keys.
  An empty section is left out. Global keys stay in the `Global` section, shown first.
- **Navigation keys in list views**: the help overlay of every list view (containers, images, volumes, projects, networks) now lists the list navigation keys (`↑/k`, `↓/j`, `g`, `G`, `pgup`, `pgdn`) in its `Navigation` section. The logs and inspect views already list their scrolling keys, which move to that section. No key binding changes.
- **Title and close hint on the border**: the overlay's top edge reads `╭─ help ───…╮`, and its bottom edge ends with the `?` and `esc` keycaps followed by `close`. The separate `? or esc to close` line is removed, so the overlay is one line shorter.
- **Column layout**: the sections flow into one or more columns, in order, never splitting a section. The overlay uses the fewest columns that fit the body's height and the terminal's width. This generalizes today's choice between stacked and side-by-side (one column or two). With more sections it can use three. When no column count fits the height, it uses the layout with the lowest height that fits the width.

The footer, key bindings, which keys are dimmed, the overlay's open/close keys and its centering over the body do not change.

Out of scope: a header brand mark, a scrollbar, scrolling inside the help overlay, searching or filtering the help, mouse support, and user-configurable themes.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `tui-navigation`:
  - "Help overlay" is rewritten: keys drawn as keycaps, dimmed keys without the keycap background, the four view sections, navigation keys listed for list views, and the title and close hint on the border.
  - New requirements "Help section titles" and "Help overlay columns" cover the section rules and the column layout.

The bulk-selection requirement "Marking keys in help" (marking keys listed, never dimmed) still holds unchanged. The keys are now listed in the `Marking` section.

## Impact

- `internal/ui/render.go`: `helpView` is rewritten as small pure functions (sections, section rendering, column packing, the bordered dialog). `frameTop` becomes a wrapper over a general `edgeLine` helper, which the help dialog's top and bottom edges also use with the dialog's border color. `helpKeyWidth` and the `? or esc to close` hint line are removed.
- `internal/ui/keys/keys.go`: a `Kind` classification (action, toggle, navigation) for bindings, and the list of navigation bindings that list views show in help.
- `internal/ui/components/styles.go`: `HelpKey` is removed in favor of `FooterKey`. Add `HelpKeyDim` (muted, padded, no background). `HelpSection` loses the underline and takes the accent color. Add `HelpRule` (muted, for the section rules) and `DialogBorder` (accent, for the help dialog's hand-drawn border). The `help` title uses the existing `FrameTitle`. `DialogTitle`, which the prompt and confirm dialogs share, does not change.
- Tests: `model_test.go` help tests (around lines 2495-2560 and 2940-3010) and `views/root_test.go` (`TestHelpListsInapplicableKeys`, `TestHelpFitsAt80x24`, `TestHelpLayoutFollowsSpace`), `views/keyhelp_test.go` (around lines 246 and 338), `views/containers_stats_test.go:136` (`t ports`), `views/containers_sort_view_test.go:167` (`o sort cpu`) and `views/bulk_delete_test.go` (the marking regexes around line 449) assert on the old fixed 10-cell key column, the close-hint line, or the stacked/side-by-side choice, and need updating.
- No golden snapshot shows the help overlay, so no golden changes.
- README.md: the sentence on `?` gets the sections and the navigation keys.
- No new dependencies.

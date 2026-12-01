# Proposal

## Why

The footer is on screen in every view, and it is now the plainest part of drydock. Its hints are one run of bold accent keys and grey descriptions (`l logs  s stop  p pause  x shell …`), so keys are hard to pick out. Once the view's hints fill the line, the global hints disappear behind `? more`, which happens in the containers view even at 130 columns. Above the footer, the status line is blank most of the time. Together with the frame's bottom edge and the footer, it reads as three loose pieces and costs the list a row.

## What Changes

- **Keycaps**: each footer key is drawn as a small chip with a subtle background, padded by one cell on each side, in the same visual family as the tab pills. The description follows in the muted color. Without color, the padding still separates the key from its description.
- **Two groups**: the footer line has a left group of the top view's hints and a right group of global hints (`: command`, `? help`, `q quit`), right-aligned. The global group stays visible. When the line runs out of room, the view's lowest-priority hints are dropped first. When any view hint was dropped, the `? help` hint reads `? more` instead.
- **Very narrow terminals**: when even the global group does not fit, `: command` is dropped first, then `q quit`. `? help` (or `? more`) is kept as long as it fits at all. No hint is ever cut in the middle.
- **Status folds into the footer** (**BREAKING** for the layout): the separate status line is removed. The status area becomes the left part of the footer line. While there is a status to show (an error, the in-progress indicator, a success message, or why the engine is unreachable), it is shown there in place of the view's hints, in the same format and order as today. The global group stays at the right while the status fits beside it. When the status is wider than the room left, the global group is dropped, and the status gets the full line, cut with an ellipsis only if it is wider than the line itself. Status lifetimes (4 s success, 15 s error, expiry starting once visible) are unchanged.
- **Command bar in the footer**: while the command bar is open, its input takes the left part of the footer line, and the right group shows the input keys (`enter apply`, `esc cancel`) as keycaps instead of the global keys.
- **Other input and overlay modes** keep their current hints (input keys while a filter, log search or prompt is focused; `? help` and `esc close` while the help overlay is open), drawn as keycaps in the right group. A status shown at the same time takes the left part.
- **One more row**: the content area, and so every list, gets the line the status line used. The frame's bottom edge sits directly above the footer.

The header, tab strip, frame, tables, dialogs, key bindings and the status messages' text do not change.

Out of scope: dimmed secondary text in table cells, a header brand mark, a preview pane, a redesign of the help overlay, user-configurable themes, and click targets for keycaps.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `tui-navigation`:
  - "Full-screen single-view layout" now says the footer line also holds the status area, with no separate status line.
  - "Command bar for switching resources" now says where the command bar is shown: in the footer line.
  - "Status and error feedback" now says where the status area is (the footer line's left part) and how it shares the line with the global hints.
  - "Footer hints fit the terminal width" is rewritten for the two groups, the dropping order, `? more` and keycaps.
  - "Resource tab strip": its "Very short terminal" scenario no longer mentions a status line.
  - "Framed content area" now ends at the line above the footer.

The phrases "status area" and "status line" in other capabilities (container-management, saved-preferences, bulk-selection) keep their meaning: the place where status messages are shown. That place is now the footer line's status area, so their requirements do not change.

## Impact

- `internal/ui/render.go`: `baseChromeLines` drops from 3 to 2. `render` no longer appends a separate `statusView` line. `footerView`, `fitHints` and `hints` are rewritten for the two groups, keycaps and the status area. `statusView` becomes a helper that returns the status text (or ""), not a full line. `moreHint` is reused as the `? more` label for the help hint.
- `internal/ui/model.go`: the command bar's width comes from the footer's left part, not from `m.width-2`.
- `internal/ui/components/styles.go`: a new `keycap` palette color for dark and light backgrounds, and `FooterKey` gains that background and 1-cell horizontal padding.
- Doc comments that mention the status line, in `internal/ui/doc.go`, `model.go`, `view.go`, `render.go` and `views/images.go`.
- Tests: `internal/ui/model_test.go` and the tests under `internal/ui/views/` (the test harness's status-line and content helpers, `keyhelp_test.go`'s exact footer strings and width-tuned drop tests, and `projects_test.go`) assert on the status line's position, footer text, `? more` or the content height, and need updating. `fitHints`'s tests move to the new layout function.
- Every golden snapshot under `internal/ui/testdata/` and `internal/ui/views/testdata/` that includes the footer is regenerated: the footer text changes and the content area gains a line.
- No new dependencies.

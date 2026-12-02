# Proposal

## Why

The chrome around a view now says where you are twice and how far down you are only in digits. With the frame drawn, the header reads `drydock > containers > web > logs [following]` and the frame's top edge reads `web > logs` right below it, so two of the screen's three chrome lines repeat the same location. The position (`2/40`, `14-20/80 · 25%`) is text in a corner: nothing on the list itself shows how much is above or below the rows in view. The header's mode indicators (`[running]`, `[stats]`, `[/pos]`) are bracketed text in one color, not the pills the tab strip and footer keycaps already use.

## What Changes

- **Scrollbar on the frame's right edge**: while the frame is drawn and the top view has more lines than fit (a list with more rows than its body shows, or logs and inspect with more lines than fit), the frame's right side becomes a scroll track: the plain `│` border with a thumb drawn as `┃` in the accent color. The thumb's length is proportional to the share in view, at least one line, and it touches the track's top or bottom end only when the first or last line is in view. When everything fits, the right side stays a plain border. Without a frame there is no scrollbar, and nothing changes.
- **Location shown once**: while the frame is drawn, the header no longer repeats the location. It shows `drydock` as a brand mark (bold, accent color) followed by the mode pills, and the frame's top edge shows the rest of the breadcrumb: every view on the stack, for example `containers > web > logs`, not only the top view's own segments. Without a frame, the header shows the full breadcrumb as it does today, so small terminals keep their location. The breadcrumb's text and its `>` separator do not change, so every existing "the breadcrumb reads `drydock > …`" scenario stays true.
- **Long frame titles keep their end**: when the frame title does not fit beside the position, its leading segments are replaced by `…` first, keeping at least the last segment (for example `… > web > logs`, or `… > logs`), and only then is that segment shortened with an ellipsis.
- **Mode pills**: the header's indicators lose their brackets and are drawn as pills: padded by one cell on each side, on a subtle background, in the same family as the tab pills and footer keycaps. Without color, the padding still separates them. When the header runs out of room, whole pills are dropped from the last one first, with an applied filter's pill kept until no other pill is left, before the breadcrumb is shortened; a pill is never cut in the middle. Pills are the only part of the header not on the bar's background.

The header's right side (context and connection state) and its shrinking order, the tab strip, footer, tables, dialogs, key bindings and the position text do not change.

Out of scope: a preview or detail pane, a column-header rule, a new separator glyph, a brand glyph (both `◆` and `›` have ambiguous or font-dependent widths), a horizontal scrollbar in pagers, user-configurable themes, an ASCII fallback for the border glyphs, and mouse interaction with the scrollbar.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `tui-navigation`:
  - "Full-screen single-view layout" now says where the breadcrumb is drawn: split between the header's brand mark and the frame title while the frame is drawn, and whole in the header otherwise. References to "the breadcrumb" in other capabilities keep their meaning.
  - "Frame title" shows the breadcrumb without its `drydock` segment, and shortens from the front.
  - New requirements: "Breadcrumb placement", "Frame title shortening", "Header brand mark", "Header mode pills", "Header fits the terminal width", "Frame scrollbar", "Scrollbar lines" and "Scrollbar thumb size and position".

Other capabilities that say "the header indicates `all`" or `stats` or `sort mem` (container-management, image-management, saved-preferences) keep their meaning: the indicator is still in the header, now as a pill. Their requirements do not change.

## Impact

- `internal/ui/render.go`: `headerView` (brand, pills, no breadcrumb while framed, pill dropping), `frameTop` (full path, front shortening), and the frame's right side drawn per line from a scroll track.
- `internal/ui/view.go`: a new optional interface for list views to report their visible window; `Scroller` is reused for logs and inspect.
- `internal/ui/components/table.go`: reports its window (offset, body height, rows listed). `components/styles.go`: pill and scrollbar thumb styles.
- `internal/ui/views/{containers,images,volumes,networks,projects}.go`: pass the table's window through.
- Tests: header helpers in `internal/ui/model_test.go` and `internal/ui/views/harness_test.go` read a framed screen differently, about 160 `header()` assertions in 18 test files are audited, and the header-bar check (`checkOnBar`) allows the pill background; golden files are regenerated: those with a frame (`root_*`, `confirm_80x24`, `containers_prune_80x24`, `images_*_100x12`, `networks_100x12`, `inspect_*`, `logs_80x12`) for the header, frame title and scrollbar, and the unframed ones whose header shows indicators, for the pills.
- `README.md`: the "Using drydock" section's header and frame paragraphs.

## MODIFIED Requirements

### Requirement: Confirmation for destructive actions
The application SHALL require an explicit confirmation before any destructive action (delete, prune), showing what will be affected; only an explicit confirm key (`y`) proceeds, and any other key cancels. The confirmation dialog SHALL be drawn with a border in the error color, so it is visibly different from non-destructive dialogs such as text prompts and the help overlay. Its top edge SHALL carry the label `⚠ confirm`, so it reads as destructive without color too. The question naming the action SHALL be the dialog's first content line, in bold.

#### Scenario: Confirm a delete
- **WHEN** the user requests deletion of container `web` and presses `y` in the confirmation dialog
- **THEN** the deletion is performed

#### Scenario: Cancel a delete
- **WHEN** the user requests deletion of container `web` and presses `n` or Esc in the confirmation dialog
- **THEN** no deletion is performed and the dialog closes

#### Scenario: Destructive dialog stands out
- **WHEN** the confirmation dialog for deleting container `web` is open
- **THEN** its border uses the error color, while a text prompt (for example the image pull prompt) uses the accent color

#### Scenario: Destructive label without color
- **WHEN** `NO_COLOR` is set and the confirmation dialog for deleting container `web` is open
- **THEN** its top edge reads `╭─ ⚠ confirm ─` followed by dashes to the corner, and its first content line is `Delete container web?`

### Requirement: Dialogs fit their content
Confirmation and prompt dialogs SHALL be only as wide as their content, but no narrower than 40 cells and no wider than 60 cells, border included. They SHALL never be wider than the terminal. A prompt's title SHALL be shown on the dialog's top edge, and the prompt SHALL be wide enough for its title there, within those bounds. A prompt's title wider than its top edge allows SHALL be truncated with an ellipsis.

#### Scenario: Short confirmation
- **WHEN** the user requests deletion of container `web` on an 80-column terminal
- **THEN** the confirmation dialog is 40 cells wide, centered, not spanning the terminal

#### Scenario: Long content capped
- **WHEN** a confirmation lists an image reference 90 cells long on a 120-column terminal
- **THEN** the dialog is 60 cells wide and the reference is truncated with an ellipsis

#### Scenario: Narrow terminal
- **WHEN** the terminal is 30 columns wide
- **THEN** the dialog fits within 30 columns

#### Scenario: Prompt title on the top edge
- **WHEN** the user opens the image pull prompt on an 80-column terminal
- **THEN** the dialog's top edge reads `╭─ Pull image (anonymous) ─` followed by dashes to the corner, and no title line is shown inside the dialog

#### Scenario: Prompt title truncated
- **WHEN** a prompt whose title is wider than its top edge allows is open on a 30-column terminal
- **THEN** the title on the top edge ends with an ellipsis and the edge is exactly as wide as the dialog

## ADDED Requirements

### Requirement: Dialog keys on the bottom edge
Confirmation and prompt dialogs SHALL show their keys as keycaps at the right of the bottom edge, with no key hint line inside the dialog. A confirmation SHALL show `y confirm` then `esc cancel`; a prompt SHALL show `enter apply` then `esc cancel`. When both do not fit, the cancel key SHALL be left out; when even the first does not fit, the edge SHALL show no keys. No key SHALL be cut.

#### Scenario: Confirmation keys
- **WHEN** the confirmation dialog for deleting container `web` is open on an 80-column terminal
- **THEN** its bottom edge ends with the `y` keycap, `confirm`, the `esc` keycap and `cancel`, and no line inside the dialog shows key hints

#### Scenario: Prompt keys
- **WHEN** the volume create prompt is open on an 80-column terminal
- **THEN** its bottom edge ends with the `enter` keycap, `apply`, the `esc` keycap and `cancel`

#### Scenario: Narrow dialog drops the cancel key
- **WHEN** a confirmation dialog is open on a 30-column terminal
- **THEN** its bottom edge shows the `y` keycap and `confirm` and does not show `esc`

#### Scenario: Any other key still cancels
- **WHEN** the confirmation dialog for deleting container `web` is open and the user presses `x`
- **THEN** no deletion is performed and the dialog closes

### Requirement: Confirmation items stand apart from notes
In a confirmation body, each entry that lists an affected item (an entry indented by two spaces, such as `  old  exited`, but not a `… and N more` line) SHALL be drawn in the normal text color. Every other body entry, including any `… and N more` line, SHALL be drawn in the muted color. An entry that wraps keeps its color on every line. The body's text SHALL NOT change.

#### Scenario: Prune lists items
- **WHEN** the prune confirmation lists `3 stopped containers will be removed:`, the items `  fresh  created`, `  old  exited` and `  tmp  exited`, and `Their volumes are kept.`
- **THEN** the three item lines are drawn in the normal text color and the two other lines in the muted color

#### Scenario: Count line of a long list
- **WHEN** a bulk delete lists fewer targets than are marked and its body ends with the entry `  … and 4 more`
- **THEN** that line is drawn in the muted color, like the notes, although it is indented

#### Scenario: Text unchanged without color
- **WHEN** `NO_COLOR` is set and the prune confirmation is open
- **THEN** its body shows the same lines, in the same order and with the same indentation, as it does with color

### Requirement: Prompt input field
A prompt dialog's input line SHALL be drawn on the keycap background across the dialog's full content width, so it reads as a text field. Its prompt marker, typed text, placeholder and cursor SHALL keep their colors, and editing SHALL behave as before.

#### Scenario: Empty prompt
- **WHEN** the image pull prompt is open and nothing has been typed
- **THEN** the input line shows `> ` and the placeholder `e.g. redis:7` on the keycap background, which extends to the dialog's inner right edge

#### Scenario: Field without color
- **WHEN** `NO_COLOR` is set and a prompt is open
- **THEN** the input line shows the same text as with color, and the dialog is still recognizable by its title on the top edge and its keys on the bottom edge

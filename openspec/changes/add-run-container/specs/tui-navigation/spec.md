## MODIFIED Requirements

### Requirement: Text input takes precedence over global keys
While a text input is focused (command bar, prompt, list filter, or log search), or while the run form is the top view, the application SHALL treat every printable key, including `q`, `:`, and `?`, as text for that input or as a key of that form, rather than as a global command. For every requirement that refers to a text input being focused (including tab and digit switching, the `m` and `v` keys, the footer's input group and the mouse's focus rules), the run form being the top view SHALL count as a focused text input, whichever of its fields is focused.

#### Scenario: Typing global keys into a filter
- **WHEN** the user presses `/` in the images view and types `quay?`
- **THEN** the filter text is `quay?`, the application does not quit, and the help overlay does not open

#### Scenario: Typing global keys into the run form
- **WHEN** the run form is open with NAME focused and the user types `q:?2`
- **THEN** NAME reads `q:?2`, the application does not quit, neither the command bar nor the help overlay opens, and the view does not switch to images

#### Scenario: Global keys on a run form toggle field
- **WHEN** the run form is open with REMOVE focused and the user presses `m`, then `2`
- **THEN** the mouse setting is unchanged, the view does not switch to images, and REMOVE is unchanged

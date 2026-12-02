# Spec Delta

## MODIFIED Requirements

### Requirement: Project rows colored by state
The projects view SHALL color each row by the project's state: running projects in the success color, partial projects in the warning color and exited projects dimmed. The WORKING DIR cell SHALL be muted instead (see "Muted secondary columns"). The selected row SHALL be rendered with the selection highlight alone, without its state color.

#### Scenario: Exited project dimmed
- **WHEN** the projects view lists `blog`, whose state is exited, and `myapp`, whose state is running
- **THEN** the `blog` row is dimmed and the `myapp` row is rendered in the success color, apart from its muted WORKING DIR cell

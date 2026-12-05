# Spec Delta

## MODIFIED Requirements

### Requirement: Projects list
The projects view SHALL list every project, sorted in the order chosen with `o` and `O`, as the list-sorting capability specifies, by name A→Z by default, with the columns PROJECT (the project name), RUNNING, STATE and WORKING DIR. It SHALL update without user action when containers are created, removed or change state.

#### Scenario: Projects listed by name
- **WHEN** the engine has projects `myapp` and `blog` and no order has been chosen
- **THEN** the projects view lists `blog` then `myapp`

#### Scenario: Live update
- **WHEN** the projects view is shown and `docker compose up` creates the containers of a new project `shop`
- **THEN** a row for `shop` appears without user input

#### Scenario: Live re-sort by state
- **WHEN** the projects view is sorted by STATE, `myapp` is running and listed first, and every container of `myapp` is stopped elsewhere
- **THEN** `myapp` moves among the exited projects without user input

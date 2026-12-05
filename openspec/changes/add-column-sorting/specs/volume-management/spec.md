# Spec Delta

## MODIFIED Requirements

### Requirement: Volume list
The volumes view SHALL list volumes with the columns NAME, DRIVER, MOUNTPOINT, and IN USE (number of containers, running or stopped, that mount the volume), sorted in the order chosen with `o` and `O`, as the list-sorting capability specifies, by name A→Z by default.

#### Scenario: Volume in use
- **WHEN** volume `pgdata` is mounted by container `db`
- **THEN** its row shows IN USE as 1

#### Scenario: Anonymous volume
- **WHEN** an anonymous volume exists
- **THEN** it is listed by its generated name like any other volume

#### Scenario: Sorted by name by default
- **WHEN** volumes `zeta`, `cache` and `alpha` exist and no order has been chosen
- **THEN** they are listed as `alpha`, `cache`, `zeta`

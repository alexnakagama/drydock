# Spec Delta

## MODIFIED Requirements

### Requirement: Network list
The networks view SHALL list every network with the columns NAME, DRIVER, SCOPE, SUBNET and IN USE, sorted in the order chosen with `o` and `O`, as the list-sorting capability specifies, by name A→Z by default. IN USE is the number of containers, running or stopped, attached to the network. SUBNET shows the network's first IPv4 subnet, followed by `+N` when it has N more subnets of any family, the first subnet of any family when it has no IPv4 subnet, and `-` when it has none.

#### Scenario: Network in use
- **WHEN** network `myapp_default` has subnet `172.20.0.0/16` and containers `web` (running) and `db` (exited) are attached to it
- **THEN** its row shows SUBNET `172.20.0.0/16` and IN USE 2

#### Scenario: Several subnets
- **WHEN** network `dual` has subnets `172.21.0.0/16` and `fd00::/64`
- **THEN** its row shows SUBNET `172.21.0.0/16 +1`

#### Scenario: No subnet
- **WHEN** network `host` has no IPAM subnet
- **THEN** its row shows SUBNET `-`

#### Scenario: Sorted by name
- **WHEN** networks `zeta`, `bridge` and `alpha` exist and no order has been chosen
- **THEN** they are listed as `alpha`, `bridge`, `zeta`

#### Scenario: Sorted by use
- **WHEN** the networks view is sorted by IN USE, `bridge` has 3 containers attached, `alpha` 1 and `zeta` 0
- **THEN** they are listed as `bridge`, `alpha`, `zeta`

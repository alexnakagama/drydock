# Spec Delta

## MODIFIED Requirements

### Requirement: Keys that ignore marks
Keys that open a view or work on one row (`l` logs, `i` inspect, `x` shell, `Enter`), and keys with a scope of their own (`P` prune, `a`, `t`, `o`, `O`, `/`, image `p` pull, volume `c` create), SHALL behave the same whether or not rows are marked.

#### Scenario: Logs with marks
- **WHEN** `api` and `db` are marked, `web` is selected, and the user presses `l`
- **THEN** the logs of `web` open

#### Scenario: Prune with marks
- **WHEN** one stopped container is marked and the user presses `P`
- **THEN** the prune preview lists every stopped container in the view's scope, as without marks

#### Scenario: Sort with marks
- **WHEN** `api` and `db` are marked and the user presses `O`
- **THEN** the order is reversed and `api` and `db` stay marked

## MODIFIED Requirements

### Requirement: Persistent config version history
The runtime MUST persist configuration versions for dashboard-driven updates and local reload events, and clustered operation MUST preserve node attribution for each effective config hash so control-plane contract checks can evaluate rollout convergence.

#### Scenario: Multiple workers apply the same config hash
- **WHEN** two or more clustered workers record the same effective config version
- **THEN** the shared config-version history SHALL retain enough node attribution for control-plane cluster validation to determine that the version is converged across those workers

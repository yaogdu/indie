## ADDED Requirements

### Requirement: Replacement worker readiness gate
Single-node restart MUST keep the current worker active until the replacement worker is fully ready to serve dashboard and enabled gateway listeners.

#### Scenario: Replacement not ready yet
- **WHEN** an operator initiates restart and the replacement worker has not signaled readiness
- **THEN** the current worker SHALL remain active and continue serving traffic

### Requirement: Steady-state single active worker
After a successful restart handoff, the runtime MUST converge to a steady state with only one active worker set for the current config and listener set.

#### Scenario: Old worker retires after successful handoff
- **WHEN** the replacement worker becomes ready and the handoff completes
- **THEN** the previous worker SHALL enter drain, retire, and stop holding dashboard or gateway listeners in steady state

### Requirement: Restart preserves operator-facing continuity
Single-node restart MUST preserve dashboard token continuity and predictable pid/listener status reporting.

#### Scenario: Dashboard restart keeps control-plane continuity
- **WHEN** restart is triggered from the dashboard
- **THEN** the dashboard SHALL continue to authenticate with the expected token and SHALL surface the active pid, previous pid, and final handoff result

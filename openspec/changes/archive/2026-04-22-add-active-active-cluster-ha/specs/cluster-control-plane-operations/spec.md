## ADDED Requirements

### Requirement: Cluster control-plane inventory and health view
The system MUST provide a control-plane operations view for clustered deployments that exposes worker inventory, health, readiness, and last-seen status.

#### Scenario: Operator views node inventory
- **WHEN** an operator opens the cluster operations view
- **THEN** the system SHALL list known workers with node identity, readiness state, health, and heartbeat recency

### Requirement: Node registration and heartbeat contract
The system MUST define a registration and heartbeat contract for clustered workers.

#### Scenario: Worker becomes visible after startup
- **WHEN** a clustered worker starts successfully
- **THEN** it SHALL register its node identity and continue updating heartbeat state so the control-plane can distinguish healthy, draining, and stale nodes

### Requirement: Cluster rollout and drain visibility
The system MUST expose rollout and drain state as first-class operational signals.

#### Scenario: Operator initiates a drain
- **WHEN** a worker enters drain during restart or rollout
- **THEN** the control-plane SHALL expose that worker as draining and SHALL preserve the final transition result for operators to review

### Requirement: Single-node and clustered dashboards have distinct scopes
The system MUST preserve a distinction between node-local troubleshooting views and cluster-wide operational views.

#### Scenario: Operator inspects a local worker from the cluster view
- **WHEN** an operator drills down from cluster operations into one worker
- **THEN** the system SHALL support node-local diagnostics without conflating them with cluster-wide state

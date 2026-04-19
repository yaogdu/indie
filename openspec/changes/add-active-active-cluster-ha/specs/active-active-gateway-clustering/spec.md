## ADDED Requirements

### Requirement: Unified deployment classes
The system MUST support two documented deployment classes using the same `indie` binary: `single-node` and `clustered active-active`.

#### Scenario: Single-node deployment without Redis
- **WHEN** an operator starts one `indie` instance in `single-node` mode
- **THEN** the system SHALL remain supported without requiring `Redis`

#### Scenario: Supported clustered deployment prerequisites
- **WHEN** an operator deploys `indie` in `clustered active-active` mode
- **THEN** the supported topology SHALL require a load balancer, shared `Postgres`, and shared `Redis`

### Requirement: Active-active data-plane topology
The system MUST define clustered data-plane ingress as `single-entry`, `L-HTTP`, and `C-HTTPS` workers running active-active behind a load balancer.

#### Scenario: Scale out gateway workers
- **WHEN** multiple `indie` workers are started behind the same load balancer
- **THEN** the system SHALL treat them as equivalent active workers for clustered data-plane traffic

### Requirement: Cluster lifecycle uses readiness and drain
The system MUST define cluster restart and rollout semantics through `readiness -> drain -> exit`, not through local pid handoff alone.

#### Scenario: Drain before worker exit
- **WHEN** a clustered worker is restarted or rolled out
- **THEN** the worker SHALL first become not-ready for new traffic, then drain existing work, and only then exit

### Requirement: Node-local channel boundary is preserved
The system MUST preserve `L-IPC` and `HOST-GUARD` as node-local capabilities even when clustered deployment is enabled.

#### Scenario: Cluster traffic scope excludes node-local channels
- **WHEN** clustered deployment is enabled
- **THEN** `L-IPC` and `HOST-GUARD` SHALL remain attached to the local node/runtime and SHALL NOT be treated as shared load-balanced ingress channels

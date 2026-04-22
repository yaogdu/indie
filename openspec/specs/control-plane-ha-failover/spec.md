# control-plane-ha-failover Specification

## Purpose
TBD - created by archiving change add-control-plane-ha-failover. Update Purpose after archive.
## Requirements
### Requirement: Control-plane instances SHALL publish shared HA presence
The system SHALL maintain shared control-plane instance presence and control-link session ownership so any control-plane instance can determine which instance currently owns a worker connection in the cluster.

#### Scenario: Instance heartbeat is visible cluster-wide
- **WHEN** a control-plane instance starts with HA coordination enabled
- **THEN** the system SHALL publish that instance's presence with cluster identifier, instance identifier, coordination backend, last heartbeat timestamp, and writable-role status

#### Scenario: Worker session ownership is visible cluster-wide
- **WHEN** a worker establishes a control-link websocket with one control-plane instance
- **THEN** the shared session registry SHALL record the owning control-plane instance identifier, worker node identifier, session identifier, and last-seen timestamp until the session expires or disconnects

### Requirement: Mutating control-plane APIs MUST be leader-gated
The system MUST require a valid control-plane write lease for mutating governance operations while keeping read APIs available from any control-plane instance.

#### Scenario: Leader instance accepts a publish request
- **WHEN** an operator sends a policy publish request to the instance that currently holds the control-plane write lease
- **THEN** the request SHALL be accepted and persisted using the existing policy version and delivery workflow

#### Scenario: Standby instance rejects a write request
- **WHEN** an operator sends a mutating request to an instance that does not hold the control-plane write lease
- **THEN** the system SHALL reject the request with an explicit non-leader response that identifies the currently writable instance when known

### Requirement: Policy publish SHALL fan out across control-plane instances without direct RPC
The system SHALL deliver policy updates to workers connected to any control-plane instance by combining shared session ownership lookup with coordinator-based remote handoff.

#### Scenario: Publish reaches a local session
- **WHEN** the writable control-plane publishes a policy version for a worker session it owns locally
- **THEN** the delivery SHALL be written to that local websocket and persisted with delivery status that can later transition to ACK/APPLIED

#### Scenario: Publish reaches a remote session
- **WHEN** the writable control-plane publishes a policy version for a worker session owned by another control-plane instance
- **THEN** the delivery SHALL be persisted as a queued handoff, forwarded through coordination to the owning instance, and updated by the owning instance after local websocket delivery succeeds or fails

#### Scenario: Publish handles missing ownership safely
- **WHEN** the writable control-plane cannot find a live session owner for a registered worker
- **THEN** the delivery SHALL remain persisted with an offline or failed status instead of being silently dropped

### Requirement: Operators MUST be able to inspect control-plane HA health
The system MUST expose authenticated HA status for control-plane instances, leadership, coordination posture, and session ownership through API and dashboard surfaces.

#### Scenario: Dashboard shows leader and failover posture
- **WHEN** an operator opens the control-plane dashboard in a multi-instance deployment
- **THEN** the UI SHALL show the current writable instance, instance inventory, session ownership totals, and warnings for missing leader, stale instances, or coordination degradation

#### Scenario: API returns instance and session summary
- **WHEN** an operator queries the control-plane HA API
- **THEN** the response SHALL include generated timestamp, cluster identifier, leader information, instance list, coordination backend, session counts, and warning messages suitable for automation or troubleshooting


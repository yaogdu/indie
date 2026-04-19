## ADDED Requirements

### Requirement: Shared authoritative state for clustered operation
The system MUST define a shared-state contract for clustered operation covering approvals, audit records, cost analytics, config versions, node inventory, and rollout state.

#### Scenario: Approval created on one worker is visible cluster-wide
- **WHEN** one worker creates a pending approval request in clustered mode
- **THEN** that approval SHALL become visible to the cluster control-plane view and retrievable independently of which worker created it

### Requirement: Postgres is the authoritative cluster store
The system MUST use shared `Postgres` as the authoritative persistent store for clustered approvals, audit data, analytics state, config versions, and node registration metadata.

#### Scenario: Worker loss does not erase cluster records
- **WHEN** a clustered worker exits unexpectedly after recording audit or approval state
- **THEN** the authoritative records SHALL remain available from shared storage

### Requirement: Redis provides cluster coordination and real-time fanout
The system MUST treat shared `Redis` as the required coordination layer for supported clustered deployments.

#### Scenario: Cluster config invalidation propagates without node-to-node coupling
- **WHEN** a cluster-level config or approval decision changes
- **THEN** workers SHALL receive coordination or invalidation signals through shared-state mechanisms without requiring direct peer-to-peer messaging

### Requirement: Cluster analytics preserve existing primary dimensions
The system MUST preserve `session_id`, `repo`, `api_key`, and `model` as primary analytics dimensions while allowing cluster-wide aggregation across workers.

#### Scenario: Aggregate cost across multiple workers
- **WHEN** requests from the same `repo` and `api_key` are processed by different workers
- **THEN** clustered analytics SHALL present a unified aggregate without losing per-node drill-down capability

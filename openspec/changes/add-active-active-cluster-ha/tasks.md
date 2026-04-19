## 1. Roadmap and Runtime Contract

- [x] 1.1 Update runtime configuration to declare `single-node` and `clustered active-active` deployment classes
- [x] 1.2 Define node identity, cluster identity, and deployment-mode fields in the shared runtime model
- [x] 1.3 Document and enforce the boundary that `L-IPC / HOST-GUARD` remain node-local in clustered deployments

## 2. Shared State Foundations

- [x] 2.1 Introduce storage abstractions for approvals, audit records, analytics state, config versions, and node registration
- [x] 2.2 Add `Postgres` implementations for the cluster-authoritative stores while preserving SQLite-backed single-node behavior
- [x] 2.3 Add `Redis`-backed coordination primitives for cluster fanout, invalidation, and short-lived distributed locks

## 3. Cluster Lifecycle and Coordination

- [x] 3.1 Implement worker registration and heartbeat reporting for clustered workers
- [x] 3.2 Add readiness / drain / exit lifecycle handling for clustered restart and rollout paths
- [x] 3.3 Propagate approval, config, and rollout coordination through shared-state mechanisms rather than peer-to-peer worker messaging

## 4. Control Plane and Operations Surface

- [x] 4.1 Add `cmd/control-plane` and initial cluster operations API surface
- [x] 4.2 Build multi-node inventory, health, and drain status views for the cluster dashboard
- [x] 4.3 Preserve node-local diagnostics by linking cluster operations views to per-worker troubleshooting details

## 5. Observability and Analytics

- [x] 5.1 Extend traffic, audit, and cost schemas with `node_id`, `deployment_mode`, and cluster-aware filter support
- [x] 5.2 Implement cluster-wide rollups for `session_id / repo / api_key / model` while retaining per-node drill-down
- [x] 5.3 Expose cluster rollout, heartbeat, and approval coordination signals in dashboard and API payloads

## 6. Deployment and Validation

- [x] 6.1 Add reference deployment assets and docs for `LB + indie workers + Postgres + Redis`
- [x] 6.2 Add end-to-end tests for shared approvals, shared analytics, and worker drain behavior in clustered mode
- [x] 6.3 Add operational checks that clearly flag unsupported clustered topologies when `Redis` or shared-state prerequisites are missing

## Why

`v0.8.0` completed the worker cluster/shared-state baseline, but the control-plane is still effectively a single-instance service: control-link sessions live in local memory, policy publish fanout only reaches locally connected sidecars, and operators cannot see control-plane instance role or failover posture. `v0.9.0` needs to make the governance plane itself highly available without introducing node-to-node RPC or changing the sidecar's node-local interception boundary.

## What Changes

- Add a multi-instance control-plane HA model based on shared runtime state plus Redis-backed coordination, while preserving the current single-instance control-plane behavior.
- Register control-plane instances and control-link session ownership in shared runtime state so any control-plane instance can see which instance currently owns a worker connection.
- Add leader/write-role leasing for control-plane write operations so policy publish, settings changes, and rollback semantics remain failover-safe in multi-instance deployments.
- Extend policy publish to fan out across control-plane instances through shared coordination instead of only writing to locally held websocket sessions.
- Surface control-plane instance inventory, leader state, session ownership, and failover warnings in the control-plane dashboard and API.
- Update control-plane operator documentation and validation guidance so HA deployment expectations are explicit: APISIX/nginx as ingress, Postgres as shared runtime state, Redis as required coordination/session registry for clustered control-plane deployments.

## Capabilities

### New Capabilities
- `control-plane-ha-failover`: multi-instance control-plane coordination, shared session ownership, publish fanout, and operator-visible failover state.

### Modified Capabilities
- None.

## Impact

- Affected code:
  - `internal/cp/*`
  - `internal/clusterstate/*`
  - `cmd/control-plane/*`
  - `docs/CONTROL_PLANE_MVP.md`, `docs/CLUSTER_ACTIVE_ACTIVE_DEPLOYMENT.md`, `docs/prdv6.md`, `docs/PRDV6_STATUS_MATRIX.md`
- APIs:
  - new control-plane instance/session/HA status endpoint(s)
  - extended publish behavior and dashboard data flow
- Dependencies:
  - Redis coordination becomes the expected clustered-control-plane runtime dependency
  - shared SQL runtime store remains required for multi-instance control-plane state
- Tests:
  - multi-instance publish/session registry behavior, leader lease behavior, dashboard rendering, and contract/documentation coverage

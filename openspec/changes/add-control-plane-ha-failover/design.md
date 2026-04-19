## Context

The current control-plane server is a single-process design wrapped around three core primitives: a shared SQL-backed runtime store for policy versions/deliveries and audit-ingest dedupe, a shared node registry for worker visibility, and an in-memory control-link session map used to push policy updates over websocket connections. That means multi-instance deployment is only partially true today: multiple control-plane processes can read the same persisted data, but only the instance that owns a websocket can publish to that sidecar, and no instance can authoritatively tell whether it is the write-active control-plane.

`v0.9.0` needs to preserve the existing operating model while removing the single-instance assumption. The design constraints are:
- Keep sidecar/worker interception node-local. This change is about governance-plane HA, not cross-node interception.
- Avoid direct control-plane-to-control-plane RPC. Coordination must flow through shared infrastructure only.
- Keep single-instance deployments working with the current config defaults.
- Treat clustered control-plane deployments as a stricter contract than worker active-active: Postgres-backed shared runtime state plus Redis-backed coordination/presence are the supported HA shape.
- Preserve the current server-rendered dashboard model and testability through HTTP handlers and in-process server tests.

## Goals / Non-Goals

**Goals:**
- Add shared control-plane instance presence and control-link session ownership so any instance can answer which control-plane currently owns a worker connection.
- Add leader/write-role leasing for mutating control-plane operations and expose the role in APIs/dashboard.
- Extend policy publish to hand off remote deliveries through Redis-backed coordination instead of assuming all control-links are local.
- Expose control-plane HA inventory, leadership, session counts, and failover warnings in an authenticated operator surface.
- Document the control-plane HA deployment contract clearly enough that operators can distinguish worker active-active from control-plane HA prerequisites.

**Non-Goals:**
- No direct peer-to-peer RPC or gossip protocol between control-plane instances.
- No change to sidecar interception channels or worker cluster data-plane semantics.
- No attempt to eliminate websocket reconnect behavior; failed instances still rely on sidecars reconnecting through ingress.
- No full distributed transaction model for publish+ACK; the system remains at-least-once with idempotent persisted delivery state.

## Decisions

1. Extend the existing coordinator to carry ephemeral HA presence instead of inventing a second registry service.
- Decision: add control-plane instance presence and control-link session ownership operations to `clusterstate.Coordinator`, implemented by both memory and Redis backends with TTL-based expiry.
- Rationale: the coordinator already owns the HA-grade primitives we need: Redis connectivity, pub/sub, and distributed locks. Presence data is inherently ephemeral and belongs with the same backend rather than a second SQL schema.
- Alternative: add SQL tables to the control-plane runtime store for instances and sessions.
- Rejected because: SQL is already the durable store for policy/audit state, but presence is more naturally TTL-driven and should converge quickly on failover without explicit cleanup transactions.

2. Use a leader lease for mutating APIs and keep reads active-active.
- Decision: the control-plane will keep read APIs (`overview`, `contract`, `audit query`, dashboard) available on every instance, while mutating operations (`publish`, `draft create/update`, `settings save`, `rollback`) require the local instance to hold the control-plane leader lease.
- Rationale: read traffic scales naturally across instances, while write serialization is the cleanest way to avoid duplicate publish and conflicting config mutations.
- Alternative: allow all instances to write and rely only on SQL row-level uniqueness.
- Rejected because: it would still leave operator-visible ambiguity about which instance is authoritative during failover and would create noisy duplicate publish attempts.

3. Route remote policy deliveries by ownership lookup plus pub/sub fanout.
- Decision: when publishing a policy version, the leader queries shared session ownership. Local sessions are written directly; remote sessions become `QUEUED` deliveries and are handed to the owning instance through a coordinator topic. The owning instance updates the same persisted delivery row to `SENT`/`FAILED`, and the existing ACK path upgrades it to `APPLIED`.
- Rationale: this preserves the existing websocket control-link model while making ownership explicit and avoiding inter-process RPC.
- Alternative: require sticky ingress and assume publish hits the same instance that owns the target sessions.
- Rejected because: sticky routing reduces churn but does not solve cluster-wide publish or operator requests landing on a different instance.

4. Make HA visibility a first-class operator surface.
- Decision: add authenticated control-plane HA API data and a dedicated dashboard view for instance inventory, current leader, coordination backend, session ownership totals, and degraded/failover warnings.
- Rationale: control-plane HA is only shippable if operators can see which instance is active and whether remote publish handoff is healthy.
- Alternative: bury HA metadata inside existing overview JSON only.
- Rejected because: the existing overview is worker-centric and would make control-plane troubleshooting harder, not easier.

## Risks / Trade-offs

- [Ephemeral presence can disappear during Redis outages] -> Treat coordination failures as degraded HA state, keep single-instance/local behavior functional where possible, and surface readiness/dashboard warnings instead of masking the issue.
- [Leader lease drift could temporarily reject writes during failover] -> Use refreshable TTL leases with explicit status reporting and fail closed on writes rather than risking split-brain writes.
- [Queued remote deliveries add one more asynchronous stage] -> Persist `QUEUED` state before fanout and reuse existing delivery upsert semantics so retries remain idempotent.
- [Dashboard complexity increases] -> Keep the HA view narrow: instance list, leader status, session totals, and warnings, not another full observability surface.

## Migration Plan

- Single-instance control-plane deployments continue to run with memory coordination and self-owned leader status.
- Clustered control-plane deployments enable Redis coordination and shared SQL runtime state; each instance derives or is configured with a unique instance identifier and begins heartbeating presence to the coordinator.
- Publish requests start using shared ownership lookup immediately once upgraded instances are live; older single-instance behavior remains the fallback when no shared ownership entry exists.
- Rollback path: disable extra control-plane instances and run a single instance; presence data in Redis expires automatically and persisted policy/audit data remains intact in SQL.

## Open Questions

- None for this milestone. Future work may add operator-triggered leader drain or ingress-aware maintenance windows, but those are not required for the initial HA/failover cut.

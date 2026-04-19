## Why

The repository already contains the foundations for clustered deployment: shared-state stores, Redis coordination, worker heartbeats, cluster support snapshots, reference deployment assets, and node-local operational views. What is still missing is the operator contract that turns those primitives into a shippable clustered deployment story: one place to validate whether a cluster is actually supported, converged, and safe to operate.

## What Changes

- Add a control-plane cluster contract API that aggregates node-local support signals into an operator-facing deployment contract for a cluster.
- Validate clustered prerequisites and convergence across topology, shared-state, coordination, config versions, policy rollout status, and node freshness.
- Add a dedicated control-plane dashboard workflow for cluster contract visibility, warnings, and drill-down by node.
- Add an operator script that validates the cluster deployment contract against the control-plane instead of only checking one worker's `/api/system` output.
- Update roadmap and deployment docs so `v0.8.0` is represented as an implemented cluster deployment contract milestone rather than documentation-only guidance.

## Capabilities

### New Capabilities
- `cluster-deployment-contract-validation`: control-plane aggregation, validation, and operator visibility for supported clustered indie deployments.

### Modified Capabilities
- `runtime-config-history-and-rollback`: cluster operations now need convergence visibility on config versions so operators can detect mixed-version clusters before rollout completes.

## Impact

- Affected code:
  - `internal/cp/*`
  - `internal/clusterstate/*`
  - `internal/dashboard/*` and runner cluster snapshots where needed
  - `scripts/check_cluster_support.sh`
  - `docs/prdv6.md`, `docs/PRDV6_STATUS_MATRIX.md`, `docs/CLUSTER_ACTIVE_ACTIVE_DEPLOYMENT.md`
- APIs:
  - new control-plane cluster contract endpoint(s) and dashboard data flow
- Ops:
  - cluster validation moves from node-local checking to cluster-wide operator checks
- Tests:
  - new control-plane API, dashboard rendering, and validation-script coverage

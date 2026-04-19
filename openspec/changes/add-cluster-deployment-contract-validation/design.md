## Context

The codebase already implements most cluster foundations: worker registration and heartbeats, shared-state stores, Redis coordination, config version recording, policy delivery tracking, node-local cluster snapshots, and reference deployment assets. Operators can inspect those pieces indirectly through sidecar `/api/system` and control-plane overview pages, but there is still no authoritative cluster contract that answers the practical deployment question: is this cluster supported, converged, and safe to operate right now?

The missing layer is not another storage primitive. It is an operator-facing aggregation layer that converts node metadata, shared-state records, and rollout signals into a single contract with explicit warnings and machine-checkable status.

Constraints:
- Reuse the existing control-plane/server-rendered dashboard model; no frontend build pipeline.
- Build on the current shared-state and control-link model instead of inventing a new cluster membership protocol.
- Keep the contract honest: unsupported topology, stale nodes, or mixed rollout state must remain visible rather than being normalized away.
- Preserve single-node behavior; this milestone tightens clustered deployment semantics without regressing local mode.

## Goals / Non-Goals

**Goals:**
- Add a control-plane API that aggregates deployment contract status for a cluster.
- Surface cluster prerequisite validation across node topology, shared-state backend, coordination backend, node freshness, config convergence, and policy rollout convergence.
- Make the contract visible in the control-plane dashboard with clear warnings and per-node drill-down.
- Upgrade operator validation tooling so automated checks target the cluster contract endpoint rather than a single worker's local snapshot.
- Preserve enough node attribution in clustered config-version history to reason about convergence when multiple workers run the same config hash.

**Non-Goals:**
- No new control-plane HA or leader-election model in this milestone.
- No redesign of cluster shared-state stores beyond the minimal attribution needed for contract reporting.
- No attempt to clusterize `L-IPC` or `HOST-GUARD`; they remain node-local by design.
- No speculative remediation or auto-healing workflow from the dashboard yet; this milestone is validation and visibility first.

## Decisions

1. Promote cluster deployment contract to a first-class control-plane API.
- Decision: add a dedicated control-plane endpoint that computes an aggregate contract from node registrations, config versions, policy deliveries, approvals, and current cluster scope.
- Rationale: `/api/v1/cluster/overview` is intentionally broad and operational, but it does not provide a crisp deployability answer or machine-checkable validation contract.
- Alternative: continue extending overview response ad hoc.
- Rejected because: it would blur summary metrics with contract semantics and make operator automation brittle.

2. Reuse node registration metadata as the carrier for node-local topology support signals.
- Decision: extend worker registration metadata to include support-relevant fields such as shared-state driver, coordination driver, supported-topology boolean, and support warnings.
- Rationale: these signals are already computed on the worker, are cheap to publish during control-link registration, and do not require a new RPC path.
- Alternative: make the control-plane poll every worker's `/api/system` endpoint.
- Rejected because: it introduces extra network dependencies, auth fan-out, and failure modes the control-plane does not need.

3. Preserve config-version node coverage inside the shared-state record instead of treating a hash as a single writer.
- Decision: when multiple workers record the same config hash, merge node attribution into the stored config-version metadata and expose that coverage to the control-plane contract.
- Rationale: convergence needs more than “which hashes exist”; operators need to know whether the cluster has actually observed the target hash across workers.
- Alternative: keep only one row per hash with the last writer, or redesign the store schema to use a composite key immediately.
- Rejected because: the first loses too much signal, while the second is a larger migration than this milestone requires.

4. Treat the control-plane contract as the primary operator interface and keep the shell validator thin.
- Decision: the shell script will call the new control-plane cluster contract endpoint and only interpret a bounded set of contract fields and thresholds.
- Rationale: the contract logic should live in one place so dashboard and automation share exactly the same semantics.
- Alternative: duplicate validation logic in bash by separately querying nodes, deliveries, and config records.
- Rejected because: duplicated logic will drift and makes acceptance harder to trust.

## Risks / Trade-offs

- [Node metadata can become stale until reconnect] -> Limit metadata to topology/support facts that normally change only on restart or rollout, and pair it with heartbeat freshness in the contract.
- [Config convergence remains approximate if some old records predate node-coverage metadata] -> Default to explicit warnings when coverage cannot be proven rather than claiming convergence.
- [Control-plane contract may overlap with overview data] -> Keep overview as the operational summary and make the contract endpoint intentionally prescriptive and validation-oriented.
- [More warnings can look noisy in mixed or degraded labs] -> Return structured warnings plus a top-level status so automation can focus on the blocking conditions.

## Migration Plan

- Existing single-node and clustered deployments continue to start unchanged.
- Upgraded workers publish richer registration metadata automatically on reconnect/startup.
- Existing shared config-version rows remain readable; new writes add node coverage metadata opportunistically.
- Operators can switch validation from node-local `/api/system` checks to the control-plane contract endpoint without changing deployment topology.
- Rollback is low risk: the new endpoint/view can be ignored and the old node-local checks remain available.

## Open Questions

- None for this milestone. If cluster contract automation later needs active remediation, that should be a separate change after the validation model proves stable.

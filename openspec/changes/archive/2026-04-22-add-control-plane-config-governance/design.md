## Context

The control-plane MVP now covers node registration, policy publish/delivery, audit ingest, and an operator dashboard. What is still missing is config governance for the control-plane itself: `cmd/control-plane` loads `indie.yaml` once at startup, `internal/cp/server.go` exposes no settings/config version APIs, and operators must still edit YAML out of band to change control-plane behavior.

The sidecar already solved this class of problem with dashboard-driven config write-back, runtime config version history, and rollback. This milestone should give the control-plane the same operator-facing loop without overreaching into a full configuration database redesign.

Constraints:
- Keep the current deployment model lightweight: Go server-rendered HTML with inline JS, no frontend toolchain.
- Preserve the current single control-plane process scope; do not expand into multi-tenant governance or cluster-wide config rollout orchestration here.
- Avoid broad schema churn in shared-state stores unless it is required for the capability.

## Goals / Non-Goals

**Goals:**
- Add authenticated control-plane settings APIs for snapshot, update, version history, and rollback.
- Make control-plane config changes auditable with changed-field metadata and rollback lineage.
- Hot-apply the subset of control-plane settings that are safe to mutate in process, while clearly classifying restart-required fields.
- Surface the entire workflow in the control-plane dashboard through a Settings view with version history and rollback actions.
- Refresh roadmap/docs so the implemented control-plane state matches the repository.

**Non-Goals:**
- No replacement of YAML as the source of truth in this milestone.
- No new cluster-wide config distribution or multi-control-plane leader election.
- No generic schema editor for arbitrary `indie.yaml` fields.
- No live listener rebinding for settings that inherently require router or storage reinitialization.

## Decisions

1. Reuse the sidecar config-governance pattern, but keep the control-plane implementation scoped and explicit.
- Decision: add control-plane-specific settings helpers and version/rollback handlers while reusing `internal/runtimeconfig.Store` as the persistence primitive.
- Rationale: the behavior is already proven on the sidecar, and the missing capability is governance, not a new storage technology.
- Alternative: design a brand new control-plane config database and migration path first.
- Rejected because: it expands scope significantly and blocks the operator value that is actually missing today.

2. Treat control-plane config updates as an allowlisted field set with hot/restart classification.
- Decision: expose only a curated group of control-plane-relevant settings in this milestone, and explicitly label each field as `hot` or `restart` in the API/UI.
- Rationale: this keeps the contract testable, avoids accidental corruption of unrelated YAML sections, and makes rollback semantics predictable.
- Alternative: allow arbitrary YAML patch editing from the dashboard.
- Rejected because: it is brittle, unsafe, and difficult to validate or classify.

3. Keep restart-required fields in the file/version history, but do not pretend they are hot-applied.
- Decision: when a patch includes restart-only fields, write them to disk and version history, but keep the in-process effective config on the previous value until restart or rollback.
- Rationale: this matches the sidecar model and gives operators a truthful distinction between persisted state and effective runtime state.
- Alternative: reject any patch containing restart-required fields.
- Rejected because: operators still need governed persistence for those changes even if they require a later restart.

4. Add a dedicated Settings view to the control-plane dashboard instead of hiding config actions inside existing panels.
- Decision: extend the left-nav UI with a Settings panel that combines editable fields, hot/restart hints, version history, and rollback.
- Rationale: configuration governance is an operator workflow of its own and should not be buried inside Overview or Policies.
- Alternative: expose the new APIs only and defer UI.
- Rejected because: the current roadmap emphasis is operator-first delivery, not curl-first delivery.

## Risks / Trade-offs

- [Local version store remains node-local] -> Reuse the existing runtime config store now and document that full shared config governance is a later cluster concern.
- [Hot-updating access token can invalidate the current dashboard session] -> Return the updated settings immediately and keep token handling explicit in the UI/API responses.
- [Restart-only fields may confuse operators if they appear changed but are not yet effective] -> Return both applied and restart-required field lists and keep the dashboard copy explicit about persisted vs effective state.
- [Duplicating some sidecar config helper logic can drift over time] -> Keep the control-plane field list small and purpose-built rather than copying the entire sidecar settings surface.

## Migration Plan

- Existing `indie.yaml` deployments continue to work without changes.
- Upgrading only adds new authenticated control-plane APIs and runtime version records for future settings changes.
- Rollback uses the stored snapshot text and writes back atomically to the same config file path.

## Open Questions

- None for this milestone. Shared, multi-control-plane config governance remains a later roadmap item once control-plane HA is promoted from deployment design into implementation.

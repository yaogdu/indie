## Why

The control-plane can already register sidecars, publish policy, and query audits, but it still behaves like a startup-only service for its own configuration. Operators have no governed way to inspect live settings, change safe runtime fields, review history, or roll back a bad control-plane config change from the dashboard.

## What Changes

- Add authenticated control-plane settings APIs for reading effective settings, applying guarded config updates, listing config versions, and rolling back to a previous version.
- Persist control-plane config changes into version history with changed-field metadata and hot-apply vs restart-required classification.
- Introduce a dedicated Settings view in the control-plane dashboard with editable fields, runtime/restart hints, version history, and rollback actions.
- Reuse the existing YAML-backed config file model for now, but make control-plane config governance explicit, auditable, and operator-driven like the sidecar dashboard flow.
- Update roadmap and control-plane docs to mark the new governance capability as part of the next control-plane milestone.

## Capabilities

### New Capabilities
- `control-plane-config-governance`: authenticated control-plane settings management with version history, rollback, and dashboard workflow.

### Modified Capabilities
- `runtime-config-history-and-rollback`: extend the config history model so the project documents both sidecar and control-plane governed runtime config flows.

## Impact

- Affected code:
  - `cmd/control-plane/*`
  - `internal/cp/*`
  - `internal/runtimeconfig/*`
  - `docs/prdv6.md`, `docs/PRDV6_STATUS_MATRIX.md`, `docs/CONTROL_PLANE_MVP.md`
- APIs:
  - new control-plane endpoints for settings read/update, config version listing, and rollback
- Storage:
  - reuse local runtime config version storage alongside existing control-plane runtime/shared-state stores
- UX:
  - control-plane dashboard gains a Settings panel and operator rollback workflow

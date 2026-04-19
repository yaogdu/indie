## Why

`v0.6.0` closed the control-plane MVP protocol and storage loops, but the operator surface is still too thin for daily use: node inventory is summary-only, policy work stays API-centric, and audit review cannot yet be filtered or exported across sidecars. `v0.7.0` should turn the control-plane into a usable operations console rather than a protocol demo.

## What Changes

- Expand the control-plane dashboard from a single summary page into a multi-panel operations surface with Sidecars, Policies, Audit, and Overview views.
- Add sidecar inventory filters and sidecar detail drill-down that include recent audit activity and cost context for one node.
- Add policy-management APIs/UI for draft inspection, server-side validate/test execution, publish actions, and version comparison summaries.
- Introduce a built-in policy template catalog with template metadata, preview, and create-draft-from-template workflow.
- Add cross-sidecar audit query and export APIs with filterable timeline output for node, decision, channel, provider, repo, and time window.
- Keep the implementation lightweight: no heavy frontend build chain, no external marketplace dependency, and no multi-tenant/RBAC scope in this milestone.

## Capabilities

### New Capabilities
- `control-plane-operations-dashboard`: multi-panel control-plane UI and APIs for overview, sidecars, policies, and operator drill-down.
- `control-plane-policy-template-catalog`: built-in policy template catalog with preview and draft creation from templates.
- `control-plane-audit-query-export`: cross-sidecar audit query, filtering, and export from the control-plane.

### Modified Capabilities
- None.

## Impact

- Affected code:
  - `internal/cp/*`
  - `cmd/control-plane/*`
  - `internal/clusterstate/*`
  - `internal/dashboard/*` patterns reused by control-plane UI
- APIs:
  - new control-plane endpoints for sidecar filters/detail, template listing/preview/use, audit query/export, and policy workbench data
- Storage:
  - reuses existing control-plane runtime store and shared-state audit/analytics stores
- UX:
  - control-plane dashboard becomes an operator-facing console with richer navigation and policy workflows

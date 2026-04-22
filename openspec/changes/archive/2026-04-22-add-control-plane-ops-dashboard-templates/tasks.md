## 1. Sidecar Operations Surface

- [x] 1.1 Add control-plane sidecar inventory/detail APIs with operational filters and recent node-specific context
- [x] 1.2 Extend control-plane overview payloads with the aggregates needed by the richer operator views
- [x] 1.3 Rework the control-plane dashboard into a multi-panel navigation surface for overview, sidecars, policies, and audit

## 2. Policy Workbench and Templates

- [x] 2.1 Add built-in policy template assets and server-side template catalog loader/metadata model
- [x] 2.2 Add template list/detail/create-draft APIs and integrate them with existing draft/validate/test/publish flows
- [x] 2.3 Extend the policy dashboard workflow to preview templates, inspect drafts, and trigger validate/test/publish actions

## 3. Audit Query and Export

- [x] 3.1 Add control-plane audit query APIs with cross-sidecar filters for window, node, decision, channel, provider, repo, session, and keyword
- [x] 3.2 Add filtered audit export endpoints in operator-consumable formats and wire them into the dashboard
- [x] 3.3 Include recent per-sidecar audit summaries in sidecar detail responses and UI drill-down

## 4. Validation and Documentation

- [x] 4.1 Add automated tests for template catalog, sidecar filters/detail, audit query/export, and dashboard rendering
- [x] 4.2 Run targeted and broader Go test coverage for the new control-plane milestone
- [x] 4.3 Update PRDv6 and operator docs to mark the v0.7.0 control-plane milestone current

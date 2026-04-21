## 1. Runtime Documents And Bootstrap

- [x] 1.1 Add runtime document keys, version-path mappings, and seed helpers for `routing.upstream_governance` and `onboarding.transparent_interception`
- [x] 1.2 Extend baseline export/bootstrap SQL and cluster/local startup scripts to include the new runtime documents
- [x] 1.3 Add validation helpers and unit tests for governance/transparent runtime snapshots

## 2. Upstream Governance Engine

- [x] 2.1 Implement upstream profile, route rule, and client-binding data structures plus deterministic rule evaluation
- [x] 2.2 Wire governed route resolution into single-entry request handling while preserving legacy protocol-route fallback
- [x] 2.3 Expose selected upstream profile and route source in request identity / audit metadata

## 3. Dashboard Governance APIs

- [x] 3.1 Add backend APIs for reading, validating, and updating upstream governance and transparent interception documents
- [x] 3.2 Add dashboard panels for upstream profiles/rules and transparent interception status/controls
- [x] 3.3 Extend Runtime Baseline preview/export to include the new runtime documents and their version metadata

## 4. Proxy And Transparent Ingress Integration

- [x] 4.1 Extend C-HTTPS / MITM forwarding to use governed upstream resolution when runtime governance is enabled
- [x] 4.2 Add transparent interception runtime status plumbing and platform readiness checks
- [x] 4.3 Add macOS/Linux helper scripts for enabling, disabling, and validating transparent interception with fail-open behavior

## 5. Observability And Operations

- [x] 5.1 Extend traffic/audit records and filters with `ingress_mode`, original destination, selected upstream profile, and route source
- [x] 5.2 Add operations/dashboard status for transparent interception support, activation state, and last health result
- [x] 5.3 Extend analytics and timeline views so governed traffic remains attributable across ingress modes

## 6. Verification And Documentation

- [x] 6.1 Add unit/integration tests for single-entry governed routing, proxy governed routing, and runtime version history
- [x] 6.2 Add platform/helper tests or smoke validation for transparent interception scripts
- [x] 6.3 Update README, USAGE, deployment docs, and rollout guidance for three-mode onboarding and team baseline promotion

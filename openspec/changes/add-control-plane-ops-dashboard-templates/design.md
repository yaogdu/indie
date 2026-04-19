## Context

The control-plane MVP now has the protocol and persistence primitives in place: node registry, publish workflow, delivery tracking, and audit ingest all work. What is missing is the operator workflow layer. The current dashboard is a single summary view, policy work is mostly API-first, and audit investigation cannot be filtered or exported across sidecars from one place.

This milestone should stay aligned with the project's existing constraints:
- Keep deployment simple: Go server-rendered HTML with inline JS, no new frontend toolchain.
- Reuse the existing stores and policy tooling where possible rather than creating a parallel control-plane stack.
- Preserve the single-node control-plane scope; do not introduce RBAC, tenancy, or rollout orchestration here.

## Goals / Non-Goals

**Goals:**
- Turn the control-plane dashboard into a multi-panel operations console with explicit views for overview, sidecars, policies, and audit activity.
- Add filterable sidecar inventory and per-sidecar drill-down with recent audit and cost context.
- Add policy template catalog APIs and workflow to generate drafts from built-in templates.
- Expose control-plane audit query/export endpoints that work across all registered sidecars and support operator filters.
- Surface existing server-side validate/test/publish features in the control-plane UI so policy work is operable without ad-hoc curl usage.

**Non-Goals:**
- No external marketplace sync or remote template distribution.
- No code-editor-grade YAML IDE or full diff viewer with syntax highlighting libraries.
- No new storage backends or schema migrations beyond what is needed to persist template metadata or query responses.
- No cluster-wide rollout coordination, staged deploys, or multi-tenant access control.

## Decisions

1. Rebuild the control-plane dashboard around the proven sidecar dashboard interaction model.
- Decision: keep the control-plane HTML server-rendered and adopt the left-nav, panel-based structure already proven in `internal/dashboard/index_html.go`.
- Rationale: the user already pushed the sidecar dashboard toward an operator-friendly enterprise layout. Reusing the interaction model lowers cognitive overhead and implementation risk.
- Alternative: fully extract and unify a shared frontend bundle first.
- Rejected because: it is a larger refactor than the milestone requires, and delays the operator features that actually matter now.

2. Implement control-plane operator views with dedicated JSON APIs rather than overloading the existing summary endpoints.
- Decision: add focused APIs for sidecar list/detail, policy templates, and audit query/export while keeping existing overview/version/delivery endpoints stable.
- Rationale: the MVP endpoints remain useful, and new operator views need richer filters and response payloads.
- Alternative: mutate existing endpoints into shape.
- Rejected because: it would create compatibility churn and mix summary and operator concerns into the same handlers.

3. Build the template catalog from local, versioned YAML assets in-repo.
- Decision: ship template definitions from a local directory in `internal/cp/policy/templates/`, with metadata exposed by API and template material expanded into drafts on demand.
- Rationale: local templates are reviewable, testable, and deployment-simple. They also align with the user's requirement that policy evolution remains operator-reviewed rather than autonomous.
- Alternative: store templates only in the database or fetch them remotely.
- Rejected because: remote/template-service dependencies are out of scope, and DB-only definitions are harder to review in-code.

4. Reuse shared-state audit storage for query/export, and enrich in memory for control-plane drill-down.
- Decision: query from `clusterstate.AuditStore` with time-window filtering, then apply control-plane-specific filters and export formatting in the server layer.
- Rationale: audit data already lands in shared storage; duplicating it into a separate control-plane audit table would add latency, extra writes, and reconciliation risk.
- Alternative: add a second audit persistence path specific to the control-plane UI.
- Rejected because: it duplicates the source of truth and complicates exports.

5. Keep policy workbench actions server-side and state-light.
- Decision: the UI will call existing validate/test/publish/drafts APIs and the new template APIs directly, while the browser only manages selected filters, previews, and form state.
- Rationale: policy validation and publish rules are security-sensitive and already implemented server-side. The browser should not invent new semantics.
- Alternative: move more logic into client-side orchestration.
- Rejected because: it creates drift risk and increases frontend complexity without meaningful operator value.

## Risks / Trade-offs

- Richer dashboard surface increases control-plane HTML/JS size -> keep the UI modular in rendering functions and avoid pulling in build tooling.
- Audit export through shared-state store may be memory-heavy for large windows -> enforce explicit limits/default windows and stream NDJSON for export.
- Local template catalog can drift from shipped default policy rules -> cover templates with validation/test checks and document their intended posture.
- Sidecar detail cost drill-down may only reflect data observable in current shared analytics snapshots -> present this as recent summary context, not as a billing-grade ledger.

## Migration Plan

1. Add template catalog assets and metadata loader.
2. Extend control-plane APIs for sidecar filters/detail and audit query/export.
3. Replace the current summary-only dashboard HTML with the multi-panel operator surface.
4. Add tests for templates, audit filters/export, and sidecar drill-down APIs.
5. Update PRD and operator docs to mark `v0.7.0` current once the code and tests are green.

## Open Questions

- None for this milestone. Template scope will stay local-only, and multi-node control-plane UX remains deferred to the cluster/HA milestone.

# PRDv6 Current Status Matrix

> Last updated: 2026-04-19
> Scope: compare the rewritten roadmap PRD (`docs/prdv6.md`) against the current repository implementation.
> Backup note: the original pre-rewrite PRD is preserved at `docs/prdv6.recovered.md`.

---

## Purpose

This document is the execution-facing companion to `docs/prdv6.md`.

Use it for three things:

1. Acceptance: decide whether a PRD item is already deliverable now.
2. Scheduling: decide what belongs in the next milestone instead of mixing roadmap and current state.
3. Scope control: keep out-of-scope items from re-entering implementation implicitly.

## Status Legend

| Status | Meaning |
|--------|---------|
| Current | Implemented in the repository and expected to be testable now |
| In Progress | Implementation exists or has started, but delivery quality is not yet settled |
| Planned | Clear direction exists, but current repository does not yet deliver it |
| Out of Scope | Explicitly excluded from the current product scope |

---

## Executive Summary

| Bucket | Count | Notes |
|--------|-------|-------|
| Current | 26 | Sidecar baseline, hardened policy pack, policy CLI, runtime config history, graceful restart, perf baseline, dashboard, control-plane MVP, ops dashboard, templates, settings governance, enterprise client foundations, active-active worker cluster baseline, deployment contract, multi-node ops views, multi-control-plane HA/failover |
| In Progress | 0 | No blocker remains inside the single-node sidecar baseline |
| Planned | 0 | No committed roadmap item remains outside the current baseline matrix |
| Out of Scope | 2 | SSO/RBAC/multi-tenant governance, Windows host-guard/transparent onboarding |

## Global Assessment

| Dimension | Assessment |
|-----------|------------|
| Product baseline | The local sidecar is already beyond a simple prototype and is suitable as the current product baseline |
| Biggest documentation risk | Old PRD mixed current state and roadmap, which caused acceptance ambiguity |
| Biggest product gap | Shared config-center ergonomics and operator UX still need hardening beyond the delivered HA baseline |
| Biggest engineering gap | Config governance still relies on YAML write-back plus runtime history rather than a dedicated shared config database |
| Biggest operational gap | Multi-instance failover/runbook soak and richer cross-view operations UX are now the next operational hardening layer |

---

## Matrix

### A. Product Baseline

| PRD Area | Status | Current Reality | Main Evidence | Gap / Next Step |
|----------|--------|-----------------|---------------|-----------------|
| Product positioning as local AI safety sidecar | Current | Matches implementation | `cmd/indie/main.go`, `docs/FEATURES_IMPLEMENTED.md` | None |
| Sidecar-first architecture | Current | Fully true; local sidecar is the actual product base today | `internal/runner/`, `internal/dashboard/`, `internal/policy/` | None |
| Control plane as part of architecture | Current | Control-plane now covers single-node operation plus multi-instance HA with leader-gated writes, publish handoff, session ownership, and operator visibility | `cmd/control-plane/main.go`, `internal/cp/`, `internal/cp/ha.go`, `docs/CONTROL_PLANE_MVP.md` | Continue operator/runbook polish only |

### B. Runtime and Interception Channels

| PRD Area | Status | Current Reality | Main Evidence | Gap / Next Step |
|----------|--------|-----------------|---------------|-----------------|
| CLI runtime entry | Current | `exec`, `token`, `version` are implemented | `cmd/indie/main.go` | None |
| L-IPC interception | Current | Implemented and observable | `internal/runner/exec.go`, `docs/FEATURES_IMPLEMENTED.md` | None |
| L-HTTP interception | Current | Implemented, includes single-entry routing | `internal/runner/channel_servers.go` | Continue traffic visibility polish only |
| C-HTTPS interception | Current | Implemented with CONNECT support and optional MITM | `internal/runner/channel_servers.go`, `internal/obfuscator/` | Continue MITM UX polishing only |
| HOST-GUARD interception | Current | Implemented for macOS/Linux with coverage reporting | `internal/hostguard/`, `internal/runner/host_guard_status.go`, `openspec/specs/host-guard-non-invasive-interception/spec.md` | None |
| Transparent onboarding / per-channel enable-disable | Current | Implemented through settings/runtime status, with platform boundaries | `openspec/specs/transparent-agent-onboarding/spec.md`, `internal/channel/`, `internal/dashboard/` | Keep operator UX stable |
| Unified interception observability schema | Current | Implemented across traffic/audit/cost views | `openspec/specs/unified-interception-observability/spec.md`, `internal/dashboard/server.go` | None |

### C. Policy Engine and Security Rules

| PRD Area | Status | Current Reality | Main Evidence | Gap / Next Step |
|----------|--------|-----------------|---------------|-----------------|
| YAML policy engine | Current | Implemented | `internal/policy/engine.go` | None |
| P0 hard deny semantics | Current | Implemented via policy cascade and static security signatures | `internal/policy/engine.go`, `internal/risk/signature.go` | None |
| Triad aggregation | Current | Implemented and tested | `internal/policy/triad.go`, `internal/policy/engine_test.go` | None |
| Session anti-slicing risk accumulation | Current | Implemented | `internal/policy/`, `internal/semantic/` | None |
| Enterprise-scale default rule set from PRD section 2.1 | Current | Implemented with filesystem destruction, exfiltration, privilege escalation, persistence, and destructive DB categories | `policy.default.yaml` | None |
| Rule coverage with positive/negative/bypass tests for every new class | Current | Implemented with category-driven regression coverage | `internal/policy/engine_test.go`, `internal/policy/tooling_test.go` | None |

### D. Policy Tooling

| PRD Area | Status | Current Reality | Main Evidence | Gap / Next Step |
|----------|--------|-----------------|---------------|-----------------|
| `indie policy validate` | Current | Implemented with YAML/schema, regex, and conflict checks | `cmd/indie/main.go`, `internal/policy/validate.go` | None |
| `indie policy test` | Current | Implemented with scenario library and single-payload evaluation | `cmd/indie/main.go`, `internal/policy/test.go`, `internal/policy/testdata/scenarios.yaml` | None |
| Policy conflict/redundancy analysis | Current | Implemented for duplicate, redundant, conflict, and obvious shadowing cases | `internal/policy/tooling.go`, `internal/policy/tooling_test.go` | None |

### E. HITL and Approval Flow

| PRD Area | Status | Current Reality | Main Evidence | Gap / Next Step |
|----------|--------|-----------------|---------------|-----------------|
| APPROVE pending queue | Current | Implemented | `internal/approval/`, `internal/dashboard/server.go` | None |
| Dashboard approve/deny flow | Current | Implemented | `internal/dashboard/` | None |
| Approval timeout / persistence / nonce idempotency | Current | Implemented | `internal/approval/store.go`, tests in `internal/approval/*_test.go` | None |
| Feishu approval webhook | Current | Implemented | `internal/runner/approval_webhook.go`, `indie.yaml` | None |

### F. Audit, Traffic, and Observability

| PRD Area | Status | Current Reality | Main Evidence | Gap / Next Step |
|----------|--------|-----------------|---------------|-----------------|
| Local SQLite audit storage | Current | Implemented | `internal/audit/logger.go` | None |
| Audit hash chain verification | Current | Implemented | `internal/audit/logger.go`, dashboard verify API | None |
| Traffic and audit pagination/filtering | Current | Implemented | `internal/dashboard/server.go`, `internal/dashboard/index_html.go` | None |
| Correlation across traffic and audit views | Current | Implemented by shared `request_id/session_id` dimensions | `internal/dashboard/server.go`, current UI | Continue UX refinement |
| Request/response preview | Current | Implemented | `internal/dashboard/index_html.go` | None |
| Model/provider/path/target surfacing | Current | Implemented | `internal/dashboard/server.go`, `internal/dashboard/index_html.go` | Continue aggregation polish only |

### G. Cost Attribution

| PRD Area | Status | Current Reality | Main Evidence | Gap / Next Step |
|----------|--------|-----------------|---------------|-----------------|
| Session-level cost attribution | Current | Implemented | `internal/cost/engine.go`, `internal/dashboard/` | None |
| Repo-level cost attribution | Current | Implemented | `internal/cost/engine.go`, `internal/dashboard/` | None |
| API key-level attribution | Current | Implemented | `internal/cost/engine.go`, `internal/dashboard/` | None |
| Model/provider retention in analytics | Current | Implemented | `internal/cost/engine.go`, `internal/dashboard/index_html.go` | None |
| Restart-safe cost restoration | Current | Implemented | `internal/runner/cost_restore.go` | None |

### H. Semantic and SSE

| PRD Area | Status | Current Reality | Main Evidence | Gap / Next Step |
|----------|--------|-----------------|---------------|-----------------|
| Semantic drift engine | Current | Implemented | `internal/semantic/engine.go` | Threshold/policy tuning remains product work |
| Optional local LLM/SLM scoring | Current | Implemented | `internal/semantic/llm_client.go` | Operational tuning only |
| SSE stream analyzer | Current | Implemented | `internal/sse/engine.go` | None |

### I. Dashboard and Operations Surface

| PRD Area | Status | Current Reality | Main Evidence | Gap / Next Step |
|----------|--------|-----------------|---------------|-----------------|
| Local dashboard with auth | Current | Implemented | `internal/dashboard/server.go` | None |
| Operations panel with channel runtime data | Current | Implemented | `docs/FEATURES_IMPLEMENTED.md`, `internal/dashboard/index_html.go` | None |
| Channel enable/disable from dashboard | Current | Implemented | settings pipeline in `internal/runner/exec.go`, UI in `internal/dashboard/` | None |
| Traffic Logs page | Current | Implemented | `internal/dashboard/index_html.go` | Continue UX polish |
| Cost Analytics page | Current | Implemented | `internal/dashboard/index_html.go` | Continue aggregation polish |
| Restart Service from dashboard | Current | Implemented and handoff-safe for the local sidecar baseline | `internal/dashboard/server.go`, `internal/runner/graceful_restart.go`, `internal/integration/graceful_restart_test.go` | None |

### J. Runtime Config Management

| PRD Area | Status | Current Reality | Main Evidence | Gap / Next Step |
|----------|--------|-----------------|---------------|-----------------|
| YAML-backed config loading | Current | Implemented | `internal/config/config.go` | None |
| Dashboard settings write-back + reload | Current | Implemented | `internal/runner/exec.go`, `internal/dashboard/server.go` | None |
| SQLite-backed runtime config with history/rollback | Current | Implemented with local config version history, rollback, and suggestion persistence | `internal/runtimeconfig/store.go`, `internal/runner/runtime_versions.go`, `internal/dashboard/server.go` | None |
| Control-plane-aligned config persistence model | Current | Implemented as authenticated settings APIs with YAML write-back, local config version history, rollback, runtime hot/restart classification, and HA leader gating for mutating paths | `internal/cp/settings.go`, `internal/cp/settings_handlers.go`, `internal/runtimeconfig/store.go`, `internal/cp/dashboard_html.go`, `internal/cp/ha.go` | Dedicated shared config DB/history remains future hardening, not a current blocker |

### K. Graceful Restart and Process Model

| PRD Area | Status | Current Reality | Main Evidence | Gap / Next Step |
|----------|--------|-----------------|---------------|-----------------|
| Restart API and handoff metadata | Current | Implemented and visible end-to-end | `internal/runner/graceful_restart.go`, `internal/runner/graceful_restart_test.go`, `internal/integration/graceful_restart_test.go` | None |
| Nginx-style seamless worker handoff | Current | Completed for the single-node sidecar baseline | `internal/runner/graceful_restart.go`, `internal/integration/graceful_restart_test.go` | None |
| Scripted restart for local ops | Current | Implemented | `scripts/indie_restart.sh` | Note that script still uses stop/start, not graceful dashboard handoff |

### L. Enterprise / Control Plane Foundations

| PRD Area | Status | Current Reality | Main Evidence | Gap / Next Step |
|----------|--------|-----------------|---------------|-----------------|
| Sidecar WebSocket control link client | Current | Implemented | `internal/enterprise/control_link.go` | None |
| Token refresh manager | Current | Implemented | `internal/enterprise/token_manager.go` | None |
| Signed policy verification | Current | Implemented | `internal/enterprise/policy_verifier.go` | None |
| Audit outbox / at-least-once backfill | Current | Sidecar outbox plus control-plane ingest/ACK are implemented end-to-end | `internal/enterprise/outbox.go`, `internal/runner/enterprise_runtime.go`, `internal/cp/server.go` | None |
| Asset sync and BYO CA boundaries | Current | Implemented on sidecar side | `internal/enterprise/asset_cache.go`, `internal/enterprise/byoca.go` | Needs server counterpart later |
| Control-plane server (`cmd/control-plane`, `internal/cp/*`) | Current | Implemented with HTTP API, WebSocket control-link, publish workflow, ingest ACK, HA leader lease/presence, remote publish handoff, and explicit non-leader write responses | `cmd/control-plane/main.go`, `internal/cp/server.go`, `internal/cp/ha.go`, `internal/cp/runtime_store.go` | Keep extending failover soak and deployment validation |

### M. Control Plane UI and Policy Marketplace

| PRD Area | Status | Current Reality | Main Evidence | Gap / Next Step |
|----------|--------|-----------------|---------------|-----------------|
| Control-plane dashboard | Current | Implemented as an operations UI for overview, contract, sidecars, policies, audit, settings governance, and HA topology/leader visibility | `internal/cp/dashboard_html.go`, `internal/cp/server.go`, `internal/cp/cluster_contract.go`, `internal/cp/ha.go` | Continue UX polish and cross-view drill-down only |
| Policy templates / marketplace | Current | Implemented with built-in template catalog, preview, and draft creation workflow | `internal/cp/policy_templates.go`, `internal/cp/server.go`, `internal/cp/ops_dashboard_test.go` | External marketplace sync remains out of scope |
| Server-side policy validate/test API | Current | Implemented on the control-plane publish surface and explicit validate/test endpoints | `internal/cp/server.go`, `internal/policy/tooling.go` | None |

### N. Storage Abstraction

| PRD Area | Status | Current Reality | Main Evidence | Gap / Next Step |
|----------|--------|-----------------|---------------|-----------------|
| Sidecar local SQLite storage | Current | Implemented | `internal/audit/`, `internal/approval/`, `internal/enterprise/outbox.go` | None |
| Control-plane storage abstraction | Current | Implemented with runtime-store abstraction and SQL backends | `internal/cp/runtime_store.go`, `internal/cp/bootstrap.go` | Keep expanding operational tooling around backend choice |
| PostgreSQL support | Current | Control-plane runtime store and shared-state stores both support PostgreSQL and serve as the durable state layer for clustered worker/control-plane deployments | `internal/cp/runtime_store.go`, `internal/clusterstate/sql_stores.go`, `internal/cp/bootstrap.go` | Keep deployment assets and operational guidance aligned |

### O. Testing and Verification

| PRD Area | Status | Current Reality | Main Evidence | Gap / Next Step |
|----------|--------|-----------------|---------------|-----------------|
| Full automated sidecar regression | Current | Implemented | `make check-full`, `scripts/check_all_scenarios.sh` | Keep expanding coverage |
| Walkthrough acceptance scripts | Current | Implemented | `scripts/walkthrough_p0.sh`, `scripts/walkthrough_host_guard.sh`, `scripts/walkthrough_dashboard_full.sh` | Keep stable |
| Fault injection scripts | Current | Implemented | `scripts/fault_*.sh` | None |
| `make perf-baseline` target | Current | Implemented with canonical script, report doc, and fixture-backed report smoke test | `Makefile`, `scripts/perf_baseline.sh`, `scripts/test_perf_baseline_report.sh`, `docs/PERFORMANCE_BASELINE.md` | None |
| Control-plane test suite (`internal/cp/*`) | Current | Implemented with auth, reconnect, publish/ACK, ingest dedupe, bootstrap, settings update, version history, rollback, cluster contract API, HA leader gating, publish handoff, dashboard, and operator script coverage | `internal/cp/server_test.go`, `internal/cp/control_plane_flow_test.go`, `internal/cp/ops_dashboard_test.go`, `internal/cp/cluster_contract_test.go`, `internal/cp/ha_test.go` | Keep extending with higher-level multi-process scenarios |

### P. Cluster / HA Roadmap

| PRD Area | Status | Current Reality | Main Evidence | Gap / Next Step |
|----------|--------|-----------------|---------------|-----------------|
| Active-active cluster deployment model | Current | Same binary now supports the worker cluster runtime, shared-state inventory, readiness/drain semantics, reference deployment assets, and can be paired with HA control-plane instances behind ingress | `internal/runner/cluster_runtime.go`, `deploy/cluster/`, `openspec/changes/add-active-active-cluster-ha/`, `openspec/changes/add-control-plane-ha-failover/` | Keep deployment assets and operator validation evolving |
| Cluster prerequisite contract (`LB + Postgres + Redis`) | Current | Implemented through worker support metadata, control-plane cluster contract aggregation, and operator validation script thresholds | `internal/runner/exec.go`, `internal/cp/cluster_contract.go`, `scripts/check_cluster_support.sh`, `docs/CLUSTER_ACTIVE_ACTIVE_DEPLOYMENT.md` | Keep deployment assets and operator docs aligned |
| Node-local boundary for `L-IPC / HOST-GUARD` in cluster | Current | Explicit in runtime metadata, support warnings, docs, and cluster contract reporting; only gateway channels participate in cluster ingress | `internal/runner/cluster_runtime.go`, `internal/runner/exec.go`, `docs/prdv6.md` | None |
| Multi-node control-plane operations view | Current | Control-plane can now aggregate shared-state worker inventory, contract status, config convergence, policy convergence, sidecar drill-down, and HA instance/session topology across the cluster | `internal/cp/dashboard_html.go`, `internal/cp/cluster_contract.go`, `internal/cp/sidecar_ops.go`, `internal/cp/ha.go` | Continue operator UX polish only |
| Multi-control-plane HA / failover | Current | Control-plane now supports multi-instance deployment with coordinator-backed leader lease, instance/session presence, remote publish handoff, write gating, and dashboard/API visibility | `cmd/control-plane/main.go`, `internal/cp/ha.go`, `internal/clusterstate/coordination.go`, `internal/cp/dashboard_html.go`, `docs/CONTROL_PLANE_MVP.md` | Keep adding higher-level failover soak tests and operator drills |

### Q. Scope Boundaries

| PRD Area | Status | Current Reality | Main Evidence | Gap / Next Step |
|----------|--------|-----------------|---------------|-----------------|
| SSO / RBAC / multi-tenant governance | Out of Scope | Explicitly not part of the current line | `docs/prdv6.md`, `docs/FEATURES_IMPLEMENTED.md` | None |
| Windows host-guard / transparent onboarding | Out of Scope | Explicitly excluded | `openspec/specs/transparent-agent-onboarding/spec.md`, `docs/prdv6.md` | None |

---

## Acceptance Guidance

Use this matrix as the rule for release conversations:

- `Current`: may be used in acceptance documents and external feature statements.
- `In Progress`: may be demoed internally, but should not be marketed as fully closed.
- `Planned`: roadmap only; do not use as current capability.
- `Out of Scope`: reject scope creep unless product direction changes explicitly.

## Recommended Next Milestone Order

1. Promote control-plane config governance from YAML write-back to a stronger shared config DB/control-center model.
2. Add multi-process failover and chaos-style regression for control-plane HA beyond unit/integration coverage.
3. Continue policy evolution assist and operator suggestion loops on top of the existing audit/traffic substrate.
4. Keep refining dashboard drill-down, ranking, and multi-node operator UX.
5. Keep deployment assets and cluster/control-plane runbooks aligned with supported topology.


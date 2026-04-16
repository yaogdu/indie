# PRDv6 Current Status Matrix

> Last updated: 2026-04-16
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
| Current | 12 | Sidecar, channels, dashboard, audit, cost, host-guard, enterprise client foundations |
| In Progress | 2 | Graceful restart / worker handoff, observability polish |
| Planned | 6 | Default policy expansion, policy CLI, config DB-ization, control plane server, control plane dashboard/templates, storage abstraction |
| Out of Scope | 3 | Cluster/HA, SSO/RBAC/multi-tenant governance, Windows host-guard/transparent onboarding |

## Global Assessment

| Dimension | Assessment |
|-----------|------------|
| Product baseline | The local sidecar is already beyond a simple prototype and is suitable as the current product baseline |
| Biggest documentation risk | Old PRD mixed current state and roadmap, which caused acceptance ambiguity |
| Biggest product gap | Default enterprise policy pack is still too thin |
| Biggest engineering gap | Control-plane server side is still not implemented |
| Biggest operational gap | Graceful restart still leaves duplicate workers/listeners in steady state |

---

## Matrix

### A. Product Baseline

| PRD Area | Status | Current Reality | Main Evidence | Gap / Next Step |
|----------|--------|-----------------|---------------|-----------------|
| Product positioning as local AI safety sidecar | Current | Matches implementation | `cmd/indie/main.go`, `docs/FEATURES_IMPLEMENTED.md` | None |
| Sidecar-first architecture | Current | Fully true; local sidecar is the actual product base today | `internal/runner/`, `internal/dashboard/`, `internal/policy/` | None |
| Control plane as part of architecture | Planned | Only sidecar-facing enterprise client foundations exist; no server implementation yet | `internal/enterprise/`, `internal/runner/enterprise_runtime.go` | Build control-plane server in a later milestone |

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
| Enterprise-scale default rule set from PRD section 2.1 | Planned | Current default YAML still has only four baseline rules | `policy.default.yaml` | Expand default pack into the categories defined in PRD |
| Rule coverage with positive/negative/bypass tests for every new class | Planned | Only partial coverage exists for current baseline and engine behaviors | `internal/policy/engine_test.go` | Add category-driven test matrix |

### D. Policy Tooling

| PRD Area | Status | Current Reality | Main Evidence | Gap / Next Step |
|----------|--------|-----------------|---------------|-----------------|
| `indie policy validate` | Planned | Not implemented | `cmd/indie/main.go` shows no policy subcommand | Add CLI + validator logic |
| `indie policy test` | Planned | Not implemented | `cmd/indie/main.go`, no `internal/policy/testdata/scenarios.yaml` | Add scenario library and report output |
| Policy conflict/redundancy analysis | Planned | Not implemented | No validator package exists for this purpose | Implement as part of policy tooling milestone |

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
| Restart Service from dashboard | Current | Implemented | `internal/dashboard/server.go`, `internal/runner/graceful_restart.go` | Reliability still not fully closed |

### J. Runtime Config Management

| PRD Area | Status | Current Reality | Main Evidence | Gap / Next Step |
|----------|--------|-----------------|---------------|-----------------|
| YAML-backed config loading | Current | Implemented | `internal/config/config.go` | None |
| Dashboard settings write-back + reload | Current | Implemented | `internal/runner/exec.go`, `internal/dashboard/server.go` | None |
| SQLite-backed runtime config with history/rollback | Planned | Not implemented as described in PRD | No `internal/config/runtime.go` or config SQLite store exists | Introduce config history/rollback design |
| Control-plane-aligned config persistence model | Planned | Not implemented | Current model is file write-back + runtime reload | Revisit after control-plane MVP |

### K. Graceful Restart and Process Model

| PRD Area | Status | Current Reality | Main Evidence | Gap / Next Step |
|----------|--------|-----------------|---------------|-----------------|
| Restart API and handoff metadata | In Progress | Implemented and visible | `internal/runner/graceful_restart.go`, `internal/runner/graceful_restart_test.go` | None at API level |
| Nginx-style seamless worker handoff | In Progress | Partially implemented, but not stable enough to declare complete | live verification plus `internal/runner/graceful_restart.go` | Fix old-worker drain/exit and duplicate-listener steady-state |
| Scripted restart for local ops | Current | Implemented | `scripts/indie_restart.sh` | Note that script still uses stop/start, not graceful dashboard handoff |

### L. Enterprise / Control Plane Foundations

| PRD Area | Status | Current Reality | Main Evidence | Gap / Next Step |
|----------|--------|-----------------|---------------|-----------------|
| Sidecar WebSocket control link client | Current | Implemented | `internal/enterprise/control_link.go` | None |
| Token refresh manager | Current | Implemented | `internal/enterprise/token_manager.go` | None |
| Signed policy verification | Current | Implemented | `internal/enterprise/policy_verifier.go` | None |
| Audit outbox / at-least-once backfill | Current | Implemented on sidecar side | `internal/enterprise/outbox.go`, `internal/runner/enterprise_runtime.go` | Control-plane ingest endpoint not yet implemented |
| Asset sync and BYO CA boundaries | Current | Implemented on sidecar side | `internal/enterprise/asset_cache.go`, `internal/enterprise/byoca.go` | Needs server counterpart later |
| Control-plane server (`cmd/control-plane`, `internal/cp/*`) | Planned | Not implemented | Repository has no such server tree | Build single-node control-plane MVP |

### M. Control Plane UI and Policy Marketplace

| PRD Area | Status | Current Reality | Main Evidence | Gap / Next Step |
|----------|--------|-----------------|---------------|-----------------|
| Control-plane dashboard | Planned | Not implemented | No control-plane frontend/server exists | Build after control-plane MVP |
| Policy templates / marketplace | Planned | Not implemented | No template store or control-plane template API exists | Build after control-plane CRUD is available |
| Server-side policy validate/test API | Planned | Not implemented | No `internal/cp/api` tree exists | Build after local CLI validator/tester lands |

### N. Storage Abstraction

| PRD Area | Status | Current Reality | Main Evidence | Gap / Next Step |
|----------|--------|-----------------|---------------|-----------------|
| Sidecar local SQLite storage | Current | Implemented | `internal/audit/`, `internal/approval/`, `internal/enterprise/outbox.go` | None |
| Control-plane storage abstraction | Planned | Not implemented | No control-plane store layer exists yet | Introduce with server build |
| PostgreSQL support | Planned | Not implemented | No PG implementation exists | Defer until after control-plane MVP |

### O. Testing and Verification

| PRD Area | Status | Current Reality | Main Evidence | Gap / Next Step |
|----------|--------|-----------------|---------------|-----------------|
| Full automated sidecar regression | Current | Implemented | `make check-full`, `scripts/check_all_scenarios.sh` | Keep expanding coverage |
| Walkthrough acceptance scripts | Current | Implemented | `scripts/walkthrough_p0.sh`, `scripts/walkthrough_host_guard.sh`, `scripts/walkthrough_dashboard_full.sh` | Keep stable |
| Fault injection scripts | Current | Implemented | `scripts/fault_*.sh` | None |
| `make perf-baseline` target | Planned | Not implemented under that exact target | `Makefile` has `load-baseline`, not `perf-baseline` | Add explicit perf target and baseline doc |
| Control-plane test suite (`internal/cp/*`) | Planned | Not implemented | No control-plane server exists | Add when server work starts |

### P. Scope Boundaries

| PRD Area | Status | Current Reality | Main Evidence | Gap / Next Step |
|----------|--------|-----------------|---------------|-----------------|
| Cluster / HA | Out of Scope | Explicitly not part of the current line | `docs/prdv6.md`, `docs/FEATURES_IMPLEMENTED.md` | None |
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

1. Expand the default enterprise policy pack.
2. Add `indie policy validate` and `indie policy test`.
3. Close graceful restart steady-state duplication.
4. Add explicit performance baseline target and report.
5. Revisit config history/rollback design.
6. Start control-plane server MVP only after sidecar baseline is stable.


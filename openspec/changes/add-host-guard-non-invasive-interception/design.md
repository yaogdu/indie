## Context

indie already intercepts MCP, forward proxy, and reverse proxy traffic when clients explicitly route through sidecar entrypoints. The remaining gap is host-level operations initiated by agent runtimes (for example, direct local command execution outside MCP tool paths), which can bypass consistent policy enforcement and attribution.

This change introduces a non-invasive host-guard expansion for macOS/Linux only, with unified policy and observability semantics across all channels.

Constraints:
- Keep existing gateway behavior backward-compatible.
- Avoid mandatory per-project code changes in agent repositories.
- Preserve local-first runtime and low-latency decisions.
- Windows is explicitly out of scope.

## Goals / Non-Goals

**Goals:**
- Add host-level interception signals for agent-driven local operations on macOS/Linux.
- Keep onboarding low-friction for MCP, proxy, and reverse-proxy interception (no invasive repo rewiring).
- Reuse existing policy cascade (P0/P1/R-levels) across host and network channels.
- Unify traffic/audit records so channel-specific events are queryable with the same dimensions.
- Expose runtime enable/disable controls and health visibility in dashboard.

**Non-Goals:**
- No Windows implementation in this change.
- No cluster/HA redesign or distributed scheduler.
- No replacement of existing MCP/proxy engines; this is an extension layer.
- No requirement to capture full payload bodies for opaque encrypted traffic without MITM.

## Decisions

1. **Introduce a synthetic `host-guard` channel into the existing normalized request model**
   - Decision: map host-level events to normalized actions (`EXEC`, `WRITE`, `EGRESS`) and pass through the same policy/approval/audit pipeline.
   - Why: avoids a parallel risk engine and keeps decisions consistent across channels.
   - Alternative: standalone host policy engine.
   - Rejected: would duplicate rules and fragment audit semantics.

2. **Use a two-tier signal collection model for host interception**
   - Decision:
     - Tier A (default): non-invasive user-space collection and attribution hooks that require no repository changes.
     - Tier B (optional privileged mode): OS-level process/file/network probes for stronger coverage.
   - Why: balances deployability and coverage while preserving local developer experience.
   - Alternative: privileged-only collection.
   - Rejected: too high deployment friction and reduced adoption.

3. **Treat transparent onboarding as runtime capability switches, not static startup-only wiring**
   - Decision: expose per-channel enable/disable controls (MCP, proxy, reverse proxy, host-guard) through dashboard-backed config hot reload.
   - Why: enables rapid troubleshooting and staged rollout without restarting every workflow.
   - Alternative: restart-required toggles only.
   - Rejected: poor operational ergonomics.

4. **Standardize observability with channel-agnostic core fields + channel-specific extension fields**
   - Decision: all records MUST include `request_id`, `session_id`, `channel`, `action`, `decision`, `reason`, `repo`, `timestamp`; optional fields include `provider`, `target`, `path`, `preview`.
   - Why: supports unified filtering, pagination, and analytics across mixed traffic types.
   - Alternative: separate schemas per channel.
   - Rejected: dashboard queries become inconsistent and hard to operate.

5. **Apply strict platform boundary in code and docs**
   - Decision: enforce runtime guardrails so host-guard capability is enabled only on Darwin/Linux and returns explicit unsupported status elsewhere.
   - Why: prevents accidental cross-platform drift and hidden unsupported behavior.
   - Alternative: soft “best effort” fallback on unsupported OS.
   - Rejected: ambiguous safety guarantees.

## Risks / Trade-offs

- [Host interception coverage differs by privilege mode] -> expose coverage state explicitly in dashboard and audit metadata.
- [Additional event volume affects dashboard performance] -> add pagination defaults and indexed query fields.
- [False positives for local dev tooling] -> rely on existing R3 approval path and scoped allow policies.
- [Operational confusion with multiple channels enabled] -> provide per-channel status and last-error signals in operations view.
- [Privileged probe setup complexity on Linux/macOS] -> ship explicit setup scripts and fallback to non-privileged mode.

## Migration Plan

1. Add config schema for host-guard capability and transparent onboarding switches.
2. Extend normalized request model and policy bridge with `host-guard` channel support.
3. Implement host signal adapters (Tier A first, Tier B optional), with OS guards for macOS/Linux only.
4. Extend audit/traffic storage schema and dashboard APIs for unified fields and pagination.
5. Add dashboard controls for per-channel enable/disable and hot-reload apply.
6. Roll out in phases: observe-only -> approve/alert -> enforce deny for high-risk patterns.
7. Rollback: disable `host-guard` feature flag and keep existing MCP/proxy behavior unchanged.

## Open Questions

- Which Tier B probe backend is preferred for Linux in V1 (auditd vs eBPF) under current deployment constraints?
- Should host-guard enforcement default to observe-only when running without privileged probes?
- Do we need separate retention policies for host telemetry versus network traffic logs?

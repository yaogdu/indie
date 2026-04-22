## Context

indie currently supports multiple interception channels, but onboarding still depends on client-specific wiring (proxy flags, per-provider endpoint habits, or channel-specific setup). This creates inconsistent adoption and gaps where traffic bypasses policy/audit/cost controls. The change introduces a single local entrypoint that classifies protocol shape at request time and routes to the correct upstream target while preserving the existing governance pipeline.

Constraints:
- Keep macOS/Linux behavior aligned with current sidecar architecture.
- Preserve existing channel configs for backward compatibility during migration.
- Do not introduce a hard dependency on cloud control plane for routing decisions.
- Unknown or ambiguous protocol classification must fail safely and be auditable.

## Goals / Non-Goals

**Goals:**
- Provide one local gateway entrypoint that accepts both OpenAI-compatible and Claude-style traffic.
- Automatically classify protocol/provider/model hints from request headers and body shape.
- Route classified requests to configured upstream destinations with existing policy/risk/cost enforcement.
- Standardize traffic telemetry so dashboard can filter by protocol/provider/model/session/repo.
- Keep migration low-risk with compatibility mode and rollback path.

**Non-Goals:**
- Replacing existing L-HTTP/C-HTTPS channel internals in this change.
- Adding new provider-specific business logic beyond OpenAI-compatible and Claude protocols.
- Implementing Windows-specific host-network interception behavior.
- Building new enterprise SSO/RBAC workflows in this change.

## Decisions

### 1) Single-entry listener over per-protocol local ports
- Decision: add one configurable local listener as the preferred client ingress.
- Rationale: reduces onboarding entropy and avoids requiring users to pick a provider-specific local endpoint.
- Alternative considered: keep separate listener per protocol and auto-switch at client scripts; rejected because it still leaks complexity to users and scripts.

### 2) Deterministic classifier pipeline
- Decision: classify in fixed order using transport + request-shape signals:
  1. explicit content hints (headers/path prefixes if present),
  2. request body schema keys (OpenAI-style vs Claude-style payload forms),
  3. configured provider/model aliases.
- Rationale: deterministic order keeps behavior debuggable and avoids random fallback.
- Alternative considered: ML-based classifier; rejected due to opacity and unnecessary latency for protocol detection.

### 3) Unknown classification is deny-by-default with explicit reason
- Decision: when classifier confidence is insufficient, reject and emit a structured audit/traffic record with reason `AUTO_PROTOCOL_UNCLASSIFIED`.
- Rationale: avoids silent bypass and keeps operator visibility.
- Alternative considered: optimistic default route to OpenAI-compatible upstream; rejected as unsafe (wrong upstream, policy blind spots).

### 4) Unified routing context object
- Decision: normalize protocol/provider/model/session/repo/request path into a routing context before policy/cost/audit.
- Rationale: one context object avoids duplicated extraction logic across components and improves dashboard consistency.
- Alternative considered: each subsystem extracts independently; rejected because field drift already causes inconsistent dashboard data.

### 5) Compatibility-first rollout
- Decision: keep existing channel configs active; new single-entry mode is opt-in default for fresh installs, toggleable for existing installs.
- Rationale: limits regression risk and enables quick rollback.
- Alternative considered: forced migration; rejected because users may rely on existing scripts/ports.

## Risks / Trade-offs

- [Classifier false negatives on edge payloads] -> Add fixture-driven tests with real client payload samples; expose reason codes for quick triage.
- [Provider alias misconfiguration causes wrong upstream route] -> Validate config at startup and reject ambiguous alias maps.
- [Higher request-path complexity adds latency] -> Keep classification in-memory and bounded; target sub-millisecond average classification cost.
- [Telemetry volume growth] -> Reuse existing retention/pruning policy and store only preview-safe request metadata.

## Migration Plan

1. Add config schema for single-entry listener and protocol routing table.
2. Implement classifier + router behind feature toggle.
3. Emit dual-path telemetry (existing + normalized fields) during transition.
4. Update dashboard filters/list views to consume normalized fields.
5. Run integration tests for OpenAI-compatible and Claude-style traffic through single-entry mode.
6. Roll out with compatibility mode enabled; existing channel paths remain available.
7. Rollback plan: disable single-entry toggle and fall back to prior channel-specific routing without data migration.

## Open Questions

- Whether to support user-defined classifier rules in V1 or defer to follow-up change after baseline stabilization.

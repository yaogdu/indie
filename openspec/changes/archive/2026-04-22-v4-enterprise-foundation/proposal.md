## Why

The current sidecar-first gateway is production-usable for single-node workflows, but enterprise deployment needs centralized policy control, stronger policy trust guarantees, and durable offline behavior without sacrificing local resilience. We need a V4 foundation now to turn the existing local safety gateway into an enterprise-operable control/data-plane system.

## What Changes

- Add outbound `WebSocket + TLS 1.3` control-plane connectivity from sidecar for policy sync, asset sync, and control notifications.
- Introduce signed policy package validation (signature, `jti`, version monotonicity, clock-skew checks, rollback-safe loading).
- Add enterprise identity subject model (`user + device`) with stable device identity persistence and runtime subject binding.
- Add durable offline audit backfill with at-least-once delivery and control-plane idempotent dedupe contract.
- Add enterprise egress asset sync semantics (control-plane priority, TTL, incremental resync on reconnect).
- Add formal `INTERCEPT_ONLY` enforcement/exit behavior for cost-governed degradation mode.
- Add BYO-CA private key boundary controls (no disk private-key persistence, KMS/HSM-backed signing boundary).
- Add preflight scanner timeout circuit-breaker escalation policy (default fail-open with bounded fail-closed protection window).

## Capabilities

### New Capabilities
- `enterprise-control-plane-link`: Sidecar outbound secure session, token lifecycle, reconnect, and control message handling.
- `signed-policy-distribution`: Signed policy package transport, anti-replay checks, rollback-safe activation, and auditability.
- `enterprise-subject-identity`: User/device/repo/agent identity model and deterministic subject mapping used in policy evaluation.
- `offline-audit-backfill`: Local outbox buffering, eviction policy, at-least-once resend, ACK-based deletion, and dedupe semantics.
- `enterprise-asset-sync`: Control-plane asset sync, conflict precedence, TTL handling, and incremental convergence.
- `intercept-only-cost-guard`: Cost-threshold isolation mode behavior, action matrix, and recovery controls.
- `byoca-key-boundary`: BYO CA trust model with strict private-key handling boundaries and operational constraints.
- `preflight-circuit-breaker`: Preflight timeout escalation and auto-recovery behavior for scanner degradation.

### Modified Capabilities
- None.

## Impact

- Affected runtime paths: sidecar startup, config loading, hot reload application, policy engine update flow, cost enforcement path, and audit pipeline.
- Affected modules: `internal/runner`, `internal/config`, `internal/policy`, `internal/audit`, `internal/cost`, and new enterprise control-plane client package(s).
- New protocol/API contracts: control-plane WebSocket message schema, policy package envelope/signature schema, audit ACK protocol, and asset snapshot/version schema.
- Operational impact: enterprise token rotation, offline buffering limits, control-plane observability, and BYO-CA key-management integration requirements.

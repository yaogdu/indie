## Context

The existing indie runtime is a local-first sidecar that already enforces policy, audit, approvals, cost, semantic, and dashboard capabilities on a single node. The V4 enterprise direction introduces a control-plane integration layer while preserving sidecar autonomy and low-latency enforcement in disconnected environments.

Current constraints and decisions already finalized in PRD:
- Outbound sidecar control link is `WebSocket + TLS 1.3`.
- Authentication model is `Access Token + Refresh Token` (24h access refresh cadence).
- Control plane is authoritative for policy and asset versions.
- Offline mode must continue indefinitely with cached policy and deferred audit upload.
- Policy package loading requires signature verification, anti-replay checks, and rollback safety.
- Sensitive key boundaries require BYO-CA trust with no local CA private-key persistence.

Stakeholders:
- Security platform team (policy governance, audit ingestion).
- Dev productivity/platform engineering (sidecar reliability and developer UX).
- Enterprise compliance/audit consumers.

## Goals / Non-Goals

**Goals:**
- Add enterprise control-plane connectivity without regressing local enforcement reliability.
- Define deterministic identity/subject mapping used in policy evaluation and audit records.
- Guarantee verifiable policy provenance and anti-replay behavior.
- Provide durable offline audit outbox with bounded local resource usage.
- Add deterministic asset-sync precedence and convergence behavior.
- Formalize cost isolation mode (`INTERCEPT_ONLY`) behavior and exit paths.
- Enforce BYO-CA private-key handling boundaries and secure key operations.
- Define preflight timeout circuit-breaker behavior to balance safety and usability.

**Non-Goals:**
- Implement SSO/organization RBAC and approval routing workflows in V4.0.
- Introduce distributed data-plane clustering or multi-sidecar coordination.
- Build full certificate lifecycle automation for enterprise endpoint fleet management.
- Replace existing local enforcement engine with control-plane remote decisioning.

## Decisions

### 1. Control Link Protocol and Session Model
- Use a persistent outbound WebSocket session over TLS 1.3 from sidecar to control plane.
- Use access token for session authentication; refresh token remains in OS-protected storage.
- Sidecar performs proactive token refresh before expiration and retries with bounded exponential backoff.

Why:
- Outbound WebSocket is firewall-friendly and supports low-latency server push (policy update, state commands).
- Token-based auth avoids mTLS certificate operational burden in heterogeneous enterprise environments.

Alternatives considered:
- mTLS: stronger client cert identity but high ops overhead (issuance, revocation, fleet drift).
- Pull-only HTTP polling: simpler transport, but poorer freshness and higher policy propagation latency.

### 2. Policy Package Trust Envelope
- Policy packages include metadata envelope: `alg`, `kid`, `version`, `issued_at`, `expire_at`, `jti`, `payload`, `signature`.
- Sidecar validates signature against pinned control-plane public key set.
- Anti-replay constraints:
  - Clock skew tolerance: ±30s.
  - Reject stale/duplicate `jti`.
  - Reject non-monotonic `version` unless explicit signed rollback directive exists.

Why:
- Ensures policy provenance, replay resistance, and downgrade protection in disconnected/reconnect scenarios.

Alternatives considered:
- Unsiged policy pull + TLS-only trust: insufficient against compromised intermediaries.
- Strict monotonic-only versions with no rollback path: operationally brittle during bad rollout events.

### 3. Enterprise Identity and Subject Binding
- Identity model fields: `user_email`, `device_uuid`, `repo_remote`, `agent_hash`, `agent_name`.
- Subject for policy evaluation and audit is computed as `subject = user_email + device_uuid`.
- `device_uuid` generation:
  - preferred deterministic hardware-derived value,
  - fallback random UUID on first install for unstable environments,
  - persisted in secure OS storage.

Why:
- Stable subject identity enables policy consistency and auditable attribution across restarts.

Alternatives considered:
- User-only subject: weak against token sharing/device cloning.
- Device-only subject: insufficient accountability in shared devices.

### 4. Offline Outbox and Audit Delivery Semantics
- Delivery contract is at-least-once.
- Local outbox (SQLite table) retains records until control-plane ACK.
- Control plane dedupes by event UUID/hash for idempotent ingest.
- Outbox limits enforced by count and size; eviction prioritizes dropping low-risk `ALLOW` records first.

Why:
- Provides durable operation in unreliable networks with manageable sidecar complexity.

Alternatives considered:
- Exactly-once transport semantics: high implementation and state coordination cost.
- Best-effort fire-and-forget: unacceptable audit loss risk.

### 5. Asset Sync Precedence and Convergence
- Control plane asset snapshot/version is authoritative.
- Sidecar maintains cached snapshot with 12h TTL.
- On reconnect, version mismatch triggers incremental sync before policy evaluation resumes with stale-sensitive egress dimensions.

Why:
- Ensures deterministic trust boundary behavior and minimizes stale egress decisions.

Alternatives considered:
- Merge local and remote lists equally: hard to reason about conflict and security ownership.

### 6. INTERCEPT_ONLY Cost Isolation Mode
- Triggered when tenant/project/user budget reaches hard threshold.
- Enforcement matrix:
  - block: `WRITE`, `EXEC`, `EGRESS` to `CLOUD`/`SYSTEM` target classes;
  - allow: local `READ` and internal `LOG` actions.
- Exit logic:
  - manual clear by control-plane command (default),
  - optional auto-cooldown fallback for mis-triggered isolation.

Why:
- Preserves observability and read-only assistance while preventing risky state mutation and exfiltration.

### 7. BYO-CA Key Boundary
- BYO CA trust chain is supported.
- CA private keys must not be persisted locally in recoverable form.
- Signing operations use KMS/HSM-backed interfaces or ephemeral in-memory scoped keys.

Why:
- Aligns with enterprise PKI controls and secret-handling compliance.

### 8. Preflight Timeout Circuit Breaker
- Preflight scanner remains synchronous with default fail-open timeout behavior (2s).
- Timeout streak detector: 5 consecutive timeouts within 10 minutes escalates to fail-closed for 300s.
- Auto-recovery attempts after cool-down; each transition is audited.

Why:
- Balances developer flow continuity with bounded blind-spot exposure during dependency failures.

## Risks / Trade-offs

- [Control-plane dependency growth] → Keep enforcement local-first and treat control plane as policy/state sync, not inline decision dependency.
- [Clock skew false rejects for policy updates] → Emit explicit `CLOCK_SKEW_WARN`, include server time hints, and permit bounded skew window.
- [Offline outbox growth under long partitions] → Enforce strict outbox quotas and risk-aware eviction policy with dashboard alerting.
- [Token compromise risk] → Use short-lived access tokens, secure refresh token storage, rotation, and revoke-on-suspicion path.
- [Overblocking during preflight circuit escalation] → Limit fail-closed escalation window and provide explicit operator override.
- [Operational complexity for BYO-CA integration] → Separate trust-chain validation from signing path; provide integration contract docs and readiness checks.

## Migration Plan

1. Add config surface and runtime structures for control-plane link, identity fields, and outbox controls (disabled by default behind enterprise mode flag).
2. Implement control-plane client with heartbeat, token refresh, and signed policy update processing.
3. Introduce identity binding and subject projection into existing policy/audit pipeline.
4. Add outbox storage/ACK processor and control-plane ingestion idempotency key usage.
5. Add asset sync cache/version logic and enforce precedence in egress evaluation context.
6. Add INTERCEPT_ONLY policy hook and dashboard/runtime status propagation.
7. Add BYO-CA boundary checks and startup preflight validation for key-handling mode.
8. Add preflight timeout streak tracker and escalation state machine with audit events.
9. Rollout in stages:
   - observe-only mode,
   - policy sync + audit backfill,
   - enforce control-driven isolation and circuit-breaker actions.
10. Rollback strategy:
   - disable enterprise control link and revert to local standalone mode,
   - continue local policy/audit behavior with no data-plane downtime.

## Open Questions

- Should policy rollback directives be represented as signed metadata flag or dedicated command channel event type?
- What is the exact revocation propagation SLA for compromised refresh tokens?
- Does control-plane dedupe key use `event_hash` only, or `(event_hash, tenant_id)` composite for multi-tenant ingestion partitions?
- Which KMS/HSM integration modes are mandatory for V4.0 GA vs optional provider adapters?

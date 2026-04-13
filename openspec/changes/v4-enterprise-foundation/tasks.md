## 1. Enterprise Config & Runtime Skeleton

- [x] 1.1 Add enterprise configuration section for control-plane endpoint, token policy, asset TTL, and outbox limits
- [x] 1.2 Add runtime feature flags and startup validation for V4 enterprise mode
- [x] 1.3 Add structured status snapshot fields for control link, policy package state, outbox depth, and intercept-only mode

## 2. Control-Plane Link (WebSocket + TLS)

- [x] 2.1 Implement outbound WebSocket + TLS 1.3 client with reconnect and heartbeat
- [x] 2.2 Implement access-token authentication handshake and secure refresh-token loading from OS-protected storage
- [x] 2.3 Implement token refresh flow with pre-expiry rotation and retry/backoff behavior
- [x] 2.4 Add control message dispatcher for policy update, asset update, and mode commands

## 3. Signed Policy Distribution

- [x] 3.1 Define policy package envelope model (`alg/kid/version/issued_at/expire_at/jti/payload/signature`)
- [x] 3.2 Implement signature verification against trusted control-plane public keys
- [x] 3.3 Implement anti-replay checks for `jti`, version monotonicity, and ±30s clock-skew validation
- [x] 3.4 Implement rollback-safe activation path with signed rollback directive support
- [x] 3.5 Emit audit events for accept/reject/rollback outcomes and clock-skew warnings

## 4. Enterprise Identity & Subject Binding

- [x] 4.1 Add identity collectors for user email, repo remote URL, and agent hash/name
- [x] 4.2 Implement stable device UUID generation with deterministic-first and random fallback strategy
- [x] 4.3 Persist device UUID in secure local storage and enforce reuse across restarts/upgrades
- [x] 4.4 Inject computed subject (`user + device`) and identity tuple into policy evaluation and audit records

## 5. Offline Audit Outbox & Backfill

- [x] 5.1 Add local SQLite outbox table and DAO for pending audit upload records
- [x] 5.2 Implement at-least-once sender loop with ACK-based deletion semantics
- [x] 5.3 Implement outbox quota enforcement (max count + max size) with risk-aware eviction policy
- [x] 5.4 Implement control-plane dedupe key propagation using event hash/UUID
- [x] 5.5 Add dashboard and metrics surfacing for outbox depth, retries, and overflow alerts

## 6. Asset Sync Authority & Egress Context

- [x] 6.1 Add versioned asset snapshot model and local cache with default 12h TTL
- [x] 6.2 Implement reconnect-time incremental asset sync when local and control-plane versions diverge
- [x] 6.3 Enforce control-plane authoritative precedence when conflicts exist
- [x] 6.4 Integrate asset snapshot state into egress triad context and degraded-state warnings
- [x] 6.5 Emit auditable asset version transition events

## 7. INTERCEPT_ONLY Cost Isolation Mode

- [x] 7.1 Add mode transition trigger at hard budget threshold across tenant/project/user hierarchy
- [x] 7.2 Implement intercept-only enforcement matrix for blocked and allowed action/target combinations
- [x] 7.3 Implement manual clear command path from control plane
- [x] 7.4 Implement optional cooldown auto-recovery path with timer-based state transitions
- [x] 7.5 Push mode transitions to dashboard and control-link status stream

## 8. BYO-CA Key Boundary Enforcement

- [x] 8.1 Add BYO-CA trust-chain validation path and startup preflight checks
- [x] 8.2 Add key-boundary guardrails to reject recoverable local CA private-key persistence
- [x] 8.3 Implement KMS/HSM signing adapter interface for certificate signing operations
- [x] 8.4 Add optional process-scoped ephemeral key mode with guaranteed teardown on shutdown

## 9. Preflight Circuit Breaker

- [x] 9.1 Add timeout streak tracker for preflight scanner outcomes
- [x] 9.2 Implement escalation rule (5 consecutive timeouts in 10m => fail-closed 300s)
- [x] 9.3 Implement recovery transition back to default fail-open timeout behavior
- [x] 9.4 Emit explicit audit and metrics for escalation/recovery state changes

## 10. Testing, Fault Injection, and Rollout Readiness

- [x] 10.1 Add unit tests for control-link auth/refresh, policy verification, anti-replay, and subject derivation
- [x] 10.2 Add integration tests for offline buffering, ACK deletion, dedupe safety, and asset resync precedence
- [x] 10.3 Add integration tests for intercept-only enforcement and exit semantics
- [x] 10.4 Add integration tests for preflight circuit-breaker escalation and recovery
- [x] 10.5 Add fault-injection scripts for token refresh failure, clock skew, outbox overflow, and control-plane disconnect
- [x] 10.6 Update operations documentation with enterprise runbook, rollback path, and DoD verification checklist

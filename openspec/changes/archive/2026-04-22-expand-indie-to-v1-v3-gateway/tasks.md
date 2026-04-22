## 1. Foundation and Configuration

- [x] 1.1 Add capability flags and channel configuration (`l_ipc`, `l_http`, `c_https`) to runtime config model
- [x] 1.2 Define normalized request/response model with mandatory `channel` and `direction` fields
- [x] 1.3 Introduce adapter registry to route each ingress channel into shared policy pipeline
- [x] 1.4 Add fail strategy wiring (`fail_closed` default, optional `fail_open`) across new channels
- [x] 1.5 Define canonical `risk_signature` generation (sorted params, normalized paths, canonical destination identity)

## 2. Multi-Channel Traffic Interception

- [x] 2.1 Implement L-HTTP ingress adapter and bind it to existing policy/audit flow
- [x] 2.2 Implement C-HTTPS CONNECT tunnel entrypoint with target-domain allowlist enforcement
- [x] 2.3 Ensure channel-aware policy matching supports subject/resource/action/context + channel constraints
- [x] 2.4 Add process lifecycle safeguards to terminate/reap managed child processes on gateway exit
- [x] 2.5 Implement priority cascade evaluator (`P0 hard blacklist -> P1 triad`) with R4 short-circuit semantics
- [x] 2.6 Implement session behavior log with 120-second association window for `A/B/C` triad signals
- [x] 2.7 Enforce R3-only approval cache lookup and session-scoped trust revocation after any R4 decision

## 3. Reverse Proxy Privacy Obfuscation

- [x] 3.1 Implement local CA bootstrap and dynamic leaf certificate cache with TTL
- [x] 3.2 Implement request masking pipeline that replaces configured sensitive identifiers before upstream forwarding
- [x] 3.3 Implement response unmasking pipeline using session-scoped mapping restore
- [x] 3.4 Add scope-aware mapping key model (`session_id + scope_id + raw_symbol`) and collision handling

## 4. SSE Code Admission Control

- [x] 4.1 Implement incremental SSE parser state machine (`wait/capture/analyze`) with fragment-safe reconstruction
- [x] 4.2 Add bounded ring buffer and asynchronous analyzer trigger on threshold/stop signal
- [x] 4.3 Integrate rule-driven analyzer output (`ALLOW/ALERT/DENY`) into session enforcement workflow
- [x] 4.4 Add timeout and degraded-path behavior so stream forwarding remains within latency budget

## 5. Storage, Audit, and Operations

- [x] 5.1 Add SQLite migration for symbol mapping and multi-channel audit metadata fields
- [x] 5.2 Implement mapping retention and pruning policy (TTL and size cap)
- [x] 5.3 Extend dashboard/API payloads for channel and mask/unmask status visibility
- [x] 5.4 Add startup preflight checks for CA trust, interception targets, and max body size
- [x] 5.5 Implement unknown-egress policy store with allowlist hot reload and temporary-vs-persistent trust tagging
- [x] 5.6 Implement persistent allowlist update path using atomic write and ownership/permission validation
- [x] 5.7 Implement domain canonicalization with `eTLD+1 + explicit policy` constraints (no blind subdomain merge)

## 6. Validation and Rollout

- [x] 6.1 Add unit tests for adapters, policy channel matching, SSE parser, and mapping isolation
- [x] 6.2 Add integration tests for L-IPC/L-HTTP/C-HTTPS end-to-end interception flows
- [x] 6.3 Add fault-injection tests for fail strategy, analyzer timeout, cert failures, and restart recovery
- [x] 6.4 Execute phased rollout plan (M1->M2->M3) with rollback toggles validated per stage
- [x] 6.5 Add evaluator tests for priority cascade, 2/3 triad escalation, and 120-second stale-event eviction
- [x] 6.6 Add cache-safety tests for risk-signature drift and R4-triggered session cache revocation
- [x] 6.7 Add egress-policy tests for localhost exception, non-standard port detection, and hot-reload behavior

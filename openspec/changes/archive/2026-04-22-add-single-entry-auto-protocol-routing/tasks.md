## 1. Config & Single Entry Bootstrap

- [x] 1.1 Add config schema for single-entry listener, protocol routing table, and provider/model alias mapping.
- [x] 1.2 Implement startup validation for routing config (including ambiguous alias rejection).
- [x] 1.3 Wire a feature toggle that enables single-entry mode while preserving existing channel configs for compatibility.

## 2. Protocol Classification

- [x] 2.1 Implement deterministic classifier with precedence: explicit hints, payload-shape keys, then alias fallback.
- [x] 2.2 Build normalized routing context object carrying protocol/provider/model/session/repo/target-path metadata.
- [x] 2.3 Implement unclassified handling that returns deterministic deny reason `AUTO_PROTOCOL_UNCLASSIFIED`.

## 3. Protocol-Aware Routing

- [x] 3.1 Implement router dispatch from normalized protocol to configured upstream target.
- [x] 3.2 Integrate OpenAI-compatible forwarding path in single-entry mode.
- [x] 3.3 Integrate Claude forwarding path in single-entry mode.

## 4. Governance & Telemetry Integration

- [x] 4.1 Ensure auto-routed traffic reuses existing policy/risk/cost decision pipeline before upstream send.
- [x] 4.2 Emit unified traffic log fields for protocol/provider/model/session/repo and request target/path preview.
- [x] 4.3 Emit auditable deny events for unclassified traffic with machine-readable reason and reason hash.

## 5. Dashboard & API Updates

- [x] 5.1 Update dashboard traffic views to show normalized protocol/provider/model for single-entry traffic.
- [x] 5.2 Add/adjust dashboard query filters for protocol/provider/model/session/repo on traffic logs.
- [x] 5.3 Keep legacy timeline behavior compatible while exposing unclassified deny reason clearly.

## 6. Automated Validation

- [x] 6.1 Add unit tests for classifier precedence, alias fallback, and unclassified outcomes.
- [x] 6.2 Add integration tests for OpenAI-compatible routing through single-entry mode.
- [x] 6.3 Add integration tests for Claude routing through single-entry mode.
- [x] 6.4 Add regression tests proving deny/cost governance decisions still apply on auto-routed traffic.

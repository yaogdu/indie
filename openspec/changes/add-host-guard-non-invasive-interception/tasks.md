## 1. Config and Runtime Gating

- [x] 1.1 Add `host_guard` configuration section (enable flag, mode, probe settings) to config schema and defaults.
- [x] 1.2 Extend runtime channel state model to track MCP, L-HTTP, C-HTTPS, and host-guard independently.
- [x] 1.3 Add OS guardrails so host-guard features activate only on macOS/Linux and report explicit unsupported status elsewhere.

## 2. Host-Guard Normalization and Policy Bridge

- [x] 2.1 Extend normalized event model with `channel=host-guard` and actions (`EXEC`, `WRITE`, `EGRESS`).
- [x] 2.2 Implement host-guard adapter that maps collected host signals to normalized policy requests with correlation IDs.
- [x] 2.3 Route host-guard events through existing priority cascade (`P0 -> P1 triad -> approval/allow`) without introducing a parallel engine.
- [x] 2.4 Attach coverage metadata (full vs observe-only) to host-guard policy and audit context.

## 3. Host Signal Collection (macOS/Linux)

- [x] 3.1 Implement Tier A non-invasive collector for user-space host signals and session attribution.
- [x] 3.2 Define and implement Tier B optional privileged probe interfaces for Darwin/Linux backends.
- [x] 3.3 Add privilege detection and automatic fallback from Tier B to Tier A with deterministic status reporting.
- [x] 3.4 Add collector tests for action classification, target classification, and correlation integrity.

## 4. Transparent Agent Onboarding

- [x] 4.1 Implement runtime onboarding manager that can enable or disable interception channels without full process restart.
- [x] 4.2 Add macOS onboarding helpers for transparent proxy routing and readiness/error reporting.
- [x] 4.3 Add Linux onboarding helpers for transparent proxy routing and readiness/error reporting.
- [x] 4.4 Add onboarding failure telemetry and last-error surfaces for each channel.

## 5. Unified Observability Data Plane

- [x] 5.1 Add/extend storage schema so all channels persist required core fields (`request_id`, `session_id`, `channel`, `action`, `decision`, `reason`, `repo`, `timestamp`).
- [x] 5.2 Add optional extension fields (`provider`, `target`, `path`, `preview`) with deterministic placeholder behavior for missing values.
- [x] 5.3 Implement pagination and filter parameters for traffic log APIs (channel/session/repo/decision/time range).
- [x] 5.4 Implement pagination and filter parameters for audit timeline APIs (channel/session/repo/decision/time range).
- [x] 5.5 Ensure traffic and audit entries remain correlatable by shared identifiers.

## 6. Dashboard and Operator UX

- [x] 6.1 Add channel control panel for independent MCP/L-HTTP/C-HTTPS/host-guard enable/disable with live status.
- [x] 6.2 Add host-guard coverage indicator (full/observe-only/unsupported) and channel last-error display.
- [x] 6.3 Add Traffic Logs page filters and pagination controls aligned with backend query capabilities.
- [x] 6.4 Add Audit Timeline filters and pagination controls aligned with backend query capabilities.
- [x] 6.5 Extend cost views with stable `session_id` and `repo` dimensions plus model/provider markers when available.

## 7. Validation and Safeguards

- [x] 7.1 Add unit tests for host-guard normalization and policy cascade outcomes (`ALLOW`, `APPROVE`, `DENY`).
- [x] 7.2 Add integration tests covering end-to-end ingestion for MCP, proxy, reverse proxy, and host-guard channels.
- [x] 7.3 Add tests for unsupported-platform behavior to verify Windows remains explicitly out of scope.
- [x] 7.4 Add load tests for paginated traffic/audit endpoints to verify query stability under higher event volume.

## 8. Documentation and Acceptance

- [x] 8.1 Update operations docs with macOS/Linux onboarding steps, troubleshooting, and explicit Windows exclusion.
- [x] 8.2 Add acceptance walkthrough for validating host-guard interception plus proxy/reverse-proxy/MCP coexistence.
- [x] 8.3 Document rollback plan (disable host-guard and onboarding switches while preserving existing gateway channels).

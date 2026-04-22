## 1. Control-Plane Runtime Bootstrap

- [x] 1.1 Define control-plane configuration fields for listen address, token auth, sidecar stale thresholds, and publish/ingest options
- [x] 1.2 Harden `cmd/control-plane` startup, health, and readiness paths around the shared-state backend already selected by config
- [x] 1.3 Add startup docs and sample commands for running the control-plane locally against the existing repo config model

## 2. WebSocket Control Link

- [x] 2.1 Add authenticated WebSocket endpoint(s) in `internal/cp` that match the sidecar `ControlLink` client expectations
- [x] 2.2 Implement control-link session tracking, heartbeat freshness, disconnect handling, and reconnect-safe state transitions
- [x] 2.3 Add message dispatch hooks for policy publish and coordination messages, with per-sidecar delivery status visibility

## 3. Sidecar Registry and Node APIs

- [x] 3.1 Persist sidecar registration and heartbeat updates into the shared node registry model
- [x] 3.2 Expose authenticated inventory and node-detail APIs from `cmd/control-plane` / `internal/cp`
- [x] 3.3 Preserve node-local troubleshooting identifiers and surface stale/draining/exited states consistently

## 4. Policy Publish Workflow

- [x] 4.1 Add control-plane draft policy storage and version metadata persistence
- [x] 4.2 Reuse local policy validate/test tooling on the server side before publish is allowed
- [x] 4.3 Sign published policy versions and deliver publish messages to connected sidecars over the control link
- [x] 4.4 Record per-sidecar publish ACK or failure status for operator inspection

## 5. Audit Ingest and ACK

- [x] 5.1 Add batched audit ingest API compatible with the existing sidecar outbox payload and ACK-by-event-hash model
- [x] 5.2 Make ingest idempotent so retried hashes do not create duplicate accepted events
- [x] 5.3 Surface recent ingest success/failure state in API and operations responses

## 6. Operations Dashboard and Validation

- [x] 6.1 Extend the control-plane dashboard/API to show node counts, health distribution, publish status, and ingest status
- [x] 6.2 Add unit/integration tests for control-link auth, reconnect, node registry, policy publish, and audit ACK behavior
- [x] 6.3 Update PRDv6/operator docs to show the control-plane MVP status and how it connects to sidecars

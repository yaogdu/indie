# enterprise-control-plane-link Specification

## Purpose
TBD - created by archiving change v4-enterprise-foundation. Update Purpose after archive.
## Requirements
### Requirement: Sidecar SHALL establish outbound secure control session
The sidecar SHALL initiate and maintain an outbound `WebSocket + TLS 1.3` session to the control plane when enterprise mode is enabled.

#### Scenario: Successful control-plane connection
- **WHEN** sidecar starts with enterprise mode enabled and reachable control-plane endpoint
- **THEN** sidecar establishes a TLS 1.3 WebSocket session and marks control-plane state as connected

#### Scenario: Connection loss and retry
- **WHEN** an active control session is interrupted
- **THEN** sidecar SHALL retry connection with bounded exponential backoff and keep local enforcement active

### Requirement: Sidecar MUST authenticate using access token and refresh token flow
The sidecar MUST authenticate the control session using a short-lived access token and MUST refresh tokens using an OS-protected refresh token without exposing secrets in logs.

#### Scenario: Access token expiration
- **WHEN** the current access token is near expiration
- **THEN** sidecar refreshes token and re-authenticates control session without restarting data-plane enforcement

#### Scenario: Refresh token unavailable
- **WHEN** refresh token cannot be loaded from secure storage
- **THEN** sidecar SHALL keep local-only mode active and emit an authentication degradation audit event

### Requirement: Sidecar SHALL process control notifications asynchronously
The sidecar SHALL process control-plane notifications (policy update, asset update, mode command) asynchronously and SHALL not block request-path policy decisions.

#### Scenario: Policy update arrives during active traffic
- **WHEN** control plane pushes a policy update while tool calls are being evaluated
- **THEN** sidecar applies update through safe swap semantics and continues serving requests


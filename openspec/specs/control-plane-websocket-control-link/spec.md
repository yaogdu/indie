# control-plane-websocket-control-link Specification

## Purpose
TBD - created by archiving change add-control-plane-mvp. Update Purpose after archive.
## Requirements
### Requirement: Authenticated sidecar control link
The control-plane MUST accept authenticated WebSocket control-link connections from sidecars and reject unauthenticated connection attempts.

#### Scenario: Sidecar connects with valid access token
- **WHEN** a sidecar opens the control-link WebSocket with a valid control-plane token
- **THEN** the control-plane establishes the connection and marks the sidecar as connected

#### Scenario: Sidecar connects without valid credentials
- **WHEN** a sidecar attempts to open the control-link WebSocket without valid credentials
- **THEN** the control-plane rejects the connection and does not create an active session

### Requirement: Heartbeat and reconnect visibility
The control-plane MUST track heartbeat freshness for each connected sidecar and reflect disconnect or reconnect transitions in node status.

#### Scenario: Sidecar heartbeat stays fresh
- **WHEN** a connected sidecar continues sending heartbeats within the configured interval
- **THEN** the control-plane reports the sidecar as healthy and online

#### Scenario: Sidecar disconnects and reconnects
- **WHEN** a sidecar connection drops and later reconnects
- **THEN** the control-plane marks the prior session inactive and restores the sidecar to healthy online state after reconnect

### Requirement: Control message delivery lifecycle
The control-plane MUST be able to send policy or coordination messages over the WebSocket control link and observe delivery outcomes.

#### Scenario: Publish message is sent to connected sidecar
- **WHEN** an operator publishes a policy version for a connected sidecar
- **THEN** the control-plane sends the publish message over the active control link and records the sidecar delivery state


# control-plane-sidecar-registry Specification

## Purpose
TBD - created by archiving change add-control-plane-mvp. Update Purpose after archive.
## Requirements
### Requirement: Sidecar registration and heartbeat state
The control-plane MUST maintain a registry of sidecars with node identity, cluster identity, deployment mode, version, and heartbeat timestamps.

#### Scenario: Sidecar appears in registry after first contact
- **WHEN** a sidecar successfully connects and identifies itself to the control-plane
- **THEN** the control-plane stores or updates a registry record for that sidecar

#### Scenario: Sidecar becomes stale after heartbeat timeout
- **WHEN** a sidecar stops heartbeating beyond the configured stale threshold
- **THEN** the control-plane marks the sidecar as stale in registry and overview responses

### Requirement: Node inventory and detail APIs
The control-plane MUST expose node inventory and node detail APIs for registered sidecars.

#### Scenario: Operator requests node inventory
- **WHEN** an authenticated operator requests the nodes inventory API
- **THEN** the control-plane returns the current list of registered sidecars with health and readiness state

#### Scenario: Operator requests one node detail
- **WHEN** an authenticated operator requests a specific node detail API
- **THEN** the control-plane returns node-local diagnostic metadata for that sidecar if present


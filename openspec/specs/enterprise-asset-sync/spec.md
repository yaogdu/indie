# enterprise-asset-sync Specification

## Purpose
TBD - created by archiving change v4-enterprise-foundation. Update Purpose after archive.
## Requirements
### Requirement: Control-plane asset snapshot MUST be authoritative
The sidecar MUST treat control-plane asset versions as authoritative for enterprise trust boundaries.

#### Scenario: Version conflict on reconnect
- **WHEN** sidecar reconnects and local asset version differs from control-plane version
- **THEN** sidecar performs incremental sync and replaces conflicting local snapshot with control-plane state

### Requirement: Asset cache MUST support bounded TTL with versioned refresh
Sidecar MUST maintain local asset cache with configurable TTL (default 12h) and MUST refresh before applying stale-sensitive egress decisions after reconnect.

#### Scenario: TTL expired while disconnected
- **WHEN** local asset cache TTL has expired and control plane is still unavailable
- **THEN** sidecar continues local enforcement with stale-cache warning and marks egress context as degraded

#### Scenario: TTL expired after reconnect
- **WHEN** control session recovers after TTL expiry
- **THEN** sidecar fetches latest asset delta before clearing degraded state

### Requirement: Asset sync MUST be auditable
Asset version updates MUST produce auditable events containing old version, new version, source, and apply result.

#### Scenario: Successful asset sync apply
- **WHEN** sidecar applies a new asset snapshot
- **THEN** sidecar records an audit event containing version transition and success status


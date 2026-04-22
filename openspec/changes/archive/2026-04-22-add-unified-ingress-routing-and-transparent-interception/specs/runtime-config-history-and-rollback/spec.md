## MODIFIED Requirements

### Requirement: Persistent config version history
The sidecar runtime MUST persist configuration versions for dashboard-driven updates and local reload events, including DB-backed routing-governance and transparent-interception runtime documents.

#### Scenario: Routing governance update creates a versioned record
- **WHEN** an operator applies upstream routing governance or transparent-interception changes from the dashboard or bootstrap flow
- **THEN** the runtime SHALL persist a new config version with timestamp, source, and changed-field metadata before applying it

### Requirement: Operator rollback to a prior config version
The runtime MUST support rolling back to a previously persisted configuration version.

#### Scenario: Revert to the last known-good routing governance state
- **WHEN** an operator selects a previous routing-governance or transparent-interception version for rollback
- **THEN** the runtime SHALL restore that version, record a new rollback event, and surface the result in operations status

### Requirement: Config application preserves hot-reload classification
The config history layer MUST preserve the distinction between hot-apply fields and restart-required fields.

#### Scenario: Routing-governance update reports reload classification
- **WHEN** a routing-governance or transparent-interception update contains both hot-apply fields and restart-required fields
- **THEN** the runtime SHALL report which fields were applied immediately and which fields require graceful restart

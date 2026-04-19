## MODIFIED Requirements

### Requirement: Persistent config version history
The runtime MUST persist configuration versions for dashboard-driven updates and local reload events for both sidecar and control-plane governed config workflows.

#### Scenario: Dashboard update creates a versioned record
- **WHEN** an operator applies configuration changes from the sidecar or control-plane dashboard
- **THEN** the runtime SHALL persist a new config version with timestamp, source, and changed-field metadata before applying it

### Requirement: Operator rollback to a prior config version
The runtime MUST support rolling back to a previously persisted configuration version.

#### Scenario: Revert to the last known-good config
- **WHEN** an operator selects a previous config version for rollback from the sidecar or control-plane workflow
- **THEN** the runtime SHALL restore that version, record a new rollback event, and surface the result in the relevant operations status

### Requirement: Config application preserves hot-reload classification
The config history layer MUST preserve the distinction between hot-apply fields and restart-required fields.

#### Scenario: Mixed changes report reload classification
- **WHEN** a config update contains both hot-apply fields and restart-required fields in the sidecar or control-plane workflow
- **THEN** the runtime SHALL report which fields were applied immediately and which fields require restart

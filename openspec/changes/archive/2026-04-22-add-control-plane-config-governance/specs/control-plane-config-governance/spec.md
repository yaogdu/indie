## ADDED Requirements

### Requirement: Control-plane SHALL expose governed settings APIs
The control-plane MUST expose authenticated APIs to read effective settings and apply allowlisted settings changes for control-plane operation.

#### Scenario: Operator reads current control-plane settings
- **WHEN** an authenticated operator requests the control-plane settings snapshot
- **THEN** the control-plane returns the editable field schema, current effective values, and the hot-apply vs restart-required classification for each field

#### Scenario: Operator applies mixed hot and restart-required settings
- **WHEN** an authenticated operator submits a settings patch containing both hot-apply and restart-required fields
- **THEN** the control-plane persists the new file state, applies only the hot-safe fields to the running process, and returns which fields were applied immediately versus which require restart

### Requirement: Control-plane SHALL persist config version history and rollback
The control-plane MUST persist versioned config snapshots for settings changes and MUST support rollback to a prior version.

#### Scenario: Settings update creates a versioned record
- **WHEN** an operator successfully applies a settings patch
- **THEN** the control-plane records a config version with source, changed fields, and rollback lineage metadata

#### Scenario: Operator rolls back to a previous config version
- **WHEN** an authenticated operator selects an earlier config version for rollback
- **THEN** the control-plane restores that snapshot, records a new rollback version, and returns the resulting applied and restart-required fields

### Requirement: Control-plane dashboard SHALL provide config governance workflow
The control-plane dashboard MUST provide a dedicated Settings workflow for config inspection, update, history review, and rollback.

#### Scenario: Operator uses dashboard Settings view
- **WHEN** an operator opens the Settings panel in the control-plane dashboard
- **THEN** the dashboard shows editable settings fields, runtime/restart hints, recent config versions, and rollback actions backed by control-plane APIs

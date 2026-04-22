# enterprise-subject-identity Specification

## Purpose
TBD - created by archiving change v4-enterprise-foundation. Update Purpose after archive.
## Requirements
### Requirement: Sidecar MUST construct enterprise identity tuple for each evaluated action
The sidecar MUST bind `user_email`, `device_uuid`, `repo_remote`, `agent_hash`, and `agent_name` for every policy-evaluated action.

#### Scenario: Complete identity context
- **WHEN** a tool call is evaluated under enterprise mode
- **THEN** sidecar attaches the identity tuple to policy context and audit event metadata

### Requirement: Subject MUST be derived as user plus device
The policy subject MUST be represented as the deterministic composition of `user_email` and `device_uuid`.

#### Scenario: Subject derivation
- **WHEN** sidecar has user and device identity values
- **THEN** sidecar computes the same subject identifier consistently across restarts

### Requirement: Device identity MUST remain stable across reinstall/upgrade
Device UUID MUST remain stable after sidecar restart, binary upgrade, and reinstall on the same machine unless explicitly reset by operator policy.

#### Scenario: First-run fallback UUID generation
- **WHEN** deterministic hardware-based identity cannot be produced
- **THEN** sidecar generates a random UUID once and stores it in secure local storage

#### Scenario: Subsequent startup identity reuse
- **WHEN** sidecar restarts on same host
- **THEN** sidecar reloads previously persisted secure device UUID and MUST NOT generate a new one


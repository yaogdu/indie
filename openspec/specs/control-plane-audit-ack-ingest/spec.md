# control-plane-audit-ack-ingest Specification

## Purpose
TBD - created by archiving change add-control-plane-mvp. Update Purpose after archive.
## Requirements
### Requirement: Batched audit ingest with hash acknowledgements
The control-plane MUST accept batched audit uploads from sidecars and acknowledge received records by event hash.

#### Scenario: Sidecar uploads a batch successfully
- **WHEN** a sidecar posts a batch of audit records to the ingest API
- **THEN** the control-plane stores the accepted records and returns acknowledged event hashes

### Requirement: Idempotent at-least-once ingest handling
The control-plane MUST treat duplicate audit records as idempotent so sidecar retries do not create duplicate accepted events.

#### Scenario: Sidecar retries an already accepted batch item
- **WHEN** a sidecar re-sends an audit record whose event hash was already accepted
- **THEN** the control-plane does not create a duplicate accepted event and still returns that hash as acknowledged

### Requirement: Ingest status visibility
The control-plane MUST expose recent ingest success or failure state for operator troubleshooting.

#### Scenario: Operator inspects recent ingest state
- **WHEN** an authenticated operator requests control-plane operations status
- **THEN** the response includes recent audit ingest success or failure metadata


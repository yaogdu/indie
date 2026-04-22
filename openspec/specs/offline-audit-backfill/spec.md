# offline-audit-backfill Specification

## Purpose
TBD - created by archiving change v4-enterprise-foundation. Update Purpose after archive.
## Requirements
### Requirement: Sidecar SHALL buffer audit records locally during control-plane unavailability
When control-plane ingestion is unavailable, sidecar SHALL persist audit records into a local outbox until successful delivery confirmation.

#### Scenario: Control-plane outage buffering
- **WHEN** control-plane ingest endpoint is unavailable
- **THEN** sidecar writes outgoing audit records into local outbox and continues request-path processing

### Requirement: Audit delivery semantics MUST be at-least-once with ACK-based deletion
The sidecar MUST retain outbox records until control plane acknowledges receipt and MUST delete records only after ACK.

#### Scenario: ACK received
- **WHEN** control plane returns success acknowledgment for an outbox record batch
- **THEN** sidecar removes acknowledged records from local outbox

#### Scenario: No ACK received
- **WHEN** sidecar does not receive acknowledgment for transmitted records
- **THEN** sidecar retries delivery without deleting pending records

### Requirement: Outbox limits MUST enforce risk-aware eviction under pressure
Outbox storage MUST enforce max-count and max-size thresholds and MUST preferentially evict low-risk `ALLOW` records before higher-risk decisions.

#### Scenario: Outbox overflow with mixed records
- **WHEN** outbox exceeds configured limits and contains both `ALLOW` and non-`ALLOW` records
- **THEN** sidecar evicts oldest `ALLOW` records first and emits capacity warning event

#### Scenario: Outbox overflow with only high-risk records
- **WHEN** outbox exceeds limits and contains only `DENY` or `APPROVE` records
- **THEN** sidecar evicts oldest remaining records by age and emits audit-overflow alert


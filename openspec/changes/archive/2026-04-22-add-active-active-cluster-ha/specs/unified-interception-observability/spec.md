## MODIFIED Requirements

### Requirement: Unified traffic and audit core schema
The system MUST store and expose a shared core schema for all interception channels, including `request_id`, `session_id`, `channel`, `action`, `decision`, `reason`, `repo`, and `timestamp`, and SHALL include `node_id` and `deployment_mode` when the event is produced by a clustered runtime.

#### Scenario: Record events from multiple workers with the same core dimensions
- **WHEN** two equivalent interception events are ingested from different clustered workers
- **THEN** both records SHALL retain the same required core fields and SHALL remain distinguishable by `node_id` and `deployment_mode`

### Requirement: Pagination and filtering for high-volume logs
Traffic and audit log APIs MUST provide pagination and multi-dimensional filtering by channel, session identifier, repository, decision, node identifier, deployment mode, and time range.

#### Scenario: Paginated timeline query across clustered workers
- **WHEN** a client requests traffic logs with page parameters and a `node_id` or deployment filter
- **THEN** the response SHALL return bounded results, pagination metadata, and only matching records from the requested cluster scope

### Requirement: Session and repo cost attribution dimensions
The system MUST expose usage and cost aggregation with at least `session_id` and `repo` dimensions, SHALL retain model/provider markers when present, and SHALL support cluster-wide rollups across workers while preserving node-level drill-down.

#### Scenario: Aggregate usage by session and repository across workers
- **WHEN** usage events for the same `session_id` or `repo` are processed by multiple clustered workers
- **THEN** analytics endpoints SHALL return unified per-session and per-repo summaries and SHALL preserve optional per-node breakdowns when `node_id` is available

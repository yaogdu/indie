## ADDED Requirements

### Requirement: Unified traffic and audit core schema
The system MUST store and expose a shared core schema for all interception channels, including `request_id`, `session_id`, `channel`, `action`, `decision`, `reason`, `repo`, and `timestamp`.

#### Scenario: Record MCP and proxy events with the same core dimensions
- **WHEN** one MCP event and one proxy event are ingested
- **THEN** both records SHALL include the same required core fields and remain queryable through a single filtering model

### Requirement: Channel-aware extension fields
The system MUST support optional channel-specific extension fields (for example `provider`, `target`, `path`, `preview`) without breaking core query compatibility.

#### Scenario: CONNECT event without HTTP path
- **WHEN** a CONNECT-only reverse-proxy event is recorded
- **THEN** the record SHALL keep required core fields and represent missing path data with a deterministic placeholder value

### Requirement: Pagination and filtering for high-volume logs
Traffic and audit log APIs MUST provide pagination and multi-dimensional filtering by channel, session identifier, repository, decision, and time range.

#### Scenario: Paginated timeline query
- **WHEN** a client requests traffic logs with page parameters and a session filter
- **THEN** the response SHALL return bounded results, cursor or page metadata, and only matching records

### Requirement: Correlation between traffic and decision views
The system MUST preserve correlation keys so operators can navigate from traffic entries to policy decisions for the same request.

#### Scenario: Link a denied traffic record to audit detail
- **WHEN** a traffic record has `decision=DENY`
- **THEN** the corresponding audit timeline entry SHALL be retrievable by shared correlation identifiers

### Requirement: Session and repo cost attribution dimensions
The system MUST expose usage and cost aggregation with at least `session_id` and `repo` dimensions and SHALL retain model/provider markers when present.

#### Scenario: Aggregate usage by session and repository
- **WHEN** usage events are processed for multiple sessions and repositories
- **THEN** analytics endpoints SHALL return per-session and per-repo token and cost summaries

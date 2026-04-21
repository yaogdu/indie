## MODIFIED Requirements

### Requirement: Unified traffic and audit core schema
The system MUST store and expose a shared core schema for all interception channels, including `request_id`, `session_id`, `channel`, `action`, `decision`, `reason`, `repo`, and `timestamp`, and SHALL include `ingress_mode` for requests processed through governed onboarding paths.

#### Scenario: Record governed requests with ingress mode
- **WHEN** equivalent requests are ingested through two different governed onboarding modes
- **THEN** both records SHALL retain the same core dimensions and SHALL remain distinguishable by `ingress_mode`

### Requirement: Channel-aware extension fields
The system MUST support optional channel-specific extension fields (for example `provider`, `target`, `path`, `preview`) without breaking core query compatibility, and SHALL support governed-routing extensions including original destination, selected upstream profile, and route-match source.

#### Scenario: Transparent interception exposes original destination and selected profile
- **WHEN** a transparently intercepted request is recorded
- **THEN** the record SHALL preserve the original destination and the selected upstream profile without breaking existing core-field queries

### Requirement: Pagination and filtering for high-volume logs
Traffic and audit log APIs MUST provide pagination and multi-dimensional filtering by channel, session identifier, repository, decision, ingress mode, selected upstream profile, and time range.

#### Scenario: Filter timeline by ingress mode and upstream profile
- **WHEN** a client requests traffic logs filtered by `ingress_mode` or selected upstream profile
- **THEN** the response SHALL return bounded results and only matching records

### Requirement: Correlation between traffic and decision views
The system MUST preserve correlation keys so operators can navigate from traffic entries to policy decisions for the same request.

#### Scenario: Link a denied governed traffic record to audit detail
- **WHEN** a governed traffic record has `decision=DENY`
- **THEN** the corresponding audit timeline entry SHALL be retrievable by shared correlation identifiers

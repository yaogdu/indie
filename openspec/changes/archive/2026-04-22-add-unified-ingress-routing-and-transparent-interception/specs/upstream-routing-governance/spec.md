## ADDED Requirements

### Requirement: DB-backed upstream profiles
The system MUST store upstream routing governance in shared runtime documents and SHALL support named upstream profiles with base URL, provider type, auth mode, enablement state, and operator metadata.

#### Scenario: Load active upstream profiles from shared state
- **WHEN** the runtime starts with routing governance enabled
- **THEN** it SHALL load upstream profiles from the active runtime document instead of requiring protocol-route YAML as the primary source of truth

### Requirement: Deterministic route rule evaluation
The system MUST evaluate route rules in a deterministic order across all supported ingress modes using the available request identity signals, including ingress mode, original target host, protocol, provider, model, repo, session, and explicit client binding.

#### Scenario: Client binding overrides model match
- **WHEN** a request matches both an explicit client binding and a broader model-based route rule
- **THEN** the router SHALL select the upstream profile referenced by the explicit client binding

#### Scenario: Global default handles unmatched traffic
- **WHEN** no explicit binding or specific route rule matches a request
- **THEN** the router SHALL use the configured default upstream profile for that ingress mode or the global default profile

### Requirement: Shared routing governance across ingress modes
The system MUST use the same upstream governance model for `base_url` single-entry traffic, explicit proxy traffic, and transparent interception traffic.

#### Scenario: Equivalent request resolves to the same profile from different ingress modes
- **WHEN** two equivalent requests arrive through different ingress modes with the same routing signals
- **THEN** the router SHALL resolve both requests to the same upstream profile unless an ingress-mode-specific rule overrides them

### Requirement: Validation rejects ambiguous governance state
The system MUST reject governance documents that contain ambiguous or invalid routing outcomes, including duplicate profile identifiers, missing referenced profiles, or overlapping rules that cannot be ordered deterministically.

#### Scenario: Invalid rule reference is rejected on apply
- **WHEN** an operator applies a route rule that references a non-existent upstream profile
- **THEN** the runtime SHALL reject the update and preserve the previous active governance document

### Requirement: Operator-visible route provenance
The system MUST expose the selected upstream profile identifier and route-match source for each governed request.

#### Scenario: Traffic record shows selected profile and match source
- **WHEN** a governed request is processed successfully or denied
- **THEN** the resulting telemetry SHALL include the winning upstream profile identifier and the rule source that selected it

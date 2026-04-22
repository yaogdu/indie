# single-entry-auto-protocol-routing Specification

## Purpose
TBD - created by archiving change add-single-entry-auto-protocol-routing. Update Purpose after archive.
## Requirements
### Requirement: Single Entry Listener
The gateway SHALL provide one configurable local entrypoint that accepts upstream LLM API requests for multiple supported protocols without requiring separate local endpoints per protocol.

#### Scenario: Single entrypoint receives OpenAI-compatible request
- **WHEN** a client sends an OpenAI-compatible request to the configured single entry listener
- **THEN** the gateway accepts the request for classification and routing without requiring a protocol-specific local port

#### Scenario: Single entrypoint receives Claude-style request
- **WHEN** a client sends a Claude-style request to the same configured single entry listener
- **THEN** the gateway accepts the request for classification and routing on that same listener

### Requirement: Deterministic Protocol Classification
The gateway MUST classify each request using a deterministic precedence of signals and produce a normalized protocol result for downstream routing and governance.

#### Scenario: Classification uses explicit protocol hints first
- **WHEN** request metadata contains explicit protocol-identifying hints supported by the classifier
- **THEN** the classifier uses those hints as highest precedence and records the normalized protocol

#### Scenario: Classification falls back to payload-shape signals
- **WHEN** explicit hints are absent and payload schema contains protocol-distinguishing fields
- **THEN** the classifier infers protocol from payload shape and records the normalized protocol

#### Scenario: Classification remains unknown
- **WHEN** no supported signal can confidently classify the request
- **THEN** the classifier returns an unclassified result with reason `AUTO_PROTOCOL_UNCLASSIFIED`

### Requirement: Protocol-Aware Upstream Routing
The gateway SHALL route requests to the configured upstream target that matches the normalized protocol and provider/model mapping.

#### Scenario: OpenAI-compatible route resolution
- **WHEN** a request is classified as OpenAI-compatible
- **THEN** the router forwards it to the configured OpenAI-compatible upstream target

#### Scenario: Claude route resolution
- **WHEN** a request is classified as Claude
- **THEN** the router forwards it to the configured Claude upstream target

#### Scenario: Ambiguous provider mapping is rejected
- **WHEN** routing configuration contains conflicting mappings for the same provider/model alias
- **THEN** gateway startup fails with a configuration validation error

### Requirement: Governance Pipeline Preservation
All auto-routed traffic MUST pass through the same policy, risk, and cost enforcement pipeline used by existing gateway channels.

#### Scenario: Policy deny still blocks auto-routed request
- **WHEN** an auto-routed request matches a deny policy
- **THEN** the gateway blocks the request and returns the policy deny result to the client

#### Scenario: Cost guard still applies to auto-routed request
- **WHEN** an auto-routed request exceeds configured cost control thresholds
- **THEN** the gateway enforces the configured cost action and records the decision

### Requirement: Unified Traffic Telemetry Fields
The gateway MUST emit traffic telemetry with normalized protocol/provider/model/session/repo and request-target metadata so dashboard filtering is consistent across channels.

#### Scenario: Classified request telemetry contains normalized fields
- **WHEN** a classified request is processed
- **THEN** the traffic record includes normalized protocol, provider, and model values

#### Scenario: Unclassified request telemetry records reason
- **WHEN** a request is denied due to unclassified protocol
- **THEN** the traffic record includes decision `DENY` and reason `AUTO_PROTOCOL_UNCLASSIFIED`

### Requirement: Safe Failure for Unclassified Requests
Requests that cannot be classified MUST be denied by default and auditable with machine-readable reason codes.

#### Scenario: Client receives explicit unclassified error
- **WHEN** the gateway cannot classify a request
- **THEN** the response contains a deterministic error message indicating protocol classification failure

#### Scenario: Audit event is generated for unclassified deny
- **WHEN** an unclassified request is denied
- **THEN** an audit event is stored with request identity fields and reason hash for traceability


# reverse-proxy-privacy-obfuscation Specification

## Purpose
TBD - created by archiving change expand-indie-to-v1-v3-gateway. Update Purpose after archive.
## Requirements
### Requirement: TLS Interception With Controlled Trust
The system SHALL support CONNECT-based TLS interception using a locally managed CA, and MUST restrict interception to configured target domains.

#### Scenario: Allowed target domain
- **WHEN** a CONNECT tunnel targets a configured interception domain
- **THEN** the gateway MUST establish downstream TLS and upstream TLS with generated leaf cert

#### Scenario: Non-allowed target domain
- **WHEN** a CONNECT tunnel targets a domain outside interception allowlist
- **THEN** the gateway MUST bypass interception or reject based on policy and record audit outcome

### Requirement: Reversible Symbol Obfuscation
The obfuscation engine MUST replace sensitive identifiers in upstream request payloads and MUST restore them in downstream responses using session-scoped mapping.

#### Scenario: Request masking
- **WHEN** request payload contains configured sensitive identifiers
- **THEN** the upstream payload MUST contain obfuscated symbols and mapping MUST be recorded

#### Scenario: Response unmasking
- **WHEN** response payload contains previously obfuscated symbols for the same session
- **THEN** the gateway MUST restore original symbols before returning to client

### Requirement: Mapping Isolation and Persistence
Symbol mappings MUST be isolated by session and scope, and SHALL persist in local storage for crash recovery within retention window.

#### Scenario: Same symbol in different scopes
- **WHEN** identical raw symbol appears in different scope identifiers
- **THEN** generated obfuscated symbols MUST NOT collide across scopes

#### Scenario: Gateway restart recovery
- **WHEN** gateway restarts during active retention window
- **THEN** existing mapping records MUST be loadable for consistent unmasking behavior

### Requirement: Privacy-Safe Audit Metadata
Audit records MUST include mask/unmask execution metadata without persisting raw sensitive payload by default.

#### Scenario: Obfuscation success audit
- **WHEN** request and response both complete mask/unmask workflow
- **THEN** audit MUST include status, counts, and mapping reference IDs, but MUST NOT include raw identifiers

### Requirement: Unknown Egress Classification
Unknown egress detection MUST use an allowlist-first model and MUST classify traffic as unknown when destination domain, destination port, or tunnel signature violates policy.

#### Scenario: Domain outside allowlist
- **WHEN** outbound destination domain is not in effective allowlist policy
- **THEN** the request MUST be classified as `Unknown Egress`

#### Scenario: Non-standard egress port
- **WHEN** outbound destination uses a TCP port other than 80 or 443 and no explicit exception exists
- **THEN** the request MUST be classified as `Unknown Egress`

#### Scenario: Localhost exception
- **WHEN** outbound destination resolves to localhost and does not match sensitive local-port scan rules
- **THEN** the request MUST NOT be classified as `Unknown Egress`

### Requirement: Safe Domain Canonicalization
Domain canonicalization MUST be constrained by `eTLD+1` plus explicit policy and MUST NOT blindly merge all subdomains into a trusted parent domain.

#### Scenario: Trusted parent without explicit subdomain policy
- **WHEN** an allowlist contains a parent domain but no explicit rule for a subdomain
- **THEN** the subdomain MUST remain untrusted until an explicit policy entry exists

### Requirement: Allowlist Hot Reload and Controlled Trust Updates
The system SHALL support hot reloading of allowlist configuration and SHALL provide both persistent and temporary trust updates with different durability guarantees.

#### Scenario: File-based allowlist hot reload
- **WHEN** `allowlist.yaml` changes on disk
- **THEN** the in-memory allowlist MUST be refreshed without process restart

#### Scenario: Persistent trust approval write
- **WHEN** an operator chooses `Always Allow` for an egress destination
- **THEN** the system MUST persist the change using atomic file replacement and MUST validate file ownership/permissions before commit

#### Scenario: Temporary trust approval
- **WHEN** an operator chooses temporary allow with TTL
- **THEN** the trust entry MUST remain in memory only, MUST expire automatically, and MUST be labeled as temporary in audit metadata


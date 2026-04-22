# signed-policy-distribution Specification

## Purpose
TBD - created by archiving change v4-enterprise-foundation. Update Purpose after archive.
## Requirements
### Requirement: Sidecar MUST verify policy package signature before activation
The sidecar MUST validate policy package signatures using trusted public keys before parsing and activating any policy payload.

#### Scenario: Valid signature package
- **WHEN** sidecar receives a signed policy package with valid signature and trusted key id
- **THEN** sidecar accepts and applies the package

#### Scenario: Invalid signature package
- **WHEN** sidecar receives a package with invalid signature
- **THEN** sidecar rejects the package and keeps the current active policy unchanged

### Requirement: Sidecar MUST enforce anti-replay constraints
The sidecar MUST enforce anti-replay by checking `jti` uniqueness, version monotonicity, and `issued_at/expire_at` time bounds with ±30s skew tolerance.

#### Scenario: Duplicate jti replay
- **WHEN** a package arrives with a previously accepted `jti`
- **THEN** sidecar rejects the package as replay and records a security audit event

#### Scenario: Clock skew beyond tolerance
- **WHEN** package temporal claims exceed ±30s skew tolerance
- **THEN** sidecar rejects activation and emits `CLOCK_SKEW_WARN`

### Requirement: Sidecar SHALL support signed rollback directives
The sidecar SHALL allow policy rollback only when rollback intent is explicitly signed by trusted control-plane keys.

#### Scenario: Signed rollback package
- **WHEN** sidecar receives a lower version package with valid signed rollback directive
- **THEN** sidecar activates rollback package and records rollback metadata in audit logs


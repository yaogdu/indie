# byoca-key-boundary Specification

## Purpose
TBD - created by archiving change v4-enterprise-foundation. Update Purpose after archive.
## Requirements
### Requirement: Sidecar MUST support BYO-CA trust chain integration
The system MUST allow enterprise-provided CA trust chains for MITM-related trust validation and certificate workflows.

#### Scenario: Valid BYO-CA chain configured
- **WHEN** operator configures enterprise CA chain and sidecar starts
- **THEN** sidecar validates chain configuration and enables BYO-CA mode

### Requirement: CA private keys MUST NOT be persisted in recoverable local form
The system MUST prevent writing CA private keys to local disk in plaintext or recoverable encrypted forms.

#### Scenario: Startup with local private-key persistence request
- **WHEN** configuration attempts to enable recoverable private-key persistence on local disk
- **THEN** startup fails with explicit key-boundary violation error

### Requirement: Private-key operations MUST use trusted secure execution boundary
Certificate signing operations MUST run through enterprise KMS/HSM interfaces or scoped in-memory ephemeral keys.

#### Scenario: KMS signing path available
- **WHEN** KMS/HSM signing endpoint is configured and reachable
- **THEN** sidecar delegates signing operations without local key export

#### Scenario: Ephemeral fallback enabled
- **WHEN** policy permits ephemeral in-memory key mode
- **THEN** sidecar generates process-scoped key material that is destroyed on shutdown


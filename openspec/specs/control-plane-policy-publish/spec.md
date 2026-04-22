# control-plane-policy-publish Specification

## Purpose
TBD - created by archiving change add-control-plane-mvp. Update Purpose after archive.
## Requirements
### Requirement: Versioned policy drafts and publish flow
The control-plane MUST manage policy drafts and published versions as versioned artifacts instead of overwriting live policy state in place.

#### Scenario: Operator creates a new draft
- **WHEN** an operator submits a policy draft to the control-plane
- **THEN** the control-plane stores the draft separately from the currently published version

#### Scenario: Operator publishes a validated draft
- **WHEN** an operator publishes a draft that has passed validation and tests
- **THEN** the control-plane creates a new published version and records its metadata

### Requirement: Server-side validation and test gate
The control-plane MUST run policy validation and test execution before a draft can be published.

#### Scenario: Draft fails validation
- **WHEN** an operator attempts to publish a draft with invalid policy structure or failing tests
- **THEN** the control-plane rejects the publish request and returns the validation or test failure details

### Requirement: Signed policy distribution
The control-plane MUST sign published policy versions and deliver publish metadata to connected sidecars over the control link.

#### Scenario: Connected sidecar receives new published version
- **WHEN** a new signed policy version is published while a sidecar is connected
- **THEN** the control-plane sends the version metadata to that sidecar and records whether the sidecar acknowledged the update


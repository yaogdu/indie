## ADDED Requirements

### Requirement: Policy suggestions are generated from runtime evidence
The system MUST be able to surface candidate policy additions or relaxations from traffic log and audit evidence without directly modifying the active policy bundle.

#### Scenario: Promote a risky event into a draft suggestion
- **WHEN** an operator reviews a traffic or audit event that looks under-protected or over-blocked
- **THEN** the dashboard SHALL allow that event to be converted into a draft policy suggestion with preserved evidence metadata

### Requirement: Policy suggestions require operator review before activation
Policy evolution MUST follow an operator-in-the-loop workflow rather than autonomous self-activation.

#### Scenario: Suggested rule awaits review
- **WHEN** a draft suggestion is created from runtime evidence
- **THEN** it SHALL remain in a pending review state until an operator explicitly accepts, edits, or dismisses it

### Requirement: Accepted suggestions go through validate and test before apply
A suggested rule or relaxation MUST pass policy validation and scenario execution before becoming the active policy version.

#### Scenario: Accepted suggestion becomes a new version
- **WHEN** an operator accepts or edits a policy suggestion
- **THEN** the runtime SHALL run validate/test checks, create a versioned draft/apply record, and preserve rollback capability for the change

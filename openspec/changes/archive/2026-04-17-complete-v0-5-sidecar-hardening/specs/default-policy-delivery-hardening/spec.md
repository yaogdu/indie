## ADDED Requirements

### Requirement: Enterprise default policy categories
The shipped default policy bundle MUST include enterprise delivery rules for filesystem destruction, code/data exfiltration, privilege escalation, persistence, and destructive database operations.

#### Scenario: Default policy file covers required categories
- **WHEN** an operator validates the shipped `policy.default.yaml`
- **THEN** the validation result SHALL confirm that rules exist for each required delivery category

### Requirement: Default policy rules are regression-tested by category
Each new default-policy rule class MUST have positive, negative, and bypass regression coverage.

#### Scenario: Category-driven policy suite runs against shipped rules
- **WHEN** `indie policy test --file policy.default.yaml` runs against the bundled scenario library
- **THEN** the report SHALL include pass/fail results for positive, negative, and bypass cases for every required category

### Requirement: Shipped policy bundle remains CI-safe
The expanded default policy pack MUST remain compatible with the repository acceptance baseline.

#### Scenario: Full baseline remains green after policy expansion
- **WHEN** the repository runs `make check-full` with the shipped policy bundle
- **THEN** the policy expansion SHALL not break the existing sidecar verification suite

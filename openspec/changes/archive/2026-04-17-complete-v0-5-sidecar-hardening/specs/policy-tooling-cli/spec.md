## ADDED Requirements

### Requirement: Policy validation CLI
The system MUST provide `indie policy validate` to validate policy file structure, rule schema, and regex compilation before runtime use.

#### Scenario: Validate a shipped policy file
- **WHEN** an operator runs `indie policy validate --file policy.default.yaml`
- **THEN** the command SHALL report whether the file is structurally valid and whether all rule matchers compile successfully

### Requirement: Policy test CLI with scenario library
The system MUST provide `indie policy test` to execute a scenario library against a policy file and report expected versus actual decisions.

#### Scenario: Execute bundled policy scenarios
- **WHEN** an operator runs `indie policy test --file policy.default.yaml`
- **THEN** the command SHALL execute the bundled scenarios and emit a deterministic pass/fail report

#### Scenario: Test a single payload ad hoc
- **WHEN** an operator runs `indie policy test --file policy.default.yaml --payload "rm -rf /tmp"`
- **THEN** the command SHALL evaluate the supplied payload and print the matched rule and resulting decision

### Requirement: Static conflict and redundancy analysis
Policy validation and test output MUST surface static conflict and redundancy findings for obviously overlapping or shadowed rules.

#### Scenario: Conflicting rules are reported
- **WHEN** a policy file contains duplicate or shadowed matchers with incompatible effects
- **THEN** validation output SHALL flag the conflicting rule ids and classify the finding as an error or warning

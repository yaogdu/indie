# control-plane-policy-template-catalog Specification

## Purpose
TBD - created by archiving change add-control-plane-ops-dashboard-templates. Update Purpose after archive.
## Requirements
### Requirement: Control-plane SHALL provide a built-in policy template catalog
The control-plane MUST expose a built-in catalog of policy templates with metadata including name, description, posture, and rule count.

#### Scenario: Operator lists available templates
- **WHEN** an authenticated operator requests the template catalog
- **THEN** the control-plane returns the available templates and their metadata without requiring external dependencies

### Requirement: Template workflows SHALL support preview and draft creation
The control-plane MUST allow operators to preview template YAML and create policy drafts from a chosen template.

#### Scenario: Operator previews one template
- **WHEN** an operator requests one template detail
- **THEN** the control-plane returns the template YAML and metadata for inspection

#### Scenario: Operator creates draft from template
- **WHEN** an operator creates a draft from a selected template
- **THEN** the control-plane stores a new draft derived from that template and returns it through the draft APIs

### Requirement: Shipped templates SHALL remain policy-tooling compatible
The built-in policy templates MUST pass the same validation and scenario-test tooling used by normal control-plane draft workflows.

#### Scenario: Template-derived draft is validated or tested
- **WHEN** an operator validates or tests a draft created from a built-in template
- **THEN** the control-plane returns validation and test results using the existing server-side policy tooling


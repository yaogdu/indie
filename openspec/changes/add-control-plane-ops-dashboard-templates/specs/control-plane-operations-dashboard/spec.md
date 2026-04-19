## ADDED Requirements

### Requirement: Control-plane dashboard SHALL expose multi-panel operator views
The control-plane MUST provide an authenticated dashboard with dedicated operator views for overview, sidecars, policies, and audit activity rather than only a single summary screen.

#### Scenario: Operator switches between control-plane views
- **WHEN** an authenticated operator opens the control-plane dashboard
- **THEN** the dashboard shows dedicated navigation for overview, sidecars, policies, and audit views backed by control-plane APIs

### Requirement: Sidecar inventory SHALL support filtering and drill-down
The control-plane MUST provide sidecar inventory APIs and UI filters for operational fields such as health, node id, version, repo, and recent policy status, and MUST expose per-sidecar detail drill-down.

#### Scenario: Operator filters sidecars by status and node text
- **WHEN** an operator requests the sidecar inventory with filter parameters
- **THEN** the control-plane returns only matching sidecars and preserves the applied filter state in the dashboard

#### Scenario: Operator opens one sidecar detail
- **WHEN** an operator selects one sidecar from the inventory
- **THEN** the control-plane returns node metadata, recent audit context, and recent cost context for that sidecar

### Requirement: Policy workbench SHALL expose server-side policy actions
The control-plane MUST surface draft listing, validation, test execution, publish actions, and version summaries through dashboard-accessible APIs and UI actions.

#### Scenario: Operator validates and tests a draft from the dashboard
- **WHEN** an operator chooses validate or test for a policy draft in the control-plane UI
- **THEN** the control-plane executes the existing server-side validation or test workflow and returns the result without requiring direct CLI usage

#### Scenario: Operator inspects recent published versions
- **WHEN** an operator opens the policy workbench
- **THEN** the control-plane returns recent drafts, published versions, and delivery summaries needed to decide whether to publish or roll back

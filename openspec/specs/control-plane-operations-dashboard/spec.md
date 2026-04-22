# control-plane-operations-dashboard Specification

## Purpose
TBD - created by archiving change add-control-plane-mvp. Update Purpose after archive.
## Requirements
### Requirement: Operations dashboard overview
The control-plane MUST provide an authenticated dashboard or API overview showing node counts, health distribution, and recent control-plane activity.

#### Scenario: Operator opens the control-plane overview
- **WHEN** an authenticated operator opens the control-plane overview page or API
- **THEN** the control-plane returns current node counts, health state counts, and latest relevant activity summaries

### Requirement: Node-local drilldown preservation
The control-plane MUST preserve links or identifiers that let operators pivot from cluster inventory into per-node troubleshooting context.

#### Scenario: Operator drills from overview to node detail
- **WHEN** an operator selects one sidecar from the inventory view
- **THEN** the control-plane shows that node's detail and the identifiers needed to correlate with node-local diagnostics

### Requirement: Publish and ingest activity visibility
The control-plane MUST show recent policy publish outcomes and recent audit ingest outcomes in the operations surface.

#### Scenario: Operator checks recent control-plane activity
- **WHEN** an operator opens the operations dashboard after a publish or ingest event
- **THEN** the control-plane shows the recent publish and ingest status needed to assess whether the system is healthy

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


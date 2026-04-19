## ADDED Requirements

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

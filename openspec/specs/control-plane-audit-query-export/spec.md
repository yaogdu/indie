# control-plane-audit-query-export Specification

## Purpose
TBD - created by archiving change add-control-plane-ops-dashboard-templates. Update Purpose after archive.
## Requirements
### Requirement: Control-plane SHALL provide cross-sidecar audit query filters
The control-plane MUST expose audit query APIs that filter events across all connected or recently connected sidecars by window, node, decision, channel, provider, repo, session, and keyword.

#### Scenario: Operator queries audit events across sidecars
- **WHEN** an authenticated operator requests audit events with one or more filters
- **THEN** the control-plane returns the matching events and includes enough metadata to identify the originating sidecar and repo context

### Requirement: Control-plane SHALL support audit export
The control-plane MUST provide export endpoints for filtered audit data in operator-consumable formats.

#### Scenario: Operator exports filtered audit history
- **WHEN** an operator requests an export for a filtered audit window
- **THEN** the control-plane streams the matching audit events in a documented export format without requiring manual database access

### Requirement: Sidecar detail SHALL include recent audit context
The control-plane MUST expose recent audit activity for one sidecar as part of the sidecar detail workflow.

#### Scenario: Operator inspects recent audit activity for one sidecar
- **WHEN** an operator opens one sidecar detail view
- **THEN** the control-plane returns that sidecar's recent audit events together with recent aggregated counts needed for troubleshooting


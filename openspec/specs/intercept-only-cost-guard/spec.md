# intercept-only-cost-guard Specification

## Purpose
TBD - created by archiving change v4-enterprise-foundation. Update Purpose after archive.
## Requirements
### Requirement: Sidecar MUST enter INTERCEPT_ONLY at hard budget threshold
When tenant/project/user budget reaches configured hard threshold, sidecar MUST switch into `INTERCEPT_ONLY` mode.

#### Scenario: Hard threshold reached
- **WHEN** cumulative cost reaches 100% hard threshold
- **THEN** sidecar enters `INTERCEPT_ONLY` mode and records mode transition event

### Requirement: INTERCEPT_ONLY MUST enforce action and target-class matrix
In `INTERCEPT_ONLY` mode, sidecar MUST block `WRITE`, `EXEC`, and `EGRESS` actions targeting `CLOUD` or `SYSTEM` classes while allowing local `READ` and internal `LOG` actions.

#### Scenario: Block mutable cloud/system action
- **WHEN** request action is `WRITE` targeting `CLOUD`
- **THEN** sidecar denies request with intercept-only reason code

#### Scenario: Allow local read-only action
- **WHEN** request action is `READ` targeting local source code
- **THEN** sidecar allows request and keeps intercept-only mode active

### Requirement: INTERCEPT_ONLY exit MUST support manual clear and optional cooldown auto-recovery
Sidecar MUST support manual exit command from control plane and MAY support configured cooldown auto-recovery for mis-triggered transitions.

#### Scenario: Manual clear command
- **WHEN** control plane sends signed clear command for intercept-only state
- **THEN** sidecar exits `INTERCEPT_ONLY` mode and emits transition event

#### Scenario: Cooldown auto-recovery enabled
- **WHEN** intercept-only cooldown timer elapses under auto-recovery configuration
- **THEN** sidecar exits mode and emits auto-recovery event


# preflight-circuit-breaker Specification

## Purpose
TBD - created by archiving change v4-enterprise-foundation. Update Purpose after archive.
## Requirements
### Requirement: Preflight scanner timeout handling MUST default to fail-open with high-risk audit
For synchronous preflight checks, timeout responses MUST fail-open by default and MUST produce high-risk audit entries.

#### Scenario: Single scanner timeout
- **WHEN** preflight check exceeds timeout budget (2s)
- **THEN** sidecar allows request and records high-risk timeout audit event

### Requirement: Timeout streak MUST trigger temporary fail-closed escalation
The system MUST escalate to fail-closed mode when timeout streak threshold is met (5 consecutive timeouts within 10 minutes), and MUST hold escalation for configured interval (default 300s).

#### Scenario: Timeout streak threshold reached
- **WHEN** sidecar observes 5 consecutive preflight timeouts within 10 minutes
- **THEN** sidecar switches preflight decision mode to fail-closed for 300 seconds

### Requirement: Circuit breaker MUST support controlled recovery
After escalation hold period, the system MUST attempt recovery and SHALL record transition state changes.

#### Scenario: Escalation cooldown completes
- **WHEN** fail-closed escalation window expires
- **THEN** sidecar re-enters default timeout behavior and writes recovery audit event


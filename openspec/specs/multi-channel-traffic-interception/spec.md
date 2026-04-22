# multi-channel-traffic-interception Specification

## Purpose
TBD - created by archiving change expand-indie-to-v1-v3-gateway. Update Purpose after archive.
## Requirements
### Requirement: Unified Channel Ingress
The system SHALL accept and normalize tool-related traffic from three channels: L-IPC (stdio MCP), L-HTTP (local proxy), and C-HTTPS (CONNECT/TLS proxy), and SHALL assign a stable `channel` attribute to each request.

#### Scenario: Normalize MCP stdio request
- **WHEN** a tool call arrives through stdio MCP framing
- **THEN** the system MUST convert it into the normalized request model with `channel=L-IPC`

#### Scenario: Normalize local HTTP request
- **WHEN** a request arrives through local HTTP proxy endpoint
- **THEN** the system MUST convert it into the normalized request model with `channel=L-HTTP`

#### Scenario: Normalize HTTPS tunnel request
- **WHEN** a request arrives through CONNECT/TLS interception pipeline
- **THEN** the system MUST convert it into the normalized request model with `channel=C-HTTPS`

### Requirement: Channel-Aware Policy Evaluation
The policy engine MUST evaluate normalized requests using `subject/resource/action/context` and SHALL support channel conditions in policy matching.

#### Scenario: Channel-specific deny rule
- **WHEN** a deny rule targets `channel=C-HTTPS` and the incoming request matches the rule
- **THEN** the decision MUST be `DENY` and the reason code MUST be emitted to audit

#### Scenario: Shared allow rule across channels
- **WHEN** a request matches a global allow rule with no channel restriction
- **THEN** the system SHALL return `ALLOW` regardless of ingress channel

### Requirement: Consistent Fail Strategy
The interception pipeline MUST support configurable `fail_strategy` and SHALL default to fail-closed behavior for high-risk operations.

#### Scenario: Policy component unavailable in fail-closed mode
- **WHEN** policy evaluation is unavailable and `fail_strategy=fail_closed`
- **THEN** high-risk operations MUST be denied with an explicit fail-safe reason

#### Scenario: Policy component unavailable in fail-open mode
- **WHEN** policy evaluation is unavailable and `fail_strategy=fail_open`
- **THEN** requests MAY pass through and MUST be marked with degraded-mode audit metadata

### Requirement: Coordinated Process Lifecycle
The gateway MUST terminate managed downstream processes on parent exit to avoid orphaned worker processes.

#### Scenario: Parent process exits unexpectedly
- **WHEN** the gateway process terminates unexpectedly
- **THEN** all managed child processes MUST receive termination signals and be reaped

### Requirement: Priority Cascade Risk Evaluation
The system MUST enforce a deterministic risk cascade where `P0` hard-blacklist checks execute before `P1` triad scoring, and MUST short-circuit on `R4`.

#### Scenario: P0 hard blacklist match
- **WHEN** an incoming operation matches any configured hard-blacklist signature
- **THEN** the system MUST return `R4 DENY` immediately without executing triad scoring or approval cache lookup

#### Scenario: Triad score reaches critical threshold
- **WHEN** an operation does not match `P0` but triad dimensions satisfy `2/3`
- **THEN** the system MUST return `R4 DENY` and MUST skip approval cache lookup

### Requirement: Session Behavior Association Window
The system MUST maintain session-scoped behavior logs and SHALL associate `A/B/C` risk dimensions within a 120-second sliding window.

#### Scenario: Egress associates with prior sensitive behavior
- **WHEN** an `Unknown Egress` event occurs and a matching `Exploit Primitive` or `Sensitive Target` event exists within 120 seconds in the same session
- **THEN** triad evaluation MUST include both dimensions for the current risk decision

#### Scenario: Stale behavior not reused
- **WHEN** a prior risk event is older than 120 seconds
- **THEN** the event MUST be marked stale and MUST NOT contribute to current triad escalation

### Requirement: Approval Cache Safety Boundaries
Approval cache MUST apply only to `R3` decisions and MUST use a risk-aware key containing `repo_path`, `tool_name`, `target_class`, and `risk_signature`.

#### Scenario: Risk signature changes invalidate cache
- **WHEN** the same tool is called with parameters that produce a different normalized `risk_signature`
- **THEN** the previous approval cache entry MUST NOT be reused

#### Scenario: R4 bypasses approval cache
- **WHEN** an operation is classified as `R4` by `P0` or triad scoring
- **THEN** approval cache lookup MUST be skipped and the request MUST be denied

### Requirement: Session-Scoped Trust Revocation
The system MUST revoke all active silent approvals for the current `session_id` after any `R4` decision.

#### Scenario: Revoke cached approvals after R4
- **WHEN** a session triggers an `R4` denial
- **THEN** all non-expired approval cache entries for that session MUST be removed before subsequent evaluations


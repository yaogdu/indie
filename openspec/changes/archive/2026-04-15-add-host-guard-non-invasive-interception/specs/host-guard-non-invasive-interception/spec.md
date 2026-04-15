## ADDED Requirements

### Requirement: Host-guard channel normalization
The system MUST normalize host-level security-relevant operations into a `host-guard` channel event model that is compatible with the existing policy engine request contract.

#### Scenario: Normalize a local execution attempt
- **WHEN** an agent-associated local process triggers a command execution event
- **THEN** the system SHALL emit a normalized event with `channel=host-guard`, `action=EXEC`, and correlation identifiers (`request_id`, `session_id`)

#### Scenario: Normalize a sensitive local mutation attempt
- **WHEN** an agent-associated local process attempts to mutate a sensitive resource
- **THEN** the system SHALL emit a normalized event with `channel=host-guard`, `action=WRITE`, and a classified `target_class`

### Requirement: Shared policy cascade for host-guard
Host-guard events MUST be evaluated by the same priority cascade semantics used by other channels (P0 hard deny first, then P1 triad evaluation, then approval/allow paths).

#### Scenario: P0 hit in host-guard
- **WHEN** a host-guard event matches a configured P0 hard-blacklist pattern
- **THEN** the system MUST return an R4 deny decision without executing downstream heuristic evaluation

#### Scenario: P1 triad escalation in host-guard window
- **WHEN** host-guard events produce triad score 2/3 within the configured association window
- **THEN** the system SHALL return R4 deny and record the triad dimensions used for escalation

### Requirement: macOS/Linux-only enforcement boundary
Host-guard interception MUST be enforceable only on macOS and Linux in this change scope, and unsupported platforms MUST return explicit unsupported status.

#### Scenario: Unsupported platform behavior
- **WHEN** the runtime starts on a platform outside Darwin/Linux
- **THEN** host-guard MUST remain disabled and the system SHALL expose an explicit unsupported state instead of silent partial enablement

### Requirement: Coverage state visibility
The system MUST expose host-guard coverage state in runtime status and audit metadata so operators can distinguish full enforcement from observe-only operation.

#### Scenario: Privilege-limited coverage
- **WHEN** host-guard runs without privileged probes
- **THEN** the status payload and related audit events SHALL mark coverage mode as reduced or observe-only

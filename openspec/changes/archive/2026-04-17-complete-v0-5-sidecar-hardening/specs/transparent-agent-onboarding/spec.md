## MODIFIED Requirements

### Requirement: Runtime channel toggles with hot apply
The system MUST allow MCP, forward proxy, reverse proxy, and host-guard channels to be enabled or disabled independently at runtime through dashboard-backed settings, and restart-required channel changes MUST preserve operator continuity through graceful replacement handoff rather than abrupt process termination.

#### Scenario: Disable a single channel without process termination
- **WHEN** an operator disables one channel in settings and applies changes
- **THEN** the runtime SHALL stop accepting interception work for that channel while keeping other enabled channels active

#### Scenario: Re-enable a channel
- **WHEN** an operator re-enables a previously disabled channel
- **THEN** the runtime SHALL resume interception for that channel without requiring full process restart

#### Scenario: Restart-required channel change preserves continuity
- **WHEN** an operator applies a channel change that requires graceful restart
- **THEN** the runtime SHALL keep existing channel traffic and dashboard access available until the replacement worker is ready

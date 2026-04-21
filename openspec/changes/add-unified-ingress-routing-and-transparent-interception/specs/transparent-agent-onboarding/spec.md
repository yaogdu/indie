## MODIFIED Requirements

### Requirement: Runtime channel toggles with hot apply
The system MUST allow MCP, single-entry, explicit proxy, transparent interception, reverse proxy, and host-guard ingress paths to be enabled or disabled independently through dashboard-backed runtime governance, and restart-required ingress changes MUST preserve operator continuity through graceful replacement handoff rather than abrupt process termination.

#### Scenario: Disable one onboarding mode without dropping others
- **WHEN** an operator disables one ingress mode in runtime settings and applies changes
- **THEN** the runtime SHALL stop accepting interception work for that mode while keeping other enabled modes active

#### Scenario: Re-enable a previously disabled onboarding mode
- **WHEN** an operator re-enables a previously disabled ingress mode
- **THEN** the runtime SHALL resume interception for that mode without requiring a full manual environment reconfiguration

#### Scenario: Restart-required onboarding change preserves continuity
- **WHEN** an operator applies an onboarding change that requires graceful restart
- **THEN** the runtime SHALL keep existing traffic and dashboard access available until the replacement worker is ready

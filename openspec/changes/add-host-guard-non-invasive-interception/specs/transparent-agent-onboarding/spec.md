## ADDED Requirements

### Requirement: Low-friction channel onboarding
The system MUST provide onboarding paths that do not require repository code changes to route supported agent traffic into indie interception channels.

#### Scenario: Proxy onboarding without repository edits
- **WHEN** an operator enables transparent proxy onboarding for a workstation
- **THEN** supported agent network traffic SHALL be routed through indie proxy channels without modifying project source files

### Requirement: Runtime channel toggles with hot apply
The system MUST allow MCP, forward proxy, reverse proxy, and host-guard channels to be enabled or disabled independently at runtime through dashboard-backed settings.

#### Scenario: Disable a single channel without process termination
- **WHEN** an operator disables one channel in settings and applies changes
- **THEN** the runtime SHALL stop accepting interception work for that channel while keeping other enabled channels active

#### Scenario: Re-enable a channel
- **WHEN** an operator re-enables a previously disabled channel
- **THEN** the runtime SHALL resume interception for that channel without requiring full process restart

### Requirement: Deterministic onboarding state reporting
The system MUST expose onboarding and channel state with explicit readiness/error signals for each channel.

#### Scenario: Onboarding failure visibility
- **WHEN** transparent onboarding setup for a channel fails
- **THEN** the dashboard and status API SHALL report channel-specific failure reason and last update timestamp

### Requirement: Platform constraint enforcement
Transparent onboarding behavior that depends on host integrations MUST enforce platform constraints and SHALL document unsupported combinations.

#### Scenario: Windows excluded from this capability
- **WHEN** transparent host-integration onboarding is requested on Windows
- **THEN** the system SHALL reject the request with an explicit unsupported message for this change scope

## ADDED Requirements

### Requirement: Transparent interception mode without client endpoint changes
The system MUST support a transparent interception mode on supported platforms so selected LLM egress can be redirected through Indie without requiring per-client `base_url` or proxy configuration.

#### Scenario: Supported platform enables transparent interception
- **WHEN** an operator enables transparent interception on a supported platform
- **THEN** supported outbound LLM traffic SHALL be redirected through Indie without editing individual Codex or Claude client endpoint settings

### Requirement: Original destination preservation
The system MUST preserve the original target host and port for transparently intercepted connections so routing, policy, and audit decisions can use the pre-redirect destination.

#### Scenario: Transparent request retains original destination metadata
- **WHEN** a transparently intercepted request is processed
- **THEN** the runtime SHALL retain the original destination host and port as request metadata even though the local listener accepted the redirected connection

### Requirement: Health-gated activation and fail-open behavior
The system MUST gate transparent interception activation on listener readiness and SHALL support a fail-open policy that bypasses or removes transparent redirection when the interception runtime becomes unhealthy.

#### Scenario: Transparent interception does not trap traffic behind an unhealthy listener
- **WHEN** transparent interception is enabled and the runtime becomes unhealthy
- **THEN** the configured fail-open policy SHALL bypass or remove transparent redirection instead of continuing to send traffic to an unavailable local listener

### Requirement: Supported-platform status and operator controls
The system MUST expose transparent interception readiness, platform support, and last-known activation status through operator-facing status surfaces.

#### Scenario: Unsupported platform reports explicit status
- **WHEN** transparent interception is requested on an unsupported platform
- **THEN** the system SHALL report an explicit unsupported-platform status and SHALL NOT silently claim that transparent interception is active

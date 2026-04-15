## Why

Current interception works well when traffic is explicitly routed through MCP or proxy channels, but host-level operations can still bypass policy when agent runtimes execute commands directly on the machine. We need a non-invasive interception path now so enterprise users can enforce the same security model without forcing per-tool intrusive rewiring.

## What Changes

- Add a host-guard interception layer for macOS/Linux that captures and evaluates risky local operations (process exec, sensitive file mutation intent, outbound egress intent) even when requests do not enter via MCP `tools/call`.
- Add transparent onboarding modes for proxy/reverse-proxy/MCP channels so teams can enable interception with minimal agent-side changes and consistent session attribution.
- Unify audit and traffic observability across MCP, forward proxy, reverse proxy, and host-guard events (with shared dimensions and pagination-ready APIs).
- Define strict platform boundary: Windows is out of scope for this change.

## Capabilities

### New Capabilities
- `host-guard-non-invasive-interception`: Host-level, non-invasive interception and policy evaluation for agent-driven local operations on macOS/Linux.
- `transparent-agent-onboarding`: Low-friction onboarding modes that route agent traffic into indie without per-project invasive configuration.
- `unified-interception-observability`: Unified traffic/audit schema and dashboard surfacing across all interception channels.

### Modified Capabilities
- None.

## Impact

- Affected code:
  - Add host-guard collector/enforcer modules under `internal/` (process/file/egress signal adapters and policy bridge).
  - Extend channel/session attribution in `internal/runner`, `internal/audit`, `internal/dashboard`, `internal/metrics`.
  - Extend startup/runtime scripts for transparent onboarding modes (macOS/Linux only).
- APIs and dashboard:
  - Extend traffic/audit endpoints with consistent fields (`channel`, `session_id`, `repo`, `provider`, `target`, `path`, `decision`, `reason`).
  - Add filtering/pagination support suitable for high-volume traffic logs.
- Operations:
  - New host-guard runtime toggles and health status in dashboard.
  - Explicit compatibility and rollout guidance for macOS/Linux; no Windows support in V1 scope.

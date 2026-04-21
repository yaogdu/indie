## Why

Indie already supports `base_url` single-entry routing and explicit proxy onboarding, but teams still need a zero-client-config path and a more reliable way to govern multiple upstream providers, base URLs, and credentials from the dashboard. Routing based only on protocol/model aliases becomes ambiguous once multiple providers or keys share overlapping model names, and explicit per-client configuration is still too operationally heavy for team-wide rollout.

## What Changes

- Add DB-backed upstream routing governance with named upstream profiles, credential references, and deterministic route rules that can match by ingress mode, original target host, protocol, model, repo, session, and explicit client binding.
- Extend runtime governance so dashboard-managed routing state becomes the source of truth for upstream selection across `base_url`, explicit proxy, and transparent interception modes.
- Add transparent interception support as an additional onboarding mode, with health-aware fail-open / disable behavior so operators can choose between governance continuity and direct passthrough during outages.
- Preserve existing `base_url` single-entry and explicit proxy onboarding, and make all three ingress modes observable through the same traffic, audit, and operations views.
- Add operator workflows, bootstrap artifacts, and validation tooling for team baseline promotion, environment seeding, and transparent-mode rollout.

## Capabilities

### New Capabilities
- `upstream-routing-governance`: DB-backed upstream profiles, route rules, and client bindings used by all ingress modes.
- `transparent-network-interception`: Transparent onboarding mode that captures supported LLM egress without per-client `base_url` or proxy configuration.

### Modified Capabilities
- `transparent-agent-onboarding`: Extend onboarding semantics from channel toggles to a supported set of sidecar ingress modes and rollout/rollback behavior.
- `unified-interception-observability`: Expose ingress mode, original destination, route profile, and transparent interception outcomes in shared traffic/audit views.
- `runtime-config-history-and-rollback`: Persist, version, export, and roll back routing-governance and transparent-interception runtime documents.

## Impact

- Affected code: `internal/runner`, `internal/dashboard`, runtime config persistence, bootstrap SQL, cluster/local startup scripts, and onboarding scripts.
- New dashboard/runtime APIs for upstream profiles, route rules, interception mode status, and baseline export.
- New bootstrap/seed artifacts for DB-backed runtime documents and transparent-mode defaults.
- New OS/network integration scripts and validation for transparent interception rollout on supported platforms.

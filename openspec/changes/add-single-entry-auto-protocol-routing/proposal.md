## Why

Today, agent clients still require per-client proxy or provider-specific endpoint setup, which causes onboarding friction and inconsistent interception coverage. We need a single local gateway entry that auto-detects protocol and routes correctly so Codex and Claude Code can be onboarded with minimal manual steps.

## What Changes

- Add one local gateway entrypoint for upstream LLM traffic with protocol auto-detection for OpenAI-compatible and Claude-style request shapes.
- Route requests to configured upstream targets based on detected protocol and normalized model/provider hints, without requiring separate per-protocol local ports.
- Standardize traffic telemetry fields for this path so dashboard views can consistently show protocol, provider, model, session/repo identity, decision, and target/path preview.
- Keep existing policy/risk/cost checks in the same decision pipeline so auto-routed traffic is governed exactly like current proxy channels.
- Define deterministic fallback behavior when protocol cannot be classified (deny with explicit reason and audit event).

## Capabilities

### New Capabilities
- `single-entry-auto-protocol-routing`: Single gateway entrypoint that classifies request protocol and forwards to the correct upstream while preserving policy, audit, and cost controls.

### Modified Capabilities
- None.

## Impact

- Affected code: gateway listener/router, protocol classifiers, upstream transport, traffic/audit event shaping, dashboard traffic list filters.
- Affected config/API: new unified routing config section and classifier defaults; existing channel configs remain supported for compatibility.
- Dependencies/systems: no new external service dependency; uses existing local policy engine, audit store, and dashboard APIs.

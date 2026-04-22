## Context

Indie currently has two practical ingress paths for LLM traffic: `single_entry` when the client points `base_url` at Indie, and `C-HTTPS` when the client explicitly uses Indie as an HTTP(S) proxy. Runtime governance has already moved key routing state into shared DB documents, but upstream selection is still limited to protocol routes plus provider/model aliases. That works for one OpenAI-like upstream and one Claude-like upstream, but it does not scale to multiple upstream providers, multiple keys, or mixed team rollout patterns where some clients use `base_url`, some use proxies, and some should onboard without touching client config.

The runtime already has the pieces needed to extend this cleanly: shared runtime documents, version history, dashboard-backed settings, shared-state bootstrap SQL, and unified traffic/audit telemetry. The missing pieces are a first-class upstream governance model and a platform-aware transparent onboarding mode that can redirect supported LLM egress into Indie without per-client `base_url` or proxy configuration.

Constraints:
- Windows remains out of scope for transparent interception.
- Existing `base_url` single-entry and explicit proxy onboarding must continue to work.
- Cluster/shared mode uses Postgres as source of truth; single-node/local mode may still use SQLite.
- Transparent interception must remain operator-controlled and reversible; it cannot become an always-on hidden dependency.

## Goals / Non-Goals

**Goals:**
- Support three concurrent ingress modes: `base_url`, explicit proxy, and transparent interception.
- Move upstream selection to DB-backed governance with named upstream profiles, route rules, and client bindings.
- Reuse the same routing governance across all ingress modes.
- Preserve original destination metadata for transparent and proxy flows so routing and audit stay deterministic.
- Version, export, and roll back routing-governance and transparent-mode runtime documents.
- Expose clear operator status, validation, and rollout workflows in dashboard and bootstrap artifacts.

**Non-Goals:**
- Windows transparent interception support.
- Passive packet capture or kernel-resident DPI beyond what is needed for deterministic redirect and MITM/body inspection.
- Replacing existing channel semantics with a mandatory single ingress mode.
- Building a full enterprise secret manager in this change.

## Decisions

### 1. Introduce new DB-backed runtime documents for routing governance and transparent interception
Use new runtime documents rather than overloading `channels.single_entry`:
- `routing.upstream_governance`: upstream profiles, route rules, client bindings, defaults
- `onboarding.transparent_interception`: enablement, supported targets, platform mode, health/fail-open policy, status hints

Rationale:
- Existing `channels.single_entry` is a compatibility snapshot for simple protocol routing.
- Profiles/rules/bindings are structured JSON documents, not a good fit for flat key/value settings.
- The current runtime document + config version model already supports these documents cleanly.

Alternative considered:
- Stuff all new fields into `channels.single_entry.*` dashboard settings. Rejected because the current settings schema is too flat for ordered rules and profile sets.

### 2. Keep legacy single-entry protocol routes as compatibility fallback, not the primary governance layer
When `routing.upstream_governance` is absent or disabled, Indie continues using `channels.single_entry.protocol_routes` and existing alias logic. When governance is enabled, routing resolution prefers upstream profiles and route rules.

Rationale:
- Preserves current deployments and avoids a flag day migration.
- Lets operators bootstrap simple environments quickly, then graduate to managed routing.

Alternative considered:
- Remove protocol routes immediately. Rejected because it would break existing configs and make rollback harder.

### 3. Route selection uses deterministic precedence across ingress modes
Route evaluation order:
1. Explicit client binding (`session`, `repo`, or client identifier)
2. Original target host / destination match
3. Protocol + provider + model rule match
4. Ingress-mode-specific default
5. Global default upstream profile

Rationale:
- Solves the current ambiguity where multiple providers may share model names.
- Gives operators a clean override ladder without making model aliases the only signal.

Alternative considered:
- Model-only routing. Rejected because it breaks for overlapping model namespaces and multi-key/team routing.

### 4. Transparent interception is implemented as platform-assisted redirect, not silent best-effort sniffing
Transparent mode will be enabled via platform helpers:
- macOS: PF-based local redirect workflow
- Linux: nftables/iptables redirect workflow

The runtime preserves original destination host/port metadata and feeds the resulting request through the same governance and policy pipeline as other ingress modes.

Rationale:
- Matches the user goal of no per-client `base_url`/proxy configuration.
- Keeps platform-specific behavior explicit, testable, and reversible.

Alternative considered:
- Depend only on system proxy automation and call it transparent. Rejected because it still depends on proxy settings rather than transport redirection.

### 5. Transparent mode must have health-gated activation and fail-open policy
Transparent rules are only installed when Indie reports ready for the interception port and platform helper state is healthy. Operators may choose a fail-open policy that removes or bypasses transparent redirects when Indie becomes unhealthy.

Rationale:
- Addresses the requirement that Indie outages should not trap client traffic behind a dead listener.
- Keeps transparency compatible with rolling restarts and maintenance workflows.

Alternative considered:
- Leave redirect rules installed permanently. Rejected because a dead listener would black-hole traffic.

### 6. Dashboard management starts with structured document APIs and focused panels
Instead of forcing profiles/rules through the generic settings form, add dedicated APIs and dashboard sections for:
- upstream profiles and route rules
- transparent interception status and controls
- baseline export preview including the new runtime documents

Rationale:
- Ordered rules and profile collections need richer UX than generic key/value fields.
- The dashboard already has dedicated baseline/export panels, so this extends an existing pattern.

## Risks / Trade-offs

- [Transparent redirect is platform-specific] -> Limit support to macOS/Linux, expose readiness/status, keep unsupported platforms explicit.
- [Dead listener can black-hole transparent traffic] -> Gate activation on readiness and support fail-open removal/bypass policy.
- [Routing rules can become ambiguous] -> Validate on apply, reject overlapping default/priority combinations, and expose the winning rule/profile in telemetry.
- [Secret handling may drift into config sprawl] -> Use profile references and keep credential material out of route-rule matching documents where possible.
- [Three ingress modes can confuse operators] -> Expose ingress mode, original target, and route source in dashboard traffic/audit views and document rollout choices clearly.

## Migration Plan

1. Add new runtime document keys, version-path mappings, baseline export support, and Postgres seed artifacts.
2. Add backend APIs and dashboard panels for upstream governance and transparent-mode status.
3. Implement route-engine resolution and wire it into single-entry first.
4. Extend C-HTTPS MITM forwarding to use the same route-engine when governance is enabled.
5. Add platform helper scripts and runtime status checks for transparent interception on macOS/Linux.
6. Update bootstrap scripts and docs so new environments can seed routing governance from DB rather than YAML.
7. Preserve legacy `channels.single_entry.protocol_routes` as fallback until operators explicitly promote DB governance.

Rollback:
- Disable transparent interception in the runtime document or remove platform redirect rules.
- Revert to previous runtime document versions through config history.
- Fall back to legacy `channels.single_entry` routing if governance documents are removed or disabled.

## Open Questions

- Whether transparent-mode health control should be fully in-process or split into a tiny helper/supervisor binary for stronger fail-open guarantees.
- How much credential indirection should be delivered in this change versus a follow-up secret-management hardening change.
- Whether explicit transparent interception enablement should remain script-driven only, or also support dashboard-triggered local helper execution on managed hosts.

# indie Public Release Draft (2026-04-22)

## Recommended Final Release Metadata

Recommended tag:

`v0.9.0`

Recommended GitHub release title:

`v0.9.0: Public Release of indie`

Recommended short description:

`Unified Agent and LLM traffic governance with base_url, explicit proxy, transparent interception, Dashboard-first runtime management, and active-active cluster support.`

Recommended one-line summary for the GitHub release form:

`indie public release with unified ingress governance, access control, DB-backed runtime management, and verified single-node plus clustered deployment paths.`

---

Suggested release title:

`indie: public release snapshot (2026-04-22)`

Suggested tag examples:

- `v0.9.0`
- `v0.9.0-public`
- `public-release-2026-04-22`

---

indie is an Agent and LLM traffic governance gateway that unifies `base_url`, explicit proxying, transparent interception, MCP subprocess flows, and host-side events into one policy, approval, audit, cost, and dashboard plane.

This public release snapshot includes the current verified implementation path for:

- single-node workstation deployment
- active-active clustered deployment with shared `Postgres + Redis`
- Dashboard-first runtime governance
- access control and ingress admission governance
- protocol-aware upstream routing and runtime baseline export

## Highlights

### Unified ingress modes

indie now supports three ingress models in one product:

- `base_url`
- `explicit_proxy`
- `transparent_interception`

These modes converge into the same governance and observability pipeline instead of fragmenting traffic across unrelated tools or local-only scripts.

### Unified governance and observability

indie consolidates these channels behind one plane:

- `L-IPC`
- `L-HTTP`
- `C-HTTPS`
- `HOST-GUARD`

The resulting traffic can be governed and observed through:

- policy engine and fail strategies
- HITL approvals
- audit chain and request lineage
- cost attribution
- semantic drift detection
- Dashboard views for traffic, audit, cost, approvals, access control, settings, and operations

### Dashboard-first runtime management

Runtime governance documents now live in shared state rather than long-lived multi-node YAML editing.

That includes the practical operating path for:

- upstream profiles
- route rules
- default profile selection
- transparent interception onboarding documents
- policy activation and runtime baseline export

### Access control and ingress admission

The public repo now documents and ships the current local-console-first model:

- bootstrap `admin / admin` account on first boot against an empty DB
- immediate password rotation after first login
- local roles and ownership scoping
- credential assets and ingress admission governance
- compatibility access tokens retained as a fallback path rather than the primary login model

### Single-node and clustered operation

indie supports both:

- local workstation mode
- active-active cluster mode backed by shared `Postgres + Redis`

The cluster path includes:

- shared runtime state
- coordination visibility
- LB-facing gateway entry
- multi-node dashboard and operations views
- automated compose-based cluster verification

## Public repo cleanup in this snapshot

This release also includes repository cleanup for open-source publication:

- removed internal historical PRD files
- removed milestone/rollout history docs that were no longer appropriate as public repo entry points
- renamed control-plane docs to a stable public name
- removed generated runtime artifacts from Git tracking
- removed local CA material, sqlite runtime files, dashboard token files, and built binaries from version control
- added release notes and public-facing documentation entry points

## Validation

Verified in this release snapshot:

- `make check-release` passed
- README and architecture-document relative links resolve correctly
- OpenSpec active changes were archived after implementation completion

## Completion Status

The planned scope for this public release snapshot is complete, including:

- feature development
- documentation and release packaging
- automated regression coverage and final release-gate verification

## Recommended first commands

For local evaluation:

```bash
make build
make start
make status
```

For release validation:

```bash
make check-release
```

For cluster evaluation:

```bash
make cluster-docker-up
make cluster-docker-status
```

## Documentation

- Chinese README: `README.md`
- English README: `README.en.md`
- changelog: `CHANGELOG.md`
- architecture: `docs/ARCHITECTURE.md` / `docs/ARCHITECTURE.en.md`
- usage: `USAGE.md`
- operations: `docs/OPERATIONS.md`
- cluster deployment: `docs/CLUSTER_ACTIVE_ACTIVE_DEPLOYMENT.md`
- control plane operations: `docs/CONTROL_PLANE.md`

## Current boundaries

- supported platforms: macOS and Linux
- Windows is currently out of scope
- `transparent_interception` is implemented, but should be treated as a controlled workstation or node-local rollout feature
- in clustered deployments, transparent redirect rules should target each node's local `C-HTTPS` listener rather than the shared load balancer

## Upgrade and operator notes

- prefer Dashboard-first runtime management for shared governance documents
- keep bootstrap and restart-required settings in `indie.yaml`
- treat `Postgres + Redis` as the standard baseline for clustered deployments
- treat compatibility access tokens as a fallback mechanism, not the primary operating model

---

Suggested short release summary:

> indie public release snapshot with unified ingress governance, Dashboard-first runtime management, access control, active-active cluster support, and verified release automation.

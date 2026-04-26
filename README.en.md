# indie

[English](README.en.md) | [中文](README.md)

![Go 1.23](https://img.shields.io/badge/Go-1.23-00ADD8?logo=go&logoColor=white)
![Platforms macOS/Linux](https://img.shields.io/badge/Platforms-macOS%20%7C%20Linux-1f6feb)
![Version 0.1.0](https://img.shields.io/badge/Version-0.1.0-111827)
![Ingress base_url-proxy](https://img.shields.io/badge/Ingress-base__url%20%7C%20proxy-0f766e)
![Runtime DB-backed](https://img.shields.io/badge/Runtime-DB--backed-7c3aed)
![Cluster active-active](https://img.shields.io/badge/Cluster-active--active-b45309)

indie `0.1.0` is a traffic-governance gateway for Agent and LLM clients. It unifies `base_url`, explicit proxying, MCP subprocess flows, and host-side events into one policy, approval, audit, cost, and dashboard plane, and it scales from a single workstation to an active-active cluster backed by `Postgres + Redis`.

## What indie is for

- Governing Codex, Claude Code, MCP tools, and general LLM HTTP traffic through one control plane
- Supporting `base_url` and `explicit_proxy` as the stable ingress surface
- Moving runtime governance out of many YAML files and into Dashboard + shared DB
- Starting with one local node and later growing into an active-active deployment
- Managing users, roles, credential assets, ingress admission, audit, and cost visibility together

## Key capabilities

- Multiple ingress channels: `L-IPC`, `L-HTTP`, `C-HTTPS`, `HOST-GUARD`
- Multiple ingress modes: `base_url`, `explicit_proxy`
- Unified routing: protocol detection, upstream profiles, route rules, default profile
- Unified governance: policy engine, HITL approvals, semantic-drift checks, fail strategies
- Unified observability: Traffic Logs, Audit Timeline, Cost Analytics, Approvals, Operations
- Access control: local users, roles, credential assets, ingress admission governance
- DB-backed runtime: Dashboard-first runtime governance documents
- Team baseline promotion: Runtime Baseline export, migration, rollout
- Single-node and clustered operation: workstation mode or active-active cluster mode

## Architecture

- docs overview: [docs/DOCS.en.md](docs/DOCS.en.md)
- Architecture guide: [docs/ARCHITECTURE.en.md](docs/ARCHITECTURE.en.md)
- Chinese version: [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md)

## Project Policy

- License: [Apache-2.0](LICENSE)
- Security reporting: [SECURITY.md](SECURITY.md)
- Contributing guide: [CONTRIBUTING.md](CONTRIBUTING.md)
- Community conduct: [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md)

## Quick start

### 1. Start a single node

```bash
make build
make start
make status
```

Default Dashboard: `http://127.0.0.1:17800/`

On first boot against an empty DB:
- sign in with `admin / admin`
- rotate the password immediately
- the legacy access token remains available only as a compatibility fallback

Common commands:

```bash
make stop
make restart
make logs
```

If you prefer the helper scripts directly:

```bash
bash ./scripts/indie_start.sh --wait-ready 10 -- ./bin/demo-mcp
bash ./scripts/indie_status.sh
bash ./scripts/indie_stop.sh --all
```

### 2. Seed visible data into the Dashboard

```bash
make seed-dashboard-data
make seed-dashboard-demo
```

Useful for:
- getting visible records into `Traffic Logs / Audit Timeline / Cost Analytics`
- verifying `repo / session / api_key / model` aggregation
- demoing Access Control, Approvals, and Settings quickly

### 3. Start a cluster

Docker mode:

```bash
make cluster-docker-up
make cluster-docker-status
```

Local-process mode:

```bash
make cluster-local-ready
make cluster-local-status
```

Deployment guidance:
- single-node: `Redis` optional, `Postgres` optional
- cluster: `Postgres + Redis` strongly recommended

## Supported ingress modes

| Mode | Best for | Entry point | Notes |
| --- | --- | --- | --- |
| `base_url` | OpenAI-compatible clients, single-entry routing | `L-HTTP` | simplest and most stable, recommended first |
| `explicit_proxy` | Codex, Claude Code, general HTTPS traffic | `C-HTTPS` | preserves existing provider semantics on the client side |

### `base_url`

Point the client `base_url` to indie `L-HTTP`. By default the real upstream comes from `single_entry.protocol_routes`; add `routing.upstream_governance` only when you need multi-upstream routing governance.

For Codex CLI, this is also the default recommended stable path:

```bash
bash ./scripts/codex_via_indie.sh --bootstrap
```

It syncs the current Codex provider `base_url` into indie `single_entry openai_compatible`, then temporarily points only that Codex process at `http://127.0.0.1:17780` instead of exporting global `HTTP_PROXY/HTTPS_PROXY`. If a stale transparent-era `upstream_governance` document is still present, the wrapper disables it by default to avoid `api_key route not found` denials.

### `explicit_proxy`

Point the client proxy to indie `C-HTTPS`, and let indie handle CONNECT, MITM, upstream routing, and audit.

If you explicitly want Codex to use proxy mode, run:

```bash
bash ./scripts/codex_via_indie.sh --via-proxy
```

The next two wrapper commands are generic and still default to `L-HTTP base_url override`:

If you only want to start indie first and launch Codex later:

```bash
bash ./scripts/codex_via_indie.sh --bootstrap-only
```

To continue an existing Codex session:

```bash
bash ./scripts/codex_via_indie.sh resume --last
```

## Dashboard-first governance

The recommended operating model is Dashboard first, not YAML first.

Primary surfaces:
- `Access Control`: users, roles, credential assets, ingress admission governance
- `Upstream Governance`: upstream profiles, route rules, default profile
- `Settings`: runtime docs, `policy.active`, and general runtime settings
- `Runtime Baseline`: export the current shared governance state as a reusable SQL bundle
- `Operations`: cluster support, coordination, node inventory, version status

Ownership boundary:
- `indie.yaml` remains for bootstrap and restart-required settings such as listeners, certificate paths, and child startup
- hot-reloadable, shared governance documents belong in the DB
- runtime prefers DB-backed active documents and policy versions

## Access control and ingress admission

The recommended model today is local console auth first:

- an empty DB bootstraps one `admin / admin` account for onboarding only
- the first login must rotate the password immediately
- `admin` manages all users, all credentials, and all governance documents
- `member` manages only their own credentials and sees only their own attributed data
- the legacy access token is still supported, but only as a compatibility mechanism

Ingress admission typically starts with one of these modes:
- `allow_all`: let any credential in and observe first
- `registered_only`: only allow credentials registered in the Dashboard

Credential assets can also be tied to real upstream ownership, for example:
- one `api_key` only routes to one profile
- different teammates own different upstream destinations
- admins see all data, members only see data for credentials they own

## Upstream governance

The `Upstream Governance` page is the shared routing layer across ingress modes.

Recommended sequence:
1. create upstream profiles
2. add route rules
3. set the default profile
4. validate `route_source`, `upstream_profile_id`, and `ingress_mode` with real traffic

Common starting points:
- `api_key + model -> profile`
- `repo + provider -> profile`
- for simple single-upstream setups, start with `single_entry.protocol_routes`
- introduce `default_profile` only after you have actually moved into multi-upstream governance

## Runtime migration and release artifacts

If you still have legacy runtime settings in YAML, use a one-time migration:

```bash
./bin/indie runtime migrate --config ./indie.yaml --strip-yaml=true
./bin/indie exec --config ./indie.yaml -- cat
```

Postgres shared-state release artifacts are already included:
- schema SQL: `deploy/postgres/00_runtime_shared_state_schema.sql`
- runtime defaults: `deploy/postgres/05_runtime_defaults_seed.sql`
- policy defaults: `deploy/postgres/10_policy_active_default_seed.sql`
- bootstrap script: `scripts/bootstrap_runtime_postgres.sh`

## Automated validation

For day-to-day validation:

```bash
make check
make check-scenarios
make perf-baseline-test
```

Before release:

```bash
make check-release
```

Useful walkthroughs:

```bash
make walkthrough-p0
make walkthrough-host-guard
make walkthrough-dashboard-full
make walkthrough-access-control
make walkthrough-cluster-compose
make walkthrough-cluster-local
```

## Documentation map

The README covers the main product path. Use the documents below as `overview -> usage -> design -> operations`.

- docs overview: [docs/DOCS.en.md](docs/DOCS.en.md)
- day-to-day usage and validation: [USAGE.en.md](USAGE.en.md)
- release notes: [CHANGELOG.md](CHANGELOG.md)
- architecture guide: [docs/ARCHITECTURE.en.md](docs/ARCHITECTURE.en.md)
- cluster deployment: [docs/CLUSTER_ACTIVE_ACTIVE_DEPLOYMENT.md](docs/CLUSTER_ACTIVE_ACTIVE_DEPLOYMENT.md)
- operations manual: [docs/OPERATIONS.md](docs/OPERATIONS.md)
- FAQ: [docs/FAQ.en.md](docs/FAQ.en.md)
- performance baseline: [docs/PERFORMANCE_BASELINE.md](docs/PERFORMANCE_BASELINE.md)

## Open-source release notes

For public repository readiness, this repo now follows these rules:

- documentation uses placeholders instead of real endpoints, keys, or tokens
- the Dashboard should be operated through local console auth first; query-token login is compatibility only
- generated artifacts should not be committed, including `bin/`, `audit.db*`, `.indie_dashboard_token`, and local CA cert/key material

## Current boundaries

- supported platforms: macOS and Linux
- Windows is currently out of scope
- `L-IPC` and `HOST-GUARD` remain node-local channels

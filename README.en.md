# indie

[English](README.en.md) | [中文](README.md)

![Go 1.23](https://img.shields.io/badge/Go-1.23-00ADD8?logo=go&logoColor=white)
![Platforms macOS/Linux](https://img.shields.io/badge/Platforms-macOS%20%7C%20Linux-1f6feb)
![Ingress base_url-proxy-transparent](https://img.shields.io/badge/Ingress-base__url%20%7C%20proxy%20%7C%20transparent-0f766e)
![Runtime DB-backed](https://img.shields.io/badge/Runtime-DB--backed-7c3aed)
![Cluster active-active](https://img.shields.io/badge/Cluster-active--active-b45309)

indie is a traffic-governance gateway for Agent and LLM clients. It unifies `base_url`, explicit proxying, transparent interception, MCP subprocess flows, and host-side events into one policy, approval, audit, cost, and dashboard plane, and it scales from a single workstation to an active-active cluster backed by `Postgres + Redis`.

## What indie is for

- Governing Codex, Claude Code, MCP tools, and general LLM HTTP traffic through one control plane
- Supporting `base_url`, `explicit_proxy`, and `transparent_interception` in the same product
- Moving runtime governance out of many YAML files and into Dashboard + shared DB
- Starting with one local node and later growing into an active-active deployment
- Managing users, roles, credential assets, ingress admission, audit, and cost visibility together

## Key capabilities

- Multiple ingress channels: `L-IPC`, `L-HTTP`, `C-HTTPS`, `HOST-GUARD`
- Multiple ingress modes: `base_url`, `explicit_proxy`, `transparent_interception`
- Unified routing: protocol detection, upstream profiles, route rules, default profile
- Unified governance: policy engine, HITL approvals, semantic-drift checks, fail strategies
- Unified observability: Traffic Logs, Audit Timeline, Cost Analytics, Approvals, Operations
- Access control: local users, roles, credential assets, ingress admission governance
- DB-backed runtime: Dashboard-first runtime governance documents
- Team baseline promotion: Runtime Baseline export, migration, rollout
- Single-node and clustered operation: workstation mode or active-active cluster mode

## Architecture

![indie architecture preview](docs/rendered/indie-architecture-overview.en.preview.svg)

- Architecture guide: [docs/ARCHITECTURE.en.md](docs/ARCHITECTURE.en.md)
- SVG source: [docs/indie-architecture-overview.en.svg](docs/indie-architecture-overview.en.svg)
- Chinese version: [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md)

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
- transparent interception rules are node-local and should not be pushed through a shared LB endpoint

## Three ingress modes

| Mode | Best for | Entry point | Notes |
| --- | --- | --- | --- |
| `base_url` | OpenAI-compatible clients, single-entry routing | `L-HTTP` | simplest and most stable, recommended first |
| `explicit_proxy` | Codex, Claude Code, general HTTPS traffic | `C-HTTPS` | preserves existing provider semantics on the client side |
| `transparent_interception` | least-intrusive local-host interception | node-local redirect rules + `C-HTTPS` | highest operator requirements |

### `base_url`

Point the client `base_url` to indie `L-HTTP`, then let `routing.upstream_governance` choose the real upstream.

### `explicit_proxy`

Point the client proxy to indie `C-HTTPS`, and let indie handle CONNECT, MITM, upstream routing, and audit.

For Codex CLI, a wrapper is already included:

```bash
bash ./scripts/codex_via_indie.sh
```

### `transparent_interception`

transparent interception is implemented, but it is best treated as a controlled workstation or node-local rollout feature.

Recommended flow:
1. configure it in `Settings -> Transparent Interception`
2. validate helper readiness first
3. render rules in dry-run mode
4. enable for real only after validation
5. confirm traffic lands in `Traffic Logs`

Example:

```bash
bash ./scripts/transparent_interception.sh validate \
  --mode auto \
  --listener 127.0.0.1:17781 \
  --targets api.openai.com,api.anthropic.com \
  --json
```

## Dashboard-first governance

The recommended operating model is Dashboard first, not YAML first.

Primary surfaces:
- `Access Control`: users, roles, credential assets, ingress admission governance
- `Settings`: runtime docs, upstream governance, transparent interception, `policy.active`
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

`Settings -> Upstream Governance` is the shared routing layer across all ingress modes.

Recommended sequence:
1. create upstream profiles
2. add route rules
3. set the default profile
4. validate `route_source`, `upstream_profile_id`, and `ingress_mode` with real traffic

Common starting points:
- `api_key + model -> profile`
- `repo + provider -> profile`
- use `default_profile` first when the setup is still simple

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

The README covers the main product path. Use the documents below for deeper reference.

- day-to-day usage and validation: [USAGE.md](USAGE.md)
- release notes: [CHANGELOG.md](CHANGELOG.md)
- architecture guide: [docs/ARCHITECTURE.en.md](docs/ARCHITECTURE.en.md)
- cluster deployment: [docs/CLUSTER_ACTIVE_ACTIVE_DEPLOYMENT.md](docs/CLUSTER_ACTIVE_ACTIVE_DEPLOYMENT.md)
- operations manual: [docs/OPERATIONS.md](docs/OPERATIONS.md)
- FAQ: [docs/FAQ.en.md](docs/FAQ.en.md)
- interception and observability matrix: [docs/INTERCEPTION_OBSERVABILITY_MATRIX.md](docs/INTERCEPTION_OBSERVABILITY_MATRIX.md)
- performance baseline: [docs/PERFORMANCE_BASELINE.md](docs/PERFORMANCE_BASELINE.md)

## Open-source release notes

For public repository readiness, this repo now follows these rules:

- documentation uses placeholders instead of real endpoints, keys, or tokens
- the Dashboard should be operated through local console auth first; query-token login is compatibility only
- generated artifacts should not be committed, including `bin/`, `audit.db*`, `.indie_dashboard_token`, and local CA cert/key material
- transparent interception is a privileged capability and should only be enabled after host validation and certificate trust are confirmed

## Current boundaries

- supported platforms: macOS and Linux
- Windows is currently out of scope
- transparent interception is best treated as a workstation or controlled node capability, not a shared LB feature
- `L-IPC` and `HOST-GUARD` remain node-local channels

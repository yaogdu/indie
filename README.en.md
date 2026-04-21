# indie

[English](README.en.md) | [中文](README.md)

![Go 1.23](https://img.shields.io/badge/Go-1.23-00ADD8?logo=go&logoColor=white) ![Platforms macOS/Linux](https://img.shields.io/badge/Platforms-macOS%20%7C%20Linux-1f6feb) ![Ingress 3 modes](https://img.shields.io/badge/Ingress-3%20modes-0f766e) ![Runtime DB-backed](https://img.shields.io/badge/Runtime-DB--backed-7c3aed) ![Cluster active-active](https://img.shields.io/badge/Cluster-active--active-b45309)

indie is a local-first, cluster-ready traffic governance gateway for agent tooling. It brings Agent CLIs, MCP subprocesses, HTTP single-entry traffic, explicit proxy traffic, transparent interception, and host-side events into one policy, approval, audit, cost, and observability plane.

In one sentence:
- indie keeps agent traffic from being scattered across `base_url`, proxies, host networking rules, and subprocess calls, and brings it into one governance path.

Good fits for indie:
- you want Codex, Claude Code, and MCP tool traffic under one security and audit plane
- you want `base_url`, `explicit_proxy`, and `transparent_interception` to follow the same routing policy
- you want runtime governance to move from many YAML copies into DB + Dashboard
- you want a single-node deployment first, then an active-active topology with `Postgres + Redis`

Quick navigation:
- quick evaluation: see "Quick Start"
- client onboarding: see "Three Ingress Modes"
- team governance: see "Upstream Governance", "Team Baseline Promotion", and "Runtime Migration"
- clustered deployment: see `docs/CLUSTER_ACTIVE_ACTIVE_DEPLOYMENT.md`
- FAQ: see `docs/FAQ.en.md`

Additional docs:
- `USAGE.md`
- `docs/CLUSTER_ACTIVE_ACTIVE_DEPLOYMENT.md`
- `docs/INTERCEPTION_OBSERVABILITY_MATRIX.md`
- `docs/CONTROL_PLANE_MVP.md`
- `docs/FAQ.md`
- `docs/FAQ.en.md`
- `docs/ARCHITECTURE.md`
- `docs/ARCHITECTURE.en.md`

## Architecture

![indie architecture overview (preview)](docs/rendered/indie-architecture-overview.en.preview.svg)

Open the full diagram:
- English HD PNG: `docs/rendered/indie-architecture-overview.en.hd.png`
- English SVG source: `docs/indie-architecture-overview.en.svg`

The layout style follows the provided reference, while the modules and capability labels reflect indie's actual implementation.

## Core Capabilities

- Unified ingress channels: `L-IPC`, `L-HTTP`, `C-HTTPS`, `HOST-GUARD`
- Unified governance: policy evaluation, human approval, cost attribution, semantic drift, audit chain, Dashboard
- Unified upstream routing: `routing.upstream_governance` supports named upstream profiles, route rules, and default profiles
- DB-backed runtime governance: live governance state is written to shared DB instead of being maintained in many YAML copies
- Single-node and clustered deployment: run locally first, then move to `Postgres + Redis`
- Dashboard language switch: `Auto / English / 中文`

## Feature Coverage

The README now covers the primary functionality and usage path for:

- product shapes: single-node sidecar, Docker cluster, local cluster runner
- ingress channels: `L-IPC`, `L-HTTP`, `C-HTTPS`, `HOST-GUARD`
- onboarding modes: `base_url`, `explicit_proxy`, `transparent_interception`
- protocol and routing: protocol detection, named upstream profiles, route rules, default profile
- policy stack: triad, fail strategy, approval gates, releaseable policy seed
- approval flow: HITL approval, timeout handling, webhook notifications
- audit and attribution: audit chain, request lineage, `repo / session / api_key / model` attribution
- cost and semantics: cost analytics, semantic drift, SSE analyzer
- Dashboard surfaces: Traffic Logs, Audit Timeline, Cost Analytics, Approvals, Operations, Settings
- runtime lifecycle: DB-backed runtime, Runtime Baseline, runtime migration, Postgres bootstrap
- automation: `go test`, smoke scripts, walkthroughs, `check-full`, `check-release`
- cluster governance: Postgres shared state, Redis coordination, cluster support / coordination views

## Deployment Matrix

| Dimension | Single node | Cluster active-active |
| --- | --- | --- |
| Startup path | `make start` | `make cluster-docker-up` / `make cluster-local-ready` |
| Runtime governance | local shared state | shared DB + shared coordination |
| Dashboard | single instance | multi-instance behind LB |
| `L-HTTP / C-HTTPS` | local ingress | cluster ingress |
| `L-IPC / HOST-GUARD` | node-local | still node-local |
| Postgres | optional | recommended baseline |
| Redis | optional | recommended baseline |
| Transparent interception | available | available, but rules must be installed per node |
| Typical use | local development, personal usage, PoC | team governance, HA, shared baseline |

## Security And Governance Model

indie is not just "another proxy". It connects ingress, routing, policy, approval, and observability into one flow:

1. Ingress layer
   `L-IPC`, `L-HTTP`, `C-HTTPS`, and `HOST-GUARD` receive traffic and events from different sources.
2. Routing layer
   `routing.upstream_governance` stores upstream profiles, route rules, and defaults in shared DB.
3. Policy layer
   policy decisions, approval gates, fail strategy, and semantic drift checks run through one governance path.
4. Observability layer
   traffic, audit, cost, approval, and cluster coordination are exposed through the Dashboard.
5. Promotion layer
   `Runtime Baseline` exports the current baseline so it can be promoted to other environments or teammates.

Boundaries:
- Windows is currently out of scope.
- Transparent interception is implemented, but it is operator-heavy and better introduced as a controlled rollout feature.
- `indie.yaml` remains the home for bootstrap and restart-required settings; live/shared runtime documents should live in DB.

## Quick Start

### 1. Start A Single-Node Instance

Best for local development, personal usage, and first evaluation:

```bash
make start
make status
```

The startup script will:
- launch `./bin/indie`
- read `indie.yaml`
- keep stdio alive for MCP-style subprocesses
- print the current Dashboard access information and token details

Useful commands:

```bash
make logs
make stop
make restart
```

If you want the script to wait for readiness explicitly:

```bash
bash ./scripts/indie_start.sh --wait-ready 10 -- cat
```

### 2. Start A Docker Cluster

Best for demos, HA validation, and shared DB-backed runtime governance:

```bash
make cluster-docker-up
make cluster-docker-status
```

Notes:
- `make cluster-docker-up` starts the real cluster shape by default: workers, dashboards, Postgres, Redis, and load balancer
- `make cluster-docker-up-mock` is intended for demos or E2E flows and adds mock upstreams
- `make cluster-docker-status` prints the active Dashboard URLs, ingress addresses, shared-state endpoints, and access token

Useful cluster commands:

```bash
make cluster-docker-logs
make cluster-docker-down
```

### 3. Start A Local Cluster Runner

Best when you want multiple local workers while still reusing shared dependencies:

```bash
make cluster-local-ready
make cluster-local-status
```

Notes:
- `make cluster-local-ready` starts shared dependencies first, then launches local workers and local load balancers
- `make cluster-local-ready-stop` stops both the local workers and the shared dependencies
- if you already have your own Postgres / Redis, you can use `make cluster-local-up` directly

### 4. Seed Visible Demo Data

If you want the Dashboard to show records immediately:

```bash
make seed-dashboard-data
make seed-dashboard-demo
```

Useful for:
- demoing `Traffic Logs / Audit Timeline / Cost Analytics`
- verifying aggregation by `repo / session / api_key / model / protocol`
- confirming that the UI shows visible activity

## Automated Validation

The README includes the main validation entry points directly:

- basic dev regression: `make check`
- full local regression: `make check-full`
- scenario-by-scenario regression: `make check-scenarios`
- quick scenario regression: `make check-scenarios-quick`
- release gate: `make check-release`
- single-node walkthrough: `make walkthrough-p0`
- cluster walkthroughs: `make walkthrough-cluster-compose` / `make walkthrough-cluster-local`
- focused walkthroughs: `make walkthrough-host-guard`, `make walkthrough-dashboard-full`, `make walkthrough-control-plane-ha`
- transparent helper validation: `make transparent-helper-test`
- performance baseline: `make perf-baseline` / `make perf-baseline-test`

If you only want one command to answer "is this build releasable right now?", start with:

```bash
make check-release
```

## How To Use indie

For public/open-source usage, the recommended flow is:

1. start indie
2. open the Dashboard
3. configure runtime governance documents in the Dashboard
4. choose one ingress mode for your clients
5. observe results in `Traffic Logs / Audit Timeline / Cost Analytics`

### Dashboard First

The main operational areas live under `Settings`:
- `Runtime Settings`
- `Upstream Governance`
- `Transparent Interception`

These map to shared runtime documents:
- `routing.upstream_governance`
- `onboarding.transparent_interception`
- `Runtime Baseline` for exporting the current `schema + runtime seed + policy seed`

### What To Watch In The Dashboard

The most important surfaces in the primary README workflow are:

- `Traffic Logs`: ingress source, route hits, previews, request lineage
- `Audit Timeline`: policy decisions, approval chain, request_id, audit events
- `Cost Analytics`: aggregation by `repo / api_key / model / ingress_mode` plus node breakdown
- `Approvals`: pending approvals, decisions, timeouts, webhook-triggered actions
- `Operations`: cluster support, cluster coordination, node inventory, config convergence
- `Settings`: runtime docs, upstream governance, transparent interception, Runtime Baseline

If you only want to confirm that the system is actually working, check these first:
1. does `Traffic Logs` show new records
2. does `Audit Timeline` show the matching request_id
3. does `Cost Analytics` aggregate by `repo / api_key / model`

## Quick FAQ

- YAML or DB: bootstrap / restart-required settings stay in YAML; live runtime governance belongs in DB. See `docs/FAQ.en.md`
- Which ingress mode first: start with `base_url`, then `explicit_proxy`, and only then `transparent_interception`
- How to connect Codex / Claude Code: supported through `base_url`, explicit proxy, and transparent interception
- Is transparent interception implemented: yes, but it is more operator-heavy and should be rolled out gradually
- Do single-node and cluster both need Redis: optional for single-node, recommended baseline for cluster

## Three Ingress Modes

### 1. `base_url`

This is the most direct and stable option.

How it works:
- point the client `base_url` at indie `L-HTTP`
- let `routing.upstream_governance` choose the real upstream

Examples:
- single node: use your `channels.l_http.listen`
- cluster: use the `L-HTTP` address printed by `make cluster-docker-status` or `make cluster-local-status`

Best for:
- OpenAI-compatible clients
- single-entry governance
- teams that do not want to manage host proxy or redirect rules first

### 2. `explicit_proxy`

This is the recommended path for Codex, Claude Code, and general HTTPS traffic governance.

How it works:
- point the client proxy at indie `C-HTTPS`
- let indie handle CONNECT, MITM, upstream routing, and audit

For Codex CLI, the repo already includes a wrapper:

```bash
bash ./scripts/codex_via_indie.sh
```

The script will automatically:
- export `HTTP_PROXY` and `HTTPS_PROXY`
- avoid `ALL_PROXY` by default
- manage `NO_PROXY`
- inject `NODE_EXTRA_CA_CERTS` automatically when MITM is enabled

Best for:
- keeping the original provider semantics on the client side
- preserving the existing client `base_url` habit
- governing general HTTPS traffic through one entry point

### 3. `transparent_interception`

This is the least intrusive option on the client side, but it has the highest operator requirements.

Currently implemented:
- DB-backed runtime document
- Dashboard status and version history
- platform helper scripts
- transparent TLS data plane
- fail-open behavior and automated tests

Current boundaries:
- supported on macOS and Linux only
- requires host-level privileges and redirect rules
- best introduced as a controlled rollout feature
- in clustered deployments, rules should target each node's local `C-HTTPS` listener, not the load balancer

### Transparent Interception Example

First configure `Settings -> Transparent Interception` in the Dashboard:
- `enabled`
- `platform_mode`
- `fail_open_policy`
- `listener`
- `target_hosts`

Validate helper readiness first:

```bash
bash ./scripts/transparent_interception.sh validate \
  --mode auto \
  --listener <c-https-listener> \
  --targets <llm-domain-1>,<llm-domain-2> \
  --json
```

Preview rules without installing them:

```bash
bash ./scripts/transparent_interception.sh render \
  --mode auto \
  --listener <c-https-listener> \
  --targets <llm-domain-1>,<llm-domain-2> \
  --dry-run \
  --json
```

Enable for real after validation:

```bash
sudo bash ./scripts/transparent_interception.sh enable \
  --mode auto \
  --listener <c-https-listener> \
  --targets <llm-domain-1>,<llm-domain-2>
```

Disable:

```bash
sudo bash ./scripts/transparent_interception.sh disable --mode auto
```

Check current status:

```bash
bash ./scripts/transparent_interception.sh status \
  --mode auto \
  --listener <c-https-listener> \
  --targets <llm-domain-1>,<llm-domain-2> \
  --json
```

## Upstream Governance

`Settings -> Upstream Governance` is the shared governance layer across all ingress modes.

Recommended setup sequence:

1. create upstream profiles
   - `id`
   - `provider`
   - `base_url`
   - `enabled`
2. add route rules
   - a common starting point is `api_key + model -> profile`
   - for simpler cases, start with `default_profile`
3. validate with real traffic
   - check `Traffic Logs`
   - check `route_source`
   - check `upstream_profile_id`
   - check `ingress_mode`

Routing precedence:
- `routing.upstream_governance` is preferred
- `channels.single_entry.protocol_routes` remains fallback compatibility only

## Team Baseline Promotion

The recommended team workflow is Dashboard-first, not "keep editing many YAML files by hand":

1. tune these in `Settings`
   - `dashboard.runtime_settings`
   - `routing.upstream_governance`
   - `onboarding.transparent_interception`
   - `policy.active`
2. export the current SQL bundle from `Runtime Baseline`
3. apply that bundle in other environments or on teammates' machines

## Runtime Migration

For runtime settings that already moved into DB, do not keep maintaining them in `indie.yaml` long term.

Recommended one-time migration:

```bash
./bin/indie runtime migrate --config ./indie.yaml --strip-yaml=true
./bin/indie exec --config ./indie.yaml -- cat
```

Current DB-backed runtime fields include:
- `mode`
- `fail_strategy`
- `approval.*`
- `cost.*`
- `semantic.*`
- `sse.*`
- `channels.l_ipc.enabled`
- `channels.l_ipc.fail_strategy`
- `channels.l_http.enabled`
- `channels.l_http.fail_strategy`
- `host_guard.enabled`
- `host_guard.mode`
- `host_guard.tier`
- `host_guard.fail_strategy`
- `channels.single_entry.*`
- `routing.upstream_governance`
- `onboarding.transparent_interception`

The migration command also imports the current `policy_file` into shared DB as `policy.active`. Runtime reads the DB-backed active policy first.

## Release Artifacts And Bootstrap

If you want Postgres-backed shared state, the repo includes releasable bootstrap artifacts:
- schema SQL: `deploy/postgres/00_runtime_shared_state_schema.sql`
- default runtime seed SQL: `deploy/postgres/05_runtime_defaults_seed.sql`
- default policy seed SQL: `deploy/postgres/10_policy_active_default_seed.sql`
- bootstrap script: `bash ./scripts/bootstrap_runtime_postgres.sh --dsn <postgres-dsn> [--config <worker-config>]`

## Roadmap

Useful next hardening directions:
- more cluster rollout, restart, and operations hardening
- richer policy templates, validation, testing, and publishing workflows
- stronger team baseline import/export and environment promotion tooling
- finer-grained automated acceptance, performance baselines, and regression gates

## More Documentation

The README already covers the core functionality, startup flows, ingress modes, Dashboard usage, automated validation, and runtime-governance path. The documents below are deeper reference material.

- everyday usage and validation: `USAGE.md`
- active-active deployment: `docs/CLUSTER_ACTIVE_ACTIVE_DEPLOYMENT.md`
- interception and observability matrix: `docs/INTERCEPTION_OBSERVABILITY_MATRIX.md`
- control plane details: `docs/CONTROL_PLANE_MVP.md`
- FAQ: `docs/FAQ.en.md`

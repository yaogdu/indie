# indie Usage Guide

[English](USAGE.en.md) | [中文](USAGE.md)

Version: `0.1.0`

This guide answers three questions:

- which ingress path should I choose
- how do I actually run indie on a workstation
- what each Dashboard page is for

## 1. Recommended Paths

For the current public release, use this order:

1. `Codex CLI / OpenAI-compatible clients`
   prefer `base_url -> L-HTTP`
2. `Claude Code / generic HTTPS clients that should keep provider semantics`
   use `explicit_proxy -> C-HTTPS`
3. `multi-upstream, multi-team, credential-bound routing`
   enable `Upstream Governance` only after the basic ingress path is stable

`transparent_interception` is no longer treated as a public stable path.

## 2. Start a Single Node

Shortest path:

```bash
make build
make start
make status
```

Default Dashboard: `http://127.0.0.1:17800/`

If you prefer scripts:

```bash
bash ./scripts/indie_start.sh --wait-ready 10 -- ./bin/demo-mcp
bash ./scripts/indie_status.sh
```

Stop and logs:

```bash
make stop
make logs
```

Or:

```bash
bash ./scripts/indie_stop.sh --all
bash ./scripts/indie_logs.sh
```

Notes:

- the helper scripts are `bash` scripts; calling them from `fish-shell` is fine via `bash ./scripts/...`
- an empty DB boots with `admin / admin`
- rotate the password immediately after first sign-in

## 3. Connect Codex CLI

This is the recommended workstation path.

### 3.1 Start a new session

```bash
bash ./scripts/codex_via_indie.sh --bootstrap
```

This does the following:

- ensures `indie` is running
- enables `L-HTTP`
- enables `single_entry`
- syncs the current Codex provider upstream into `channels.single_entry.protocol_routes.openai_compatible`
- temporarily points only this Codex process at `http://127.0.0.1:17780`

It does not export global `HTTP_PROXY/HTTPS_PROXY` into the whole Codex process anymore.

### 3.2 Resume an existing session

```bash
bash ./scripts/codex_via_indie.sh resume --last
```

Specific session:

```bash
bash ./scripts/codex_via_indie.sh resume <SESSION_ID>
```

### 3.3 Bootstrap only

```bash
bash ./scripts/codex_via_indie.sh --bootstrap-only
```

### 3.4 If you explicitly want proxy mode

```bash
bash ./scripts/codex_via_indie.sh --via-proxy
```

Use this when:

- you want to preserve the client-side provider semantics
- you explicitly want traffic to enter through `C-HTTPS`
- you are prepared to handle MITM certificate trust

## 4. Connect OpenAI-Compatible Clients

For non-Codex OpenAI-compatible SDKs or clients, prefer `L-HTTP`.

### 4.1 Runtime-side settings

For a simple single-upstream setup, start with:

- `channels.l_http.enabled = true`
- `channels.single_entry.enabled = true`
- `channels.single_entry.protocol_routes.openai_compatible = <real upstream base_url>`

For a single-upstream setup, you usually do not need `routing.upstream_governance` first.

### 4.2 Client-side settings

Point the client `base_url` at:

```text
http://127.0.0.1:17780/v1
```

Example:

```bash
curl -s http://127.0.0.1:17780/healthz

curl -s -X POST http://127.0.0.1:17780/v1/responses \
  -H 'Content-Type: application/json' \
  -H 'Authorization: Bearer sk-demo' \
  -d '{"model":"gpt-5.4","input":"hello"}'
```

Notes:

- for Codex, still prefer the wrapper script
- for generic OpenAI SDKs, `/v1` usually matches the expected client layout better

## 5. Connect Explicit-Proxy Clients

If you need to govern generic HTTPS clients instead of a pure OpenAI-compatible `base_url` path, use `C-HTTPS`.

Typical setup:

```bash
export HTTP_PROXY=http://127.0.0.1:17781
export HTTPS_PROXY=http://127.0.0.1:17781
```

Notes:

- ingress is `C-HTTPS`
- suitable for Codex, Claude Code, and generic HTTPS clients
- if MITM is enabled, certificate trust must be handled
- for Codex on a workstation, prefer `scripts/codex_via_indie.sh`

## 6. When to Use Upstream Governance

`Upstream Governance` is not the basic forwarding switch. It is the multi-upstream routing layer.

Use it when:

- different API keys should hit different upstreams
- different models should hit different providers
- a credential should be bound to one upstream profile
- multiple teammates own different upstream assets

Do not reach for it first when:

- there is only one real upstream
- you only want to forward Codex to `cc.aihezu.dev/openai`
- you do not yet have clear multi-upstream routing rules

A common failure mode is:

- `routing.upstream_governance` is enabled
- no route exists for the current API key
- the request is denied before `single_entry` can handle it
- the error becomes `UPSTREAM_GOVERNANCE_ROUTE_NOT_FOUND`

For single-upstream setups, prefer `single_entry.protocol_routes.openai_compatible` first.

## 7. Dashboard Page Map

### 7.1 Overview

Global runtime health, summary cards, and hotspots.

### 7.2 Traffic Logs

Request-level traffic records and filters.

### 7.3 Audit Timeline

Policy decisions over time.

### 7.4 Cost Analytics

Cost aggregation by API key, repo, and model.

### 7.5 Access Control

Local users, credentials, and ingress admission.

### 7.6 Upstream Governance

Upstream profiles, route rules, default profile, and multi-upstream governance documents.

### 7.7 Settings

General runtime settings, runtime baseline, and hot-reloadable fields.

### 7.8 Operations

Process, listeners, restart state, cluster support, and internal runtime details.

### 7.9 Policy Ops

Policy suggestions, draft editing, validate/test/apply/rollback.

## 8. Seed Visible Data

If the Dashboard looks empty, it usually just means there is no traffic yet.

Seed demo records:

```bash
make seed-dashboard-data
make seed-dashboard-demo
```

## 9. Validation and Acceptance

Day-to-day:

```bash
make check
make check-scenarios
make perf-baseline-test
```

Walkthroughs:

```bash
make walkthrough-p0
make walkthrough-dashboard-full
make walkthrough-access-control
```

Before release:

```bash
make check-release
```

## 10. Cluster and Operations

If you are moving beyond a single workstation:

- cluster deployment: [docs/CLUSTER_ACTIVE_ACTIVE_DEPLOYMENT.md](docs/CLUSTER_ACTIVE_ACTIVE_DEPLOYMENT.md)
- operations manual: [docs/OPERATIONS.md](docs/OPERATIONS.md)
- control plane: [docs/CONTROL_PLANE.md](docs/CONTROL_PLANE.md)

## 11. Common Issues

### The Dashboard is empty

Usually just no traffic yet. Start with:

```bash
make seed-dashboard-data
```

### Codex hits `UPSTREAM_GOVERNANCE_ROUTE_NOT_FOUND`

That means `routing.upstream_governance` is enabled but no route matches the current API key.

For single-upstream setups:

- disable `upstream_governance`
- keep only `single_entry.protocol_routes.openai_compatible`

### Hotspot cards still show old `transparent_interception`

That is historical data, not proof that transparent interception is still the active path.

The public stable ingress paths remain:

- `base_url`
- `explicit_proxy`

## 12. Read Next

- docs overview: [docs/DOCS.en.md](docs/DOCS.en.md)
- README overview: [README.en.md](README.en.md)
- architecture: [docs/ARCHITECTURE.en.md](docs/ARCHITECTURE.en.md)
- FAQ: [docs/FAQ.en.md](docs/FAQ.en.md)

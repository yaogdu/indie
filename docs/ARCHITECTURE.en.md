# Architecture Guide

[English](ARCHITECTURE.en.md) | [中文](ARCHITECTURE.md)

Version: `0.1.0`

This document explains the current public design model. It is not intended to dump every internal implementation detail.

## 1. Design Goals

`indie 0.1.0` currently focuses on four problems:

1. provide one ingress gateway for Agent / LLM clients
2. unify routing, policy, approval, audit, and cost in one runtime
3. move shared governance from local YAML into Dashboard + shared DB
4. preserve a clean path from a workstation setup to an active-active cluster

## 2. Current Public Product Boundary

The public stable surfaces are:

- `base_url`
- `explicit_proxy`

`transparent_interception` is no longer treated as a stable public onboarding path.

In practice this means:

- onboarding and docs should center on `L-HTTP` and `C-HTTPS`
- the workstation path should stay simple
- multi-upstream governance still exists, but should not get in the way of single-upstream defaults

## 3. System Layers

### 3.1 Ingress Layer

The runtime exposes four main data-plane channels:

- `L-HTTP`
- `C-HTTPS`
- `L-IPC`
- `HOST-GUARD`

The public stable paths mainly map to:

- `L-HTTP` for `base_url`
- `C-HTTPS` for `explicit_proxy`

### 3.2 Routing Layer

Routing is split into two capabilities.

#### `single_entry`

This is the simple, stable, deterministic default routing layer.

Use it for:

- a single upstream
- a simple protocol route
- getting clients stably onboarded first

Typical shape:

- `channels.single_entry.enabled = true`
- `channels.single_entry.protocol_routes.openai_compatible = <real upstream>`

#### `routing.upstream_governance`

This is the multi-upstream governance layer, not the basic forwarding layer.

Use it for:

- multiple upstream profiles
- different `api_key` values mapped to different upstreams
- different models mapped to different providers
- credential-bound upstream ownership

So the intended order is:

- start with `single_entry`
- add `upstream_governance` when multi-upstream routing is actually needed

## 4. Governance Layer

The governance surfaces mainly include:

- `Access Control`
- `Ingress Admission`
- `Policy Engine`
- `Approvals`
- `Policy Ops`

Together they answer:

- who can access the Dashboard
- which credentials may enter the data plane
- which requests are allowed, denied, or held for approval
- how policy evolves from real runtime evidence

## 5. Observability Layer

The observability surfaces mainly include:

- `Traffic Logs`
- `Audit Timeline`
- `Cost Analytics`
- `Operations`

Together they answer:

- whether traffic actually traversed indie
- how a given policy decision happened
- which repo / key / model the cost belongs to
- whether the current process and listeners are healthy

## 6. Runtime Configuration Model

### 6.1 What stays in `indie.yaml`

YAML remains the place for bootstrap and restart-required settings, such as:

- listener addresses
- certificate paths
- shared-state backend selection
- child startup shape
- policy bootstrap file

### 6.2 What belongs in DB-backed runtime docs

Hot-reloadable and team-shared governance state belongs in DB-backed runtime docs, such as:

- `single_entry`
- `upstream_governance`
- `policy.active`
- access governance
- runtime baseline

The intended split is:

- YAML gets the process running
- DB-backed runtime docs carry the shared governance state

## 7. Dashboard Model

The Dashboard is not meant to be read as one giant settings form. It is split by responsibility.

The main surfaces are:

- `Overview`
- `Traffic Logs`
- `Audit Timeline`
- `Cost Analytics`
- `Access Control`
- `Upstream Governance`
- `Settings`
- `Operations`
- `Policy Ops`

In particular:

- `Upstream Governance` owns multi-upstream routing governance
- `Settings` owns general runtime settings and runtime baseline

## 8. Typical Scenarios

### Scenario A: Codex on a workstation through one OpenAI-compatible upstream

Use:

- `scripts/codex_via_indie.sh`
- `L-HTTP`
- `single_entry.protocol_routes.openai_compatible`

Do not reach for `routing.upstream_governance` first.

### Scenario B: OpenAI-compatible clients through one gateway

Use:

- client `base_url -> L-HTTP`
- `single_entry`

### Scenario C: Keep the client-side provider semantics

Use:

- `explicit_proxy`
- `C-HTTPS`

### Scenario D: Multi-team, multi-upstream, shared governance

Use:

- `Access Control`
- `Upstream Governance`
- a shared-state backend
- the cluster deployment path

## 9. Single Node vs Cluster

### 9.1 Single Node

The focus is:

- fast onboarding
- local observability
- Dashboard-first governance

### 9.2 Cluster

The focus is:

- shared-state backend
- shared runtime documents
- coordination and visibility convergence
- active-active workers and load balancers

If you are already in this stage, continue with:

- [docs/CLUSTER_ACTIVE_ACTIVE_DEPLOYMENT.md](CLUSTER_ACTIVE_ACTIVE_DEPLOYMENT.md)
- [docs/OPERATIONS.md](OPERATIONS.md)

## 10. One Important Boundary

In the current implementation, once `upstream_governance` is enabled, requests carrying an API key are handled in strict-match mode.

That means:

- it is not just a harmless default-profile overlay
- if an API key is present but no route matches, the request may be denied before `single_entry` can take over

So for single-upstream setups, the safer default remains:

- `single_entry.protocol_routes`

not:

- enabling `upstream_governance` from the start

## 11. Read Next

- product overview: [README.en.md](../README.en.md)
- usage guide: [USAGE.en.md](../USAGE.en.md)
- docs map: [DOCS.en.md](DOCS.en.md)
- FAQ: [FAQ.en.md](FAQ.en.md)

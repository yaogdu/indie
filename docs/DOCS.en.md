# Documentation Map

[English](DOCS.en.md) | [中文](DOCS.md)

Version: `0.1.0`

This page is not the product manual itself. It is the reading guide for the documentation set.

## 1. Where to Start

### If this is your first time with indie

Read in this order:

1. [README.en.md](../README.en.md)
2. [USAGE.en.md](../USAGE.en.md)
3. [docs/FAQ.en.md](FAQ.en.md)

### If you want the design model

Read in this order:

1. [README.en.md](../README.en.md)
2. [docs/ARCHITECTURE.en.md](ARCHITECTURE.en.md)
3. [docs/CLUSTER_ACTIVE_ACTIVE_DEPLOYMENT.md](CLUSTER_ACTIVE_ACTIVE_DEPLOYMENT.md)

### If you are already operating indie

Read in this order:

1. [USAGE.en.md](../USAGE.en.md)
2. [docs/OPERATIONS.md](OPERATIONS.md)
3. [docs/FAQ.en.md](FAQ.en.md)

## 2. Documentation Layers

### Product Overview

- [README.en.md](../README.en.md)

Answers:

- what indie is
- which scenarios it fits
- what the two stable ingress surfaces are
- how to get started quickly

### Usage

- [USAGE.en.md](../USAGE.en.md)

Answers:

- how to start indie locally
- how to onboard Codex
- how to onboard OpenAI-compatible clients
- how to use explicit proxy mode
- what each Dashboard page is for

### Design and Boundaries

- [docs/ARCHITECTURE.en.md](ARCHITECTURE.en.md)

Answers:

- why the public stable surfaces are `base_url` and `explicit_proxy`
- the role split between `single_entry` and `upstream_governance`
- what belongs in YAML versus DB-backed runtime docs
- the design boundary between single-node and cluster

### Cluster and Deployment

- [docs/CLUSTER_ACTIVE_ACTIVE_DEPLOYMENT.md](CLUSTER_ACTIVE_ACTIVE_DEPLOYMENT.md)
- [docs/CONTROL_PLANE.md](CONTROL_PLANE.md)

### Operations and Validation

- [docs/OPERATIONS.md](OPERATIONS.md)
- [docs/PERFORMANCE_BASELINE.md](PERFORMANCE_BASELINE.md)

### FAQ

- [docs/FAQ.en.md](FAQ.en.md)

## 3. Current Public Design Focus

### Design Goals

`indie 0.1.0` is currently focused on:

- governing Agent / LLM traffic through one runtime
- giving workstation users a path that is simple enough to adopt
- moving shared runtime governance from scattered YAML into Dashboard + DB
- leaving a clean path toward clustered deployment later

### Stable Public Surfaces

The public stable ingress surfaces are:

- `base_url`
- `explicit_proxy`

`transparent_interception` is no longer treated as a stable public onboarding path.

### Routing Model

Routing has two layers:

- `single_entry.protocol_routes`
  for simple, deterministic forwarding
- `routing.upstream_governance`
  for multi-upstream, multi-credential, multi-model routing governance

For a single-upstream setup, the first one is usually enough.

## 4. Typical Scenarios

### Scenario A: Codex on a workstation via a custom OpenAI-compatible upstream

Use:

- `scripts/codex_via_indie.sh`
- `L-HTTP`
- `single_entry.protocol_routes.openai_compatible`

You usually do not need `upstream_governance` first.

### Scenario B: OpenAI-compatible clients through one gateway

Use:

- client `base_url -> http://127.0.0.1:17780/v1`
- `L-HTTP`
- `single_entry`

### Scenario C: Keep the client-side provider semantics

Use:

- `explicit_proxy`
- `C-HTTPS`

### Scenario D: Team governance / multi-upstream / clustered deployment

Use:

- `Upstream Governance`
- `Access Control`
- shared-state backend
- cluster deployment docs

## 5. Common Reading Mistakes

### “If Upstream Governance exists, it should be on by default”

No.

For single-upstream setups it is usually not the first thing to enable.

### “Dashboard hotspot cards equal the current live config”

No.

Many hotspot cards are aggregations over the currently filtered historical traffic window.

### “Settings is the one page that contains all governance”

No.

The recommended Dashboard surfaces should be read separately:

- `Access Control`
- `Upstream Governance`
- `Settings`
- `Operations`
- `Policy Ops`

## 6. Recommended Reading Sequences

### First workstation setup

1. [README.en.md](../README.en.md)
2. [USAGE.en.md](../USAGE.en.md)
3. [FAQ.en.md](FAQ.en.md)

### Design review

1. [README.en.md](../README.en.md)
2. [ARCHITECTURE.en.md](ARCHITECTURE.en.md)
3. [CLUSTER_ACTIVE_ACTIVE_DEPLOYMENT.md](CLUSTER_ACTIVE_ACTIVE_DEPLOYMENT.md)

### Operations rollout

1. [USAGE.en.md](../USAGE.en.md)
2. [OPERATIONS.md](OPERATIONS.md)
3. [PERFORMANCE_BASELINE.md](PERFORMANCE_BASELINE.md)

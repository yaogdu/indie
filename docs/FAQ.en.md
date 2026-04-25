# FAQ

[English](FAQ.en.md) | [中文](FAQ.md)

## 1. Do I have to move all configuration into DB?

No.

`indie.yaml` still owns bootstrap and restart-required settings such as:
- listen addresses
- certificate paths
- dashboard token bootstrap
- policy file bootstrap / import source
- shared-state backend selection

DB-backed runtime governance is for settings that should be edited live, shared across teammates, or synchronized across cluster nodes.

## 2. Which ingress mode should I start with?

Recommended order:

1. `base_url`
   Best when you want the simplest and most deterministic onboarding path.
2. `explicit_proxy`
   Best for Codex, Claude Code, and general HTTPS governance without changing provider semantics.

## 3. Does Codex need `base_url` or a proxy to work with indie?

It depends on the ingress mode:

- `base_url`: yes, point the client `base_url` at indie `L-HTTP`
- `explicit_proxy`: yes, point the proxy at indie `C-HTTPS`

For Codex, prefer the provided wrapper. It uses a temporary `L-HTTP base_url` override by default and does not export a global proxy environment into the whole Codex process; it also disables stale transparent-era `upstream_governance` by default:

```bash
bash ./scripts/codex_via_indie.sh --bootstrap
```

To continue an existing session:

```bash
bash ./scripts/codex_via_indie.sh resume --last
```

## 4. Why is the Dashboard empty after startup?

Usually because you have not generated traffic or demo data yet.

Use:

```bash
make seed-dashboard-data
make seed-dashboard-demo
```

## 5. Why does Codex or another Node-based client fail after MITM is enabled?

The most common cause is certificate trust.

Use the provided wrapper:

```bash
bash ./scripts/codex_via_indie.sh --bootstrap
```

The default path does not depend on `MITM`.

If you explicitly want proxy mode, use:

```bash
bash ./scripts/codex_via_indie.sh --via-proxy
```

In that mode, when MITM is enabled and a CA certificate path is configured, the script injects `NODE_EXTRA_CA_CERTS` automatically.

## 6. Why are cluster nodes not sharing the same runtime state?

In practice it is usually one of these:
- the nodes are not pointing to the same shared-state backend
- Postgres is missing or misconfigured
- Redis is missing or misconfigured
- changes were made locally on one node but not actually written into the shared DB

For active-active deployments, the intended baseline is:
- `Postgres` for shared runtime, version history, and baseline data
- `Redis` for coordination and visibility convergence

## 7. Can single-node setups run without Redis? What about clusters?

Yes.

Recommended guidance:
- single node: Redis is optional
- cluster: Redis should be treated as a standard dependency

The code does not need to hard-fail every non-Redis case, but public deployment guidance should treat clustered mode as `Postgres + Redis`.

## 8. Where should I go for more detailed docs?

- docs overview: `docs/DOCS.en.md`
- everyday usage: `USAGE.en.md`
- architecture: `docs/ARCHITECTURE.en.md`
- clustered deployment: `docs/CLUSTER_ACTIVE_ACTIVE_DEPLOYMENT.md`
- observability matrix: `docs/INTERCEPTION_OBSERVABILITY_MATRIX.md`
- control plane details: `docs/CONTROL_PLANE.md`

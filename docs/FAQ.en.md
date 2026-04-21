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
3. `transparent_interception`
   Best when you explicitly want client-transparent onboarding and are comfortable operating host redirect rules.

## 3. Does Codex need `base_url` or a proxy to work with indie?

It depends on the ingress mode:

- `base_url`: yes, point the client `base_url` at indie `L-HTTP`
- `explicit_proxy`: yes, point the proxy at indie `C-HTTPS`, or use:

```bash
bash ./scripts/codex_via_indie.sh
```

- `transparent_interception`: no client endpoint change is required, but host-level redirect rules still must be installed

## 4. Is transparent interception considered implemented now?

Yes, but that does not mean it should be enabled everywhere by default.

Currently implemented:
- runtime document
- Dashboard state and version history
- platform helper scripts
- transparent TLS data plane
- fail-open behavior
- automated test coverage

Current boundaries:
- macOS and Linux only
- platform privileges are required
- best introduced as a controlled rollout feature
- in clusters, redirect rules should target each node's local `C-HTTPS` listener, not the load balancer

So:
- public docs should no longer say “transparent data plane not implemented”
- the accurate message is “implemented, but operator-heavy and best rolled out gradually”

## 5. Why is the Dashboard empty after startup?

Usually because you have not generated traffic or demo data yet.

Use:

```bash
make seed-dashboard-data
make seed-dashboard-demo
```

## 6. Why does Codex or another Node-based client fail after MITM is enabled?

The most common cause is certificate trust.

Use the provided wrapper:

```bash
bash ./scripts/codex_via_indie.sh
```

When MITM is enabled and a CA certificate path is configured, the script injects `NODE_EXTRA_CA_CERTS` automatically.

## 7. Why does transparent helper validation fail?

Check these first:
- the `listener` points to the local node's `C-HTTPS`
- the listener is healthy
- the target hosts resolve on the current machine
- the current platform is macOS or Linux
- the current user has enough privileges to install redirect rules

Useful commands:

```bash
bash ./scripts/transparent_interception.sh validate --mode auto --listener <c-https-listener> --targets <llm-domain> --json
bash ./scripts/transparent_interception.sh render --mode auto --listener <c-https-listener> --targets <llm-domain> --dry-run --json
```

## 8. Why are cluster nodes not sharing the same runtime state?

In practice it is usually one of these:
- the nodes are not pointing to the same shared-state backend
- Postgres is missing or misconfigured
- Redis is missing or misconfigured
- changes were made locally on one node but not actually written into the shared DB

For active-active deployments, the intended baseline is:
- `Postgres` for shared runtime, version history, and baseline data
- `Redis` for coordination and visibility convergence

## 9. Can single-node setups run without Redis? What about clusters?

Yes.

Recommended guidance:
- single node: Redis is optional
- cluster: Redis should be treated as a standard dependency

The code does not need to hard-fail every non-Redis case, but public deployment guidance should treat clustered mode as `Postgres + Redis`.

## 10. Where should I go for more detailed docs?

- everyday usage: `USAGE.md`
- clustered deployment: `docs/CLUSTER_ACTIVE_ACTIVE_DEPLOYMENT.md`
- observability matrix: `docs/INTERCEPTION_OBSERVABILITY_MATRIX.md`
- control plane details: `docs/CONTROL_PLANE_MVP.md`

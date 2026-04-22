# Changelog

This file tracks public-release level changes that are useful for GitHub releases, upgrade notes, and external readers.

## 2026-04-22 Public Release Snapshot

GitHub Release draft: `docs/releases/2026-04-22-public-release.md`

### Highlights

- Added three production-facing ingress modes in one product: `base_url`, `explicit_proxy`, and `transparent_interception`.
- Unified `L-IPC`, `L-HTTP`, `C-HTTPS`, and `HOST-GUARD` behind one governance, audit, cost, and Dashboard plane.
- Added protocol-aware upstream routing with DB-backed upstream profiles, route rules, and default profile selection.
- Added Dashboard-first runtime governance, including runtime documents stored in shared DB instead of long-lived multi-node YAML editing.
- Added access control and ingress governance, including local console users, roles, credential assets, and admission policies.
- Added single-node and active-active cluster operating modes backed by shared `Postgres + Redis` state.
- Added automation coverage for walkthroughs, scenario matrices, performance baseline checks, access control, dashboard flows, and cluster failover.

### Operational Notes

- The recommended Dashboard login path is local console auth first.
- On first boot against an empty DB, a bootstrap `admin / admin` account is created for onboarding only. Rotate the password immediately after first login.
- Legacy access tokens remain supported as a compatibility path, but they are no longer the primary operating model.
- Generated runtime artifacts are intentionally not part of the public repo, including local binaries, sqlite audit files, dashboard token files, and local CA material.
- Docker cluster startup no longer depends on repository-tracked local cert files; workers can generate runtime CA material in writable node storage.

### Validation Summary

Verified on 2026-04-22:

- README and architecture-page relative links resolve correctly.
- release gate passed via `make check-release`.
- OpenSpec active changes were archived after implementation completion.

### Completion Status

The planned scope for this release snapshot is complete, including:

- feature development
- public documentation cleanup and release packaging
- automated regression coverage and final release-gate verification

### Current Boundaries

- Supported platforms: macOS and Linux.
- Windows is currently out of scope.
- `transparent_interception` is implemented, but should be treated as a controlled workstation or node-local rollout feature.
- In clustered deployments, transparent redirect rules should target each node's local `C-HTTPS` listener rather than the shared load balancer.

### Recommended First Commands

For readers landing on the public repo for the first time:

```bash
make build
make start
make status
make check-release
```

For cluster evaluation:

```bash
make cluster-docker-up
make cluster-docker-status
```

## Why

`PRDv6` 里剩余的最近里程碑是 `v0.5.0 Sidecar 硬化与默认交付标准`。当前仓库虽然已经具备 sidecar、审计、Dashboard、cluster shared-state 等能力，但默认策略包过薄、缺少独立 policy CLI、配置历史/回滚能力不足、单机 restart 仍有 steady-state 双 worker 残留，这些问题会直接影响默认交付质量与可运维性。

## What Changes

- Expand the default enterprise policy pack from the current 4 baseline rules into a category-complete sidecar delivery baseline covering filesystem destruction, data/code exfiltration, privilege escalation, persistence, and destructive database operations.
- Add `indie policy validate` and `indie policy test` CLI commands with YAML/schema validation, regex compilation checks, conflict/redundancy analysis, scenario-library execution, and coverage-oriented reporting.
- Add an operator-assisted policy evolution workflow that can surface candidate rules or relaxations from audit/traffic evidence, require review in the dashboard, and route accepted changes through validate/test/apply/rollback rather than autonomous self-modification.
- Add a persistent runtime config history/rollback layer so dashboard-driven configuration updates no longer rely on direct file overwrite as the only source of truth.
- Close single-node graceful restart so replacement workers take over without leaving duplicate active workers/listeners in steady state, while preserving pid, token, and listener handoff semantics.
- Add a documented and automatable performance baseline including benchmark commands, baseline targets, and archived measurement output.

## Capabilities

### New Capabilities
- `default-policy-delivery-hardening`: Defines the enterprise default sidecar policy categories, expected rule coverage, and validation/test reporting for the shipped policy pack.
- `policy-tooling-cli`: Defines `indie policy validate` and `indie policy test` command behavior, scenario execution, and analyzer output.
- `policy-evolution-assist`: Defines how audit/traffic evidence becomes operator-reviewed policy suggestions, draft edits, and rollback-safe policy updates.
- `runtime-config-history-and-rollback`: Defines persistent config history, rollback, watcher, and hot-reload classification behavior for local sidecar operations.
- `single-node-graceful-restart`: Defines the required single-node handoff behavior for replacement worker readiness, drain, exit, and operator-visible restart state.
- `performance-baseline-reporting`: Defines the benchmark surface, `make perf-baseline` contract, and archived baseline report expectations.

### Modified Capabilities
- `transparent-agent-onboarding`: Clarify restart/operator controls so channel enable-disable and runtime management remain stable during single-node graceful restart.

## Impact

- Affected code:
  - `cmd/indie`, `internal/policy`, `internal/runner`, `internal/dashboard`, `internal/config`, `internal/audit`, `internal/cost`
  - new CLI/validator/testdata modules under `internal/policy/*`
  - new persistence helpers for runtime config history and rollback
- Affected artifacts:
  - `policy.default.yaml`
  - new or updated benchmark/test scripts and `Makefile` targets
  - new docs such as `docs/PERFORMANCE_BASELINE.md` and updated operations/acceptance docs
- Affected systems:
  - local dashboard settings pipeline
  - single-node restart lifecycle
  - policy delivery and validation workflow used before cluster/control-plane rollout

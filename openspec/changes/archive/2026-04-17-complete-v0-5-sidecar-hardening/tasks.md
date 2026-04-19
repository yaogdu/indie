## 1. Default Policy Pack Expansion

- [x] 1.1 Expand `policy.default.yaml` with delivery categories for filesystem destruction, exfiltration, privilege escalation, persistence, and destructive database operations
- [x] 1.2 Add category-driven positive, negative, and bypass regression cases for every new shipped rule class
- [x] 1.3 Wire the expanded rule matrix into the existing repository verification flow so `make check-full` stays green

## 2. Policy Tooling CLI

- [x] 2.1 Add `indie policy validate --file <path>` with YAML/schema validation and regex compilation checks
- [x] 2.2 Add static conflict and redundancy analysis for obviously overlapping, shadowed, or duplicate rules
- [x] 2.3 Add `indie policy test --file <path>` with bundled scenario-library execution and deterministic pass/fail reporting
- [x] 2.4 Add `indie policy test --file <path> --payload <text>` for ad hoc single-payload evaluation with matched-rule output
- [x] 2.5 Add policy suggestion records sourced from audit/traffic evidence with operator-editable draft rule payloads
- [x] 2.6 Add dashboard/API workflow to promote, relax, validate/test, apply, or dismiss suggested rules through config history
- [x] 2.7 Add regression coverage proving suggested rules never auto-apply and always preserve rollback recovery

## 3. Runtime Config History and Rollback

- [x] 3.1 Introduce a persistent config history store with version metadata, change source, and rollback entries
- [x] 3.2 Route dashboard settings updates through the history layer and preserve hot-apply versus restart-required field classification
- [x] 3.3 Add rollback operations, watcher integration, and tests for version creation, restore, and mixed hot/restart field updates

## 4. Single-Node Graceful Restart Closure

- [x] 4.1 Close the restart handoff lifecycle so the active worker stays live until the replacement worker is ready
- [x] 4.2 Ensure successful handoff drains and retires the previous worker so steady-state converges to a single active worker/listener set
- [x] 4.3 Preserve dashboard token, pid file, listener state, and operator-visible handoff status across restart paths with regression coverage

## 5. Performance Baseline

- [x] 5.1 Add `make perf-baseline` as the canonical benchmark entry point and reuse or extend existing benchmark/load scripts where appropriate
- [x] 5.2 Generate a checked-in `docs/PERFORMANCE_BASELINE.md` describing targets, environment expectations, and baseline report format
- [x] 5.3 Add automated benchmark/report generation coverage for P0 latency, Triad latency, memory footprint, concurrent session support, and audit write latency

## 6. Validation and PRD Sync

- [x] 6.1 Update operator and acceptance docs to cover policy tooling, config rollback, graceful restart expectations, and perf-baseline usage
- [x] 6.2 Reconcile `docs/prdv6.md` and `docs/PRDV6_STATUS_MATRIX.md` with the newly completed `v0.5.0` milestone scope
- [x] 6.3 Run full repository validation and milestone-specific acceptance checks before marking the change complete

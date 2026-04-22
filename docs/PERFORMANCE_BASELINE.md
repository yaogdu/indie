# Performance Baseline

`make perf-baseline` is the canonical local baseline command for `indie` performance validation.

## Targets

| Metric | Target | Source |
| --- | --- | --- |
| P0 intercept latency | `< 10ms` | `BenchmarkP0InterceptLatency` |
| Triad association latency | `< 5ms` | `BenchmarkTriadAssociationLatency` |
| Audit write latency | `< 2ms` | `BenchmarkAuditWriteLatency` |
| Concurrent session support | `> 100 active sessions` | `BenchmarkConcurrentSessionRecord` with a 256-session working set |
| Sidecar pass-through latency | Informational trend | `BenchmarkSidecarPassThrough` |
| Memory footprint | `< 50MB RSS` | `scripts/perf_baseline.sh` sidecar RSS sample |

## Commands

```bash
make perf-baseline
make perf-baseline-test
```

Optional environment overrides:

```bash
BENCH_TIME=5s OUT_DIR=/tmp/indie-perf-baseline-lab make perf-baseline
```

- `make perf-baseline`: runs the real benchmark suite and writes a timestamped report directory.
- `make perf-baseline-test`: runs the fixture-backed smoke test for report generation, so `check-full` can verify summary and markdown formatting without paying the full benchmark cost.

## What It Runs

1. `go test ./internal/policy -bench 'Benchmark(P0InterceptLatency|TriadAssociationLatency)$' -benchmem`
2. `go test ./internal/audit -bench BenchmarkAuditWriteLatency -benchmem`
3. `go test ./internal/session -bench BenchmarkConcurrentSessionRecord -benchmem`
4. `go test ./internal/integration -bench BenchmarkSidecarPassThrough -benchmem`
5. A temporary `indie exec` process to sample resident memory via `ps -o rss`

## Output Layout

The script writes a timestamped directory, by default under `/tmp`:

- `policy_bench.txt`
- `audit_bench.txt`
- `session_bench.txt`
- `sidecar_bench.txt`
- `memory_footprint.txt`
- `memory_footprint.log`
- `report.md`
- `indie-perf`

`report.md` contains:

- environment inputs (`BENCH_TIME`, `GOCACHE`, output directory)
- a summary table aligned to the target matrix above
- the session benchmark line annotated with `working_set=256 sessions`
- fenced raw outputs for policy, audit, session, sidecar, and memory samples

## Environment Expectations

- Run on the operator workstation or CI runner class you want to treat as the baseline.
- Avoid other heavy workloads during the run.
- Use the same Go toolchain version that ships with the repo.
- Prefer a warm `GOCACHE` if you want benchmark numbers without compile noise.
- Re-run after meaningful policy-engine, audit, session, or runner changes.

## Acceptance Use

Use the report for release validation as follows:

1. Confirm every target row has a populated result.
2. Compare the measured values against the target table above.
3. Keep the raw output directory with the validation record.
4. If a metric regresses materially, attach the report to the change and investigate before release.

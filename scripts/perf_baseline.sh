#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
BENCH_TIME="${BENCH_TIME:-3s}"
OUT_DIR="${OUT_DIR:-/tmp/indie-perf-baseline-$(date +%Y%m%d%H%M%S)}"
GOCACHE_DIR="${GOCACHE:-/tmp/indie-go-cache}"
TRACKED_SESSION_SET_SIZE="${TRACKED_SESSION_SET_SIZE:-256}"
PERF_BASELINE_SAMPLE_DIR="${PERF_BASELINE_SAMPLE_DIR:-}"
POLICY_OUT="$OUT_DIR/policy_bench.txt"
AUDIT_OUT="$OUT_DIR/audit_bench.txt"
SESSION_OUT="$OUT_DIR/session_bench.txt"
SIDECAR_OUT="$OUT_DIR/sidecar_bench.txt"
MEMORY_OUT="$OUT_DIR/memory_footprint.txt"
MEMORY_LOG="$OUT_DIR/memory_footprint.log"
REPORT_OUT="$OUT_DIR/report.md"
BIN_PATH="$OUT_DIR/indie-perf"

mkdir -p "$OUT_DIR"

run_bench() {
  local label="$1"
  local outfile="$2"
  shift 2
  echo "== ${label} ==" | tee "$outfile"
  (
    cd "$ROOT_DIR"
    GOCACHE="$GOCACHE_DIR" "$@"
  ) | tee -a "$outfile"
}

bench_line() {
  local file="$1"
  local name="$2"
  awk -v name="$name" '$1 ~ name { line=$0 } END { print line }' "$file"
}

require_sample_artifact() {
  local source_path="$1"
  if [[ ! -f "$source_path" ]]; then
    echo "missing sample artifact: $source_path" >&2
    exit 1
  fi
}

copy_sample_artifacts() {
  require_sample_artifact "$PERF_BASELINE_SAMPLE_DIR/policy_bench.txt"
  require_sample_artifact "$PERF_BASELINE_SAMPLE_DIR/audit_bench.txt"
  require_sample_artifact "$PERF_BASELINE_SAMPLE_DIR/session_bench.txt"
  require_sample_artifact "$PERF_BASELINE_SAMPLE_DIR/sidecar_bench.txt"
  require_sample_artifact "$PERF_BASELINE_SAMPLE_DIR/memory_footprint.txt"
  cp "$PERF_BASELINE_SAMPLE_DIR/policy_bench.txt" "$POLICY_OUT"
  cp "$PERF_BASELINE_SAMPLE_DIR/audit_bench.txt" "$AUDIT_OUT"
  cp "$PERF_BASELINE_SAMPLE_DIR/session_bench.txt" "$SESSION_OUT"
  cp "$PERF_BASELINE_SAMPLE_DIR/sidecar_bench.txt" "$SIDECAR_OUT"
  cp "$PERF_BASELINE_SAMPLE_DIR/memory_footprint.txt" "$MEMORY_OUT"
  : > "$MEMORY_LOG"
}

write_code_block() {
  local file="$1"
  printf '```text\n'
  cat "$file"
  if [[ -s "$file" ]]; then
    printf '\n'
  fi
  printf '```\n'
}

session_summary() {
  local line="$1"
  if [[ -z "$line" ]]; then
    printf 'missing'
    return
  fi
  printf '%s | working_set=%s sessions\n' "$line" "$TRACKED_SESSION_SET_SIZE"
}

measure_memory() {
  local fifo_path="$OUT_DIR/memory.stdin"
  local cfg_path="$OUT_DIR/memory.yaml"
  local keepalive_pid=""
  local sidecar_pid=""
  cleanup_memory() {
    if [[ -n "$sidecar_pid" ]]; then
      kill "$sidecar_pid" 2>/dev/null || true
      wait "$sidecar_pid" 2>/dev/null || true
    fi
    if [[ -n "$keepalive_pid" ]]; then
      kill "$keepalive_pid" 2>/dev/null || true
      wait "$keepalive_pid" 2>/dev/null || true
    fi
    rm -f "$fifo_path"
  }
  trap cleanup_memory RETURN

  cat >"$cfg_path" <<YAML
mode: strict
fail_strategy: fail_closed
policy_file: $ROOT_DIR/policy.default.yaml

audit:
  sqlite_path: $OUT_DIR/memory-audit.db
  retention_days: 1
  max_size_gb: 1
  buffer: 128

console:
  listen: ""
  access_token: ""
  auto_generate_token: false

sessions:
  window_seconds: 300
  max_sessions: 1000
  session_ttl_min: 30
  max_events_window: 1024

pricing:
  file: $ROOT_DIR/pricing.json
  max_stale_days: 7

approval:
  timeout_seconds: 1

cost:
  enabled: false
  task_budget_usd: 10
  terminate_on_exceed: false
  default_input_per_1k_usd: 0.0015
  default_output_per_1k_usd: 0.006

semantic:
  enabled: false
  queue_size: 256
  workers: 1
  window_seconds: 300
  risk_threshold: 10
  risky_burst: 4
YAML

  rm -f "$fifo_path"
  mkfifo "$fifo_path"
  tail -f /dev/null >"$fifo_path" &
  keepalive_pid=$!
  "$BIN_PATH" exec --config "$cfg_path" -- cat <"$fifo_path" >/dev/null 2>"$MEMORY_LOG" &
  sidecar_pid=$!

  for _ in $(seq 1 20); do
    if kill -0 "$sidecar_pid" 2>/dev/null; then
      break
    fi
    sleep 0.2
  done
  sleep 1

  if ! kill -0 "$sidecar_pid" 2>/dev/null; then
    echo "memory_footprint_error=sidecar_exited_early" >"$MEMORY_OUT"
    cat "$MEMORY_LOG" >>"$MEMORY_OUT"
    return 1
  fi

  local rss_kb
  rss_kb="$(ps -o rss= -p "$sidecar_pid" | tr -d '[:space:]')"
  if [[ -z "$rss_kb" ]]; then
    rss_kb=0
  fi
  {
    echo "pid=$sidecar_pid"
    echo "rss_kb=$rss_kb"
    awk -v kb="$rss_kb" 'BEGIN { printf "rss_mb=%.2f\n", kb/1024.0 }'
  } >"$MEMORY_OUT"
}

render_report() {
  local p0_line="$1"
  local triad_line="$2"
  local audit_line="$3"
  local session_line="$4"
  local sidecar_line="$5"
  local memory_rss_mb="$6"

  cat >"$REPORT_OUT" <<MARKDOWN
# indie Performance Baseline Report

Generated: $(date -u +%Y-%m-%dT%H:%M:%SZ)

## Inputs

- Repository: $ROOT_DIR
- BENCH_TIME: $BENCH_TIME
- GOCACHE: $GOCACHE_DIR
- Output directory: $OUT_DIR
- Sample artifacts: ${PERF_BASELINE_SAMPLE_DIR:-none}

## Summary

| Metric | Target | Result |
| --- | --- | --- |
| P0 intercept latency | < 10ms | ${p0_line:-missing} |
| Triad association latency | < 5ms | ${triad_line:-missing} |
| Audit write latency | < 2ms | ${audit_line:-missing} |
| Concurrent session support | > 100 active sessions | $(session_summary "$session_line") |
| Sidecar pass-through latency | Informational | ${sidecar_line:-missing} |
| Memory footprint | < 50MB RSS | ${memory_rss_mb:-missing} MB RSS |

## Raw Outputs

### Policy Benchmarks
MARKDOWN
  write_code_block "$POLICY_OUT" >>"$REPORT_OUT"
  cat >>"$REPORT_OUT" <<MARKDOWN

### Audit Benchmarks
MARKDOWN
  write_code_block "$AUDIT_OUT" >>"$REPORT_OUT"
  cat >>"$REPORT_OUT" <<MARKDOWN

### Session Benchmarks
MARKDOWN
  write_code_block "$SESSION_OUT" >>"$REPORT_OUT"
  cat >>"$REPORT_OUT" <<MARKDOWN

### Sidecar Benchmarks
MARKDOWN
  write_code_block "$SIDECAR_OUT" >>"$REPORT_OUT"
  cat >>"$REPORT_OUT" <<MARKDOWN

### Memory Footprint
MARKDOWN
  write_code_block "$MEMORY_OUT" >>"$REPORT_OUT"
}

if [[ -n "$PERF_BASELINE_SAMPLE_DIR" ]]; then
  copy_sample_artifacts
else
  run_bench "Policy latency benchmarks" "$POLICY_OUT" go test ./internal/policy -run '^$' -bench 'Benchmark(P0InterceptLatency|TriadAssociationLatency)$' -benchmem -benchtime "$BENCH_TIME" -count=1
  run_bench "Audit write benchmark" "$AUDIT_OUT" go test ./internal/audit -run '^$' -bench BenchmarkAuditWriteLatency -benchmem -benchtime "$BENCH_TIME" -count=1
  run_bench "Concurrent session benchmark" "$SESSION_OUT" go test ./internal/session -run '^$' -bench BenchmarkConcurrentSessionRecord -benchmem -benchtime "$BENCH_TIME" -count=1
  run_bench "Sidecar pass-through benchmark" "$SIDECAR_OUT" go test ./internal/integration -run '^$' -bench BenchmarkSidecarPassThrough -benchmem -benchtime "$BENCH_TIME" -count=1
  (
    cd "$ROOT_DIR"
    GOCACHE="$GOCACHE_DIR" go build -o "$BIN_PATH" ./cmd/indie
  )
  measure_memory
fi

P0_LINE="$(bench_line "$POLICY_OUT" 'BenchmarkP0InterceptLatency')"
TRIAD_LINE="$(bench_line "$POLICY_OUT" 'BenchmarkTriadAssociationLatency')"
AUDIT_LINE="$(bench_line "$AUDIT_OUT" 'BenchmarkAuditWriteLatency')"
SESSION_LINE="$(bench_line "$SESSION_OUT" 'BenchmarkConcurrentSessionRecord')"
SIDECAR_LINE="$(bench_line "$SIDECAR_OUT" 'BenchmarkSidecarPassThrough')"
MEMORY_RSS_MB="$(awk -F= '/^rss_mb=/{print $2}' "$MEMORY_OUT")"

render_report "$P0_LINE" "$TRIAD_LINE" "$AUDIT_LINE" "$SESSION_LINE" "$SIDECAR_LINE" "$MEMORY_RSS_MB"

printf 'Performance baseline report saved to: %s\n' "$REPORT_OUT"
printf 'Raw benchmark artifacts saved to: %s\n' "$OUT_DIR"

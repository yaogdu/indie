#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
TMP_DIR="$(mktemp -d /tmp/indie-perf-report-XXXXXX)"
FIXTURE_DIR="$TMP_DIR/fixtures"
OUT_DIR="$TMP_DIR/out"
trap 'rm -rf "$TMP_DIR"' EXIT

search_file() {
  local pattern="$1"
  local path="$2"
  grep -Eq -- "$pattern" "$path"
}

count_matches() {
  local pattern="$1"
  local path="$2"
  grep -Ec -- "$pattern" "$path" || true
}

mkdir -p "$FIXTURE_DIR"

cat >"$FIXTURE_DIR/policy_bench.txt" <<'DATA'
== Policy latency benchmarks ==
goos: darwin
goarch: arm64
pkg: indie/internal/policy
cpu: Apple M3
BenchmarkP0InterceptLatency-8         2711061               500.8 ns/op             80 B/op          1 allocs/op
BenchmarkTriadAssociationLatency-8      18595             61490 ns/op            5743 B/op         71 allocs/op
PASS
DATA

cat >"$FIXTURE_DIR/audit_bench.txt" <<'DATA'
== Audit write benchmark ==
goos: darwin
goarch: arm64
pkg: indie/internal/audit
cpu: Apple M3
BenchmarkAuditWriteLatency-8            35830             34734 ns/op            3337 B/op         32 allocs/op
PASS
DATA

cat >"$FIXTURE_DIR/session_bench.txt" <<'DATA'
== Concurrent session benchmark ==
goos: darwin
goarch: arm64
pkg: indie/internal/session
cpu: Apple M3
BenchmarkConcurrentSessionRecord-8     311784              7913 ns/op           37127 B/op          8 allocs/op       256 active_sessions
PASS
DATA

cat >"$FIXTURE_DIR/sidecar_bench.txt" <<'DATA'
== Sidecar pass-through benchmark ==
goos: darwin
goarch: arm64
pkg: indie/internal/integration
cpu: Apple M3
BenchmarkSidecarPassThrough-8          102400             11234 ns/op            2048 B/op         16 allocs/op
PASS
DATA

cat >"$FIXTURE_DIR/memory_footprint.txt" <<'DATA'
pid=12345
rss_kb=43520
rss_mb=42.50
DATA

OUT_DIR="$OUT_DIR" PERF_BASELINE_SAMPLE_DIR="$FIXTURE_DIR" bash "$ROOT_DIR/scripts/perf_baseline.sh" >/dev/null

REPORT_PATH="$OUT_DIR/report.md"
if [[ ! -f "$REPORT_PATH" ]]; then
  echo "FAIL: missing report at $REPORT_PATH" >&2
  exit 1
fi

search_file 'BenchmarkP0InterceptLatency' "$REPORT_PATH"
search_file 'BenchmarkTriadAssociationLatency' "$REPORT_PATH"
search_file 'BenchmarkAuditWriteLatency' "$REPORT_PATH"
search_file 'BenchmarkConcurrentSessionRecord' "$REPORT_PATH"
search_file 'working_set=256 sessions' "$REPORT_PATH"
search_file '42.50 MB RSS' "$REPORT_PATH"

code_block_count="$(count_matches '^```text$' "$REPORT_PATH")"
if [[ "$code_block_count" -ne 5 ]]; then
  echo "FAIL: expected 5 fenced raw output blocks, got $code_block_count" >&2
  exit 1
fi

echo "PASS: perf baseline report generation covers summary metrics and fenced raw outputs"

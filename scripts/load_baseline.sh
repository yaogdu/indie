#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
BENCH_TIME="${BENCH_TIME:-5s}"
OUT_FILE="${OUT_FILE:-/tmp/indie-load-baseline-$(date +%Y%m%d%H%M%S).txt}"

echo "Running sidecar benchmark with BENCH_TIME=${BENCH_TIME}"
(
  cd "$ROOT_DIR"
  go test ./internal/integration -run '^$' -bench BenchmarkSidecarPassThrough -benchtime "${BENCH_TIME}" -count=1
) | tee "$OUT_FILE"

echo "Baseline report saved to: $OUT_FILE"

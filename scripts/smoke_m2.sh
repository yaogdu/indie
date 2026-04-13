#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

TMP_DIR="$(mktemp -d /tmp/indie-m2-XXXXXX)"
CFG_PATH="${TMP_DIR}/indie.yaml"
DB_PATH="${TMP_DIR}/audit.db"
trap 'rm -rf "$TMP_DIR"' EXIT

cat >"$CFG_PATH" <<YAML
mode: strict
fail_strategy: fail_closed
policy_file: ${ROOT_DIR}/policy.default.yaml

audit:
  sqlite_path: ${DB_PATH}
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
  file: ${ROOT_DIR}/pricing.json
  max_stale_days: 7

approval:
  timeout_seconds: 2

cost:
  enabled: true
  task_budget_usd: 0.000001
  terminate_on_exceed: false
  default_input_per_1k_usd: 0.0015
  default_output_per_1k_usd: 0.006

semantic:
  enabled: false
  queue_size: 128
  workers: 1
  window_seconds: 300
  risk_threshold: 10
  risky_burst: 4
YAML

emit_frame() {
  local payload="$1"
  local length="${#payload}"
  printf 'Content-Length: %d\r\n\r\n%s' "$length" "$payload"
}

REQ='{"jsonrpc":"2.0","id":"m2-1","method":"tools/call","params":{"session_id":"m2-s1","name":"read_file","arguments":{"text":"hello indie m2 smoke"}}}'

OUTPUT="$(
  {
    emit_frame "$REQ"
    sleep 0.2
  } | (
    cd "$ROOT_DIR"
    go run ./cmd/indie exec --config "$CFG_PATH" -- cat
  ) | strings
)"

if grep -q 'COST_BUDGET_EXCEEDED' <<<"$OUTPUT"; then
  echo "PASS: M2 smoke test hit COST_BUDGET_EXCEEDED"
  exit 0
fi

echo "FAIL: M2 smoke test did not hit COST_BUDGET_EXCEEDED"
echo "$OUTPUT"
exit 1

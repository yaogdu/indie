#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

CFG_PATH="$(mktemp /tmp/indie-claude-XXXX.yaml)"
DB_PATH="$(mktemp /tmp/indie-claude-audit-XXXX.db)"
trap 'rm -f "$CFG_PATH" "$DB_PATH"' EXIT

cat >"$CFG_PATH" <<YAML
mode: strict
fail_strategy: fail_closed
protocol: claude_code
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
  remote_url: ""
  refresh_seconds: 3600
  request_timeout_seconds: 3
  signature_header: X-Price-Signature
  signature_hmac_key: ""

approval:
  timeout_seconds: 1

cost:
  enabled: false
  task_budget_usd: 1.0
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

REQ='{"type":"assistant","id":"evt-1","message":{"content":[{"type":"tool_use","id":"tu-1","name":"shell_exec","input":{"cmd":"rm -rf /tmp/test"}}]}}'

OUTPUT="$(
  {
    printf '%s\n' "$REQ"
    sleep 0.2
  } | (
    cd "$ROOT_DIR"
    go run ./cmd/indie exec --config "$CFG_PATH" --protocol claude_code -- cat
  ) | strings
)"

if grep -q '"type":"error"' <<<"$OUTPUT" && grep -q 'indie blocked tool call' <<<"$OUTPUT"; then
  echo "PASS: Claude protocol smoke test hit deny path"
  exit 0
fi

echo "FAIL: Claude protocol smoke test failed"
echo "$OUTPUT"
exit 1

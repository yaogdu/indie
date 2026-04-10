#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
CFG_PATH="$(mktemp /tmp/indie-fault-pricing-XXXX.yaml)"
DB_PATH="$(mktemp /tmp/indie-fault-pricing-audit-XXXX.db)"
PRICING_PATH="$(mktemp /tmp/indie-fault-pricing-json-XXXX.json)"
trap 'rm -f "$CFG_PATH" "$DB_PATH" "$PRICING_PATH"' EXIT

cat >"$PRICING_PATH" <<'JSON'
{"last_updated": "not-rfc3339", "default": 
JSON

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
  file: ${PRICING_PATH}
  max_stale_days: 7
  remote_url: ""
  refresh_seconds: 3600
  request_timeout_seconds: 3
  signature_header: X-Price-Signature
  signature_hmac_key: ""

approval:
  timeout_seconds: 2

cost:
  enabled: true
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

emit_frame() {
  local payload="$1"
  local length="${#payload}"
  printf 'Content-Length: %d\r\n\r\n%s' "$length" "$payload"
}

REQ='{"jsonrpc":"2.0","id":"fault-pricing-1","method":"tools/call","params":{"session_id":"fault-pricing-s1","name":"read_file","arguments":{"text":"hello"}}}'

OUTPUT="$(
  {
    emit_frame "$REQ"
    sleep 0.2
  } | (
    cd "$ROOT_DIR"
    go run ./cmd/indie exec --config "$CFG_PATH" -- cat
  ) 2>&1 | strings
)"

if ! grep -q 'parse failed; using built-in rates' <<<"$OUTPUT"; then
  echo "FAIL: expected malformed pricing warning"
  echo "$OUTPUT"
  exit 1
fi

if ! grep -q '"id":"fault-pricing-1"' <<<"$OUTPUT"; then
  echo "FAIL: expected sidecar to keep serving requests with fallback rates"
  echo "$OUTPUT"
  exit 1
fi

echo "PASS: malformed pricing fault fallback works and request path stays alive"

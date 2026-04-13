#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
TMP_DIR="$(mktemp -d /tmp/indie-fault-missing-policy-XXXXXX)"
CFG_PATH="${TMP_DIR}/indie.yaml"
DB_PATH="${TMP_DIR}/audit.db"
trap 'rm -rf "$TMP_DIR"' EXIT

cat >"$CFG_PATH" <<YAML
mode: strict
fail_strategy: fail_closed
policy_file: /tmp/definitely-not-exist-policy.yaml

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
  timeout_seconds: 2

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

set +e
OUTPUT="$(
  cd "$ROOT_DIR" && go run ./cmd/indie exec --config "$CFG_PATH" -- cat 2>&1
)"
STATUS=$?
set -e

if [[ $STATUS -eq 0 ]]; then
  echo "FAIL: expected startup failure when policy file is missing"
  exit 1
fi

if grep -q 'init policy engine' <<<"$OUTPUT"; then
  echo "PASS: missing policy fault is detected with clear startup error"
  exit 0
fi

echo "FAIL: missing policy fault did not produce expected error"
echo "$OUTPUT"
exit 1

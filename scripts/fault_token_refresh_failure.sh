#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
TMP_DIR="$(mktemp -d)"
trap 'rm -rf "$TMP_DIR"' EXIT
GOCACHE="${GOCACHE:-/tmp/go-build-cache}"
GOPROXY="${GOPROXY:-off}"
GOFLAGS="${GOFLAGS:--mod=readonly}"

CFG="$TMP_DIR/indie.enterprise.yaml"
LOG="$TMP_DIR/run.log"
REFRESH_TOKEN="$TMP_DIR/refresh.token"

cat >"$CFG" <<YAML
mode: strict
fail_strategy: fail_closed
protocol: openai_compatible
policy_file: $ROOT_DIR/policy.default.yaml
audit:
  sqlite_path: $TMP_DIR/audit.db
  retention_days: 7
  max_size_gb: 1
  buffer: 256
console:
  listen: ""
  access_token: ""
  auto_generate_token: false
sessions:
  window_seconds: 300
  max_sessions: 1024
  session_ttl_min: 30
  max_events_window: 1024
pricing:
  file: $ROOT_DIR/pricing.json
  max_stale_days: 7
  remote_url: ""
  refresh_seconds: 3600
  request_timeout_seconds: 2
  signature_header: X-Price-Signature
  signature_hmac_key: ""
approval:
  timeout_seconds: 10
cost:
  enabled: false
  task_budget_usd: 1
  terminate_on_exceed: false
  default_input_per_1k_usd: 0.0015
  default_output_per_1k_usd: 0.006
semantic:
  enabled: false
  queue_size: 64
  workers: 1
  window_seconds: 300
  risk_threshold: 10
  risky_burst: 4
  llm_enabled: false
  llm_endpoint: http://127.0.0.1:11434/v1/chat/completions
  llm_model: qwen2.5:3b-instruct
  llm_api_key: ""
  llm_timeout_ms: 800
  llm_min_heuristic_score: 2
  llm_score_weight: 1
sse:
  enabled: false
  threshold_bytes: 4096
  max_buffer_bytes: 65536
  queue_size: 32
  workers: 1
  analyzer_timeout_ms: 500
  fail_strategy: fail_open
enterprise:
  enabled: true
  control_plane:
    url: ws://127.0.0.1:19999/ws
    connect_timeout_seconds: 2
    heartbeat_seconds: 2
    reconnect_base_ms: 200
    reconnect_max_ms: 1000
  tokens:
    access_token: ""
    access_ttl_hours: 24
    refresh_token_path: $REFRESH_TOKEN
    refresh_endpoint: http://127.0.0.1:29999/token/refresh
    refresh_before_mins: 10
  policy:
    public_keys_path: $TMP_DIR/policy_keys.json
    state_path: $TMP_DIR/policy_state.json
    max_clock_skew_sec: 30
  assets:
    ttl_hours: 12
  outbox:
    max_records: 10000
    max_size_mb: 64
  identity:
    user_email: dev@example.com
    device_id_path: $TMP_DIR/device.id
  intercept_only:
    auto_recover_minutes: 5
  byoca:
    enabled: false
YAML

echo "not-a-real-refresh-token" >"$REFRESH_TOKEN"
chmod 600 "$REFRESH_TOKEN"

echo '{"keys":[{"kid":"dev","alg":"ed25519","public_key":"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="}]}' >"$TMP_DIR/policy_keys.json"

(
  cd "$ROOT_DIR"
  GOCACHE="$GOCACHE" GOPROXY="$GOPROXY" GOFLAGS="$GOFLAGS" \
    go run ./cmd/indie exec --config "$CFG" -- cat
) >"$LOG" 2>&1 &
PID=$!

sleep 5
kill "$PID" >/dev/null 2>&1 || true
wait "$PID" >/dev/null 2>&1 || true

if grep -q "enterprise_auth_degraded" "$LOG"; then
  echo "PASS: token refresh failure produced enterprise_auth_degraded"
else
  echo "FAIL: expected enterprise_auth_degraded in logs"
  cat "$LOG"
  exit 1
fi

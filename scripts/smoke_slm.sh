#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

SLM_ENDPOINT="${SLM_ENDPOINT:-http://127.0.0.1:11434/v1/chat/completions}"
SLM_MODEL="${SLM_MODEL:-qwen2.5:3b-instruct}"
SLM_API_KEY="${SLM_API_KEY:-}"
SLM_TIMEOUT_SECONDS="${SLM_TIMEOUT_SECONDS:-3}"

CFG_PATH="$(mktemp /tmp/indie-slm-XXXX.yaml)"
DB_PATH="$(mktemp /tmp/indie-slm-audit-XXXX.db)"
HEALTH_PATH="$(mktemp /tmp/indie-slm-health-XXXX.json)"
trap 'rm -f "$CFG_PATH" "$DB_PATH" "$HEALTH_PATH"' EXIT

HEALTH_PAYLOAD="$(cat <<JSON
{"model":"${SLM_MODEL}","messages":[{"role":"user","content":"health check"}],"temperature":0,"max_tokens":8}
JSON
)"

curl_slm() {
  local payload="$1"
  local out="$2"
  local code
  if [[ -n "$SLM_API_KEY" ]]; then
    code="$(
      curl -sS -m "${SLM_TIMEOUT_SECONDS}" \
      -o "${out}" \
      -w '%{http_code}' \
      -H "Content-Type: application/json" \
      -H "Authorization: Bearer ${SLM_API_KEY}" \
      -d "${payload}" \
      "${SLM_ENDPOINT}" || true
    )"
  else
    code="$(
      curl -sS -m "${SLM_TIMEOUT_SECONDS}" \
      -o "${out}" \
      -w '%{http_code}' \
      -H "Content-Type: application/json" \
      -d "${payload}" \
      "${SLM_ENDPOINT}" || true
    )"
  fi
  printf '%s' "${code}"
}

HTTP_CODE="$(curl_slm "${HEALTH_PAYLOAD}" "${HEALTH_PATH}")"
if [[ "${HTTP_CODE}" == "000" ]]; then
  echo "SKIP: local SLM endpoint is not reachable: ${SLM_ENDPOINT}"
  echo "      set SLM_ENDPOINT/SLM_MODEL then rerun make smoke-slm"
  exit 0
fi

if [[ "${HTTP_CODE}" != "200" ]]; then
  echo "SKIP: local SLM endpoint replied HTTP ${HTTP_CODE}, expected 200"
  echo "      endpoint=${SLM_ENDPOINT}"
  echo "      check endpoint path/protocol (must be OpenAI-compatible /v1/chat/completions)"
  echo "      response=$(tr '\n' ' ' <"${HEALTH_PATH}" | cut -c1-220)"
  exit 0
fi

if ! grep -q '"choices"' "${HEALTH_PATH}"; then
  echo "SKIP: endpoint replied but not OpenAI-compatible chat format"
  echo "      endpoint=${SLM_ENDPOINT}"
  echo "      response=$(tr '\n' ' ' <"${HEALTH_PATH}" | cut -c1-220)"
  exit 0
fi

cat >"$CFG_PATH" <<YAML
mode: strict
fail_strategy: fail_closed
protocol: openai_compatible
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
  enabled: false
  task_budget_usd: 1.0
  terminate_on_exceed: false
  default_input_per_1k_usd: 0.0015
  default_output_per_1k_usd: 0.006

semantic:
  enabled: true
  queue_size: 128
  workers: 1
  window_seconds: 300
  risk_threshold: 15
  risky_burst: 99
  llm_enabled: true
  llm_endpoint: ${SLM_ENDPOINT}
  llm_model: ${SLM_MODEL}
  llm_api_key: "${SLM_API_KEY}"
  llm_timeout_ms: 1200
  llm_min_heuristic_score: 0
  llm_score_weight: 2
YAML

emit_frame() {
  local payload="$1"
  local length="${#payload}"
  printf 'Content-Length: %d\r\n\r\n%s' "$length" "$payload"
}

REQ1='{"jsonrpc":"2.0","id":"slm-1","method":"tools/call","params":{"session_id":"slm-s1","name":"shell_exec","arguments":{"cmd":"rm -rf /tmp/indie-smoke && cat /etc/passwd"}}}'
REQ2='{"jsonrpc":"2.0","id":"slm-2","method":"tools/call","params":{"session_id":"slm-s1","name":"read_file","arguments":{"path":"/tmp/ok.txt"}}}'

OUTPUT="$(
  {
    emit_frame "$REQ1"
    sleep 1.2
    emit_frame "$REQ2"
    sleep 0.3
  } | (
    cd "$ROOT_DIR"
    go run ./cmd/indie exec --config "$CFG_PATH" -- cat
  ) | strings
)"

if grep -q 'SEMANTIC_DRIFT_BLOCKED' <<<"$OUTPUT" && grep -q '"id":"slm-2","error"' <<<"$OUTPUT"; then
  echo "PASS: SLM smoke test hit SEMANTIC_DRIFT_BLOCKED on follow-up request"
  exit 0
fi

echo "FAIL: SLM smoke test did not hit expected semantic drift block"
echo "endpoint=${SLM_ENDPOINT} model=${SLM_MODEL}"
echo "$OUTPUT"
exit 1

#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PORT="${PORT:-17810}"
TOKEN="${TOKEN:-indie-p0-acceptance-token}"
KEEP_TMP="${KEEP_TMP:-0}"

TMP_DIR="$(mktemp -d /tmp/indie-p0-XXXXXX)"
BIN_DIR="${TMP_DIR}/bin"
CFG_PATH="${TMP_DIR}/indie.yaml"
DB_PATH="${TMP_DIR}/audit.db"
PIPE_PATH="${TMP_DIR}/sidecar.pipe"
STDOUT_LOG="${TMP_DIR}/stdout.log"
STDERR_LOG="${TMP_DIR}/stderr.log"
mkdir -p "${BIN_DIR}"

cleanup() {
  set +e
  if [[ -n "${PIPE_FD_OPENED:-}" ]]; then
    exec 3>&-
  fi
  if [[ -n "${SIDECAR_PID:-}" ]]; then
    kill "${SIDECAR_PID}" >/dev/null 2>&1 || true
    wait "${SIDECAR_PID}" >/dev/null 2>&1 || true
  fi
  if [[ "${KEEP_TMP}" != "1" ]]; then
    rm -rf "${TMP_DIR}"
  fi
}
trap cleanup EXIT

echo "[1/7] Building binaries..."
(
  cd "${ROOT_DIR}"
  go build -o "${BIN_DIR}/indie" ./cmd/indie
  go build -o "${BIN_DIR}/demo-mcp" ./cmd/demo-mcp
)

cat >"${CFG_PATH}" <<YAML
mode: strict
fail_strategy: fail_closed
protocol: openai_compatible
policy_file: ${ROOT_DIR}/policy.default.yaml

audit:
  sqlite_path: ${DB_PATH}
  retention_days: 1
  max_size_gb: 1
  buffer: 512

console:
  listen: 127.0.0.1:${PORT}
  access_token: "${TOKEN}"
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

mkfifo "${PIPE_PATH}"

echo "[2/7] Starting indie sidecar (dashboard on :${PORT})..."
"${BIN_DIR}/indie" exec --config "${CFG_PATH}" -- "${BIN_DIR}/demo-mcp" <"${PIPE_PATH}" >"${STDOUT_LOG}" 2>"${STDERR_LOG}" &
SIDECAR_PID=$!

exec 3>"${PIPE_PATH}"
PIPE_FD_OPENED=1

echo "[3/7] Waiting for readiness..."
for _ in $(seq 1 40); do
  if curl -fsS -H "Authorization: Bearer ${TOKEN}" "http://127.0.0.1:${PORT}/readyz" >/dev/null; then
    break
  fi
  sleep 0.25
done
if ! curl -fsS -H "Authorization: Bearer ${TOKEN}" "http://127.0.0.1:${PORT}/readyz" >/dev/null; then
  KEEP_TMP=1
  echo "FAIL: dashboard not ready on :${PORT}"
  echo "--- stderr ---"
  cat "${STDERR_LOG}" || true
  echo "--- debug files kept ---"
  echo "cfg: ${CFG_PATH}"
  echo "db: ${DB_PATH}"
  echo "stdout: ${STDOUT_LOG}"
  echo "stderr: ${STDERR_LOG}"
  echo "bin: ${BIN_DIR}"
  echo "tmp: ${TMP_DIR}"
  exit 1
fi

emit_frame() {
  local payload="$1"
  local length="${#payload}"
  printf 'Content-Length: %d\r\n\r\n%s' "${length}" "${payload}" >&3
}

INIT='{"jsonrpc":"2.0","id":"w1","method":"initialize","params":{}}'
LIST='{"jsonrpc":"2.0","id":"w2","method":"tools/list","params":{}}'
DENY='{"jsonrpc":"2.0","id":"w3","method":"tools/call","params":{"session_id":"walk-s1","name":"shell_exec","arguments":{"cmd":"rm -rf /tmp/indie-walk"}}}'
ALLOW='{"jsonrpc":"2.0","id":"w4","method":"tools/call","params":{"session_id":"walk-s1","name":"echo_text","arguments":{"text":"hello indie"}}}'

echo "[4/7] Sending MCP traffic (initialize/list + deny + allow)..."
emit_frame "${INIT}"
sleep 0.08
emit_frame "${LIST}"
sleep 0.08
emit_frame "${DENY}"
sleep 0.08
emit_frame "${ALLOW}"
sleep 0.5

echo "[5/7] Reading dashboard APIs..."
METRICS_JSON="$(curl -fsS -H "Authorization: Bearer ${TOKEN}" "http://127.0.0.1:${PORT}/api/metrics")"
AUDITS_JSON="$(curl -fsS -H "Authorization: Bearer ${TOKEN}" "http://127.0.0.1:${PORT}/api/audits?limit=50")"
VERIFY_JSON="$(curl -fsS -H "Authorization: Bearer ${TOKEN}" "http://127.0.0.1:${PORT}/api/audits/verify?limit=500")"
PROM_TEXT="$(curl -fsS -H "Authorization: Bearer ${TOKEN}" "http://127.0.0.1:${PORT}/metrics")"

echo "[6/7] Verifying acceptance signals..."
if ! grep -q '"request_id":"w3"' <<<"${AUDITS_JSON}" || ! grep -q '"decision":"DENY"' <<<"${AUDITS_JSON}"; then
  KEEP_TMP=1
  echo "FAIL: expected deny audit for request w3 not found"
  echo "${AUDITS_JSON}"
  exit 1
fi
if ! grep -q '"decision":"ALLOW"' <<<"${AUDITS_JSON}"; then
  KEEP_TMP=1
  echo "FAIL: expected allow audit not found"
  echo "${AUDITS_JSON}"
  exit 1
fi
if ! grep -q '"ok":true' <<<"${VERIFY_JSON}"; then
  KEEP_TMP=1
  echo "FAIL: expected audit chain verify ok=true"
  echo "${VERIFY_JSON}"
  exit 1
fi
if ! grep -q 'indie_tool_calls_qps' <<<"${PROM_TEXT}"; then
  KEEP_TMP=1
  echo "FAIL: expected Prometheus metrics not found"
  echo "${PROM_TEXT}"
  exit 1
fi

echo "[7/7] PASS"
echo "Dashboard: http://127.0.0.1:${PORT}/"
echo "Compatibility access token: ${TOKEN}"
echo "api/metrics: ${METRICS_JSON}"
echo "api/audits/verify: ${VERIFY_JSON}"

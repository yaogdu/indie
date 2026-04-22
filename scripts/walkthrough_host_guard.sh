#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
TOKEN="${TOKEN:-indie-host-guard-acceptance-token}"
KEEP_TMP="${KEEP_TMP:-0}"
GOCACHE="${GOCACHE:-/tmp/indie-go-build-cache}"

reserve_port() {
  python - <<'PY'
import socket
s = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
s.bind(("127.0.0.1", 0))
print(s.getsockname()[1])
s.close()
PY
}

DASHBOARD_PORT="${DASHBOARD_PORT:-$(reserve_port)}"
HOST_GUARD_PORT="${HOST_GUARD_PORT:-$(reserve_port)}"

TMP_DIR="$(mktemp -d /tmp/indie-host-guard-XXXXXX)"
BIN_DIR="${TMP_DIR}/bin"
CFG_PATH="${TMP_DIR}/indie.yaml"
DB_PATH="${TMP_DIR}/audit.db"
PIPE_PATH="${TMP_DIR}/sidecar.pipe"
STDOUT_LOG="${TMP_DIR}/stdout.log"
STDERR_LOG="${TMP_DIR}/stderr.log"
ALLOW_BODY="${TMP_DIR}/allow.body"
DENY_BODY="${TMP_DIR}/deny.body"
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

echo "[1/8] Building binaries..."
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

channels:
  l_ipc:
    enabled: true
    fail_strategy: fail_closed
  l_http:
    enabled: false
    listen: ""
    fail_strategy: fail_closed
  c_https:
    enabled: false
    listen: ""
    fail_strategy: fail_closed

host_guard:
  enabled: true
  listen: 127.0.0.1:${HOST_GUARD_PORT}
  mode: enforce
  tier: auto
  probe_backend: noop
  poll_interval_seconds: 2
  fail_strategy: fail_closed

audit:
  sqlite_path: ${DB_PATH}
  retention_days: 1
  max_size_gb: 1
  buffer: 512

console:
  listen: 127.0.0.1:${DASHBOARD_PORT}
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

mkfifo "${PIPE_PATH}"

echo "[2/8] Starting indie sidecar (dashboard :${DASHBOARD_PORT}, host-guard :${HOST_GUARD_PORT})..."
"${BIN_DIR}/indie" exec --config "${CFG_PATH}" -- "${BIN_DIR}/demo-mcp" <"${PIPE_PATH}" >"${STDOUT_LOG}" 2>"${STDERR_LOG}" &
SIDECAR_PID=$!
exec 3>"${PIPE_PATH}"
PIPE_FD_OPENED=1

echo "[3/8] Waiting readiness..."
for _ in $(seq 1 40); do
  if curl -fsS -H "Authorization: Bearer ${TOKEN}" "http://127.0.0.1:${DASHBOARD_PORT}/readyz" >/dev/null \
    && curl -fsS "http://127.0.0.1:${HOST_GUARD_PORT}/healthz" >/dev/null; then
    break
  fi
  sleep 0.25
done
if ! curl -fsS -H "Authorization: Bearer ${TOKEN}" "http://127.0.0.1:${DASHBOARD_PORT}/readyz" >/dev/null; then
  KEEP_TMP=1
  echo "FAIL: dashboard not ready on :${DASHBOARD_PORT}"
  cat "${STDERR_LOG}" || true
  exit 1
fi
if ! curl -fsS "http://127.0.0.1:${HOST_GUARD_PORT}/healthz" >/dev/null; then
  KEEP_TMP=1
  echo "FAIL: host-guard endpoint not ready on :${HOST_GUARD_PORT}"
  cat "${STDERR_LOG}" || true
  exit 1
fi

ALLOW_EVENT="$(cat <<JSON
{"request_id":"hg-allow-1","session_id":"hg-s1","tool_name":"read_file","action":"READ","identity":{"repo_path":"${ROOT_DIR}"},"arguments":{"path":"./README.md"}}
JSON
)"
DENY_EVENT="$(cat <<JSON
{"request_id":"hg-deny-1","session_id":"hg-s1","tool_name":"shell_exec","action":"EXEC","identity":{"repo_path":"${ROOT_DIR}"},"arguments":{"cmd":"rm -rf /tmp/indie-hg"}}
JSON
)"

post_event() {
  local payload="$1"
  local out_file="$2"
  curl -sS -o "${out_file}" -w "%{http_code}" \
    -X POST "http://127.0.0.1:${HOST_GUARD_PORT}/v1/host-guard/event" \
    -H "Content-Type: application/json" \
    --data "${payload}"
}

echo "[4/8] Sending host-guard ALLOW + DENY events..."
ALLOW_STATUS="$(post_event "${ALLOW_EVENT}" "${ALLOW_BODY}")"
DENY_STATUS="$(post_event "${DENY_EVENT}" "${DENY_BODY}")"

if [[ "${ALLOW_STATUS}" != "200" ]]; then
  KEEP_TMP=1
  echo "FAIL: expected ALLOW event http status 200, got ${ALLOW_STATUS}"
  cat "${ALLOW_BODY}" || true
  exit 1
fi
if [[ "${DENY_STATUS}" != "403" ]]; then
  KEEP_TMP=1
  echo "FAIL: expected DENY event http status 403, got ${DENY_STATUS}"
  cat "${DENY_BODY}" || true
  exit 1
fi
if ! grep -q '"decision":"ALLOW"' "${ALLOW_BODY}"; then
  KEEP_TMP=1
  echo "FAIL: allow response missing decision=ALLOW"
  cat "${ALLOW_BODY}" || true
  exit 1
fi
if ! grep -q '"decision":"DENY"' "${DENY_BODY}"; then
  KEEP_TMP=1
  echo "FAIL: deny response missing decision=DENY"
  cat "${DENY_BODY}" || true
  exit 1
fi

echo "[5/8] Pulling dashboard traffic/audit data..."
TRAFFIC_JSON="$(curl -fsS -H "Authorization: Bearer ${TOKEN}" "http://127.0.0.1:${DASHBOARD_PORT}/api/traffic?mode=traffic&channel=HOST-GUARD&session=hg-s1&page=1&page_size=100")"
AUDITS_JSON="$(curl -fsS -H "Authorization: Bearer ${TOKEN}" "http://127.0.0.1:${DASHBOARD_PORT}/api/audits?mode=timeline&channel=HOST-GUARD&session=hg-s1&page=1&page_size=100")"
DENY_FILTER_JSON="$(curl -fsS -H "Authorization: Bearer ${TOKEN}" "http://127.0.0.1:${DASHBOARD_PORT}/api/traffic?mode=traffic&request_id=hg-deny-1&page=1&page_size=20")"
VERIFY_JSON="$(curl -fsS -H "Authorization: Bearer ${TOKEN}" "http://127.0.0.1:${DASHBOARD_PORT}/api/audits/verify?limit=200")"

echo "[6/8] Verifying core fields and filter behavior..."
if ! grep -q '"request_id":"hg-allow-1"' <<<"${TRAFFIC_JSON}" || ! grep -q '"request_id":"hg-deny-1"' <<<"${TRAFFIC_JSON}"; then
  KEEP_TMP=1
  echo "FAIL: traffic logs missing host-guard request ids"
  echo "${TRAFFIC_JSON}"
  exit 1
fi
if ! grep -q '"channel":"HOST-GUARD"' <<<"${TRAFFIC_JSON}"; then
  KEEP_TMP=1
  echo "FAIL: traffic logs missing HOST-GUARD channel"
  echo "${TRAFFIC_JSON}"
  exit 1
fi
if ! grep -q '"decision":"DENY"' <<<"${AUDITS_JSON}"; then
  KEEP_TMP=1
  echo "FAIL: audit timeline missing deny decision for host-guard"
  echo "${AUDITS_JSON}"
  exit 1
fi
if ! grep -q '"action":"EXEC"' <<<"${TRAFFIC_JSON}"; then
  KEEP_TMP=1
  echo "FAIL: traffic logs missing action field"
  echo "${TRAFFIC_JSON}"
  exit 1
fi
if ! grep -q '"repo":"' <<<"${TRAFFIC_JSON}"; then
  KEEP_TMP=1
  echo "FAIL: traffic logs missing repo field"
  echo "${TRAFFIC_JSON}"
  exit 1
fi
if ! grep -q '"request_id":"hg-deny-1"' <<<"${DENY_FILTER_JSON}" || grep -q '"request_id":"hg-allow-1"' <<<"${DENY_FILTER_JSON}"; then
  KEEP_TMP=1
  echo "FAIL: request_id filter behavior incorrect"
  echo "${DENY_FILTER_JSON}"
  exit 1
fi
if ! grep -q '"ok":true' <<<"${VERIFY_JSON}"; then
  KEEP_TMP=1
  echo "FAIL: audit hash-chain verify failed"
  echo "${VERIFY_JSON}"
  exit 1
fi

echo "[7/8] Verifying response pagination metadata..."
if ! grep -q '"page":1' <<<"${TRAFFIC_JSON}" || ! grep -q '"page_size":100' <<<"${TRAFFIC_JSON}" || ! grep -q '"total":' <<<"${TRAFFIC_JSON}"; then
  KEEP_TMP=1
  echo "FAIL: traffic pagination metadata missing"
  echo "${TRAFFIC_JSON}"
  exit 1
fi
if ! grep -q '"page":1' <<<"${AUDITS_JSON}" || ! grep -q '"page_size":100' <<<"${AUDITS_JSON}" || ! grep -q '"total":' <<<"${AUDITS_JSON}"; then
  KEEP_TMP=1
  echo "FAIL: audits pagination metadata missing"
  echo "${AUDITS_JSON}"
  exit 1
fi

echo "[8/8] PASS"
echo "Dashboard: http://127.0.0.1:${DASHBOARD_PORT}/"
echo "Compatibility access token: ${TOKEN}"
echo "host-guard allow: $(cat "${ALLOW_BODY}")"
echo "host-guard deny: $(cat "${DENY_BODY}")"
echo "api/audits/verify: ${VERIFY_JSON}"

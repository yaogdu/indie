#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
TOKEN="${TOKEN:-indie-dashboard-full-acceptance-token}"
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
LHTTP_PORT="${LHTTP_PORT:-$(reserve_port)}"
WEBHOOK_PORT="${WEBHOOK_PORT:-$(reserve_port)}"

TMP_DIR="$(mktemp -d /tmp/indie-dashboard-full-XXXXXX)"
BIN_DIR="${TMP_DIR}/bin"
CFG_PATH="${TMP_DIR}/indie.yaml"
DB_PATH="${TMP_DIR}/audit.db"
PIPE_PATH="${TMP_DIR}/sidecar.pipe"
STDOUT_LOG="${TMP_DIR}/stdout.log"
STDERR_LOG="${TMP_DIR}/stderr.log"
COOKIE_JAR="${TMP_DIR}/cookie.txt"
LOGIN_HEADERS="${TMP_DIR}/login.headers"
LOGIN_BODY="${TMP_DIR}/login.body"
WEBHOOK_BODY_LOG="${TMP_DIR}/webhook.ndjson"
WEBHOOK_SERVER_PY="${TMP_DIR}/webhook_server.py"
ALLOW_BODY="${TMP_DIR}/allow.body"
DENY_BODY="${TMP_DIR}/deny.body"
APPROVE_PENDING_BODY="${TMP_DIR}/approve_pending.body"
SETTINGS_GET="${TMP_DIR}/settings.get.json"
SETTINGS_RUNTIME_POST="${TMP_DIR}/settings.runtime.post.json"
SETTINGS_RESTART_POST="${TMP_DIR}/settings.restart.post.json"
APPROVALS_JSON="${TMP_DIR}/approvals.json"
APPROVAL_RESOLVE_JSON="${TMP_DIR}/approval.resolve.json"
APPROVAL_HISTORY_JSON="${TMP_DIR}/approval.history.json"
TRAFFIC_JSON="${TMP_DIR}/traffic.json"
AUDITS_JSON="${TMP_DIR}/audits.json"
COST_JSON="${TMP_DIR}/cost.json"
SYSTEM_JSON="${TMP_DIR}/system.json"
OVERVIEW_JSON="${TMP_DIR}/overview.json"
VERIFY_JSON="${TMP_DIR}/verify.json"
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
  if [[ -n "${WEBHOOK_PID:-}" ]]; then
    kill "${WEBHOOK_PID}" >/dev/null 2>&1 || true
    wait "${WEBHOOK_PID}" >/dev/null 2>&1 || true
  fi
  if [[ -n "${APPROVE_CURL_PID:-}" ]]; then
    kill "${APPROVE_CURL_PID}" >/dev/null 2>&1 || true
    wait "${APPROVE_CURL_PID}" >/dev/null 2>&1 || true
  fi
  if [[ "${KEEP_TMP}" != "1" ]]; then
    rm -rf "${TMP_DIR}"
  fi
}
trap cleanup EXIT

echo "[1/12] Building binaries..."
(
  cd "${ROOT_DIR}"
  export GOCACHE="${GOCACHE}"
  go build -o "${BIN_DIR}/indie" ./cmd/indie
  go build -o "${BIN_DIR}/demo-mcp" ./cmd/demo-mcp
)

cat >"${WEBHOOK_SERVER_PY}" <<'PY'
import sys
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

port = int(sys.argv[1])
out_path = sys.argv[2]

class Handler(BaseHTTPRequestHandler):
    def log_message(self, *args):
        return

    def do_POST(self):
        length = int(self.headers.get("Content-Length", "0"))
        body = self.rfile.read(length).decode("utf-8", errors="replace")
        with open(out_path, "a", encoding="utf-8") as f:
            f.write(body + "\n")
        self.send_response(200)
        self.end_headers()
        self.wfile.write(b"ok")

ThreadingHTTPServer(("127.0.0.1", port), Handler).serve_forever()
PY

echo "[2/12] Starting local webhook receiver (:${WEBHOOK_PORT})..."
python "${WEBHOOK_SERVER_PY}" "${WEBHOOK_PORT}" "${WEBHOOK_BODY_LOG}" >/dev/null 2>&1 &
WEBHOOK_PID=$!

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
    enabled: true
    listen: 127.0.0.1:${LHTTP_PORT}
    fail_strategy: fail_closed
    max_body_bytes: 2097152
  c_https:
    enabled: false
    listen: ""
    fail_strategy: fail_closed

host_guard:
  enabled: false
  listen: 127.0.0.1:17782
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
  timeout_seconds: 8
  webhook_url: "http://127.0.0.1:${WEBHOOK_PORT}/approval"
  webhook_timeout_seconds: 2

cost:
  enabled: true
  task_budget_usd: 10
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

echo "[3/12] Starting indie sidecar (dashboard :${DASHBOARD_PORT}, l-http :${LHTTP_PORT})..."
"${BIN_DIR}/indie" exec --config "${CFG_PATH}" -- "${BIN_DIR}/demo-mcp" <"${PIPE_PATH}" >"${STDOUT_LOG}" 2>"${STDERR_LOG}" &
SIDECAR_PID=$!
exec 3>"${PIPE_PATH}"
PIPE_FD_OPENED=1

echo "[4/12] Waiting for readiness..."
for _ in $(seq 1 50); do
  if curl -fsS -H "Authorization: Bearer ${TOKEN}" "http://127.0.0.1:${DASHBOARD_PORT}/readyz" >/dev/null \
    && curl -fsS "http://127.0.0.1:${LHTTP_PORT}/healthz" >/dev/null; then
    break
  fi
  sleep 0.2
done
if ! curl -fsS -H "Authorization: Bearer ${TOKEN}" "http://127.0.0.1:${DASHBOARD_PORT}/readyz" >/dev/null; then
  KEEP_TMP=1
  echo "FAIL: dashboard not ready on :${DASHBOARD_PORT}"
  cat "${STDERR_LOG}" || true
  exit 1
fi
if ! curl -fsS "http://127.0.0.1:${LHTTP_PORT}/healthz" >/dev/null; then
  KEEP_TMP=1
  echo "FAIL: l-http not ready on :${LHTTP_PORT}"
  cat "${STDERR_LOG}" || true
  exit 1
fi

echo "[5/12] Validating dashboard token login + cookie flow..."
LOGIN_STATUS="$(
  curl -sS -D "${LOGIN_HEADERS}" -o "${LOGIN_BODY}" -w "%{http_code}" \
    -X POST "http://127.0.0.1:${DASHBOARD_PORT}/api/auth/login" \
    -H "Content-Type: application/json" \
    -c "${COOKIE_JAR}" \
    --data "{\"token\":\"${TOKEN}\"}"
)"
if [[ "${LOGIN_STATUS}" != "200" ]]; then
  KEEP_TMP=1
  echo "FAIL: login expected 200, got ${LOGIN_STATUS}"
  cat "${LOGIN_BODY}" || true
  exit 1
fi
if ! grep -qi '^set-cookie:' "${LOGIN_HEADERS}"; then
  KEEP_TMP=1
  echo "FAIL: login response missing Set-Cookie"
  cat "${LOGIN_HEADERS}" || true
  exit 1
fi
curl -fsS -b "${COOKIE_JAR}" "http://127.0.0.1:${DASHBOARD_PORT}/api/overview" >"${OVERVIEW_JSON}"
python - "${OVERVIEW_JSON}" <<'PY'
import json, sys
data = json.load(open(sys.argv[1], "r", encoding="utf-8"))
for key in ("metrics", "cost", "semantic", "audits", "approvals", "approvals_history"):
    if key not in data:
        raise SystemExit(f"overview missing key: {key}")
PY

echo "[6/12] Verifying settings read/save (hot + restart-required)..."
curl -fsS -b "${COOKIE_JAR}" "http://127.0.0.1:${DASHBOARD_PORT}/api/settings" >"${SETTINGS_GET}"
python - "${SETTINGS_GET}" <<'PY'
import json, sys
data = json.load(open(sys.argv[1], "r", encoding="utf-8"))
runtime = data.get("runtime_mutable", [])
if "approval.timeout_seconds" not in runtime:
    raise SystemExit("settings.runtime_mutable missing approval.timeout_seconds")
PY

RUNTIME_STATUS="$(
  curl -sS -o "${SETTINGS_RUNTIME_POST}" -w "%{http_code}" \
    -X POST "http://127.0.0.1:${DASHBOARD_PORT}/api/settings" \
    -H "Content-Type: application/json" \
    -b "${COOKIE_JAR}" \
    --data '{"changes":{"approval.timeout_seconds":9}}'
)"
if [[ "${RUNTIME_STATUS}" != "200" ]]; then
  KEEP_TMP=1
  echo "FAIL: runtime settings update expected 200, got ${RUNTIME_STATUS}"
  cat "${SETTINGS_RUNTIME_POST}" || true
  exit 1
fi
python - "${SETTINGS_RUNTIME_POST}" <<'PY'
import json, sys
data = json.load(open(sys.argv[1], "r", encoding="utf-8"))
applied = data.get("applied_runtime_fields", [])
if "approval.timeout_seconds" not in applied:
    raise SystemExit("approval.timeout_seconds not in applied_runtime_fields")
PY

RESTART_STATUS="$(
  curl -sS -o "${SETTINGS_RESTART_POST}" -w "%{http_code}" \
    -X POST "http://127.0.0.1:${DASHBOARD_PORT}/api/settings" \
    -H "Content-Type: application/json" \
    -b "${COOKIE_JAR}" \
    --data '{"changes":{"channels.l_http.listen":"127.0.0.1:19999"}}'
)"
if [[ "${RESTART_STATUS}" != "200" ]]; then
  KEEP_TMP=1
  echo "FAIL: restart-required settings update expected 200, got ${RESTART_STATUS}"
  cat "${SETTINGS_RESTART_POST}" || true
  exit 1
fi
python - "${SETTINGS_RESTART_POST}" <<'PY'
import json, sys
data = json.load(open(sys.argv[1], "r", encoding="utf-8"))
restart = data.get("restart_required_fields") or []
if "channels.l_http.listen" not in restart:
    raise SystemExit("channels.l_http.listen not in restart_required_fields")
PY

echo "[7/12] Sending L-HTTP ALLOW + DENY requests (with provider/api-key)..."
ALLOW_PAYLOAD='{"request_id":"dash-cost-1","session_id":"dash-cost-s1","tool_name":"read_file","method":"tools/call","model":"gpt-5.3-codex","usage":{"input_tokens":120,"output_tokens":80},"arguments":{"path":"./README.md"}}'
DENY_PAYLOAD='{"request_id":"dash-deny-1","session_id":"dash-deny-s1","tool_name":"shell_exec","method":"tools/call","model":"gpt-5.3-codex","usage":{"input_tokens":90,"output_tokens":10},"arguments":{"cmd":"rm -rf /tmp/indie-dashboard-full-test"}}'
ALLOW_STATUS="$(
  curl -sS -o "${ALLOW_BODY}" -w "%{http_code}" \
    -X POST "http://127.0.0.1:${LHTTP_PORT}/v1/tools/call" \
    -H "Content-Type: application/json" \
    -H "X-LLM-Provider: openai" \
    -H "Authorization: Bearer sk-openai-automation-full" \
    --data "${ALLOW_PAYLOAD}"
)"
DENY_STATUS="$(
  curl -sS -o "${DENY_BODY}" -w "%{http_code}" \
    -X POST "http://127.0.0.1:${LHTTP_PORT}/v1/tools/call" \
    -H "Content-Type: application/json" \
    -H "X-LLM-Provider: openai" \
    -H "Authorization: Bearer sk-openai-automation-full" \
    --data "${DENY_PAYLOAD}"
)"
if [[ "${ALLOW_STATUS}" != "200" ]]; then
  KEEP_TMP=1
  echo "FAIL: ALLOW request expected 200, got ${ALLOW_STATUS}"
  cat "${ALLOW_BODY}" || true
  exit 1
fi
if [[ "${DENY_STATUS}" != "403" ]]; then
  KEEP_TMP=1
  echo "FAIL: DENY request expected 403, got ${DENY_STATUS}"
  cat "${DENY_BODY}" || true
  exit 1
fi
python - "${ALLOW_BODY}" "${DENY_BODY}" <<'PY'
import json, sys
allow = json.load(open(sys.argv[1], "r", encoding="utf-8"))
deny = json.load(open(sys.argv[2], "r", encoding="utf-8"))
if str(allow.get("decision", "")).upper() != "ALLOW":
    raise SystemExit(f"allow response decision mismatch: {allow}")
if str(deny.get("decision", "")).upper() != "DENY":
    raise SystemExit(f"deny response decision mismatch: {deny}")
PY

echo "[8/12] Triggering APPROVE flow and resolving via dashboard API..."
APPROVE_PAYLOAD='{"request_id":"dash-appr-1","session_id":"dash-appr-s1","tool_name":"shell_exec","method":"tools/call","model":"gpt-5.3-codex","usage":{"input_tokens":50,"output_tokens":20},"arguments":{"cmd":"echo approve-me"}}'
curl -sS -o "${APPROVE_PENDING_BODY}" -w "%{http_code}" \
  -X POST "http://127.0.0.1:${LHTTP_PORT}/v1/tools/call" \
  -H "Content-Type: application/json" \
  -H "X-LLM-Provider: openai" \
  -H "Authorization: Bearer sk-openai-automation-full" \
  --data "${APPROVE_PAYLOAD}" >"${TMP_DIR}/approve.pending.status" &
APPROVE_CURL_PID=$!

APPROVAL_NONCE=""
for _ in $(seq 1 40); do
  curl -fsS -b "${COOKIE_JAR}" "http://127.0.0.1:${DASHBOARD_PORT}/api/approvals?limit=100" >"${APPROVALS_JSON}"
  APPROVAL_NONCE="$(
    python - "${APPROVALS_JSON}" <<'PY'
import json, sys
data = json.load(open(sys.argv[1], "r", encoding="utf-8"))
for item in data.get("items", []):
    if item.get("request_id") == "dash-appr-1":
        print(str(item.get("nonce", "")).strip())
        break
PY
  )"
  if [[ -n "${APPROVAL_NONCE}" ]]; then
    break
  fi
  sleep 0.2
done
if [[ -z "${APPROVAL_NONCE}" ]]; then
  KEEP_TMP=1
  echo "FAIL: pending approval dash-appr-1 not observed"
  cat "${APPROVALS_JSON}" || true
  exit 1
fi

RESOLVE_STATUS="$(
  curl -sS -o "${APPROVAL_RESOLVE_JSON}" -w "%{http_code}" \
    -X POST "http://127.0.0.1:${DASHBOARD_PORT}/api/approvals/resolve" \
    -H "Content-Type: application/json" \
    -b "${COOKIE_JAR}" \
    --data "{\"request_id\":\"dash-appr-1\",\"nonce\":\"${APPROVAL_NONCE}\",\"decision\":\"ALLOW\"}"
)"
if [[ "${RESOLVE_STATUS}" != "200" ]]; then
  KEEP_TMP=1
  echo "FAIL: approval resolve expected 200, got ${RESOLVE_STATUS}"
  cat "${APPROVAL_RESOLVE_JSON}" || true
  exit 1
fi

wait "${APPROVE_CURL_PID}"
unset APPROVE_CURL_PID
APPROVE_STATUS="$(cat "${TMP_DIR}/approve.pending.status")"
if [[ "${APPROVE_STATUS}" != "200" ]]; then
  KEEP_TMP=1
  echo "FAIL: pending L-HTTP request did not complete with 200 after resolve, got ${APPROVE_STATUS}"
  cat "${APPROVE_PENDING_BODY}" || true
  exit 1
fi
python - "${APPROVE_PENDING_BODY}" <<'PY'
import json, sys
data = json.load(open(sys.argv[1], "r", encoding="utf-8"))
if str(data.get("decision", "")).upper() != "ALLOW":
    raise SystemExit(f"resolved approval did not return ALLOW: {data}")
PY

echo "[9/12] Verifying approval webhook callback was delivered..."
for _ in $(seq 1 30); do
  if [[ -f "${WEBHOOK_BODY_LOG}" ]] && grep -q "dash-appr-1" "${WEBHOOK_BODY_LOG}"; then
    break
  fi
  sleep 0.2
done
if [[ ! -f "${WEBHOOK_BODY_LOG}" ]] || ! grep -q "dash-appr-1" "${WEBHOOK_BODY_LOG}"; then
  KEEP_TMP=1
  echo "FAIL: approval webhook callback not observed for dash-appr-1"
  [[ -f "${WEBHOOK_BODY_LOG}" ]] && cat "${WEBHOOK_BODY_LOG}" || true
  exit 1
fi

echo "[10/12] Validating traffic/audit/approval-history/cost/system endpoints..."
curl -fsS -b "${COOKIE_JAR}" "http://127.0.0.1:${DASHBOARD_PORT}/api/traffic?mode=traffic&channel=L-HTTP&page=1&page_size=100" >"${TRAFFIC_JSON}"
curl -fsS -b "${COOKIE_JAR}" "http://127.0.0.1:${DASHBOARD_PORT}/api/audits?mode=timeline&channel=L-HTTP&page=1&page_size=100" >"${AUDITS_JSON}"
curl -fsS -b "${COOKIE_JAR}" "http://127.0.0.1:${DASHBOARD_PORT}/api/approvals/history?status=APPROVED&limit=100" >"${APPROVAL_HISTORY_JSON}"
curl -fsS -b "${COOKIE_JAR}" "http://127.0.0.1:${DASHBOARD_PORT}/api/cost" >"${COST_JSON}"
curl -fsS -b "${COOKIE_JAR}" "http://127.0.0.1:${DASHBOARD_PORT}/api/system" >"${SYSTEM_JSON}"
python - "${TRAFFIC_JSON}" "${AUDITS_JSON}" "${APPROVAL_HISTORY_JSON}" "${COST_JSON}" "${SYSTEM_JSON}" <<'PY'
import json, sys
traffic = json.load(open(sys.argv[1], "r", encoding="utf-8"))
audits = json.load(open(sys.argv[2], "r", encoding="utf-8"))
history = json.load(open(sys.argv[3], "r", encoding="utf-8"))
cost = json.load(open(sys.argv[4], "r", encoding="utf-8"))
system = json.load(open(sys.argv[5], "r", encoding="utf-8"))

items = traffic.get("items", [])
if not items:
    raise SystemExit("traffic items is empty")
if traffic.get("page") != 1 or traffic.get("page_size") != 100 or "total" not in traffic:
    raise SystemExit(f"traffic pagination metadata missing: {traffic}")
by_req = {str(item.get("request_id", "")): item for item in items}
for req in ("dash-cost-1", "dash-deny-1", "dash-appr-1"):
    if req not in by_req:
        raise SystemExit(f"traffic missing request id: {req}")

cost_item = by_req["dash-cost-1"]
if str(cost_item.get("protocol", "")).strip().lower() != "openai_compatible":
    raise SystemExit(f"dash-cost-1 protocol mismatch: {cost_item}")
if str(cost_item.get("provider", "")).strip().lower() != "openai":
    raise SystemExit(f"dash-cost-1 provider mismatch: {cost_item}")
if not str(cost_item.get("api_key", "")).strip():
    raise SystemExit(f"dash-cost-1 api_key should be present: {cost_item}")

audit_items = audits.get("items", [])
if not any(str(it.get("request_id", "")) == "dash-deny-1" and str(it.get("decision", "")).upper() == "DENY" for it in audit_items):
    raise SystemExit("timeline audits missing dash-deny-1 deny event")

history_items = history.get("items", [])
if not any(str(it.get("request_id", "")) == "dash-appr-1" and str(it.get("status", "")).upper() == "APPROVED" for it in history_items):
    raise SystemExit("approval history missing dash-appr-1 APPROVED item")

if not bool(cost.get("enabled", False)):
    raise SystemExit("cost endpoint reports enabled=false")
if int(cost.get("active_sessions", 0)) < 1:
    raise SystemExit(f"cost active_sessions unexpected: {cost}")
if int(cost.get("active_api_keys", 0)) < 1:
    raise SystemExit(f"cost active_api_keys unexpected: {cost}")
if not any(str(it.get("session_id", "")) == "dash-cost-s1" for it in cost.get("sessions", [])):
    raise SystemExit("cost.sessions missing dash-cost-s1")
if not any(str(it.get("api_key", "")).strip() for it in cost.get("api_keys", [])):
    raise SystemExit("cost.api_keys missing observable key")

channels = (system.get("channels") or {})
lhttp = channels.get("l_http") or {}
if bool(lhttp.get("enabled")) is not True:
    raise SystemExit(f"system.channels.l_http.enabled should remain true until restart, got: {lhttp}")
PY

echo "[11/12] Verifying audit chain integrity..."
curl -fsS -b "${COOKIE_JAR}" "http://127.0.0.1:${DASHBOARD_PORT}/api/audits/verify?limit=500" >"${VERIFY_JSON}"
python - "${VERIFY_JSON}" <<'PY'
import json, sys
data = json.load(open(sys.argv[1], "r", encoding="utf-8"))
if not bool(data.get("ok", False)):
    raise SystemExit(f"audit verify failed: {data}")
PY

echo "[12/12] PASS"
echo "Dashboard: http://127.0.0.1:${DASHBOARD_PORT}/"
echo "Compatibility access token: ${TOKEN}"
echo "L-HTTP: http://127.0.0.1:${LHTTP_PORT}/v1/tools/call"
echo "Webhook log: ${WEBHOOK_BODY_LOG}"
echo "api/audits/verify: $(cat "${VERIFY_JSON}")"

#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
KEEP_TMP="${KEEP_TMP:-0}"
GOCACHE="${GOCACHE:-/tmp/indie-go-build-cache}"
TOKEN="${TOKEN:-indie-access-control-compat-token}"

reserve_port() {
  python - <<'PY'
import socket
s = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
s.bind(("127.0.0.1", 0))
print(s.getsockname()[1])
s.close()
PY
}

fail() {
  KEEP_TMP=1
  echo "FAIL: $*" >&2
  echo "--- stderr log ---" >&2
  cat "${STDERR_LOG}" >&2 || true
  echo "--- stdout log ---" >&2
  cat "${STDOUT_LOG}" >&2 || true
  echo "--- tmp kept ---" >&2
  echo "tmp: ${TMP_DIR}" >&2
  exit 1
}

expect_status() {
  local actual="$1"
  local expected="$2"
  local label="$3"
  if [[ "${actual}" != "${expected}" ]]; then
    fail "${label}: expected HTTP ${expected}, got ${actual}"
  fi
}

DASHBOARD_PORT="${DASHBOARD_PORT:-$(reserve_port)}"
TMP_DIR="$(mktemp -d /tmp/indie-access-control-XXXXXX)"
BIN_DIR="${TMP_DIR}/bin"
CFG_PATH="${TMP_DIR}/indie.yaml"
DB_PATH="${TMP_DIR}/runtime.db"
PIPE_PATH="${TMP_DIR}/sidecar.pipe"
STDOUT_LOG="${TMP_DIR}/stdout.log"
STDERR_LOG="${TMP_DIR}/stderr.log"
ADMIN_COOKIE="${TMP_DIR}/admin.cookie"
MEMBER_COOKIE="${TMP_DIR}/member.cookie"
LEGACY_COOKIE="${TMP_DIR}/legacy.cookie"
ADMIN_LOGIN_JSON="${TMP_DIR}/admin.login.json"
ADMIN_ME_JSON="${TMP_DIR}/admin.me.json"
ADMIN_PASSWORD_JSON="${TMP_DIR}/admin.password.json"
ADMIN_RELOGIN_JSON="${TMP_DIR}/admin.relogin.json"
CREATE_USER_JSON="${TMP_DIR}/create.user.json"
RESET_MEMBER_PASSWORD_JSON="${TMP_DIR}/reset.member.password.json"
MEMBER_LOGIN_JSON="${TMP_DIR}/member.login.json"
MEMBER_PASSWORD_JSON="${TMP_DIR}/member.password.json"
MEMBER_RELOGIN_JSON="${TMP_DIR}/member.relogin.json"
MEMBER_CREATE_CRED_JSON="${TMP_DIR}/member.create.credential.json"
ADMIN_CREATE_CRED_JSON="${TMP_DIR}/admin.create.credential.json"
MEMBER_CREDS_JSON="${TMP_DIR}/member.credentials.json"
ADMIN_USERS_JSON="${TMP_DIR}/admin.users.json"
MEMBER_USERS_JSON="${TMP_DIR}/member.users.json"
MEMBER_GOV_PATCH_JSON="${TMP_DIR}/member.gov.patch.json"
ADMIN_GOV_GET_JSON="${TMP_DIR}/admin.gov.get.json"
ADMIN_GOV_PATCH_JSON="${TMP_DIR}/admin.gov.patch.json"
LEGACY_LOGIN_JSON="${TMP_DIR}/legacy.login.json"
LEGACY_ME_JSON="${TMP_DIR}/legacy.me.json"
LEGACY_PASSWORD_JSON="${TMP_DIR}/legacy.password.json"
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

BASE_URL="http://127.0.0.1:${DASHBOARD_PORT}"


echo "[1/11] Building indie binary..."
(
  cd "${ROOT_DIR}"
  export GOCACHE="${GOCACHE}"
  go build -o "${BIN_DIR}/indie" ./cmd/indie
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
  buffer: 256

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
  webhook_url: ""
  webhook_timeout_seconds: 2

cost:
  enabled: false
  task_budget_usd: 10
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
YAML

mkfifo "${PIPE_PATH}"

echo "[2/11] Starting dashboard on :${DASHBOARD_PORT}..."
"${BIN_DIR}/indie" exec --config "${CFG_PATH}" -- /bin/cat <"${PIPE_PATH}" >"${STDOUT_LOG}" 2>"${STDERR_LOG}" &
SIDECAR_PID=$!
exec 3>"${PIPE_PATH}"
PIPE_FD_OPENED=1

echo "[3/11] Waiting for dashboard readiness..."
for _ in $(seq 1 50); do
  if curl -fsS -H "Authorization: Bearer ${TOKEN}" "${BASE_URL}/readyz" >/dev/null 2>&1; then
    break
  fi
  sleep 0.2
done
curl -fsS -H "Authorization: Bearer ${TOKEN}" "${BASE_URL}/readyz" >/dev/null 2>&1 || fail "dashboard not ready on :${DASHBOARD_PORT}"

echo "[4/11] Verifying bootstrap admin login + forced password change..."
ADMIN_LOGIN_STATUS="$(
  curl -sS -o "${ADMIN_LOGIN_JSON}" -w "%{http_code}" \
    -X POST "${BASE_URL}/api/auth/login" \
    -H "Content-Type: application/json" \
    -c "${ADMIN_COOKIE}" \
    --data '{"username":"admin","password":"admin"}'
)"
expect_status "${ADMIN_LOGIN_STATUS}" "200" "bootstrap admin login"
python - "${ADMIN_LOGIN_JSON}" <<'PY'
import json, sys
payload = json.load(open(sys.argv[1], 'r', encoding='utf-8'))
assert payload.get('mode') == 'session', payload
user = payload.get('user') or {}
assert user.get('username') == 'admin', payload
assert user.get('force_password_change') is True, payload
PY

ADMIN_ME_STATUS="$(
  curl -sS -o "${ADMIN_ME_JSON}" -w "%{http_code}" \
    -b "${ADMIN_COOKIE}" \
    "${BASE_URL}/api/auth/me"
)"
expect_status "${ADMIN_ME_STATUS}" "200" "bootstrap auth/me"
python - "${ADMIN_ME_JSON}" <<'PY'
import json, sys
payload = json.load(open(sys.argv[1], 'r', encoding='utf-8'))
assert payload.get('mode') == 'session', payload
assert payload.get('legacy_token') is False, payload
user = payload.get('user') or {}
assert user.get('force_password_change') is True, payload
PY

ADMIN_PASSWORD_STATUS="$(
  curl -sS -o "${ADMIN_PASSWORD_JSON}" -w "%{http_code}" \
    -X POST "${BASE_URL}/api/account/password" \
    -H "Content-Type: application/json" \
    -b "${ADMIN_COOKIE}" \
    --data '{"current_password":"admin","new_password":"admin-reset-001"}'
)"
expect_status "${ADMIN_PASSWORD_STATUS}" "200" "bootstrap password rotation"
python - "${ADMIN_PASSWORD_JSON}" <<'PY'
import json, sys
payload = json.load(open(sys.argv[1], 'r', encoding='utf-8'))
assert payload.get('ok') is True, payload
user = payload.get('user') or {}
assert user.get('force_password_change') is False, payload
PY

ADMIN_RELOGIN_STATUS="$(
  curl -sS -o "${ADMIN_RELOGIN_JSON}" -w "%{http_code}" \
    -X POST "${BASE_URL}/api/auth/login" \
    -H "Content-Type: application/json" \
    -c "${ADMIN_COOKIE}" \
    --data '{"username":"admin","password":"admin-reset-001"}'
)"
expect_status "${ADMIN_RELOGIN_STATUS}" "200" "admin relogin after password rotation"
ADMIN_USER_ID="$(python - "${ADMIN_RELOGIN_JSON}" <<'PY'
import json, sys
payload = json.load(open(sys.argv[1], 'r', encoding='utf-8'))
assert payload.get('mode') == 'session', payload
user = payload.get('user') or {}
assert user.get('force_password_change') is False, payload
print(int(user.get('id') or 0))
PY
)"
[[ "${ADMIN_USER_ID}" != "0" ]] || fail "admin user id missing after relogin"

echo "[5/11] Verifying admin can create and reset member users..."
CREATE_USER_STATUS="$(
  curl -sS -o "${CREATE_USER_JSON}" -w "%{http_code}" \
    -X POST "${BASE_URL}/api/access/users" \
    -H "Content-Type: application/json" \
    -b "${ADMIN_COOKIE}" \
    --data '{"username":"member-a","password":"member-pass-001","role":"member"}'
)"
expect_status "${CREATE_USER_STATUS}" "200" "admin create member user"
MEMBER_USER_ID="$(python - "${CREATE_USER_JSON}" <<'PY'
import json, sys
payload = json.load(open(sys.argv[1], 'r', encoding='utf-8'))
assert payload.get('ok') is True, payload
user = payload.get('user') or {}
assert user.get('username') == 'member-a', payload
assert user.get('role') == 'member', payload
assert user.get('force_password_change') is True, payload
print(int(user.get('id') or 0))
PY
)"
[[ "${MEMBER_USER_ID}" != "0" ]] || fail "member user id missing after create"

RESET_MEMBER_PASSWORD_STATUS="$(
  curl -sS -o "${RESET_MEMBER_PASSWORD_JSON}" -w "%{http_code}" \
    -X POST "${BASE_URL}/api/access/users/password" \
    -H "Content-Type: application/json" \
    -b "${ADMIN_COOKIE}" \
    --data '{"user_id":'"${MEMBER_USER_ID}"',"new_password":"member-pass-002","force_password_change":true}'
)"
expect_status "${RESET_MEMBER_PASSWORD_STATUS}" "200" "admin reset member password"
python - "${RESET_MEMBER_PASSWORD_JSON}" <<'PY'
import json, sys
payload = json.load(open(sys.argv[1], 'r', encoding='utf-8'))
assert payload.get('ok') is True, payload
user = payload.get('user') or {}
assert user.get('force_password_change') is True, payload
PY

echo "[6/11] Verifying member self-service password flow..."
MEMBER_LOGIN_STATUS="$(
  curl -sS -o "${MEMBER_LOGIN_JSON}" -w "%{http_code}" \
    -X POST "${BASE_URL}/api/auth/login" \
    -H "Content-Type: application/json" \
    -c "${MEMBER_COOKIE}" \
    --data '{"username":"member-a","password":"member-pass-002"}'
)"
expect_status "${MEMBER_LOGIN_STATUS}" "200" "member login with reset password"
python - "${MEMBER_LOGIN_JSON}" <<'PY'
import json, sys
payload = json.load(open(sys.argv[1], 'r', encoding='utf-8'))
assert payload.get('mode') == 'session', payload
user = payload.get('user') or {}
assert user.get('role') == 'member', payload
assert user.get('force_password_change') is True, payload
PY

MEMBER_PASSWORD_STATUS="$(
  curl -sS -o "${MEMBER_PASSWORD_JSON}" -w "%{http_code}" \
    -X POST "${BASE_URL}/api/account/password" \
    -H "Content-Type: application/json" \
    -b "${MEMBER_COOKIE}" \
    --data '{"current_password":"member-pass-002","new_password":"member-pass-003"}'
)"
expect_status "${MEMBER_PASSWORD_STATUS}" "200" "member own password rotation"
python - "${MEMBER_PASSWORD_JSON}" <<'PY'
import json, sys
payload = json.load(open(sys.argv[1], 'r', encoding='utf-8'))
assert payload.get('ok') is True, payload
user = payload.get('user') or {}
assert user.get('force_password_change') is False, payload
PY

MEMBER_RELOGIN_STATUS="$(
  curl -sS -o "${MEMBER_RELOGIN_JSON}" -w "%{http_code}" \
    -X POST "${BASE_URL}/api/auth/login" \
    -H "Content-Type: application/json" \
    -c "${MEMBER_COOKIE}" \
    --data '{"username":"member-a","password":"member-pass-003"}'
)"
expect_status "${MEMBER_RELOGIN_STATUS}" "200" "member relogin after self password rotation"
python - "${MEMBER_RELOGIN_JSON}" <<'PY'
import json, sys
payload = json.load(open(sys.argv[1], 'r', encoding='utf-8'))
assert payload.get('mode') == 'session', payload
user = payload.get('user') or {}
assert user.get('force_password_change') is False, payload
PY

echo "[7/11] Verifying credential ownership boundaries..."
MEMBER_CREATE_CRED_STATUS="$(
  curl -sS -o "${MEMBER_CREATE_CRED_JSON}" -w "%{http_code}" \
    -X POST "${BASE_URL}/api/access/credentials" \
    -H "Content-Type: application/json" \
    -b "${MEMBER_COOKIE}" \
    --data '{"owner_user_id":999,"label":"member-openai","kind":"api_key","provider":"openai","profile_id":"openai-member","secret":"sk-member-1234567890"}'
)"
expect_status "${MEMBER_CREATE_CRED_STATUS}" "200" "member create credential"
python - "${MEMBER_CREATE_CRED_JSON}" "${MEMBER_USER_ID}" <<'PY'
import json, sys
payload = json.load(open(sys.argv[1], 'r', encoding='utf-8'))
expected_owner = int(sys.argv[2])
assert payload.get('ok') is True, payload
credential = payload.get('credential') or {}
assert int(credential.get('owner_user_id') or 0) == expected_owner, payload
assert credential.get('provider') == 'openai', payload
PY

ADMIN_CREATE_CRED_STATUS="$(
  curl -sS -o "${ADMIN_CREATE_CRED_JSON}" -w "%{http_code}" \
    -X POST "${BASE_URL}/api/access/credentials" \
    -H "Content-Type: application/json" \
    -b "${ADMIN_COOKIE}" \
    --data '{"owner_user_id":'"${ADMIN_USER_ID}"',"label":"admin-openai","kind":"api_key","provider":"openai","profile_id":"openai-admin","secret":"sk-admin-1234567890"}'
)"
expect_status "${ADMIN_CREATE_CRED_STATUS}" "200" "admin create credential"

MEMBER_CREDS_STATUS="$(
  curl -sS -o "${MEMBER_CREDS_JSON}" -w "%{http_code}" \
    -b "${MEMBER_COOKIE}" \
    "${BASE_URL}/api/access/credentials"
)"
expect_status "${MEMBER_CREDS_STATUS}" "200" "member credential list"
python - "${MEMBER_CREDS_JSON}" "${MEMBER_USER_ID}" <<'PY'
import json, sys
payload = json.load(open(sys.argv[1], 'r', encoding='utf-8'))
expected_owner = int(sys.argv[2])
items = payload.get('items') or []
assert len(items) == 1, payload
item = items[0]
assert int(item.get('owner_user_id') or 0) == expected_owner, payload
assert item.get('label') == 'member-openai', payload
PY

echo "[8/11] Verifying admin/member visibility and governance boundaries..."
MEMBER_USERS_STATUS="$(
  curl -sS -o "${MEMBER_USERS_JSON}" -w "%{http_code}" \
    -b "${MEMBER_COOKIE}" \
    "${BASE_URL}/api/access/users"
)"
expect_status "${MEMBER_USERS_STATUS}" "403" "member users list forbidden"
python - "${MEMBER_USERS_JSON}" <<'PY'
import json, sys
payload = json.load(open(sys.argv[1], 'r', encoding='utf-8'))
assert 'forbidden' in str(payload.get('error', '')).lower(), payload
PY

MEMBER_GOV_PATCH_STATUS="$(
  curl -sS -o "${MEMBER_GOV_PATCH_JSON}" -w "%{http_code}" \
    -X PATCH "${BASE_URL}/api/access/governance" \
    -H "Content-Type: application/json" \
    -b "${MEMBER_COOKIE}" \
    --data '{"document":{"deployment_intent":"shared_gateway","admission_mode":"registered_only","unknown_credential_policy":"reject"}}'
)"
expect_status "${MEMBER_GOV_PATCH_STATUS}" "403" "member governance patch forbidden"
python - "${MEMBER_GOV_PATCH_JSON}" <<'PY'
import json, sys
payload = json.load(open(sys.argv[1], 'r', encoding='utf-8'))
assert 'forbidden' in str(payload.get('error', '')).lower(), payload
PY

ADMIN_USERS_STATUS="$(
  curl -sS -o "${ADMIN_USERS_JSON}" -w "%{http_code}" \
    -b "${ADMIN_COOKIE}" \
    "${BASE_URL}/api/access/users"
)"
expect_status "${ADMIN_USERS_STATUS}" "200" "admin users list"
python - "${ADMIN_USERS_JSON}" <<'PY'
import json, sys
payload = json.load(open(sys.argv[1], 'r', encoding='utf-8'))
items = payload.get('items') or []
assert len(items) >= 2, payload
names = {item.get('username') for item in items}
assert {'admin', 'member-a'}.issubset(names), payload
PY

ADMIN_GOV_GET_STATUS="$(
  curl -sS -o "${ADMIN_GOV_GET_JSON}" -w "%{http_code}" \
    -b "${ADMIN_COOKIE}" \
    "${BASE_URL}/api/access/governance"
)"
expect_status "${ADMIN_GOV_GET_STATUS}" "200" "admin governance get"
python - "${ADMIN_GOV_GET_JSON}" <<'PY'
import json, sys
payload = json.load(open(sys.argv[1], 'r', encoding='utf-8'))
doc = payload.get('document') or {}
assert doc.get('deployment_intent') == 'workstation', payload
assert doc.get('admission_mode') == 'allow_all', payload
assert doc.get('unknown_credential_policy') == 'observe', payload
PY

ADMIN_GOV_PATCH_STATUS="$(
  curl -sS -o "${ADMIN_GOV_PATCH_JSON}" -w "%{http_code}" \
    -X PATCH "${BASE_URL}/api/access/governance" \
    -H "Content-Type: application/json" \
    -b "${ADMIN_COOKIE}" \
    --data '{"document":{"deployment_intent":"shared_gateway","admission_mode":"registered_only","unknown_credential_policy":"reject"}}'
)"
expect_status "${ADMIN_GOV_PATCH_STATUS}" "200" "admin governance patch"
python - "${ADMIN_GOV_PATCH_JSON}" <<'PY'
import json, sys
payload = json.load(open(sys.argv[1], 'r', encoding='utf-8'))
doc = payload.get('document') or {}
assert payload.get('ok') is True, payload
assert doc.get('deployment_intent') == 'shared_gateway', payload
assert doc.get('admission_mode') == 'registered_only', payload
assert doc.get('unknown_credential_policy') == 'reject', payload
PY

echo "[9/11] Verifying legacy token compatibility fallback..."
LEGACY_LOGIN_STATUS="$(
  curl -sS -o "${LEGACY_LOGIN_JSON}" -w "%{http_code}" \
    -X POST "${BASE_URL}/api/auth/login" \
    -H "Content-Type: application/json" \
    -c "${LEGACY_COOKIE}" \
    --data '{"token":"'"${TOKEN}"'"}'
)"
expect_status "${LEGACY_LOGIN_STATUS}" "200" "legacy token login"
python - "${LEGACY_LOGIN_JSON}" <<'PY'
import json, sys
payload = json.load(open(sys.argv[1], 'r', encoding='utf-8'))
assert payload.get('mode') == 'token', payload
PY

LEGACY_ME_STATUS="$(
  curl -sS -o "${LEGACY_ME_JSON}" -w "%{http_code}" \
    -b "${LEGACY_COOKIE}" \
    "${BASE_URL}/api/auth/me"
)"
expect_status "${LEGACY_ME_STATUS}" "200" "legacy token auth/me"
python - "${LEGACY_ME_JSON}" <<'PY'
import json, sys
payload = json.load(open(sys.argv[1], 'r', encoding='utf-8'))
assert payload.get('mode') == 'token', payload
assert payload.get('legacy_token') is True, payload
user = payload.get('user') or {}
assert user.get('username') == 'legacy-token', payload
assert user.get('role') == 'admin', payload
PY

LEGACY_PASSWORD_STATUS="$(
  curl -sS -o "${LEGACY_PASSWORD_JSON}" -w "%{http_code}" \
    -X POST "${BASE_URL}/api/account/password" \
    -H "Content-Type: application/json" \
    -b "${LEGACY_COOKIE}" \
    --data '{"current_password":"ignored","new_password":"ignored-too"}'
)"
expect_status "${LEGACY_PASSWORD_STATUS}" "400" "legacy token password change blocked"
python - "${LEGACY_PASSWORD_JSON}" <<'PY'
import json, sys
payload = json.load(open(sys.argv[1], 'r', encoding='utf-8'))
assert 'legacy token sessions cannot change account password' in str(payload.get('error', '')).lower(), payload
PY

echo "[10/11] Verifying session logout clears access..."
LOGOUT_STATUS="$(
  curl -sS -o /dev/null -w "%{http_code}" \
    -X POST "${BASE_URL}/api/auth/logout" \
    -b "${MEMBER_COOKIE}" \
    -c "${MEMBER_COOKIE}"
)"
expect_status "${LOGOUT_STATUS}" "200" "member logout"
POST_LOGOUT_ME_STATUS="$(
  curl -sS -o /dev/null -w "%{http_code}" \
    -b "${MEMBER_COOKIE}" \
    "${BASE_URL}/api/auth/me"
)"
expect_status "${POST_LOGOUT_ME_STATUS}" "401" "member auth/me after logout"

echo "[11/11] Access-control walkthrough passed."
if [[ "${KEEP_TMP}" == "1" ]]; then
  echo "tmp: ${TMP_DIR}"
fi

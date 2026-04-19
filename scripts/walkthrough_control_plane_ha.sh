#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
TOKEN="${TOKEN:-cp-ha-acceptance-token}"
KEEP_TMP="${KEEP_TMP:-0}"
GOCACHE="${GOCACHE:-/tmp/indie-go-build-cache}"

reserve_port() {
  python3 - <<'PY'
import socket
s = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
s.bind(("127.0.0.1", 0))
print(s.getsockname()[1])
s.close()
PY
}

CP_A_PORT="${CP_A_PORT:-$(reserve_port)}"
CP_B_PORT="${CP_B_PORT:-$(reserve_port)}"
TMP_DIR="$(mktemp -d /tmp/indie-cp-ha-XXXXXX)"
BIN_DIR="${TMP_DIR}/bin"
CFG_PATH="${TMP_DIR}/control-plane.yaml"
RUNTIME_DB_PATH="${TMP_DIR}/runtime.db"
SHARED_DB_PATH="${TMP_DIR}/shared-state.db"
POLICY_KEY_PATH="${TMP_DIR}/policy_signing_key.json"
PUBLIC_KEYS_PATH="${TMP_DIR}/policy_keys.json"
REDIS_ADDR_FILE="${TMP_DIR}/redis.addr"
REDIS_LOG="${TMP_DIR}/redis.log"
CP_A_LOG="${TMP_DIR}/control-plane-a.log"
CP_B_LOG="${TMP_DIR}/control-plane-b.log"
HA_A_JSON="${TMP_DIR}/ha-a.json"
HA_B_JSON="${TMP_DIR}/ha-b.json"
LEADER_POST_JSON="${TMP_DIR}/leader-post.json"
FOLLOWER_POST_JSON="${TMP_DIR}/follower-post.json"
FAILOVER_HA_JSON="${TMP_DIR}/failover-ha.json"
VERSIONS_JSON="${TMP_DIR}/versions.json"
HTML_PATH="${TMP_DIR}/dashboard.html"
mkdir -p "${BIN_DIR}"

cleanup() {
  set +e
  if [[ -n "${CP_A_PID:-}" ]]; then
    kill "${CP_A_PID}" >/dev/null 2>&1 || true
    wait "${CP_A_PID}" >/dev/null 2>&1 || true
  fi
  if [[ -n "${CP_B_PID:-}" ]]; then
    kill "${CP_B_PID}" >/dev/null 2>&1 || true
    wait "${CP_B_PID}" >/dev/null 2>&1 || true
  fi
  if [[ -n "${REDIS_PID:-}" ]]; then
    kill "${REDIS_PID}" >/dev/null 2>&1 || true
    wait "${REDIS_PID}" >/dev/null 2>&1 || true
  fi
  if [[ "${KEEP_TMP}" != "1" ]]; then
    rm -rf "${TMP_DIR}"
  fi
}
trap cleanup EXIT

fail() {
  KEEP_TMP=1
  echo "FAIL: $1" >&2
  echo "--- redis log ---" >&2
  cat "${REDIS_LOG}" >&2 || true
  echo "--- control-plane-a log ---" >&2
  cat "${CP_A_LOG}" >&2 || true
  echo "--- control-plane-b log ---" >&2
  cat "${CP_B_LOG}" >&2 || true
  echo "--- tmp kept ---" >&2
  echo "tmp: ${TMP_DIR}" >&2
  exit 1
}

api_get() {
  local port="$1"
  local path="$2"
  curl -fsS -H "Authorization: Bearer ${TOKEN}" "http://127.0.0.1:${port}${path}"
}

wait_ready() {
  local port="$1"
  for _ in $(seq 1 80); do
    if curl -fsS -H "Authorization: Bearer ${TOKEN}" "http://127.0.0.1:${port}/readyz" >/dev/null; then
      return 0
    fi
    sleep 0.25
  done
  return 1
}

search_file() {
  local pattern="$1"
  local path="$2"
  grep -Eq -- "$pattern" "$path"
}

echo "[1/10] Building binaries..."
(
  cd "${ROOT_DIR}"
  export GOCACHE="${GOCACHE}"
  go build -o "${BIN_DIR}/control-plane" ./cmd/control-plane
  go build -o "${BIN_DIR}/miniredis-helper" ./cmd/miniredis-helper
)

echo "[2/10] Starting embedded Redis coordinator..."
"${BIN_DIR}/miniredis-helper" --addr-file "${REDIS_ADDR_FILE}" --fast-forward-step 5s >"${REDIS_LOG}" 2>&1 &
REDIS_PID=$!
for _ in $(seq 1 40); do
  if [[ -s "${REDIS_ADDR_FILE}" ]]; then
    break
  fi
  sleep 0.1
done
if [[ ! -s "${REDIS_ADDR_FILE}" ]]; then
  fail "embedded Redis helper did not report an address"
fi
REDIS_ADDR="$(tr -d '\r\n' < "${REDIS_ADDR_FILE}")"
if [[ -z "${REDIS_ADDR}" ]]; then
  fail "embedded Redis helper returned an empty address"
fi

cat >"${CFG_PATH}" <<YAML
mode: strict
fail_strategy: fail_closed
policy_file: ${ROOT_DIR}/policy.default.yaml

deployment:
  mode: clustered-active-active
  cluster_id: cp-ha-acceptance

storage:
  shared_state:
    driver: sqlite
    sqlite_path: ${SHARED_DB_PATH}
  coordination:
    driver: redis
    redis_url: redis://${REDIS_ADDR}/0
    prefix: indie:cp-ha-acceptance
    lock_ttl_seconds: 3

audit:
  sqlite_path: ${RUNTIME_DB_PATH}
  retention_days: 1
  max_size_gb: 1
  buffer: 256

enterprise:
  enabled: false
  policy:
    public_keys_path: ${PUBLIC_KEYS_PATH}

control_plane:
  access_token: ${TOKEN}
  websocket_path: /ws/control
  audit_ingest_path: /api/v1/audit/ingest
  stale_after_seconds: 5
  ingest_max_batch_records: 100
  publish_ack_timeout_seconds: 5
  policy_signing_key_path: ${POLICY_KEY_PATH}
  policy_signing_kid: cp-ha-initial
YAML

echo "[3/10] Starting control-plane-a on :${CP_A_PORT}..."
INDIE_CONTROL_PLANE_INSTANCE_ID=cp-a "${BIN_DIR}/control-plane" --config "${CFG_PATH}" --listen "127.0.0.1:${CP_A_PORT}" >"${CP_A_LOG}" 2>&1 &
CP_A_PID=$!
wait_ready "${CP_A_PORT}" || fail "control-plane-a did not become ready"

echo "[4/10] Starting control-plane-b on :${CP_B_PORT}..."
INDIE_CONTROL_PLANE_INSTANCE_ID=cp-b "${BIN_DIR}/control-plane" --config "${CFG_PATH}" --listen "127.0.0.1:${CP_B_PORT}" >"${CP_B_LOG}" 2>&1 &
CP_B_PID=$!
wait_ready "${CP_B_PORT}" || fail "control-plane-b did not become ready"

echo "[5/10] Waiting for stable HA topology..."
LEADER_ID=""
for _ in $(seq 1 60); do
  api_get "${CP_A_PORT}" "/api/v1/control-plane/ha" >"${HA_A_JSON}" || true
  api_get "${CP_B_PORT}" "/api/v1/control-plane/ha" >"${HA_B_JSON}" || true
  if LEADER_ID="$(python3 - "${HA_A_JSON}" "${HA_B_JSON}" <<'PY'
import json, sys

def load(path):
    with open(path, 'r', encoding='utf-8') as f:
        return json.load(f)

def leader(payload):
    lid = payload.get('writable_instance_id') or ''
    if lid:
        return lid
    ids = [item.get('instance_id', '') for item in payload.get('instances') or [] if item.get('writable')]
    ids = [x for x in ids if x]
    return ids[0] if len(ids) == 1 else ''

a = load(sys.argv[1])
b = load(sys.argv[2])
la = leader(a)
lb = leader(b)
if a.get('instance_count', 0) < 2 or b.get('instance_count', 0) < 2:
    raise SystemExit(1)
if not la or la != lb:
    raise SystemExit(1)
if (a.get('session_count') or 0) != 0 or (b.get('session_count') or 0) != 0:
    raise SystemExit(1)
print(la)
PY
)"; then
    break
  fi
  sleep 0.25
done
if [[ -z "${LEADER_ID}" ]]; then
  fail "control-plane HA topology did not converge to one visible leader"
fi

if [[ "${LEADER_ID}" == "cp-a" ]]; then
  LEADER_PORT="${CP_A_PORT}"
  LEADER_PID="${CP_A_PID}"
  FOLLOWER_PORT="${CP_B_PORT}"
else
  LEADER_PORT="${CP_B_PORT}"
  LEADER_PID="${CP_B_PID}"
  FOLLOWER_PORT="${CP_A_PORT}"
fi

curl -fsSL "http://127.0.0.1:${LEADER_PORT}/?token=${TOKEN}" >"${HTML_PATH}" || fail "dashboard HTML fetch failed"
if ! search_file "Control HA|data-view=\"ha\"|/api/v1/control-plane/ha" "${HTML_PATH}"; then
  fail "dashboard HTML does not expose the Control HA view"
fi

echo "[6/10] Verifying leader/follower write behavior..."
FOLLOWER_STATUS="$(curl -sS -o "${FOLLOWER_POST_JSON}" -w "%{http_code}" \
  -H "Authorization: Bearer ${TOKEN}" \
  -H "Content-Type: application/json" \
  -X POST \
  --data '{"control_plane.policy_signing_kid":"cp-ha-follower-blocked"}' \
  "http://127.0.0.1:${FOLLOWER_PORT}/api/v1/settings")"
if [[ "${FOLLOWER_STATUS}" != "409" ]]; then
  fail "expected follower write to return 409, got ${FOLLOWER_STATUS}"
fi
python3 - "${FOLLOWER_POST_JSON}" "${LEADER_ID}" <<'PY'
import json, sys
payload = json.load(open(sys.argv[1], 'r', encoding='utf-8'))
leader = sys.argv[2]
if payload.get('writable_instance') != leader:
    raise SystemExit(f"writable_instance mismatch: {payload}")
if 'not the current write leader' not in (payload.get('error') or ''):
    raise SystemExit(f"missing non-leader error: {payload}")
PY

LEADER_STATUS="$(curl -sS -o "${LEADER_POST_JSON}" -w "%{http_code}" \
  -H "Authorization: Bearer ${TOKEN}" \
  -H "Content-Type: application/json" \
  -X POST \
  --data '{"control_plane.policy_signing_kid":"cp-ha-leader-applied"}' \
  "http://127.0.0.1:${LEADER_PORT}/api/v1/settings")"
if [[ "${LEADER_STATUS}" != "200" ]]; then
  fail "expected leader write to return 200, got ${LEADER_STATUS}"
fi
python3 - "${LEADER_POST_JSON}" <<'PY'
import json, sys
payload = json.load(open(sys.argv[1], 'r', encoding='utf-8'))
changed = set(payload.get('changed_fields') or [])
if 'control_plane.policy_signing_kid' not in changed:
    raise SystemExit(f"leader settings write missing changed field: {payload}")
if not payload.get('ok'):
    raise SystemExit(f"leader settings write missing ok=true: {payload}")
PY

echo "[7/10] Terminating current leader and waiting for failover..."
kill "${LEADER_PID}" >/dev/null 2>&1 || true
wait "${LEADER_PID}" >/dev/null 2>&1 || true
kill -USR1 "${REDIS_PID}" >/dev/null 2>&1 || true
if [[ "${LEADER_ID}" == "cp-a" ]]; then
  CP_A_PID=""
  NEW_LEADER_ID="cp-b"
  NEW_LEADER_PORT="${CP_B_PORT}"
else
  CP_B_PID=""
  NEW_LEADER_ID="cp-a"
  NEW_LEADER_PORT="${CP_A_PORT}"
fi

for _ in $(seq 1 60); do
  api_get "${NEW_LEADER_PORT}" "/api/v1/control-plane/ha" >"${FAILOVER_HA_JSON}" || true
  if python3 - "${FAILOVER_HA_JSON}" "${NEW_LEADER_ID}" <<'PY'
import json, sys
payload = json.load(open(sys.argv[1], 'r', encoding='utf-8'))
expected = sys.argv[2]
if not payload.get('writable'):
    raise SystemExit(1)
if payload.get('self_instance_id') != expected:
    raise SystemExit(1)
leader = payload.get('writable_instance_id') or ''
if leader and leader != expected:
    raise SystemExit(1)
print(expected)
PY
  then
    break
  fi
  sleep 0.25
done
python3 - "${FAILOVER_HA_JSON}" "${NEW_LEADER_ID}" <<'PY'
import json, sys
payload = json.load(open(sys.argv[1], 'r', encoding='utf-8'))
expected = sys.argv[2]
if not payload.get('writable'):
    raise SystemExit(f"failover target is still not writable: {payload}")
if payload.get('self_instance_id') != expected:
    raise SystemExit(f"unexpected self_instance_id after failover: {payload}")
PY

echo "[8/10] Verifying new leader accepts writes after failover..."
NEW_LEADER_POST="${TMP_DIR}/new-leader-post.json"
NEW_LEADER_STATUS="$(curl -sS -o "${NEW_LEADER_POST}" -w "%{http_code}" \
  -H "Authorization: Bearer ${TOKEN}" \
  -H "Content-Type: application/json" \
  -X POST \
  --data '{"control_plane.policy_signing_kid":"cp-ha-after-failover"}' \
  "http://127.0.0.1:${NEW_LEADER_PORT}/api/v1/settings")"
if [[ "${NEW_LEADER_STATUS}" != "200" ]]; then
  fail "expected post-failover leader write to return 200, got ${NEW_LEADER_STATUS}"
fi

api_get "${NEW_LEADER_PORT}" "/api/v1/config/versions?limit=10" >"${VERSIONS_JSON}"
python3 - "${VERSIONS_JSON}" <<'PY'
import json, sys
payload = json.load(open(sys.argv[1], 'r', encoding='utf-8'))
items = payload.get('items') or []
if len(items) < 2:
    raise SystemExit(f"expected at least two config versions after HA writes, got: {payload}")
PY

echo "[9/10] Verifying the original leader is no longer ready..."
if curl -fsS -H "Authorization: Bearer ${TOKEN}" "http://127.0.0.1:${LEADER_PORT}/readyz" >/dev/null 2>&1; then
  fail "terminated leader still answers readyz"
fi

echo "[10/10] PASS"
echo "redis_addr: ${REDIS_ADDR}"
echo "initial_leader: ${LEADER_ID}"
echo "post_failover_leader: ${NEW_LEADER_ID}"

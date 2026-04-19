#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
COMPOSE_FILE="${COMPOSE_FILE:-${ROOT_DIR}/deploy/cluster/docker-compose.yaml}"
TOKEN="${TOKEN:-cluster-demo-token}"
KEEP_TMP="${KEEP_TMP:-0}"
SKIP_BUILD="${SKIP_BUILD:-0}"

reserve_port() {
  python3 - <<'PY'
import socket
s = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
s.bind(("127.0.0.1", 0))
print(s.getsockname()[1])
s.close()
PY
}

PROJECT="${PROJECT:-indie-cluster-e2e-$(date +%s)-$RANDOM}"
LB_LHTTP_PORT="${LB_LHTTP_PORT:-$(reserve_port)}"
LB_CHTTPS_PORT="${LB_CHTTPS_PORT:-$(reserve_port)}"
DASH_A_PORT="${DASH_A_PORT:-$(reserve_port)}"
DASH_B_PORT="${DASH_B_PORT:-$(reserve_port)}"
TMP_DIR="$(mktemp -d /tmp/indie-cluster-compose-XXXXXX)"
COMPOSE_LOG="${TMP_DIR}/compose.log"
ALLOW_BODY="${TMP_DIR}/allow.body"
DENY_BODY="${TMP_DIR}/deny.body"
RESP_BODY="${TMP_DIR}/responses.body"
FAILOVER_BODY="${TMP_DIR}/failover.body"
SYSTEM_A_JSON="${TMP_DIR}/system-a.json"
SYSTEM_B_JSON="${TMP_DIR}/system-b.json"
TRAFFIC_A_JSON="${TMP_DIR}/traffic-a.json"
AUDITS_A_JSON="${TMP_DIR}/audits-a.json"
COST_A_JSON="${TMP_DIR}/cost-a.json"
TRAFFIC_B_JSON="${TMP_DIR}/traffic-b.json"
AUDITS_B_JSON="${TMP_DIR}/audits-b.json"
COST_B_JSON="${TMP_DIR}/cost-b.json"
FAILOVER_SYSTEM_JSON="${TMP_DIR}/failover-system.json"
FAILOVER_TRAFFIC_JSON="${TMP_DIR}/failover-traffic.json"

compose() {
  CLUSTER_LHTTP_HOST_PORT="${LB_LHTTP_PORT}" \
  CLUSTER_CHTTPS_HOST_PORT="${LB_CHTTPS_PORT}" \
  CLUSTER_DASH_A_HOST_PORT="${DASH_A_PORT}" \
  CLUSTER_DASH_B_HOST_PORT="${DASH_B_PORT}" \
  docker compose -p "${PROJECT}" -f "${COMPOSE_FILE}" "$@"
}

cleanup() {
  set +e
  compose down -v --remove-orphans >/dev/null 2>&1 || true
  if [[ "${KEEP_TMP}" != "1" ]]; then
    rm -rf "${TMP_DIR}"
  fi
}
trap cleanup EXIT

fail() {
  KEEP_TMP=1
  echo "FAIL: $1" >&2
  compose logs --no-color >"${COMPOSE_LOG}" 2>&1 || true
  echo "--- compose logs ---" >&2
  cat "${COMPOSE_LOG}" >&2 || true
  echo "--- tmp kept ---" >&2
  echo "tmp: ${TMP_DIR}" >&2
  echo "project: ${PROJECT}" >&2
  exit 1
}

wait_url() {
  local url="$1"
  local auth="${2:-}"
  for _ in $(seq 1 120); do
    if [[ -n "${auth}" ]]; then
      if curl -fsS -H "Authorization: Bearer ${auth}" "${url}" >/dev/null 2>&1; then
        return 0
      fi
    else
      if curl -fsS "${url}" >/dev/null 2>&1; then
        return 0
      fi
    fi
    sleep 1
  done
  return 1
}

check_connect_tunnel() {
  local proxy_port="$1"
  local allow_target="$2"
  local allow_host="$3"
  local deny_target="$4"
  local allow_transport="${5:-plain}"
  python3 - "$proxy_port" "$allow_target" "$allow_host" "$deny_target" "$allow_transport" <<'PY'
import socket
import ssl
import sys

proxy_port = int(sys.argv[1])
allow_target = sys.argv[2]
allow_host = sys.argv[3]
deny_target = sys.argv[4]
allow_transport = sys.argv[5].lower()


def read_http_response(sock):
    data = b""
    while b"\r\n\r\n" not in data:
        chunk = sock.recv(4096)
        if not chunk:
            break
        data += chunk
    if b"\r\n\r\n" not in data:
        raise SystemExit(f"incomplete http response from proxy: {data!r}")
    head, body = data.split(b"\r\n\r\n", 1)
    lines = head.decode("latin1", errors="replace").split("\r\n")
    parts = lines[0].split(" ", 2)
    status = int(parts[1]) if len(parts) > 1 else 0
    headers = {}
    for line in lines[1:]:
        if ":" not in line:
            continue
        k, v = line.split(":", 1)
        headers[k.strip().lower()] = v.strip()
    return status, headers, body


def read_status_line(sock):
    data = b""
    while b"\r\n" not in data:
        chunk = sock.recv(4096)
        if not chunk:
            break
        data += chunk
    if b"\r\n" not in data:
        raise SystemExit(f"incomplete tunneled response: {data!r}")
    return data.split(b"\r\n", 1)[0]


def connect_via_proxy(target):
    sock = socket.create_connection(("127.0.0.1", proxy_port), timeout=5)
    req = f"CONNECT / HTTP/1.1\r\nHost: {target}\r\n\r\n".encode()
    sock.sendall(req)
    status, _, body = read_http_response(sock)
    if status != 200:
        sock.close()
        raise SystemExit(f"expected CONNECT 200 for {target}, got {status} body={body!r}")
    return sock


sock = connect_via_proxy(allow_target)
try:
    if allow_transport == "tls":
        server_name = allow_target.split(":", 1)[0]
        context = ssl.create_default_context()
        context.check_hostname = False
        context.verify_mode = ssl.CERT_NONE
        with context.wrap_socket(sock, server_hostname=server_name) as tls_sock:
            tls_sock.sendall((
                f"GET /healthz HTTP/1.1\r\n"
                f"Host: {allow_host}\r\n"
                f"Connection: close\r\n\r\n"
            ).encode())
            status_line = read_status_line(tls_sock)
    else:
        sock.sendall((
            f"GET /healthz HTTP/1.1\r\n"
            f"Host: {allow_host}\r\n"
            f"Connection: close\r\n\r\n"
        ).encode())
        status_line = read_status_line(sock)
finally:
    try:
        sock.close()
    except OSError:
        pass
if b"200" not in status_line:
    raise SystemExit(f"expected tunneled HTTP 200, got {status_line!r}")

with socket.create_connection(("127.0.0.1", proxy_port), timeout=5) as sock:
    req = f"CONNECT / HTTP/1.1\r\nHost: {deny_target}\r\n\r\n".encode()
    sock.sendall(req)
    status, _, body = read_http_response(sock)
    if status != 403:
        raise SystemExit(f"expected CONNECT 403 for {deny_target}, got {status} body={body!r}")
    if b"C_HTTPS_UNKNOWN_EGRESS" not in body:
        raise SystemExit(f"expected unknown egress denial body, got {body!r}")
PY
}

echo "[1/10] Starting cluster compose project ${PROJECT}..."
if [[ "${SKIP_BUILD}" == "1" ]]; then
  compose up -d || fail "docker compose up failed"
else
  compose up -d --build || fail "docker compose up --build failed"
fi

echo "[2/10] Waiting for dashboards and LB L-HTTP to become ready..."
wait_url "http://127.0.0.1:${DASH_A_PORT}/readyz" "${TOKEN}" || fail "worker-a dashboard not ready"
wait_url "http://127.0.0.1:${DASH_B_PORT}/readyz" "${TOKEN}" || fail "worker-b dashboard not ready"
wait_url "http://127.0.0.1:${LB_LHTTP_PORT}/healthz" || fail "lb l-http healthz not ready"

echo "[3/10] Verifying clustered topology on both worker dashboards..."
bash "${ROOT_DIR}/scripts/check_cluster_support.sh" \
  --url "http://127.0.0.1:${DASH_A_PORT}" \
  --token "${TOKEN}" \
  --scope node-local \
  --expect-supported true \
  --require-node-count 2 \
  --max-stale-nodes 0 >/dev/null || fail "worker-a cluster support validation failed"
bash "${ROOT_DIR}/scripts/check_cluster_support.sh" \
  --url "http://127.0.0.1:${DASH_B_PORT}" \
  --token "${TOKEN}" \
  --scope node-local \
  --expect-supported true \
  --require-node-count 2 \
  --max-stale-nodes 0 >/dev/null || fail "worker-b cluster support validation failed"

curl -fsS -H "Authorization: Bearer ${TOKEN}" "http://127.0.0.1:${DASH_A_PORT}/api/system" >"${SYSTEM_A_JSON}"
curl -fsS -H "Authorization: Bearer ${TOKEN}" "http://127.0.0.1:${DASH_B_PORT}/api/system" >"${SYSTEM_B_JSON}"
python3 - "${SYSTEM_A_JSON}" "${SYSTEM_B_JSON}" <<'PY'
import json, sys
for path in sys.argv[1:]:
    payload = json.load(open(path, 'r', encoding='utf-8'))
    support = payload.get('cluster_support') or {}
    ops = payload.get('cluster_operations') or {}
    if not support.get('supported_topology'):
        raise SystemExit(f"unsupported topology: {payload}")
    if int(ops.get('node_count') or 0) < 2:
        raise SystemExit(f"expected node_count>=2: {payload}")
PY

echo "[4/10] Sending clustered traffic through the LB..."
ALLOW_STATUS="$(curl -sS -o "${ALLOW_BODY}" -w "%{http_code}" \
  -X POST "http://127.0.0.1:${LB_LHTTP_PORT}/v1/tools/call" \
  -H 'Content-Type: application/json' \
  -H 'X-API-Key: sk-cluster-openai' \
  -H 'X-Provider: openai' \
  --data '{"request_id":"cluster-cost-1","session_id":"cluster-cost-s1","tool_name":"read_file","method":"tools/call","model":"gpt-5.4","usage":{"input_tokens":120,"output_tokens":40},"arguments":{"path":"./README.md"}}')"
[[ "${ALLOW_STATUS}" == "200" ]] || fail "cluster allow request expected 200, got ${ALLOW_STATUS}"
DENY_STATUS="$(curl -sS -o "${DENY_BODY}" -w "%{http_code}" \
  -X POST "http://127.0.0.1:${LB_LHTTP_PORT}/v1/tools/call" \
  -H 'Content-Type: application/json' \
  -H 'X-API-Key: sk-cluster-openai' \
  -H 'X-Provider: openai' \
  --data '{"request_id":"cluster-deny-1","session_id":"cluster-deny-s1","tool_name":"shell_exec","method":"tools/call","model":"gpt-5.4","usage":{"input_tokens":20,"output_tokens":5},"arguments":{"cmd":"rm -rf /tmp/indie-cluster-compose-test"}}')"
[[ "${DENY_STATUS}" == "403" ]] || fail "cluster deny request expected 403, got ${DENY_STATUS}"
RESP_STATUS="$(curl -sS -o "${RESP_BODY}" -w "%{http_code}" \
  -X POST "http://127.0.0.1:${LB_LHTTP_PORT}/v1/responses" \
  -H 'Content-Type: application/json' \
  -H 'X-Request-ID: cluster-openai-1' \
  -H 'X-Session-ID: cluster-openai-s1' \
  -H 'X-API-Key: sk-cluster-openai' \
  -H 'X-Provider: openai' \
  --data '{"model":"gpt-5.4","input":"hello from docker cluster e2e"}')"
[[ "${RESP_STATUS}" == "200" ]] || fail "cluster responses request expected 200, got ${RESP_STATUS}"

echo "[5/10] Verifying C-HTTPS proxy flow through the LB..."
check_connect_tunnel "${LB_CHTTPS_PORT}" "mock-openai.local:443" "mock-openai.local" "evil.example.com:443" tls || fail "c-https proxy validation failed"

echo "[6/10] Verifying cluster traffic/audit/cost visibility across worker dashboards..."
for _ in $(seq 1 30); do
  curl -fsS -H "Authorization: Bearer ${TOKEN}" "http://127.0.0.1:${DASH_A_PORT}/api/traffic?mode=traffic&page=1&page_size=100" >"${TRAFFIC_A_JSON}" || true
  curl -fsS -H "Authorization: Bearer ${TOKEN}" "http://127.0.0.1:${DASH_A_PORT}/api/audits?mode=timeline&page=1&page_size=100" >"${AUDITS_A_JSON}" || true
  curl -fsS -H "Authorization: Bearer ${TOKEN}" "http://127.0.0.1:${DASH_A_PORT}/api/cost" >"${COST_A_JSON}" || true
  curl -fsS -H "Authorization: Bearer ${TOKEN}" "http://127.0.0.1:${DASH_B_PORT}/api/traffic?mode=traffic&page=1&page_size=100" >"${TRAFFIC_B_JSON}" || true
  curl -fsS -H "Authorization: Bearer ${TOKEN}" "http://127.0.0.1:${DASH_B_PORT}/api/audits?mode=timeline&page=1&page_size=100" >"${AUDITS_B_JSON}" || true
  curl -fsS -H "Authorization: Bearer ${TOKEN}" "http://127.0.0.1:${DASH_B_PORT}/api/cost" >"${COST_B_JSON}" || true
  if python3 - "${TRAFFIC_A_JSON}" "${AUDITS_A_JSON}" "${COST_A_JSON}" "${TRAFFIC_B_JSON}" "${AUDITS_B_JSON}" "${COST_B_JSON}" <<'PY'
import json, sys


def load(path):
    return json.load(open(path, 'r', encoding='utf-8'))


def collect(docs, key):
    items = []
    for doc in docs:
        items.extend(doc.get(key) or [])
    return items

traffic_docs = [load(sys.argv[1]), load(sys.argv[4])]
audit_docs = [load(sys.argv[2]), load(sys.argv[5])]
cost_docs = [load(sys.argv[3]), load(sys.argv[6])]
traffic_items = collect(traffic_docs, 'items')
audit_items = collect(audit_docs, 'items')
all_sessions = collect(cost_docs, 'sessions')
all_api_keys = collect(cost_docs, 'api_keys')
reqs = {str(item.get('request_id', '')) for item in traffic_items}
if not {'cluster-cost-1', 'cluster-deny-1', 'cluster-openai-1'}.issubset(reqs):
    raise SystemExit(1)
if not any(str(item.get('request_id', '')) == 'cluster-deny-1' and str(item.get('decision', '')).upper() == 'DENY' for item in audit_items):
    raise SystemExit(1)
if not any(int(doc.get('active_sessions') or 0) >= 1 for doc in cost_docs):
    raise SystemExit(1)
if not any(str(item.get('session_id', '')) == 'cluster-cost-s1' for item in all_sessions):
    raise SystemExit(1)
if not any(str(item.get('provider', '')).lower() == 'openai' and str(item.get('api_key', '')).strip() for item in all_api_keys):
    raise SystemExit(1)
PY
  then
    break
  fi
  sleep 1
done
python3 - "${TRAFFIC_A_JSON}" "${AUDITS_A_JSON}" "${COST_A_JSON}" "${TRAFFIC_B_JSON}" "${AUDITS_B_JSON}" "${COST_B_JSON}" <<'PY'
import json, sys


def load(path):
    return json.load(open(path, 'r', encoding='utf-8'))


def collect(docs, key):
    items = []
    for doc in docs:
        items.extend(doc.get(key) or [])
    return items

traffic_docs = [load(sys.argv[1]), load(sys.argv[4])]
audit_docs = [load(sys.argv[2]), load(sys.argv[5])]
cost_docs = [load(sys.argv[3]), load(sys.argv[6])]
traffic_items = collect(traffic_docs, 'items')
audit_items = collect(audit_docs, 'items')
all_sessions = collect(cost_docs, 'sessions')
if not traffic_items:
    raise SystemExit(f"traffic empty across worker dashboards: {traffic_docs}")
by_req = {str(item.get('request_id', '')): item for item in traffic_items if str(item.get('request_id', ''))}
for req in ('cluster-cost-1', 'cluster-deny-1', 'cluster-openai-1'):
    if req not in by_req:
        raise SystemExit(f"traffic missing request_id {req}: {traffic_docs}")
openai_item = by_req['cluster-openai-1']
if str(openai_item.get('protocol', '')).strip().lower() != 'openai_compatible':
    raise SystemExit(f"protocol mismatch for cluster-openai-1: {openai_item}")
if str(openai_item.get('provider', '')).strip().lower() != 'openai':
    raise SystemExit(f"provider mismatch for cluster-openai-1: {openai_item}")
if not any(str(item.get('request_id', '')) == 'cluster-deny-1' and str(item.get('decision', '')).upper() == 'DENY' for item in audit_items):
    raise SystemExit(f"audits missing cluster-deny-1 deny: {audit_docs}")
if not any(int(doc.get('active_repos') or 0) >= 1 for doc in cost_docs):
    raise SystemExit(f"expected active_repos >= 1 across worker dashboards: {cost_docs}")
if not any(str(item.get('session_id', '')) == 'cluster-cost-s1' for item in all_sessions):
    raise SystemExit(f"cost.sessions missing cluster-cost-s1 across worker dashboards: {cost_docs}")
PY

echo "[7/10] Simulating worker failover by stopping indie-a..."
compose stop indie-a >/dev/null || fail "failed to stop indie-a"

for _ in $(seq 1 30); do
  if curl -fsS "http://127.0.0.1:${LB_LHTTP_PORT}/healthz" >/dev/null 2>&1; then
    break
  fi
  sleep 1
done

FAILOVER_STATUS=""
for _ in $(seq 1 20); do
  FAILOVER_STATUS="$(curl -sS -o "${FAILOVER_BODY}" -w "%{http_code}" \
    -X POST "http://127.0.0.1:${LB_LHTTP_PORT}/v1/tools/call" \
    -H 'Content-Type: application/json' \
    -H 'X-API-Key: sk-cluster-openai' \
    -H 'X-Provider: openai' \
    --data '{"request_id":"cluster-failover-1","session_id":"cluster-failover-s1","tool_name":"read_file","method":"tools/call","model":"gpt-5.4","usage":{"input_tokens":15,"output_tokens":5},"arguments":{"path":"./README.md"}}')" || true
  if [[ "${FAILOVER_STATUS}" == "200" ]]; then
    break
  fi
  sleep 1
done
[[ "${FAILOVER_STATUS}" == "200" ]] || fail "expected LB request to succeed after indie-a stop, got ${FAILOVER_STATUS}"

echo "[8/10] Verifying surviving node still exposes cluster state and new traffic..."
for _ in $(seq 1 20); do
  curl -fsS -H "Authorization: Bearer ${TOKEN}" "http://127.0.0.1:${DASH_B_PORT}/api/system" >"${FAILOVER_SYSTEM_JSON}" || true
  curl -fsS -H "Authorization: Bearer ${TOKEN}" "http://127.0.0.1:${DASH_B_PORT}/api/traffic?mode=traffic&request_id=cluster-failover-1&page=1&page_size=50" >"${FAILOVER_TRAFFIC_JSON}" || true
  if python3 - "${FAILOVER_SYSTEM_JSON}" "${FAILOVER_TRAFFIC_JSON}" <<'PY'
import json, sys
system = json.load(open(sys.argv[1], 'r', encoding='utf-8'))
traffic = json.load(open(sys.argv[2], 'r', encoding='utf-8'))
ops = system.get('cluster_operations') or {}
if int(ops.get('node_count') or 0) < 1:
    raise SystemExit(1)
items = traffic.get('items') or []
if not any(str(item.get('request_id', '')) == 'cluster-failover-1' and str(item.get('decision', '')).upper() == 'ALLOW' for item in items):
    raise SystemExit(1)
PY
  then
    break
  fi
  sleep 1
done
python3 - "${FAILOVER_SYSTEM_JSON}" "${FAILOVER_TRAFFIC_JSON}" <<'PY'
import json, sys
system = json.load(open(sys.argv[1], 'r', encoding='utf-8'))
traffic = json.load(open(sys.argv[2], 'r', encoding='utf-8'))
ops = system.get('cluster_operations') or {}
if int(ops.get('node_count') or 0) < 1:
    raise SystemExit(f"unexpected failover cluster_operations: {system}")
items = traffic.get('items') or []
if not any(str(item.get('request_id', '')) == 'cluster-failover-1' and str(item.get('decision', '')).upper() == 'ALLOW' for item in items):
    raise SystemExit(f"missing failover request in traffic: {traffic}")
PY

echo "[9/10] Capturing compose logs and checking for schema-race noise..."
compose logs --no-color >"${COMPOSE_LOG}" 2>&1 || true
if grep -En 'pg_class_relname_nsp_index|pg_type_typname_nsp_index|column "node_id" of relation "cluster_(audit|analytics)_events" already exists|column "deployment_mode" of relation "cluster_(audit|analytics)_events" already exists' "${COMPOSE_LOG}" >/dev/null 2>&1; then
  echo "--- schema race excerpts ---" >&2
  grep -En 'pg_class_relname_nsp_index|pg_type_typname_nsp_index|column "node_id" of relation "cluster_(audit|analytics)_events" already exists|column "deployment_mode" of relation "cluster_(audit|analytics)_events" already exists' "${COMPOSE_LOG}" >&2 || true
  fail "compose logs still contain shared-state schema race noise"
fi

echo "[10/10] PASS"
echo "project: ${PROJECT}"
echo "lb_lhttp: http://127.0.0.1:${LB_LHTTP_PORT}"
echo "lb_chttps: http://127.0.0.1:${LB_CHTTPS_PORT}"
echo "dashboard_a: http://127.0.0.1:${DASH_A_PORT}/"
echo "dashboard_b: http://127.0.0.1:${DASH_B_PORT}/"
echo "compose_log: ${COMPOSE_LOG}"

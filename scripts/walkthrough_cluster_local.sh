#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
generate_token() {
  if command -v openssl >/dev/null 2>&1; then
    openssl rand -hex 18
  else
    printf 'indie-%s-%s' "$(date +%s)" "$$"
  fi
}

TOKEN="${TOKEN:-$(generate_token)}"
KEEP_TMP="${KEEP_TMP:-0}"
SKIP_BUILD="${SKIP_BUILD:-0}"
GOCACHE="${GOCACHE:-/tmp/indie-go-build-cache}"
POSTGRES_DSN="${CLUSTER_SHARED_POSTGRES_DSN:-${INDIE_CLUSTER_POSTGRES_DSN:-}}"
REDIS_URL="${CLUSTER_COORD_REDIS_URL:-${INDIE_CLUSTER_REDIS_URL:-}}"

usage() {
  cat <<'USAGE'
Usage:
  bash ./scripts/walkthrough_cluster_local.sh [options]

Options:
  --postgres-dsn <dsn>    Shared Postgres DSN for clustered-active-active worker state
  --redis-url <url>       Shared Redis URL for clustered-active-active coordination
  --skip-build            Reuse existing binaries instead of rebuilding indie/demo-mcp
  --keep-tmp              Keep temporary files and logs
  -h, --help              Show help

Environment:
  CLUSTER_SHARED_POSTGRES_DSN / INDIE_CLUSTER_POSTGRES_DSN
  CLUSTER_COORD_REDIS_URL / INDIE_CLUSTER_REDIS_URL

Notes:
  - This is the non-Docker cluster runner.
  - It starts two local indie workers, local mock upstreams, and a lightweight local LB.
  - Shared state remains backed by real Postgres + Redis; those must already be reachable.
USAGE
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --postgres-dsn)
      POSTGRES_DSN="$2"
      shift 2
      ;;
    --redis-url)
      REDIS_URL="$2"
      shift 2
      ;;
    --skip-build)
      SKIP_BUILD=1
      shift
      ;;
    --keep-tmp)
      KEEP_TMP=1
      shift
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "Unknown option: $1" >&2
      usage >&2
      exit 1
      ;;
  esac
done

if [[ -z "${POSTGRES_DSN}" ]]; then
  echo "ERROR: shared Postgres DSN is required. Set CLUSTER_SHARED_POSTGRES_DSN or pass --postgres-dsn." >&2
  exit 1
fi
if [[ -z "${REDIS_URL}" ]]; then
  echo "ERROR: shared Redis URL is required. Set CLUSTER_COORD_REDIS_URL or pass --redis-url." >&2
  exit 1
fi

reserve_port() {
  python3 - <<'PY'
import socket
s = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
s.bind(("127.0.0.1", 0))
print(s.getsockname()[1])
s.close()
PY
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
    sleep 0.5
  done
  return 1
}

check_connect_tunnel() {
  local proxy_port="$1"
  local allow_target="$2"
  local allow_host="$3"
  local deny_target="$4"
  python3 - "$proxy_port" "$allow_target" "$allow_host" "$deny_target" <<'PY'
import socket
import sys

proxy_port = int(sys.argv[1])
allow_target = sys.argv[2]
allow_host = sys.argv[3]
deny_target = sys.argv[4]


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

with socket.create_connection(("127.0.0.1", proxy_port), timeout=5) as sock:
    req = f"CONNECT / HTTP/1.1\r\nHost: {allow_target}\r\n\r\n".encode()
    sock.sendall(req)
    status, _, body = read_http_response(sock)
    if status != 200:
        raise SystemExit(f"expected CONNECT 200 for {allow_target}, got {status} body={body!r}")
    sock.sendall((
        f"GET /healthz HTTP/1.1\r\n"
        f"Host: {allow_host}\r\n"
        f"Connection: close\r\n\r\n"
    ).encode())
    tunneled = b""
    while True:
        chunk = sock.recv(4096)
        if not chunk:
            break
        tunneled += chunk
    if b"200" not in tunneled.split(b"\r\n", 1)[0]:
        raise SystemExit(f"expected tunneled HTTP 200, got {tunneled[:200]!r}")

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

TMP_DIR="$(mktemp -d /tmp/indie-cluster-local-XXXXXX)"
BIN_DIR="${TMP_DIR}/bin"
mkdir -p "${BIN_DIR}"
CLUSTER_ID="cluster-local-$(date +%s)-$RANDOM"
MOCK_OPENAI_PORT="${MOCK_OPENAI_PORT:-$(reserve_port)}"
MOCK_CLAUDE_PORT="${MOCK_CLAUDE_PORT:-$(reserve_port)}"
WORKER_A_LHTTP_PORT="${WORKER_A_LHTTP_PORT:-$(reserve_port)}"
WORKER_A_CHTTPS_PORT="${WORKER_A_CHTTPS_PORT:-$(reserve_port)}"
WORKER_A_DASH_PORT="${WORKER_A_DASH_PORT:-$(reserve_port)}"
WORKER_B_LHTTP_PORT="${WORKER_B_LHTTP_PORT:-$(reserve_port)}"
WORKER_B_CHTTPS_PORT="${WORKER_B_CHTTPS_PORT:-$(reserve_port)}"
WORKER_B_DASH_PORT="${WORKER_B_DASH_PORT:-$(reserve_port)}"
LB_LHTTP_PORT="${LB_LHTTP_PORT:-$(reserve_port)}"
LB_CHTTPS_PORT="${LB_CHTTPS_PORT:-$(reserve_port)}"

MOCK_SERVER_PY="${TMP_DIR}/mock_server.py"
HTTP_LB_PY="${TMP_DIR}/http_lb.py"
TCP_LB_PY="${TMP_DIR}/tcp_lb.py"
WORKER_A_CFG="${TMP_DIR}/worker-a.yaml"
WORKER_B_CFG="${TMP_DIR}/worker-b.yaml"
WORKER_A_DB="${TMP_DIR}/worker-a-audit.db"
WORKER_B_DB="${TMP_DIR}/worker-b-audit.db"
WORKER_A_PIPE="${TMP_DIR}/worker-a.pipe"
WORKER_B_PIPE="${TMP_DIR}/worker-b.pipe"
WORKER_A_STDOUT="${TMP_DIR}/worker-a.stdout.log"
WORKER_A_STDERR="${TMP_DIR}/worker-a.stderr.log"
WORKER_B_STDOUT="${TMP_DIR}/worker-b.stdout.log"
WORKER_B_STDERR="${TMP_DIR}/worker-b.stderr.log"
MOCK_OPENAI_LOG="${TMP_DIR}/mock-openai.log"
MOCK_CLAUDE_LOG="${TMP_DIR}/mock-claude.log"
LB_HTTP_LOG="${TMP_DIR}/lb-http.log"
LB_TCP_LOG="${TMP_DIR}/lb-tcp.log"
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

cleanup() {
  set +e
  if [[ -n "${LB_HTTP_PID:-}" ]]; then
    kill "${LB_HTTP_PID}" >/dev/null 2>&1 || true
    wait "${LB_HTTP_PID}" >/dev/null 2>&1 || true
  fi
  if [[ -n "${LB_TCP_PID:-}" ]]; then
    kill "${LB_TCP_PID}" >/dev/null 2>&1 || true
    wait "${LB_TCP_PID}" >/dev/null 2>&1 || true
  fi
  if [[ -n "${WORKER_A_PID:-}" ]]; then
    kill "${WORKER_A_PID}" >/dev/null 2>&1 || true
    wait "${WORKER_A_PID}" >/dev/null 2>&1 || true
  fi
  if [[ -n "${WORKER_B_PID:-}" ]]; then
    kill "${WORKER_B_PID}" >/dev/null 2>&1 || true
    wait "${WORKER_B_PID}" >/dev/null 2>&1 || true
  fi
  if [[ -n "${MOCK_OPENAI_PID:-}" ]]; then
    kill "${MOCK_OPENAI_PID}" >/dev/null 2>&1 || true
    wait "${MOCK_OPENAI_PID}" >/dev/null 2>&1 || true
  fi
  if [[ -n "${MOCK_CLAUDE_PID:-}" ]]; then
    kill "${MOCK_CLAUDE_PID}" >/dev/null 2>&1 || true
    wait "${MOCK_CLAUDE_PID}" >/dev/null 2>&1 || true
  fi
  if [[ -n "${WORKER_A_PIPE_OPEN:-}" ]]; then
    exec 3>&-
  fi
  if [[ -n "${WORKER_B_PIPE_OPEN:-}" ]]; then
    exec 4>&-
  fi
  if [[ "${KEEP_TMP}" != "1" ]]; then
    rm -rf "${TMP_DIR}"
  fi
}
trap cleanup EXIT

fail() {
  KEEP_TMP=1
  echo "FAIL: $1" >&2
  for item in \
    "--- mock-openai ---:${MOCK_OPENAI_LOG}" \
    "--- mock-claude ---:${MOCK_CLAUDE_LOG}" \
    "--- lb-http ---:${LB_HTTP_LOG}" \
    "--- lb-tcp ---:${LB_TCP_LOG}" \
    "--- worker-a stdout ---:${WORKER_A_STDOUT}" \
    "--- worker-a stderr ---:${WORKER_A_STDERR}" \
    "--- worker-b stdout ---:${WORKER_B_STDOUT}" \
    "--- worker-b stderr ---:${WORKER_B_STDERR}"; do
    label="${item%%:*}"
    path="${item#*:}"
    echo "${label}" >&2
    cat "${path}" >&2 || true
  done
  echo "--- tmp kept ---" >&2
  echo "tmp: ${TMP_DIR}" >&2
  exit 1
}

cat >"${MOCK_SERVER_PY}" <<'PY'
import json
import sys
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

port = int(sys.argv[1])
provider = sys.argv[2]

class Handler(BaseHTTPRequestHandler):
    def log_message(self, *args):
        return

    def _respond(self):
        length = int(self.headers.get("Content-Length", "0"))
        raw = self.rfile.read(length) if length else b""
        if self.path == "/healthz":
            payload = {"ok": True, "provider": provider}
        else:
            text = raw.decode("utf-8", errors="replace")
            payload = {
                "ok": True,
                "provider": provider,
                "method": self.command,
                "path": self.path,
                "body_preview": text[:512],
            }
        data = json.dumps(payload).encode("utf-8")
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def do_GET(self):
        self._respond()

    def do_POST(self):
        self._respond()

    def do_CONNECT(self):
        self.send_response(405)
        self.end_headers()

ThreadingHTTPServer(("127.0.0.1", port), Handler).serve_forever()
PY

cat >"${HTTP_LB_PY}" <<'PY'
import http.client
import itertools
import socket
import sys
import threading
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

listen_port = int(sys.argv[1])
backends = [tuple(item.split(':', 1)) for item in sys.argv[2:]]
backend_ports = [(host, int(port)) for host, port in backends]
rr = itertools.count()
lock = threading.Lock()

HOP = {"connection", "proxy-connection", "keep-alive", "transfer-encoding", "upgrade", "te", "trailers", "proxy-authenticate", "proxy-authorization"}


def ordered_backends():
    with lock:
        start = next(rr)
    total = len(backend_ports)
    return [backend_ports[(start + i) % total] for i in range(total)]


def probe_backend(host, port):
    conn = http.client.HTTPConnection(host, port, timeout=1.5)
    try:
        conn.request("GET", "/healthz")
        resp = conn.getresponse()
        resp.read()
        return 200 <= resp.status < 500
    except OSError:
        return False
    finally:
        try:
            conn.close()
        except OSError:
            pass


class Handler(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"

    def log_message(self, *args):
        return

    def _forward(self):
        length = int(self.headers.get("Content-Length", "0"))
        body = self.rfile.read(length) if length else b""
        headers = {k: v for k, v in self.headers.items() if k.lower() not in HOP and k.lower() != "host"}
        headers["Host"] = self.headers.get("Host", "127.0.0.1")
        headers["X-Forwarded-For"] = self.client_address[0]
        last_error = None
        for host, port in ordered_backends():
            conn = http.client.HTTPConnection(host, port, timeout=10)
            try:
                conn.request(self.command, self.path, body=body, headers=headers)
                resp = conn.getresponse()
                data = resp.read()
                self.send_response(resp.status)
                for key, value in resp.getheaders():
                    if key.lower() in HOP:
                        continue
                    self.send_header(key, value)
                self.end_headers()
                self.wfile.write(data)
                return
            except OSError as exc:
                last_error = exc
            finally:
                try:
                    conn.close()
                except OSError:
                    pass
        self.send_response(502)
        self.send_header("Content-Type", "application/json")
        payload = ('{"error":"%s"}' % (last_error or "no healthy backend")).encode("utf-8", errors="replace")
        self.send_header("Content-Length", str(len(payload)))
        self.end_headers()
        self.wfile.write(payload)

    def do_GET(self):
        if self.path == "/healthz":
            if any(probe_backend(host, port) for host, port in backend_ports):
                payload = b"ok"
                self.send_response(200)
                self.send_header("Content-Type", "text/plain")
                self.send_header("Content-Length", str(len(payload)))
                self.end_headers()
                self.wfile.write(payload)
                return
            payload = b"no healthy backend"
            self.send_response(503)
            self.send_header("Content-Type", "text/plain")
            self.send_header("Content-Length", str(len(payload)))
            self.end_headers()
            self.wfile.write(payload)
            return
        self._forward()

    def do_POST(self):
        self._forward()

ThreadingHTTPServer(("127.0.0.1", listen_port), Handler).serve_forever()
PY

cat >"${TCP_LB_PY}" <<'PY'
import itertools
import socket
import socketserver
import sys
import threading

listen_port = int(sys.argv[1])
backends = [tuple(item.split(':', 1)) for item in sys.argv[2:]]
backend_ports = [(host, int(port)) for host, port in backends]
rr = itertools.count()
lock = threading.Lock()


def ordered_backends():
    with lock:
        start = next(rr)
    total = len(backend_ports)
    return [backend_ports[(start + i) % total] for i in range(total)]


def pump(src, dst):
    try:
        while True:
            data = src.recv(65536)
            if not data:
                break
            dst.sendall(data)
    except OSError:
        pass
    finally:
        try:
            dst.shutdown(socket.SHUT_WR)
        except OSError:
            pass


class Handler(socketserver.BaseRequestHandler):
    def handle(self):
        upstream = None
        for host, port in ordered_backends():
            try:
                upstream = socket.create_connection((host, port), timeout=3)
                break
            except OSError:
                upstream = None
        if upstream is None:
            try:
                self.request.close()
            except OSError:
                pass
            return
        t1 = threading.Thread(target=pump, args=(self.request, upstream), daemon=True)
        t2 = threading.Thread(target=pump, args=(upstream, self.request), daemon=True)
        t1.start()
        t2.start()
        t1.join()
        t2.join()
        try:
            upstream.close()
        except OSError:
            pass
        try:
            self.request.close()
        except OSError:
            pass


class Server(socketserver.ThreadingTCPServer):
    allow_reuse_address = True


Server(("127.0.0.1", listen_port), Handler).serve_forever()
PY

render_worker_config() {
  local node_id="$1"
  local lhttp_port="$2"
  local chttps_port="$3"
  local dash_port="$4"
  local audit_db="$5"
  local output_path="$6"
  cat >"${output_path}" <<YAML
mode: strict
fail_strategy: fail_closed
protocol: auto
policy_file: ${ROOT_DIR}/policy.default.yaml

deployment:
  mode: clustered-active-active
  node_id: ${node_id}
  cluster_id: ${CLUSTER_ID}

channels:
  l_ipc:
    enabled: true
    fail_strategy: fail_closed
  l_http:
    enabled: true
    listen: 127.0.0.1:${lhttp_port}
    fail_strategy: fail_closed
    max_body_bytes: 8388608
  c_https:
    enabled: true
    listen: 127.0.0.1:${chttps_port}
    fail_strategy: fail_closed
    max_body_bytes: 2097152
    allowlist:
      - 127.0.0.1
      - localhost
      - api.openai.com
      - auth.openai.com
      - api.anthropic.com
    ca_cert_path: ${ROOT_DIR}/certs/indie_ca.crt
    ca_key_path: ${ROOT_DIR}/certs/indie_ca.key
    leaf_ttl_seconds: 600
  single_entry:
    enabled: true
    max_body_bytes: 8388608
    protocol_routes:
      openai_compatible: http://127.0.0.1:${MOCK_OPENAI_PORT}/v1
      claude_code: http://127.0.0.1:${MOCK_CLAUDE_PORT}/v1
      default: http://127.0.0.1:${MOCK_OPENAI_PORT}/v1
    provider_aliases:
      openai: openai
      claude: claude
    model_aliases:
      gpt-5.3-codex: openai
      gpt-5.4: openai
      claude-4.6: claude

audit:
  sqlite_path: ${audit_db}
  retention_days: 30
  max_size_gb: 5
  buffer: 2048

storage:
  shared_state:
    driver: postgres
    postgres_dsn: ${POSTGRES_DSN}
  coordination:
    driver: redis
    redis_url: ${REDIS_URL}
    prefix: indie:${CLUSTER_ID}
    lock_ttl_seconds: 15

console:
  listen: 127.0.0.1:${dash_port}
  access_token: ${TOKEN}
  auto_generate_token: false

sessions:
  window_seconds: 300
  max_sessions: 10000
  session_ttl_min: 30
  max_events_window: 4096

pricing:
  file: ${ROOT_DIR}/pricing.json
  max_stale_days: 7
  refresh_seconds: 3600
  request_timeout_seconds: 3
  signature_header: X-Price-Signature

approval:
  timeout_seconds: 60
  webhook_timeout_seconds: 3

cost:
  enabled: true
  task_budget_usd: 10
  terminate_on_exceed: false
  default_input_per_1k_usd: 0.0015
  default_output_per_1k_usd: 0.006

semantic:
  enabled: false
  queue_size: 512
  workers: 1
  window_seconds: 300
  risk_threshold: 10
  risky_burst: 4

sse:
  enabled: false
  threshold_bytes: 4096
  max_buffer_bytes: 65536
  queue_size: 256
  workers: 1
  analyzer_timeout_ms: 500
  fail_strategy: fail_open

enterprise:
  enabled: false
YAML
}

render_worker_config worker-a "${WORKER_A_LHTTP_PORT}" "${WORKER_A_CHTTPS_PORT}" "${WORKER_A_DASH_PORT}" "${WORKER_A_DB}" "${WORKER_A_CFG}"
render_worker_config worker-b "${WORKER_B_LHTTP_PORT}" "${WORKER_B_CHTTPS_PORT}" "${WORKER_B_DASH_PORT}" "${WORKER_B_DB}" "${WORKER_B_CFG}"
mkfifo "${WORKER_A_PIPE}" "${WORKER_B_PIPE}"

if [[ "${SKIP_BUILD}" != "1" ]]; then
  echo "[1/11] Building binaries..."
  (
    cd "${ROOT_DIR}"
    export GOCACHE="${GOCACHE}"
    go build -o "${BIN_DIR}/indie" ./cmd/indie
    go build -o "${BIN_DIR}/demo-mcp" ./cmd/demo-mcp
  )
else
  echo "[1/11] Reusing local binaries..."
  cp "${ROOT_DIR}/bin/indie" "${BIN_DIR}/indie"
  cp "${ROOT_DIR}/bin/demo-mcp" "${BIN_DIR}/demo-mcp"
fi

chmod +x "${BIN_DIR}/indie" "${BIN_DIR}/demo-mcp"

echo "[2/11] Starting local mock upstreams..."
python3 "${MOCK_SERVER_PY}" "${MOCK_OPENAI_PORT}" openai >"${MOCK_OPENAI_LOG}" 2>&1 &
MOCK_OPENAI_PID=$!
python3 "${MOCK_SERVER_PY}" "${MOCK_CLAUDE_PORT}" claude >"${MOCK_CLAUDE_LOG}" 2>&1 &
MOCK_CLAUDE_PID=$!
wait_url "http://127.0.0.1:${MOCK_OPENAI_PORT}/healthz" || fail "mock-openai did not become ready"
wait_url "http://127.0.0.1:${MOCK_CLAUDE_PORT}/healthz" || fail "mock-claude did not become ready"

echo "[3/11] Starting worker-a and worker-b..."
(
  cd "${ROOT_DIR}"
  "${BIN_DIR}/indie" exec --config "${WORKER_A_CFG}" -- "${BIN_DIR}/demo-mcp" <"${WORKER_A_PIPE}" >"${WORKER_A_STDOUT}" 2>"${WORKER_A_STDERR}"
) &
WORKER_A_PID=$!
(
  cd "${ROOT_DIR}"
  "${BIN_DIR}/indie" exec --config "${WORKER_B_CFG}" -- "${BIN_DIR}/demo-mcp" <"${WORKER_B_PIPE}" >"${WORKER_B_STDOUT}" 2>"${WORKER_B_STDERR}"
) &
WORKER_B_PID=$!
exec 3>"${WORKER_A_PIPE}"
WORKER_A_PIPE_OPEN=1
exec 4>"${WORKER_B_PIPE}"
WORKER_B_PIPE_OPEN=1

wait_url "http://127.0.0.1:${WORKER_A_DASH_PORT}/readyz" "${TOKEN}" || fail "worker-a dashboard not ready"
wait_url "http://127.0.0.1:${WORKER_B_DASH_PORT}/readyz" "${TOKEN}" || fail "worker-b dashboard not ready"
wait_url "http://127.0.0.1:${WORKER_A_LHTTP_PORT}/healthz" || fail "worker-a l-http not ready"
wait_url "http://127.0.0.1:${WORKER_B_LHTTP_PORT}/healthz" || fail "worker-b l-http not ready"

echo "[4/11] Starting local L-HTTP and C-HTTPS load balancers..."
python3 "${HTTP_LB_PY}" "${LB_LHTTP_PORT}" "127.0.0.1:${WORKER_A_LHTTP_PORT}" "127.0.0.1:${WORKER_B_LHTTP_PORT}" >"${LB_HTTP_LOG}" 2>&1 &
LB_HTTP_PID=$!
python3 "${TCP_LB_PY}" "${LB_CHTTPS_PORT}" "127.0.0.1:${WORKER_A_CHTTPS_PORT}" "127.0.0.1:${WORKER_B_CHTTPS_PORT}" >"${LB_TCP_LOG}" 2>&1 &
LB_TCP_PID=$!
wait_url "http://127.0.0.1:${LB_LHTTP_PORT}/healthz" || fail "local l-http lb not ready"

echo "[5/11] Verifying clustered topology on both worker dashboards..."
bash "${ROOT_DIR}/scripts/check_cluster_support.sh" \
  --url "http://127.0.0.1:${WORKER_A_DASH_PORT}" \
  --token "${TOKEN}" \
  --scope node-local \
  --expect-supported true \
  --require-node-count 2 \
  --max-stale-nodes 0 >/dev/null || fail "worker-a cluster support validation failed"
bash "${ROOT_DIR}/scripts/check_cluster_support.sh" \
  --url "http://127.0.0.1:${WORKER_B_DASH_PORT}" \
  --token "${TOKEN}" \
  --scope node-local \
  --expect-supported true \
  --require-node-count 2 \
  --max-stale-nodes 0 >/dev/null || fail "worker-b cluster support validation failed"

curl -fsS -H "Authorization: Bearer ${TOKEN}" "http://127.0.0.1:${WORKER_A_DASH_PORT}/api/system" >"${SYSTEM_A_JSON}"
curl -fsS -H "Authorization: Bearer ${TOKEN}" "http://127.0.0.1:${WORKER_B_DASH_PORT}/api/system" >"${SYSTEM_B_JSON}"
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

echo "[6/11] Sending clustered traffic through the local LB..."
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
  --data '{"request_id":"cluster-deny-1","session_id":"cluster-deny-s1","tool_name":"shell_exec","method":"tools/call","model":"gpt-5.4","usage":{"input_tokens":20,"output_tokens":5},"arguments":{"cmd":"rm -rf /tmp/indie-cluster-local-test"}}')"
[[ "${DENY_STATUS}" == "403" ]] || fail "cluster deny request expected 403, got ${DENY_STATUS}"
RESP_STATUS="$(curl -sS -o "${RESP_BODY}" -w "%{http_code}" \
  -X POST "http://127.0.0.1:${LB_LHTTP_PORT}/v1/responses" \
  -H 'Content-Type: application/json' \
  -H 'X-Request-ID: cluster-openai-1' \
  -H 'X-Session-ID: cluster-openai-s1' \
  -H 'X-API-Key: sk-cluster-openai' \
  -H 'X-Provider: openai' \
  --data '{"model":"gpt-5.4","input":"hello from local cluster e2e"}')"
[[ "${RESP_STATUS}" == "200" ]] || fail "cluster responses request expected 200, got ${RESP_STATUS}"

echo "[7/11] Verifying C-HTTPS proxy flow through the local LB..."
check_connect_tunnel "${LB_CHTTPS_PORT}" "127.0.0.1:${MOCK_OPENAI_PORT}" "127.0.0.1:${MOCK_OPENAI_PORT}" "evil.example.com:443" || fail "c-https proxy validation failed"

echo "[8/11] Verifying traffic, audit, and cost visibility across worker dashboards..."
for _ in $(seq 1 30); do
  curl -fsS -H "Authorization: Bearer ${TOKEN}" "http://127.0.0.1:${WORKER_A_DASH_PORT}/api/traffic?mode=traffic&page=1&page_size=100" >"${TRAFFIC_A_JSON}" || true
  curl -fsS -H "Authorization: Bearer ${TOKEN}" "http://127.0.0.1:${WORKER_A_DASH_PORT}/api/audits?mode=timeline&page=1&page_size=100" >"${AUDITS_A_JSON}" || true
  curl -fsS -H "Authorization: Bearer ${TOKEN}" "http://127.0.0.1:${WORKER_A_DASH_PORT}/api/cost" >"${COST_A_JSON}" || true
  curl -fsS -H "Authorization: Bearer ${TOKEN}" "http://127.0.0.1:${WORKER_B_DASH_PORT}/api/traffic?mode=traffic&page=1&page_size=100" >"${TRAFFIC_B_JSON}" || true
  curl -fsS -H "Authorization: Bearer ${TOKEN}" "http://127.0.0.1:${WORKER_B_DASH_PORT}/api/audits?mode=timeline&page=1&page_size=100" >"${AUDITS_B_JSON}" || true
  curl -fsS -H "Authorization: Bearer ${TOKEN}" "http://127.0.0.1:${WORKER_B_DASH_PORT}/api/cost" >"${COST_B_JSON}" || true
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

echo "[9/11] Simulating worker failover by stopping worker-a..."
kill "${WORKER_A_PID}" >/dev/null 2>&1 || true
wait "${WORKER_A_PID}" >/dev/null 2>&1 || true
unset WORKER_A_PID
wait_url "http://127.0.0.1:${LB_LHTTP_PORT}/healthz" || fail "local l-http lb unhealthy after worker-a stop"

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
[[ "${FAILOVER_STATUS}" == "200" ]] || fail "expected LB request to succeed after worker-a stop, got ${FAILOVER_STATUS}"

echo "[10/11] Verifying surviving node still exposes cluster state and new traffic..."
for _ in $(seq 1 20); do
  curl -fsS -H "Authorization: Bearer ${TOKEN}" "http://127.0.0.1:${WORKER_B_DASH_PORT}/api/system" >"${FAILOVER_SYSTEM_JSON}" || true
  curl -fsS -H "Authorization: Bearer ${TOKEN}" "http://127.0.0.1:${WORKER_B_DASH_PORT}/api/traffic?mode=traffic&request_id=cluster-failover-1&page=1&page_size=50" >"${FAILOVER_TRAFFIC_JSON}" || true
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

echo "[11/11] PASS"
echo "cluster_id: ${CLUSTER_ID}"
echo "lb_lhttp: http://127.0.0.1:${LB_LHTTP_PORT}"
echo "lb_chttps: http://127.0.0.1:${LB_CHTTPS_PORT}"
echo "dashboard_a: http://127.0.0.1:${WORKER_A_DASH_PORT}/"
echo "dashboard_b: http://127.0.0.1:${WORKER_B_DASH_PORT}/"
echo "tmp: ${TMP_DIR}"

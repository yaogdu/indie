#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
STATE_DIR="${STATE_DIR:-${ROOT_DIR}/.cluster/local}"
RUN_DIR="${STATE_DIR}/run"
LOG_DIR="${STATE_DIR}/logs"
DATA_DIR="${STATE_DIR}/data"
STATE_FILE="${STATE_DIR}/state.env"
generate_token() {
  if command -v openssl >/dev/null 2>&1; then
    openssl rand -hex 18
  else
    printf 'indie-%s-%s' "$(date +%s)" "$$"
  fi
}

TOKEN="${TOKEN:-$(generate_token)}"
DOCKER_PROJECT="${CLUSTER_DOCKER_PROJECT:-indie-cluster-dev}"
DOCKER_POSTGRES_PORT="${CLUSTER_POSTGRES_HOST_PORT:-25432}"
DOCKER_REDIS_PORT="${CLUSTER_REDIS_HOST_PORT:-26379}"
DEFAULT_POSTGRES_DB="${CLUSTER_LOCAL_DEFAULT_POSTGRES_DB:-indie_local}"
DEFAULT_REDIS_DB="${CLUSTER_LOCAL_DEFAULT_REDIS_DB:-1}"
DEFAULT_POSTGRES_DSN="postgres://indie:indie@127.0.0.1:${DOCKER_POSTGRES_PORT}/${DEFAULT_POSTGRES_DB}?sslmode=disable"
DEFAULT_REDIS_URL="redis://127.0.0.1:${DOCKER_REDIS_PORT}/${DEFAULT_REDIS_DB}"
POSTGRES_DSN="${CLUSTER_SHARED_POSTGRES_DSN:-${INDIE_CLUSTER_POSTGRES_DSN:-${DEFAULT_POSTGRES_DSN}}}"
REDIS_URL="${CLUSTER_COORD_REDIS_URL:-${INDIE_CLUSTER_REDIS_URL:-${DEFAULT_REDIS_URL}}}"
POSTGRES_FROM_DEFAULT=0
REDIS_FROM_DEFAULT=0
if [[ -z "${CLUSTER_SHARED_POSTGRES_DSN:-}" && -z "${INDIE_CLUSTER_POSTGRES_DSN:-}" ]]; then
  POSTGRES_FROM_DEFAULT=1
fi
if [[ -z "${CLUSTER_COORD_REDIS_URL:-}" && -z "${INDIE_CLUSTER_REDIS_URL:-}" ]]; then
  REDIS_FROM_DEFAULT=1
fi
GOCACHE="${GOCACHE:-/tmp/indie-go-build-cache}"
SKIP_BUILD=0
REPLACE=0

PYTHON_BIN="$(command -v python3 || true)"
if [[ -z "${PYTHON_BIN}" ]]; then
  echo "ERROR: python3 is required for the local cluster runner." >&2
  exit 1
fi

usage() {
  cat <<'USAGE'
Usage:
  bash ./scripts/cluster_local.sh <up|stop|status|logs> [options]

Commands:
  up       Start two local workers, mock upstreams, and local LBs in the background
  stop     Stop the local cluster but keep logs and data
  status   Show process state, endpoints, and readiness hints
  logs     Tail logs for local components; add -f to follow

Options for `up`:
  --postgres-dsn <dsn>    Shared Postgres DSN for clustered-active-active state
  --redis-url <url>       Shared Redis URL for clustered-active-active coordination
  --skip-build            Reuse ./bin/indie and ./bin/demo-mcp
  --replace               Stop the existing local cluster before starting a new one
  -h, --help              Show help

Environment:
  CLUSTER_SHARED_POSTGRES_DSN / INDIE_CLUSTER_POSTGRES_DSN
  CLUSTER_COORD_REDIS_URL / INDIE_CLUSTER_REDIS_URL
  CLUSTER_POSTGRES_HOST_PORT / CLUSTER_REDIS_HOST_PORT
  CLUSTER_DOCKER_PROJECT
  CLUSTER_LOCAL_DEFAULT_POSTGRES_DB / CLUSTER_LOCAL_DEFAULT_REDIS_DB
  TOKEN

Default shared deps when DSN/URL is not provided:
  Postgres: postgres://indie:indie@127.0.0.1:25432/indie_local?sslmode=disable
  Redis:    redis://127.0.0.1:26379/1
  These defaults are isolated from the full Docker demo cluster and can reuse
  the dependencies started by `bash ./scripts/cluster_docker.sh up --deps-only`.

Default endpoints:
  LB L-HTTP:   http://127.0.0.1:28780
  LB C-HTTPS:  http://127.0.0.1:28781
  Dashboard A: http://127.0.0.1:28801
  Dashboard B: http://127.0.0.1:28802
USAGE
}

reserve_port() {
  "${PYTHON_BIN}" - <<'PY'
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

wait_tcp() {
  local host="$1"
  local port="$2"
  local attempts="${3:-20}"
  for _ in $(seq 1 "${attempts}"); do
    if "${PYTHON_BIN}" - "${host}" "${port}" <<'PY'
import socket
import sys

host = sys.argv[1]
port = int(sys.argv[2])
try:
    with socket.create_connection((host, port), timeout=1.0):
        pass
except OSError:
    raise SystemExit(1)
PY
    then
      return 0
    fi
    sleep 0.5
  done
  return 1
}

ensure_default_postgres_db() {
  local container="${DOCKER_PROJECT}-postgres-1"
  local exists=""
  if [[ "${POSTGRES_FROM_DEFAULT}" != "1" ]]; then
    return 0
  fi
  if ! command -v docker >/dev/null 2>&1; then
    return 1
  fi
  if ! docker ps --format '{{.Names}}' 2>/dev/null | grep -qx "${container}"; then
    return 1
  fi
  exists="$(docker exec "${container}" psql -U indie -d postgres -tAc "SELECT 1 FROM pg_database WHERE datname='${DEFAULT_POSTGRES_DB}'" 2>/dev/null || true)"
  if [[ "${exists}" == "1" ]]; then
    return 0
  fi
  docker exec "${container}" psql -U indie -d postgres -c "CREATE DATABASE ${DEFAULT_POSTGRES_DB}" >/dev/null 2>&1
}

bootstrap_default_runtime() {
  local container="${DOCKER_PROJECT}-postgres-1"
  local i
  if [[ "${POSTGRES_FROM_DEFAULT}" == "1" ]] && command -v docker >/dev/null 2>&1; then
    if docker ps --format '{{.Names}}' 2>/dev/null | grep -qx "${container}"; then
      for i in $(seq 1 60); do
        if docker exec "${container}" pg_isready -U indie -d "${DEFAULT_POSTGRES_DB}" >/dev/null 2>&1; then
          break
        fi
        sleep 1
      done
      if ! docker exec "${container}" pg_isready -U indie -d "${DEFAULT_POSTGRES_DB}" >/dev/null 2>&1; then
        echo "ERROR: default docker postgres service is not ready for bootstrap." >&2
        exit 1
      fi
      docker exec "${container}" psql -U indie -d "${DEFAULT_POSTGRES_DB}" -v ON_ERROR_STOP=1 -f /docker-entrypoint-initdb.d/00_runtime_shared_state_schema.sql >/dev/null
      docker exec "${container}" psql -U indie -d "${DEFAULT_POSTGRES_DB}" -v ON_ERROR_STOP=1 -f /docker-entrypoint-initdb.d/05_runtime_defaults_seed.sql >/dev/null
      docker exec "${container}" psql -U indie -d "${DEFAULT_POSTGRES_DB}" -v ON_ERROR_STOP=1 -f /docker-entrypoint-initdb.d/10_policy_active_default_seed.sql >/dev/null
      return 0
    fi
  fi
  if command -v psql >/dev/null 2>&1; then
    bash "${ROOT_DIR}/scripts/bootstrap_runtime_postgres.sh" --dsn "${POSTGRES_DSN}" --defaults-only >/dev/null
    return 0
  fi
  echo "ERROR: runtime bootstrap requires either the default docker postgres service or psql on PATH for the target DSN." >&2
  exit 1
}

process_alive() {
  local pid="$1"
  [[ -n "${pid}" ]] && kill -0 "${pid}" >/dev/null 2>&1
}

stop_pid() {
  local pid="$1"
  [[ -z "${pid}" ]] && return 0
  if ! process_alive "${pid}"; then
    return 0
  fi
  kill "${pid}" >/dev/null 2>&1 || true
  local deadline=$((SECONDS + 8))
  while process_alive "${pid}"; do
    if (( SECONDS >= deadline )); then
      kill -9 "${pid}" >/dev/null 2>&1 || true
      break
    fi
    sleep 0.2
  done
}

shell_quote() {
  printf '%q' "$1"
}
save_state() {
  mkdir -p "${STATE_DIR}"
  cat >"${STATE_FILE}" <<STATE
CLUSTER_ID=${CLUSTER_ID}
TOKEN=${TOKEN}
MOCK_OPENAI_PORT=${MOCK_OPENAI_PORT}
MOCK_CLAUDE_PORT=${MOCK_CLAUDE_PORT}
WORKER_A_LHTTP_PORT=${WORKER_A_LHTTP_PORT}
WORKER_A_CHTTPS_PORT=${WORKER_A_CHTTPS_PORT}
WORKER_A_DASH_PORT=${WORKER_A_DASH_PORT}
WORKER_B_LHTTP_PORT=${WORKER_B_LHTTP_PORT}
WORKER_B_CHTTPS_PORT=${WORKER_B_CHTTPS_PORT}
WORKER_B_DASH_PORT=${WORKER_B_DASH_PORT}
LB_LHTTP_PORT=${LB_LHTTP_PORT}
LB_CHTTPS_PORT=${LB_CHTTPS_PORT}
MOCK_OPENAI_PID=${MOCK_OPENAI_PID}
MOCK_CLAUDE_PID=${MOCK_CLAUDE_PID}
KEEPER_A_PID=${KEEPER_A_PID}
KEEPER_B_PID=${KEEPER_B_PID}
WORKER_A_PID=${WORKER_A_PID}
WORKER_B_PID=${WORKER_B_PID}
LB_HTTP_PID=${LB_HTTP_PID}
LB_TCP_PID=${LB_TCP_PID}
WORKER_A_CFG=${WORKER_A_CFG}
WORKER_B_CFG=${WORKER_B_CFG}
WORKER_A_PIPE=${WORKER_A_PIPE}
WORKER_B_PIPE=${WORKER_B_PIPE}
WORKER_A_STDOUT=${WORKER_A_STDOUT}
WORKER_A_STDERR=${WORKER_A_STDERR}
WORKER_B_STDOUT=${WORKER_B_STDOUT}
WORKER_B_STDERR=${WORKER_B_STDERR}
MOCK_OPENAI_LOG=${MOCK_OPENAI_LOG}
MOCK_CLAUDE_LOG=${MOCK_CLAUDE_LOG}
LB_HTTP_LOG=${LB_HTTP_LOG}
LB_TCP_LOG=${LB_TCP_LOG}
STATE_DIR=${STATE_DIR}
RUN_DIR=${RUN_DIR}
LOG_DIR=${LOG_DIR}
DATA_DIR=${DATA_DIR}
STATE
}

load_state() {
  if [[ -f "${STATE_FILE}" ]]; then
    # shellcheck disable=SC1090
    source "${STATE_FILE}"
    return 0
  fi
  return 1
}

print_endpoints() {
  cat <<INFO
mode: local
runtime_config_source: dashboard/shared-db
cluster_id: ${CLUSTER_ID:-unknown}
lb_lhttp: http://127.0.0.1:${LB_LHTTP_PORT:-28780}
lb_chttps: http://127.0.0.1:${LB_CHTTPS_PORT:-28781}
dashboard_a: http://127.0.0.1:${WORKER_A_DASH_PORT:-28801}/
dashboard_b: http://127.0.0.1:${WORKER_B_DASH_PORT:-28802}/
shared_postgres_dsn: ${POSTGRES_DSN}
coord_redis_url: ${REDIS_URL}
dashboard_login: admin / admin (first boot only; rotate immediately)
compat_access_token: ${TOKEN}
state_dir: ${STATE_DIR}
INFO
}

any_running() {
  local pid
  for pid in \
    "${MOCK_OPENAI_PID:-}" \
    "${MOCK_CLAUDE_PID:-}" \
    "${KEEPER_A_PID:-}" \
    "${KEEPER_B_PID:-}" \
    "${WORKER_A_PID:-}" \
    "${WORKER_B_PID:-}" \
    "${LB_HTTP_PID:-}" \
    "${LB_TCP_PID:-}"; do
    if process_alive "${pid}"; then
      return 0
    fi
  done
  return 1
}

render_helper_scripts() {
  cat >"${RUN_DIR}/mock_server.py" <<'PY'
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

  cat >"${RUN_DIR}/http_lb.py" <<'PY'
import http.client
import itertools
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

  cat >"${RUN_DIR}/tcp_lb.py" <<'PY'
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
}

render_worker_config() {
  local node_id="$1"
  local lhttp_port="$2"
  local chttps_port="$3"
  local dash_port="$4"
  local audit_db="$5"
  local output_path="$6"
  cat >"${output_path}" <<YAML
protocol: auto
policy_file: ${ROOT_DIR}/policy.default.yaml

deployment:
  mode: clustered-active-active
  node_id: ${node_id}
  cluster_id: ${CLUSTER_ID}

channels:
  l_ipc:
    listen: ""
  l_http:
    listen: 127.0.0.1:${lhttp_port}
    max_body_bytes: 8388608
  c_https:
    listen: 127.0.0.1:${chttps_port}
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

enterprise:
  enabled: false
YAML
}


start_fifo_keeper() {
  local pipe_path="$1"
  rm -f "${pipe_path}"
  mkfifo "${pipe_path}"
  nohup bash -lc "exec 3<>$(shell_quote "${pipe_path}"); while :; do sleep 3600; done" >/dev/null 2>&1 &
  echo "$!"
}

start_worker() {
  local cfg_path="$1"
  local pipe_path="$2"
  local stdout_log="$3"
  local stderr_log="$4"
  local root_q indie_q demo_q cfg_q pipe_q stdout_q stderr_q
  root_q="$(shell_quote "${ROOT_DIR}")"
  indie_q="$(shell_quote "${ROOT_DIR}/bin/indie")"
  demo_q="$(shell_quote "${ROOT_DIR}/bin/demo-mcp")"
  cfg_q="$(shell_quote "${cfg_path}")"
  pipe_q="$(shell_quote "${pipe_path}")"
  stdout_q="$(shell_quote "${stdout_log}")"
  stderr_q="$(shell_quote "${stderr_log}")"
  nohup bash -lc "cd ${root_q} && exec ${indie_q} exec --config ${cfg_q} -- ${demo_q} <${pipe_q} >${stdout_q} 2>${stderr_q}" >/dev/null 2>&1 &
  echo "$!"
}

build_binaries() {
  mkdir -p "${ROOT_DIR}/bin"
  if [[ "${SKIP_BUILD}" == "1" ]]; then
    [[ -x "${ROOT_DIR}/bin/indie" ]] || {
      echo "ERROR: ./bin/indie not found; remove --skip-build or build first." >&2
      exit 1
    }
    [[ -x "${ROOT_DIR}/bin/demo-mcp" ]] || {
      echo "ERROR: ./bin/demo-mcp not found; remove --skip-build or build first." >&2
      exit 1
    }
    return 0
  fi
  (
    cd "${ROOT_DIR}"
    export GOCACHE="${GOCACHE}"
    go build -o ./bin/indie ./cmd/indie
    go build -o ./bin/demo-mcp ./cmd/demo-mcp
  )
}

show_logs() {
  local follow="$1"
  load_state || {
    echo "local cluster state not found: ${STATE_FILE}" >&2
    exit 1
  }
  local files=(
    "${MOCK_OPENAI_LOG}"
    "${MOCK_CLAUDE_LOG}"
    "${LB_HTTP_LOG}"
    "${LB_TCP_LOG}"
    "${WORKER_A_STDOUT}"
    "${WORKER_A_STDERR}"
    "${WORKER_B_STDOUT}"
    "${WORKER_B_STDERR}"
  )
  if [[ "${follow}" == "1" ]]; then
    tail -f -n 80 "${files[@]}"
  else
    tail -n 80 "${files[@]}"
  fi
}

startup_cleanup() {
  stop_pid "${LB_HTTP_PID:-}"
  stop_pid "${LB_TCP_PID:-}"
  stop_pid "${WORKER_A_PID:-}"
  stop_pid "${WORKER_B_PID:-}"
  stop_pid "${MOCK_OPENAI_PID:-}"
  stop_pid "${MOCK_CLAUDE_PID:-}"
  stop_pid "${KEEPER_A_PID:-}"
  stop_pid "${KEEPER_B_PID:-}"
}

on_exit() {
  if [[ "${STARTUP_IN_PROGRESS:-0}" == "1" ]]; then
    startup_cleanup
  fi
}

trap on_exit EXIT

COMMAND="${1:-}"
if [[ -z "${COMMAND}" ]]; then
  usage >&2
  exit 1
fi
shift || true

case "${COMMAND}" in
  up)
    while [[ $# -gt 0 ]]; do
      case "$1" in
        --postgres-dsn)
          POSTGRES_DSN="$2"
          POSTGRES_FROM_DEFAULT=0
          shift 2
          ;;
        --redis-url)
          REDIS_URL="$2"
          REDIS_FROM_DEFAULT=0
          shift 2
          ;;
        --skip-build)
          SKIP_BUILD=1
          shift
          ;;
        --replace)
          REPLACE=1
          shift
          ;;
        -h|--help)
          usage
          exit 0
          ;;
        *)
          echo "Unknown option for up: $1" >&2
          usage >&2
          exit 1
          ;;
      esac
    done
    if [[ "${POSTGRES_FROM_DEFAULT}" == "1" ]]; then
      wait_tcp "127.0.0.1" "${DOCKER_POSTGRES_PORT}" 6 || {
        echo "ERROR: default Postgres dependency not reachable on 127.0.0.1:${DOCKER_POSTGRES_PORT}. Start bash ./scripts/cluster_docker.sh up --deps-only first or pass --postgres-dsn." >&2
        exit 1
      }
      ensure_default_postgres_db || {
        echo "ERROR: could not ensure default Postgres database ${DEFAULT_POSTGRES_DB}. Start bash ./scripts/cluster_docker.sh up --deps-only first or pass --postgres-dsn." >&2
        exit 1
      }
    fi
    if [[ "${REDIS_FROM_DEFAULT}" == "1" ]]; then
      wait_tcp "127.0.0.1" "${DOCKER_REDIS_PORT}" 6 || {
        echo "ERROR: default Redis dependency not reachable on 127.0.0.1:${DOCKER_REDIS_PORT}. Start bash ./scripts/cluster_docker.sh up --deps-only first or pass --redis-url." >&2
        exit 1
      }
    fi
    mkdir -p "${RUN_DIR}" "${LOG_DIR}" "${DATA_DIR}"
    if load_state && any_running; then
      if [[ "${REPLACE}" == "1" ]]; then
        bash "${ROOT_DIR}/scripts/cluster_local.sh" stop >/dev/null
      else
        echo "local cluster is already running. Use 'bash ./scripts/cluster_local.sh status' or pass --replace." >&2
        exit 1
      fi
    fi

    unset MOCK_OPENAI_PORT MOCK_CLAUDE_PORT WORKER_A_LHTTP_PORT WORKER_A_CHTTPS_PORT WORKER_A_DASH_PORT
    unset WORKER_B_LHTTP_PORT WORKER_B_CHTTPS_PORT WORKER_B_DASH_PORT LB_LHTTP_PORT LB_CHTTPS_PORT
    STARTUP_IN_PROGRESS=1

    CLUSTER_ID="cluster-local-$(date +%s)-$RANDOM"
    MOCK_OPENAI_PORT="${MOCK_OPENAI_PORT:-28910}"
    MOCK_CLAUDE_PORT="${MOCK_CLAUDE_PORT:-28911}"
    WORKER_A_LHTTP_PORT="${WORKER_A_LHTTP_PORT:-28790}"
    WORKER_A_CHTTPS_PORT="${WORKER_A_CHTTPS_PORT:-28791}"
    WORKER_A_DASH_PORT="${WORKER_A_DASH_PORT:-28801}"
    WORKER_B_LHTTP_PORT="${WORKER_B_LHTTP_PORT:-28792}"
    WORKER_B_CHTTPS_PORT="${WORKER_B_CHTTPS_PORT:-28793}"
    WORKER_B_DASH_PORT="${WORKER_B_DASH_PORT:-28802}"
    LB_LHTTP_PORT="${LB_LHTTP_PORT:-28780}"
    LB_CHTTPS_PORT="${LB_CHTTPS_PORT:-28781}"

    WORKER_A_CFG="${RUN_DIR}/worker-a.yaml"
    WORKER_B_CFG="${RUN_DIR}/worker-b.yaml"
    WORKER_A_PIPE="${RUN_DIR}/worker-a.pipe"
    WORKER_B_PIPE="${RUN_DIR}/worker-b.pipe"
    WORKER_A_STDOUT="${LOG_DIR}/worker-a.stdout.log"
    WORKER_A_STDERR="${LOG_DIR}/worker-a.stderr.log"
    WORKER_B_STDOUT="${LOG_DIR}/worker-b.stdout.log"
    WORKER_B_STDERR="${LOG_DIR}/worker-b.stderr.log"
    MOCK_OPENAI_LOG="${LOG_DIR}/mock-openai.log"
    MOCK_CLAUDE_LOG="${LOG_DIR}/mock-claude.log"
    LB_HTTP_LOG="${LOG_DIR}/lb-http.log"
    LB_TCP_LOG="${LOG_DIR}/lb-tcp.log"

    rm -f "${LOG_DIR}"/*.log 2>/dev/null || true
    render_helper_scripts
    render_worker_config worker-a "${WORKER_A_LHTTP_PORT}" "${WORKER_A_CHTTPS_PORT}" "${WORKER_A_DASH_PORT}" "${DATA_DIR}/worker-a-audit.db" "${WORKER_A_CFG}"
    render_worker_config worker-b "${WORKER_B_LHTTP_PORT}" "${WORKER_B_CHTTPS_PORT}" "${WORKER_B_DASH_PORT}" "${DATA_DIR}/worker-b-audit.db" "${WORKER_B_CFG}"
    build_binaries
    bootstrap_default_runtime

    nohup "${PYTHON_BIN}" "${RUN_DIR}/mock_server.py" "${MOCK_OPENAI_PORT}" openai >"${MOCK_OPENAI_LOG}" 2>&1 &
    MOCK_OPENAI_PID=$!
    nohup "${PYTHON_BIN}" "${RUN_DIR}/mock_server.py" "${MOCK_CLAUDE_PORT}" claude >"${MOCK_CLAUDE_LOG}" 2>&1 &
    MOCK_CLAUDE_PID=$!
    wait_url "http://127.0.0.1:${MOCK_OPENAI_PORT}/healthz" || {
      echo "mock-openai did not become ready" >&2
      exit 1
    }
    wait_url "http://127.0.0.1:${MOCK_CLAUDE_PORT}/healthz" || {
      echo "mock-claude did not become ready" >&2
      exit 1
    }

    KEEPER_A_PID="$(start_fifo_keeper "${WORKER_A_PIPE}")"
    KEEPER_B_PID="$(start_fifo_keeper "${WORKER_B_PIPE}")"
    WORKER_A_PID="$(start_worker "${WORKER_A_CFG}" "${WORKER_A_PIPE}" "${WORKER_A_STDOUT}" "${WORKER_A_STDERR}")"
    WORKER_B_PID="$(start_worker "${WORKER_B_CFG}" "${WORKER_B_PIPE}" "${WORKER_B_STDOUT}" "${WORKER_B_STDERR}")"

    wait_url "http://127.0.0.1:${WORKER_A_DASH_PORT}/readyz" "${TOKEN}" || {
      echo "worker-a dashboard not ready" >&2
      exit 1
    }
    wait_url "http://127.0.0.1:${WORKER_B_DASH_PORT}/readyz" "${TOKEN}" || {
      echo "worker-b dashboard not ready" >&2
      exit 1
    }
    wait_url "http://127.0.0.1:${WORKER_A_LHTTP_PORT}/healthz" || {
      echo "worker-a l-http not ready" >&2
      exit 1
    }
    wait_url "http://127.0.0.1:${WORKER_B_LHTTP_PORT}/healthz" || {
      echo "worker-b l-http not ready" >&2
      exit 1
    }

    nohup "${PYTHON_BIN}" "${RUN_DIR}/http_lb.py" "${LB_LHTTP_PORT}" \
      "127.0.0.1:${WORKER_A_LHTTP_PORT}" "127.0.0.1:${WORKER_B_LHTTP_PORT}" >"${LB_HTTP_LOG}" 2>&1 &
    LB_HTTP_PID=$!
    nohup "${PYTHON_BIN}" "${RUN_DIR}/tcp_lb.py" "${LB_CHTTPS_PORT}" \
      "127.0.0.1:${WORKER_A_CHTTPS_PORT}" "127.0.0.1:${WORKER_B_CHTTPS_PORT}" >"${LB_TCP_LOG}" 2>&1 &
    LB_TCP_PID=$!
    wait_url "http://127.0.0.1:${LB_LHTTP_PORT}/healthz" || {
      echo "local l-http lb not ready" >&2
      exit 1
    }

    bash "${ROOT_DIR}/scripts/check_cluster_support.sh" \
      --url "http://127.0.0.1:${WORKER_A_DASH_PORT}" \
      --token "${TOKEN}" \
      --scope node-local \
      --expect-supported true \
      --require-node-count 2 \
      --max-stale-nodes 0 >/dev/null
    bash "${ROOT_DIR}/scripts/check_cluster_support.sh" \
      --url "http://127.0.0.1:${WORKER_B_DASH_PORT}" \
      --token "${TOKEN}" \
      --scope node-local \
      --expect-supported true \
      --require-node-count 2 \
      --max-stale-nodes 0 >/dev/null

    save_state
    STARTUP_IN_PROGRESS=0
    print_endpoints
    ;;
  stop)
    if [[ $# -gt 0 ]]; then
      echo "stop does not accept extra options" >&2
      exit 1
    fi
    load_state || {
      echo "local cluster state not found: ${STATE_FILE}" >&2
      exit 0
    }
    stop_pid "${LB_HTTP_PID:-}"
    stop_pid "${LB_TCP_PID:-}"
    stop_pid "${WORKER_A_PID:-}"
    stop_pid "${WORKER_B_PID:-}"
    stop_pid "${MOCK_OPENAI_PID:-}"
    stop_pid "${MOCK_CLAUDE_PID:-}"
    stop_pid "${KEEPER_A_PID:-}"
    stop_pid "${KEEPER_B_PID:-}"
    print_endpoints
    echo "local cluster stopped; logs and data preserved under ${STATE_DIR}"
    ;;
  status)
    if [[ $# -gt 0 ]]; then
      echo "status does not accept extra options" >&2
      exit 1
    fi
    load_state || {
      echo "local cluster state not found: ${STATE_FILE}" >&2
      exit 0
    }
    print_endpoints
    for item in \
      "mock-openai:${MOCK_OPENAI_PID:-}:${MOCK_OPENAI_LOG:-}" \
      "mock-claude:${MOCK_CLAUDE_PID:-}:${MOCK_CLAUDE_LOG:-}" \
      "worker-a:${WORKER_A_PID:-}:${WORKER_A_STDERR:-}" \
      "worker-b:${WORKER_B_PID:-}:${WORKER_B_STDERR:-}" \
      "lb-http:${LB_HTTP_PID:-}:${LB_HTTP_LOG:-}" \
      "lb-tcp:${LB_TCP_PID:-}:${LB_TCP_LOG:-}"; do
      name="${item%%:*}"
      rest="${item#*:}"
      pid="${rest%%:*}"
      log_path="${rest#*:}"
      if process_alive "${pid}"; then
        echo "${name}: running (pid=${pid})"
      else
        echo "${name}: stopped${pid:+ (pid=${pid})}"
        if [[ -n "${log_path}" && -f "${log_path}" ]]; then
          echo "  log_tail:"
          tail -n 5 "${log_path}" | sed 's/^/    /'
        fi
      fi
    done
    if curl -fsS "http://127.0.0.1:${LB_LHTTP_PORT}/healthz" >/dev/null 2>&1; then
      echo "lb_lhttp_health: ok"
    else
      echo "lb_lhttp_health: failed"
    fi
    ;;
  logs)
    FOLLOW=0
    while [[ $# -gt 0 ]]; do
      case "$1" in
        -f|--follow)
          FOLLOW=1
          shift
          ;;
        -h|--help)
          usage
          exit 0
          ;;
        *)
          echo "Unknown option for logs: $1" >&2
          usage >&2
          exit 1
          ;;
      esac
    done
    show_logs "${FOLLOW}"
    ;;
  -h|--help|help)
    usage
    ;;
  *)
    echo "Unknown command: ${COMMAND}" >&2
    usage >&2
    exit 1
    ;;
esac

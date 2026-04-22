#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
COMPOSE_FILE="${COMPOSE_FILE:-${ROOT_DIR}/deploy/cluster/docker-compose.yaml}"
STATE_DIR="${STATE_DIR:-${ROOT_DIR}/.cluster/docker}"
STATE_FILE="${STATE_DIR}/state.env"
GENERATED_DIR="${STATE_DIR}/generated"
PROJECT="${PROJECT:-indie-cluster-dev}"
generate_token() {
  if command -v openssl >/dev/null 2>&1; then
    openssl rand -hex 18
  else
    printf 'indie-%s-%s' "$(date +%s)" "$$"
  fi
}

TOKEN="${TOKEN:-$(generate_token)}"
LHTTP_PORT="${CLUSTER_LHTTP_HOST_PORT:-27780}"
CHTTPS_PORT="${CLUSTER_CHTTPS_HOST_PORT:-27781}"
DASH_A_PORT="${CLUSTER_DASH_A_HOST_PORT:-27801}"
DASH_B_PORT="${CLUSTER_DASH_B_HOST_PORT:-27802}"
POSTGRES_PORT="${CLUSTER_POSTGRES_HOST_PORT:-25432}"
REDIS_PORT="${CLUSTER_REDIS_HOST_PORT:-26379}"
UPSTREAM_MODE="${CLUSTER_UPSTREAM_MODE:-real}"
BUILD_MODE="${CLUSTER_BUILD_MODE:-auto}"
WORKER_A_CONFIG="${CLUSTER_WORKER_A_CONFIG:-${GENERATED_DIR}/worker-a.yaml}"
WORKER_B_CONFIG="${CLUSTER_WORKER_B_CONFIG:-${GENERATED_DIR}/worker-b.yaml}"
COMPOSE_OVERRIDE_FILE="${CLUSTER_COMPOSE_OVERRIDE_FILE:-}"
CLUSTER_WORKER_RUNTIME_IMAGE="${CLUSTER_WORKER_RUNTIME_IMAGE:-nginx:1.27-alpine}"
GOCACHE="${GOCACHE:-/tmp/indie-go-build-cache}"

usage() {
  cat <<'USAGE'
Usage:
  bash ./scripts/cluster_docker.sh <up|stop|down|status|logs> [options]

Commands:
  up       Start the Docker cluster in the background
  stop     Stop containers but keep them, volumes, and data
  down     Remove containers; add --purge to also remove volumes
  status   Show compose status and fixed endpoints
  logs     Show compose logs; add -f to follow

Options:
  --skip-build              Reuse existing images when running `up`
  --build-mode auto|image|host-prebuilt
                            auto=try docker build first, then fallback to host-built linux binaries mounted into containers
  --deps-only               Only start/stop shared Postgres and Redis
  --no-wait                 Return immediately after compose reports started
  --upstream-mode real|mock real=bootstrap only, mock=also start demo upstream containers
  --purge                   Only valid with `down`; also remove named volumes
  -f, --follow              Only valid with `logs`; follow log output
  -h, --help                Show help

Environment:
  PROJECT / COMPOSE_FILE
  CLUSTER_LHTTP_HOST_PORT / CLUSTER_CHTTPS_HOST_PORT
  CLUSTER_DASH_A_HOST_PORT / CLUSTER_DASH_B_HOST_PORT
  CLUSTER_POSTGRES_HOST_PORT / CLUSTER_REDIS_HOST_PORT
  CLUSTER_UPSTREAM_MODE=real|mock
  CLUSTER_BUILD_MODE=auto|image|host-prebuilt
  TOKEN
USAGE
}

validate_mode() {
  case "${UPSTREAM_MODE}" in
    real|mock) ;;
    *)
      echo "unsupported upstream mode: ${UPSTREAM_MODE}" >&2
      exit 1
      ;;
  esac
}

wait_tcp() {
  local host="$1"
  local port="$2"
  local attempts="${3:-60}"
  local i
  for i in $(seq 1 "${attempts}"); do
    if (echo >"/dev/tcp/${host}/${port}") >/dev/null 2>&1; then
      return 0
    fi
    sleep 1
  done
  return 1
}

wait_url() {
  local url="$1"
  local auth="${2:-}"
  local i
  for i in $(seq 1 120); do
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

compose() {
  local compose_args=(-f "${COMPOSE_FILE}")
  if [[ -n "${COMPOSE_OVERRIDE_FILE:-}" && -f "${COMPOSE_OVERRIDE_FILE}" ]]; then
    compose_args+=(-f "${COMPOSE_OVERRIDE_FILE}")
  fi
  if [[ "${UPSTREAM_MODE}" == "mock" ]]; then
    COMPOSE_PROJECT_NAME="${PROJECT}"     CLUSTER_LHTTP_HOST_PORT="${LHTTP_PORT}"     CLUSTER_CHTTPS_HOST_PORT="${CHTTPS_PORT}"     CLUSTER_DASH_A_HOST_PORT="${DASH_A_PORT}"     CLUSTER_DASH_B_HOST_PORT="${DASH_B_PORT}"     CLUSTER_POSTGRES_HOST_PORT="${POSTGRES_PORT}"     CLUSTER_REDIS_HOST_PORT="${REDIS_PORT}"     CLUSTER_WORKER_A_CONFIG="${WORKER_A_CONFIG}"     CLUSTER_WORKER_B_CONFIG="${WORKER_B_CONFIG}"     docker compose --profile mock "${compose_args[@]}" "$@"
    return
  fi
  COMPOSE_PROJECT_NAME="${PROJECT}"   CLUSTER_LHTTP_HOST_PORT="${LHTTP_PORT}"   CLUSTER_CHTTPS_HOST_PORT="${CHTTPS_PORT}"   CLUSTER_DASH_A_HOST_PORT="${DASH_A_PORT}"   CLUSTER_DASH_B_HOST_PORT="${DASH_B_PORT}"   CLUSTER_POSTGRES_HOST_PORT="${POSTGRES_PORT}"   CLUSTER_REDIS_HOST_PORT="${REDIS_PORT}"   CLUSTER_WORKER_A_CONFIG="${WORKER_A_CONFIG}"   CLUSTER_WORKER_B_CONFIG="${WORKER_B_CONFIG}"   docker compose "${compose_args[@]}" "$@"
}

host_goarch() {
  case "$(uname -m)" in
    x86_64|amd64)
      echo amd64
      ;;
    arm64|aarch64)
      echo arm64
      ;;
    *)
      echo "unsupported host architecture for host-prebuilt mode: $(uname -m)" >&2
      exit 1
      ;;
  esac
}

prepare_host_prebuilt_override() {
  local goarch prebuilt_dir
  goarch="$(host_goarch)"
  prebuilt_dir="${GENERATED_DIR}/prebuilt"
  mkdir -p "${prebuilt_dir}"
  echo "building host-prebuilt cluster binaries for linux/${goarch}..."
  (
    cd "${ROOT_DIR}"
    export GOCACHE="${GOCACHE}"
    CGO_ENABLED=0 GOOS=linux GOARCH="${goarch}" go build -trimpath -ldflags="-s -w" -o "${prebuilt_dir}/indie" ./cmd/indie
    CGO_ENABLED=0 GOOS=linux GOARCH="${goarch}" go build -trimpath -ldflags="-s -w" -o "${prebuilt_dir}/demo-mcp" ./cmd/demo-mcp
  )
  chmod +x "${prebuilt_dir}/indie" "${prebuilt_dir}/demo-mcp"
  COMPOSE_OVERRIDE_FILE="${GENERATED_DIR}/docker-compose.prebuilt.yaml"
  cat >"${COMPOSE_OVERRIDE_FILE}" <<YAML
services:
  indie-a:
    build: null
    image: ${CLUSTER_WORKER_RUNTIME_IMAGE}
    volumes:
      - ${prebuilt_dir}/indie:/usr/local/bin/indie:ro
      - ${prebuilt_dir}/demo-mcp:/usr/local/bin/demo-mcp:ro
  indie-b:
    build: null
    image: ${CLUSTER_WORKER_RUNTIME_IMAGE}
    volumes:
      - ${prebuilt_dir}/indie:/usr/local/bin/indie:ro
      - ${prebuilt_dir}/demo-mcp:/usr/local/bin/demo-mcp:ro
YAML
}

start_cluster_workers() {
  if [[ "${SKIP_BUILD}" == "1" ]]; then
    compose up -d
    return
  fi

  case "${BUILD_MODE}" in
    host-prebuilt)
      prepare_host_prebuilt_override
      compose up -d
      ;;
    image)
      compose up -d --build
      ;;
    auto)
      if compose up -d --build; then
        return
      fi
      echo "docker image build path failed, retrying with host-prebuilt runtime..." >&2
      compose down --remove-orphans >/dev/null 2>&1 || true
      compose up -d postgres redis
      bootstrap_default_runtime
      prepare_host_prebuilt_override
      compose up -d
      ;;
    *)
      echo "unsupported build mode: ${BUILD_MODE}" >&2
      exit 1
      ;;
  esac
}

write_worker_config() {
  local node_id="$1"
  local output_path="$2"
  local chtps_allowlist=""

  if [[ "${UPSTREAM_MODE}" == "mock" ]]; then
    chtps_allowlist=$(cat <<'LIST'
      - api.openai.com
      - auth.openai.com
      - api.anthropic.com
      - mock-openai.local
      - mock-claude.local
LIST
)
  else
    chtps_allowlist=$(cat <<'LIST'
      - api.openai.com
      - auth.openai.com
      - api.anthropic.com
LIST
)
  fi

  mkdir -p "$(dirname "${output_path}")"
  cat >"${output_path}" <<YAML
protocol: auto
policy_file: /etc/indie/policy.default.yaml

deployment:
  mode: clustered-active-active
  node_id: ${node_id}
  cluster_id: docker-cluster

channels:
  l_ipc:
    listen: ""
  l_http:
    listen: 0.0.0.0:17780
    max_body_bytes: 8388608
  c_https:
    listen: 0.0.0.0:17781
    max_body_bytes: 2097152
    allowlist:
${chtps_allowlist}
    ca_cert_path: /var/lib/indie/certs/indie_ca.crt
    ca_key_path: /var/lib/indie/certs/indie_ca.key
    leaf_ttl_seconds: 600

audit:
  sqlite_path: /var/lib/indie/audit.db
  retention_days: 30
  max_size_gb: 5
  buffer: 2048

storage:
  shared_state:
    driver: postgres
    postgres_dsn: postgres://indie:indie@postgres:5432/indie?sslmode=disable
  coordination:
    driver: redis
    redis_url: redis://redis:6379/0
    prefix: indie:cluster-demo
    lock_ttl_seconds: 15

console:
  listen: 0.0.0.0:17800
  access_token: ${TOKEN}
  auto_generate_token: false

sessions:
  window_seconds: 300
  max_sessions: 10000
  session_ttl_min: 30
  max_events_window: 4096

pricing:
  file: /etc/indie/pricing.json
  max_stale_days: 7
  refresh_seconds: 3600
  request_timeout_seconds: 3
  signature_header: X-Price-Signature

enterprise:
  enabled: false
YAML
}

bootstrap_default_runtime() {
  local i
  wait_tcp "127.0.0.1" "${POSTGRES_PORT}" 60 || {
    echo "docker postgres not ready on host port ${POSTGRES_PORT}" >&2
    exit 1
  }
  for i in $(seq 1 60); do
    if compose exec -T postgres pg_isready -U indie -d indie >/dev/null 2>&1; then
      break
    fi
    sleep 1
  done
  if ! compose exec -T postgres pg_isready -U indie -d indie >/dev/null 2>&1; then
    echo "docker postgres service is not ready for bootstrap" >&2
    exit 1
  fi
  compose exec -T postgres psql -U indie -d indie -v ON_ERROR_STOP=1 -f /docker-entrypoint-initdb.d/00_runtime_shared_state_schema.sql >/dev/null
  compose exec -T postgres psql -U indie -d indie -v ON_ERROR_STOP=1 -f /docker-entrypoint-initdb.d/05_runtime_defaults_seed.sql >/dev/null
  compose exec -T postgres psql -U indie -d indie -v ON_ERROR_STOP=1 -f /docker-entrypoint-initdb.d/10_policy_active_default_seed.sql >/dev/null
}

generate_worker_configs() {
  validate_mode
  write_worker_config "docker-a" "${WORKER_A_CONFIG}"
  write_worker_config "docker-b" "${WORKER_B_CONFIG}"
}

save_state() {
  mkdir -p "${STATE_DIR}"
  cat >"${STATE_FILE}" <<STATE
PROJECT=${PROJECT}
COMPOSE_FILE=${COMPOSE_FILE}
TOKEN=${TOKEN}
LHTTP_PORT=${LHTTP_PORT}
CHTTPS_PORT=${CHTTPS_PORT}
DASH_A_PORT=${DASH_A_PORT}
DASH_B_PORT=${DASH_B_PORT}
POSTGRES_PORT=${POSTGRES_PORT}
REDIS_PORT=${REDIS_PORT}
STATE_DIR=${STATE_DIR}
GENERATED_DIR=${GENERATED_DIR}
UPSTREAM_MODE=${UPSTREAM_MODE}
BUILD_MODE=${BUILD_MODE}
COMPOSE_OVERRIDE_FILE=${COMPOSE_OVERRIDE_FILE}
WORKER_A_CONFIG=${WORKER_A_CONFIG}
WORKER_B_CONFIG=${WORKER_B_CONFIG}
STATE
}

load_state() {
  if [[ -f "${STATE_FILE}" ]]; then
    # shellcheck disable=SC1090
    source "${STATE_FILE}"
  fi
}

print_endpoints() {
  cat <<INFO
mode: docker
upstream_mode: ${UPSTREAM_MODE}
build_mode: ${BUILD_MODE}
runtime_config_source: dashboard/shared-db
project: ${PROJECT}
lb_lhttp: http://127.0.0.1:${LHTTP_PORT}
lb_chttps: http://127.0.0.1:${CHTTPS_PORT}
dashboard_a: http://127.0.0.1:${DASH_A_PORT}/
dashboard_b: http://127.0.0.1:${DASH_B_PORT}/
shared_state_driver: postgres
shared_postgres_dsn: postgres://indie:indie@127.0.0.1:${POSTGRES_PORT}/indie?sslmode=disable
coord_redis_url: redis://127.0.0.1:${REDIS_PORT}/0
dashboard_login: admin / admin (first boot only; rotate immediately)
compat_access_token: ${TOKEN}
compose_file: ${COMPOSE_FILE}
worker_a_config: ${WORKER_A_CONFIG}
worker_b_config: ${WORKER_B_CONFIG}
single_entry: configure in Dashboard -> Settings (runtime DB-backed)
mock_upstreams: $(if [[ "${UPSTREAM_MODE}" == "mock" ]]; then echo started; else echo disabled; fi)
INFO
}

COMMAND="${1:-}"
if [[ -z "${COMMAND}" ]]; then
  usage >&2
  exit 1
fi
shift || true

case "${COMMAND}" in
  up)
    SKIP_BUILD=0
    WAIT_READY=1
    DEPS_ONLY=0
    while [[ $# -gt 0 ]]; do
      case "$1" in
        --skip-build)
          SKIP_BUILD=1
          shift
          ;;
        --deps-only)
          DEPS_ONLY=1
          shift
          ;;
        --no-wait)
          WAIT_READY=0
          shift
          ;;
        --upstream-mode)
          UPSTREAM_MODE="$2"
          shift 2
          ;;
        --build-mode)
          BUILD_MODE="$2"
          shift 2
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
    validate_mode
    if [[ "${DEPS_ONLY}" != "1" ]]; then
      generate_worker_configs
    fi
    if [[ "${DEPS_ONLY}" == "1" ]]; then
      compose up -d postgres redis
    else
      compose up -d postgres redis
      bootstrap_default_runtime
      start_cluster_workers
    fi
    if [[ "${WAIT_READY}" == "1" ]]; then
      if [[ "${DEPS_ONLY}" == "1" ]]; then
        wait_tcp "127.0.0.1" "${POSTGRES_PORT}" 30 || {
          echo "docker postgres not ready on host port ${POSTGRES_PORT}" >&2
          exit 1
        }
        wait_tcp "127.0.0.1" "${REDIS_PORT}" 30 || {
          echo "docker redis not ready on host port ${REDIS_PORT}" >&2
          exit 1
        }
      else
        wait_tcp "127.0.0.1" "${REDIS_PORT}" 30 || {
          echo "docker redis not ready on host port ${REDIS_PORT}" >&2
          exit 1
        }
        wait_url "http://127.0.0.1:${DASH_A_PORT}/readyz" "${TOKEN}" || {
          echo "worker-a dashboard not ready" >&2
          exit 1
        }
        wait_url "http://127.0.0.1:${DASH_B_PORT}/readyz" "${TOKEN}" || {
          echo "worker-b dashboard not ready" >&2
          exit 1
        }
        wait_url "http://127.0.0.1:${LHTTP_PORT}/healthz" || {
          echo "docker LB l-http not ready" >&2
          exit 1
        }
      fi
    fi
    save_state
    print_endpoints
    ;;
  stop)
    load_state || true
    DEPS_ONLY=0
    while [[ $# -gt 0 ]]; do
      case "$1" in
        --deps-only)
          DEPS_ONLY=1
          shift
          ;;
        -h|--help)
          usage
          exit 0
          ;;
        *)
          echo "Unknown option for stop: $1" >&2
          usage >&2
          exit 1
          ;;
      esac
    done
    if [[ "${DEPS_ONLY}" == "1" ]]; then
      compose stop postgres redis
    else
      compose stop
    fi
    print_endpoints
    ;;
  down)
    load_state || true
    PURGE=0
    while [[ $# -gt 0 ]]; do
      case "$1" in
        --purge)
          PURGE=1
          shift
          ;;
        -h|--help)
          usage
          exit 0
          ;;
        *)
          echo "Unknown option for down: $1" >&2
          usage >&2
          exit 1
          ;;
      esac
    done
    if [[ "${PURGE}" == "1" ]]; then
      compose down -v --remove-orphans
      rm -f "${STATE_FILE}"
    else
      compose down --remove-orphans
    fi
    print_endpoints
    ;;
  status)
    load_state || true
    if [[ $# -gt 0 ]]; then
      echo "status does not accept extra options" >&2
      exit 1
    fi
    print_endpoints
    compose ps
    ;;
  logs)
    load_state || true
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
    if [[ "${FOLLOW}" == "1" ]]; then
      compose logs -f --tail=200
    else
      compose logs --tail=200
    fi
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

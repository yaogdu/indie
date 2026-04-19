#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
COMPOSE_FILE="${COMPOSE_FILE:-${ROOT_DIR}/deploy/cluster/docker-compose.yaml}"
STATE_DIR="${STATE_DIR:-${ROOT_DIR}/.cluster/docker}"
STATE_FILE="${STATE_DIR}/state.env"
PROJECT="${PROJECT:-indie-cluster-dev}"
TOKEN="${TOKEN:-cluster-demo-token}"
LHTTP_PORT="${CLUSTER_LHTTP_HOST_PORT:-27780}"
CHTTPS_PORT="${CLUSTER_CHTTPS_HOST_PORT:-27781}"
DASH_A_PORT="${CLUSTER_DASH_A_HOST_PORT:-27801}"
DASH_B_PORT="${CLUSTER_DASH_B_HOST_PORT:-27802}"
POSTGRES_PORT="${CLUSTER_POSTGRES_HOST_PORT:-25432}"
REDIS_PORT="${CLUSTER_REDIS_HOST_PORT:-26379}"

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
  --skip-build    Reuse existing images when running `up`
  --deps-only     Only start/stop shared Postgres and Redis
  --no-wait       Return immediately after compose reports started
  --purge         Only valid with `down`; also remove named volumes
  -f, --follow    Only valid with `logs`; follow log output
  -h, --help      Show help

Environment:
  PROJECT / COMPOSE_FILE
  CLUSTER_LHTTP_HOST_PORT / CLUSTER_CHTTPS_HOST_PORT
  CLUSTER_DASH_A_HOST_PORT / CLUSTER_DASH_B_HOST_PORT
  CLUSTER_POSTGRES_HOST_PORT / CLUSTER_REDIS_HOST_PORT
  TOKEN
USAGE
}

wait_tcp() {
  local host="$1"
  local port="$2"
  local attempts="${3:-60}"
  for _ in $(seq 1 "${attempts}"); do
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

compose() {
  COMPOSE_PROJECT_NAME="${PROJECT}" \
  CLUSTER_LHTTP_HOST_PORT="${LHTTP_PORT}" \
  CLUSTER_CHTTPS_HOST_PORT="${CHTTPS_PORT}" \
  CLUSTER_DASH_A_HOST_PORT="${DASH_A_PORT}" \
  CLUSTER_DASH_B_HOST_PORT="${DASH_B_PORT}" \
  CLUSTER_POSTGRES_HOST_PORT="${POSTGRES_PORT}" \
  CLUSTER_REDIS_HOST_PORT="${REDIS_PORT}" \
  docker compose -f "${COMPOSE_FILE}" "$@"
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
project: ${PROJECT}
lb_lhttp: http://127.0.0.1:${LHTTP_PORT}
lb_chttps: http://127.0.0.1:${CHTTPS_PORT}
dashboard_a: http://127.0.0.1:${DASH_A_PORT}/?token=${TOKEN}
dashboard_b: http://127.0.0.1:${DASH_B_PORT}/?token=${TOKEN}
shared_postgres_dsn: postgres://indie:indie@127.0.0.1:${POSTGRES_PORT}/indie?sslmode=disable
coord_redis_url: redis://127.0.0.1:${REDIS_PORT}/0
token: ${TOKEN}
compose_file: ${COMPOSE_FILE}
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
    if [[ "${DEPS_ONLY}" == "1" ]]; then
      compose up -d postgres redis
    elif [[ "${SKIP_BUILD}" == "1" ]]; then
      compose up -d
    else
      compose up -d --build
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

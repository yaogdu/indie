#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "$0")/.." && pwd -P)"
SCHEMA_FILE="${ROOT_DIR}/deploy/postgres/00_runtime_shared_state_schema.sql"
RUNTIME_SEED_FILE="${ROOT_DIR}/deploy/postgres/05_runtime_defaults_seed.sql"
POLICY_SEED_FILE="${ROOT_DIR}/deploy/postgres/10_policy_active_default_seed.sql"
DSN=""
CONFIG_PATH=""
INDIE_BIN=""
APPLY_DEFAULT_SEEDS=1

usage() {
  cat <<USAGE
Usage:
  bash ./scripts/bootstrap_runtime_postgres.sh --dsn <postgres-dsn> [--config <worker-config>] [--indie-bin <path>]
  bash ./scripts/bootstrap_runtime_postgres.sh --dsn <postgres-dsn> --defaults-only

Behavior:
  - Always applies the shared-state schema SQL.
  - Without --config, applies the committed default runtime + policy seed SQL.
  - With --config, skips the static default seeds and syncs runtime documents from that config via 'indie runtime migrate --strip-yaml=false'.

Options:
  --dsn <dsn>              Target Postgres DSN.
  --config <path>          Config to sync into Postgres as the initial runtime baseline.
  --indie-bin <path>       indie binary to use for runtime migrate. Defaults to ./bin/indie if executable, else 'go run ./cmd/indie'.
  --defaults-only          Apply schema + committed default runtime/policy seed SQL, without config sync.
  --policy-seed-only       Deprecated alias for --defaults-only.
  -h, --help               Show this help.
USAGE
}

resolve_path() {
  local input="$1"
  if [[ "${input}" = /* ]]; then
    printf '%s\n' "${input}"
    return 0
  fi
  local dir
  dir="$(cd "$(dirname "${input}")" && pwd -P)"
  printf '%s/%s\n' "${dir}" "$(basename "${input}")"
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --dsn)
      DSN="$2"
      shift 2
      ;;
    --config)
      CONFIG_PATH="$2"
      shift 2
      ;;
    --indie-bin)
      INDIE_BIN="$2"
      shift 2
      ;;
    --defaults-only|--policy-seed-only)
      CONFIG_PATH=""
      APPLY_DEFAULT_SEEDS=1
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

if [[ -z "${DSN}" ]]; then
  echo "ERROR: --dsn is required." >&2
  usage >&2
  exit 1
fi
if ! command -v psql >/dev/null 2>&1; then
  echo "ERROR: psql is required on PATH." >&2
  exit 1
fi
if [[ -n "${CONFIG_PATH}" ]]; then
  CONFIG_PATH="$(resolve_path "${CONFIG_PATH}")"
  if [[ ! -f "${CONFIG_PATH}" ]]; then
    echo "ERROR: config not found: ${CONFIG_PATH}" >&2
    exit 1
  fi
  APPLY_DEFAULT_SEEDS=0
fi
for path in "${SCHEMA_FILE}" "${RUNTIME_SEED_FILE}" "${POLICY_SEED_FILE}"; do
  if [[ ! -f "${path}" ]]; then
    echo "ERROR: required SQL artifact not found: ${path}" >&2
    exit 1
  fi
done

psql "${DSN}" -v ON_ERROR_STOP=1 -f "${SCHEMA_FILE}" >/dev/null

echo "Applied schema: ${SCHEMA_FILE}"

if [[ "${APPLY_DEFAULT_SEEDS}" == "1" ]]; then
  psql "${DSN}" -v ON_ERROR_STOP=1 -f "${RUNTIME_SEED_FILE}" >/dev/null
  echo "Applied runtime seed: ${RUNTIME_SEED_FILE}"
  psql "${DSN}" -v ON_ERROR_STOP=1 -f "${POLICY_SEED_FILE}" >/dev/null
  echo "Applied policy seed: ${POLICY_SEED_FILE}"
fi

if [[ -n "${CONFIG_PATH}" ]]; then
  if [[ -z "${INDIE_BIN}" ]]; then
    if [[ -x "${ROOT_DIR}/bin/indie" ]]; then
      INDIE_BIN="${ROOT_DIR}/bin/indie"
    fi
  fi
  pushd "${ROOT_DIR}" >/dev/null
  if [[ -n "${INDIE_BIN}" ]]; then
    "${INDIE_BIN}" runtime migrate --config "${CONFIG_PATH}" --strip-yaml=false >/dev/null
  else
    GOCACHE="${GOCACHE:-/tmp/indie-go-cache}" go run ./cmd/indie runtime migrate --config "${CONFIG_PATH}" --strip-yaml=false >/dev/null
  fi
  popd >/dev/null
  echo "Synced runtime documents from config: ${CONFIG_PATH}"
fi

echo "Bootstrap complete."

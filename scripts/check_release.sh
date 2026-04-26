#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
KEEP_LOGS="${KEEP_LOGS:-0}"
SKIP_CLUSTER=0
SKIP_PERF=0
ALLOW_DIRTY=0
SCENARIO_ARGS=()
CLUSTER_MODE="auto"
CLUSTER_SHARED_POSTGRES_DSN="${CLUSTER_SHARED_POSTGRES_DSN:-${INDIE_CLUSTER_POSTGRES_DSN:-}}"
CLUSTER_COORD_REDIS_URL="${CLUSTER_COORD_REDIS_URL:-${INDIE_CLUSTER_REDIS_URL:-}}"

usage() {
  cat <<'USAGE'
Usage:
  bash ./scripts/check_release.sh [options]

Options:
  --cluster-mode <auto|docker|local>
                            Cluster E2E mode. auto prefers docker when the daemon is reachable,
                            otherwise falls back to local mode when shared Postgres/Redis are configured.
  --cluster-postgres-dsn <dsn>
                            Shared Postgres DSN used by local cluster mode.
  --cluster-redis-url <url>
                            Shared Redis URL used by local cluster mode.
  --skip-cluster           Skip cluster E2E validation entirely.
  --skip-cluster-docker    Deprecated alias for --skip-cluster.
  --skip-perf              Skip perf-baseline-test.
  --quick-scenarios        Run check_all_scenarios.sh --quick instead of full matrix.
  --allow-dirty            Skip clean-worktree enforcement.
  --keep-logs              Preserve the release-check temp directory.
  -h, --help               Show help.
USAGE
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --cluster-mode)
      CLUSTER_MODE="$2"
      shift 2
      ;;
    --cluster-postgres-dsn)
      CLUSTER_SHARED_POSTGRES_DSN="$2"
      shift 2
      ;;
    --cluster-redis-url)
      CLUSTER_COORD_REDIS_URL="$2"
      shift 2
      ;;
    --skip-cluster|--skip-cluster-docker)
      SKIP_CLUSTER=1
      shift
      ;;
    --skip-perf)
      SKIP_PERF=1
      shift
      ;;
    --quick-scenarios)
      SCENARIO_ARGS+=(--quick)
      shift
      ;;
    --allow-dirty)
      ALLOW_DIRTY=1
      shift
      ;;
    --keep-logs)
      KEEP_LOGS=1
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

case "${CLUSTER_MODE}" in
  auto|docker|local)
    ;;
  *)
    echo "ERROR: unsupported --cluster-mode '${CLUSTER_MODE}' (expected auto, docker, or local)." >&2
    exit 1
    ;;
esac

TMP_DIR="$(mktemp -d /tmp/indie-check-release-XXXXXX)"
cleanup() {
  if [[ "${KEEP_LOGS}" != "1" ]]; then
    rm -rf "${TMP_DIR}"
  fi
}
trap cleanup EXIT

check_required_repo_files() {
  local required=(
    LICENSE
    README.md
    README.en.md
    USAGE.md
    USAGE.en.md
    SECURITY.md
    CONTRIBUTING.md
    CODE_OF_CONDUCT.md
  )
  local missing=()
  local file=""
  for file in "${required[@]}"; do
    if [[ ! -f "${ROOT_DIR}/${file}" ]]; then
      missing+=("${file}")
    fi
  done
  if ((${#missing[@]} > 0)); then
    printf 'missing required repository files:\n'
    printf '  - %s\n' "${missing[@]}"
    return 1
  fi
}

check_clean_worktree() {
  if [[ "${ALLOW_DIRTY}" == "1" ]]; then
    echo "skip clean worktree check (--allow-dirty)"
    return 0
  fi
  local status
  status="$(git -C "${ROOT_DIR}" status --short)"
  if [[ -n "${status}" ]]; then
    echo "git worktree is not clean:"
    printf '%s\n' "${status}"
    return 1
  fi
}

check_tracked_runtime_artifacts() {
  local tracked
  tracked="$(git -C "${ROOT_DIR}" ls-files | rg '(^\.indie|\.pid$|\.log$|^audit\.db($|-|\.))' || true)"
  if [[ -n "${tracked}" ]]; then
    echo "tracked runtime artifacts are not allowed:"
    printf '%s\n' "${tracked}"
    return 1
  fi
}

check_local_path_residue() {
  local tracked_files=()
  local tracked=""
  while IFS= read -r tracked; do
    tracked_files+=("${tracked}")
  done < <(git -C "${ROOT_DIR}" ls-files)
  if ((${#tracked_files[@]} == 0)); then
    return 0
  fi
  local scan_files=()
  for tracked in "${tracked_files[@]}"; do
    if [[ "${tracked}" == "scripts/check_release.sh" ]]; then
      continue
    fi
    scan_files+=("${tracked}")
  done
  if ((${#scan_files[@]} == 0)); then
    return 0
  fi
  local patterns=(
    '/Users/[^/[:space:]]+/'
    '/home/[^/[:space:]]+/'
    '[A-Za-z]:\\\\Users\\\\[^\\\\[:space:]]+\\\\'
  )
  local matches=""
  local pattern=""
  for pattern in "${patterns[@]}"; do
    local out=""
    if out="$(cd "${ROOT_DIR}" && rg -n -I -e "${pattern}" "${scan_files[@]}" 2>/dev/null || true)"; then
      :
    fi
    if [[ -n "${out}" ]]; then
      matches+="${out}"$'\n'
    fi
  done
  if [[ -n "${matches}" ]]; then
    echo "tracked files still contain local absolute-path residue:"
    printf '%s' "${matches}"
    return 1
  fi
}

run_step() {
  local idx="$1"
  local total="$2"
  local name="$3"
  shift 3
  local log_file="${TMP_DIR}/$(printf '%02d' "${idx}")_${name}.log"
  echo "[$(printf '%02d' "${idx}")/${total}] ${name}"
  echo "  cmd: $*"
  local start
  local end
  start="$(date +%s)"
  if "$@" >"${log_file}" 2>&1; then
    end="$(date +%s)"
    echo "  -> PASS ($((end - start))s)"
    return 0
  fi
  end="$(date +%s)"
  echo "  -> FAIL ($((end - start))s)"
  echo "  log: ${log_file}"
  tail -n 80 "${log_file}" || true
  exit 1
}

docker_cluster_ready() {
  command -v docker >/dev/null 2>&1 || return 1
  docker compose version >/dev/null 2>&1 || return 1
  docker info >/dev/null 2>&1
}

local_cluster_ready() {
  [[ -n "${CLUSTER_SHARED_POSTGRES_DSN}" && -n "${CLUSTER_COORD_REDIS_URL}" ]]
}

resolve_cluster_mode() {
  case "${CLUSTER_MODE}" in
    docker)
      if ! docker_cluster_ready; then
        echo "ERROR: docker cluster mode requested but Docker daemon is not reachable." >&2
        exit 1
      fi
      echo docker
      ;;
    local)
      if ! local_cluster_ready; then
        echo "ERROR: local cluster mode requested but shared Postgres/Redis are not configured." >&2
        echo "Set CLUSTER_SHARED_POSTGRES_DSN and CLUSTER_COORD_REDIS_URL, or pass --cluster-postgres-dsn / --cluster-redis-url." >&2
        exit 1
      fi
      echo local
      ;;
    auto)
      if docker_cluster_ready; then
        echo docker
      elif local_cluster_ready; then
        echo local
      else
        echo "ERROR: cluster release check requires either:" >&2
        echo "  1. reachable Docker daemon for deploy/cluster compose, or" >&2
        echo "  2. CLUSTER_SHARED_POSTGRES_DSN + CLUSTER_COORD_REDIS_URL for local cluster mode." >&2
        exit 1
      fi
      ;;
  esac
}

echo "== indie release gate =="
echo "root: ${ROOT_DIR}"
echo "tmp: ${TMP_DIR}"

SELECTED_CLUSTER_MODE=""
if [[ "${SKIP_CLUSTER}" != "1" ]]; then
  SELECTED_CLUSTER_MODE="$(resolve_cluster_mode)"
  echo "selected cluster mode: ${SELECTED_CLUSTER_MODE}"
fi

TOTAL=8
i=1
run_step "$i" "$TOTAL" "required_repo_files" check_required_repo_files
i=$((i + 1))
run_step "$i" "$TOTAL" "clean_worktree" check_clean_worktree
i=$((i + 1))
run_step "$i" "$TOTAL" "tracked_runtime_artifacts" check_tracked_runtime_artifacts
i=$((i + 1))
run_step "$i" "$TOTAL" "local_path_residue" check_local_path_residue
i=$((i + 1))
scenario_cmd=(bash "${ROOT_DIR}/scripts/check_all_scenarios.sh")
if ((${#SCENARIO_ARGS[@]} > 0)); then
  scenario_cmd+=("${SCENARIO_ARGS[@]}")
fi
run_step "$i" "$TOTAL" "scenario_matrix" "${scenario_cmd[@]}"
i=$((i + 1))
run_step "$i" "$TOTAL" "docs_markdown_links" bash "${ROOT_DIR}/scripts/check_markdown_links.sh"
i=$((i + 1))
if [[ "${SKIP_PERF}" == "1" ]]; then
  echo "[$(printf '%02d' "$i")/${TOTAL}] perf_baseline_test"
  echo "  -> SKIP"
else
  run_step "$i" "$TOTAL" "perf_baseline_test" bash "${ROOT_DIR}/scripts/test_perf_baseline_report.sh"
fi
i=$((i + 1))
if [[ "${SKIP_CLUSTER}" == "1" ]]; then
  echo "[$(printf '%02d' "$i")/${TOTAL}] cluster_e2e"
  echo "  -> SKIP"
else
  if [[ "${SELECTED_CLUSTER_MODE}" == "docker" ]]; then
    run_step "$i" "$TOTAL" "cluster_compose_e2e" bash "${ROOT_DIR}/scripts/walkthrough_cluster_compose.sh"
  else
    run_step "$i" "$TOTAL" "cluster_local_e2e" env \
      CLUSTER_SHARED_POSTGRES_DSN="${CLUSTER_SHARED_POSTGRES_DSN}" \
      CLUSTER_COORD_REDIS_URL="${CLUSTER_COORD_REDIS_URL}" \
      bash "${ROOT_DIR}/scripts/walkthrough_cluster_local.sh"
  fi
fi

echo
echo "PASS: release gate completed successfully."
if [[ "${KEEP_LOGS}" == "1" ]]; then
  echo "logs kept at: ${TMP_DIR}"
fi

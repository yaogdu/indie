#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
GOCACHE="${GOCACHE:-/tmp/indie-go-build-cache}"
WITH_ENTERPRISE=1
WITH_SLM=0
QUICK=0
KEEP_LOGS=0
CONTINUE_ON_FAIL=0

usage() {
  cat <<'USAGE'
Usage:
  bash ./scripts/check_all_scenarios.sh [options]

Options:
  --quick                  Run quick suite (skip walkthrough + enterprise faults)
  --with-slm               Include smoke_slm.sh (requires local SLM endpoint)
  --no-enterprise          Skip enterprise fault scripts
  --continue-on-fail       Continue running remaining steps after a failure
  --keep-logs              Keep temp logs directory (prints path)
  -h, --help               Show help

Examples:
  bash ./scripts/check_all_scenarios.sh
  bash ./scripts/check_all_scenarios.sh --quick
  bash ./scripts/check_all_scenarios.sh --with-slm --continue-on-fail
USAGE
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --quick)
      QUICK=1
      shift
      ;;
    --with-slm)
      WITH_SLM=1
      shift
      ;;
    --no-enterprise)
      WITH_ENTERPRISE=0
      shift
      ;;
    --continue-on-fail)
      CONTINUE_ON_FAIL=1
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

LOG_DIR="$(mktemp -d /tmp/indie-check-all-XXXXXX)"
cleanup() {
  if [[ "${KEEP_LOGS}" != "1" ]]; then
    rm -rf "${LOG_DIR}"
  fi
}
trap cleanup EXIT

declare -a STEP_NAMES=()
declare -a STEP_CMDS=()
declare -a STEP_STATUS=()
declare -a STEP_SECONDS=()
declare -a STEP_LOGS=()

add_step() {
  STEP_NAMES+=("$1")
  STEP_CMDS+=("$2")
}

add_step "go test ./..." "go test ./..."
add_step "transparent_helper" "bash ./scripts/test_transparent_interception_helper.sh"
add_step "fault_missing_policy" "bash ./scripts/fault_missing_policy.sh"
add_step "fault_malformed_pricing" "bash ./scripts/fault_malformed_pricing.sh"
add_step "smoke_m2" "bash ./scripts/smoke_m2.sh"
add_step "smoke_m3" "bash ./scripts/smoke_m3.sh"
add_step "smoke_claude" "bash ./scripts/smoke_claude.sh"

if [[ "${WITH_SLM}" == "1" ]]; then
  add_step "smoke_slm" "bash ./scripts/smoke_slm.sh"
fi

if [[ "${QUICK}" != "1" ]]; then
  add_step "walkthrough_p0" "bash ./scripts/walkthrough_p0.sh"
  add_step "walkthrough_host_guard" "bash ./scripts/walkthrough_host_guard.sh"
  add_step "walkthrough_dashboard_full" "bash ./scripts/walkthrough_dashboard_full.sh"
  add_step "walkthrough_access_control" "bash ./scripts/walkthrough_access_control.sh"
  add_step "walkthrough_control_plane_ha" "bash ./scripts/walkthrough_control_plane_ha.sh"
fi

if [[ "${WITH_ENTERPRISE}" == "1" ]]; then
  if [[ "${QUICK}" != "1" ]]; then
    add_step "fault_token_refresh_failure" "bash ./scripts/fault_token_refresh_failure.sh"
    add_step "fault_control_disconnect" "bash ./scripts/fault_control_disconnect.sh"
  fi
  add_step "fault_clock_skew" "bash ./scripts/fault_clock_skew.sh"
  add_step "fault_outbox_overflow" "bash ./scripts/fault_outbox_overflow.sh"
fi

echo "== indie automated scenario suite =="
echo "root: ${ROOT_DIR}"
echo "gocache: ${GOCACHE}"
echo "quick: ${QUICK}"
echo "with_enterprise: ${WITH_ENTERPRISE}"
echo "with_slm: ${WITH_SLM}"
echo "log_dir: ${LOG_DIR}"
echo

total="${#STEP_NAMES[@]}"
failures=0

run_one() {
  local idx="$1"
  local name="$2"
  local cmd="$3"
  local safe_name
  safe_name="$(printf '%s' "${name}" | tr -cs '[:alnum:]_.-' '_')"
  safe_name="${safe_name#_}"
  safe_name="${safe_name%_}"
  if [[ -z "${safe_name}" ]]; then
    safe_name="step_${idx}"
  fi
  local log_file="${LOG_DIR}/$(printf '%02d' "${idx}")_${safe_name}.log"

  echo "[$(printf '%02d' "${idx}")/${total}] ${name}"
  echo "  cmd: ${cmd}"
  local start_ts
  local end_ts
  start_ts="$(date +%s)"

  if bash -lc "set -euo pipefail; cd \"${ROOT_DIR}\"; export GOCACHE=\"${GOCACHE}\"; ${cmd}" >"${log_file}" 2>&1; then
    end_ts="$(date +%s)"
    STEP_STATUS+=("PASS")
    STEP_SECONDS+=("$((end_ts - start_ts))")
    STEP_LOGS+=("${log_file}")
    echo "  -> PASS ($((end_ts - start_ts))s)"
    return 0
  fi

  end_ts="$(date +%s)"
  STEP_STATUS+=("FAIL")
  STEP_SECONDS+=("$((end_ts - start_ts))")
  STEP_LOGS+=("${log_file}")
  echo "  -> FAIL ($((end_ts - start_ts))s)"
  echo "  log: ${log_file}"
  echo "  tail:"
  tail -n 40 "${log_file}" || true
  return 1
}

for i in "${!STEP_NAMES[@]}"; do
  step_no=$((i + 1))
  if ! run_one "${step_no}" "${STEP_NAMES[$i]}" "${STEP_CMDS[$i]}"; then
    failures=$((failures + 1))
    if [[ "${CONTINUE_ON_FAIL}" != "1" ]]; then
      break
    fi
  fi
done

echo
echo "== summary =="
printf "%-4s | %-30s | %-5s | %-5s | %s\n" "No." "Scenario" "State" "Secs" "Log"
printf '%s\n' "-----+--------------------------------+-------+-------+----------------------------------------------"
for i in "${!STEP_STATUS[@]}"; do
  printf "%-4s | %-30s | %-5s | %-5s | %s\n" \
    "$((i + 1))" \
    "${STEP_NAMES[$i]}" \
    "${STEP_STATUS[$i]}" \
    "${STEP_SECONDS[$i]}" \
    "${STEP_LOGS[$i]}"
done

if [[ "${failures}" -gt 0 ]]; then
  echo
  echo "FAIL: ${failures} scenario(s) failed."
  if [[ "${KEEP_LOGS}" != "1" ]]; then
    echo "hint: rerun with --keep-logs to preserve logs for diagnosis."
  fi
  exit 1
fi

echo
echo "PASS: all ${#STEP_STATUS[@]} scenarios passed."
if [[ "${KEEP_LOGS}" == "1" ]]; then
  echo "logs kept at: ${LOG_DIR}"
fi

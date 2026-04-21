#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
CALLER_DIR="$(pwd)"

resolve_path() {
  local value="$1"
  local base="${2:-$CALLER_DIR}"
  if [[ -z "$value" ]]; then
    printf '%s' ""
    return 0
  fi
  if [[ "$value" == /* ]]; then
    printf '%s' "$value"
    return 0
  fi
  printf '%s' "${base}/${value#./}"
}

cd "$ROOT_DIR"
PID_FILE="${PID_FILE:-${ROOT_DIR}/.indie.pid}"
LOG_FILE="${LOG_FILE:-${ROOT_DIR}/.indie.log}"
STDIN_KEEPER_PID_FILE="${STDIN_KEEPER_PID_FILE:-${ROOT_DIR}/.indie.stdin.pid}"
CONFIG_PATH="${CONFIG_PATH:-${ROOT_DIR}/indie.yaml}"

usage() {
  cat <<'USAGE'
Usage:
  bash ./scripts/indie_status.sh [options]

Options:
  --config <path>     Config file path (default: ./indie.yaml)
  --pid-file <path>   PID file path (default: ./.indie.pid)
  --log-file <path>   Log file path (default: ./.indie.log)
  --stdin-pid <path>  Stdin keepalive pid file (default: ./.indie.stdin.pid)
  -h, --help          Show this help
USAGE
}

list_indie_exec_pids_for_config() {
  local cfg_abs="$1"
  ps -axo pid=,command= 2>/dev/null | awk -v cfg="$cfg_abs" '
    {
      pid=$1
      $1=""
      cmd=$0
      sub(/^[[:space:]]+/, "", cmd)
      if (index(cmd, "indie exec --config") > 0 && index(cmd, cfg) > 0) {
        print pid
      }
    }
  ' || true
}

print_running_for_pid() {
  local pid="$1"
  local log_file="$2"
  local stdin_pid_file="$3"
  local cmd=""
  local keeper_pid=""
  local keeper_state="stopped"

  cmd="$(ps -p "$pid" -o command= 2>/dev/null || true)"
  if [[ -f "$stdin_pid_file" ]]; then
    keeper_pid="$(tr -dc '0-9' <"$stdin_pid_file" || true)"
  fi
  if [[ -n "$keeper_pid" ]] && kill -0 "$keeper_pid" >/dev/null 2>&1; then
    keeper_state="running"
  fi
  echo "indie status: running"
  echo "pid: $pid"
  echo "command: ${cmd:-unknown}"
  echo "log file: $log_file"
  echo "stdin keeper: ${keeper_state}${keeper_pid:+ (pid=${keeper_pid})}"
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --config)
      CONFIG_PATH="$2"
      shift 2
      ;;
    --pid-file)
      PID_FILE="$2"
      shift 2
      ;;
    --log-file)
      LOG_FILE="$2"
      shift 2
      ;;
    --stdin-pid)
      STDIN_KEEPER_PID_FILE="$2"
      shift 2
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

CONFIG_PATH="$(resolve_path "$CONFIG_PATH" "$CALLER_DIR")"
PID_FILE="$(resolve_path "$PID_FILE" "$CALLER_DIR")"
LOG_FILE="$(resolve_path "$LOG_FILE" "$CALLER_DIR")"
STDIN_KEEPER_PID_FILE="$(resolve_path "$STDIN_KEEPER_PID_FILE" "$CALLER_DIR")"

if [[ -f "$CONFIG_PATH" ]]; then
  CONFIG_PATH="$(cd "$(dirname "$CONFIG_PATH")" && pwd)/$(basename "$CONFIG_PATH")"
fi

if [[ ! -f "$PID_FILE" ]]; then
  matched=()
  while IFS= read -r p; do
    [[ -n "$p" ]] && matched+=("$p")
  done < <(list_indie_exec_pids_for_config "$CONFIG_PATH" || true)
  alive=()
  for p in "${matched[@]-}"; do
    if [[ -n "$p" ]] && kill -0 "$p" >/dev/null 2>&1; then
      alive+=("$p")
    fi
  done
  if [[ "${#alive[@]}" -gt 0 ]]; then
    if [[ "${#alive[@]}" -eq 1 ]]; then
      print_running_for_pid "${alive[0]}" "$LOG_FILE" "$STDIN_KEEPER_PID_FILE"
    else
      echo "indie status: running (${#alive[@]} instances for config)"
      for p in "${alive[@]-}"; do
        cmd="$(ps -p "$p" -o command= 2>/dev/null || true)"
        echo "- pid=$p cmd=${cmd:-unknown}"
      done
      echo "log file: $LOG_FILE"
    fi
    exit 0
  fi
  echo "indie status: stopped (pid file not found)"
  echo "expected pid file: $PID_FILE"
  if [[ -n "$CONFIG_PATH" ]]; then
    echo "config: $CONFIG_PATH"
  fi
  exit 0
fi

pid="$(tr -dc '0-9' <"$PID_FILE" || true)"
if [[ -z "$pid" ]]; then
  echo "indie status: stopped (invalid pid file)"
  echo "pid file: $PID_FILE"
  exit 0
fi

if kill -0 "$pid" >/dev/null 2>&1; then
  print_running_for_pid "$pid" "$LOG_FILE" "$STDIN_KEEPER_PID_FILE"
else
  matched=()
  while IFS= read -r p; do
    [[ -n "$p" ]] && matched+=("$p")
  done < <(list_indie_exec_pids_for_config "$CONFIG_PATH" || true)
  alive=()
  for p in "${matched[@]-}"; do
    if [[ -n "$p" ]] && kill -0 "$p" >/dev/null 2>&1; then
      alive+=("$p")
    fi
  done
  if [[ "${#alive[@]}" -gt 0 ]]; then
    echo "indie status: running (pid file stale, discovered by config)"
    echo "stale pid file value: $pid"
    for p in "${alive[@]-}"; do
      cmd="$(ps -p "$p" -o command= 2>/dev/null || true)"
      echo "- pid=$p cmd=${cmd:-unknown}"
    done
    echo "hint: consider running bash ./scripts/indie_stop.sh --all --config $CONFIG_PATH"
    exit 0
  fi
  echo "indie status: stopped (stale pid file)"
  echo "stale pid: $pid"
  echo "pid file: $PID_FILE"
fi

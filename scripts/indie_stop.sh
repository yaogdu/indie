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
TIMEOUT_SEC="${TIMEOUT_SEC:-8}"
CONFIG_PATH="${CONFIG_PATH:-${ROOT_DIR}/indie.yaml}"
STDIN_PIPE_FILE="${STDIN_PIPE_FILE:-${ROOT_DIR}/.indie.stdin.pipe}"
STDIN_KEEPER_PID_FILE="${STDIN_KEEPER_PID_FILE:-${ROOT_DIR}/.indie.stdin.pid}"
STOP_ALL=0

usage() {
  cat <<'USAGE'
Usage:
  bash ./scripts/indie_stop.sh [options]

Options:
  --pid-file <path>   PID file path (default: ./.indie.pid)
  --config <path>     Config file path (default: ./indie.yaml)
  --stdin-pipe <path> Stdin keepalive fifo path (default: ./.indie.stdin.pipe)
  --stdin-pid <path>  Stdin keepalive pid file (default: ./.indie.stdin.pid)
  --timeout <sec>     Graceful stop timeout in seconds (default: 8)
  --all               Stop all indie exec processes using the same --config path
  -h, --help          Show this help
USAGE
}

read_pid() {
  if [[ ! -f "$PID_FILE" ]]; then
    return 1
  fi
  tr -dc '0-9' <"$PID_FILE"
}

parse_console_listen() {
  local cfg="$1"
  [[ -f "$cfg" ]] || return 0
  awk '
    /^[[:space:]]*console:[[:space:]]*$/ { in_console=1; next }
    in_console && /^[^[:space:]]/ { in_console=0 }
    in_console && /^[[:space:]]*listen:[[:space:]]*/ {
      sub(/^[[:space:]]*listen:[[:space:]]*/, "", $0)
      gsub(/["'"'"']/, "", $0)
      gsub(/[[:space:]]+$/, "", $0)
      print $0
      exit
    }
  ' "$cfg"
}

split_listen_port() {
  local addr="$1"
  addr="${addr##*:}"
  printf "%s" "$addr"
}

listener_pid_by_port() {
  local port="$1"
  lsof -nP -iTCP:"${port}" -sTCP:LISTEN 2>/dev/null | awk 'NR==2 {print $2}'
}

list_indie_exec_pids_for_config() {
  local cfg_abs="$1"
  ps -axo pid=,command= | awk -v cfg="$cfg_abs" '
    {
      pid=$1
      $1=""
      cmd=$0
      sub(/^[[:space:]]+/, "", cmd)
      if (index(cmd, "indie exec --config") > 0 && index(cmd, cfg) > 0) {
        print pid
      }
    }
  '
}

stop_stdin_keeper() {
  local pid_file="$1"
  local pipe="$2"
  local kp=""
  if [[ -f "$pid_file" ]]; then
    kp="$(tr -dc '0-9' <"$pid_file" || true)"
  fi
  if [[ -n "$kp" ]] && kill -0 "$kp" >/dev/null 2>&1; then
    kill "$kp" >/dev/null 2>&1 || true
    sleep 0.1
    kill -9 "$kp" >/dev/null 2>&1 || true
  fi
  rm -f "$pid_file" "$pipe"
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --pid-file)
      PID_FILE="$2"
      shift 2
      ;;
    --config)
      CONFIG_PATH="$2"
      shift 2
      ;;
    --stdin-pipe)
      STDIN_PIPE_FILE="$2"
      shift 2
      ;;
    --stdin-pid)
      STDIN_KEEPER_PID_FILE="$2"
      shift 2
      ;;
    --timeout)
      TIMEOUT_SEC="$2"
      shift 2
      ;;
    --all)
      STOP_ALL=1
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

CONFIG_PATH="$(resolve_path "$CONFIG_PATH" "$CALLER_DIR")"
PID_FILE="$(resolve_path "$PID_FILE" "$CALLER_DIR")"
STDIN_PIPE_FILE="$(resolve_path "$STDIN_PIPE_FILE" "$CALLER_DIR")"
STDIN_KEEPER_PID_FILE="$(resolve_path "$STDIN_KEEPER_PID_FILE" "$CALLER_DIR")"

if [[ -f "$CONFIG_PATH" ]]; then
  CONFIG_PATH="$(cd "$(dirname "$CONFIG_PATH")" && pwd)/$(basename "$CONFIG_PATH")"
fi

if ! [[ "$TIMEOUT_SEC" =~ ^[0-9]+$ ]]; then
  TIMEOUT_SEC=8
fi

stop_one_pid() {
  local pid="$1"
  if [[ -z "$pid" ]]; then
    return 0
  fi
  if ! kill -0 "$pid" >/dev/null 2>&1; then
    return 0
  fi
  echo "Stopping indie (pid=$pid)..."
  kill "$pid" >/dev/null 2>&1 || true
  local deadline=$((SECONDS + TIMEOUT_SEC))
  while kill -0 "$pid" >/dev/null 2>&1; do
    if (( SECONDS >= deadline )); then
      echo "Graceful stop timed out, sending SIGKILL (pid=$pid)..."
      kill -9 "$pid" >/dev/null 2>&1 || true
      break
    fi
    sleep 0.2
  done
}

if [[ "$STOP_ALL" -eq 1 ]]; then
  all_pids=()
  while IFS= read -r p; do
    [[ -n "$p" ]] && all_pids+=("$p")
  done < <(list_indie_exec_pids_for_config "$CONFIG_PATH" || true)
  alive=()
  alive_count=0
  for p in "${all_pids[@]-}"; do
    if [[ -n "$p" ]] && kill -0 "$p" >/dev/null 2>&1; then
      alive+=("$p")
      alive_count=$((alive_count + 1))
    fi
  done
  if [[ "$alive_count" -eq 0 ]]; then
    echo "indie is not running for config: $CONFIG_PATH"
    stop_stdin_keeper "$STDIN_KEEPER_PID_FILE" "$STDIN_PIPE_FILE"
    rm -f "$PID_FILE"
    exit 0
  fi
  echo "Stopping all indie instances for config ${CONFIG_PATH}: ${alive[*]-}"
  for p in "${alive[@]-}"; do
    stop_one_pid "$p"
  done
  rm -f "$PID_FILE"
  stop_stdin_keeper "$STDIN_KEEPER_PID_FILE" "$STDIN_PIPE_FILE"
  echo "indie stopped (${alive_count} instance(s))."
  exit 0
fi

pid="$(read_pid || true)"
if [[ -z "${pid:-}" ]]; then
  listen_addr="$(parse_console_listen "$CONFIG_PATH" || true)"
  if [[ -n "$listen_addr" ]]; then
    listen_port="$(split_listen_port "$listen_addr")"
    pid="$(listener_pid_by_port "$listen_port" || true)"
    if [[ -n "$pid" ]] && kill -0 "$pid" >/dev/null 2>&1; then
      echo "pid file not found; found listener on ${listen_addr} (pid=${pid}), stopping..."
    fi
  fi
  if [[ -z "${pid:-}" ]]; then
    echo "indie is not running (pid file not found: $PID_FILE)."
    stop_stdin_keeper "$STDIN_KEEPER_PID_FILE" "$STDIN_PIPE_FILE"
    exit 0
  fi
fi

if ! kill -0 "$pid" >/dev/null 2>&1; then
  echo "stale pid file found, removing: $PID_FILE"
  rm -f "$PID_FILE"
  stop_stdin_keeper "$STDIN_KEEPER_PID_FILE" "$STDIN_PIPE_FILE"
  exit 0
fi

stop_one_pid "$pid"

rm -f "$PID_FILE"
stop_stdin_keeper "$STDIN_KEEPER_PID_FILE" "$STDIN_PIPE_FILE"
echo "indie stopped."

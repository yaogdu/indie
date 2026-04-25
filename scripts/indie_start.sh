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

CONFIG_PATH="${CONFIG_PATH:-${ROOT_DIR}/indie.yaml}"
PID_FILE="${PID_FILE:-${ROOT_DIR}/.indie.pid}"
LOG_FILE="${LOG_FILE:-${ROOT_DIR}/.indie.log}"
BIN_PATH="${BIN_PATH:-${ROOT_DIR}/bin/indie}"
TOKEN_FILE="${TOKEN_FILE:-$(dirname "${CONFIG_PATH}")/.indie_dashboard_token}"
STDIN_PIPE_FILE="${STDIN_PIPE_FILE:-${ROOT_DIR}/.indie.stdin.pipe}"
STDIN_KEEPER_PID_FILE="${STDIN_KEEPER_PID_FILE:-${ROOT_DIR}/.indie.stdin.pid}"
PROTOCOL="${PROTOCOL:-}"
FORCE_BUILD=0
WAIT_READY_SECONDS=0
REPLACE=0
ALLOW_MULTI=0
REPLACE_RETRY="${REPLACE_RETRY:-12}"
TOKEN_PRINT_WAIT_SECONDS="${TOKEN_PRINT_WAIT_SECONDS:-3}"

usage() {
  cat <<'USAGE'
Usage:
  bash ./scripts/indie_start.sh [options] [-- <child command> [args...]]

Options:
  --config <path>        Config file path (default: ./indie.yaml)
  --pid-file <path>      PID file path (default: ./.indie.pid)
  --log-file <path>      Log file path (default: ./.indie.log)
  --bin <path>           Indie binary path (default: ./bin/indie)
  --stdin-pipe <path>    Stdin keepalive fifo path (default: ./.indie.stdin.pipe)
  --stdin-pid <path>     Stdin keepalive pid file (default: ./.indie.stdin.pid)
  --protocol <name>      Override protocol (auto|openai_compatible|claude_code)
  --build                Force rebuild binary before start
  --replace              Replace existing instance for the same config before start
  --allow-multi          Allow multiple indie instances for the same config (advanced)
  --replace-retry <n>    Retry rounds when replacing occupied port (default: 12)
  --token-wait <sec>     Wait up to N seconds before printing dashboard token (default: 3)
  --wait-ready <sec>     Wait N seconds for /readyz (optional)
  -h, --help             Show this help

Child command:
  If omitted, default is: cat

Examples:
  bash ./scripts/indie_start.sh -- ./bin/demo-mcp
  bash ./scripts/indie_start.sh --protocol auto --wait-ready 10 -- cat
  bash ./scripts/indie_start.sh --replace -- ./bin/demo-mcp
  bash ./scripts/indie_start.sh --allow-multi -- ./bin/demo-mcp
USAGE
}

parse_console_listen() {
  local cfg="$1"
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

read_pid() {
  local pid=""
  if [[ -f "$PID_FILE" ]]; then
    pid="$(tr -dc '0-9' <"$PID_FILE" || true)"
  fi
  printf "%s" "$pid"
}

split_listen_port() {
  local addr="$1"
  addr="${addr##*:}"
  printf "%s" "$addr"
}

split_listen_host() {
  local addr="$1"
  if [[ "$addr" == \[*\]:* ]]; then
    addr="${addr#\[}"
    addr="${addr%\]:*}"
    printf "%s" "$addr"
    return
  fi
  if [[ "$addr" == *:* ]]; then
    addr="${addr%:*}"
    if [[ -z "$addr" ]]; then
      addr="127.0.0.1"
    fi
    printf "%s" "$addr"
    return
  fi
  printf "%s" "127.0.0.1"
}

read_dashboard_token() {
  local token_file="$1"
  local wait_seconds="$2"
  local token=""
  local latest=""
  local start_ts
  local now_ts
  start_ts="$(date +%s)"
  while :; do
    if [[ -f "$token_file" ]]; then
      token="$(head -n 1 "$token_file" | tr -d '\r\n' || true)"
      if [[ -n "$token" ]]; then
        latest="$token"
      fi
    fi
    now_ts="$(date +%s)"
    if (( now_ts - start_ts >= wait_seconds )); then
      break
    fi
    sleep 0.1
  done
  if [[ -n "$latest" ]]; then
    printf "%s" "$latest"
    return 0
  fi
  return 1
}

listener_info_by_port() {
  local port="$1"
  lsof -nP -iTCP:"${port}" -sTCP:LISTEN 2>/dev/null | awk 'NR==2 {print $1" "$2}'
}

listener_pids_by_port() {
  local port="$1"
  lsof -nP -iTCP:"${port}" -sTCP:LISTEN 2>/dev/null | awk 'NR>1 {print $2}' | sort -u
}

process_exists() {
  local pid="$1"
  [[ -n "$pid" ]] && ps -p "$pid" >/dev/null 2>&1
}

can_bind_port() {
  local host="$1"
  local port="$2"
  local python_bin=""
  if command -v python >/dev/null 2>&1; then
    python_bin="python"
  elif command -v python3 >/dev/null 2>&1; then
    python_bin="python3"
  else
    echo "ERR:python interpreter not found" 
    return 0
  fi
  "$python_bin" - "$host" "$port" <<'PY'
import socket, sys
host = sys.argv[1]
port = int(sys.argv[2])
s = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
try:
    s.bind((host, port))
    print("OK")
except Exception as e:
    print(f"ERR:{e}")
finally:
    try:
        s.close()
    except Exception:
        pass
PY
}

stop_pid_graceful() {
  local pid="$1"
  if ! process_exists "$pid"; then
    return 0
  fi
  if ! kill "$pid" >/dev/null 2>&1; then
    if process_exists "$pid"; then
      return 1
    fi
    return 0
  fi
  local deadline=$((SECONDS + 6))
  while process_exists "$pid"; do
    if (( SECONDS >= deadline )); then
      kill -9 "$pid" >/dev/null 2>&1 || true
      break
    fi
    sleep 0.2
  done
  if process_exists "$pid"; then
    return 1
  fi
  return 0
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

start_stdin_keeper() {
  local pipe="$1"
  local pid_file="$2"
  rm -f "$pipe"
  mkfifo "$pipe"
  nohup bash -c "exec 3<> '$pipe'; while :; do sleep 3600; done" >/dev/null 2>&1 &
  local kp="$!"
  echo "$kp" >"$pid_file"
  sleep 0.1
  if ! kill -0 "$kp" >/dev/null 2>&1; then
    echo "ERROR: failed to start stdin keeper process" >&2
    rm -f "$pipe" "$pid_file"
    return 1
  fi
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

CHILD_CMD=()
while [[ $# -gt 0 ]]; do
  case "$1" in
    --config)
      CONFIG_PATH="$2"
      TOKEN_FILE="$(dirname "${CONFIG_PATH}")/.indie_dashboard_token"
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
    --bin)
      BIN_PATH="$2"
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
    --protocol)
      PROTOCOL="$2"
      shift 2
      ;;
    --build)
      FORCE_BUILD=1
      shift
      ;;
    --replace)
      REPLACE=1
      shift
      ;;
    --allow-multi)
      ALLOW_MULTI=1
      shift
      ;;
    --replace-retry)
      REPLACE_RETRY="$2"
      shift 2
      ;;
    --token-wait)
      TOKEN_PRINT_WAIT_SECONDS="$2"
      shift 2
      ;;
    --wait-ready)
      WAIT_READY_SECONDS="$2"
      shift 2
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    --)
      shift
      CHILD_CMD=("$@")
      break
      ;;
    *)
      CHILD_CMD=("$@")
      break
      ;;
  esac
done

if [[ ${#CHILD_CMD[@]} -eq 0 ]]; then
  CHILD_CMD=(cat)
fi

CONFIG_PATH="$(resolve_path "$CONFIG_PATH" "$CALLER_DIR")"
PID_FILE="$(resolve_path "$PID_FILE" "$CALLER_DIR")"
LOG_FILE="$(resolve_path "$LOG_FILE" "$CALLER_DIR")"
BIN_PATH="$(resolve_path "$BIN_PATH" "$CALLER_DIR")"
STDIN_PIPE_FILE="$(resolve_path "$STDIN_PIPE_FILE" "$CALLER_DIR")"
STDIN_KEEPER_PID_FILE="$(resolve_path "$STDIN_KEEPER_PID_FILE" "$CALLER_DIR")"
TOKEN_FILE="$(resolve_path "$TOKEN_FILE" "$CALLER_DIR")"
if [[ ${#CHILD_CMD[@]} -gt 0 ]] && [[ "${CHILD_CMD[0]}" == */* ]] && [[ "${CHILD_CMD[0]}" != /* ]]; then
  CHILD_CMD[0]="$(resolve_path "${CHILD_CMD[0]}" "$CALLER_DIR")"
fi

if [[ ! -f "$CONFIG_PATH" ]]; then
  echo "ERROR: config file not found: $CONFIG_PATH" >&2
  exit 1
fi

CONFIG_PATH="$(cd "$(dirname "$CONFIG_PATH")" && pwd)/$(basename "$CONFIG_PATH")"
if [[ -z "${TOKEN_FILE:-}" ]]; then
  TOKEN_FILE="$(dirname "${CONFIG_PATH}")/.indie_dashboard_token"
fi
TOKEN_FILE="$(resolve_path "$TOKEN_FILE" "$(dirname "$CONFIG_PATH")")"

listen_addr="$(parse_console_listen "$CONFIG_PATH" || true)"
listen_host="127.0.0.1"
listen_port=""
if [[ -n "$listen_addr" ]]; then
  listen_host="$(split_listen_host "$listen_addr")"
  listen_port="$(split_listen_port "$listen_addr")"
fi

mkdir -p "$(dirname "$PID_FILE")" "$(dirname "$LOG_FILE")" "$(dirname "$BIN_PATH")"

matched_pids=()
while IFS= read -r pid; do
  [[ -n "$pid" ]] && matched_pids+=("$pid")
done < <(list_indie_exec_pids_for_config "$CONFIG_PATH" || true)
alive_pids=()
alive_count=0
for pid in "${matched_pids[@]-}"; do
  if [[ -n "$pid" ]] && kill -0 "$pid" >/dev/null 2>&1; then
    alive_pids+=("$pid")
    alive_count=$((alive_count + 1))
  fi
done

if [[ "$ALLOW_MULTI" -eq 0 ]]; then
  if [[ "$alive_count" -gt 0 ]]; then
    if [[ "$REPLACE" -eq 1 ]]; then
      echo "Replacing existing indie instance(s) for config ${CONFIG_PATH}: ${alive_pids[*]-}"
      for pid in "${alive_pids[@]-}"; do
        stop_pid_graceful "$pid"
      done
    else
      primary_pid="${alive_pids[0]}"
      echo "indie already running for config ${CONFIG_PATH} (pid=${primary_pid})."
      echo "Single-instance mode is default. Use --replace to restart or --allow-multi to bypass."
      echo "$primary_pid" >"$PID_FILE"
      exit 0
    fi
  fi
else
  if [[ "$alive_count" -gt 0 ]]; then
    echo "allow-multi enabled; existing indie instances for config ${CONFIG_PATH}: ${alive_pids[*]-}"
  fi
fi

rm -f "$PID_FILE"
stop_stdin_keeper "$STDIN_KEEPER_PID_FILE" "$STDIN_PIPE_FILE"

if [[ -n "$listen_port" ]]; then
  listener_info="$(listener_info_by_port "$listen_port" || true)"
  listener_cmd="$(awk '{print $1}' <<<"$listener_info" | head -n 1)"
  listener_pid="$(awk '{print $2}' <<<"$listener_info" | head -n 1)"
  if [[ -n "$listener_pid" ]] && kill -0 "$listener_pid" >/dev/null 2>&1; then
    if [[ "$REPLACE" -eq 1 ]]; then
      echo "Dashboard port ${listen_port} is occupied by ${listener_cmd:-unknown}(pid=${listener_pid}), replacing..."
      occupied_pids=()
      while IFS= read -r p; do
        [[ -n "$p" ]] && occupied_pids+=("$p")
      done < <(listener_pids_by_port "$listen_port" || true)
      replace_fail_pids=()
      for p in "${occupied_pids[@]-}"; do
        if ! stop_pid_graceful "$p"; then
          replace_fail_pids+=("$p")
        fi
      done
      if [[ "${#replace_fail_pids[@]}" -gt 0 ]]; then
        echo "ERROR: failed to stop listener process(es) on port ${listen_port}: ${replace_fail_pids[*]}" >&2
        echo "hint: run 'lsof -nP -iTCP:${listen_port} -sTCP:LISTEN' and stop them manually (permission issue)." >&2
        exit 1
      fi
    else
      if [[ "${listener_cmd}" == "indie" ]]; then
        echo "indie is already listening on ${listen_addr} (pid=${listener_pid})."
        echo "$listener_pid" >"$PID_FILE"
        echo "PID file synced: $PID_FILE"
        exit 0
      fi
      echo "ERROR: dashboard port ${listen_addr} is already in use by ${listener_cmd:-unknown}(pid=${listener_pid})." >&2
      echo "Use one of:" >&2
      echo "  1) bash ./scripts/indie_start.sh --replace -- <child command>" >&2
      echo "  2) bash ./scripts/indie_stop.sh --config ${CONFIG_PATH}" >&2
      echo "  3) kill ${listener_pid}" >&2
      exit 1
    fi
  fi
fi

if [[ -n "$listen_port" ]]; then
  bind_check="$(can_bind_port "$listen_host" "$listen_port" || true)"
  if [[ "$bind_check" != "OK" ]] && [[ "$REPLACE" -eq 1 ]] && [[ "$bind_check" == *"Address already in use"* ]]; then
    if ! [[ "$REPLACE_RETRY" =~ ^[0-9]+$ ]]; then
      REPLACE_RETRY=12
    fi
    for _ in $(seq 1 "$REPLACE_RETRY"); do
      retry_pids=()
      while IFS= read -r p; do
        [[ -n "$p" ]] && retry_pids+=("$p")
      done < <(listener_pids_by_port "$listen_port" || true)
      for p in "${retry_pids[@]-}"; do
        stop_pid_graceful "$p" || true
      done
      sleep 0.25
      bind_check="$(can_bind_port "$listen_host" "$listen_port" || true)"
      if [[ "$bind_check" == "OK" ]]; then
        break
      fi
    done
  fi
  if [[ "$bind_check" != "OK" ]] && [[ "$REPLACE" -eq 1 ]] && [[ "$bind_check" == *"Address already in use"* ]]; then
    retry_pids=()
    while IFS= read -r p; do
      [[ -n "$p" ]] && retry_pids+=("$p")
    done < <(listener_pids_by_port "$listen_port" || true)
    if [[ "${#retry_pids[@]}" -eq 0 ]]; then
      echo "WARN: preflight bind check still reports 'Address already in use' but no LISTEN owner found on port ${listen_port}." >&2
      echo "      this can be transient on macOS; continuing and relying on actual server startup result." >&2
      bind_check="OK"
    fi
  fi
  if [[ "$bind_check" != "OK" ]]; then
    echo "ERROR: preflight bind check failed for ${listen_host}:${listen_port}" >&2
    echo "detail: ${bind_check}" >&2
    echo "listeners:" >&2
    lsof -nP -iTCP:"${listen_port}" -sTCP:LISTEN >&2 || true
    if [[ "$bind_check" == *"Operation not permitted"* ]]; then
      echo "hint: current runtime environment blocks local listen sockets (sandbox/restricted session)." >&2
      echo "      run this command in a normal local terminal session, or disable sandbox restrictions." >&2
    elif [[ "$bind_check" == *"Address already in use"* ]]; then
      echo "hint: port is occupied. Try '--replace' (with retries) or change console.listen in config." >&2
    fi
    exit 1
  fi
fi

if [[ $FORCE_BUILD -eq 1 || ! -x "$BIN_PATH" ]]; then
  echo "Building indie binary..."
  (
    cd "$ROOT_DIR"
    go build -o "$BIN_PATH" ./cmd/indie
  )
fi

cmd=("$BIN_PATH" exec --config "$CONFIG_PATH")
if [[ -n "$PROTOCOL" ]]; then
  cmd+=(--protocol "$PROTOCOL")
fi
cmd+=(-- "${CHILD_CMD[@]}")

echo "Starting indie..."
echo "Command: ${cmd[*]}"
if [[ -f "$LOG_FILE" ]]; then
  log_lines_before="$(wc -l <"$LOG_FILE" 2>/dev/null || echo 0)"
else
  log_lines_before=0
fi
if ! start_stdin_keeper "$STDIN_PIPE_FILE" "$STDIN_KEEPER_PID_FILE"; then
  exit 1
fi
(
  cd "$ROOT_DIR"
  INDIE_PID_FILE="$PID_FILE" \
  INDIE_LOG_FILE="$LOG_FILE" \
  INDIE_TOKEN_FILE="$TOKEN_FILE" \
  INDIE_STDIN_PIPE_FILE="$STDIN_PIPE_FILE" \
  INDIE_STDIN_KEEPER_PID_FILE="$STDIN_KEEPER_PID_FILE" \
  INDIE_ALLOW_MULTI="$ALLOW_MULTI" \
  nohup "${cmd[@]}" <"$STDIN_PIPE_FILE" >>"$LOG_FILE" 2>&1 &
  echo "$!" >"$PID_FILE"
)

new_pid="$(read_pid)"
sleep 0.3
if [[ -z "$new_pid" ]] || ! kill -0 "$new_pid" >/dev/null 2>&1; then
  echo "ERROR: indie failed to start. Recent log:" >&2
  if [[ -f "$LOG_FILE" ]]; then
    new_lines_start=$((log_lines_before + 1))
    sed -n "${new_lines_start},\$p" "$LOG_FILE" | tail -n 120 >&2 || true
  fi
  stop_stdin_keeper "$STDIN_KEEPER_PID_FILE" "$STDIN_PIPE_FILE"
  rm -f "$PID_FILE"
  exit 1
fi

echo "indie started (pid=$new_pid)"
echo "PID file: $PID_FILE"
echo "Log file: $LOG_FILE"
echo "Stdin keeper pid file: $STDIN_KEEPER_PID_FILE"

if [[ -n "$listen_addr" ]]; then
  echo "Dashboard: http://${listen_addr}/"
fi
echo "Dashboard login: admin / admin (first boot only; rotate immediately)"
if [[ -f "$TOKEN_FILE" ]]; then
  echo "Compatibility token file: $TOKEN_FILE"
fi
if [[ ! "$TOKEN_PRINT_WAIT_SECONDS" =~ ^[0-9]+$ ]]; then
  TOKEN_PRINT_WAIT_SECONDS=3
fi
if token_value="$(read_dashboard_token "$TOKEN_FILE" "$TOKEN_PRINT_WAIT_SECONDS")"; then
  echo "Compatibility access token: ${token_value}"
else
  echo "Compatibility access token: (not ready yet; check ${TOKEN_FILE})"
fi

if [[ "$WAIT_READY_SECONDS" =~ ^[0-9]+$ ]] && [[ "$WAIT_READY_SECONDS" -gt 0 ]] && [[ -n "$listen_addr" ]]; then
  ready_url="http://${listen_addr}/readyz"
  token="$(read_dashboard_token "$TOKEN_FILE" 1 || true)"
  deadline=$((SECONDS + WAIT_READY_SECONDS))
  while (( SECONDS < deadline )); do
    # token may rotate/startup-regenerate shortly after process starts.
    if [[ -f "$TOKEN_FILE" ]]; then
      latest_token="$(head -n 1 "$TOKEN_FILE" | tr -d '\r\n' || true)"
      if [[ -n "$latest_token" ]]; then
        token="$latest_token"
      fi
    fi
    if [[ -n "$token" ]]; then
      if curl -fsS -H "Authorization: Bearer ${token}" "$ready_url" >/dev/null 2>&1; then
        echo "Ready check passed: $ready_url"
        if [[ -f "$TOKEN_FILE" ]]; then
          latest_token="$(head -n 1 "$TOKEN_FILE" | tr -d '\r\n' || true)"
          if [[ -n "$latest_token" ]] && [[ "$latest_token" != "$token" ]]; then
            echo "Compatibility access token updated: ${latest_token}"
          fi
        fi
        exit 0
      fi
    else
      if curl -fsS "$ready_url" >/dev/null 2>&1; then
        echo "Ready check passed: $ready_url"
        exit 0
      fi
    fi
    sleep 0.25
  done
  echo "WARN: Ready check timed out after ${WAIT_READY_SECONDS}s (${ready_url})" >&2
fi

#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
BIN_PATH="${INDIE_BIN:-${ROOT_DIR}/bin/indie}"
ACTION="${1:-status}"
if [[ $# -gt 0 ]]; then
  shift
fi
BUILD=0
PID_FILE="${PID_FILE:-${ROOT_DIR}/.indie.transparent_helper.pid}"
LOG_FILE="${LOG_FILE:-${ROOT_DIR}/.indie.transparent_helper.log}"
SOCKET_PATH="${SOCKET_PATH:-}"
OWNER_UID="$(id -u)"
OWNER_GID="$(id -g)"

usage() {
  cat <<USAGE
Usage:
  bash ./scripts/transparent_helper.sh <up|down|status> [--build] [--socket PATH]
USAGE
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --build)
      BUILD=1
      shift
      ;;
    --socket)
      SOCKET_PATH="$2"
      shift 2
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "unknown option: $1" >&2
      exit 1
      ;;
  esac
done

if [[ ! -x "$BIN_PATH" || "$BUILD" == "1" ]]; then
  mkdir -p "$(dirname "$BIN_PATH")"
  (cd "$ROOT_DIR" && GOCACHE="${GOCACHE:-/tmp/indie-go-cache}" go build -o "$BIN_PATH" ./cmd/indie)
fi

if [[ -z "$SOCKET_PATH" ]]; then
  SOCKET_PATH="$($BIN_PATH transparent-helper socket-path)"
fi

case "$ACTION" in
  up)
    if [[ -S "$SOCKET_PATH" ]]; then
      echo "transparent helper already listening: $SOCKET_PATH"
      exit 0
    fi
    sudo /bin/sh -c "nohup '$BIN_PATH' transparent-helper serve --socket '$SOCKET_PATH' --owner-uid '$OWNER_UID' --owner-gid '$OWNER_GID' --script '$ROOT_DIR/scripts/transparent_interception.sh' >> '$LOG_FILE' 2>&1 & echo \$! > '$PID_FILE'"
    for _ in $(seq 1 50); do
      if [[ -S "$SOCKET_PATH" ]]; then
        echo "transparent helper started"
        echo "socket: $SOCKET_PATH"
        echo "pid_file: $PID_FILE"
        echo "log_file: $LOG_FILE"
        exit 0
      fi
      sleep 0.1
    done
    echo "transparent helper socket not ready: $SOCKET_PATH" >&2
    exit 1
    ;;
  down)
    if [[ -f "$PID_FILE" ]]; then
      PID="$(tr -dc '0-9' < "$PID_FILE" || true)"
      if [[ -n "$PID" ]]; then
        sudo kill "$PID" >/dev/null 2>&1 || true
      fi
      sudo rm -f "$PID_FILE" "$SOCKET_PATH" >/dev/null 2>&1 || true
      echo "transparent helper stopped"
      exit 0
    fi
    sudo rm -f "$SOCKET_PATH" >/dev/null 2>&1 || true
    echo "transparent helper pid file not found"
    ;;
  status)
    echo "socket: $SOCKET_PATH"
    if [[ -f "$PID_FILE" ]]; then
      echo "pid_file: $PID_FILE"
      echo "pid: $(tr -dc '0-9' < "$PID_FILE" || true)"
    fi
    if [[ -S "$SOCKET_PATH" ]]; then
      "$BIN_PATH" transparent-helper status --socket "$SOCKET_PATH" --mode auto --json || true
    else
      echo "helper_status=down"
    fi
    ;;
  *)
    usage >&2
    exit 1
    ;;
esac

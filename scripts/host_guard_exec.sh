#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
HOST_GUARD_URL_DEFAULT="http://127.0.0.1:17782/v1/host-guard/event"
HOST_GUARD_URL="${HOST_GUARD_URL:-$HOST_GUARD_URL_DEFAULT}"
SESSION_ID="${HOST_GUARD_SESSION_ID:-}"
FAIL_OPEN="${HOST_GUARD_FAIL_OPEN:-false}"

usage() {
  cat <<'EOF'
Usage:
  bash ./scripts/host_guard_exec.sh [options] -- <command> [args...]

Options:
  --session-id <id>   Session ID used for host-guard correlation.
  --url <url>         Host-guard endpoint URL (default: http://127.0.0.1:17782/v1/host-guard/event).
  --fail-open         If endpoint is unreachable, execute command anyway.
  -h, --help          Show help.
EOF
}

json_escape() {
  local s="${1:-}"
  s="${s//\\/\\\\}"
  s="${s//\"/\\\"}"
  s="${s//$'\n'/\\n}"
  s="${s//$'\r'/\\r}"
  s="${s//$'\t'/\\t}"
  printf '%s' "$s"
}

infer_action() {
  local cmd="$1"
  local lc
  lc="$(printf '%s' "$cmd" | tr '[:upper:]' '[:lower:]')"
  if [[ "$lc" == *"http://"* ]] || [[ "$lc" == *"https://"* ]] || [[ "$lc" == *"curl "* ]] || [[ "$lc" == *"wget "* ]] || [[ "$lc" == *"nc "* ]]; then
    printf 'EGRESS'
    return
  fi
  if [[ "$lc" == *"rm "* ]] || [[ "$lc" == *"mv "* ]] || [[ "$lc" == *"cp "* ]] || [[ "$lc" == *"chmod "* ]] || [[ "$lc" == *"touch "* ]] || [[ "$lc" == *">"* ]]; then
    printf 'WRITE'
    return
  fi
  printf 'EXEC'
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --session-id)
      SESSION_ID="${2:-}"
      shift 2
      ;;
    --url)
      HOST_GUARD_URL="${2:-}"
      shift 2
      ;;
    --fail-open)
      FAIL_OPEN="true"
      shift
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    --)
      shift
      break
      ;;
    *)
      echo "Unknown option: $1" >&2
      usage
      exit 1
      ;;
  esac
done

if [[ $# -eq 0 ]]; then
  echo "ERROR: missing command" >&2
  usage
  exit 1
fi

if [[ -z "$SESSION_ID" ]]; then
  SESSION_ID="hg-$(date +%s)"
fi

CMD=("$@")
CMD_STR="$*"
ACTION="$(infer_action "$CMD_STR")"
ESC_CMD="$(json_escape "$CMD_STR")"
ESC_SESSION="$(json_escape "$SESSION_ID")"
ESC_REPO="$(json_escape "$ROOT_DIR")"

PAYLOAD=$(cat <<EOF
{"session_id":"$ESC_SESSION","action":"$ACTION","tool_name":"shell_exec","resource":"shell_exec","identity":{"repo_path":"$ESC_REPO"},"arguments":{"cmd":"$ESC_CMD"}}
EOF
)

if ! RESP="$(curl -sS -X POST "$HOST_GUARD_URL" -H "Content-Type: application/json" --data "$PAYLOAD")"; then
  if [[ "$FAIL_OPEN" == "true" ]]; then
    echo "WARN: host_guard endpoint unreachable, fail-open enabled, executing command." >&2
    exec "${CMD[@]}"
  fi
  echo "ERROR: host_guard endpoint unreachable ($HOST_GUARD_URL)" >&2
  exit 2
fi

DECISION="$(printf '%s' "$RESP" | sed -n 's/.*"decision"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' | head -n1 | tr '[:lower:]' '[:upper:]')"
REASON="$(printf '%s' "$RESP" | sed -n 's/.*"reason"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' | head -n1)"

case "$DECISION" in
  ALLOW|"")
    exec "${CMD[@]}"
    ;;
  *)
    echo "BLOCKED by host_guard: decision=${DECISION:-UNKNOWN} reason=${REASON:-N/A}" >&2
    exit 3
    ;;
esac

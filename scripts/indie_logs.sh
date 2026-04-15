#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
LOG_FILE="${LOG_FILE:-${ROOT_DIR}/.indie.log}"
LINES="${LINES:-120}"
FOLLOW=1

usage() {
  cat <<'USAGE'
Usage:
  bash ./scripts/indie_logs.sh [options]

Options:
  --log-file <path>   Log file path (default: ./.indie.log)
  --lines <n>         Number of tail lines (default: 120)
  --no-follow         Print only, do not follow
  -h, --help          Show this help
USAGE
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --log-file)
      LOG_FILE="$2"
      shift 2
      ;;
    --lines)
      LINES="$2"
      shift 2
      ;;
    --no-follow)
      FOLLOW=0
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

if [[ ! -f "$LOG_FILE" ]]; then
  echo "log file not found: $LOG_FILE" >&2
  exit 1
fi

if [[ "$FOLLOW" -eq 1 ]]; then
  tail -n "$LINES" -f "$LOG_FILE"
else
  tail -n "$LINES" "$LOG_FILE"
fi


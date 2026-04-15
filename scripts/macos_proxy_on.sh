#!/usr/bin/env bash
set -euo pipefail

PROXY_HOST="${PROXY_HOST:-127.0.0.1}"
PROXY_PORT="${PROXY_PORT:-17781}"
BYPASS="${BYPASS:-127.0.0.1 localhost}"
READY_URL="${READY_URL:-http://${PROXY_HOST}:${PROXY_PORT}/healthz}"
CURL_TIMEOUT="${CURL_TIMEOUT:-2}"
SKIP_READY_CHECK=0
SERVICES=()

usage() {
  cat <<'USAGE'
Usage:
  bash ./scripts/macos_proxy_on.sh [options]

Options:
  --host <host>          Proxy host (default: 127.0.0.1)
  --port <port>          Proxy port (default: 17781)
  --bypass "<domains>"   Space-separated bypass domains (default: "127.0.0.1 localhost")
  --ready-url <url>      indie proxy readiness URL (default: http://127.0.0.1:17781/healthz)
  --timeout <sec>        Readiness curl timeout seconds (default: 2)
  --skip-ready-check     Skip readiness check before applying system proxy
  --service <name>       Apply to specific network service (repeatable). Default: all active services.
  -h, --help             Show help

Examples:
  bash ./scripts/macos_proxy_on.sh
  bash ./scripts/macos_proxy_on.sh --service "Wi-Fi"
USAGE
}

list_services() {
  networksetup -listallnetworkservices 2>/dev/null | sed '1d' | sed '/^\*/d'
}

apply_service() {
  local svc="$1"
  echo "Enabling proxy for service: ${svc}"
  networksetup -setwebproxy "$svc" "$PROXY_HOST" "$PROXY_PORT"
  networksetup -setsecurewebproxy "$svc" "$PROXY_HOST" "$PROXY_PORT"
  # shellcheck disable=SC2086
  networksetup -setproxybypassdomains "$svc" $BYPASS
  networksetup -setwebproxystate "$svc" on
  networksetup -setsecurewebproxystate "$svc" on
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --host)
      PROXY_HOST="$2"
      shift 2
      ;;
    --port)
      PROXY_PORT="$2"
      shift 2
      ;;
    --bypass)
      BYPASS="$2"
      shift 2
      ;;
    --ready-url)
      READY_URL="$2"
      shift 2
      ;;
    --timeout)
      CURL_TIMEOUT="$2"
      shift 2
      ;;
    --skip-ready-check)
      SKIP_READY_CHECK=1
      shift
      ;;
    --service)
      SERVICES+=("$2")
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

if ! command -v networksetup >/dev/null 2>&1; then
  echo "ERROR: networksetup not found (macOS only)." >&2
  exit 1
fi

if [[ "$SKIP_READY_CHECK" -eq 0 ]]; then
  if ! curl -fsS --max-time "$CURL_TIMEOUT" "$READY_URL" >/dev/null 2>&1; then
    echo "ERROR: indie proxy not ready: ${READY_URL}" >&2
    echo "hint: start indie and verify C-HTTPS listener before enabling system proxy." >&2
    exit 1
  fi
fi

if [[ ${#SERVICES[@]} -eq 0 ]]; then
  while IFS= read -r svc; do
    [[ -n "$svc" ]] && SERVICES+=("$svc")
  done < <(list_services)
fi

if [[ ${#SERVICES[@]} -eq 0 ]]; then
  echo "ERROR: no network services found." >&2
  exit 1
fi

for svc in "${SERVICES[@]}"; do
  apply_service "$svc"
done

echo "System proxy enabled: ${PROXY_HOST}:${PROXY_PORT}"

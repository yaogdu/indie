#!/usr/bin/env bash
set -euo pipefail

SERVICES=()

usage() {
  cat <<'USAGE'
Usage:
  bash ./scripts/macos_proxy_off.sh [options]

Options:
  --service <name>   Disable proxy for specific network service (repeatable). Default: all active services.
  -h, --help         Show help

Examples:
  bash ./scripts/macos_proxy_off.sh
  bash ./scripts/macos_proxy_off.sh --service "Wi-Fi"
USAGE
}

list_services() {
  networksetup -listallnetworkservices 2>/dev/null | sed '1d' | sed '/^\*/d'
}

disable_service() {
  local svc="$1"
  echo "Disabling proxy for service: ${svc}"
  networksetup -setwebproxystate "$svc" off
  networksetup -setsecurewebproxystate "$svc" off
}

while [[ $# -gt 0 ]]; do
  case "$1" in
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
  disable_service "$svc"
done

echo "System proxy disabled."

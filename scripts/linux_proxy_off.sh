#!/usr/bin/env bash
set -euo pipefail

ENV_FILE="${ENV_FILE:-${HOME}/.config/environment.d/indie-proxy.conf}"
REMOVE_ENV_FILE=1
APPLY_GNOME=1
PRINT_ONLY=0

usage() {
  cat <<'USAGE'
Usage:
  bash ./scripts/linux_proxy_off.sh [options]

Options:
  --env-file <path>      environment.d file path (default: ~/.config/environment.d/indie-proxy.conf)
  --keep-env-file        Keep environment.d file
  --no-gnome             Do not attempt GNOME gsettings cleanup
  --print-only           Print unset commands only (do not change system files/settings)
  -h, --help             Show help
USAGE
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --env-file)
      ENV_FILE="$2"
      shift 2
      ;;
    --keep-env-file)
      REMOVE_ENV_FILE=0
      shift
      ;;
    --no-gnome)
      APPLY_GNOME=0
      shift
      ;;
    --print-only)
      PRINT_ONLY=1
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

if [[ "$(uname -s | tr '[:upper:]' '[:lower:]')" != "linux" ]]; then
  echo "ERROR: linux_proxy_off.sh is Linux-only." >&2
  exit 1
fi

UNSETS=(
  "unset HTTP_PROXY"
  "unset HTTPS_PROXY"
  "unset ALL_PROXY"
  "unset NO_PROXY"
)

if [[ "$PRINT_ONLY" -eq 1 ]]; then
  printf '%s\n' "${UNSETS[@]}"
  exit 0
fi

if [[ "$REMOVE_ENV_FILE" -eq 1 ]] && [[ -f "$ENV_FILE" ]]; then
  rm -f "$ENV_FILE"
  echo "Removed environment file: ${ENV_FILE}"
fi

if [[ "$APPLY_GNOME" -eq 1 ]] && command -v gsettings >/dev/null 2>&1; then
  gsettings set org.gnome.system.proxy mode 'none' || true
  echo "Cleared GNOME proxy settings (best effort)."
fi

echo "Linux proxy onboarding disabled."
echo "For current shell, run:"
printf '  %s\n' "${UNSETS[@]}"

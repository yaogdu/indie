#!/usr/bin/env bash
set -euo pipefail

PROXY_HOST="${PROXY_HOST:-127.0.0.1}"
PROXY_PORT="${PROXY_PORT:-17781}"
NO_PROXY_LIST="${NO_PROXY_LIST:-127.0.0.1,localhost}"
READY_URL="${READY_URL:-http://${PROXY_HOST}:${PROXY_PORT}/healthz}"
CURL_TIMEOUT="${CURL_TIMEOUT:-2}"
ENV_FILE="${ENV_FILE:-${HOME}/.config/environment.d/indie-proxy.conf}"
WRITE_ENV_FILE=1
APPLY_GNOME=1
SKIP_READY_CHECK=0
PRINT_ONLY=0

usage() {
  cat <<'USAGE'
Usage:
  bash ./scripts/linux_proxy_on.sh [options]

Options:
  --host <host>          Proxy host (default: 127.0.0.1)
  --port <port>          Proxy port (default: 17781)
  --no-proxy <csv>       NO_PROXY hosts, comma-separated (default: 127.0.0.1,localhost)
  --ready-url <url>      Readiness URL (default: http://127.0.0.1:17781/healthz)
  --timeout <sec>        Readiness timeout seconds (default: 2)
  --skip-ready-check     Skip readiness probe
  --env-file <path>      environment.d file path (default: ~/.config/environment.d/indie-proxy.conf)
  --no-env-file          Do not write environment.d file
  --no-gnome             Do not attempt GNOME gsettings proxy setup
  --print-only           Print export commands only (do not change system files/settings)
  -h, --help             Show help
USAGE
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
    --no-proxy)
      NO_PROXY_LIST="$2"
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
    --env-file)
      ENV_FILE="$2"
      shift 2
      ;;
    --no-env-file)
      WRITE_ENV_FILE=0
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
  echo "ERROR: linux_proxy_on.sh is Linux-only." >&2
  exit 1
fi

if [[ "$SKIP_READY_CHECK" -eq 0 ]]; then
  if ! curl -fsS --max-time "$CURL_TIMEOUT" "$READY_URL" >/dev/null 2>&1; then
    echo "ERROR: indie proxy not ready: ${READY_URL}" >&2
    echo "hint: start indie and ensure channels.c_https.listen is reachable." >&2
    exit 1
  fi
fi

PROXY_URL="http://${PROXY_HOST}:${PROXY_PORT}"
EXPORTS=(
  "export HTTP_PROXY=${PROXY_URL}"
  "export HTTPS_PROXY=${PROXY_URL}"
  "export ALL_PROXY=${PROXY_URL}"
  "export NO_PROXY=${NO_PROXY_LIST}"
)

if [[ "$PRINT_ONLY" -eq 1 ]]; then
  printf '%s\n' "${EXPORTS[@]}"
  exit 0
fi

if [[ "$WRITE_ENV_FILE" -eq 1 ]]; then
  mkdir -p "$(dirname "$ENV_FILE")"
  cat >"$ENV_FILE" <<EOF
HTTP_PROXY=${PROXY_URL}
HTTPS_PROXY=${PROXY_URL}
ALL_PROXY=${PROXY_URL}
NO_PROXY=${NO_PROXY_LIST}
EOF
  echo "Wrote environment file: ${ENV_FILE}"
fi

if [[ "$APPLY_GNOME" -eq 1 ]] && command -v gsettings >/dev/null 2>&1; then
  IFS=',' read -r -a np_hosts <<<"$NO_PROXY_LIST"
  gnome_ignore="["
  for i in "${!np_hosts[@]}"; do
    host="$(echo "${np_hosts[$i]}" | xargs)"
    [[ -z "$host" ]] && continue
    if [[ "$gnome_ignore" != "[" ]]; then
      gnome_ignore+=", "
    fi
    gnome_ignore+="'${host}'"
  done
  gnome_ignore+="]"
  gsettings set org.gnome.system.proxy mode 'manual' || true
  gsettings set org.gnome.system.proxy.http host "${PROXY_HOST}" || true
  gsettings set org.gnome.system.proxy.http port "${PROXY_PORT}" || true
  gsettings set org.gnome.system.proxy.https host "${PROXY_HOST}" || true
  gsettings set org.gnome.system.proxy.https port "${PROXY_PORT}" || true
  gsettings set org.gnome.system.proxy ignore-hosts "${gnome_ignore}" || true
  echo "Applied GNOME proxy settings (best effort)."
fi

echo "Linux proxy onboarding prepared."
echo "For current shell, run:"
printf '  %s\n' "${EXPORTS[@]}"

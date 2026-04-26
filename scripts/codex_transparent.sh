#!/usr/bin/env bash
# DEPRECATED: transparent interception is no longer a supported public indie path.
# Prefer scripts/codex_via_indie.sh or explicit base_url / proxy configuration.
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

parse_chttps_field() {
  local cfg="$1"
  local key="$2"
  [[ -f "$cfg" ]] || return 0
  awk -v target="$key" '
    /^[[:space:]]*c_https:[[:space:]]*$/ { in_chttps=1; next }
    in_chttps && /^[[:space:]]{4}[A-Za-z0-9_]+:[[:space:]]*$/ { in_chttps=0 }
    in_chttps {
      line=$0
      if (match(line, "^[[:space:]]*" target ":[[:space:]]*")) {
        sub("^[[:space:]]*" target ":[[:space:]]*", "", line)
        gsub(/["'"'"']/, "", line)
        gsub(/[[:space:]]+$/, "", line)
        print line
        exit
      }
    }
  ' "$cfg"
}

detect_codex_provider() {
  local cfg="$1"
  [[ -f "$cfg" ]] || return 0
  awk -F= '
    /^[[:space:]]*model_provider[[:space:]]*=/ {
      gsub(/["[:space:]]/, "", $2)
      print $2
      exit
    }
  ' "$cfg"
}

load_dashboard_token() {
  if [[ ! -f "$TOKEN_FILE" ]]; then
    printf '%s' ""
    return 0
  fi
  tr -d '\n' < "$TOKEN_FILE"
}

require_dashboard_token() {
  DASHBOARD_TOKEN="$(load_dashboard_token)"
  if [[ -z "$DASHBOARD_TOKEN" ]]; then
    echo "ERR: dashboard token file not found or empty: ${TOKEN_FILE}" >&2
    exit 1
  fi
}

dashboard_get() {
  local path="$1"
  require_dashboard_token
  curl -fsS \
    -H "Authorization: Bearer ${DASHBOARD_TOKEN}" \
    "${DASHBOARD_URL}${path}"
}

dashboard_post() {
  local path="$1"
  local payload="$2"
  require_dashboard_token
  curl -fsS \
    -H "Authorization: Bearer ${DASHBOARD_TOKEN}" \
    -H "Content-Type: application/json" \
    -X POST \
    --data-binary "$payload" \
    "${DASHBOARD_URL}${path}"
}

usage() {
  cat <<'USAGE'
DEPRECATED: transparent interception is kept only for compatibility testing.
Prefer `bash ./scripts/codex_via_indie.sh` for the supported Codex onboarding flow.

Usage:
  bash ./scripts/codex_transparent.sh <apply|status|bootstrap|run|bootstrap-run> [options] [-- <codex args...>]

Commands:
  apply          [deprecated] enable transparent interception for api.openai.com and route upstream to a custom OpenAI-compatible endpoint
  status         [deprecated] print current upstream governance and transparent interception documents
  bootstrap      [deprecated] build indie, restart helper + indie, apply runtime config, and reload PF rules
  run            [deprecated] launch codex with a temporary transparent-friendly base_url
  bootstrap-run  [deprecated] run bootstrap, then launch codex with transparent override

Options:
  --indie-config <path>     indie config path (default: ./indie.yaml)
  --codex-config <path>     codex config path (default: ~/.codex/config.toml)
  --dashboard-url <url>     dashboard base url (default: http://127.0.0.1:17800)
  --token-file <path>       dashboard token file (default: ./.indie_dashboard_token)
  --provider <id>           codex provider id to override (default: current model_provider)
  --intercept-host <host>   transparent target host (default: api.openai.com)
  --mitm-base-url <url>     temporary codex base_url for transparent mode (default: https://api.openai.com/v1)
  --upstream-base-url <url> real upstream chosen by governance (default: https://example.com/openai)
  --profile-id <id>         upstream governance profile id (default: custom-openai)
  --no-helper-up            do not auto-start transparent helper on apply
  --no-ipv4first            do not inject NODE_OPTIONS=--dns-result-order=ipv4first on run
  -h, --help                show help

Examples:
  bash ./scripts/codex_via_indie.sh
  bash ./scripts/codex_transparent.sh status
USAGE
}

ACTION="${1:-}"
if [[ $# -gt 0 ]]; then
  shift
fi

if [[ -z "$ACTION" || "$ACTION" == "-h" || "$ACTION" == "--help" ]]; then
  usage
  exit 0
fi

INDIE_CONFIG="${INDIE_CONFIG:-${ROOT_DIR}/indie.yaml}"
CODEX_CONFIG="${CODEX_CONFIG:-${HOME}/.codex/config.toml}"
DASHBOARD_URL="${DASHBOARD_URL:-http://127.0.0.1:17800}"
TOKEN_FILE="${TOKEN_FILE:-${ROOT_DIR}/.indie_dashboard_token}"
PROVIDER_ID="${PROVIDER_ID:-}"
INTERCEPT_HOST="${INTERCEPT_HOST:-api.openai.com}"
MITM_BASE_URL="${MITM_BASE_URL:-https://api.openai.com/v1}"
UPSTREAM_BASE_URL="${UPSTREAM_BASE_URL:-https://example.com/openai}"
PROFILE_ID="${PROFILE_ID:-custom-openai}"
AUTO_HELPER_UP=1
FORCE_IPV4FIRST=1
EXTRA_ARGS=()

while [[ $# -gt 0 ]]; do
  case "$1" in
    --indie-config)
      INDIE_CONFIG="$2"
      shift 2
      ;;
    --codex-config)
      CODEX_CONFIG="$2"
      shift 2
      ;;
    --dashboard-url)
      DASHBOARD_URL="$2"
      shift 2
      ;;
    --token-file)
      TOKEN_FILE="$2"
      shift 2
      ;;
    --provider)
      PROVIDER_ID="$2"
      shift 2
      ;;
    --intercept-host)
      INTERCEPT_HOST="$2"
      shift 2
      ;;
    --mitm-base-url)
      MITM_BASE_URL="$2"
      shift 2
      ;;
    --upstream-base-url)
      UPSTREAM_BASE_URL="$2"
      shift 2
      ;;
    --profile-id)
      PROFILE_ID="$2"
      shift 2
      ;;
    --no-helper-up)
      AUTO_HELPER_UP=0
      shift
      ;;
    --no-ipv4first)
      FORCE_IPV4FIRST=0
      shift
      ;;
    --)
      shift
      EXTRA_ARGS=("$@")
      break
      ;;
    -h|--help|"")
      usage
      exit 0
      ;;
    *)
      echo "unknown option: $1" >&2
      exit 1
      ;;
  esac
done

INDIE_CONFIG="$(resolve_path "$INDIE_CONFIG" "$CALLER_DIR")"
CODEX_CONFIG="$(resolve_path "$CODEX_CONFIG" "$CALLER_DIR")"
TOKEN_FILE="$(resolve_path "$TOKEN_FILE" "$CALLER_DIR")"

if [[ -z "$PROVIDER_ID" ]]; then
  PROVIDER_ID="$(detect_codex_provider "$CODEX_CONFIG" || true)"
fi
if [[ -z "$PROVIDER_ID" ]]; then
  echo "ERR: unable to detect codex model_provider from ${CODEX_CONFIG}" >&2
  exit 1
fi

LISTENER="$(parse_chttps_field "$INDIE_CONFIG" "listen" || true)"
CA_CERT_PATH_RAW="$(parse_chttps_field "$INDIE_CONFIG" "ca_cert_path" || true)"
if [[ -z "$LISTENER" ]]; then
  LISTENER="127.0.0.1:17781"
fi
if [[ -n "$CA_CERT_PATH_RAW" ]]; then
  if [[ "$CA_CERT_PATH_RAW" = /* ]]; then
    CA_CERT_PATH="$CA_CERT_PATH_RAW"
  else
    CA_CERT_PATH="$(cd "$(dirname "$INDIE_CONFIG")" && pwd)/$CA_CERT_PATH_RAW"
  fi
else
  CA_CERT_PATH=""
fi

apply_transparent_runtime() {
  if [[ "$AUTO_HELPER_UP" == "1" ]]; then
    bash "${ROOT_DIR}/scripts/transparent_helper.sh" up
  fi
  dashboard_post "/api/upstream/governance" "$(cat <<JSON
{"document":{"enabled":true,"default_profile":"${PROFILE_ID}","profiles":[{"id":"${PROFILE_ID}","base_url":"${UPSTREAM_BASE_URL}","provider":"openai","enabled":true,"description":"codex transparent upstream"}],"routes":[]}}
JSON
)"
  echo
  dashboard_post "/api/transparent/interception" "$(cat <<JSON
{"document":{"enabled":true,"platform_mode":"auto","fail_open_policy":"bypass","listener":"${LISTENER}","target_hosts":["${INTERCEPT_HOST}"],"status_hint":"codex transparent via ${INTERCEPT_HOST} -> ${UPSTREAM_BASE_URL}"}}
JSON
)"
  echo
  echo "Applied transparent interception runtime documents."
  echo "provider: ${PROVIDER_ID}"
  echo "listener: ${LISTENER}"
  echo "intercept_host: ${INTERCEPT_HOST}"
  echo "upstream_base_url: ${UPSTREAM_BASE_URL}"
}

print_transparent_status() {
  echo "provider: ${PROVIDER_ID}"
  echo "listener: ${LISTENER}"
  echo "mitm_base_url: ${MITM_BASE_URL}"
  echo "upstream_base_url: ${UPSTREAM_BASE_URL}"
  echo "--- upstream governance ---"
  dashboard_get "/api/upstream/governance"
  echo
  echo "--- transparent interception ---"
  dashboard_get "/api/transparent/interception"
  echo
}

run_codex_transparent() {
  if ! command -v codex >/dev/null 2>&1; then
    echo "ERR: codex command not found" >&2
    exit 1
  fi
  if [[ -z "$CA_CERT_PATH" || ! -f "$CA_CERT_PATH" ]]; then
    echo "ERR: C-HTTPS CA cert not found: ${CA_CERT_PATH:-<empty>}" >&2
    exit 1
  fi
  if [[ ${#EXTRA_ARGS[@]} -eq 0 ]]; then
    EXTRA_ARGS=(-m gpt-5.4)
  fi
  if [[ "$MITM_BASE_URL" != */v1 ]]; then
    echo "WARN: MITM base_url does not end with /v1: ${MITM_BASE_URL}" >&2
    echo "      Codex responses wire_api will request /responses relative to base_url." >&2
    echo "      For transparent mode, prefer https://api.openai.com/v1." >&2
  fi
  echo "Launching codex with transparent base_url override."
  echo "provider: ${PROVIDER_ID}"
  echo "base_url: ${MITM_BASE_URL}"
  echo "NODE_EXTRA_CA_CERTS: ${CA_CERT_PATH}"
  launch_env=(NODE_EXTRA_CA_CERTS="${CA_CERT_PATH}")
  if [[ "$FORCE_IPV4FIRST" == "1" ]]; then
    if [[ -n "${NODE_OPTIONS:-}" ]]; then
      launch_env+=(NODE_OPTIONS="--dns-result-order=ipv4first ${NODE_OPTIONS}")
    else
      launch_env+=(NODE_OPTIONS="--dns-result-order=ipv4first")
    fi
    echo "NODE_OPTIONS: --dns-result-order=ipv4first${NODE_OPTIONS:+ + existing NODE_OPTIONS}"
    echo "note: this only affects Node-based subprocesses; Codex CLI itself is a Rust binary."
  fi
  exec env "${launch_env[@]}" \
    codex \
    -c "model_providers.${PROVIDER_ID}.base_url=\"${MITM_BASE_URL}\"" \
    -c "model_providers.${PROVIDER_ID}.requires_openai_auth=false" \
    -c 'preferred_auth_method="apikey"' \
    "${EXTRA_ARGS[@]}"
}

bootstrap_transparent() {
  echo "[1/5] Building indie..."
  (
    cd "$ROOT_DIR"
    GOCACHE="${GOCACHE:-/tmp/indie-go-cache}" \
    GOMODCACHE="${GOMODCACHE:-/tmp/indie-go-mod-cache}" \
    go build -o "${ROOT_DIR}/bin/indie" ./cmd/indie
  )

  echo "[2/5] Restarting helper and indie..."
  bash "${ROOT_DIR}/scripts/transparent_helper.sh" down
  bash "${ROOT_DIR}/scripts/indie_start.sh" --replace --wait-ready 10 -- sleep 2147483647
  bash "${ROOT_DIR}/scripts/transparent_helper.sh" up

  echo "[3/5] Applying transparent runtime documents..."
  local saved_auto_helper_up="$AUTO_HELPER_UP"
  AUTO_HELPER_UP=0
  apply_transparent_runtime
  AUTO_HELPER_UP="$saved_auto_helper_up"

  echo
  echo "[4/5] Reloading PF interception rules..."
  sudo bash "${ROOT_DIR}/scripts/transparent_interception.sh" disable --mode auto --listener "${LISTENER}" --targets "${INTERCEPT_HOST}"
  sudo bash "${ROOT_DIR}/scripts/transparent_interception.sh" enable --mode auto --listener "${LISTENER}" --targets "${INTERCEPT_HOST}" --json

  echo
  echo "[5/5] Checking interception status..."
  bash "${ROOT_DIR}/scripts/transparent_interception.sh" status --mode auto --listener "${LISTENER}" --targets "${INTERCEPT_HOST}" --json
}

case "$ACTION" in
  status)
    print_transparent_status
    ;;
  apply)
    apply_transparent_runtime
    echo
    echo "Next:"
    echo "  bash ./scripts/codex_transparent.sh bootstrap-run -- -m gpt-5.4"
    echo "  bash ./scripts/codex_transparent.sh run -- -m gpt-5.4"
    ;;
  bootstrap)
    bootstrap_transparent
    echo
    echo "Next:"
    echo "  bash ./scripts/codex_transparent.sh run -- -m gpt-5.4"
    ;;
  run)
    run_codex_transparent
    ;;
  bootstrap-run)
    bootstrap_transparent
    echo
    run_codex_transparent
    ;;
  *)
    usage >&2
    exit 1
    ;;
esac

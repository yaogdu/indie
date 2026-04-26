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

detect_effective_workspace_dir() {
  local idx=1
  local arg=""
  local next=""
  while [[ $idx -lt ${#CMD[@]} ]]; do
    arg="${CMD[$idx]}"
    case "$arg" in
      -C|--cd)
        if (( idx + 1 < ${#CMD[@]} )); then
          next="${CMD[$((idx + 1))]}"
          resolve_path "$next" "$CALLER_DIR"
          return 0
        fi
        ;;
      --cd=*)
        resolve_path "${arg#--cd=}" "$CALLER_DIR"
        return 0
        ;;
    esac
    ((idx++))
  done
  printf '%s' "$CALLER_DIR"
}

encode_repo_path_segment() {
  local repo_path="$1"
  if [[ -z "$repo_path" ]]; then
    printf '%s' ""
    return 0
  fi
  printf '%s' "$repo_path" | base64 | tr -d '\n=' | tr '/+' '_-'
}

build_lhttp_base_url() {
  local listen_url="$1"
  local repo_path="$2"
  local encoded=""
  if [[ -z "$repo_path" ]]; then
    printf '%s' "${listen_url%/}"
    return 0
  fi
  encoded="$(encode_repo_path_segment "$repo_path")"
  if [[ -z "$encoded" ]]; then
    printf '%s' "${listen_url%/}"
    return 0
  fi
  printf '%s/__indie/repo/%s' "${listen_url%/}" "$encoded"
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

parse_lhttp_field() {
  local cfg="$1"
  local key="$2"
  [[ -f "$cfg" ]] || return 0
  awk -v target="$key" '
    /^[[:space:]]*l_http:[[:space:]]*$/ { in_lhttp=1; next }
    in_lhttp && /^[[:space:]]{4}[A-Za-z0-9_]+:[[:space:]]*$/ { in_lhttp=0 }
    in_lhttp {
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

split_listen_port() {
  local addr="$1"
  addr="${addr##*:}"
  printf '%s' "$addr"
}

split_listen_host() {
  local addr="$1"
  if [[ "$addr" == \[*\]:* ]]; then
    addr="${addr#\[}"
    addr="${addr%\]:*}"
    printf '%s' "$addr"
    return 0
  fi
  if [[ "$addr" == *:* ]]; then
    addr="${addr%:*}"
    if [[ -z "$addr" || "$addr" == "0.0.0.0" || "$addr" == "::" || "$addr" == "[::]" ]]; then
      printf '%s' "127.0.0.1"
      return 0
    fi
    printf '%s' "$addr"
    return 0
  fi
  printf '%s' "127.0.0.1"
}

load_dashboard_token() {
  local token_file="$1"
  [[ -f "$token_file" ]] || return 0
  tr -d '\r\n' < "$token_file"
}

require_dashboard_token() {
  DASHBOARD_TOKEN="$(load_dashboard_token "$TOKEN_FILE" || true)"
  if [[ -z "${DASHBOARD_TOKEN:-}" ]]; then
    echo "ERR: dashboard token file not found or empty: ${TOKEN_FILE}" >&2
    echo "     Try: bash ./scripts/codex_via_indie.sh --bootstrap-only" >&2
    exit 1
  fi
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

dashboard_get() {
  local path="$1"
  require_dashboard_token
  curl -fsS \
    -H "Authorization: Bearer ${DASHBOARD_TOKEN}" \
    "${DASHBOARD_URL}${path}"
}

wait_http_ready() {
  local url="$1"
  local wait_seconds="$2"
  local deadline=$((SECONDS + wait_seconds))
  command -v curl >/dev/null 2>&1 || return 1
  while :; do
    if curl -fsS "$url" >/dev/null 2>&1; then
      return 0
    fi
    if (( SECONDS >= deadline )); then
      return 1
    fi
    sleep 0.2
  done
}

indie_ready() {
  local listen_addr="$1"
  local token_file="$2"
  local ready_url=""
  local token=""
  [[ -n "$listen_addr" ]] || return 1
  command -v curl >/dev/null 2>&1 || return 1
  ready_url="http://${listen_addr}/readyz"
  token="$(load_dashboard_token "$token_file" || true)"
  if [[ -n "$token" ]]; then
    if curl -fsS -H "Authorization: Bearer ${token}" "$ready_url" >/dev/null 2>&1; then
      return 0
    fi
  fi
  curl -fsS "$ready_url" >/dev/null 2>&1
}

bootstrap_indie() {
  local listen_addr=""
  local start_args=()
  local use_replace="$REPLACE_INDIE"

  listen_addr="$(parse_console_listen "$INDIE_CONFIG" || true)"
  if [[ "$BUILD_INDIE" -eq 1 ]] && [[ "$use_replace" -eq 0 ]]; then
    echo "bootstrap requested with --build-indie; restarting with --replace"
    use_replace=1
  fi

  if [[ "$BUILD_INDIE" -eq 0 ]] && [[ "$use_replace" -eq 0 ]] && indie_ready "$listen_addr" "$TOKEN_FILE"; then
    echo "indie already ready: http://${listen_addr}/readyz"
    return 0
  fi

  if [[ "$use_replace" -eq 0 ]] && [[ -n "$listen_addr" ]]; then
    echo "indie not ready on http://${listen_addr}/readyz; restarting with --replace"
    use_replace=1
  fi

  start_args=(
    bash "${ROOT_DIR}/scripts/indie_start.sh"
    --config "$INDIE_CONFIG"
    --wait-ready "$WAIT_READY_SECONDS"
  )
  if [[ "$BUILD_INDIE" -eq 1 ]]; then
    start_args+=(--build)
  fi
  if [[ "$use_replace" -eq 1 ]]; then
    start_args+=(--replace)
  fi
  "${start_args[@]}"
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

detect_codex_base_url() {
  local cfg="$1"
  local provider="$2"
  [[ -f "$cfg" ]] || return 0
  [[ -n "$provider" ]] || return 0
  awk -v sec="[model_providers."$provider"]" -F= '
    /^[[:space:]]*\[model_providers\./ {
      in_sec = ($0 == sec)
      next
    }
    in_sec && /^[[:space:]]*base_url[[:space:]]*=/ {
      val=$2
      gsub(/^[[:space:]]+|[[:space:]]+$/, "", val)
      gsub(/^"/, "", val)
      gsub(/"$/, "", val)
      print val
      exit
    }
  ' "$cfg"
}

detect_codex_requires_openai_auth() {
  local cfg="$1"
  local provider="$2"
  [[ -f "$cfg" ]] || return 0
  [[ -n "$provider" ]] || return 0
  awk -v sec="[model_providers."$provider"]" -F= '
    /^[[:space:]]*\[model_providers\./ {
      in_sec = ($0 == sec)
      next
    }
    in_sec && /^[[:space:]]*requires_openai_auth[[:space:]]*=/ {
      val=$2
      gsub(/["[:space:]]/, "", val)
      print tolower(val)
      exit
    }
  ' "$cfg"
}

extract_host() {
  local url="$1"
  local host=""
  host="$(printf '%s' "$url" | sed -E 's#^[A-Za-z]+://##; s#/.*$##; s/:.*$//')"
  printf '%s' "$host"
}

is_loopback_host() {
  local host
  host="$(printf '%s' "$1" | tr '[:upper:]' '[:lower:]')"
  case "$host" in
    ""|"127.0.0.1"|"localhost"|"0.0.0.0"|"::1"|"[::1]"|"::"|"[::]")
      return 0
      ;;
    *)
      return 1
      ;;
  esac
}

load_allowlist_entries() {
  local cfg="$1"
  [[ -f "$cfg" ]] || return 0
  awk '
    /^[[:space:]]*c_https:[[:space:]]*$/ { in_chttps=1; in_allow=0; next }
    in_chttps && /^[[:space:]]*[A-Za-z0-9_]+:[[:space:]]*$/ && $0 !~ /^[[:space:]]*allowlist:[[:space:]]*$/ {
      if (in_allow) in_allow=0
    }
    in_chttps && /^[[:space:]]*allowlist:[[:space:]]*$/ { in_allow=1; next }
    in_allow && /^[[:space:]]*-[[:space:]]*/ {
      line=$0
      sub(/^[[:space:]]*-[[:space:]]*/, "", line)
      gsub(/[[:space:]]+$/, "", line)
      print line
      next
    }
    in_allow && !/^[[:space:]]*-[[:space:]]*/ { in_allow=0 }
  ' "$cfg"
}

host_allowlisted() {
  local host="$1"
  shift
  local entry=""
  host="$(printf '%s' "$host" | tr '[:upper:]' '[:lower:]')"
  for entry in "$@"; do
    entry="$(printf '%s' "$entry" | tr '[:upper:]' '[:lower:]')"
    if [[ -z "$entry" ]]; then
      continue
    fi
    if [[ "$entry" == "$host" ]]; then
      return 0
    fi
    if [[ "$entry" == "*."* ]]; then
      local base="${entry#*.}"
      if [[ "$host" == *".${base}" ]]; then
        return 0
      fi
    fi
  done
  return 1
}

json_quote() {
  local value="$1"
  value="${value//\\/\\\\}"
  value="${value//\"/\\\"}"
  value="${value//$'\n'/\\n}"
  value="${value//$'\r'/\\r}"
  value="${value//$'\t'/\\t}"
  printf '"%s"' "$value"
}

sync_lhttp_runtime() {
  local upstream_json=""
  upstream_json="$(json_quote "$UPSTREAM_BASE_URL")"
  if [[ "$KEEP_UPSTREAM_GOVERNANCE" -eq 0 ]]; then
    dashboard_post "/api/upstream/governance" \
      '{"document":{"enabled":false,"default_profile":"","profiles":[],"routes":[]}}' \
      >/dev/null
    local deadline=$((SECONDS + WAIT_READY_SECONDS))
    local payload=""
    while :; do
      payload="$(dashboard_get "/api/upstream/governance" || true)"
      if [[ -n "$payload" ]] && printf '%s' "$payload" | grep -Eq '"enabled"[[:space:]]*:[[:space:]]*false'; then
        break
      fi
      if (( SECONDS >= deadline )); then
        echo "ERR: upstream_governance still enabled after runtime sync" >&2
        if [[ -n "$payload" ]]; then
          echo "$payload" >&2
        fi
        return 1
      fi
      sleep 0.2
    done
  fi
  dashboard_post "/api/settings" \
    "{\"changes\":{\"channels.l_http.enabled\":true,\"channels.single_entry.enabled\":true,\"channels.single_entry.protocol_routes.openai_compatible\":${upstream_json}}}" \
    >/dev/null
}

build_codex_launch_cmd() {
  local base_override="$1"
  LAUNCH_CMD=(
    codex
    -c "model_providers.${PROVIDER_ID}.requires_openai_auth=false"
    -c 'preferred_auth_method="apikey"'
  )
  local has_cd_override=0
  local arg=""
  if [[ ${#CMD[@]} -gt 1 ]]; then
    for arg in "${CMD[@]:1}"; do
      case "$arg" in
        -C|--cd|--cd=*)
          has_cd_override=1
          break
          ;;
      esac
    done
  fi
  if [[ "$has_cd_override" -eq 0 ]]; then
    LAUNCH_CMD+=(-C "$CALLER_DIR")
  fi
  if [[ -n "$base_override" ]]; then
    LAUNCH_CMD+=(-c "model_providers.${PROVIDER_ID}.base_url=\"${base_override}\"")
  fi
  if [[ ${#CMD[@]} -gt 1 ]]; then
    LAUNCH_CMD+=("${CMD[@]:1}")
  fi
}

INDIE_CONFIG="${INDIE_CONFIG:-${ROOT_DIR}/indie.yaml}"
CODEX_CONFIG="${CODEX_CONFIG:-${HOME}/.codex/config.toml}"
DASHBOARD_URL="${DASHBOARD_URL:-}"
TOKEN_FILE="${TOKEN_FILE:-$(dirname "${INDIE_CONFIG}")/.indie_dashboard_token}"
PROXY_HOST="${PROXY_HOST:-127.0.0.1}"
PROXY_PORT="${PROXY_PORT:-17781}"
LHTTP_HOST="${LHTTP_HOST:-127.0.0.1}"
LHTTP_PORT="${LHTTP_PORT:-17780}"
UPSTREAM_BASE_URL="${UPSTREAM_BASE_URL:-}"
NO_PROXY_VALUE="${NO_PROXY_VALUE:-127.0.0.1,localhost,auth.openai.com}"
TOKEN_FILE_EXPLICIT=0
DASHBOARD_URL_EXPLICIT=0
LHTTP_HOST_EXPLICIT=0
LHTTP_PORT_EXPLICIT=0
STRICT_ALLOWLIST=0
PRINT_ONLY=0
NODE_EXTRA_CA_OVERRIDE="${NODE_EXTRA_CA_OVERRIDE:-}"
NO_NODE_EXTRA_CA=0
WITH_ALL_PROXY=0
BOOTSTRAP=0
BOOTSTRAP_ONLY=0
BUILD_INDIE=0
REPLACE_INDIE=0
WAIT_READY_SECONDS="${WAIT_READY_SECONDS:-10}"
CONNECT_MODE="${CONNECT_MODE:-lhttp}"
AUTO_RUNTIME_SYNC=1
KEEP_UPSTREAM_GOVERNANCE=0
CMD=()
LAUNCH_CMD=()
DASHBOARD_TOKEN=""
PROVIDER_ID=""
WORKSPACE_DIR=""

usage() {
  cat <<'USAGE'
Usage:
  bash ./scripts/codex_via_indie.sh [options] [codex args...]
  bash ./scripts/codex_via_indie.sh [options] -- [codex args...]

Default behavior:
  - Start Codex against indie L-HTTP instead of exporting global proxy env
  - Auto-enable `channels.l_http` + `channels.single_entry`
  - Sync `channels.single_entry.protocol_routes.openai_compatible`
    from the current Codex provider base_url

Options:
  --indie-config <path>      indie config file (default: ./indie.yaml)
  --codex-config <path>      codex config file (default: ~/.codex/config.toml)
  --dashboard-url <url>      dashboard base url (default: derived from indie.yaml console.listen)
  --token-file <path>        dashboard token file (default: ./.indie_dashboard_token beside config)
  --upstream-base-url <url>  real upstream base_url synced into single-entry (default: current Codex provider base_url)
  --lhttp-host <host>        local L-HTTP host for Codex override (default: 127.0.0.1)
  --lhttp-port <port>        local L-HTTP port for Codex override (default: 17780 or indie.yaml listen port)
  --via-proxy                launch Codex with explicit proxy env instead of L-HTTP base_url override
  --no-runtime-sync          do not auto-update L-HTTP + single-entry runtime settings
  --keep-upstream-governance do not auto-disable routing.upstream_governance in L-HTTP mode
  --proxy-host <host>        proxy host for --via-proxy (default: 127.0.0.1)
  --proxy-port <port>        proxy port for --via-proxy (default: 17781)
  --no-proxy <value>         NO_PROXY value for --via-proxy
  --bootstrap                ensure indie is running and ready before continuing
  --bootstrap-only           ensure indie is running and ready, sync runtime if needed, then exit
  --build-indie              force rebuild during bootstrap
  --replace-indie            force restart during bootstrap
  --wait-ready <sec>         wait up to N seconds for readiness checks (default: 10)
  --strict-allowlist         fail if current Codex base host is not in C-HTTPS allowlist (proxy mode only)
  --with-all-proxy           also export ALL_PROXY in proxy mode
  --print-only               print diagnosis only, do not launch Codex
  --node-extra-ca <path>     explicitly set NODE_EXTRA_CA_CERTS in proxy mode
  --no-node-extra-ca         disable automatic NODE_EXTRA_CA_CERTS injection in proxy mode
  -h, --help                 show help

Examples:
  bash ./scripts/codex_via_indie.sh --bootstrap
  bash ./scripts/codex_via_indie.sh --bootstrap resume --last
  bash ./scripts/codex_via_indie.sh resume <SESSION_ID>
  bash ./scripts/codex_via_indie.sh --bootstrap-only
  bash ./scripts/codex_via_indie.sh --via-proxy
USAGE
}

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
      DASHBOARD_URL_EXPLICIT=1
      shift 2
      ;;
    --token-file)
      TOKEN_FILE="$2"
      TOKEN_FILE_EXPLICIT=1
      shift 2
      ;;
    --upstream-base-url)
      UPSTREAM_BASE_URL="$2"
      shift 2
      ;;
    --lhttp-host)
      LHTTP_HOST="$2"
      LHTTP_HOST_EXPLICIT=1
      shift 2
      ;;
    --lhttp-port)
      LHTTP_PORT="$2"
      LHTTP_PORT_EXPLICIT=1
      shift 2
      ;;
    --via-proxy)
      CONNECT_MODE="proxy"
      shift
      ;;
    --no-runtime-sync)
      AUTO_RUNTIME_SYNC=0
      shift
      ;;
    --keep-upstream-governance)
      KEEP_UPSTREAM_GOVERNANCE=1
      shift
      ;;
    --proxy-host)
      PROXY_HOST="$2"
      shift 2
      ;;
    --proxy-port)
      PROXY_PORT="$2"
      shift 2
      ;;
    --no-proxy)
      NO_PROXY_VALUE="$2"
      shift 2
      ;;
    --bootstrap)
      BOOTSTRAP=1
      shift
      ;;
    --bootstrap-only)
      BOOTSTRAP=1
      BOOTSTRAP_ONLY=1
      shift
      ;;
    --build-indie)
      BUILD_INDIE=1
      shift
      ;;
    --replace-indie)
      REPLACE_INDIE=1
      shift
      ;;
    --wait-ready)
      WAIT_READY_SECONDS="$2"
      shift 2
      ;;
    --strict-allowlist)
      STRICT_ALLOWLIST=1
      shift
      ;;
    --with-all-proxy)
      WITH_ALL_PROXY=1
      shift
      ;;
    --print-only)
      PRINT_ONLY=1
      shift
      ;;
    --node-extra-ca)
      NODE_EXTRA_CA_OVERRIDE="$2"
      shift 2
      ;;
    --no-node-extra-ca)
      NO_NODE_EXTRA_CA=1
      shift
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    --)
      shift
      CMD=("$@")
      break
      ;;
    *)
      CMD=("$@")
      break
      ;;
  esac
done

if [[ ${#CMD[@]} -eq 0 ]]; then
  CMD=(codex)
elif [[ "${CMD[0]}" != "codex" ]]; then
  CMD=(codex "${CMD[@]}")
fi

INDIE_CONFIG="$(resolve_path "$INDIE_CONFIG" "$CALLER_DIR")"
CODEX_CONFIG="$(resolve_path "$CODEX_CONFIG" "$CALLER_DIR")"
if [[ "$TOKEN_FILE_EXPLICIT" -eq 0 ]]; then
  TOKEN_FILE="$(dirname "${INDIE_CONFIG}")/.indie_dashboard_token"
fi
TOKEN_FILE="$(resolve_path "$TOKEN_FILE" "$CALLER_DIR")"
if [[ -n "$NODE_EXTRA_CA_OVERRIDE" ]]; then
  NODE_EXTRA_CA_OVERRIDE="$(resolve_path "$NODE_EXTRA_CA_OVERRIDE" "$CALLER_DIR")"
fi

if [[ "$DASHBOARD_URL_EXPLICIT" -eq 0 ]]; then
  console_listen="$(parse_console_listen "$INDIE_CONFIG" || true)"
  if [[ -n "$console_listen" ]]; then
    console_host="$(split_listen_host "$console_listen")"
    console_port="$(split_listen_port "$console_listen")"
    DASHBOARD_URL="http://${console_host}:${console_port}"
  else
    DASHBOARD_URL="http://127.0.0.1:17800"
  fi
fi

lhttp_listen="$(parse_lhttp_field "$INDIE_CONFIG" "listen" || true)"
if [[ -n "$lhttp_listen" ]]; then
  if [[ "$LHTTP_PORT_EXPLICIT" -eq 0 ]]; then
    LHTTP_PORT="$(split_listen_port "$lhttp_listen")"
  fi
  if [[ "$LHTTP_HOST_EXPLICIT" -eq 0 ]]; then
    LHTTP_HOST="$(split_listen_host "$lhttp_listen")"
  fi
fi

if [[ "$BOOTSTRAP" -eq 1 ]]; then
  bootstrap_indie
fi

WORKSPACE_DIR="$(detect_effective_workspace_dir)"

PROVIDER_ID="$(detect_codex_provider "$CODEX_CONFIG" || true)"
if [[ -z "$PROVIDER_ID" ]]; then
  echo "ERR: unable to detect codex model_provider from ${CODEX_CONFIG}" >&2
  exit 1
fi

detected_base_url="$(detect_codex_base_url "$CODEX_CONFIG" "$PROVIDER_ID" || true)"
requires_openai_auth="$(detect_codex_requires_openai_auth "$CODEX_CONFIG" "$PROVIDER_ID" || true)"
proxy_url="http://${PROXY_HOST}:${PROXY_PORT}"
lhttp_url="http://${LHTTP_HOST}:${LHTTP_PORT}"

if [[ "$CONNECT_MODE" == "lhttp" && -z "$UPSTREAM_BASE_URL" ]]; then
  UPSTREAM_BASE_URL="$detected_base_url"
fi

mitm_enabled="$(parse_chttps_field "$INDIE_CONFIG" "mitm_enabled" || true)"
ca_cert_path="$(parse_chttps_field "$INDIE_CONFIG" "ca_cert_path" || true)"
mitm_enabled_norm="$(printf '%s' "$mitm_enabled" | tr '[:upper:]' '[:lower:]')"
resolved_node_extra_ca=""
if [[ -n "$NODE_EXTRA_CA_OVERRIDE" ]]; then
  resolved_node_extra_ca="$NODE_EXTRA_CA_OVERRIDE"
elif [[ "$NO_NODE_EXTRA_CA" -eq 0 ]] && [[ -z "${NODE_EXTRA_CA_CERTS:-}" ]]; then
  if [[ "$mitm_enabled_norm" == "true" ]] && [[ -n "$ca_cert_path" ]]; then
    if [[ "$ca_cert_path" = /* ]]; then
      resolved_node_extra_ca="$ca_cert_path"
    else
      resolved_node_extra_ca="$(cd "$(dirname "$INDIE_CONFIG")" && pwd)/$ca_cert_path"
    fi
  fi
fi

if [[ "${requires_openai_auth:-}" == "true" ]]; then
  echo "WARN: requires_openai_auth=true in ${CODEX_CONFIG} for provider ${PROVIDER_ID}."
  echo "      This wrapper will temporarily force apikey mode for the launched Codex process."
fi

if [[ "$CONNECT_MODE" == "lhttp" ]]; then
  if [[ -z "$UPSTREAM_BASE_URL" ]]; then
    echo "ERR: unable to detect upstream base_url from ${CODEX_CONFIG}" >&2
    echo "     Pass --upstream-base-url <url> if your current config already points at indie." >&2
    exit 1
  fi
  upstream_host="$(extract_host "$UPSTREAM_BASE_URL")"
  if is_loopback_host "$upstream_host"; then
    echo "ERR: refusing to sync a loopback upstream base_url: ${UPSTREAM_BASE_URL}" >&2
    echo "     Pass --upstream-base-url with the real upstream provider base_url." >&2
    exit 1
  fi
  echo "Launch mode: L-HTTP base_url override"
  echo "Provider: ${PROVIDER_ID}"
  echo "Workspace dir: ${WORKSPACE_DIR}"
  echo "Local base_url override: $(build_lhttp_base_url "$lhttp_url" "$WORKSPACE_DIR")"
  echo "Upstream base_url: ${UPSTREAM_BASE_URL}"
  if [[ -n "$detected_base_url" ]]; then
    echo "Detected codex base_url: ${detected_base_url}"
  fi
  if [[ "$AUTO_RUNTIME_SYNC" -eq 1 ]]; then
    echo "Runtime sync: enable L-HTTP + single-entry openai_compatible route"
    if [[ "$KEEP_UPSTREAM_GOVERNANCE" -eq 0 ]]; then
      echo "Runtime sync: disable stale upstream_governance routes"
    else
      echo "Runtime sync: keep existing upstream_governance"
    fi
    echo "Dashboard: ${DASHBOARD_URL}"
  else
    echo "Runtime sync: disabled (--no-runtime-sync)"
  fi
else
  allow_entries=()
  while IFS= read -r line; do
    [[ -n "$line" ]] && allow_entries+=("$line")
  done < <(load_allowlist_entries "$INDIE_CONFIG" || true)

  base_host=""
  if [[ -n "${detected_base_url:-}" ]]; then
    base_host="$(extract_host "$detected_base_url")"
  fi

  echo "Launch mode: explicit proxy"
  echo "Provider: ${PROVIDER_ID}"
  echo "Using proxy: ${proxy_url}"
  echo "NO_PROXY: ${NO_PROXY_VALUE}"
  if [[ "$WITH_ALL_PROXY" -eq 1 ]]; then
    echo "Proxy env: HTTP_PROXY/HTTPS_PROXY + ALL_PROXY"
  else
    echo "Proxy env: HTTP_PROXY/HTTPS_PROXY (ALL_PROXY disabled by default)"
  fi
  if [[ -n "$detected_base_url" ]]; then
    echo "Detected codex base_url: ${detected_base_url}"
  fi
  if [[ -n "$base_host" ]]; then
    if host_allowlisted "$base_host" "${allow_entries[@]-}"; then
      echo "Allowlist check: ${base_host} is allowed by indie config."
    else
      echo "WARN: ${base_host} not found in channels.c_https.allowlist (${INDIE_CONFIG})."
      echo "      C-HTTPS may deny with C_HTTPS_UNKNOWN_EGRESS."
      if [[ "$STRICT_ALLOWLIST" -eq 1 ]]; then
        echo "ERROR: strict allowlist enabled; aborting."
        exit 2
      fi
    fi
  fi
  if [[ -n "$resolved_node_extra_ca" ]]; then
    if [[ -f "$resolved_node_extra_ca" ]]; then
      echo "NODE_EXTRA_CA_CERTS: $resolved_node_extra_ca (auto)"
    else
      echo "WARN: NODE_EXTRA_CA_CERTS target not found: $resolved_node_extra_ca"
    fi
  fi
fi

launch_base_override=""
if [[ "$CONNECT_MODE" == "lhttp" ]]; then
  launch_base_override="$(build_lhttp_base_url "$lhttp_url" "$WORKSPACE_DIR")"
fi
build_codex_launch_cmd "$launch_base_override"
echo "Command: ${LAUNCH_CMD[*]}"

if [[ "$PRINT_ONLY" -eq 1 ]]; then
  exit 0
fi

if [[ "$CONNECT_MODE" == "lhttp" ]]; then
  if [[ "$AUTO_RUNTIME_SYNC" -eq 1 ]]; then
    sync_lhttp_runtime
    echo "Synced runtime settings to route L-HTTP OpenAI traffic via ${UPSTREAM_BASE_URL}"
    if [[ "$KEEP_UPSTREAM_GOVERNANCE" -eq 0 ]]; then
      echo "Disabled runtime upstream_governance to avoid stale api_key route denials"
    fi
  fi
  if ! wait_http_ready "${lhttp_url}/healthz" "$WAIT_READY_SECONDS"; then
    echo "ERR: L-HTTP not ready: ${lhttp_url}/healthz" >&2
    echo "     Try: bash ./scripts/codex_via_indie.sh --bootstrap-only" >&2
    exit 1
  fi
  if [[ "$BOOTSTRAP_ONLY" -eq 1 ]]; then
    exit 0
  fi
  exec "${LAUNCH_CMD[@]}"
fi

if [[ "$BOOTSTRAP_ONLY" -eq 1 ]]; then
  exit 0
fi

launch_env=(
  HTTP_PROXY="$proxy_url"
  HTTPS_PROXY="$proxy_url"
  NO_PROXY="$NO_PROXY_VALUE"
)
if [[ "$WITH_ALL_PROXY" -eq 1 ]]; then
  launch_env+=(ALL_PROXY="$proxy_url")
fi
if [[ -n "$resolved_node_extra_ca" ]] && [[ -f "$resolved_node_extra_ca" ]]; then
  launch_env+=(NODE_EXTRA_CA_CERTS="$resolved_node_extra_ca")
fi

exec env "${launch_env[@]}" "${LAUNCH_CMD[@]}"

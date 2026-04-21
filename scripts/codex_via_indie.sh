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

INDIE_CONFIG="${INDIE_CONFIG:-${ROOT_DIR}/indie.yaml}"
CODEX_CONFIG="${CODEX_CONFIG:-${HOME}/.codex/config.toml}"
PROXY_HOST="${PROXY_HOST:-127.0.0.1}"
PROXY_PORT="${PROXY_PORT:-17781}"
NO_PROXY_VALUE="${NO_PROXY_VALUE:-127.0.0.1,localhost,auth.openai.com}"
STRICT_ALLOWLIST=0
PRINT_ONLY=0
NODE_EXTRA_CA_OVERRIDE="${NODE_EXTRA_CA_OVERRIDE:-}"
NO_NODE_EXTRA_CA=0
WITH_ALL_PROXY=0
CMD=()

usage() {
  cat <<'USAGE'
Usage:
  bash ./scripts/codex_via_indie.sh [options] [-- <codex command>]

Options:
  --indie-config <path>   indie config file (default: ./indie.yaml)
  --codex-config <path>   codex config file (default: ~/.codex/config.toml)
  --proxy-host <host>     proxy host (default: 127.0.0.1)
  --proxy-port <port>     proxy port (default: 17781)
  --no-proxy <value>      NO_PROXY value (default: 127.0.0.1,localhost,auth.openai.com)
  --strict-allowlist      fail if codex base host is not in indie allowlist
  --with-all-proxy        also export ALL_PROXY (default: off)
  --print-only            only print env/diagnosis, do not execute codex
  --node-extra-ca <path>  explicitly set NODE_EXTRA_CA_CERTS for codex process
  --no-node-extra-ca      disable automatic NODE_EXTRA_CA_CERTS injection
  -h, --help              show help

Examples:
  bash ./scripts/codex_via_indie.sh
  bash ./scripts/codex_via_indie.sh --strict-allowlist
  bash ./scripts/codex_via_indie.sh -- codex -m gpt-5.4
USAGE
}

detect_codex_base_url() {
  local cfg="$1"
  [[ -f "$cfg" ]] || return 0
  local provider=""
  provider="$(awk -F= '
    /^[[:space:]]*model_provider[[:space:]]*=/ {
      gsub(/["[:space:]]/, "", $2)
      print $2
      exit
    }
  ' "$cfg")"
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
  [[ -f "$cfg" ]] || return 0
  local provider=""
  provider="$(awk -F= '
    /^[[:space:]]*model_provider[[:space:]]*=/ {
      gsub(/["[:space:]]/, "", $2)
      print $2
      exit
    }
  ' "$cfg")"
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

host_allowlisted() {
  local host="$1"
  shift
  local entry=""
  for entry in "$@"; do
    entry="$(printf '%s' "$entry" | tr '[:upper:]' '[:lower:]')"
    host="$(printf '%s' "$host" | tr '[:upper:]' '[:lower:]')"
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
fi

INDIE_CONFIG="$(resolve_path "$INDIE_CONFIG" "$CALLER_DIR")"
CODEX_CONFIG="$(resolve_path "$CODEX_CONFIG" "$CALLER_DIR")"
if [[ -n "$NODE_EXTRA_CA_OVERRIDE" ]]; then
  NODE_EXTRA_CA_OVERRIDE="$(resolve_path "$NODE_EXTRA_CA_OVERRIDE" "$CALLER_DIR")"
fi

proxy_url="http://${PROXY_HOST}:${PROXY_PORT}"
base_url="$(detect_codex_base_url "$CODEX_CONFIG" || true)"
requires_openai_auth="$(detect_codex_requires_openai_auth "$CODEX_CONFIG" || true)"
base_host=""
if [[ -n "${base_url:-}" ]]; then
  base_host="$(extract_host "$base_url")"
fi

allow_entries=()
while IFS= read -r line; do
  [[ -n "$line" ]] && allow_entries+=("$line")
done < <(load_allowlist_entries "$INDIE_CONFIG" || true)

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

echo "Using proxy: ${proxy_url}"
echo "NO_PROXY: ${NO_PROXY_VALUE}"
if [[ "$WITH_ALL_PROXY" -eq 1 ]]; then
  echo "Proxy env: HTTP_PROXY/HTTPS_PROXY + ALL_PROXY"
else
  echo "Proxy env: HTTP_PROXY/HTTPS_PROXY (ALL_PROXY disabled by default)"
fi
if [[ -n "$base_url" ]]; then
  echo "Detected codex base_url: ${base_url}"
fi
if [[ "${requires_openai_auth:-}" == "true" ]]; then
  echo "WARN: requires_openai_auth=true in ${CODEX_CONFIG} for current model provider."
  echo "      Codex may request auth.openai.com/oauth/token even in apikey mode."
  echo "      For custom gateway + API key mode, set requires_openai_auth=false."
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

# Codex OAuth/login path may call auth.openai.com even when base_url is custom.
if host_allowlisted "auth.openai.com" "${allow_entries[@]-}"; then
  echo "Allowlist check: auth.openai.com is allowed (Codex OAuth)."
else
  echo "WARN: auth.openai.com not found in channels.c_https.allowlist (${INDIE_CONFIG})."
  echo "      Codex may fail with oauth/token reconnect errors."
  if [[ "$STRICT_ALLOWLIST" -eq 1 ]]; then
    echo "ERROR: strict allowlist enabled; aborting."
    exit 2
  fi
fi

if [[ -n "$resolved_node_extra_ca" ]]; then
  if [[ -f "$resolved_node_extra_ca" ]]; then
    echo "NODE_EXTRA_CA_CERTS: $resolved_node_extra_ca (auto)"
  else
    echo "WARN: NODE_EXTRA_CA_CERTS target not found: $resolved_node_extra_ca"
  fi
fi

if [[ "$PRINT_ONLY" -eq 1 ]]; then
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
  exec env "${launch_env[@]}" "${CMD[@]}"
fi

exec env "${launch_env[@]}" "${CMD[@]}"

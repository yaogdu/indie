#!/usr/bin/env bash
# DEPRECATED: transparent interception is no longer a public indie onboarding path.
# Kept only for compatibility and internal diagnostics.
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
BIN_PATH="${INDIE_BIN:-${ROOT_DIR}/bin/indie}"

ACTION="${1:-}"
if [[ $# -gt 0 ]]; then
  shift
fi

MODE="auto"
LISTENER=""
TARGETS_CSV=""
FAIL_OPEN="bypass"
STATE_DIR="${TMPDIR:-/tmp}/indie-transparent"
HEALTH_URL=""
JSON_MODE=0
DRY_RUN=0
SKIP_HEALTH_CHECK=0
EXCLUDE_UID=""
PF_ANCHOR="com.indie.transparent"

COMMANDS=()
WARNINGS=()
RESOLVED_IPS=()
LAST_MESSAGE="ok"
LAST_HEALTH_RESULT="unknown"
LAST_VALID=1
RULES_ACTIVE_NOTE=""

usage() {
  cat <<'USAGE'
DEPRECATED: transparent interception is no longer a supported public entry path.
Prefer stable `base_url` or explicit proxy onboarding instead.

Usage:
  bash ./scripts/transparent_interception.sh <validate|render|enable|disable|status> [options]

Options:
  --mode <auto|macos_pf|linux_iptables|linux_nft>
  --listener <host:port>
  --targets <host1,host2,...>
  --fail-open <bypass|remove>
  --state-dir <dir>
  --health-url <url>
  --exclude-uid <uid>
  --skip-health-check
  --dry-run
  --json
  -h, --help
USAGE
}

if [[ -z "${ACTION}" || "${ACTION}" == "-h" || "${ACTION}" == "--help" ]]; then
  usage
  exit 0
fi

while [[ $# -gt 0 ]]; do
  case "$1" in
    --mode)
      MODE="$2"
      shift 2
      ;;
    --listener)
      LISTENER="$2"
      shift 2
      ;;
    --targets)
      TARGETS_CSV="$2"
      shift 2
      ;;
    --fail-open)
      FAIL_OPEN="$2"
      shift 2
      ;;
    --state-dir)
      STATE_DIR="$2"
      shift 2
      ;;
    --health-url)
      HEALTH_URL="$2"
      shift 2
      ;;
    --exclude-uid)
      EXCLUDE_UID="$2"
      shift 2
      ;;
    --skip-health-check)
      SKIP_HEALTH_CHECK=1
      shift
      ;;
    --dry-run)
      DRY_RUN=1
      shift
      ;;
    --json)
      JSON_MODE=1
      shift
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

trim() {
  local s="$1"
  s="${s#${s%%[![:space:]]*}}"
  s="${s%${s##*[![:space:]]}}"
  printf '%s' "$s"
}

json_escape() {
  local s="$1"
  s=${s//\\/\\\\}
  s=${s//\"/\\\"}
  s=${s//$'\n'/\\n}
  s=${s//$'\r'/\\r}
  s=${s//$'\t'/\\t}
  printf '"%s"' "$s"
}

append_json_array() {
  local first=1
  local item
  for item in "$@"; do
    if [[ $first -eq 0 ]]; then
      printf ','
    fi
    first=0
    json_escape "$item"
  done
}

helper_socket_path() {
  if [[ -n "${INDIE_TRANSPARENT_HELPER_SOCKET:-}" ]]; then
    printf '%s' "${INDIE_TRANSPARENT_HELPER_SOCKET}"
    return 0
  fi
  local uid=""
  if [[ -n "${SUDO_UID:-}" ]] && [[ "${SUDO_UID}" =~ ^[0-9]+$ ]]; then
    uid="${SUDO_UID}"
  else
    uid="$(id -u 2>/dev/null || true)"
  fi
  if [[ -n "$uid" ]]; then
    printf '/var/run/indie-transparent-helper-%s.sock' "$uid"
  fi
}

maybe_delegate_to_privileged_helper() {
  if [[ "${INDIE_TRANSPARENT_HELPER_DISABLE:-}" == "1" ]]; then
    return 1
  fi
  case "$ACTION" in
    validate|render|enable|disable|status)
      ;;
    *)
      return 1
      ;;
  esac
  if [[ ! -x "$BIN_PATH" ]]; then
    return 1
  fi
  local socket=""
  socket="$(helper_socket_path)"
  if [[ -z "$socket" || ! -S "$socket" ]]; then
    return 1
  fi
  local cmd=("$BIN_PATH" "transparent-helper" "$ACTION" "--socket" "$socket")
  if [[ -n "$MODE" ]]; then
    cmd+=("--mode" "$MODE")
  fi
  if [[ -n "$LISTENER" ]]; then
    cmd+=("--listener" "$LISTENER")
  fi
  if [[ -n "$TARGETS_CSV" ]]; then
    cmd+=("--targets" "$TARGETS_CSV")
  fi
  if [[ -n "$FAIL_OPEN" ]]; then
    cmd+=("--fail-open" "$FAIL_OPEN")
  fi
  if [[ -n "$STATE_DIR" ]]; then
    cmd+=("--state-dir" "$STATE_DIR")
  fi
  if [[ -n "$EXCLUDE_UID" ]]; then
    cmd+=("--exclude-uid" "$EXCLUDE_UID")
  fi
  if [[ "$SKIP_HEALTH_CHECK" == "1" ]]; then
    cmd+=("--skip-health-check")
  fi
  if [[ "$DRY_RUN" == "1" ]]; then
    cmd+=("--dry-run")
  fi
  if [[ "$JSON_MODE" == "1" ]]; then
    cmd+=("--json")
  fi
  "${cmd[@]}"
  exit $?
}

detect_platform() {
  local os_name
  os_name="$(uname -s | tr '[:upper:]' '[:lower:]')"
  case "$os_name" in
    darwin)
      echo darwin
      ;;
    linux)
      echo linux
      ;;
    *)
      echo "$os_name"
      ;;
  esac
}

PLATFORM="$(detect_platform)"
if [[ "$PLATFORM" == "darwin" ]]; then
  # /etc/pf.conf on macOS evaluates only com.apple/* anchors by default.
  PF_ANCHOR="com.apple/indie.transparent"
fi

resolve_mode() {
  case "$MODE" in
    auto)
      case "$PLATFORM" in
        darwin)
          echo macos_pf
          ;;
        linux)
          echo linux_iptables
          ;;
        *)
          echo unsupported
          ;;
      esac
      ;;
    macos_pf|linux_iptables|linux_nft)
      echo "$MODE"
      ;;
    *)
      echo unsupported
      ;;
  esac
}

MODE_RESOLVED="$(resolve_mode)"

listener_host() {
  local raw="$1"
  if [[ "$raw" == *:* ]]; then
    printf '%s' "${raw%:*}"
  else
    printf '%s' "$raw"
  fi
}

listener_port() {
  local raw="$1"
  if [[ "$raw" == *:* ]]; then
    printf '%s' "${raw##*:}"
  else
    printf ''
  fi
}

LISTENER_HOST="$(listener_host "$LISTENER")"
LISTENER_PORT="$(listener_port "$LISTENER")"
if [[ -z "$HEALTH_URL" && -n "$LISTENER_PORT" ]]; then
  local_host="$LISTENER_HOST"
  if [[ -z "$local_host" || "$local_host" == "0.0.0.0" || "$local_host" == "::" || "$local_host" == "[::]" ]]; then
    local_host="127.0.0.1"
  fi
  HEALTH_URL="http://${local_host}:${LISTENER_PORT}/healthz"
fi

IFS=',' read -r -a RAW_TARGETS <<<"$TARGETS_CSV"
TARGETS=()
for item in "${RAW_TARGETS[@]:-}"; do
  item="$(trim "$item")"
  [[ -n "$item" ]] || continue
  TARGETS+=("$item")
done

maybe_delegate_to_privileged_helper || true

have_cmd() {
  command -v "$1" >/dev/null 2>&1
}

listener_is_listening() {
  if [[ -z "$LISTENER_PORT" ]]; then
    return 1
  fi
  if have_cmd lsof; then
    if lsof -nP -iTCP:"${LISTENER_PORT}" -sTCP:LISTEN >/dev/null 2>&1; then
      return 0
    fi
  fi
  if have_cmd netstat; then
    if netstat -anp tcp 2>/dev/null | awk -v port=".${LISTENER_PORT}" '$1 ~ /^tcp/ && $4 ~ port"$" && $6 == "LISTEN" { found=1 } END { exit found ? 0 : 1 }'; then
      return 0
    fi
  fi
  return 1
}

target_has_ipv6_answer() {
  local target="$1"
  local output=""
  case "$PLATFORM" in
    darwin)
      if have_cmd dscacheutil; then
        output="$(dscacheutil -q host -a name "$target" 2>/dev/null | awk '/ipv6_address/ {print $2}' | sort -u || true)"
        [[ -n "$output" ]] && return 0
      fi
      ;;
    linux)
      if have_cmd getent; then
        output="$(getent ahostsv6 "$target" 2>/dev/null | awk '{print $1}' | sort -u || true)"
        [[ -n "$output" ]] && return 0
      fi
      ;;
  esac
  return 1
}

resolve_ips_for_target() {
  local target="$1"
  local combined=""
  local results=""
  if [[ "$target" == *"*"* ]]; then
    return 2
  fi
  if [[ "$target" =~ ^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
    printf '%s\n' "$target"
    return 0
  fi
  case "$PLATFORM" in
    linux)
      if have_cmd getent; then
        combined="$(getent ahostsv4 "$target" 2>/dev/null | awk '{print $1}' | sort -u || true)"
        if [[ -n "$combined" ]]; then
          results="${results}"$'\n'"${combined}"
        fi
      fi
      ;;
    darwin)
      if have_cmd dig; then
        local dig_output=""
        local dig_round=""
        # api.openai.com commonly returns different A records across queries.
        # Sample more than once so PF rules cover the address Codex actually dials.
        for _ in 1 2 3 4 5 6 7 8 9 10 11 12; do
          dig_round="$(dig +short "$target" A 2>/dev/null | awk 'NF {print $1}' | sort -u || true)"
          if [[ -n "$dig_round" ]]; then
            if [[ -n "$dig_output" ]]; then
              dig_output="${dig_output}"$'\n'"${dig_round}"
            else
              dig_output="${dig_round}"
            fi
          fi
        done
        dig_output="$(printf '%s\n' "$dig_output" | awk 'NF {print $1}' | sort -u || true)"
        if [[ -n "$dig_output" ]]; then
          results="${results}"$'\n'"${dig_output}"
        fi
      fi
      if have_cmd dscacheutil; then
        combined="$(dscacheutil -q host -a name "$target" 2>/dev/null | awk '/ip_address/ {print $2}' | sort -u || true)"
        if [[ -n "$combined" ]]; then
          results="${results}"$'\n'"${combined}"
        fi
      fi
      ;;
  esac
  if have_cmd python3; then
    combined="$(python3 - <<'PY' "$target"
import socket, sys
host = sys.argv[1]
ips = sorted({item[4][0] for item in socket.getaddrinfo(host, None, family=socket.AF_INET)})
for ip in ips:
    print(ip)
PY
)"
    if [[ -n "$combined" ]]; then
      results="${results}"$'\n'"${combined}"
    fi
  fi
  results="$(printf '%s\n' "$results" | awk 'NF {print $1}' | sort -u || true)"
  if [[ -n "$results" ]]; then
    printf '%s\n' "$results"
    return 0
  fi
  return 1
}

add_cmd() {
  COMMANDS+=("$1")
}

add_warning() {
  WARNINGS+=("$1")
}

reset_plan() {
  COMMANDS=()
}

build_rule_plan() {
  local ip
  reset_plan
  mkdir -p "$STATE_DIR"
  case "$MODE_RESOLVED" in
    linux_iptables)
      add_cmd "iptables -t nat -N INDIE_TRANSPARENT_OUTPUT || true"
      add_cmd "iptables -t nat -F INDIE_TRANSPARENT_OUTPUT"
      if [[ -n "$EXCLUDE_UID" ]]; then
        add_cmd "iptables -t nat -A INDIE_TRANSPARENT_OUTPUT -m owner --uid-owner ${EXCLUDE_UID} -j RETURN"
      fi
      add_cmd "iptables -t nat -A INDIE_TRANSPARENT_OUTPUT -p tcp -d 127.0.0.1 --dport ${LISTENER_PORT} -j RETURN"
      for ip in "${RESOLVED_IPS[@]}"; do
        add_cmd "iptables -t nat -A INDIE_TRANSPARENT_OUTPUT -p tcp -d ${ip} --dport 443 -j REDIRECT --to-ports ${LISTENER_PORT}"
      done
      add_cmd "iptables -t nat -C OUTPUT -p tcp -j INDIE_TRANSPARENT_OUTPUT || iptables -t nat -I OUTPUT 1 -p tcp -j INDIE_TRANSPARENT_OUTPUT"
      ;;
    linux_nft)
      add_cmd "nft add table inet indie_transparent >/dev/null 2>&1 || true"
      add_cmd "nft 'add chain inet indie_transparent output { type nat hook output priority -100; }' >/dev/null 2>&1 || true"
      add_cmd "nft flush chain inet indie_transparent output"
      if [[ -n "$EXCLUDE_UID" ]]; then
        add_cmd "nft add rule inet indie_transparent output meta skuid ${EXCLUDE_UID} return"
      fi
      add_cmd "nft add rule inet indie_transparent output ip daddr 127.0.0.1 tcp dport ${LISTENER_PORT} return"
      for ip in "${RESOLVED_IPS[@]}"; do
        add_cmd "nft add rule inet indie_transparent output ip daddr ${ip} tcp dport 443 redirect to :${LISTENER_PORT}"
      done
      ;;
    macos_pf)
      local anchor_file="${STATE_DIR}/transparent_interception.pf.conf"
      : > "$anchor_file"
      for ip in "${RESOLVED_IPS[@]}"; do
        printf 'rdr pass on lo0 inet proto tcp from any to %s port 443 -> 127.0.0.1 port %s\n' "$ip" "$LISTENER_PORT" >> "$anchor_file"
      done
      for ip in "${RESOLVED_IPS[@]}"; do
        if [[ -n "$EXCLUDE_UID" ]]; then
          printf 'pass out route-to (lo0 127.0.0.1) inet proto tcp from any to %s port 443 user != %s keep state\n' "$ip" "$EXCLUDE_UID" >> "$anchor_file"
        else
          printf 'pass out route-to (lo0 127.0.0.1) inet proto tcp from any to %s port 443 keep state\n' "$ip" >> "$anchor_file"
        fi
      done
      add_cmd "pfctl -q -E >/dev/null 2>&1 || true"
      add_cmd "pfctl -q -a ${PF_ANCHOR} -f ${anchor_file} >/dev/null 2>&1"
      ;;
  esac
}

build_disable_plan() {
  reset_plan
  case "$MODE_RESOLVED" in
    linux_iptables)
      add_cmd "iptables -t nat -D OUTPUT -p tcp -j INDIE_TRANSPARENT_OUTPUT >/dev/null 2>&1 || true"
      add_cmd "iptables -t nat -F INDIE_TRANSPARENT_OUTPUT >/dev/null 2>&1 || true"
      add_cmd "iptables -t nat -X INDIE_TRANSPARENT_OUTPUT >/dev/null 2>&1 || true"
      ;;
    linux_nft)
      add_cmd "nft delete table inet indie_transparent >/dev/null 2>&1 || true"
      ;;
    macos_pf)
      add_cmd "pfctl -q -a ${PF_ANCHOR} -F all >/dev/null 2>&1 || true"
      ;;
  esac
}

rules_active() {
  RULES_ACTIVE_NOTE=""
  case "$MODE_RESOLVED" in
    linux_iptables)
      if have_cmd iptables && iptables -t nat -S INDIE_TRANSPARENT_OUTPUT >/dev/null 2>&1; then
        return 0
      fi
      ;;
    linux_nft)
      if have_cmd nft && nft list table inet indie_transparent >/dev/null 2>&1; then
        return 0
      fi
      ;;
    macos_pf)
      if have_cmd pfctl; then
        local pf_output=""
        if pf_output="$(pfctl -a ${PF_ANCHOR} -s rules 2>&1 >/dev/null)"; then
          return 0
        fi
        if [[ "$pf_output" == *"Permission denied"* ]]; then
          RULES_ACTIVE_NOTE="pfctl status requires sudo on macOS; rules_active may be a false negative in non-root shells"
        fi
      fi
      ;;
  esac
  return 1
}

perform_health_check() {
  if [[ "$SKIP_HEALTH_CHECK" == "1" ]]; then
    LAST_HEALTH_RESULT="skipped"
    return 0
  fi
  if [[ -z "$HEALTH_URL" ]]; then
    LAST_HEALTH_RESULT="missing"
    return 1
  fi
  if have_cmd curl; then
    if curl -fsS --max-time 2 "$HEALTH_URL" >/dev/null 2>&1; then
      LAST_HEALTH_RESULT="ok"
      return 0
    fi
    if [[ "$MODE_RESOLVED" == "macos_pf" ]] && listener_is_listening; then
      LAST_HEALTH_RESULT="listening"
      add_warning "direct /healthz probe failed; falling back to local listener check for macOS transparent mode"
      return 0
    fi
    LAST_HEALTH_RESULT="failed"
    return 1
  fi
  if [[ "$MODE_RESOLVED" == "macos_pf" ]] && listener_is_listening; then
    LAST_HEALTH_RESULT="listening"
    add_warning "curl unavailable; falling back to local listener check for macOS transparent mode"
    return 0
  fi
  LAST_HEALTH_RESULT="unsupported"
  return 1
}

validate_common() {
  local ok=1
  local cmd_name=""
  local target
  local target_ips=()

  LAST_MESSAGE="ok"
  LAST_HEALTH_RESULT="unknown"
  RESOLVED_IPS=()
  WARNINGS=()

  case "$MODE_RESOLVED" in
    unsupported)
      ok=0
      LAST_MESSAGE="unsupported_mode"
      ;;
    linux_iptables)
      cmd_name="iptables"
      ;;
    linux_nft)
      cmd_name="nft"
      ;;
    macos_pf)
      cmd_name="pfctl"
      ;;
  esac

  if [[ -z "$LISTENER_PORT" ]]; then
    ok=0
    LAST_MESSAGE="invalid_listener"
  fi
  if [[ ${#TARGETS[@]} -eq 0 ]]; then
    ok=0
    LAST_MESSAGE="missing_targets"
  fi
  if [[ -n "$cmd_name" ]] && ! have_cmd "$cmd_name"; then
    ok=0
    LAST_MESSAGE="missing_command:${cmd_name}"
  fi

  for target in "${TARGETS[@]}"; do
    local resolved_output=""
    if ! resolved_output="$(resolve_ips_for_target "$target")"; then
      ok=0
      LAST_MESSAGE="resolve_failed:${target}"
      continue
    fi
    target_ips=()
    while IFS= read -r line; do
      line="$(trim "$line")"
      [[ -n "$line" ]] || continue
      target_ips+=("$line")
    done <<< "$resolved_output"
    if [[ ${#target_ips[@]} -eq 0 ]]; then
      ok=0
      LAST_MESSAGE="resolve_empty:${target}"
      continue
    fi
    RESOLVED_IPS+=("${target_ips[@]}")
    if target_has_ipv6_answer "$target"; then
      add_warning "target ${target} has IPv6 DNS answers; current transparent rules install IPv4 interception only and dual-stack clients may bypass"
    fi
  done

  if ! perform_health_check; then
    ok=0
    if [[ "$LAST_MESSAGE" == "ok" ]]; then
      LAST_MESSAGE="listener_unhealthy"
    fi
  fi

  if [[ -z "$EXCLUDE_UID" ]]; then
    add_warning "transparent rules do not exclude indie upstream dials; prefer governance profiles that route to non-intercepted upstream hosts"
  fi

  LAST_VALID="$ok"
  if [[ "$ok" == "1" ]]; then
    return 0
  fi
  return 1
}

run_plan() {
  local cmd
  for cmd in "${COMMANDS[@]}"; do
    if [[ "$DRY_RUN" == "1" ]]; then
      continue
    fi
    bash -lc "$cmd"
  done
}

emit_json() {
  local ok="$1"
  local message="$2"
  local active="false"
  if rules_active; then
    active="true"
  elif [[ -n "$RULES_ACTIVE_NOTE" ]]; then
    add_warning "$RULES_ACTIVE_NOTE"
  fi
  printf '{'
  printf '"action":%s,' "$(json_escape "$ACTION")"
  printf '"ok":%s,' "$ok"
  printf '"platform":%s,' "$(json_escape "$PLATFORM")"
  printf '"mode":%s,' "$(json_escape "$MODE_RESOLVED")"
  printf '"listener":%s,' "$(json_escape "$LISTENER")"
  printf '"health_url":%s,' "$(json_escape "$HEALTH_URL")"
  printf '"health_result":%s,' "$(json_escape "$LAST_HEALTH_RESULT")"
  printf '"fail_open":%s,' "$(json_escape "$FAIL_OPEN")"
  printf '"rules_active":%s,' "$active"
  printf '"message":%s,' "$(json_escape "$message")"
  printf '"targets":['
  if [[ ${#TARGETS[@]} -gt 0 ]]; then append_json_array "${TARGETS[@]}"; fi
  printf '],'
  printf '"resolved_ips":['
  if [[ ${#RESOLVED_IPS[@]} -gt 0 ]]; then append_json_array "${RESOLVED_IPS[@]}"; fi
  printf '],'
  printf '"warnings":['
  if [[ ${#WARNINGS[@]} -gt 0 ]]; then append_json_array "${WARNINGS[@]}"; fi
  printf '],'
  printf '"commands":['
  if [[ ${#COMMANDS[@]} -gt 0 ]]; then append_json_array "${COMMANDS[@]}"; fi
  printf ']'
  printf '}\n'
}

case "$ACTION" in
  validate|status)
    if validate_common; then
      [[ "$JSON_MODE" == "1" ]] && emit_json true "$LAST_MESSAGE" || echo "$LAST_MESSAGE"
      exit 0
    fi
    [[ "$JSON_MODE" == "1" ]] && emit_json false "$LAST_MESSAGE" || echo "$LAST_MESSAGE" >&2
    exit 1
    ;;
  render)
    if validate_common; then
      build_rule_plan
      [[ "$JSON_MODE" == "1" ]] && emit_json true rendered || printf '%s\n' "${COMMANDS[@]}"
      exit 0
    fi
    [[ "$JSON_MODE" == "1" ]] && emit_json false "$LAST_MESSAGE" || echo "$LAST_MESSAGE" >&2
    exit 1
    ;;
  enable)
    if ! validate_common; then
      if [[ "$FAIL_OPEN" == "remove" ]]; then
        build_disable_plan
        run_plan || true
      fi
      [[ "$JSON_MODE" == "1" ]] && emit_json false "$LAST_MESSAGE" || echo "$LAST_MESSAGE" >&2
      exit 1
    fi
    build_rule_plan
    run_plan
    [[ "$JSON_MODE" == "1" ]] && emit_json true enabled || printf '%s\n' "${COMMANDS[@]}"
    ;;
  disable)
    build_disable_plan
    run_plan
    LAST_HEALTH_RESULT="skipped"
    [[ "$JSON_MODE" == "1" ]] && emit_json true disabled || printf '%s\n' "${COMMANDS[@]}"
    ;;
  *)
    echo "unsupported action: $ACTION" >&2
    exit 1
    ;;
esac

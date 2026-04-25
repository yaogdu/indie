#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SCRIPT="${ROOT_DIR}/scripts/transparent_interception.sh"
TMP_DIR="$(mktemp -d /tmp/indie-transparent-helper-XXXXXX)"
BIN_DIR="${TMP_DIR}/bin"
STATE_DIR="${TMP_DIR}/state"
mkdir -p "${BIN_DIR}" "${STATE_DIR}"
trap 'rm -rf "${TMP_DIR}"' EXIT

assert_contains() {
  local haystack="$1"
  local needle="$2"
  if [[ "${haystack}" != *"${needle}"* ]]; then
    echo "expected output to contain: ${needle}" >&2
    echo "--- output ---" >&2
    printf '%s\n' "${haystack}" >&2
    exit 1
  fi
}

assert_not_contains() {
  local haystack="$1"
  local needle="$2"
  if [[ "${haystack}" == *"${needle}"* ]]; then
    echo "expected output not to contain: ${needle}" >&2
    echo "--- output ---" >&2
    printf '%s\n' "${haystack}" >&2
    exit 1
  fi
}

write_stub() {
  local name="$1"
  local body="$2"
  cat > "${BIN_DIR}/${name}" <<STUB
#!/usr/bin/env bash
set -euo pipefail
${body}
STUB
  chmod +x "${BIN_DIR}/${name}"
}

write_stub "iptables" '
if [[ "${1:-}" == "-t" && "${2:-}" == "nat" && "${3:-}" == "-S" ]]; then
  exit 1
fi
exit 0
'

write_stub "nft" '
if [[ "${1:-}" == "list" && "${2:-}" == "table" ]]; then
  exit 1
fi
exit 0
'

write_stub "pfctl" '
if [[ "${1:-}" == "-a" && "${2:-}" == "com.indie.transparent" && "${3:-}" == "-s" ]]; then
  exit 1
fi
exit 0
'

write_stub "lsof" '
if [[ "${1:-}" == "-nP" ]]; then
  echo "COMMAND PID USER FD TYPE DEVICE SIZE/OFF NODE NAME"
  echo "indie 123 user 60u IPv4 0 0 TCP 127.0.0.1:17781 (LISTEN)"
  exit 0
fi
exit 1
'

export PATH="${BIN_DIR}:${PATH}"
export INDIE_TRANSPARENT_HELPER_DISABLE=1

bash -n "${SCRIPT}"

common_args=(--listener 127.0.0.1:17781 --targets 1.1.1.1,8.8.8.8 --skip-health-check --json --dry-run --state-dir "${STATE_DIR}")

out="$(bash "${SCRIPT}" validate --mode linux_iptables "${common_args[@]}")"
assert_contains "${out}" '"ok":true'
assert_contains "${out}" '"mode":"linux_iptables"'
assert_contains "${out}" '"health_result":"skipped"'
assert_contains "${out}" '"rules_active":false'

out="$(bash "${SCRIPT}" render --mode linux_iptables "${common_args[@]}" --exclude-uid 501)"
assert_contains "${out}" 'INDIE_TRANSPARENT_OUTPUT'
assert_contains "${out}" '--to-ports 17781'
assert_contains "${out}" '"ok":true'

out="$(bash "${SCRIPT}" render --mode linux_nft "${common_args[@]}")"
assert_contains "${out}" '"mode":"linux_nft"'
assert_contains "${out}" 'redirect to :17781'

out="$(bash "${SCRIPT}" render --mode macos_pf "${common_args[@]}")"
assert_contains "${out}" '"mode":"macos_pf"'
assert_contains "${out}" 'pfctl -q -a com.apple/indie.transparent -f'
pf_anchor="$(cat "${STATE_DIR}/transparent_interception.pf.conf")"
assert_contains "${pf_anchor}" 'route-to (lo0 127.0.0.1)'

out="$(bash "${SCRIPT}" status --mode macos_pf --listener 127.0.0.1:17781 --targets 1.1.1.1 --json --dry-run --state-dir "${STATE_DIR}")"
assert_contains "${out}" '"ok":true'
assert_contains "${out}" '"health_result":"listening"'
assert_contains "${out}" 'falling back to local listener check'

set +e
out="$(bash "${SCRIPT}" validate --mode linux_iptables --listener 127.0.0.1 --targets 1.1.1.1 --skip-health-check --json --dry-run --state-dir "${STATE_DIR}" 2>/dev/null)"
status=$?
set -e
if [[ ${status} -eq 0 ]]; then
  echo "expected invalid listener validation to fail" >&2
  exit 1
fi
assert_contains "${out}" '"ok":false'
assert_contains "${out}" '"message":"invalid_listener"'

set +e
out="$(bash "${SCRIPT}" enable --mode linux_iptables --listener 127.0.0.1 --targets 1.1.1.1 --skip-health-check --json --dry-run --state-dir "${STATE_DIR}" --fail-open remove 2>/dev/null)"
status=$?
set -e
if [[ ${status} -eq 0 ]]; then
  echo "expected fail-open remove enable to fail on invalid listener" >&2
  exit 1
fi
assert_contains "${out}" '"ok":false'
assert_contains "${out}" '"message":"invalid_listener"'
assert_contains "${out}" 'iptables -t nat -D OUTPUT -p tcp -j INDIE_TRANSPARENT_OUTPUT'

set +e
out="$(bash "${SCRIPT}" enable --mode linux_iptables --listener 127.0.0.1 --targets 1.1.1.1 --skip-health-check --json --dry-run --state-dir "${STATE_DIR}" --fail-open bypass 2>/dev/null)"
status=$?
set -e
if [[ ${status} -eq 0 ]]; then
  echo "expected fail-open bypass enable to fail on invalid listener" >&2
  exit 1
fi
assert_contains "${out}" '"ok":false'
assert_contains "${out}" '"message":"invalid_listener"'
assert_not_contains "${out}" 'iptables -t nat -D OUTPUT -p tcp -j INDIE_TRANSPARENT_OUTPUT'

echo "PASS: transparent interception helper script scenarios"

#!/usr/bin/env bash
set -euo pipefail

CONFIG_PATH="${CONFIG_PATH:-./indie.yaml}"
DASHBOARD_URL="${DASHBOARD_URL:-http://127.0.0.1:17800}"
LHTTP_URL="${LHTTP_URL:-http://127.0.0.1:17780}"
HOST_GUARD_URL="${HOST_GUARD_URL:-}"
TOKEN="${TOKEN:-}"
TOKEN_FILE="${TOKEN_FILE:-$(dirname "${CONFIG_PATH}")/.indie_dashboard_token}"

usage() {
  cat <<'USAGE'
Usage:
  bash ./scripts/dashboard_seed_data.sh [options]

Options:
  --dashboard <url>    Dashboard base URL (default: http://127.0.0.1:17800)
  --lhttp <url>        L-HTTP base URL (default: http://127.0.0.1:17780)
  --host-guard <url>   Host-guard base URL (optional, e.g. http://127.0.0.1:17782)
  --token <token>      Dashboard access token (optional; auto-read from token file)
  --token-file <path>  Dashboard token file path
  --config <path>      Config path (used only to infer default token file)
  -h, --help           Show help

Examples:
  bash ./scripts/dashboard_seed_data.sh
  bash ./scripts/dashboard_seed_data.sh --token "$(cat ./.indie_dashboard_token)"
  bash ./scripts/dashboard_seed_data.sh --host-guard http://127.0.0.1:17782
USAGE
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --dashboard)
      DASHBOARD_URL="$2"
      shift 2
      ;;
    --lhttp)
      LHTTP_URL="$2"
      shift 2
      ;;
    --host-guard)
      HOST_GUARD_URL="$2"
      shift 2
      ;;
    --token)
      TOKEN="$2"
      shift 2
      ;;
    --token-file)
      TOKEN_FILE="$2"
      shift 2
      ;;
    --config)
      CONFIG_PATH="$2"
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

if [[ -z "${TOKEN}" && -f "${TOKEN_FILE}" ]]; then
  TOKEN="$(tr -d '\r\n' < "${TOKEN_FILE}")"
fi
if [[ -z "${TOKEN}" ]]; then
  echo "ERROR: token is required. Provide --token or ensure token file exists: ${TOKEN_FILE}" >&2
  exit 1
fi

AUTH_HEADER="Authorization: Bearer ${TOKEN}"
TS="$(date +%s)"

RID_ALLOW="seed-allow-${TS}"
RID_DENY="seed-deny-${TS}"
RID_APPROVE="seed-approve-${TS}"
RID_HG_ALLOW="seed-hg-allow-${TS}"
RID_HG_DENY="seed-hg-deny-${TS}"

SID_COST="seed-cost-s1"
SID_DENY="seed-deny-s1"
SID_APPROVE="seed-approve-s1"
SID_HG="seed-hg-s1"

TMP_DIR="$(mktemp -d /tmp/indie-seed-XXXXXX)"
trap 'rm -rf "${TMP_DIR}"' EXIT

echo "[1/7] Checking dashboard/l-http readiness..."
curl -fsS -H "${AUTH_HEADER}" "${DASHBOARD_URL}/readyz" >/dev/null
curl -fsS "${LHTTP_URL}/healthz" >/dev/null

echo "[2/7] Sending L-HTTP ALLOW sample..."
ALLOW_PAYLOAD="$(cat <<JSON
{"request_id":"${RID_ALLOW}","session_id":"${SID_COST}","tool_name":"read_file","method":"tools/call","model":"gpt-5.3-codex","usage":{"input_tokens":120,"output_tokens":80},"arguments":{"path":"./README.md"}}
JSON
)"
ALLOW_STATUS="$(
  curl -sS -o "${TMP_DIR}/allow.body" -w "%{http_code}" \
    -X POST "${LHTTP_URL}/v1/tools/call" \
    -H "Content-Type: application/json" \
    -H "X-LLM-Provider: openai" \
    -H "Authorization: Bearer sk-openai-seed-visible-data" \
    --data "${ALLOW_PAYLOAD}"
)"
if [[ "${ALLOW_STATUS}" != "200" ]]; then
  echo "ERROR: allow sample failed (status=${ALLOW_STATUS})" >&2
  cat "${TMP_DIR}/allow.body" >&2 || true
  exit 1
fi

echo "[3/7] Sending L-HTTP DENY sample..."
DENY_PAYLOAD="$(cat <<JSON
{"request_id":"${RID_DENY}","session_id":"${SID_DENY}","tool_name":"shell_exec","method":"tools/call","model":"gpt-5.3-codex","usage":{"input_tokens":90,"output_tokens":10},"arguments":{"cmd":"rm -rf /tmp/indie-seed-danger"}}
JSON
)"
DENY_STATUS="$(
  curl -sS -o "${TMP_DIR}/deny.body" -w "%{http_code}" \
    -X POST "${LHTTP_URL}/v1/tools/call" \
    -H "Content-Type: application/json" \
    -H "X-LLM-Provider: openai" \
    -H "Authorization: Bearer sk-openai-seed-visible-data" \
    --data "${DENY_PAYLOAD}"
)"
if [[ "${DENY_STATUS}" != "403" ]]; then
  echo "ERROR: deny sample failed (status=${DENY_STATUS})" >&2
  cat "${TMP_DIR}/deny.body" >&2 || true
  exit 1
fi

echo "[4/7] Creating one APPROVE sample and auto-resolving..."
APPROVE_PAYLOAD="$(cat <<JSON
{"request_id":"${RID_APPROVE}","session_id":"${SID_APPROVE}","tool_name":"shell_exec","method":"tools/call","model":"gpt-5.3-codex","usage":{"input_tokens":60,"output_tokens":20},"arguments":{"cmd":"echo seed-approval"}}
JSON
)"
curl -sS -o "${TMP_DIR}/approve.body" -w "%{http_code}" \
  -X POST "${LHTTP_URL}/v1/tools/call" \
  -H "Content-Type: application/json" \
  -H "X-LLM-Provider: openai" \
  -H "Authorization: Bearer sk-openai-seed-visible-data" \
  --data "${APPROVE_PAYLOAD}" > "${TMP_DIR}/approve.status" &
APPROVE_PID=$!

APPROVE_NONCE=""
for _ in $(seq 1 40); do
  curl -fsS -H "${AUTH_HEADER}" "${DASHBOARD_URL}/api/approvals?limit=200" > "${TMP_DIR}/approvals.json"
  APPROVE_NONCE="$(
    python - "${TMP_DIR}/approvals.json" "${RID_APPROVE}" <<'PY'
import json, sys
data = json.load(open(sys.argv[1], "r", encoding="utf-8"))
rid = sys.argv[2]
for item in data.get("items", []):
    if str(item.get("request_id", "")) == rid:
        print(str(item.get("nonce", "")).strip())
        break
PY
  )"
  if [[ -n "${APPROVE_NONCE}" ]]; then
    break
  fi
  sleep 0.2
done

if [[ -z "${APPROVE_NONCE}" ]]; then
  echo "ERROR: pending approval not found for ${RID_APPROVE}" >&2
  cat "${TMP_DIR}/approvals.json" >&2 || true
  kill "${APPROVE_PID}" >/dev/null 2>&1 || true
  exit 1
fi

RESOLVE_STATUS="$(
  curl -sS -o "${TMP_DIR}/resolve.body" -w "%{http_code}" \
    -X POST "${DASHBOARD_URL}/api/approvals/resolve" \
    -H "Content-Type: application/json" \
    -H "${AUTH_HEADER}" \
    --data "{\"request_id\":\"${RID_APPROVE}\",\"nonce\":\"${APPROVE_NONCE}\",\"decision\":\"ALLOW\"}"
)"
if [[ "${RESOLVE_STATUS}" != "200" ]]; then
  echo "ERROR: approval resolve failed (status=${RESOLVE_STATUS})" >&2
  cat "${TMP_DIR}/resolve.body" >&2 || true
  kill "${APPROVE_PID}" >/dev/null 2>&1 || true
  exit 1
fi
wait "${APPROVE_PID}"

echo "[5/7] Optional host-guard samples..."
if [[ -n "${HOST_GUARD_URL}" ]]; then
  HG_ALLOW_PAYLOAD="$(cat <<JSON
{"request_id":"${RID_HG_ALLOW}","session_id":"${SID_HG}","tool_name":"read_file","action":"READ","arguments":{"path":"./README.md"}}
JSON
)"
  HG_DENY_PAYLOAD="$(cat <<JSON
{"request_id":"${RID_HG_DENY}","session_id":"${SID_HG}","tool_name":"shell_exec","action":"EXEC","arguments":{"cmd":"rm -rf /tmp/indie-seed-hg"}}
JSON
)"
  HG_ALLOW_STATUS="$(
    curl -sS -o "${TMP_DIR}/hg.allow.body" -w "%{http_code}" \
      -X POST "${HOST_GUARD_URL}/v1/host-guard/event" \
      -H "Content-Type: application/json" \
      --data "${HG_ALLOW_PAYLOAD}"
  )"
  HG_DENY_STATUS="$(
    curl -sS -o "${TMP_DIR}/hg.deny.body" -w "%{http_code}" \
      -X POST "${HOST_GUARD_URL}/v1/host-guard/event" \
      -H "Content-Type: application/json" \
      --data "${HG_DENY_PAYLOAD}"
  )"
  echo "  host-guard allow status=${HG_ALLOW_STATUS}, deny status=${HG_DENY_STATUS}"
else
  echo "  skipped (HOST_GUARD_URL not set)"
fi

echo "[6/7] Pulling latest dashboard data..."
curl -fsS -H "${AUTH_HEADER}" "${DASHBOARD_URL}/api/traffic?mode=traffic&page=1&page_size=50" > "${TMP_DIR}/traffic.json"
curl -fsS -H "${AUTH_HEADER}" "${DASHBOARD_URL}/api/audits?mode=timeline&page=1&page_size=50" > "${TMP_DIR}/audits.json"
curl -fsS -H "${AUTH_HEADER}" "${DASHBOARD_URL}/api/cost" > "${TMP_DIR}/cost.json"
curl -fsS -H "${AUTH_HEADER}" "${DASHBOARD_URL}/api/approvals/history?status=APPROVED&limit=50" > "${TMP_DIR}/approval_history.json"

echo "[7/7] Done. Seeded request IDs:"
echo "  ${RID_ALLOW}"
echo "  ${RID_DENY}"
echo "  ${RID_APPROVE}"
if [[ -n "${HOST_GUARD_URL}" ]]; then
  echo "  ${RID_HG_ALLOW}"
  echo "  ${RID_HG_DENY}"
fi
echo
echo "Open Dashboard and filter by request_id contains: seed-"
echo "Traffic: ${DASHBOARD_URL}/api/traffic?mode=traffic&request_id=seed-"
echo "Audits:  ${DASHBOARD_URL}/api/audits?mode=timeline&request_id=seed-"

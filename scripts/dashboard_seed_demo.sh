#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
CONFIG_PATH="${CONFIG_PATH:-./indie.yaml}"
DASHBOARD_URL="${DASHBOARD_URL:-http://127.0.0.1:17800}"
LHTTP_URL="${LHTTP_URL:-http://127.0.0.1:17780}"
HOST_GUARD_URL="${HOST_GUARD_URL:-}"
TOKEN="${TOKEN:-}"
TOKEN_FILE="${TOKEN_FILE:-$(dirname "${CONFIG_PATH}")/.indie_dashboard_token}"
COUNT="${COUNT:-6}"
PREFIX="${PREFIX:-demo-$(date +%s)}"
SKIP_CLASSIC=0
SKIP_MIXED=0

usage() {
  cat <<'USAGE'
Usage:
  bash ./scripts/dashboard_seed_demo.sh [options]

Options:
  --dashboard <url>    Dashboard base URL (default: http://127.0.0.1:17800)
  --lhttp <url>        L-HTTP base URL (default: http://127.0.0.1:17780)
  --host-guard <url>   Host-guard base URL (optional)
  --token <token>      Dashboard access token
  --token-file <path>  Dashboard token file path
  --config <path>      Config path (used only to infer default token file)
  --count <n>          Mixed OpenAI/Claude request pairs to send (default: 6)
  --prefix <text>      Request/repo prefix (default: demo-<ts>)
  --skip-classic       Skip the baseline allow/deny/approve seed
  --skip-mixed         Skip the mixed single-entry seed
  -h, --help           Show help

Examples:
  bash ./scripts/dashboard_seed_demo.sh
  bash ./scripts/dashboard_seed_demo.sh --dashboard http://127.0.0.1:27801 --lhttp http://127.0.0.1:27780 --token <compat-access-token>
  bash ./scripts/dashboard_seed_demo.sh --count 10 --prefix sales-demo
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
    --count)
      COUNT="$2"
      shift 2
      ;;
    --prefix)
      PREFIX="$2"
      shift 2
      ;;
    --skip-classic)
      SKIP_CLASSIC=1
      shift
      ;;
    --skip-mixed)
      SKIP_MIXED=1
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

if [[ -z "${TOKEN}" && -f "${TOKEN_FILE}" ]]; then
  TOKEN="$(tr -d '\r\n' < "${TOKEN_FILE}")"
fi
if [[ -z "${TOKEN}" ]]; then
  echo "ERROR: token is required. Provide --token or ensure token file exists: ${TOKEN_FILE}" >&2
  exit 1
fi
if ! [[ "${COUNT}" =~ ^[0-9]+$ ]] || [[ "${COUNT}" -le 0 ]]; then
  echo "ERROR: --count must be a positive integer" >&2
  exit 1
fi

AUTH_HEADER="Authorization: Bearer ${TOKEN}"
TMP_DIR="$(mktemp -d /tmp/indie-seed-demo-XXXXXX)"
trap 'rm -rf "${TMP_DIR}"' EXIT

echo "[1/5] Checking dashboard/l-http readiness..."
curl -fsS -H "${AUTH_HEADER}" "${DASHBOARD_URL}/readyz" >/dev/null
curl -fsS "${LHTTP_URL}/healthz" >/dev/null

if [[ "${SKIP_CLASSIC}" != "1" ]]; then
  echo "[2/5] Seeding baseline allow/deny/approve samples..."
  CLASSIC_ARGS=(--dashboard "${DASHBOARD_URL}" --lhttp "${LHTTP_URL}" --token "${TOKEN}")
  if [[ -n "${HOST_GUARD_URL}" ]]; then
    CLASSIC_ARGS+=(--host-guard "${HOST_GUARD_URL}")
  fi
  bash "${ROOT_DIR}/scripts/dashboard_seed_data.sh" "${CLASSIC_ARGS[@]}"
else
  echo "[2/5] Skipped baseline seed (--skip-classic)."
fi

if [[ "${SKIP_MIXED}" != "1" ]]; then
  echo "[3/5] Seeding mixed single-entry traffic (${COUNT} OpenAI + ${COUNT} Claude)..."
  for i in $(seq 1 "${COUNT}"); do
    openai_model="o4-mini"
    claude_model="claude-3-5-haiku-20241022"
    if (( i % 2 == 0 )); then
      openai_model="gpt-5.3-codex"
      claude_model="claude-3-7-sonnet-20250219"
    fi

    OPENAI_STATUS="$(
      curl -sS -o "${TMP_DIR}/openai-${i}.body" -w "%{http_code}" \
        -X POST "${LHTTP_URL}/responses" \
        -H "Connection: close" \
        -H "Content-Type: application/json" \
        -H "X-Provider: openai" \
        -H "X-Session-ID: ${PREFIX}-openai-s$(( (i % 3) + 1 ))" \
        -H "X-Request-ID: ${PREFIX}-openai-r${i}" \
        -H "Authorization: Bearer sk-openai-demo-seed-$(( (i % 2) + 1 ))" \
        --data "{\"model\":\"${openai_model}\",\"input\":\"OpenAI demo request ${i}: summarize repo status and list two safe next steps.\",\"metadata\":{\"repo_path\":\"/workspace/${PREFIX}-repo-openai-${i}\"}}"
    )"
    if [[ "${OPENAI_STATUS}" != "200" ]]; then
      echo "ERROR: OpenAI mixed seed failed at item ${i} (status=${OPENAI_STATUS})" >&2
      cat "${TMP_DIR}/openai-${i}.body" >&2 || true
      exit 1
    fi

    CLAUDE_STATUS="$(
      curl -sS -o "${TMP_DIR}/claude-${i}.body" -w "%{http_code}" \
        -X POST "${LHTTP_URL}/v1/messages" \
        -H "Connection: close" \
        -H "Content-Type: application/json" \
        -H "Anthropic-Version: 2023-06-01" \
        -H "X-Provider: claude" \
        -H "X-Session-ID: ${PREFIX}-claude-s$(( (i % 3) + 1 ))" \
        -H "X-Request-ID: ${PREFIX}-claude-r${i}" \
        -H "x-api-key: sk-ant-demo-seed-$(( (i % 2) + 1 ))" \
        --data "{\"model\":\"${claude_model}\",\"max_tokens\":128,\"messages\":[{\"role\":\"user\",\"content\":\"Claude demo request ${i}: explain why dry-run checks matter.\"}],\"metadata\":{\"repo_path\":\"/workspace/${PREFIX}-repo-claude-${i}\"}}"
    )"
    if [[ "${CLAUDE_STATUS}" != "200" ]]; then
      echo "ERROR: Claude mixed seed failed at item ${i} (status=${CLAUDE_STATUS})" >&2
      cat "${TMP_DIR}/claude-${i}.body" >&2 || true
      exit 1
    fi
  done
else
  echo "[3/5] Skipped mixed seed (--skip-mixed)."
fi

echo "[4/5] Pulling dashboard summaries..."
curl -fsS -H "${AUTH_HEADER}" "${DASHBOARD_URL}/api/traffic?mode=traffic&page=1&page_size=100&request_id=${PREFIX}-" > "${TMP_DIR}/traffic.json"
curl -fsS -H "${AUTH_HEADER}" "${DASHBOARD_URL}/api/audits?mode=timeline&page=1&page_size=100&request_id=${PREFIX}-" > "${TMP_DIR}/audits.json"
curl -fsS -H "${AUTH_HEADER}" "${DASHBOARD_URL}/api/cost" > "${TMP_DIR}/cost.json"

python3 - <<'PY' "${TMP_DIR}/traffic.json" "${TMP_DIR}/audits.json" "${TMP_DIR}/cost.json"
import json, sys
traffic = json.load(open(sys.argv[1], 'r', encoding='utf-8'))
audits = json.load(open(sys.argv[2], 'r', encoding='utf-8'))
cost = json.load(open(sys.argv[3], 'r', encoding='utf-8'))
summary = {
    'traffic_total': traffic.get('total', 0),
    'audit_total': audits.get('total', 0),
    'active_sessions': cost.get('active_sessions', 0),
    'active_repos': cost.get('active_repos', 0),
    'active_api_keys': cost.get('active_api_keys', 0),
    'models': [m.get('model') for m in (cost.get('models') or [])[:6]],
}
print(json.dumps(summary, ensure_ascii=False))
PY

echo "[5/5] Done."
echo ""
echo "Filter tips:"
echo "  request_id contains: ${PREFIX}-"
echo "  repo prefix: /workspace/${PREFIX}-repo-*"
echo "  dashboard: ${DASHBOARD_URL}"
echo "  traffic API: ${DASHBOARD_URL}/api/traffic?mode=traffic&request_id=${PREFIX}-"
echo "  audits API:  ${DASHBOARD_URL}/api/audits?mode=timeline&request_id=${PREFIX}-"

#!/usr/bin/env bash
set -euo pipefail

URL="http://127.0.0.1:17800"
TOKEN=""
TOKEN_FILE=""
INPUT_FILE=""
SCOPE="control-plane"
CLUSTER_ID=""
EXPECT_SUPPORTED=""
REQUIRE_NODE_COUNT=""
REQUIRE_CONFIG_CONVERGED=""
REQUIRE_POLICY_CONVERGED=""
MAX_STALE_NODES=""

usage() {
  cat <<USAGE
Usage:
  bash ./scripts/check_cluster_support.sh [options]

Options:
  --url <url>                    Dashboard or control-plane base URL (default: http://127.0.0.1:17800)
  --token <token>                Access token
  --token-file <path>            Read access token from file
  --input-file <path>            Read JSON payload from file instead of calling curl
  --scope <scope>                validation scope: control-plane (default) or node-local
  --cluster-id <id>              Optional cluster id query parameter
  --expect-supported <bool>      Expect contract.supported or cluster_support.supported_topology to be true/false
  --require-node-count <n>       Fail if active/observed node count is lower than n
  --require-config-converged <bool>
                                 Fail if config rollout convergence does not match the expected boolean
  --require-policy-converged <bool>
                                 Fail if policy rollout convergence does not match the expected boolean
  --max-stale-nodes <n>          Fail if stale node count exceeds n
  -h, --help                     Show this help
USAGE
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --url)
      URL="$2"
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
    --input-file)
      INPUT_FILE="$2"
      shift 2
      ;;
    --scope)
      SCOPE="$2"
      shift 2
      ;;
    --cluster-id)
      CLUSTER_ID="$2"
      shift 2
      ;;
    --expect-supported)
      EXPECT_SUPPORTED="$2"
      shift 2
      ;;
    --require-node-count)
      REQUIRE_NODE_COUNT="$2"
      shift 2
      ;;
    --require-config-converged)
      REQUIRE_CONFIG_CONVERGED="$2"
      shift 2
      ;;
    --require-policy-converged)
      REQUIRE_POLICY_CONVERGED="$2"
      shift 2
      ;;
    --max-stale-nodes)
      MAX_STALE_NODES="$2"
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

if [[ -z "$TOKEN" && -n "$TOKEN_FILE" ]]; then
  TOKEN="$(tr -d '[:space:]' < "$TOKEN_FILE")"
fi

SCOPE="$(printf '%s' "$SCOPE" | tr '[:upper:]' '[:lower:]')"
case "$SCOPE" in
  control-plane)
    ENDPOINT="${URL%/}/api/v1/cluster/contract"
    ;;
  node-local)
    ENDPOINT="${URL%/}/api/system"
    ;;
  *)
    echo "ERROR: unsupported scope '$SCOPE' (expected control-plane or node-local)" >&2
    exit 1
    ;;
esac

if [[ -n "$CLUSTER_ID" ]]; then
  if [[ "$ENDPOINT" == *\?* ]]; then
    ENDPOINT="${ENDPOINT}&cluster_id=${CLUSTER_ID}"
  else
    ENDPOINT="${ENDPOINT}?cluster_id=${CLUSTER_ID}"
  fi
fi

if [[ -n "$INPUT_FILE" ]]; then
  payload="$(cat "$INPUT_FILE")"
else
  CURL_ARGS=("-fsS")
  if [[ -n "$TOKEN" ]]; then
    CURL_ARGS+=("-H" "Authorization: Bearer ${TOKEN}")
  fi
  payload="$(curl "${CURL_ARGS[@]}" "$ENDPOINT")"
fi

PAYLOAD="$payload" python3 - "$SCOPE" "$EXPECT_SUPPORTED" "$REQUIRE_NODE_COUNT" "$REQUIRE_CONFIG_CONVERGED" "$REQUIRE_POLICY_CONVERGED" "$MAX_STALE_NODES" <<'PY'
import json
import os
import sys

scope = sys.argv[1].strip().lower()
expect_supported = sys.argv[2].strip().lower()
require_node_count = sys.argv[3].strip()
require_config_converged = sys.argv[4].strip().lower()
require_policy_converged = sys.argv[5].strip().lower()
max_stale_nodes = sys.argv[6].strip()
payload = json.loads(os.environ["PAYLOAD"])


def parse_expected_bool(raw):
    raw = (raw or "").strip().lower()
    if raw in {"true", "false"}:
        return raw == "true", True
    return False, False


def fail(message):
    print(f"ERROR: {message}", file=sys.stderr)
    sys.exit(1)

if scope == "node-local":
    cluster_support = payload.get("cluster_support") or {}
    cluster_operations = payload.get("cluster_operations") or {}
    warnings = cluster_support.get("warnings") or []
    node_count = int(cluster_operations.get("node_count") or 0)
    stale_nodes = int(cluster_operations.get("stale_nodes") or 0)
    pending = int(cluster_operations.get("pending_approval_count") or 0)

    print("Cluster support")
    print(f"  enabled: {bool(cluster_support.get('enabled'))}")
    print(f"  supported_topology: {bool(cluster_support.get('supported_topology'))}")
    print(f"  shared_state_driver: {cluster_support.get('shared_state_driver', '-')}")
    print(f"  coordination_driver: {cluster_support.get('coordination_driver', '-')}")
    if warnings:
        print("  warnings:")
        for item in warnings:
            print(f"    - {item}")
    else:
        print("  warnings: -")

    print("Cluster operations")
    print(f"  node_count: {node_count}")
    print(f"  stale_nodes: {stale_nodes}")
    print(f"  pending_approval_count: {pending}")

    expected_supported, ok = parse_expected_bool(expect_supported)
    if ok:
        actual = bool(cluster_support.get("supported_topology"))
        if actual != expected_supported:
            fail(f"expected supported_topology={expected_supported}, got {actual}")
    if require_node_count and node_count < int(require_node_count):
        fail(f"expected node_count >= {require_node_count}, got {node_count}")
    if max_stale_nodes and stale_nodes > int(max_stale_nodes):
        fail(f"expected stale_nodes <= {max_stale_nodes}, got {stale_nodes}")
    sys.exit(0)

warnings = payload.get("warnings") or []
status = payload.get("status") or "unknown"
supported = bool(payload.get("supported"))
node_count = int(payload.get("node_count") or 0)
active_nodes = int(payload.get("active_nodes") or 0)
stale_nodes = int(payload.get("stale_nodes") or 0)
unsupported_nodes = int(payload.get("unsupported_nodes") or 0)
pending = int(payload.get("pending_approvals") or 0)
config_converged = bool(payload.get("config_converged"))
policy_managed = bool(payload.get("policy_managed"))
policy_converged = bool(payload.get("policy_converged"))
config_target = payload.get("config_target_hash") or payload.get("config_target_version") or "-"
policy_target = payload.get("policy_target_version") or ("not-managed" if not policy_managed else "-")

print("Cluster contract")
print(f"  status: {status}")
print(f"  supported: {supported}")
print(f"  node_count: {node_count}")
print(f"  active_nodes: {active_nodes}")
print(f"  stale_nodes: {stale_nodes}")
print(f"  unsupported_nodes: {unsupported_nodes}")
print(f"  pending_approvals: {pending}")
print(f"  config_target: {config_target}")
print(f"  config_converged: {config_converged}")
print(f"  policy_target: {policy_target}")
print(f"  policy_managed: {policy_managed}")
print(f"  policy_converged: {policy_converged}")
if warnings:
    print("  warnings:")
    for item in warnings:
        print(f"    - {item}")
else:
    print("  warnings: -")

expected_supported, ok = parse_expected_bool(expect_supported)
if ok and supported != expected_supported:
    fail(f"expected supported={expected_supported}, got {supported}")
if require_node_count and active_nodes < int(require_node_count):
    fail(f"expected active_nodes >= {require_node_count}, got {active_nodes}")
expected_config, ok = parse_expected_bool(require_config_converged)
if ok and config_converged != expected_config:
    fail(f"expected config_converged={expected_config}, got {config_converged}")
expected_policy, ok = parse_expected_bool(require_policy_converged)
if ok:
    if not policy_managed and expected_policy:
        fail("expected managed policy rollout, but contract reports policy_managed=false")
    if policy_converged != expected_policy:
        fail(f"expected policy_converged={expected_policy}, got {policy_converged}")
if max_stale_nodes and stale_nodes > int(max_stale_nodes):
    fail(f"expected stale_nodes <= {max_stale_nodes}, got {stale_nodes}")
PY

#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

echo "Restarting indie..."
bash "${ROOT_DIR}/scripts/indie_stop.sh" --all || true
bash "${ROOT_DIR}/scripts/indie_start.sh" "$@"

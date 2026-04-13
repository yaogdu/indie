#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT_DIR"

GOCACHE="${GOCACHE:-/tmp/go-build-cache}"
GOPROXY="${GOPROXY:-off}"
GOFLAGS="${GOFLAGS:--mod=readonly}"

GOCACHE="$GOCACHE" GOPROXY="$GOPROXY" GOFLAGS="$GOFLAGS" \
  go test ./internal/enterprise -run TestOutboxQuotaRiskAwareEviction -count=1

echo "PASS: outbox overflow eviction path verified"

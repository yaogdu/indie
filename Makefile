.PHONY: build test integration-test smoke-m2 smoke-m3 smoke-claude smoke-slm smoke-all fault-inject load-baseline check check-full

build:
	go build ./...

test:
	go test ./...

integration-test:
	go test ./internal/integration -count=1

smoke-m2:
	bash ./scripts/smoke_m2.sh

smoke-m3:
	bash ./scripts/smoke_m3.sh

smoke-claude:
	bash ./scripts/smoke_claude.sh

smoke-slm:
	bash ./scripts/smoke_slm.sh

smoke-all: smoke-m2 smoke-m3 smoke-claude

fault-inject:
	bash ./scripts/fault_missing_policy.sh
	bash ./scripts/fault_malformed_pricing.sh

load-baseline:
	bash ./scripts/load_baseline.sh

check: test smoke-all

check-full: test integration-test fault-inject smoke-all

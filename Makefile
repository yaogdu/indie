.PHONY: build test integration-test smoke-m2 smoke-m3 smoke-claude smoke-slm smoke-all fault-inject load-baseline check check-full check-scenarios check-scenarios-quick docker-build docker-up docker-down walkthrough-p0 walkthrough-host-guard walkthrough-dashboard-full seed-dashboard-data start stop restart status logs codex-via-indie macos-proxy-on macos-proxy-off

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

check-scenarios:
	bash ./scripts/check_all_scenarios.sh

check-scenarios-quick:
	bash ./scripts/check_all_scenarios.sh --quick

docker-build:
	docker compose build

docker-up:
	docker compose up -d

docker-down:
	docker compose down

walkthrough-p0:
	bash ./scripts/walkthrough_p0.sh

walkthrough-host-guard:
	bash ./scripts/walkthrough_host_guard.sh

walkthrough-dashboard-full:
	bash ./scripts/walkthrough_dashboard_full.sh

seed-dashboard-data:
	bash ./scripts/dashboard_seed_data.sh

start:
	bash ./scripts/indie_start.sh

stop:
	bash ./scripts/indie_stop.sh --all

restart:
	bash ./scripts/indie_restart.sh

status:
	bash ./scripts/indie_status.sh

logs:
	bash ./scripts/indie_logs.sh

codex-via-indie:
	bash ./scripts/codex_via_indie.sh

macos-proxy-on:
	bash ./scripts/macos_proxy_on.sh

macos-proxy-off:
	bash ./scripts/macos_proxy_off.sh

.PHONY: build test integration-test smoke-m2 smoke-m3 smoke-claude smoke-slm smoke-all fault-inject load-baseline perf-baseline perf-baseline-test transparent-helper-test check-docs check check-full check-scenarios check-scenarios-quick check-release docker-build docker-up docker-down walkthrough-p0 walkthrough-host-guard walkthrough-dashboard-full walkthrough-access-control walkthrough-control-plane-ha walkthrough-cluster-compose walkthrough-cluster-local cluster-docker-up cluster-docker-deps-up cluster-docker-stop cluster-docker-deps-stop cluster-docker-down cluster-docker-status cluster-docker-logs cluster-local-up cluster-local-ready cluster-local-stop cluster-local-ready-stop cluster-local-status cluster-local-logs seed-dashboard-data seed-dashboard-demo start stop restart status logs codex-via-indie macos-proxy-on macos-proxy-off postgres-bootstrap-runtime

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

perf-baseline:
	bash ./scripts/perf_baseline.sh

perf-baseline-test:
	bash ./scripts/test_perf_baseline_report.sh

transparent-helper-test:
	bash ./scripts/test_transparent_interception_helper.sh

check-docs:
	bash ./scripts/check_markdown_links.sh

load-baseline:
	bash ./scripts/load_baseline.sh

check: test smoke-all

check-full: test integration-test fault-inject smoke-all perf-baseline-test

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

walkthrough-access-control:
	bash ./scripts/walkthrough_access_control.sh

walkthrough-control-plane-ha:
	bash ./scripts/walkthrough_control_plane_ha.sh

walkthrough-cluster-compose:
	bash ./scripts/walkthrough_cluster_compose.sh

walkthrough-cluster-local:
	bash ./scripts/walkthrough_cluster_local.sh

cluster-docker-up:
	bash ./scripts/cluster_docker.sh up

cluster-docker-deps-up:
	bash ./scripts/cluster_docker.sh up --deps-only

cluster-docker-stop:
	bash ./scripts/cluster_docker.sh stop

cluster-docker-deps-stop:
	bash ./scripts/cluster_docker.sh stop --deps-only

cluster-docker-down:
	bash ./scripts/cluster_docker.sh down

cluster-docker-status:
	bash ./scripts/cluster_docker.sh status

cluster-docker-logs:
	bash ./scripts/cluster_docker.sh logs

cluster-local-up:
	bash ./scripts/cluster_local.sh up

cluster-local-ready:
	bash ./scripts/cluster_docker.sh up --deps-only
	bash ./scripts/cluster_local.sh up

cluster-local-stop:
	bash ./scripts/cluster_local.sh stop

cluster-local-ready-stop:
	bash ./scripts/cluster_local.sh stop
	bash ./scripts/cluster_docker.sh stop --deps-only

cluster-local-status:
	bash ./scripts/cluster_local.sh status

cluster-local-logs:
	bash ./scripts/cluster_local.sh logs

check-release:
	bash ./scripts/check_release.sh

postgres-bootstrap-runtime:
	bash ./scripts/bootstrap_runtime_postgres.sh

seed-dashboard-data:
	bash ./scripts/dashboard_seed_data.sh

seed-dashboard-demo:
	bash ./scripts/dashboard_seed_demo.sh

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

cluster-docker-up-real:
	CLUSTER_UPSTREAM_MODE=real bash ./scripts/cluster_docker.sh up

cluster-docker-up-mock:
	CLUSTER_UPSTREAM_MODE=mock bash ./scripts/cluster_docker.sh up

package runner

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"indie/internal/clusterstate"
	"indie/internal/config"
)

func TestClusterNodeRuntimeLifecycle(t *testing.T) {
	cfg := config.Default()
	cfg.Deployment.Mode = config.DeploymentModeClusteredActiveNode
	cfg.Deployment.NodeID = "worker-a"
	cfg.Deployment.ClusterID = "cluster-prod"
	cfg.Channels.LHTTP.Enabled = true
	cfg.Channels.LHTTP.Listen = "127.0.0.1:17780"
	cfg.Channels.CHTTPS.Enabled = true
	cfg.Channels.CHTTPS.Listen = "127.0.0.1:17781"
	cfg.Channels.SingleEntry.Enabled = true
	cfg.Console.Listen = "127.0.0.1:17800"

	nodes := clusterstate.NewMemoryNodeRegistry()
	runtime := newClusterNodeRuntime(cfg, nodes, clusterstate.Profile{}, clusterstate.CoordinationProfile{})
	if runtime == nil {
		t.Fatal("expected cluster runtime in clustered mode")
	}
	runtime.heartbeatInterval = 10 * time.Millisecond

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := runtime.start(ctx); err != nil {
		t.Fatalf("start cluster runtime: %v", err)
	}

	registered, ok, err := nodes.Get("worker-a")
	if err != nil || !ok {
		t.Fatalf("expected registered node, ok=%v err=%v", ok, err)
	}
	if registered.State != clusterstate.NodeStateStarting || registered.Ready {
		t.Fatalf("unexpected starting registration: %#v", registered)
	}
	if registered.Metadata["single_entry_enabled"] != "true" {
		t.Fatalf("expected single_entry_enabled metadata, got %#v", registered.Metadata)
	}
	initialHeartbeat := registered.LastHeartbeat

	time.Sleep(30 * time.Millisecond)
	updated, ok, err := nodes.Get("worker-a")
	if err != nil || !ok {
		t.Fatalf("expected heartbeat node, ok=%v err=%v", ok, err)
	}
	if !updated.LastHeartbeat.After(initialHeartbeat) {
		t.Fatalf("expected heartbeat advance: before=%s after=%s", initialHeartbeat, updated.LastHeartbeat)
	}

	if err := runtime.MarkReady(); err != nil {
		t.Fatalf("mark ready: %v", err)
	}
	updated, _, _ = nodes.Get("worker-a")
	if updated.State != clusterstate.NodeStateReady || !updated.Ready {
		t.Fatalf("expected ready registration, got %#v", updated)
	}

	if err := runtime.MarkDraining(); err != nil {
		t.Fatalf("mark draining: %v", err)
	}
	updated, _, _ = nodes.Get("worker-a")
	if updated.State != clusterstate.NodeStateDraining || updated.Ready {
		t.Fatalf("expected draining registration, got %#v", updated)
	}

	if err := runtime.Shutdown(); err != nil {
		t.Fatalf("shutdown runtime: %v", err)
	}
	updated, _, _ = nodes.Get("worker-a")
	if updated.State != clusterstate.NodeStateExited || updated.Ready {
		t.Fatalf("expected exited registration, got %#v", updated)
	}
}

func TestLHTTPHealthAndTrafficRespectClusterReadiness(t *testing.T) {
	cfg := config.Default()
	cfg.Channels.LHTTP.Enabled = true
	cfg.Channels.LHTTP.Listen = "127.0.0.1:17780"
	state := newRuntimeState(cfg, nil)
	channelStatus := newChannelStatusTracker(cfg, true)
	server, err := newLHTTPServer(
		cfg.Channels.LHTTP.Listen,
		state,
		nil,
		nil,
		nil,
		nil,
		nil,
		nil,
		nil,
		nil,
		"",
		func() {},
		func() (bool, string) { return false, string(clusterstate.NodeStateDraining) },
		channelStatus,
	)
	if err != nil {
		t.Fatalf("new lhttp server: %v", err)
	}

	healthReq := httptest.NewRequest(http.MethodGet, "http://indie.test/healthz", nil)
	healthRes := httptest.NewRecorder()
	server.Handler.ServeHTTP(healthRes, healthReq)
	if healthRes.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected healthz 503 while draining, got %d", healthRes.Code)
	}
	var healthBody map[string]any
	if err := json.Unmarshal(healthRes.Body.Bytes(), &healthBody); err != nil {
		t.Fatalf("decode healthz body: %v", err)
	}
	if healthBody["state"] != string(clusterstate.NodeStateDraining) {
		t.Fatalf("unexpected healthz body: %#v", healthBody)
	}

	trafficReq := httptest.NewRequest(http.MethodPost, "http://indie.test/rpc", strings.NewReader(`{"jsonrpc":"2.0"}`))
	trafficRes := httptest.NewRecorder()
	server.Handler.ServeHTTP(trafficRes, trafficReq)
	if trafficRes.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected traffic 503 while draining, got %d", trafficRes.Code)
	}
	if !strings.Contains(trafficRes.Body.String(), "NODE_NOT_READY:DRAINING") {
		t.Fatalf("expected NODE_NOT_READY reason, got %s", trafficRes.Body.String())
	}
}

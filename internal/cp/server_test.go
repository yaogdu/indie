package cp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"indie/internal/clusterstate"
)

func TestClusterOverviewAndNodesAPI(t *testing.T) {
	nodes := clusterstate.NewMemoryNodeRegistry()
	now := time.Date(2026, 4, 17, 12, 0, 0, 0, time.UTC)
	if _, err := nodes.Upsert(clusterstate.NodeRegistration{
		NodeID:         "worker-a",
		ClusterID:      "cluster-prod",
		DeploymentMode: "clustered-active-active",
		Version:        "v1",
		State:          clusterstate.NodeStateReady,
		Ready:          true,
		RegisteredAt:   now.Add(-2 * time.Minute),
		LastHeartbeat:  now.Add(-3 * time.Second),
		Metadata: map[string]string{
			"console_listen": "127.0.0.1:17800",
		},
	}); err != nil {
		t.Fatalf("upsert ready node: %v", err)
	}
	if _, err := nodes.Upsert(clusterstate.NodeRegistration{
		NodeID:         "worker-b",
		ClusterID:      "cluster-prod",
		DeploymentMode: "clustered-active-active",
		Version:        "v1",
		State:          clusterstate.NodeStateDraining,
		Ready:          false,
		RegisteredAt:   now.Add(-4 * time.Minute),
		LastHeartbeat:  now.Add(-5 * time.Second),
	}); err != nil {
		t.Fatalf("upsert draining node: %v", err)
	}
	if _, err := nodes.Upsert(clusterstate.NodeRegistration{
		NodeID:         "worker-c",
		ClusterID:      "cluster-prod",
		DeploymentMode: "clustered-active-active",
		Version:        "v1",
		State:          clusterstate.NodeStateReady,
		Ready:          true,
		RegisteredAt:   now.Add(-10 * time.Minute),
		LastHeartbeat:  now.Add(-60 * time.Second),
	}); err != nil {
		t.Fatalf("upsert stale node: %v", err)
	}
	versions := clusterstate.NewMemoryConfigVersionStore()
	if _, err := versions.Put(clusterstate.ConfigVersion{Version: "cfg-v2", ClusterID: "cluster-prod", Hash: "cfg-v2", Source: "dashboard", AppliedAt: now.Add(-time.Minute)}); err != nil {
		t.Fatalf("put config version: %v", err)
	}
	server := NewServer(Options{
		Listen:            "127.0.0.1:0",
		AccessToken:       "cp-token",
		ClusterID:         "cluster-prod",
		SharedStateDriver: "postgres",
		Stores: &clusterstate.Stores{
			Nodes:          nodes,
			ConfigVersions: versions,
		},
		StaleAfter: 20 * time.Second,
		Now:        func() time.Time { return now },
	})
	mux := server.buildMux()

	overviewReq := httptest.NewRequest(http.MethodGet, "/api/v1/cluster/overview?token=cp-token", nil)
	overviewRes := httptest.NewRecorder()
	mux.ServeHTTP(overviewRes, overviewReq)
	if overviewRes.Code != http.StatusOK {
		t.Fatalf("expected overview 200, got %d body=%s", overviewRes.Code, overviewRes.Body.String())
	}
	var overview clusterOverview
	if err := json.Unmarshal(overviewRes.Body.Bytes(), &overview); err != nil {
		t.Fatalf("decode overview: %v", err)
	}
	if overview.TotalNodes != 3 || overview.HealthyNodes != 1 || overview.DrainingNodes != 1 || overview.StaleNodes != 1 {
		t.Fatalf("unexpected overview counts: %#v", overview)
	}
	if overview.LatestConfigVersion != "cfg-v2" || overview.SharedStateDriver != "postgres" {
		t.Fatalf("unexpected overview metadata: %#v", overview)
	}

	nodesReq := httptest.NewRequest(http.MethodGet, "/api/v1/cluster/nodes?token=cp-token&cluster_id=cluster-prod", nil)
	nodesRes := httptest.NewRecorder()
	mux.ServeHTTP(nodesRes, nodesReq)
	if nodesRes.Code != http.StatusOK {
		t.Fatalf("expected nodes 200, got %d body=%s", nodesRes.Code, nodesRes.Body.String())
	}
	var listing clusterNodesResponse
	if err := json.Unmarshal(nodesRes.Body.Bytes(), &listing); err != nil {
		t.Fatalf("decode nodes: %v", err)
	}
	if len(listing.Items) != 3 {
		t.Fatalf("expected 3 nodes, got %d", len(listing.Items))
	}
	if listing.Items[0].NodeID != "worker-a" {
		t.Fatalf("expected worker-a first by heartbeat, got %#v", listing.Items[0])
	}
	if listing.Items[0].NodeLocalDiagnostics["system"] != "http://127.0.0.1:17800/api/system" {
		t.Fatalf("expected node-local diagnostics link, got %#v", listing.Items[0].NodeLocalDiagnostics)
	}
}

func TestNodeDetailAndAuth(t *testing.T) {
	nodes := clusterstate.NewMemoryNodeRegistry()
	now := time.Date(2026, 4, 17, 12, 0, 0, 0, time.UTC)
	if _, err := nodes.Upsert(clusterstate.NodeRegistration{
		NodeID:         "worker-a",
		ClusterID:      "cluster-prod",
		DeploymentMode: "clustered-active-active",
		State:          clusterstate.NodeStateExited,
		Ready:          false,
		RegisteredAt:   now.Add(-time.Minute),
		LastHeartbeat:  now.Add(-time.Second),
	}); err != nil {
		t.Fatalf("upsert node: %v", err)
	}
	server := NewServer(Options{AccessToken: "cp-token", Stores: &clusterstate.Stores{Nodes: nodes}, Now: func() time.Time { return now }})
	mux := server.buildMux()

	unauthReq := httptest.NewRequest(http.MethodGet, "/api/v1/cluster/nodes/worker-a", nil)
	unauthRes := httptest.NewRecorder()
	mux.ServeHTTP(unauthRes, unauthReq)
	if unauthRes.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", unauthRes.Code)
	}

	detailReq := httptest.NewRequest(http.MethodGet, "/api/v1/cluster/nodes/worker-a?token=cp-token", nil)
	detailRes := httptest.NewRecorder()
	mux.ServeHTTP(detailRes, detailReq)
	if detailRes.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", detailRes.Code, detailRes.Body.String())
	}
	var detail clusterNodeDetailResponse
	if err := json.Unmarshal(detailRes.Body.Bytes(), &detail); err != nil {
		t.Fatalf("decode detail: %v", err)
	}
	if detail.Item.Health != "exited" || detail.Item.NodeID != "worker-a" {
		t.Fatalf("unexpected detail payload: %#v", detail)
	}
}

func TestDashboardHTMLRenders(t *testing.T) {
	server := NewServer(Options{AccessToken: "cp-token", Stores: &clusterstate.Stores{Nodes: clusterstate.NewMemoryNodeRegistry()}})
	res := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/?token=cp-token", nil)
	server.buildMux().ServeHTTP(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", res.Code)
	}
	body := res.Body.String()
	if !strings.Contains(body, "Control Plane Operations") || !strings.Contains(body, "/api/v1/cluster/overview") || !strings.Contains(body, "/api/v1/cluster/contract") {
		t.Fatalf("unexpected dashboard html: %s", body)
	}
}

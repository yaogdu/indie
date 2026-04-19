package cp

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"indie/internal/approval"
	"indie/internal/clusterstate"
)

func TestClusterContractHealthy(t *testing.T) {
	mux := healthyClusterContractMux(t)
	var response clusterContractResponse
	getJSONWithToken(t, mux, "/api/v1/cluster/contract", "cp-token", &response)
	if response.Status != "healthy" || !response.Supported {
		t.Fatalf("expected healthy contract, got %#v", response)
	}
	if !response.ConfigConverged || response.ConfigCoverage != 2 || response.ConfigExpectedCoverage != 2 {
		t.Fatalf("expected converged config coverage, got %#v", response)
	}
	if !response.PolicyManaged || !response.PolicyConverged || response.PolicyTargetVersion != "policy-v3" {
		t.Fatalf("expected converged policy rollout, got %#v", response)
	}
	if len(response.Nodes) != 2 || !response.Nodes[0].SupportedTopology || !response.Nodes[1].ConfigCovered {
		t.Fatalf("unexpected node contract details: %#v", response.Nodes)
	}
}

func TestClusterContractFlagsUnsupportedTopologyAndRolloutDrift(t *testing.T) {
	now := time.Date(2026, 4, 18, 11, 0, 0, 0, time.UTC)
	nodes := clusterstate.NewMemoryNodeRegistry()
	if _, err := nodes.Upsert(clusterstate.NodeRegistration{
		NodeID:         "worker-a",
		ClusterID:      "cluster-prod",
		DeploymentMode: "clustered-active-active",
		Version:        "v1",
		State:          clusterstate.NodeStateReady,
		Ready:          true,
		RegisteredAt:   now.Add(-10 * time.Minute),
		LastHeartbeat:  now.Add(-2 * time.Second),
		Metadata:       supportedClusterNodeMetadata(),
	}); err != nil {
		t.Fatalf("upsert node worker-a: %v", err)
	}
	if _, err := nodes.Upsert(clusterstate.NodeRegistration{
		NodeID:         "worker-b",
		ClusterID:      "cluster-prod",
		DeploymentMode: "clustered-active-active",
		Version:        "v1",
		State:          clusterstate.NodeStateReady,
		Ready:          true,
		RegisteredAt:   now.Add(-9 * time.Minute),
		LastHeartbeat:  now.Add(-90 * time.Second),
		Metadata: map[string]string{
			"shared_state_driver":        "sqlite",
			"shared_state_profile":       "approvals=sqlite,audit=sqlite,analytics=sqlite,config_versions=sqlite,nodes=sqlite",
			"coordination_driver":        "memory",
			"cluster_supported_topology": "false",
			"cluster_support_warnings":   "clustered-active-active is only fully supported with shared_state driver=postgres\nclustered-active-active is only fully supported with coordination driver=redis",
		},
	}); err != nil {
		t.Fatalf("upsert node worker-b: %v", err)
	}
	versions := clusterstate.NewMemoryConfigVersionStore()
	if _, err := versions.Put(clusterstate.ConfigVersion{Version: "cfg-v4", Hash: "cfg-v4", ClusterID: "cluster-prod", NodeID: "worker-a", AppliedAt: now.Add(-4 * time.Minute)}); err != nil {
		t.Fatalf("put config version: %v", err)
	}
	runtimeStore := NewMemoryRuntimeStore()
	if _, err := runtimeStore.SavePolicyVersion(PolicyVersion{Version: "policy-v4", Sequence: 4, PublishedAt: now.Add(-5 * time.Minute), PolicyHash: "hash-policy-v4", YAML: "version: 4\nrules: []"}); err != nil {
		t.Fatalf("save policy version: %v", err)
	}
	for _, delivery := range []PublishDelivery{
		{Version: "policy-v4", Sequence: 4, NodeID: "worker-a", Status: "APPLIED", UpdatedAt: now.Add(-2 * time.Minute)},
		{Version: "policy-v4", Sequence: 4, NodeID: "worker-b", Status: "SENT", UpdatedAt: now.Add(-time.Minute)},
	} {
		if _, err := runtimeStore.SavePublishDelivery(delivery); err != nil {
			t.Fatalf("save delivery %s: %v", delivery.NodeID, err)
		}
	}
	server := NewServer(Options{
		AccessToken:       "cp-token",
		ClusterID:         "cluster-prod",
		SharedStateDriver: "postgres",
		Stores: &clusterstate.Stores{
			Nodes:          nodes,
			ConfigVersions: versions,
			Approvals:      approval.NewStore(),
		},
		RuntimeStore: runtimeStore,
		StaleAfter:   20 * time.Second,
		Now:          func() time.Time { return now },
	})
	mux := server.buildMux()

	var response clusterContractResponse
	getJSONWithToken(t, mux, "/api/v1/cluster/contract", "cp-token", &response)
	if response.Status != "unsupported" || response.UnsupportedNodes != 1 || response.StaleNodes != 1 {
		t.Fatalf("expected unsupported stale topology contract, got %#v", response)
	}
	if response.ConfigConverged || response.PolicyConverged {
		t.Fatalf("expected rollout drift, got %#v", response)
	}
	if len(response.Warnings) == 0 {
		t.Fatalf("expected warnings, got %#v", response)
	}

	htmlRes := httptest.NewRecorder()
	htmlReq := httptest.NewRequest("GET", "/?token=cp-token", nil)
	mux.ServeHTTP(htmlRes, htmlReq)
	if !strings.Contains(htmlRes.Body.String(), "/api/v1/cluster/contract") {
		t.Fatalf("expected dashboard html to reference cluster contract endpoint")
	}
}

func TestClusterContractValidationScript(t *testing.T) {
	mux := healthyClusterContractMux(t)
	res := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/cluster/contract?token=cp-token", nil)
	mux.ServeHTTP(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("expected contract endpoint 200, got %d body=%s", res.Code, res.Body.String())
	}
	payloadFile := filepath.Join(t.TempDir(), "cluster-contract.json")
	if err := os.WriteFile(payloadFile, res.Body.Bytes(), 0o600); err != nil {
		t.Fatalf("write payload file: %v", err)
	}
	root := repoRootFromTestFile(t)
	cmd := exec.Command(
		"bash",
		filepath.Join(root, "scripts/check_cluster_support.sh"),
		"--scope", "control-plane",
		"--input-file", payloadFile,
		"--expect-supported", "true",
		"--require-node-count", "2",
		"--require-config-converged", "true",
		"--require-policy-converged", "true",
		"--max-stale-nodes", "0",
	)
	cmd.Dir = root
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("cluster contract validation script failed: %v\n%s", err, string(output))
	}
	if !strings.Contains(string(output), "Cluster contract") || !strings.Contains(string(output), "config_converged: True") {
		t.Fatalf("unexpected script output: %s", string(output))
	}
}

func healthyClusterContractMux(t *testing.T) *http.ServeMux {
	t.Helper()
	now := time.Date(2026, 4, 18, 10, 0, 0, 0, time.UTC)
	nodes := clusterstate.NewMemoryNodeRegistry()
	for _, node := range []clusterstate.NodeRegistration{
		{
			NodeID:         "worker-a",
			ClusterID:      "cluster-prod",
			DeploymentMode: "clustered-active-active",
			Version:        "v1",
			State:          clusterstate.NodeStateReady,
			Ready:          true,
			RegisteredAt:   now.Add(-10 * time.Minute),
			LastHeartbeat:  now.Add(-2 * time.Second),
			Metadata:       supportedClusterNodeMetadata(),
		},
		{
			NodeID:         "worker-b",
			ClusterID:      "cluster-prod",
			DeploymentMode: "clustered-active-active",
			Version:        "v1",
			State:          clusterstate.NodeStateReady,
			Ready:          true,
			RegisteredAt:   now.Add(-9 * time.Minute),
			LastHeartbeat:  now.Add(-3 * time.Second),
			Metadata:       supportedClusterNodeMetadata(),
		},
	} {
		if _, err := nodes.Upsert(node); err != nil {
			t.Fatalf("upsert node %s: %v", node.NodeID, err)
		}
	}
	versions := clusterstate.NewMemoryConfigVersionStore()
	if _, err := versions.Put(clusterstate.ConfigVersion{Version: "cfg-v3", Hash: "cfg-v3", ClusterID: "cluster-prod", NodeID: "worker-a", AppliedAt: now.Add(-4 * time.Minute)}); err != nil {
		t.Fatalf("put config version worker-a: %v", err)
	}
	if _, err := versions.Put(clusterstate.ConfigVersion{Version: "cfg-v3", Hash: "cfg-v3", ClusterID: "cluster-prod", NodeID: "worker-b", AppliedAt: now.Add(-3 * time.Minute)}); err != nil {
		t.Fatalf("put config version worker-b: %v", err)
	}
	runtimeStore := NewMemoryRuntimeStore()
	if _, err := runtimeStore.SavePolicyVersion(PolicyVersion{Version: "policy-v3", Sequence: 3, PublishedAt: now.Add(-5 * time.Minute), PolicyHash: "hash-policy-v3", YAML: "version: 3\nrules: []"}); err != nil {
		t.Fatalf("save policy version: %v", err)
	}
	for _, delivery := range []PublishDelivery{
		{Version: "policy-v3", Sequence: 3, NodeID: "worker-a", Status: "APPLIED", UpdatedAt: now.Add(-2 * time.Minute)},
		{Version: "policy-v3", Sequence: 3, NodeID: "worker-b", Status: "APPLIED", UpdatedAt: now.Add(-time.Minute)},
	} {
		if _, err := runtimeStore.SavePublishDelivery(delivery); err != nil {
			t.Fatalf("save delivery %s: %v", delivery.NodeID, err)
		}
	}
	server := NewServer(Options{
		AccessToken:       "cp-token",
		ClusterID:         "cluster-prod",
		SharedStateDriver: "postgres",
		Stores: &clusterstate.Stores{
			Nodes:          nodes,
			ConfigVersions: versions,
			Approvals:      approval.NewStore(),
		},
		RuntimeStore: runtimeStore,
		Now:          func() time.Time { return now },
	})
	return server.buildMux()
}

func supportedClusterNodeMetadata() map[string]string {
	return map[string]string{
		"shared_state_driver":        "postgres",
		"shared_state_profile":       "approvals=postgres,audit=postgres,analytics=postgres,config_versions=postgres,nodes=postgres",
		"coordination_driver":        "redis",
		"cluster_supported_topology": "true",
		"console_listen":             "127.0.0.1:17800",
	}
}

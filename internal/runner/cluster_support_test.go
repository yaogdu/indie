package runner

import (
	"testing"
	"time"

	"indie/internal/approval"
	"indie/internal/clusterstate"
	"indie/internal/config"
	"indie/internal/model"
)

func TestClusterSupportWarningsFlagUnsupportedTopology(t *testing.T) {
	cfg := config.Default()
	cfg.Deployment.Mode = config.DeploymentModeClusteredActiveNode
	cfg.Deployment.NodeID = "worker-a"
	cfg.Deployment.ClusterID = "cluster-prod"

	warnings := clusterSupportWarnings(
		cfg,
		clusterstate.Profile{Approvals: clusterstate.BackendSQLite, Audit: clusterstate.BackendSQLite, Analytics: clusterstate.BackendSQLite, ConfigVersions: clusterstate.BackendSQLite, Nodes: clusterstate.BackendSQLite},
		clusterstate.CoordinationProfile{Driver: clusterstate.BackendMemory},
	)
	if len(warnings) != 2 {
		t.Fatalf("expected postgres and redis warnings, got %#v", warnings)
	}

	supported := clusterSupportSnapshot(
		cfg,
		clusterstate.Profile{Approvals: clusterstate.BackendPostgres, Audit: clusterstate.BackendPostgres, Analytics: clusterstate.BackendPostgres, ConfigVersions: clusterstate.BackendPostgres, Nodes: clusterstate.BackendPostgres},
		clusterstate.CoordinationProfile{Driver: clusterstate.BackendRedis},
	)
	if supported["supported_topology"] != true {
		t.Fatalf("expected supported topology, got %#v", supported)
	}
}

func TestClusterOperationsSnapshotIncludesCoordinationSignals(t *testing.T) {
	cfg := config.Default()
	cfg.Deployment.Mode = config.DeploymentModeClusteredActiveNode
	cfg.Deployment.NodeID = "worker-a"
	cfg.Deployment.ClusterID = "cluster-prod"

	stores := &clusterstate.Stores{
		ConfigVersions: clusterstate.NewMemoryConfigVersionStore(),
		Nodes:          clusterstate.NewMemoryNodeRegistry(),
	}
	now := time.Now().UTC()
	if _, err := stores.ConfigVersions.Put(clusterstate.ConfigVersion{Version: "cfg-20260417-1", ClusterID: "cluster-prod", NodeID: "worker-a", DeploymentMode: config.DeploymentModeClusteredActiveNode, AppliedAt: now}); err != nil {
		t.Fatalf("put config version: %v", err)
	}
	if _, err := stores.Nodes.Upsert(clusterstate.NodeRegistration{NodeID: "worker-a", ClusterID: "cluster-prod", DeploymentMode: config.DeploymentModeClusteredActiveNode, State: clusterstate.NodeStateReady, Ready: true, RegisteredAt: now.Add(-2 * time.Minute), LastHeartbeat: now.Add(-5 * time.Second)}); err != nil {
		t.Fatalf("upsert worker-a: %v", err)
	}
	if _, err := stores.Nodes.Upsert(clusterstate.NodeRegistration{NodeID: "worker-b", ClusterID: "cluster-prod", DeploymentMode: config.DeploymentModeClusteredActiveNode, State: clusterstate.NodeStateDraining, Ready: false, RegisteredAt: now.Add(-5 * time.Minute), LastHeartbeat: now.Add(-2 * time.Minute)}); err != nil {
		t.Fatalf("upsert worker-b: %v", err)
	}

	approvals := approval.NewStore()
	defer approvals.Close()
	pending, err := approvals.Create(&model.ToolCall{RequestID: "approve-pending", SessionID: "sess-1", ToolName: "shell_exec"}, "SEC-004", time.Minute)
	if err != nil {
		t.Fatalf("create pending approval: %v", err)
	}
	resolved, err := approvals.Create(&model.ToolCall{RequestID: "approve-history", SessionID: "sess-2", ToolName: "fs_write"}, "SEC-005", time.Minute)
	if err != nil {
		t.Fatalf("create history approval: %v", err)
	}
	if _, err := approvals.Resolve(resolved.RequestID, resolved.Nonce, model.Allow); err != nil {
		t.Fatalf("resolve history approval: %v", err)
	}

	snap := clusterOperationsSnapshot(cfg, stores, approvals, clusterstate.CoordinationProfile{Driver: clusterstate.BackendRedis}, now)
	if snap["pending_approval_count"] != 1 {
		t.Fatalf("expected pending approval count=1, got %#v", snap)
	}
	if snap["node_count"] != 2 {
		t.Fatalf("expected node count=2, got %#v", snap)
	}
	if snap["stale_nodes"] != 1 {
		t.Fatalf("expected stale_nodes=1, got %#v", snap)
	}
	stateCounts, ok := snap["state_counts"].(map[string]int)
	if !ok {
		t.Fatalf("expected state_counts map, got %#v", snap["state_counts"])
	}
	if stateCounts[string(clusterstate.NodeStateReady)] != 1 || stateCounts[string(clusterstate.NodeStateStale)] != 1 {
		t.Fatalf("unexpected state counts: %#v", stateCounts)
	}
	versions, ok := snap["recent_config_versions"].([]clusterstate.ConfigVersion)
	if !ok || len(versions) != 1 || versions[0].Version != "cfg-20260417-1" {
		t.Fatalf("unexpected recent config versions: %#v", snap["recent_config_versions"])
	}
	history, ok := snap["recent_approval_history"].([]approval.Pending)
	if !ok || len(history) == 0 {
		t.Fatalf("expected approval history payload, got %#v", snap["recent_approval_history"])
	}
	pendingList, ok := snap["recent_pending_approvals"].([]approval.Pending)
	if !ok || len(pendingList) != 1 || pendingList[0].RequestID != pending.RequestID {
		t.Fatalf("unexpected pending approval payload: %#v", snap["recent_pending_approvals"])
	}
}

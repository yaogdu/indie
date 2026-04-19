package runner

import (
	"testing"

	"indie/internal/config"
)

func TestAugmentRuntimeIdentityIncludesDeploymentFields(t *testing.T) {
	cfg := config.Default()
	cfg.Deployment.Mode = config.DeploymentModeClusteredActiveNode
	cfg.Deployment.NodeID = "worker-a"
	cfg.Deployment.ClusterID = "cluster-prod"

	identity := augmentRuntimeIdentity(cfg, map[string]string{"repo_path": "/repo"})
	if identity["deployment_mode"] != config.DeploymentModeClusteredActiveNode {
		t.Fatalf("expected deployment_mode, got %#v", identity)
	}
	if identity["node_id"] != "worker-a" {
		t.Fatalf("expected node_id worker-a, got %#v", identity)
	}
	if identity["cluster_id"] != "cluster-prod" {
		t.Fatalf("expected cluster_id cluster-prod, got %#v", identity)
	}
	if identity["l_ipc_scope"] != "node-local" || identity["host_guard_scope"] != "node-local" {
		t.Fatalf("expected node-local scopes, got %#v", identity)
	}
	if identity["repo_path"] != "/repo" {
		t.Fatalf("expected repo_path preserved, got %#v", identity)
	}
}

func TestDeploymentSystemSnapshotIncludesChannelBoundaries(t *testing.T) {
	cfg := config.Default()
	cfg.Deployment.Mode = config.DeploymentModeClusteredActiveNode
	cfg.Deployment.NodeID = "worker-a"
	cfg.Deployment.ClusterID = "cluster-prod"

	snap := deploymentSystemSnapshot(cfg)
	if snap["mode"] != config.DeploymentModeClusteredActiveNode {
		t.Fatalf("unexpected mode: %#v", snap)
	}
	if snap["node_id"] != "worker-a" {
		t.Fatalf("unexpected node_id: %#v", snap)
	}
	if snap["cluster_id"] != "cluster-prod" {
		t.Fatalf("unexpected cluster_id: %#v", snap)
	}
	nodeLocal, ok := snap["node_local_channels"].([]string)
	if !ok || len(nodeLocal) != 2 {
		t.Fatalf("expected node_local_channels slice, got %#v", snap["node_local_channels"])
	}
	gateway, ok := snap["gateway_ingress_channels"].([]string)
	if !ok || len(gateway) != 2 {
		t.Fatalf("expected gateway_ingress_channels slice, got %#v", snap["gateway_ingress_channels"])
	}
}

func TestChannelStatusSnapshotIncludesScopes(t *testing.T) {
	cfg := config.Default()
	tracker := newChannelStatusTracker(cfg, true)
	snap := tracker.Snapshot()
	if got := snap["l_ipc"].(map[string]any)["scope"]; got != "node-local" {
		t.Fatalf("expected l_ipc scope node-local, got %#v", got)
	}
	if got := snap["l_http"].(map[string]any)["scope"]; got != "gateway-ingress" {
		t.Fatalf("expected l_http scope gateway-ingress, got %#v", got)
	}
	if got := snap["host_guard"].(map[string]any)["scope"]; got != "node-local" {
		t.Fatalf("expected host_guard scope node-local, got %#v", got)
	}
}

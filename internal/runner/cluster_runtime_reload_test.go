package runner

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"indie/internal/clusterstate"
	"indie/internal/config"
	"indie/internal/runtimeconfig"
)

func TestClusterConfigInvalidationSubscriberReloadsRuntimeSettings(t *testing.T) {
	tmp := t.TempDir()
	policyPath := filepath.Join(tmp, "policy.default.yaml")
	if err := os.WriteFile(policyPath, mustReadDefaultPolicy(t), 0o600); err != nil {
		t.Fatalf("write policy file: %v", err)
	}
	configPath, cfg, _ := writeTestRuntimeConfig(t, tmp, policyPath)
	cfg.Deployment.Mode = config.DeploymentModeClusteredActiveNode
	cfg.Deployment.NodeID = "worker-b"
	cfg.Deployment.ClusterID = "cluster-prod"
	if err := writeConfigAtomic(configPath, cfg); err != nil {
		t.Fatalf("write clustered config: %v", err)
	}
	pe, err := newPolicyEngine(cfg)
	if err != nil {
		t.Fatalf("new policy engine: %v", err)
	}
	state := newRuntimeState(cfg, pe)

	store, err := runtimeconfig.NewStore(filepath.Join(tmp, "shared-runtime.db"))
	if err != nil {
		t.Fatalf("open runtime config store: %v", err)
	}
	defer store.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	coordinator := clusterstate.NewMemoryCoordinator(clusterstate.CoordinationOptions{Prefix: "indie:test"})
	defer coordinator.Close()

	cleanup, err := startClusterConfigInvalidationSubscriber(ctx, coordinator, cfg, configPath, store, state, nil, nil, nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatalf("start cluster invalidation subscriber: %v", err)
	}
	defer cleanup()

	updatedCfg := cfg
	updatedCfg.Mode = "observation"
	updatedCfg.Approval.TimeoutSeconds = 321
	if err := saveRuntimeSettingsSnapshot(store, runtimeSettingsSnapshotFromConfig(updatedCfg)); err != nil {
		t.Fatalf("save runtime settings snapshot: %v", err)
	}

	publisherCfg := cfg
	publisherCfg.Deployment.NodeID = "worker-a"
	publishClusterConfigInvalidation(ctx, coordinator, publisherCfg, clusterstate.ConfigVersion{
		Version:   "runtime-v2",
		ClusterID: cfg.Deployment.ClusterID,
	})

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		current := state.Config()
		if current.Mode == "observation" && current.Approval.TimeoutSeconds == 321 {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	current := state.Config()
	t.Fatalf("expected runtime reload from cluster invalidation, got mode=%q timeout=%d", current.Mode, current.Approval.TimeoutSeconds)
}

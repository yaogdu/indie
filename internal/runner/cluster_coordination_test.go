package runner

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"indie/internal/approval"
	"indie/internal/clusterstate"
	"indie/internal/config"
	"indie/internal/model"
)

type stubClusterApprovalStore struct {
	pending approval.Pending
}

func (s *stubClusterApprovalStore) Create(call *model.ToolCall, reason string, timeout time.Duration) (approval.Pending, error) {
	s.pending = approval.Pending{RequestID: call.RequestID, SessionID: call.SessionID, ToolName: call.ToolName, Reason: reason, Status: approval.StatusPending, CreatedAt: time.Now(), UpdatedAt: time.Now()}
	return s.pending, nil
}

func (s *stubClusterApprovalStore) Wait(requestID string, timeout time.Duration) (model.Decision, approval.Pending, error) {
	return model.Allow, s.pending, nil
}

func (s *stubClusterApprovalStore) Resolve(requestID, nonce string, decision model.Decision) (approval.Pending, error) {
	s.pending.Status = approval.StatusApproved
	return s.pending, nil
}

func (s *stubClusterApprovalStore) ListPending(limit int) []approval.Pending {
	return []approval.Pending{s.pending}
}

func (s *stubClusterApprovalStore) ListHistory(limit int) []approval.Pending {
	resolved := s.pending
	resolved.Status = approval.StatusApproved
	resolved.UpdatedAt = time.Now().Add(time.Second)
	return []approval.Pending{resolved}
}

func TestSelectApprovalRuntimeStoreClusterUsesSharedApprovals(t *testing.T) {
	cfg := config.Default()
	cfg.Deployment.Mode = config.DeploymentModeClusteredActiveNode
	cfg.Deployment.NodeID = "worker-a"
	cfg.Deployment.ClusterID = "cluster-prod"

	local := approval.NewStore()
	defer local.Close()
	sharedApproval := &stubClusterApprovalStore{}
	selected := selectApprovalRuntimeStore(cfg, local, &clusterstate.Stores{Approvals: sharedApproval})
	adapter, ok := selected.(*clusterApprovalRuntimeStore)
	if !ok {
		t.Fatalf("expected cluster approval runtime adapter, got %T", selected)
	}
	if adapter.store != sharedApproval {
		t.Fatalf("expected shared approval store to be selected")
	}
}

func TestStoreClusterConfigVersionAndPublish(t *testing.T) {
	cfg := config.Default()
	cfg.Deployment.Mode = config.DeploymentModeClusteredActiveNode
	cfg.Deployment.NodeID = "worker-a"
	cfg.Deployment.ClusterID = "cluster-prod"

	configPath := filepath.Join(t.TempDir(), "indie.yaml")
	if err := os.WriteFile(configPath, []byte("mode: strict\n"), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	stores := &clusterstate.Stores{ConfigVersions: clusterstate.NewMemoryConfigVersionStore()}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	coordinator := clusterstate.NewMemoryCoordinator(clusterstate.CoordinationOptions{Prefix: "indie:test"})
	defer coordinator.Close()
	messages, closeSub, err := coordinator.Subscribe(ctx, clusterstate.TopicConfigInvalidation)
	if err != nil {
		t.Fatalf("subscribe config invalidation: %v", err)
	}
	defer closeSub()

	version, ok, err := storeClusterConfigVersion(stores, cfg, configPath, "dashboard_settings_api", time.Now())
	if err != nil || !ok {
		t.Fatalf("store cluster config version: ok=%v err=%v", ok, err)
	}
	if version.Version == "" || version.Hash == "" {
		t.Fatalf("expected version hash, got %#v", version)
	}
	publishClusterConfigInvalidation(ctx, coordinator, cfg, version)
	select {
	case msg := <-messages:
		if msg.Topic != clusterstate.TopicConfigInvalidation || msg.Key != version.Version {
			t.Fatalf("unexpected config invalidation message: %#v", msg)
		}
		var decoded clusterstate.ConfigVersion
		if err := json.Unmarshal(msg.Payload, &decoded); err != nil {
			t.Fatalf("decode payload: %v", err)
		}
		if decoded.Version != version.Version || decoded.ClusterID != "cluster-prod" {
			t.Fatalf("unexpected config payload: %#v", decoded)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for config invalidation")
	}
}

func TestPublishClusterRolloutSignal(t *testing.T) {
	cfg := config.Default()
	cfg.Deployment.Mode = config.DeploymentModeClusteredActiveNode
	cfg.Deployment.NodeID = "worker-a"
	cfg.Deployment.ClusterID = "cluster-prod"

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	coordinator := clusterstate.NewMemoryCoordinator(clusterstate.CoordinationOptions{Prefix: "indie:test"})
	defer coordinator.Close()
	messages, closeSub, err := coordinator.Subscribe(ctx, clusterstate.TopicRolloutSignal)
	if err != nil {
		t.Fatalf("subscribe rollout signal: %v", err)
	}
	defer closeSub()

	publishClusterRolloutSignal(ctx, coordinator, cfg, clusterstate.NodeStateDraining, "dashboard_restart")
	select {
	case msg := <-messages:
		if msg.Topic != clusterstate.TopicRolloutSignal || msg.Key != "worker-a" {
			t.Fatalf("unexpected rollout message: %#v", msg)
		}
		var payload map[string]any
		if err := json.Unmarshal(msg.Payload, &payload); err != nil {
			t.Fatalf("decode rollout payload: %v", err)
		}
		if payload["state"] != string(clusterstate.NodeStateDraining) {
			t.Fatalf("unexpected rollout payload: %#v", payload)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for rollout signal")
	}
}

func TestPublishClusterApprovalDecision(t *testing.T) {
	cfg := config.Default()
	cfg.Deployment.Mode = config.DeploymentModeClusteredActiveNode
	cfg.Deployment.NodeID = "worker-a"
	cfg.Deployment.ClusterID = "cluster-prod"

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	coordinator := clusterstate.NewMemoryCoordinator(clusterstate.CoordinationOptions{Prefix: "indie:test"})
	defer coordinator.Close()
	messages, closeSub, err := coordinator.Subscribe(ctx, clusterstate.TopicApprovalDecision)
	if err != nil {
		t.Fatalf("subscribe approval decision: %v", err)
	}
	defer closeSub()

	publishClusterApprovalDecision(ctx, coordinator, cfg, approval.Pending{RequestID: "req-1", SessionID: "s-1", ToolName: "shell_exec", Status: approval.StatusApproved, UpdatedAt: time.Now()}, model.Allow)
	select {
	case msg := <-messages:
		if msg.Topic != clusterstate.TopicApprovalDecision || msg.Key != "req-1" {
			t.Fatalf("unexpected approval message: %#v", msg)
		}
		var payload map[string]any
		if err := json.Unmarshal(msg.Payload, &payload); err != nil {
			t.Fatalf("decode approval payload: %v", err)
		}
		if payload["request_id"] != "req-1" || payload["decision"] != string(model.Allow) {
			t.Fatalf("unexpected approval payload: %#v", payload)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for approval decision")
	}
}

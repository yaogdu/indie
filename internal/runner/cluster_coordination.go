package runner

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"indie/internal/approval"
	"indie/internal/clusterstate"
	"indie/internal/config"
	"indie/internal/model"
	"indie/internal/ulog"
)

func storeClusterConfigVersion(stores *clusterstate.Stores, cfg config.Config, configPath, source string, now time.Time) (clusterstate.ConfigVersion, bool, error) {
	if stores == nil || stores.ConfigVersions == nil || !cfg.IsClusteredDeployment() {
		return clusterstate.ConfigVersion{}, false, nil
	}
	absPath := strings.TrimSpace(configPath)
	if absPath == "" {
		return clusterstate.ConfigVersion{}, false, nil
	}
	if !filepath.IsAbs(absPath) {
		resolved, err := filepath.Abs(absPath)
		if err == nil {
			absPath = resolved
		}
	}
	payload, err := os.ReadFile(absPath)
	if err != nil {
		return clusterstate.ConfigVersion{}, false, err
	}
	sum := sha256.Sum256(payload)
	hash := hex.EncodeToString(sum[:])
	version := clusterstate.ConfigVersion{
		Version:        hash,
		ClusterID:      strings.TrimSpace(cfg.Deployment.ClusterID),
		DeploymentMode: cfg.DeploymentMode(),
		NodeID:         deploymentNodeID(cfg),
		Source:         strings.TrimSpace(source),
		Hash:           hash,
		AppliedAt:      now.UTC(),
		Metadata: map[string]string{
			"config_path": absPath,
		},
	}
	stored, err := stores.ConfigVersions.Put(version)
	if err != nil {
		return clusterstate.ConfigVersion{}, false, err
	}
	return stored, true, nil
}

func publishClusterConfigInvalidation(ctx context.Context, coordinator clusterstate.Coordinator, cfg config.Config, version clusterstate.ConfigVersion) {
	if coordinator == nil || !cfg.IsClusteredDeployment() || version.Version == "" {
		return
	}
	payload, err := json.Marshal(version)
	if err != nil {
		ulog.Warn("cluster_config_invalidation_encode_failed", "error", err.Error())
		return
	}
	if err := coordinator.Publish(ctx, clusterstate.CoordinationMessage{
		Topic:       clusterstate.TopicConfigInvalidation,
		Key:         version.Version,
		ClusterID:   strings.TrimSpace(cfg.Deployment.ClusterID),
		NodeID:      deploymentNodeID(cfg),
		Payload:     payload,
		PublishedAt: time.Now().UTC(),
	}); err != nil {
		ulog.Warn("cluster_config_invalidation_publish_failed", "node_id", deploymentNodeID(cfg), "error", err.Error())
	}
}

func publishClusterRolloutSignal(ctx context.Context, coordinator clusterstate.Coordinator, cfg config.Config, state clusterstate.NodeState, reason string) {
	if coordinator == nil || !cfg.IsClusteredDeployment() {
		return
	}
	payload, err := json.Marshal(map[string]any{
		"state":  state,
		"reason": strings.TrimSpace(reason),
	})
	if err != nil {
		ulog.Warn("cluster_rollout_signal_encode_failed", "error", err.Error())
		return
	}
	if err := coordinator.Publish(ctx, clusterstate.CoordinationMessage{
		Topic:       clusterstate.TopicRolloutSignal,
		Key:         deploymentNodeID(cfg),
		ClusterID:   strings.TrimSpace(cfg.Deployment.ClusterID),
		NodeID:      deploymentNodeID(cfg),
		Payload:     payload,
		PublishedAt: time.Now().UTC(),
	}); err != nil {
		ulog.Warn("cluster_rollout_signal_publish_failed", "node_id", deploymentNodeID(cfg), "error", err.Error())
	}
}

func publishClusterApprovalDecision(ctx context.Context, coordinator clusterstate.Coordinator, cfg config.Config, pending approval.Pending, decision model.Decision) {
	if coordinator == nil || !cfg.IsClusteredDeployment() {
		return
	}
	payload, err := json.Marshal(map[string]any{
		"request_id": pending.RequestID,
		"session_id": pending.SessionID,
		"tool_name":  pending.ToolName,
		"status":     pending.Status,
		"decision":   decision,
		"updated_at": pending.UpdatedAt.UTC(),
	})
	if err != nil {
		ulog.Warn("cluster_approval_decision_encode_failed", "error", err.Error())
		return
	}
	if err := coordinator.Publish(ctx, clusterstate.CoordinationMessage{
		Topic:       clusterstate.TopicApprovalDecision,
		Key:         pending.RequestID,
		ClusterID:   strings.TrimSpace(cfg.Deployment.ClusterID),
		NodeID:      deploymentNodeID(cfg),
		Payload:     payload,
		PublishedAt: time.Now().UTC(),
	}); err != nil {
		ulog.Warn("cluster_approval_decision_publish_failed", "request_id", pending.RequestID, "error", err.Error())
	}
}

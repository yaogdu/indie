package runner

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"gopkg.in/yaml.v3"

	"indie/internal/config"
	"indie/internal/dashboard"
	"indie/internal/runtimeconfig"
)

func TestUpdateConfigFromDashboardStoresRuntimeSettingsInDB(t *testing.T) {
	tmp := t.TempDir()
	path := filepath.Join(tmp, "indie.yaml")

	cfg := config.Default()
	raw, err := yaml.Marshal(&cfg)
	if err != nil {
		t.Fatalf("marshal default config: %v", err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatalf("write config file: %v", err)
	}
	store, err := runtimeconfig.NewStore(filepath.Join(tmp, "runtime.db"))
	if err != nil {
		t.Fatalf("new runtime store: %v", err)
	}
	defer store.Close()

	result, err := updateConfigFromDashboard(path, store, map[string]any{
		"mode":                     "observation",
		"approval.timeout_seconds": 300,
		"cost.task_budget_usd":     2.5,
	})
	if err != nil {
		t.Fatalf("update config: %v", err)
	}
	if len(result.FileChangedFields) != 0 {
		t.Fatalf("expected no file-backed changes, got %v", result.FileChangedFields)
	}
	if len(result.RuntimeChangedFields) != 3 {
		t.Fatalf("expected 3 runtime changes, got %d (%v)", len(result.RuntimeChangedFields), result.RuntimeChangedFields)
	}
	if !slices.Contains(result.RuntimeChangedFields, "mode") {
		t.Fatalf("expected mode in runtime changed fields, got %v", result.RuntimeChangedFields)
	}

	updated := config.Default()
	updatedRaw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read updated config: %v", err)
	}
	if err := yaml.Unmarshal(updatedRaw, &updated); err != nil {
		t.Fatalf("unmarshal updated config: %v", err)
	}
	if updated.Mode != cfg.Mode {
		t.Fatalf("expected yaml mode to remain %s, got %s", cfg.Mode, updated.Mode)
	}
	if updated.Approval.TimeoutSeconds != cfg.Approval.TimeoutSeconds {
		t.Fatalf("expected yaml approval.timeout_seconds to remain %d, got %d", cfg.Approval.TimeoutSeconds, updated.Approval.TimeoutSeconds)
	}
	if updated.Cost.TaskBudgetUSD != cfg.Cost.TaskBudgetUSD {
		t.Fatalf("expected yaml cost.task_budget_usd to remain %f, got %f", cfg.Cost.TaskBudgetUSD, updated.Cost.TaskBudgetUSD)
	}
	stored, ok, err := loadRuntimeSettingsSnapshot(store)
	if err != nil {
		t.Fatalf("load runtime settings snapshot: %v", err)
	}
	if !ok {
		t.Fatal("expected runtime settings snapshot to exist")
	}
	if stored["mode"] != "observation" {
		t.Fatalf("expected runtime mode override, got %#v", stored)
	}
}

func TestUpdateConfigFromDashboardRejectsUnknownField(t *testing.T) {
	tmp := t.TempDir()
	path := filepath.Join(tmp, "indie.yaml")

	cfg := config.Default()
	raw, err := yaml.Marshal(&cfg)
	if err != nil {
		t.Fatalf("marshal default config: %v", err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatalf("write config file: %v", err)
	}

	_, err = updateConfigFromDashboard(path, nil, map[string]any{
		"unknown.field": true,
	})
	if err == nil {
		t.Fatalf("expected error for unknown field")
	}
	if !errors.Is(err, dashboard.ErrBadSettingsRequest) {
		t.Fatalf("expected ErrBadSettingsRequest, got %v", err)
	}
}

func TestUpdateConfigFromDashboardWritesDeploymentFields(t *testing.T) {
	tmp := t.TempDir()
	path := filepath.Join(tmp, "indie.yaml")

	cfg := config.Default()
	raw, err := yaml.Marshal(&cfg)
	if err != nil {
		t.Fatalf("marshal default config: %v", err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatalf("write config file: %v", err)
	}

	result, err := updateConfigFromDashboard(path, nil, map[string]any{
		"deployment.mode":       config.DeploymentModeClusteredActiveNode,
		"deployment.node_id":    "worker-a",
		"deployment.cluster_id": "cluster-prod",
	})
	if err != nil {
		t.Fatalf("update config: %v", err)
	}
	if len(result.ChangedFields) != 3 {
		t.Fatalf("expected 3 changed deployment fields, got %d (%v)", len(result.ChangedFields), result.ChangedFields)
	}

	updated := config.Default()
	updatedRaw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read updated config: %v", err)
	}
	if err := yaml.Unmarshal(updatedRaw, &updated); err != nil {
		t.Fatalf("unmarshal updated config: %v", err)
	}
	if updated.Deployment.Mode != config.DeploymentModeClusteredActiveNode {
		t.Fatalf("expected deployment.mode updated, got %q", updated.Deployment.Mode)
	}
	if updated.Deployment.NodeID != "worker-a" {
		t.Fatalf("expected deployment.node_id updated, got %q", updated.Deployment.NodeID)
	}
	if updated.Deployment.ClusterID != "cluster-prod" {
		t.Fatalf("expected deployment.cluster_id updated, got %q", updated.Deployment.ClusterID)
	}
}

func TestUpdateConfigFromDashboardWritesSharedStateFields(t *testing.T) {
	tmp := t.TempDir()
	path := filepath.Join(tmp, "indie.yaml")

	cfg := config.Default()
	raw, err := yaml.Marshal(&cfg)
	if err != nil {
		t.Fatalf("marshal default config: %v", err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatalf("write config file: %v", err)
	}

	result, err := updateConfigFromDashboard(path, nil, map[string]any{
		"storage.shared_state.driver":       "postgres",
		"storage.shared_state.sqlite_path":  "./cluster-state.db",
		"storage.shared_state.postgres_dsn": "postgres://user:pass@127.0.0.1:5432/indie",
	})
	if err != nil {
		t.Fatalf("update config: %v", err)
	}
	if len(result.ChangedFields) != 3 {
		t.Fatalf("expected 3 changed shared-state fields, got %d (%v)", len(result.ChangedFields), result.ChangedFields)
	}

	updated := config.Default()
	updatedRaw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read updated config: %v", err)
	}
	if err := yaml.Unmarshal(updatedRaw, &updated); err != nil {
		t.Fatalf("unmarshal updated config: %v", err)
	}
	if updated.Storage.SharedState.Driver != "postgres" {
		t.Fatalf("expected storage.shared_state.driver updated, got %q", updated.Storage.SharedState.Driver)
	}
	if updated.Storage.SharedState.SQLitePath != "./cluster-state.db" {
		t.Fatalf("expected storage.shared_state.sqlite_path updated, got %q", updated.Storage.SharedState.SQLitePath)
	}
	if updated.Storage.SharedState.PostgresDSN != "postgres://user:pass@127.0.0.1:5432/indie" {
		t.Fatalf("expected storage.shared_state.postgres_dsn updated, got %q", updated.Storage.SharedState.PostgresDSN)
	}
}

func TestUpdateConfigFromDashboardWritesCoordinationFields(t *testing.T) {
	tmp := t.TempDir()
	path := filepath.Join(tmp, "indie.yaml")

	cfg := config.Default()
	raw, err := yaml.Marshal(&cfg)
	if err != nil {
		t.Fatalf("marshal default config: %v", err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatalf("write config file: %v", err)
	}

	result, err := updateConfigFromDashboard(path, nil, map[string]any{
		"storage.coordination.driver":           "redis",
		"storage.coordination.redis_url":        "redis://127.0.0.1:6379/0",
		"storage.coordination.prefix":           "indie:prod",
		"storage.coordination.lock_ttl_seconds": 20,
	})
	if err != nil {
		t.Fatalf("update config: %v", err)
	}
	if len(result.ChangedFields) != 4 {
		t.Fatalf("expected 4 changed coordination fields, got %d (%v)", len(result.ChangedFields), result.ChangedFields)
	}

	updated := config.Default()
	updatedRaw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read updated config: %v", err)
	}
	if err := yaml.Unmarshal(updatedRaw, &updated); err != nil {
		t.Fatalf("unmarshal updated config: %v", err)
	}
	if updated.Storage.Coordination.Driver != "redis" || updated.Storage.Coordination.RedisURL != "redis://127.0.0.1:6379/0" || updated.Storage.Coordination.Prefix != "indie:prod" || updated.Storage.Coordination.LockTTLSeconds != 20 {
		t.Fatalf("unexpected coordination config: %#v", updated.Storage.Coordination)
	}
}

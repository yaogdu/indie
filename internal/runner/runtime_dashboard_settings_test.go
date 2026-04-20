package runner

import (
	"os"
	"path/filepath"
	"testing"

	"indie/internal/runtimeconfig"
)

func TestUpdateConfigFromDashboardStoresGenericRuntimeOverlay(t *testing.T) {
	tmp := t.TempDir()
	policyPath := filepath.Join(tmp, "policy.default.yaml")
	if err := os.WriteFile(policyPath, mustReadDefaultPolicy(t), 0o600); err != nil {
		t.Fatalf("write policy file: %v", err)
	}
	configPath, cfg, _ := writeTestRuntimeConfig(t, tmp, policyPath)
	store, err := runtimeconfig.NewStore(filepath.Join(tmp, "runtime.db"))
	if err != nil {
		t.Fatalf("new runtime store: %v", err)
	}
	defer store.Close()

	result, err := updateConfigFromDashboard(configPath, store, map[string]any{
		"mode":                     "observation",
		"approval.timeout_seconds": 300,
		"cost.task_budget_usd":     2.5,
		"semantic.queue_size":      99,
		"channels.l_http.enabled":  true,
	})
	if err != nil {
		t.Fatalf("update config: %v", err)
	}
	if len(result.FileChangedFields) != 0 {
		t.Fatalf("expected no file-backed changes, got %v", result.FileChangedFields)
	}
	if len(result.RuntimeChangedFields) != 5 {
		t.Fatalf("expected 5 runtime changes, got %v", result.RuntimeChangedFields)
	}

	fileCfg, err := loadConfigForWrite(configPath)
	if err != nil {
		t.Fatalf("load config for write: %v", err)
	}
	if fileCfg.Mode != cfg.Mode || fileCfg.Approval.TimeoutSeconds != cfg.Approval.TimeoutSeconds || fileCfg.Cost.TaskBudgetUSD != cfg.Cost.TaskBudgetUSD || fileCfg.Semantic.QueueSize != cfg.Semantic.QueueSize || fileCfg.Channels.LHTTP.Enabled != cfg.Channels.LHTTP.Enabled {
		t.Fatalf("expected yaml fallback to remain unchanged, got %#v", fileCfg)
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
	if stored["approval.timeout_seconds"] != float64(300) && stored["approval.timeout_seconds"] != 300 {
		t.Fatalf("expected runtime approval timeout override, got %#v", stored)
	}
}

func TestReloadRuntimeConfigFromPathAppliesGenericRuntimeOverlay(t *testing.T) {
	tmp := t.TempDir()
	policyPath := filepath.Join(tmp, "policy.default.yaml")
	if err := os.WriteFile(policyPath, mustReadDefaultPolicy(t), 0o600); err != nil {
		t.Fatalf("write policy file: %v", err)
	}
	configPath, _, state := writeTestRuntimeConfig(t, tmp, policyPath)
	store, err := runtimeconfig.NewStore(filepath.Join(tmp, "runtime.db"))
	if err != nil {
		t.Fatalf("new runtime store: %v", err)
	}
	defer store.Close()
	if err := saveRuntimeSettingsSnapshot(store, map[string]any{
		"mode":                     "observation",
		"approval.timeout_seconds": 300,
		"semantic.queue_size":      88,
		"channels.l_http.enabled":  true,
	}); err != nil {
		t.Fatalf("save runtime settings snapshot: %v", err)
	}

	outcome, err := reloadRuntimeConfigFromPath("test_reload", configPath, store, state, nil, nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatalf("reload config: %v", err)
	}
	if outcome.Effective.Mode != "observation" {
		t.Fatalf("expected effective mode override, got %#v", outcome.Effective)
	}
	if outcome.Effective.Approval.TimeoutSeconds != 300 || outcome.Effective.Semantic.QueueSize != 88 {
		t.Fatalf("expected runtime overlay to be applied, got %#v", outcome.Effective)
	}
	if !outcome.Effective.Channels.LHTTP.Enabled {
		t.Fatalf("expected runtime overlay to enable l_http, got %#v", outcome.Effective.Channels.LHTTP)
	}
}

func TestRollbackRuntimeVersionRestoresGenericRuntimeOverlay(t *testing.T) {
	tmp := t.TempDir()
	policyPath := filepath.Join(tmp, "policy.default.yaml")
	if err := os.WriteFile(policyPath, mustReadDefaultPolicy(t), 0o600); err != nil {
		t.Fatalf("write policy file: %v", err)
	}
	configPath, cfg, state := writeTestRuntimeConfig(t, tmp, policyPath)
	store, err := runtimeconfig.NewStore(filepath.Join(tmp, "runtime.db"))
	if err != nil {
		t.Fatalf("new runtime store: %v", err)
	}
	defer store.Close()

	initial := runtimeSettingsSnapshotFromConfig(cfg)
	if err := saveRuntimeSettingsSnapshot(store, initial); err != nil {
		t.Fatalf("save initial runtime settings snapshot: %v", err)
	}
	initialVersion, err := recordRuntimeVersion(store, runtimeconfig.ScopeConfig, dashboardRuntimeVersionPath, "startup", "initial runtime settings snapshot", dashboardRuntimeSettingKeys, nil, nil, 0)
	if err != nil {
		t.Fatalf("record initial runtime version: %v", err)
	}

	updated := runtimeSettingsSnapshotFromConfig(cfg)
	updated["mode"] = "observation"
	updated["approval.timeout_seconds"] = 300
	updated["channels.l_http.enabled"] = false
	if err := saveRuntimeSettingsSnapshot(store, updated); err != nil {
		t.Fatalf("save updated runtime settings snapshot: %v", err)
	}
	if _, err := recordRuntimeVersion(store, runtimeconfig.ScopeConfig, dashboardRuntimeVersionPath, "dashboard_settings_api", "updated runtime settings snapshot", dashboardRuntimeSettingKeys, nil, nil, 0); err != nil {
		t.Fatalf("record updated runtime version: %v", err)
	}
	if _, err := reloadRuntimeConfigFromPath("test_reload", configPath, store, state, nil, nil, nil, nil, nil, nil); err != nil {
		t.Fatalf("reload updated runtime snapshot: %v", err)
	}

	if _, err := rollbackRuntimeVersion(store, initialVersion.ID, configPath, state, nil, nil, nil, nil, nil, nil); err != nil {
		t.Fatalf("rollback runtime version: %v", err)
	}
	stored, ok, err := loadRuntimeSettingsSnapshot(store)
	if err != nil {
		t.Fatalf("load restored runtime settings snapshot: %v", err)
	}
	if !ok {
		t.Fatal("expected restored runtime settings snapshot to exist")
	}
	if stored["mode"] != cfg.Mode {
		t.Fatalf("expected runtime mode to be restored, got %#v", stored)
	}
	if state.Config().Mode != cfg.Mode || state.Config().Channels.LHTTP.Enabled != cfg.Channels.LHTTP.Enabled {
		t.Fatalf("expected runtime state to reflect rollback, got %#v", state.Config())
	}
}

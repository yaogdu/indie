package runner

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"indie/internal/dashboard"
	"indie/internal/runtimeconfig"
)

func enableSingleEntryBootstrap(t *testing.T, configPath string) {
	t.Helper()
	cfg, err := loadConfigForWrite(configPath)
	if err != nil {
		t.Fatalf("load config for bootstrap update: %v", err)
	}
	cfg.Channels.LHTTP.Enabled = true
	if cfg.Channels.LHTTP.Listen == "" {
		cfg.Channels.LHTTP.Listen = "127.0.0.1:17780"
	}
	if cfg.Channels.LHTTP.MaxBodyBytes <= 0 {
		cfg.Channels.LHTTP.MaxBodyBytes = 8 << 20
	}
	if err := writeConfigAtomic(configPath, cfg); err != nil {
		t.Fatalf("write bootstrap config: %v", err)
	}
}

func TestFlattenDashboardChangesPreservesStringMapFields(t *testing.T) {
	flat := flattenDashboardChanges(map[string]any{
		"channels.single_entry.provider_aliases": map[string]any{
			"codex":  "openai",
			"claude": "claude",
		},
	})
	value, ok := flat["channels.single_entry.provider_aliases"].(map[string]any)
	if !ok {
		t.Fatalf("expected provider_aliases map to stay intact, got %#v", flat)
	}
	if len(value) != 2 || value["codex"] != "openai" || value["claude"] != "claude" {
		t.Fatalf("unexpected flattened map: %#v", value)
	}
}

func TestUpdateConfigFromDashboardStoresSingleEntryRuntimeOverlay(t *testing.T) {
	tmp := t.TempDir()
	policyPath := filepath.Join(tmp, "policy.default.yaml")
	if err := os.WriteFile(policyPath, mustReadDefaultPolicy(t), 0o600); err != nil {
		t.Fatalf("write policy file: %v", err)
	}
	configPath, _, _ := writeTestRuntimeConfig(t, tmp, policyPath)
	enableSingleEntryBootstrap(t, configPath)
	store, err := runtimeconfig.NewStore(filepath.Join(tmp, "runtime.db"))
	if err != nil {
		t.Fatalf("new runtime store: %v", err)
	}
	defer store.Close()

	result, err := updateConfigFromDashboard(configPath, store, map[string]any{
		"channels.single_entry.enabled":                           true,
		"channels.single_entry.max_body_bytes":                    int64(4 << 20),
		"channels.single_entry.protocol_routes.openai_compatible": "https://openai.example.com/v1",
		"channels.single_entry.protocol_routes.default":           "https://default.example.com/v1",
		"channels.single_entry.provider_aliases":                  map[string]any{"codex": "openai", "claude": "claude"},
		"channels.single_entry.model_aliases":                     map[string]any{"gpt-5": "openai"},
	})
	if err != nil {
		t.Fatalf("update config: %v", err)
	}
	if len(result.FileChangedFields) != 0 {
		t.Fatalf("expected no file-backed changes, got %v", result.FileChangedFields)
	}
	if len(result.RuntimeChangedFields) != 6 {
		t.Fatalf("expected 6 runtime-backed changes, got %v", result.RuntimeChangedFields)
	}

	fileCfg, err := loadConfigForWrite(configPath)
	if err != nil {
		t.Fatalf("load config for write: %v", err)
	}
	if fileCfg.Channels.SingleEntry.Enabled {
		t.Fatalf("expected yaml fallback to remain unchanged, got %#v", fileCfg.Channels.SingleEntry)
	}

	snapshot, ok, err := loadSingleEntryRuntimeSnapshot(store)
	if err != nil {
		t.Fatalf("load single-entry snapshot: %v", err)
	}
	if !ok {
		t.Fatal("expected single-entry runtime snapshot to exist")
	}
	if !snapshot.Enabled || snapshot.MaxBodyBytes != int64(4<<20) {
		t.Fatalf("unexpected runtime snapshot: %#v", snapshot)
	}
	if snapshot.ProtocolRoutes["openai_compatible"] != "https://openai.example.com/v1" || snapshot.ProtocolRoutes["default"] != "https://default.example.com/v1" {
		t.Fatalf("unexpected protocol routes: %#v", snapshot.ProtocolRoutes)
	}
	if snapshot.ProviderAliases["codex"] != "openai" || snapshot.ModelAliases["gpt-5"] != "openai" {
		t.Fatalf("unexpected alias maps: %#v %#v", snapshot.ProviderAliases, snapshot.ModelAliases)
	}
}

func TestUpdateConfigFromDashboardValidatesFileChangesAgainstRuntimeOverlay(t *testing.T) {
	tmp := t.TempDir()
	policyPath := filepath.Join(tmp, "policy.default.yaml")
	if err := os.WriteFile(policyPath, mustReadDefaultPolicy(t), 0o600); err != nil {
		t.Fatalf("write policy file: %v", err)
	}
	configPath, cfg, _ := writeTestRuntimeConfig(t, tmp, policyPath)
	enableSingleEntryBootstrap(t, configPath)
	store, err := runtimeconfig.NewStore(filepath.Join(tmp, "runtime.db"))
	if err != nil {
		t.Fatalf("new runtime store: %v", err)
	}
	defer store.Close()
	if err := saveSingleEntryRuntimeSnapshot(store, singleEntryRuntimeSnapshot{
		Enabled:      true,
		MaxBodyBytes: cfg.Channels.SingleEntry.MaxBodyBytes,
		ProtocolRoutes: map[string]string{
			"openai_compatible": "https://openai.example.com/v1",
			"claude_code":       "",
			"default":           "https://openai.example.com/v1",
		},
	}); err != nil {
		t.Fatalf("save single-entry overlay: %v", err)
	}

	_, err = updateConfigFromDashboard(configPath, store, map[string]any{
		"channels.l_http.enabled": false,
	})
	if err == nil {
		t.Fatal("expected validation error for file-backed prerequisite change")
	}
	if !errors.Is(err, dashboard.ErrBadSettingsRequest) {
		t.Fatalf("expected ErrBadSettingsRequest, got %v", err)
	}
}

func TestReloadRuntimeConfigFromPathAppliesSingleEntryRuntimeOverlay(t *testing.T) {
	tmp := t.TempDir()
	policyPath := filepath.Join(tmp, "policy.default.yaml")
	if err := os.WriteFile(policyPath, mustReadDefaultPolicy(t), 0o600); err != nil {
		t.Fatalf("write policy file: %v", err)
	}
	configPath, cfg, state := writeTestRuntimeConfig(t, tmp, policyPath)
	enableSingleEntryBootstrap(t, configPath)
	store, err := runtimeconfig.NewStore(filepath.Join(tmp, "runtime.db"))
	if err != nil {
		t.Fatalf("new runtime store: %v", err)
	}
	defer store.Close()
	if err := saveSingleEntryRuntimeSnapshot(store, singleEntryRuntimeSnapshot{
		Enabled:      true,
		MaxBodyBytes: cfg.Channels.SingleEntry.MaxBodyBytes,
		ProtocolRoutes: map[string]string{
			"openai_compatible": "https://openai.example.com/v1",
			"claude_code":       "",
			"default":           "https://openai.example.com/v1",
		},
		ProviderAliases: map[string]string{"codex": "openai"},
	}); err != nil {
		t.Fatalf("save single-entry overlay: %v", err)
	}

	outcome, err := reloadRuntimeConfigFromPath("test_reload", configPath, store, state, nil, nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatalf("reload config: %v", err)
	}
	if !outcome.New.Channels.SingleEntry.Enabled || !outcome.Effective.Channels.SingleEntry.Enabled {
		t.Fatalf("expected runtime overlay to be applied, got %#v %#v", outcome.New.Channels.SingleEntry, outcome.Effective.Channels.SingleEntry)
	}
	if outcome.Effective.Channels.SingleEntry.ProtocolRoutes["openai_compatible"] != "https://openai.example.com/v1" {
		t.Fatalf("unexpected effective protocol routes: %#v", outcome.Effective.Channels.SingleEntry.ProtocolRoutes)
	}
	if outcome.Effective.Channels.SingleEntry.ProviderAliases["codex"] != "openai" {
		t.Fatalf("unexpected effective provider aliases: %#v", outcome.Effective.Channels.SingleEntry.ProviderAliases)
	}
}

func TestRollbackRuntimeVersionRestoresSingleEntryRuntimeOverlay(t *testing.T) {
	tmp := t.TempDir()
	policyPath := filepath.Join(tmp, "policy.default.yaml")
	if err := os.WriteFile(policyPath, mustReadDefaultPolicy(t), 0o600); err != nil {
		t.Fatalf("write policy file: %v", err)
	}
	configPath, cfg, state := writeTestRuntimeConfig(t, tmp, policyPath)
	enableSingleEntryBootstrap(t, configPath)
	store, err := runtimeconfig.NewStore(filepath.Join(tmp, "runtime.db"))
	if err != nil {
		t.Fatalf("new runtime store: %v", err)
	}
	defer store.Close()

	initial := singleEntryRuntimeSnapshot{
		Enabled:      true,
		MaxBodyBytes: cfg.Channels.SingleEntry.MaxBodyBytes,
		ProtocolRoutes: map[string]string{
			"openai_compatible": "https://openai-a.example.com/v1",
			"claude_code":       "",
			"default":           "https://openai-a.example.com/v1",
		},
		ProviderAliases: map[string]string{"codex": "openai"},
	}
	if err := saveSingleEntryRuntimeSnapshot(store, initial); err != nil {
		t.Fatalf("save initial snapshot: %v", err)
	}
	initialVersion, err := recordRuntimeVersion(store, runtimeconfig.ScopeConfig, singleEntryRuntimeVersionPath, "startup", "initial runtime snapshot", singleEntryRuntimeSettingKeys, nil, nil, 0)
	if err != nil {
		t.Fatalf("record initial version: %v", err)
	}

	updated := singleEntryRuntimeSnapshot{
		Enabled:         initial.Enabled,
		MaxBodyBytes:    initial.MaxBodyBytes,
		ProtocolRoutes:  cloneStringMap(initial.ProtocolRoutes),
		ProviderAliases: cloneStringMap(initial.ProviderAliases),
		ModelAliases:    cloneStringMap(initial.ModelAliases),
	}
	updated.ProtocolRoutes["openai_compatible"] = "https://openai-b.example.com/v1"
	updated.ProtocolRoutes["default"] = "https://openai-b.example.com/v1"
	updated.ModelAliases = map[string]string{"gpt-5": "openai"}
	if err := saveSingleEntryRuntimeSnapshot(store, updated); err != nil {
		t.Fatalf("save updated snapshot: %v", err)
	}
	if _, err := recordRuntimeVersion(store, runtimeconfig.ScopeConfig, singleEntryRuntimeVersionPath, "dashboard_settings_api", "updated runtime snapshot", singleEntryRuntimeSettingKeys, nil, nil, 0); err != nil {
		t.Fatalf("record updated version: %v", err)
	}
	if _, err := reloadRuntimeConfigFromPath("test_reload", configPath, store, state, nil, nil, nil, nil, nil, nil); err != nil {
		t.Fatalf("reload updated runtime snapshot: %v", err)
	}

	if _, err := rollbackRuntimeVersion(store, initialVersion.ID, configPath, state, nil, nil, nil, nil, nil, nil); err != nil {
		t.Fatalf("rollback runtime version: %v", err)
	}
	snapshot, ok, err := loadSingleEntryRuntimeSnapshot(store)
	if err != nil {
		t.Fatalf("load restored snapshot: %v", err)
	}
	if !ok {
		t.Fatal("expected restored runtime snapshot to exist")
	}
	if snapshot.ProtocolRoutes["openai_compatible"] != initial.ProtocolRoutes["openai_compatible"] {
		t.Fatalf("expected rollback to restore initial route, got %#v", snapshot.ProtocolRoutes)
	}
	if state.Config().Channels.SingleEntry.ProtocolRoutes["openai_compatible"] != initial.ProtocolRoutes["openai_compatible"] {
		t.Fatalf("expected runtime state to reflect rollback, got %#v", state.Config().Channels.SingleEntry.ProtocolRoutes)
	}
}

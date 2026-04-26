package runner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"indie/internal/policy"
	"indie/internal/runtimeconfig"
)

func TestLoadEffectivePolicySnapshotPrefersRuntimeDocument(t *testing.T) {
	tmp := t.TempDir()
	policyRaw := mustReadDefaultPolicy(t)
	policyPath := filepath.Join(tmp, "policy.default.yaml")
	if err := os.WriteFile(policyPath, policyRaw, 0o600); err != nil {
		t.Fatalf("write policy file: %v", err)
	}
	_, cfg, _ := writeTestRuntimeConfig(t, tmp, policyPath)

	store, err := runtimeconfig.NewStore(filepath.Join(tmp, "runtime.db"))
	if err != nil {
		t.Fatalf("new runtime store: %v", err)
	}
	defer store.Close()

	merged, err := policy.MergeDraftIntoPolicy(policyRaw, testSuggestionDraftYAML, "SEC-004")
	if err != nil {
		t.Fatalf("merge draft into policy: %v", err)
	}
	if err := savePolicyRuntimeSnapshot(store, string(merged)); err != nil {
		t.Fatalf("save runtime policy snapshot: %v", err)
	}

	effective, source, fromStore, err := loadEffectivePolicySnapshot(cfg, store)
	if err != nil {
		t.Fatalf("load effective policy snapshot: %v", err)
	}
	if !fromStore {
		t.Fatal("expected runtime policy document to override file policy")
	}
	if source != policyRuntimeVersionPath {
		t.Fatalf("expected runtime policy source %q, got %q", policyRuntimeVersionPath, source)
	}
	if !strings.Contains(string(effective), "SUG-TEST-1") {
		t.Fatalf("expected effective policy snapshot to come from runtime document, got:\n%s", string(effective))
	}
	versionPath, err := currentPolicyVersionPath(cfg, store, filepath.Join(tmp, "indie.yaml"))
	if err != nil {
		t.Fatalf("current policy version path: %v", err)
	}
	if versionPath != policyRuntimeVersionPath {
		t.Fatalf("expected policy version path %q, got %q", policyRuntimeVersionPath, versionPath)
	}
	_, engineSource, err := newPolicyEngineWithStore(cfg, store)
	if err != nil {
		t.Fatalf("new policy engine with runtime store: %v", err)
	}
	if engineSource != policyRuntimeVersionPath {
		t.Fatalf("expected engine source %q, got %q", policyRuntimeVersionPath, engineSource)
	}
}

func TestCurrentPolicyVersionPathUsesRelativeStoragePath(t *testing.T) {
	tmp := t.TempDir()
	policyRaw := mustReadDefaultPolicy(t)
	policyPath := filepath.Join(tmp, "policy.default.yaml")
	if err := os.WriteFile(policyPath, policyRaw, 0o600); err != nil {
		t.Fatalf("write policy file: %v", err)
	}
	configPath, cfg, _ := writeTestRuntimeConfig(t, tmp, policyPath)

	store, err := runtimeconfig.NewStore(filepath.Join(tmp, "runtime.db"))
	if err != nil {
		t.Fatalf("new runtime store: %v", err)
	}
	defer store.Close()

	versionPath, err := currentPolicyVersionPath(cfg, store, configPath)
	if err != nil {
		t.Fatalf("current policy version path: %v", err)
	}
	if versionPath != "policy.default.yaml" {
		t.Fatalf("expected relative policy version path, got %q", versionPath)
	}
}

func TestRollbackRuntimePolicyDocumentRestoresSnapshot(t *testing.T) {
	tmp := t.TempDir()
	policyRaw := mustReadDefaultPolicy(t)
	policyPath := filepath.Join(tmp, "policy.default.yaml")
	if err := os.WriteFile(policyPath, policyRaw, 0o600); err != nil {
		t.Fatalf("write policy file: %v", err)
	}
	configPath, _, state := writeTestRuntimeConfig(t, tmp, policyPath)

	store, err := runtimeconfig.NewStore(filepath.Join(tmp, "runtime.db"))
	if err != nil {
		t.Fatalf("new runtime store: %v", err)
	}
	defer store.Close()

	if err := savePolicyRuntimeSnapshot(store, string(policyRaw)); err != nil {
		t.Fatalf("save initial runtime policy snapshot: %v", err)
	}
	initialVersion, err := recordRuntimeVersion(store, runtimeconfig.ScopePolicy, policyRuntimeVersionPath, "startup", "initial runtime policy snapshot", nil, nil, nil, 0)
	if err != nil {
		t.Fatalf("record initial runtime policy version: %v", err)
	}

	merged, err := policy.MergeDraftIntoPolicy(policyRaw, testSuggestionDraftYAML, "SEC-004")
	if err != nil {
		t.Fatalf("merge draft into policy: %v", err)
	}
	if err := savePolicyRuntimeSnapshot(store, string(merged)); err != nil {
		t.Fatalf("save merged runtime policy snapshot: %v", err)
	}
	if _, err := reloadRuntimeConfigFromPath("test_reload", configPath, store, state, nil, nil, nil, nil, nil, nil); err != nil {
		t.Fatalf("reload config with runtime policy: %v", err)
	}

	current, ok, err := loadPolicyRuntimeSnapshot(store)
	if err != nil {
		t.Fatalf("load current runtime policy snapshot: %v", err)
	}
	if !ok || !strings.Contains(current, "SUG-TEST-1") {
		t.Fatalf("expected merged runtime policy snapshot, got %#v", current)
	}
	rollback, err := rollbackRuntimeVersion(store, initialVersion.ID, configPath, state, nil, nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatalf("rollback runtime policy version: %v", err)
	}
	if restoredID, ok := rollback["active_version_id"].(int64); !ok || restoredID == 0 {
		t.Fatalf("expected active_version_id after rollback, got %#v", rollback)
	}
	restored, ok, err := loadPolicyRuntimeSnapshot(store)
	if err != nil {
		t.Fatalf("load restored runtime policy snapshot: %v", err)
	}
	if !ok || strings.TrimSpace(restored) != strings.TrimSpace(string(policyRaw)) {
		t.Fatalf("expected rollback to restore original runtime policy snapshot")
	}
	fileAfter, err := os.ReadFile(policyPath)
	if err != nil {
		t.Fatalf("read fallback policy file: %v", err)
	}
	if strings.TrimSpace(string(fileAfter)) != strings.TrimSpace(string(policyRaw)) {
		t.Fatalf("expected rollback to leave fallback policy file unchanged")
	}
}

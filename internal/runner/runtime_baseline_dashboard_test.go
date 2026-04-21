package runner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"indie/internal/config"
	"indie/internal/runtimeconfig"
)

func TestBuildDashboardRuntimeBaselinePayloadUsesCurrentStoreDocuments(t *testing.T) {
	tempDir := t.TempDir()
	policyPath := filepath.Join(tempDir, "policy.default.yaml")
	if err := os.WriteFile(policyPath, mustReadDefaultPolicy(t), 0o600); err != nil {
		t.Fatalf("write policy fixture: %v", err)
	}
	store, err := runtimeconfig.NewStore(filepath.Join(tempDir, "runtime.db"))
	if err != nil {
		t.Fatalf("open runtime store: %v", err)
	}
	defer store.Close()

	currentDashboard := map[string]any{
		"mode":             "observation",
		"semantic.enabled": false,
	}
	if err := saveRuntimeSettingsSnapshot(store, currentDashboard); err != nil {
		t.Fatalf("save runtime settings snapshot: %v", err)
	}
	currentSingleEntry := singleEntryRuntimeSnapshot{
		Enabled:      true,
		MaxBodyBytes: 4 << 20,
		ProtocolRoutes: map[string]string{
			"openai_compatible": "https://openai.example.com/v1",
			"default":           "https://default.example.com/v1",
		},
		ProviderAliases: map[string]string{"codex": "openai"},
	}
	if err := saveSingleEntryRuntimeSnapshot(store, currentSingleEntry); err != nil {
		t.Fatalf("save single-entry runtime snapshot: %v", err)
	}
	currentUpstream := config.UpstreamGovernanceConfig{
		Enabled:        true,
		DefaultProfile: "openai-default",
		Profiles: []config.UpstreamProfileConfig{{
			ID:       "openai-default",
			BaseURL:  "https://openai.example.com/v1",
			Provider: "openai",
			Enabled:  true,
		}},
		Routes: []config.UpstreamRouteConfig{{
			ID:        "key-default",
			APIKey:    "sk-test",
			ProfileID: "openai-default",
		}},
	}
	if err := saveUpstreamGovernanceSnapshot(store, currentUpstream); err != nil {
		t.Fatalf("save upstream governance snapshot: %v", err)
	}
	currentTransparent := transparentInterceptionRuntimeSnapshot{
		Enabled:        true,
		PlatformMode:   "auto",
		FailOpenPolicy: "bypass",
		TargetHosts:    []string{"api.openai.com", "api.anthropic.com"},
	}
	if err := saveTransparentInterceptionSnapshot(store, currentTransparent); err != nil {
		t.Fatalf("save transparent interception snapshot: %v", err)
	}
	if err := savePolicyRuntimeSnapshot(store, string(mustReadDefaultPolicy(t))); err != nil {
		t.Fatalf("save runtime policy snapshot: %v", err)
	}
	if _, err := recordRuntimeVersion(store, runtimeconfig.ScopeConfig, dashboardRuntimeVersionPath, "test", "dashboard snapshot", dashboardRuntimeSettingKeys, nil, nil, 0); err != nil {
		t.Fatalf("record dashboard runtime version: %v", err)
	}
	if _, err := recordRuntimeVersion(store, runtimeconfig.ScopeConfig, singleEntryRuntimeVersionPath, "test", "single-entry snapshot", singleEntryRuntimeSettingKeys, nil, nil, 0); err != nil {
		t.Fatalf("record single-entry runtime version: %v", err)
	}
	if _, err := recordRuntimeVersion(store, runtimeconfig.ScopeConfig, upstreamGovernanceVersionPath, "test", "upstream governance snapshot", upstreamGovernanceChangedFields, nil, nil, 0); err != nil {
		t.Fatalf("record upstream governance runtime version: %v", err)
	}
	if _, err := recordRuntimeVersion(store, runtimeconfig.ScopeConfig, transparentInterceptionVersionPath, "test", "transparent interception snapshot", transparentInterceptionChangedFields, nil, nil, 0); err != nil {
		t.Fatalf("record transparent interception runtime version: %v", err)
	}
	if _, err := recordRuntimeVersion(store, runtimeconfig.ScopePolicy, policyRuntimeVersionPath, "test", "policy snapshot", policyVersionChangedFields(policyRuntimeVersionPath), nil, nil, 0); err != nil {
		t.Fatalf("record policy runtime version: %v", err)
	}

	cfg := config.Default()
	cfg.PolicyFile = policyPath
	payload, err := buildDashboardRuntimeBaselinePayload(cfg, store)
	if err != nil {
		t.Fatalf("build runtime baseline payload: %v", err)
	}
	current, ok := payload["current"].(map[string]any)
	if !ok {
		t.Fatalf("expected current section, got %#v", payload)
	}
	docs, ok := current["documents"].(map[string]any)
	if !ok {
		t.Fatalf("expected documents map, got %#v", current)
	}
	dashboardDoc, ok := docs[dashboardRuntimeDocumentKey].(map[string]any)
	if !ok {
		t.Fatalf("expected dashboard runtime document map, got %#v", docs[dashboardRuntimeDocumentKey])
	}
	if got := dashboardDoc["mode"]; got != "observation" {
		t.Fatalf("expected current dashboard mode observation, got %#v", got)
	}
	singleDoc, ok := docs[singleEntryRuntimeDocumentKey].(map[string]any)
	if !ok {
		t.Fatalf("expected single-entry runtime document map, got %#v", docs[singleEntryRuntimeDocumentKey])
	}
	if got := singleDoc["enabled"]; got != true {
		t.Fatalf("expected single-entry enabled=true, got %#v", got)
	}
	upstreamDoc, ok := docs[upstreamGovernanceDocumentKey].(map[string]any)
	if !ok {
		t.Fatalf("expected upstream governance runtime document map, got %#v", docs[upstreamGovernanceDocumentKey])
	}
	if got := upstreamDoc["enabled"]; got != true {
		t.Fatalf("expected upstream governance enabled=true, got %#v", got)
	}
	transparentDoc, ok := docs[transparentInterceptionDocumentKey].(map[string]any)
	if !ok {
		t.Fatalf("expected transparent interception runtime document map, got %#v", docs[transparentInterceptionDocumentKey])
	}
	if got := transparentDoc["enabled"]; got != true {
		t.Fatalf("expected transparent interception enabled=true, got %#v", got)
	}
	sqlMap, ok := current["sql"].(map[string]any)
	if !ok {
		t.Fatalf("expected sql map, got %#v", current["sql"])
	}
	bundle, _ := sqlMap["bundle"].(string)
	if !strings.Contains(bundle, "CREATE TABLE IF NOT EXISTS runtime_documents") {
		t.Fatalf("expected bundle SQL to include schema, got %q", bundle)
	}
	if !strings.Contains(bundle, "dashboard.runtime_settings") || !strings.Contains(bundle, "policy.active") || !strings.Contains(bundle, upstreamGovernanceDocumentKey) || !strings.Contains(bundle, transparentInterceptionDocumentKey) {
		t.Fatalf("expected bundle SQL to include runtime and policy seeds, got %q", bundle)
	}
	versions, ok := current["versions"].(map[string]any)
	if !ok || len(versions) != 5 {
		t.Fatalf("expected runtime version metadata for 5 documents, got %#v", current["versions"])
	}
	documentSources, ok := current["document_sources"].(map[string]any)
	if !ok {
		t.Fatalf("expected document_sources, got %#v", current["document_sources"])
	}
	if got := documentSources[policyRuntimeDocumentKey]; got != policyRuntimeDocumentKey {
		t.Fatalf("expected current policy source %q, got %#v", policyRuntimeDocumentKey, got)
	}
	defaults, ok := payload["defaults"].(map[string]any)
	if !ok {
		t.Fatalf("expected defaults section, got %#v", payload)
	}
	artifactPaths, ok := defaults["artifact_paths"].(map[string]any)
	if !ok {
		t.Fatalf("expected artifact_paths, got %#v", defaults["artifact_paths"])
	}
	if got := artifactPaths["runtime_seed_sql"]; got != "deploy/postgres/05_runtime_defaults_seed.sql" {
		t.Fatalf("unexpected runtime seed artifact path: %#v", got)
	}
}

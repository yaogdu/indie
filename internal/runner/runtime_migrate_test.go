package runner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"indie/internal/runtimeconfig"
)

func TestMigrateRuntimeSettingsToDBStripsYAMLAndPreservesEffectiveConfig(t *testing.T) {
	tmp := t.TempDir()
	policyPath := filepath.Join(tmp, "policy.default.yaml")
	if err := os.WriteFile(policyPath, mustReadDefaultPolicy(t), 0o600); err != nil {
		t.Fatalf("write policy file: %v", err)
	}
	configPath, _, _ := writeTestRuntimeConfig(t, tmp, policyPath)
	enableSingleEntryBootstrap(t, configPath)
	cfg, err := loadConfigForWrite(configPath)
	if err != nil {
		t.Fatalf("load config for migration setup: %v", err)
	}
	cfg.Mode = "observation"
	cfg.Approval.TimeoutSeconds = 321
	cfg.Semantic.QueueSize = 77
	cfg.Channels.LHTTP.Enabled = true
	cfg.Channels.SingleEntry.Enabled = true
	cfg.Channels.SingleEntry.ProtocolRoutes = map[string]string{
		"openai_compatible": "https://openai-a.example.com/v1",
		"default":           "https://openai-a.example.com/v1",
	}
	cfg.Channels.SingleEntry.ProviderAliases = map[string]string{"codex": "openai"}
	cfg.Channels.SingleEntry.ModelAliases = map[string]string{"gpt-5": "openai"}
	if err := writeConfigAtomic(configPath, cfg); err != nil {
		t.Fatalf("write config for migration setup: %v", err)
	}

	result, err := MigrateRuntimeSettingsToDB(configPath, true)
	if err != nil {
		t.Fatalf("migrate runtime settings to db: %v", err)
	}
	if len(result.Documents) != 2 {
		t.Fatalf("expected 2 runtime documents, got %#v", result)
	}
	if len(result.StrippedFields) == 0 {
		t.Fatal("expected stripped yaml fields to be reported")
	}

	store, err := runtimeconfig.NewStore(result.SQLitePath)
	if err != nil {
		t.Fatalf("open runtime config store: %v", err)
	}
	defer store.Close()
	generic, ok, err := loadRuntimeSettingsSnapshot(store)
	if err != nil {
		t.Fatalf("load generic runtime snapshot: %v", err)
	}
	if !ok || generic["mode"] != "observation" {
		t.Fatalf("expected generic runtime snapshot to be stored, got %#v", generic)
	}
	singleEntry, ok, err := loadSingleEntryRuntimeSnapshot(store)
	if err != nil {
		t.Fatalf("load single-entry runtime snapshot: %v", err)
	}
	if !ok || singleEntry.ProtocolRoutes["openai_compatible"] != "https://openai-a.example.com/v1" {
		t.Fatalf("expected single-entry runtime snapshot to be stored, got %#v", singleEntry)
	}

	raw, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("read stripped config: %v", err)
	}
	for _, path := range []string{
		"mode",
		"approval.timeout_seconds",
		"semantic.queue_size",
		"channels.l_http.enabled",
		"channels.single_entry.enabled",
		"channels.single_entry.protocol_routes.openai_compatible",
		"channels.single_entry.provider_aliases",
		"channels.single_entry.model_aliases",
	} {
		if yamlPathExists(t, raw, path) {
			t.Fatalf("expected yaml path %q to be stripped, got:\n%s", path, string(raw))
		}
	}
	if !strings.Contains(string(raw), "listen: 127.0.0.1:17780") {
		t.Fatalf("expected non-migrated l_http bootstrap settings to remain, got:\n%s", string(raw))
	}

	effective, _, err := loadConfigWithRuntimeOverlay(configPath, "", store)
	if err != nil {
		t.Fatalf("load stripped config with runtime overlay: %v", err)
	}
	if effective.Mode != "observation" || effective.Approval.TimeoutSeconds != 321 || effective.Semantic.QueueSize != 77 || !effective.Channels.SingleEntry.Enabled {
		t.Fatalf("expected effective config to come from runtime db after strip, got %#v", effective)
	}
	if effective.Channels.SingleEntry.ProtocolRoutes["openai_compatible"] != "https://openai-a.example.com/v1" {
		t.Fatalf("expected single-entry route from runtime db after strip, got %#v", effective.Channels.SingleEntry.ProtocolRoutes)
	}
}

func yamlPathExists(t *testing.T, raw []byte, path string) bool {
	t.Helper()
	var doc yaml.Node
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("parse yaml node: %v", err)
	}
	if len(doc.Content) == 0 {
		return false
	}
	node := doc.Content[0]
	parts := strings.Split(path, ".")
	for _, part := range parts {
		if node == nil || node.Kind != yaml.MappingNode {
			return false
		}
		found := false
		for i := 0; i+1 < len(node.Content); i += 2 {
			if node.Content[i].Value == part {
				node = node.Content[i+1]
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

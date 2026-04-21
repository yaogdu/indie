package runner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"indie/internal/config"
	"indie/internal/runtimeconfig"
)

func TestMigrateRuntimeSettingsToDBStripsYAMLAndPreservesEffectiveConfig(t *testing.T) {
	tmp := t.TempDir()
	policyPath := filepath.Join(tmp, "policy.default.yaml")
	policyRaw := mustReadDefaultPolicy(t)
	if err := os.WriteFile(policyPath, policyRaw, 0o600); err != nil {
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
	cfg.Channels.SingleEntry.ProtocolRoutes = map[string]string{}
	cfg.Routing.UpstreamGovernance = config.UpstreamGovernanceConfig{
		Enabled:        true,
		DefaultProfile: "openai-default",
		Profiles: []config.UpstreamProfileConfig{{
			ID:       "openai-default",
			BaseURL:  "https://openai-a.example.com/v1",
			Provider: "openai",
			Enabled:  true,
		}},
		Routes: []config.UpstreamRouteConfig{{
			ID:        "codex-gpt5",
			APIKey:    "sk-team-a",
			Model:     "gpt-5",
			ProfileID: "openai-default",
		}},
	}
	if err := writeConfigAtomic(configPath, cfg); err != nil {
		t.Fatalf("write config for migration setup: %v", err)
	}

	result, err := MigrateRuntimeSettingsToDB(configPath, true)
	if err != nil {
		t.Fatalf("migrate runtime settings to db: %v", err)
	}
	if len(result.Documents) != 5 {
		t.Fatalf("expected 5 runtime documents, got %#v", result)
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
	upstream, ok, err := loadUpstreamGovernanceSnapshot(store)
	if err != nil {
		t.Fatalf("load upstream governance snapshot: %v", err)
	}
	if !ok || !upstream.Enabled || upstream.DefaultProfile != "openai-default" {
		t.Fatalf("expected upstream governance snapshot to be stored, got %#v", upstream)
	}
	transparent, ok, err := loadTransparentInterceptionSnapshot(store)
	if err != nil {
		t.Fatalf("load transparent interception snapshot: %v", err)
	}
	if !ok || transparent.FailOpenPolicy != "bypass" {
		t.Fatalf("expected transparent interception snapshot to be stored, got %#v", transparent)
	}
	policySnapshot, ok, err := loadPolicyRuntimeSnapshot(store)
	if err != nil {
		t.Fatalf("load policy runtime snapshot: %v", err)
	}
	if !ok || strings.TrimSpace(policySnapshot) != strings.TrimSpace(string(policyRaw)) {
		t.Fatalf("expected policy runtime snapshot to be stored, got %#v", policySnapshot)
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
		"routing.upstream_governance",
	} {
		if yamlPathExists(t, raw, path) {
			t.Fatalf("expected yaml path %q to be stripped, got:\n%s", path, string(raw))
		}
	}
	if !strings.Contains(string(raw), "listen: 127.0.0.1:17780") {
		t.Fatalf("expected non-migrated l_http bootstrap settings to remain, got:\n%s", string(raw))
	}
	if !strings.Contains(string(raw), "policy_file:") {
		t.Fatalf("expected policy_file bootstrap fallback to remain in yaml, got:\n%s", string(raw))
	}

	effective, _, err := loadConfigWithRuntimeOverlay(configPath, "", store)
	if err != nil {
		t.Fatalf("load stripped config with runtime overlay: %v", err)
	}
	if effective.Mode != "observation" || effective.Approval.TimeoutSeconds != 321 || effective.Semantic.QueueSize != 77 || !effective.Channels.SingleEntry.Enabled {
		t.Fatalf("expected effective config to come from runtime db after strip, got %#v", effective)
	}
	if !effective.Routing.UpstreamGovernance.Enabled || effective.Routing.UpstreamGovernance.DefaultProfile != "openai-default" {
		t.Fatalf("expected upstream governance to come from runtime db after strip, got %#v", effective.Routing.UpstreamGovernance)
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

package runner

import (
	"os"
	"path/filepath"
	"testing"

	"indie/internal/config"
	"indie/internal/runtimeconfig"
)

func TestResolveGovernedSingleEntryUpstreamPrefersAPIKeyAndModel(t *testing.T) {
	cfg := config.Default()
	cfg.Channels.LHTTP.Enabled = true
	cfg.Channels.SingleEntry.Enabled = true
	cfg.Channels.SingleEntry.ProtocolRoutes = map[string]string{}
	cfg.Routing.UpstreamGovernance = config.UpstreamGovernanceConfig{
		Enabled:        true,
		DefaultProfile: "global-default",
		Profiles: []config.UpstreamProfileConfig{
			{ID: "global-default", BaseURL: "https://default.example.com/v1", Provider: "openai", Enabled: true},
			{ID: "team-a-gpt5", BaseURL: "https://team-a.example.com/v1", Provider: "openai", Enabled: true},
			{ID: "team-a-default", BaseURL: "https://team-a-default.example.com/v1", Provider: "openai", Enabled: true},
		},
		Routes: []config.UpstreamRouteConfig{
			{ID: "team-a-default", APIKey: "sk-team-a", ProfileID: "team-a-default"},
			{ID: "team-a-gpt5", APIKey: "sk-team-a", Model: "gpt-5", ProfileID: "team-a-gpt5"},
		},
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("validate cfg: %v", err)
	}

	selected, err := resolveGovernedSingleEntryUpstream(cfg, "sk-team-a", "gpt-5")
	if err != nil {
		t.Fatalf("resolve governed upstream: %v", err)
	}
	if got := selected.ProfileID; got != "team-a-gpt5" {
		t.Fatalf("expected model-specific profile, got %q", got)
	}
	if got := selected.Source; got != "api_key_model_exact" {
		t.Fatalf("expected api_key_model_exact source, got %q", got)
	}

	selected, err = resolveGovernedSingleEntryUpstream(cfg, "sk-team-a", "gpt-4.1")
	if err != nil {
		t.Fatalf("resolve governed upstream api_key default: %v", err)
	}
	if got := selected.ProfileID; got != "team-a-default" {
		t.Fatalf("expected api_key default profile, got %q", got)
	}
	if got := selected.Source; got != "api_key_default" {
		t.Fatalf("expected api_key_default source, got %q", got)
	}

	selected, err = resolveGovernedSingleEntryUpstream(cfg, "", "gpt-5")
	if err != nil {
		t.Fatalf("resolve governed upstream global default: %v", err)
	}
	if got := selected.ProfileID; got != "global-default" {
		t.Fatalf("expected global default profile, got %q", got)
	}
}

func TestLoadConfigWithRuntimeOverlayAppliesUpstreamGovernanceSnapshot(t *testing.T) {
	tmp := t.TempDir()
	policyPath := filepath.Join(tmp, "policy.default.yaml")
	if err := os.WriteFile(policyPath, mustReadDefaultPolicy(t), 0o600); err != nil {
		t.Fatalf("write policy file: %v", err)
	}
	configPath, _, _ := writeTestRuntimeConfig(t, tmp, policyPath)
	enableSingleEntryBootstrap(t, configPath)
	cfg, err := loadConfigForWrite(configPath)
	if err != nil {
		t.Fatalf("load config for write: %v", err)
	}
	cfg.Channels.SingleEntry.Enabled = true
	cfg.Channels.SingleEntry.ProtocolRoutes = map[string]string{}
	if err := writeConfigAtomic(configPath, cfg); err != nil {
		t.Fatalf("write config: %v", err)
	}
	store, err := runtimeconfig.NewStore(filepath.Join(tmp, "runtime.db"))
	if err != nil {
		t.Fatalf("new runtime store: %v", err)
	}
	defer store.Close()
	if err := saveUpstreamGovernanceSnapshot(store, config.UpstreamGovernanceConfig{
		Enabled:        true,
		DefaultProfile: "governed-default",
		Profiles: []config.UpstreamProfileConfig{{
			ID:       "governed-default",
			BaseURL:  "https://governed.example.com/v1",
			Provider: "openai",
			Enabled:  true,
		}},
	}); err != nil {
		t.Fatalf("save upstream governance snapshot: %v", err)
	}

	effective, _, err := loadConfigWithRuntimeOverlay(configPath, "", store)
	if err != nil {
		t.Fatalf("load config with runtime overlay: %v", err)
	}
	if !effective.Routing.UpstreamGovernance.Enabled {
		t.Fatalf("expected upstream governance enabled in effective config, got %#v", effective.Routing.UpstreamGovernance)
	}
	if got := effective.Routing.UpstreamGovernance.DefaultProfile; got != "governed-default" {
		t.Fatalf("expected upstream default profile, got %q", got)
	}
}

func TestResolveGovernedSingleEntryUpstreamAPIKeyMissDoesNotFallbackToGlobalDefault(t *testing.T) {
	cfg := config.Default()
	cfg.Channels.LHTTP.Enabled = true
	cfg.Channels.SingleEntry.Enabled = true
	cfg.Channels.SingleEntry.ProtocolRoutes = map[string]string{}
	cfg.Routing.UpstreamGovernance = config.UpstreamGovernanceConfig{
		Enabled:        true,
		DefaultProfile: "global-default",
		Profiles: []config.UpstreamProfileConfig{
			{ID: "global-default", BaseURL: "https://default.example.com/v1", Provider: "openai", Enabled: true},
			{ID: "team-b-gpt5", BaseURL: "https://team-b.example.com/v1", Provider: "openai", Enabled: true},
		},
		Routes: []config.UpstreamRouteConfig{
			{ID: "team-b-gpt5", APIKey: "sk-team-b", Model: "gpt-5", ProfileID: "team-b-gpt5"},
		},
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("validate cfg: %v", err)
	}

	_, err := resolveGovernedSingleEntryUpstream(cfg, "sk-team-a", "gpt-5")
	if err == nil {
		t.Fatal("expected api key miss to fail")
	}
	if got := err.Error(); got != `no upstream route matched api_key="sk-team-a"` {
		t.Fatalf("expected api key miss error, got %q", got)
	}
}

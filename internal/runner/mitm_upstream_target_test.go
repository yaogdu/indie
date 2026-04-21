package runner

import (
	"testing"

	"indie/internal/config"
)

func TestResolveMITMUpstreamTargetUsesGovernedProfile(t *testing.T) {
	cfg := config.Default()
	cfg.Channels.LHTTP.Enabled = true
	cfg.Channels.SingleEntry.Enabled = true
	cfg.Channels.SingleEntry.ProtocolRoutes = map[string]string{}
	cfg.Routing.UpstreamGovernance = config.UpstreamGovernanceConfig{
		Enabled:        true,
		DefaultProfile: "global-default",
		Profiles: []config.UpstreamProfileConfig{
			{ID: "global-default", BaseURL: "https://default.example.com/v1", Provider: "openai", Enabled: true},
			{ID: "team-a-gpt5", BaseURL: "https://team-a.example.com/root", Provider: "openai", Enabled: true},
		},
		Routes: []config.UpstreamRouteConfig{
			{ID: "team-a-gpt5", APIKey: "sk-team-a", Model: "gpt-5", ProfileID: "team-a-gpt5"},
		},
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("validate cfg: %v", err)
	}

	target, err := resolveMITMUpstreamTarget(cfg, "api.openai.com", "443", "sk-team-a", "gpt-5", "/v1/responses", "stream=true")
	if err != nil {
		t.Fatalf("resolve mitm upstream target: %v", err)
	}
	if got := target.Addr; got != "team-a.example.com:443" {
		t.Fatalf("expected governed addr, got %q", got)
	}
	if got := target.ServerName; got != "team-a.example.com" {
		t.Fatalf("expected governed server name, got %q", got)
	}
	if got := target.URL.String(); got != "https://team-a.example.com/root/v1/responses?stream=true" {
		t.Fatalf("unexpected governed url %q", got)
	}
	if got := target.ProfileID; got != "team-a-gpt5" {
		t.Fatalf("expected governed profile id, got %q", got)
	}
	if got := target.Provider; got != "openai" {
		t.Fatalf("expected governed provider, got %q", got)
	}
	if got := target.Source; got != "api_key_model_exact" {
		t.Fatalf("expected governed source, got %q", got)
	}
	if got := target.RouteID; got != "team-a-gpt5" {
		t.Fatalf("expected route id, got %q", got)
	}
}

func TestResolveMITMUpstreamTargetFallsBackToConnectTarget(t *testing.T) {
	cfg := config.Default()

	target, err := resolveMITMUpstreamTarget(cfg, "api.openai.com", "", "", "", "/v1/responses", "")
	if err != nil {
		t.Fatalf("resolve mitm upstream fallback: %v", err)
	}
	if got := target.Addr; got != "api.openai.com:443" {
		t.Fatalf("expected connect target addr, got %q", got)
	}
	if got := target.ServerName; got != "api.openai.com" {
		t.Fatalf("expected connect target server name, got %q", got)
	}
	if got := target.URL.String(); got != "https://api.openai.com:443/v1/responses" {
		t.Fatalf("unexpected fallback url %q", got)
	}
	if got := target.Source; got != "connect_target" {
		t.Fatalf("expected connect_target source, got %q", got)
	}
}

func TestResolveMITMUpstreamTargetRejectsNonHTTPSGovernedBaseURL(t *testing.T) {
	cfg := config.Default()
	cfg.Routing.UpstreamGovernance = config.UpstreamGovernanceConfig{
		Enabled: true,
		Profiles: []config.UpstreamProfileConfig{
			{ID: "plain-http", BaseURL: "http://plain.example.com/v1", Provider: "openai", Enabled: true},
		},
		Routes: []config.UpstreamRouteConfig{
			{ID: "plain-http", APIKey: "sk-http", Model: "gpt-5", ProfileID: "plain-http"},
		},
	}

	_, err := resolveMITMUpstreamTarget(cfg, "api.openai.com", "443", "sk-http", "gpt-5", "/v1/responses", "")
	if err == nil || err.Error() != "governed MITM upstream must use https" {
		t.Fatalf("expected non-https governed upstream rejection, got %v", err)
	}
}

func TestResolveMITMUpstreamTargetUsesGovernedDefaultProfileWithoutAPIKey(t *testing.T) {
	cfg := config.Default()
	cfg.Channels.LHTTP.Enabled = true
	cfg.Channels.SingleEntry.Enabled = true
	cfg.Channels.SingleEntry.ProtocolRoutes = map[string]string{}
	cfg.Routing.UpstreamGovernance = config.UpstreamGovernanceConfig{
		Enabled:        true,
		DefaultProfile: "global-default",
		Profiles: []config.UpstreamProfileConfig{
			{ID: "global-default", BaseURL: "https://default.example.com/v1", Provider: "openai", Enabled: true},
		},
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("validate cfg: %v", err)
	}

	target, err := resolveMITMUpstreamTarget(cfg, "api.openai.com", "443", "", "gpt-5", "/v1/responses", "")
	if err != nil {
		t.Fatalf("resolve mitm governed default target: %v", err)
	}
	if got := target.Addr; got != "default.example.com:443" {
		t.Fatalf("expected governed default addr, got %q", got)
	}
	if got := target.Source; got != "global_default_profile" {
		t.Fatalf("expected global_default_profile source, got %q", got)
	}
	if got := target.ProfileID; got != "global-default" {
		t.Fatalf("expected global default profile id, got %q", got)
	}
}

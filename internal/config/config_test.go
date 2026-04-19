package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestValidateApprovalTimeoutZeroAllowed(t *testing.T) {
	cfg := Default()
	cfg.Approval.TimeoutSeconds = 0
	if err := cfg.Validate(); err != nil {
		t.Fatalf("expected timeout_seconds=0 to be valid, got err=%v", err)
	}
}

func TestValidateApprovalTimeoutNegativeRejected(t *testing.T) {
	cfg := Default()
	cfg.Approval.TimeoutSeconds = -1
	err := cfg.Validate()
	if err == nil {
		t.Fatalf("expected timeout_seconds=-1 to be rejected")
	}
	if !strings.Contains(err.Error(), ">= 0") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestValidateProtocolAutoAllowed(t *testing.T) {
	cfg := Default()
	cfg.Protocol = "auto"
	if err := cfg.Validate(); err != nil {
		t.Fatalf("expected protocol auto to be valid, got err=%v", err)
	}
}

func TestDefaultGatewayBodyLimits(t *testing.T) {
	cfg := Default()
	if got := cfg.Channels.LHTTP.MaxBodyBytes; got != 8<<20 {
		t.Fatalf("expected default l_http max_body_bytes=8MiB, got %d", got)
	}
	if got := cfg.Channels.SingleEntry.MaxBodyBytes; got != 8<<20 {
		t.Fatalf("expected default single_entry max_body_bytes=8MiB, got %d", got)
	}
	if got := cfg.Channels.CHTTPS.MaxBodyBytes; got != 2<<20 {
		t.Fatalf("expected default c_https max_body_bytes=2MiB, got %d", got)
	}
}

func TestDefaultChannelFlags(t *testing.T) {
	cfg := Default()
	if !cfg.ChannelEnabled("L-IPC") {
		t.Fatalf("expected L-IPC channel to be enabled by default")
	}
	if cfg.ChannelEnabled("L-HTTP") {
		t.Fatalf("expected L-HTTP channel to be disabled by default")
	}
	if cfg.ChannelEnabled("C-HTTPS") {
		t.Fatalf("expected C-HTTPS channel to be disabled by default")
	}
	if cfg.ChannelEnabled("HOST-GUARD") {
		t.Fatalf("expected HOST-GUARD channel to be disabled by default")
	}
}

func TestChannelFailStrategyFallbackToGlobal(t *testing.T) {
	cfg := Default()
	cfg.FailStrategy = "fail_open"
	cfg.Channels.LHTTP.FailStrategy = ""
	if got := cfg.ChannelFailStrategy("L-HTTP"); got != "fail_open" {
		t.Fatalf("expected fallback fail strategy fail_open, got %q", got)
	}
}

func TestChannelFailStrategyValidation(t *testing.T) {
	cfg := Default()
	cfg.Channels.LHTTP.FailStrategy = "invalid"
	err := cfg.Validate()
	if err == nil {
		t.Fatalf("expected invalid channel fail strategy to fail validation")
	}
	if !strings.Contains(err.Error(), "channels.l_http.fail_strategy") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestCHTTPSCAValidationWhenEnabled(t *testing.T) {
	cfg := Default()
	cfg.Channels.CHTTPS.Enabled = true
	cfg.Channels.CHTTPS.CACertPath = ""
	err := cfg.Validate()
	if err == nil {
		t.Fatalf("expected c_https enabled without ca_cert_path to fail")
	}
	if !strings.Contains(err.Error(), "channels.c_https.ca_cert_path") {
		t.Fatalf("unexpected error: %v", err)
	}

	cfg = Default()
	cfg.Channels.CHTTPS.Enabled = true
	cfg.Channels.CHTTPS.CAKeyPath = ""
	err = cfg.Validate()
	if err == nil {
		t.Fatalf("expected c_https enabled without ca_key_path to fail")
	}
	if !strings.Contains(err.Error(), "channels.c_https.ca_key_path") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestChannelMaxBodyValidationWhenEnabled(t *testing.T) {
	cfg := Default()
	cfg.Channels.LHTTP.Enabled = true
	cfg.Channels.LHTTP.MaxBodyBytes = 0
	err := cfg.Validate()
	if err == nil {
		t.Fatalf("expected l_http enabled without max_body_bytes to fail")
	}
	if !strings.Contains(err.Error(), "channels.l_http.max_body_bytes") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestMITMFlagOnlySupportedForCHTTPS(t *testing.T) {
	cfg := Default()
	cfg.Channels.LHTTP.MITMEnabled = true
	err := cfg.Validate()
	if err == nil {
		t.Fatalf("expected l_http.mitm_enabled to fail validation")
	}
	if !strings.Contains(err.Error(), "channels.l_http.mitm_enabled") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestHostGuardValidationWhenEnabled(t *testing.T) {
	cfg := Default()
	cfg.HostGuard.Enabled = true
	cfg.HostGuard.Listen = ""
	err := cfg.Validate()
	if err == nil {
		t.Fatalf("expected host_guard enabled without listen to fail")
	}
	if !strings.Contains(err.Error(), "host_guard.listen") {
		t.Fatalf("unexpected error: %v", err)
	}

	cfg = Default()
	cfg.HostGuard.Enabled = true
	cfg.HostGuard.Mode = "invalid"
	err = cfg.Validate()
	if err == nil {
		t.Fatalf("expected invalid host_guard.mode to fail")
	}
	if !strings.Contains(err.Error(), "host_guard.mode") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestEnterpriseValidationRequiresControlPlaneURL(t *testing.T) {
	cfg := Default()
	cfg.Enterprise.Enabled = true
	cfg.Enterprise.ControlPlane.URL = ""
	err := cfg.Validate()
	if err == nil {
		t.Fatalf("expected enterprise enabled without control plane URL to fail validation")
	}
	if !strings.Contains(err.Error(), "enterprise.control_plane.url") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestApplyPathDefaultsEnterprisePaths(t *testing.T) {
	cfg := Default()
	cfg.Enterprise.Tokens.RefreshTokenPath = "./token.txt"
	cfg.Enterprise.Policy.PublicKeysPath = "./keys.json"
	cfg.Enterprise.Policy.StatePath = "./state.json"
	cfg.Enterprise.Identity.DeviceIDPath = "./device.id"
	cfg.Enterprise.BYOCA.TrustChainPath = "./chain.pem"

	baseDir := t.TempDir()
	configPath := filepath.Join(baseDir, "indie.yaml")
	if err := os.WriteFile(configPath, []byte("mode: strict\n"), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	applyPathDefaults(&cfg, configPath)
	if !strings.HasPrefix(cfg.Enterprise.Tokens.RefreshTokenPath, baseDir) {
		t.Fatalf("expected refresh token path to be rebased, got %s", cfg.Enterprise.Tokens.RefreshTokenPath)
	}
	if !strings.HasPrefix(cfg.Enterprise.Policy.PublicKeysPath, baseDir) {
		t.Fatalf("expected public keys path to be rebased, got %s", cfg.Enterprise.Policy.PublicKeysPath)
	}
	if !strings.HasPrefix(cfg.Enterprise.Policy.StatePath, baseDir) {
		t.Fatalf("expected policy state path to be rebased, got %s", cfg.Enterprise.Policy.StatePath)
	}
	if !strings.HasPrefix(cfg.Enterprise.Identity.DeviceIDPath, baseDir) {
		t.Fatalf("expected device id path to be rebased, got %s", cfg.Enterprise.Identity.DeviceIDPath)
	}
	if !strings.HasPrefix(cfg.Enterprise.BYOCA.TrustChainPath, baseDir) {
		t.Fatalf("expected byoca trust chain path to be rebased, got %s", cfg.Enterprise.BYOCA.TrustChainPath)
	}
}

func TestEnterpriseBYOCAValidationRejectsLocalPrivateKeyPersistence(t *testing.T) {
	cfg := Default()
	cfg.Enterprise.Enabled = true
	cfg.Enterprise.ControlPlane.URL = "wss://control.example.com/ws"
	cfg.Enterprise.BYOCA.Enabled = true
	cfg.Enterprise.BYOCA.TrustChainPath = "./chain.pem"
	cfg.Enterprise.BYOCA.PrivateKeyMode = "kms"
	cfg.Enterprise.BYOCA.KMSSignEndpoint = "https://kms.example.com/sign"
	cfg.Enterprise.BYOCA.AllowLocalPrivateKeys = true
	err := cfg.Validate()
	if err == nil {
		t.Fatalf("expected byoca local private key setting to fail validation")
	}
	if !strings.Contains(err.Error(), "allow_local_private_keys") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestSingleEntryValidationRequiresLHTTPEnabled(t *testing.T) {
	cfg := Default()
	cfg.Channels.SingleEntry.Enabled = true
	cfg.Channels.SingleEntry.ProtocolRoutes["openai_compatible"] = "https://example.com"
	cfg.Channels.LHTTP.Enabled = false
	err := cfg.Validate()
	if err == nil {
		t.Fatalf("expected single_entry without l_http to fail")
	}
	if !strings.Contains(err.Error(), "channels.l_http.enabled") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestSingleEntryValidationRejectsInvalidRouteAndAliasConflict(t *testing.T) {
	cfg := Default()
	cfg.Channels.LHTTP.Enabled = true
	cfg.Channels.SingleEntry.Enabled = true
	cfg.Channels.SingleEntry.MaxBodyBytes = 1
	cfg.Channels.SingleEntry.ProtocolRoutes = map[string]string{
		"openai_compatible": "://bad-url",
	}
	err := cfg.Validate()
	if err == nil {
		t.Fatalf("expected invalid single_entry route url to fail")
	}
	if !strings.Contains(err.Error(), "protocol_routes.openai_compatible") {
		t.Fatalf("unexpected error: %v", err)
	}

	cfg = Default()
	cfg.Channels.LHTTP.Enabled = true
	cfg.Channels.SingleEntry.Enabled = true
	cfg.Channels.SingleEntry.MaxBodyBytes = 1
	cfg.Channels.SingleEntry.ProtocolRoutes = map[string]string{
		"openai_compatible": "https://openai.example.com",
	}
	cfg.Channels.SingleEntry.ProviderAliases = map[string]string{"foo": "openai"}
	cfg.Channels.SingleEntry.ModelAliases = map[string]string{"foo": "claude"}
	err = cfg.Validate()
	if err == nil {
		t.Fatalf("expected alias conflict to fail")
	}
	if !strings.Contains(err.Error(), "maps to multiple providers") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestDeploymentValidationRequiresClusterIDInClusterMode(t *testing.T) {
	cfg := Default()
	cfg.Deployment.Mode = DeploymentModeClusteredActiveNode
	cfg.Deployment.ClusterID = ""
	err := cfg.Validate()
	if err == nil {
		t.Fatalf("expected clustered mode without cluster_id to fail")
	}
	if !strings.Contains(err.Error(), "deployment.cluster_id") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestDeploymentValidationAllowsSingleNodeDefaults(t *testing.T) {
	cfg := Default()
	if got := cfg.DeploymentMode(); got != DeploymentModeSingleNode {
		t.Fatalf("expected default deployment mode %q, got %q", DeploymentModeSingleNode, got)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("expected default config to validate, got %v", err)
	}
}

func TestSharedStateDriverDefaultsToSQLiteAndFallsBackToAuditPath(t *testing.T) {
	cfg := Default()
	cfg.Storage.SharedState.Driver = ""
	cfg.Storage.SharedState.SQLitePath = ""
	if got := cfg.SharedStateDriver(); got != "sqlite" {
		t.Fatalf("expected shared state default driver sqlite, got %q", got)
	}
	if got := cfg.SharedStateSQLitePath(); got != cfg.Audit.SQLitePath {
		t.Fatalf("expected shared state sqlite path to fall back to audit path, got %q", got)
	}
}

func TestValidateSharedStatePostgresRequiresDSN(t *testing.T) {
	cfg := Default()
	cfg.Storage.SharedState.Driver = "postgres"
	cfg.Storage.SharedState.PostgresDSN = ""
	err := cfg.Validate()
	if err == nil {
		t.Fatalf("expected postgres shared-state config without dsn to fail")
	}
	if !strings.Contains(err.Error(), "storage.shared_state.postgres_dsn") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestApplyPathDefaultsRebasesSharedStateSQLitePath(t *testing.T) {
	cfg := Default()
	cfg.Storage.SharedState.SQLitePath = "./cluster-state.db"
	baseDir := t.TempDir()
	configPath := filepath.Join(baseDir, "indie.yaml")
	if err := os.WriteFile(configPath, []byte("mode: strict\n"), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	applyPathDefaults(&cfg, configPath)
	if !strings.HasPrefix(cfg.Storage.SharedState.SQLitePath, baseDir) {
		t.Fatalf("expected shared-state sqlite path to be rebased, got %s", cfg.Storage.SharedState.SQLitePath)
	}
}

func TestValidateCoordinationRedisRequiresURL(t *testing.T) {
	cfg := Default()
	cfg.Storage.Coordination.Driver = "redis"
	cfg.Storage.Coordination.RedisURL = ""
	err := cfg.Validate()
	if err == nil {
		t.Fatalf("expected redis coordination without url to fail")
	}
	if !strings.Contains(err.Error(), "storage.coordination.redis_url") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestCoordinationDefaults(t *testing.T) {
	cfg := Default()
	cfg.Storage.Coordination.Driver = ""
	cfg.Storage.Coordination.Prefix = ""
	cfg.Storage.Coordination.LockTTLSeconds = 0
	if got := cfg.CoordinationDriver(); got != "memory" {
		t.Fatalf("expected default coordination driver memory, got %q", got)
	}
	if got := cfg.CoordinationPrefix(); got != "indie:cluster" {
		t.Fatalf("expected default coordination prefix, got %q", got)
	}
	if got := cfg.CoordinationLockTTL(); got != 15*time.Second {
		t.Fatalf("expected default coordination lock ttl 15s, got %s", got)
	}
}

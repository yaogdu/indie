package runner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"indie/internal/config"
	"indie/internal/model"
)

func TestRunStartupPreflightPassesWithValidCHTTPSConfig(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Default()
	cfg.Channels.CHTTPS.Enabled = true
	cfg.Channels.CHTTPS.MaxBodyBytes = 1024
	cfg.Channels.CHTTPS.Allowlist = []string{"api.openai.com"}
	cfg.Channels.CHTTPS.AllowlistYAML = ""
	cfg.Channels.CHTTPS.CACertPath = filepath.Join(dir, "ca.crt")
	cfg.Channels.CHTTPS.CAKeyPath = filepath.Join(dir, "ca.key")
	cfg.Channels.CHTTPS.LeafTTLSeconds = 60

	if err := runStartupPreflight(cfg); err != nil {
		t.Fatalf("expected preflight success, got %v", err)
	}
}

func TestRunStartupPreflightRejectsInvalidInterceptionTarget(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Default()
	cfg.Channels.CHTTPS.Enabled = true
	cfg.Channels.CHTTPS.MaxBodyBytes = 1024
	cfg.Channels.CHTTPS.Allowlist = []string{"bad host with space"}
	cfg.Channels.CHTTPS.AllowlistYAML = ""
	cfg.Channels.CHTTPS.CACertPath = filepath.Join(dir, "ca.crt")
	cfg.Channels.CHTTPS.CAKeyPath = filepath.Join(dir, "ca.key")
	cfg.Channels.CHTTPS.LeafTTLSeconds = 60

	err := runStartupPreflight(cfg)
	if err == nil || !strings.Contains(err.Error(), "invalid channels.c_https.allowlist target") {
		t.Fatalf("expected invalid target error, got %v", err)
	}
}

func TestRunStartupPreflightRejectsMalformedCAFiles(t *testing.T) {
	dir := t.TempDir()
	certPath := filepath.Join(dir, "ca.crt")
	keyPath := filepath.Join(dir, "ca.key")
	if err := os.WriteFile(certPath, []byte("not-a-cert"), 0o600); err != nil {
		t.Fatalf("write cert: %v", err)
	}
	if err := os.WriteFile(keyPath, []byte("not-a-key"), 0o600); err != nil {
		t.Fatalf("write key: %v", err)
	}

	cfg := config.Default()
	cfg.Channels.CHTTPS.Enabled = true
	cfg.Channels.CHTTPS.MaxBodyBytes = 1024
	cfg.Channels.CHTTPS.Allowlist = []string{"api.openai.com"}
	cfg.Channels.CHTTPS.AllowlistYAML = ""
	cfg.Channels.CHTTPS.CACertPath = certPath
	cfg.Channels.CHTTPS.CAKeyPath = keyPath
	cfg.Channels.CHTTPS.LeafTTLSeconds = 60

	err := runStartupPreflight(cfg)
	if err == nil || !strings.Contains(err.Error(), "channels.c_https.ca preflight failed") {
		t.Fatalf("expected ca preflight error, got %v", err)
	}
}

func TestRunStartupPreflightRejectsInvalidMaxBodyBytes(t *testing.T) {
	cfg := config.Default()
	cfg.Channels.LHTTP.Enabled = true
	cfg.Channels.LHTTP.MaxBodyBytes = 0
	if err := runStartupPreflight(cfg); err == nil {
		t.Fatalf("expected l_http max body validation error")
	}

	cfg = config.Default()
	cfg.Channels.CHTTPS.Enabled = true
	cfg.Channels.CHTTPS.MaxBodyBytes = 0
	cfg.Channels.CHTTPS.Allowlist = []string{"api.openai.com"}
	cfg.Channels.CHTTPS.AllowlistYAML = ""
	if err := runStartupPreflight(cfg); err == nil {
		t.Fatalf("expected c_https max body validation error")
	}
}

func TestRunStartupPreflightRolloutStagesAndRollbackToggles(t *testing.T) {
	dir := t.TempDir()

	m1 := config.Default()
	m1.Channels.LIPC.Enabled = true
	m1.Channels.LHTTP.Enabled = false
	m1.Channels.CHTTPS.Enabled = false
	m1.Cost.Enabled = false
	m1.SSE.Enabled = false
	m1.Semantic.Enabled = false
	if err := runStartupPreflight(m1); err != nil {
		t.Fatalf("m1 preflight failed: %v", err)
	}

	m2 := m1
	m2.Channels.CHTTPS.Enabled = true
	m2.Channels.CHTTPS.MaxBodyBytes = 1024
	m2.Channels.CHTTPS.Allowlist = []string{"api.openai.com"}
	m2.Channels.CHTTPS.AllowlistYAML = ""
	m2.Channels.CHTTPS.CACertPath = filepath.Join(dir, "m2-ca.crt")
	m2.Channels.CHTTPS.CAKeyPath = filepath.Join(dir, "m2-ca.key")
	m2.Channels.CHTTPS.LeafTTLSeconds = 60
	if err := runStartupPreflight(m2); err != nil {
		t.Fatalf("m2 preflight failed: %v", err)
	}

	m3 := m2
	m3.SSE.Enabled = true
	m3.Semantic.Enabled = true
	if err := runStartupPreflight(m3); err != nil {
		t.Fatalf("m3 preflight failed: %v", err)
	}

	rollback := m3
	rollback.Channels.CHTTPS.Enabled = false
	rollback.SSE.Enabled = false
	rollback.Semantic.Enabled = false
	if err := runStartupPreflight(rollback); err != nil {
		t.Fatalf("rollback preflight failed: %v", err)
	}

	if m1.ChannelFailStrategy(model.ChannelLIPC) != model.FailClosed {
		t.Fatalf("expected default fail strategy fail_closed for M1")
	}
}

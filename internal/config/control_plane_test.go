package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestControlPlaneDefaultsAndHelpers(t *testing.T) {
	cfg := Default()
	if cfg.ControlPlane.Listen != "127.0.0.1:17820" {
		t.Fatalf("expected default control-plane listen 127.0.0.1:17820, got %q", cfg.ControlPlane.Listen)
	}
	if cfg.ControlPlane.WebSocketPath != "/ws/control" {
		t.Fatalf("expected default control-plane websocket path /ws/control, got %q", cfg.ControlPlane.WebSocketPath)
	}
	if cfg.ControlPlane.AuditIngestPath != "/api/v1/audit/ingest" {
		t.Fatalf("expected default control-plane audit ingest path /api/v1/audit/ingest, got %q", cfg.ControlPlane.AuditIngestPath)
	}
	if cfg.ControlPlaneStaleAfter() != 90*time.Second {
		t.Fatalf("expected default control-plane stale window 90s, got %s", cfg.ControlPlaneStaleAfter())
	}
	if cfg.ControlPlanePublishAckTimeout() != 30*time.Second {
		t.Fatalf("expected default control-plane publish ack timeout 30s, got %s", cfg.ControlPlanePublishAckTimeout())
	}
}

func TestValidateControlPlaneConfig(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(*Config)
		wantErr string
	}{
		{
			name: "missing listen",
			mutate: func(cfg *Config) {
				cfg.ControlPlane.Listen = ""
			},
			wantErr: "control_plane.listen",
		},
		{
			name: "websocket path must start with slash",
			mutate: func(cfg *Config) {
				cfg.ControlPlane.WebSocketPath = "ws/control"
			},
			wantErr: "control_plane.websocket_path",
		},
		{
			name: "audit ingest path must start with slash",
			mutate: func(cfg *Config) {
				cfg.ControlPlane.AuditIngestPath = "api/v1/audit/ingest"
			},
			wantErr: "control_plane.audit_ingest_path",
		},
		{
			name: "stale threshold positive",
			mutate: func(cfg *Config) {
				cfg.ControlPlane.StaleAfterSeconds = 0
			},
			wantErr: "control_plane.stale_after_seconds",
		},
		{
			name: "ingest max batch positive",
			mutate: func(cfg *Config) {
				cfg.ControlPlane.IngestMaxBatchRecords = 0
			},
			wantErr: "control_plane.ingest_max_batch_records",
		},
		{
			name: "publish ack timeout positive",
			mutate: func(cfg *Config) {
				cfg.ControlPlane.PublishAckTimeoutSeconds = 0
			},
			wantErr: "control_plane.publish_ack_timeout_seconds",
		},
		{
			name: "signing key required",
			mutate: func(cfg *Config) {
				cfg.ControlPlane.PolicySigningKeyPath = ""
			},
			wantErr: "control_plane.policy_signing_key_path",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := Default()
			tc.mutate(&cfg)
			err := cfg.Validate()
			if err == nil {
				t.Fatalf("expected validation error")
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("expected error containing %q, got %v", tc.wantErr, err)
			}
		})
	}
}

func TestApplyPathDefaultsRebasesControlPlaneSigningKeyPath(t *testing.T) {
	cfg := Default()
	cfg.ControlPlane.PolicySigningKeyPath = "./cp-signing-key.json"
	baseDir := t.TempDir()
	configPath := filepath.Join(baseDir, "indie.yaml")
	if err := os.WriteFile(configPath, []byte("mode: strict\n"), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	applyPathDefaults(&cfg, configPath)
	if !strings.HasPrefix(cfg.ControlPlane.PolicySigningKeyPath, baseDir) {
		t.Fatalf("expected control-plane signing key path to be rebased, got %s", cfg.ControlPlane.PolicySigningKeyPath)
	}
}

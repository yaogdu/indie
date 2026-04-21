package runner

import (
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"indie/internal/config"
	"indie/internal/runtimeconfig"
	"indie/internal/transparenthelper"
)

func shortRunnerSocketPath(t *testing.T, prefix string) string {
	t.Helper()
	return filepath.Join("/tmp", fmt.Sprintf("%s-%d.sock", prefix, time.Now().UnixNano()))
}

func TestDecodeTransparentInterceptionDashboardPayloadRejectsInvalidMode(t *testing.T) {
	_, err := decodeTransparentInterceptionDashboardPayload(map[string]any{
		"document": map[string]any{
			"enabled":       true,
			"platform_mode": "windows_driver",
		},
	})
	if err == nil {
		t.Fatal("expected invalid platform mode error")
	}
}

func TestBuildTransparentInterceptionDashboardPayloadUsesStoredDocument(t *testing.T) {
	cfg := config.Default()
	cfg.Channels.CHTTPS.Enabled = true
	cfg.Channels.CHTTPS.MITMEnabled = true
	cfg.Channels.CHTTPS.CACertPath = filepath.Join(t.TempDir(), "indie_ca.crt")
	cfg.Channels.CHTTPS.CAKeyPath = filepath.Join(t.TempDir(), "indie_ca.key")
	if err := os.WriteFile(cfg.Channels.CHTTPS.CACertPath, []byte("cert"), 0o644); err != nil {
		t.Fatalf("write ca cert: %v", err)
	}
	if err := os.WriteFile(cfg.Channels.CHTTPS.CAKeyPath, []byte("key"), 0o644); err != nil {
		t.Fatalf("write ca key: %v", err)
	}

	store, err := runtimeconfig.NewStore(filepath.Join(t.TempDir(), "runtime.db"))
	if err != nil {
		t.Fatalf("open runtime store: %v", err)
	}
	defer store.Close()
	if err := saveTransparentInterceptionSnapshot(store, transparentInterceptionRuntimeSnapshot{
		Enabled:        true,
		PlatformMode:   "auto",
		FailOpenPolicy: "bypass",
		Listener:       "127.0.0.1:17781",
		TargetHosts:    []string{"api.openai.com", "api.anthropic.com"},
		StatusHint:     "ready for rollout",
	}); err != nil {
		t.Fatalf("save transparent snapshot: %v", err)
	}
	if _, err := recordRuntimeVersion(store, runtimeconfig.ScopeConfig, transparentInterceptionVersionPath, "test", "transparent interception snapshot", transparentInterceptionChangedFields, nil, nil, 0); err != nil {
		t.Fatalf("record transparent version: %v", err)
	}

	withTransparentHelperStatusStub(t, func(ctx context.Context, snapshot transparentInterceptionRuntimeSnapshot, mode, listener string) (transparentInterceptionHelperStatus, bool, error) {
		return transparentInterceptionHelperStatus{
			OK:           true,
			RulesActive:  false,
			HealthResult: "ok",
			Message:      "ok",
		}, true, nil
	})

	payload, err := buildTransparentInterceptionDashboardPayload(cfg, store)
	if err != nil {
		t.Fatalf("build transparent dashboard payload: %v", err)
	}
	doc, ok := payload["document"].(map[string]any)
	if !ok {
		t.Fatalf("expected document payload, got %#v", payload)
	}
	if got := doc["enabled"]; got != true {
		t.Fatalf("expected enabled=true, got %#v", got)
	}
	status, ok := payload["status"].(map[string]any)
	if !ok {
		t.Fatalf("expected status payload, got %#v", payload)
	}
	if got := status["helper_message"]; got != "ok" {
		t.Fatalf("expected helper_message=ok, got %#v", got)
	}
	if got := status["last_health_result"]; got != "ok" {
		t.Fatalf("expected last_health_result=ok, got %#v", got)
	}
	if payload["source"] != transparentInterceptionDocumentKey {
		t.Fatalf("expected transparent source %q, got %#v", transparentInterceptionDocumentKey, payload["source"])
	}
}

func TestEvaluateTransparentInterceptionStatusUsesPrivilegedHelperSocket(t *testing.T) {
	cfg := config.Default()
	cfg.Channels.CHTTPS.Enabled = true
	cfg.Channels.CHTTPS.MITMEnabled = true
	cfg.Channels.CHTTPS.Listen = "127.0.0.1:17781"
	cfg.Channels.CHTTPS.CACertPath = filepath.Join(t.TempDir(), "ca.crt")
	cfg.Channels.CHTTPS.CAKeyPath = filepath.Join(t.TempDir(), "ca.key")
	if err := os.WriteFile(cfg.Channels.CHTTPS.CACertPath, []byte("cert"), 0o644); err != nil {
		t.Fatalf("write ca cert: %v", err)
	}
	if err := os.WriteFile(cfg.Channels.CHTTPS.CAKeyPath, []byte("key"), 0o644); err != nil {
		t.Fatalf("write ca key: %v", err)
	}
	socketPath := shortRunnerSocketPath(t, "indie-runner-helper")
	ln, err := net.Listen("unix", socketPath)
	if err != nil {
		t.Fatalf("listen helper socket: %v", err)
	}
	t.Cleanup(func() {
		_ = ln.Close()
		_ = os.Remove(socketPath)
	})
	oldPath := transparentInterceptionHelperScriptPath
	oldSocketFn := transparentInterceptionHelperSocketPathFunc
	oldCallFn := transparentInterceptionHelperCallFunc
	transparentInterceptionHelperScriptPath = ""
	transparentInterceptionHelperSocketPathFunc = func() string { return socketPath }
	transparentInterceptionHelperCallFunc = func(ctx context.Context, socket, action string, req transparenthelper.Request) (transparenthelper.Result, error) {
		if action != "status" {
			t.Fatalf("expected status action, got %q", action)
		}
		if socket != socketPath {
			t.Fatalf("expected socket %q, got %q", socketPath, socket)
		}
		return transparenthelper.Result{OK: true, RulesActive: true, HealthResult: "ok", Message: "ok"}, nil
	}
	t.Cleanup(func() {
		transparentInterceptionHelperScriptPath = oldPath
		transparentInterceptionHelperSocketPathFunc = oldSocketFn
		transparentInterceptionHelperCallFunc = oldCallFn
	})
	status := evaluateTransparentInterceptionStatus(cfg, transparentInterceptionRuntimeSnapshot{
		Enabled:        true,
		PlatformMode:   "auto",
		FailOpenPolicy: "bypass",
		TargetHosts:    []string{"api.openai.com"},
	})
	if status.State != "active" || !status.RulesActive || !status.ActivationReady {
		t.Fatalf("expected active helper-backed status, got %#v", status)
	}
}

func TestEvaluateTransparentInterceptionStatusUsesHelperSignal(t *testing.T) {
	cfg := config.Default()
	cfg.Channels.CHTTPS.Enabled = true
	cfg.Channels.CHTTPS.MITMEnabled = true
	cfg.Channels.CHTTPS.Listen = "127.0.0.1:17781"
	cfg.Channels.CHTTPS.CACertPath = filepath.Join(t.TempDir(), "ca.crt")
	cfg.Channels.CHTTPS.CAKeyPath = filepath.Join(t.TempDir(), "ca.key")
	if err := os.WriteFile(cfg.Channels.CHTTPS.CACertPath, []byte("cert"), 0o644); err != nil {
		t.Fatalf("write ca cert: %v", err)
	}
	if err := os.WriteFile(cfg.Channels.CHTTPS.CAKeyPath, []byte("key"), 0o644); err != nil {
		t.Fatalf("write ca key: %v", err)
	}

	withTransparentHelperStatusStub(t, func(ctx context.Context, snapshot transparentInterceptionRuntimeSnapshot, mode, listener string) (transparentInterceptionHelperStatus, bool, error) {
		if mode == "" {
			t.Fatal("expected resolved mode")
		}
		if listener != cfg.Channels.CHTTPS.Listen {
			t.Fatalf("expected listener %q, got %q", cfg.Channels.CHTTPS.Listen, listener)
		}
		return transparentInterceptionHelperStatus{
			OK:           true,
			RulesActive:  true,
			HealthResult: "ok",
			Message:      "ok",
			Warnings:     []string{"dry-run helper"},
		}, true, nil
	})

	status := evaluateTransparentInterceptionStatus(cfg, transparentInterceptionRuntimeSnapshot{
		Enabled:        true,
		PlatformMode:   "auto",
		FailOpenPolicy: "bypass",
		TargetHosts:    []string{"api.openai.com"},
	})
	if status.State != "active" {
		t.Fatalf("expected active state, got %#v", status)
	}
	if !status.ActivationReady {
		t.Fatalf("expected activation_ready, got %#v", status)
	}
	if !status.RulesActive {
		t.Fatalf("expected rules_active=true, got %#v", status)
	}
	if status.LastHealthResult != "ok" {
		t.Fatalf("expected last_health_result=ok, got %#v", status.LastHealthResult)
	}
	if len(status.HelperWarnings) != 1 || status.HelperWarnings[0] != "dry-run helper" {
		t.Fatalf("expected helper warnings, got %#v", status.HelperWarnings)
	}
}

func TestEvaluateTransparentInterceptionStatusDegradedOnHelperFailure(t *testing.T) {
	cfg := config.Default()
	cfg.Channels.CHTTPS.Enabled = true
	cfg.Channels.CHTTPS.MITMEnabled = true
	cfg.Channels.CHTTPS.Listen = "127.0.0.1:17781"
	cfg.Channels.CHTTPS.CACertPath = filepath.Join(t.TempDir(), "ca.crt")
	cfg.Channels.CHTTPS.CAKeyPath = filepath.Join(t.TempDir(), "ca.key")
	if err := os.WriteFile(cfg.Channels.CHTTPS.CACertPath, []byte("cert"), 0o644); err != nil {
		t.Fatalf("write ca cert: %v", err)
	}
	if err := os.WriteFile(cfg.Channels.CHTTPS.CAKeyPath, []byte("key"), 0o644); err != nil {
		t.Fatalf("write ca key: %v", err)
	}

	withTransparentHelperStatusStub(t, func(ctx context.Context, snapshot transparentInterceptionRuntimeSnapshot, mode, listener string) (transparentInterceptionHelperStatus, bool, error) {
		return transparentInterceptionHelperStatus{
			OK:           false,
			RulesActive:  false,
			HealthResult: "failed",
			Message:      "listener_unhealthy",
		}, true, nil
	})

	status := evaluateTransparentInterceptionStatus(cfg, transparentInterceptionRuntimeSnapshot{
		Enabled:        true,
		PlatformMode:   "auto",
		FailOpenPolicy: "remove",
		TargetHosts:    []string{"api.openai.com"},
	})
	if status.State != "degraded" {
		t.Fatalf("expected degraded state, got %#v", status)
	}
	if status.ActivationReady {
		t.Fatalf("expected activation_ready=false, got %#v", status)
	}
	if status.LastHealthResult != "failed" {
		t.Fatalf("expected failed health result, got %#v", status.LastHealthResult)
	}
	if status.HelperMessage != "listener_unhealthy" {
		t.Fatalf("expected helper message, got %#v", status.HelperMessage)
	}
	if !containsString(status.Reasons, "helper:listener_unhealthy") {
		t.Fatalf("expected helper reason, got %#v", status.Reasons)
	}
}

func withTransparentHelperStatusStub(t *testing.T, fn func(context.Context, transparentInterceptionRuntimeSnapshot, string, string) (transparentInterceptionHelperStatus, bool, error)) {
	t.Helper()
	oldPath := transparentInterceptionHelperScriptPath
	oldFn := transparentInterceptionHelperStatusFunc
	helperPath := filepath.Join(t.TempDir(), "transparent_interception.sh")
	if err := os.WriteFile(helperPath, []byte("#!/usr/bin/env bash\nexit 0\n"), 0o755); err != nil {
		t.Fatalf("write helper script: %v", err)
	}
	transparentInterceptionHelperScriptPath = helperPath
	transparentInterceptionHelperStatusFunc = fn
	t.Cleanup(func() {
		transparentInterceptionHelperScriptPath = oldPath
		transparentInterceptionHelperStatusFunc = oldFn
	})
}

func containsString(items []string, target string) bool {
	for _, item := range items {
		if item == target {
			return true
		}
	}
	return false
}

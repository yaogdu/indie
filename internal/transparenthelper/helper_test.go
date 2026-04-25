package transparenthelper

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func shortSocketPath(t *testing.T, prefix string) string {
	t.Helper()
	return filepath.Join("/tmp", fmt.Sprintf("%s-%d.sock", prefix, time.Now().UnixNano()))
}

func TestServiceRunsScriptActionOverUnixSocket(t *testing.T) {
	tmp := t.TempDir()
	socketPath := shortSocketPath(t, "indie-helper")
	logPath := filepath.Join(tmp, "helper.log")
	scriptPath := filepath.Join(tmp, "transparent_interception.sh")
	script := `#!/usr/bin/env bash
set -euo pipefail
printf 'action=%s\n' "$1" >> "` + logPath + `"
printf 'args=%s\n' "$*" >> "` + logPath + `"
printf 'helper_disable=%s\n' "${INDIE_TRANSPARENT_HELPER_DISABLE:-}" >> "` + logPath + `"
cat <<JSON
{"ok":true,"action":"$1","mode":"macos_pf","listener":"127.0.0.1:17781","health_result":"ok","fail_open":"bypass","rules_active":true,"message":"ok","commands":["pfctl -a com.indie.transparent -f /tmp/rules.conf"]}
JSON
`
	if err := os.WriteFile(scriptPath, []byte(script), 0o755); err != nil {
		t.Fatalf("write helper script: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	service := NewService(ServiceOptions{
		SocketPath: socketPath,
		ScriptPath: scriptPath,
		OwnerUID:   os.Getuid(),
		OwnerGID:   os.Getgid(),
	})
	errCh := make(chan error, 1)
	go func() { errCh <- service.Serve(ctx) }()
	deadline := time.Now().Add(2 * time.Second)
	for !SocketExists(socketPath) {
		if time.Now().After(deadline) {
			t.Fatalf("socket not ready: %s", socketPath)
		}
		time.Sleep(20 * time.Millisecond)
	}
	result, err := Call(context.Background(), socketPath, "enable", Request{
		Mode:     "auto",
		Listener: "127.0.0.1:17781",
		Targets:  []string{"api.openai.com"},
		FailOpen: "bypass",
	})
	if err != nil {
		t.Fatalf("call helper: %v", err)
	}
	if !result.OK || !result.RulesActive || result.Action != "enable" {
		t.Fatalf("unexpected helper result: %#v", result)
	}
	blob, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read helper log: %v", err)
	}
	content := string(blob)
	if !strings.Contains(content, "action=enable") {
		t.Fatalf("expected action log, got %s", content)
	}
	if !strings.Contains(content, "helper_disable=1") {
		t.Fatalf("expected helper disable env, got %s", content)
	}
	cancel()
	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("service returned error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("service did not stop")
	}
}

func TestServiceToleratesStderrBeforeJSON(t *testing.T) {
	tmp := t.TempDir()
	socketPath := shortSocketPath(t, "indie-helper-stderr")
	scriptPath := filepath.Join(tmp, "transparent_interception.sh")
	script := `#!/usr/bin/env bash
set -euo pipefail
echo "curl: (7) failed" >&2
cat <<JSON
{"ok":false,"action":"status","mode":"macos_pf","listener":"127.0.0.1:17781","health_result":"failed","fail_open":"bypass","rules_active":false,"message":"listener_unhealthy"}
JSON
exit 1
`
	if err := os.WriteFile(scriptPath, []byte(script), 0o755); err != nil {
		t.Fatalf("write helper script: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	service := NewService(ServiceOptions{
		SocketPath: socketPath,
		ScriptPath: scriptPath,
		OwnerUID:   os.Getuid(),
		OwnerGID:   os.Getgid(),
	})
	errCh := make(chan error, 1)
	go func() { errCh <- service.Serve(ctx) }()
	deadline := time.Now().Add(2 * time.Second)
	for !SocketExists(socketPath) {
		if time.Now().After(deadline) {
			t.Fatalf("socket not ready: %s", socketPath)
		}
		time.Sleep(20 * time.Millisecond)
	}
	result, err := Call(context.Background(), socketPath, "status", Request{
		Mode:     "auto",
		Listener: "127.0.0.1:17781",
		Targets:  []string{"api.openai.com"},
		FailOpen: "bypass",
	})
	if err != nil {
		t.Fatalf("call helper: %v", err)
	}
	if result.OK {
		t.Fatalf("expected helper result ok=false, got %#v", result)
	}
	if got := strings.TrimSpace(result.Message); got != "listener_unhealthy" {
		t.Fatalf("expected listener_unhealthy message, got %#v", result)
	}
	cancel()
	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("service returned error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("service did not stop")
	}
}

package audit

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"indie/internal/model"
)

func TestAuditChainVerifyAndExport(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "audit.db")

	l, err := NewLogger(dbPath, 64, 1, 1)
	if err != nil {
		t.Fatalf("new logger: %v", err)
	}
	l.Log(model.AuditEvent{
		Timestamp: time.Now(),
		RequestID: "r1",
		SessionID: "s1",
		Method:    "tools/call",
		ToolName:  "echo_text",
		Decision:  model.Allow,
		Reason:    "ALLOW",
		LatencyMs: 1,
	})
	l.Log(model.AuditEvent{
		Timestamp: time.Now(),
		RequestID: "r2",
		SessionID: "s1",
		Method:    "tools/call",
		ToolName:  "shell_exec",
		Decision:  model.Deny,
		Reason:    "SEC-001",
		LatencyMs: 2,
	})
	if err := l.Close(context.Background()); err != nil {
		t.Fatalf("close logger: %v", err)
	}

	l2, err := NewLogger(dbPath, 64, 1, 1)
	if err != nil {
		t.Fatalf("reopen logger: %v", err)
	}
	defer func() { _ = l2.Close(context.Background()) }()

	verify, err := l2.VerifyChain(100)
	if err != nil {
		t.Fatalf("verify chain: %v", err)
	}
	if !verify.OK {
		t.Fatalf("expected chain OK, got %+v", verify)
	}
	if verify.Checked < 2 {
		t.Fatalf("expected checked >= 2, got %d", verify.Checked)
	}

	var buf bytes.Buffer
	if err := l2.ExportNDJSON(&buf, 100); err != nil {
		t.Fatalf("export ndjson: %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, `"event_hash":"`) {
		t.Fatalf("expected event_hash in export output")
	}
	if !strings.Contains(out, `"request_id":"r2"`) {
		t.Fatalf("expected exported records")
	}
}

func TestAuditChainDetectsTamper(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "audit.db")

	l, err := NewLogger(dbPath, 64, 1, 1)
	if err != nil {
		t.Fatalf("new logger: %v", err)
	}
	l.Log(model.AuditEvent{
		Timestamp: time.Now(),
		RequestID: "r1",
		SessionID: "s1",
		Method:    "tools/call",
		ToolName:  "echo_text",
		Decision:  model.Allow,
		Reason:    "ALLOW",
		LatencyMs: 1,
	})
	l.Log(model.AuditEvent{
		Timestamp: time.Now(),
		RequestID: "r2",
		SessionID: "s2",
		Method:    "tools/call",
		ToolName:  "read_file",
		Decision:  model.Allow,
		Reason:    "ALLOW",
		LatencyMs: 1,
	})
	if err := l.Close(context.Background()); err != nil {
		t.Fatalf("close logger: %v", err)
	}

	l2, err := NewLogger(dbPath, 64, 1, 1)
	if err != nil {
		t.Fatalf("reopen logger: %v", err)
	}
	defer func() { _ = l2.Close(context.Background()) }()

	if _, err := l2.db.Exec(`UPDATE audit_events SET reason='TAMPERED' WHERE request_id='r2'`); err != nil {
		t.Fatalf("tamper row: %v", err)
	}

	verify, err := l2.VerifyChain(100)
	if err != nil {
		t.Fatalf("verify chain: %v", err)
	}
	if verify.OK {
		t.Fatalf("expected chain broken, got %+v", verify)
	}
	if verify.BrokenID == 0 {
		t.Fatalf("expected broken id")
	}
}

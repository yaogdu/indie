package audit

import (
	"bytes"
	"context"
	"fmt"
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

func TestAuditRoundTripIncludesChannelAndMaskFields(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "audit.db")

	l, err := NewLogger(dbPath, 64, 1, 1)
	if err != nil {
		t.Fatalf("new logger: %v", err)
	}
	defer func() { _ = l.Close(context.Background()) }()

	l.Log(model.AuditEvent{
		Timestamp:    time.Now(),
		RequestID:    "m1",
		SessionID:    "s1",
		Method:       "https/connect",
		Action:       "EGRESS",
		ToolName:     "https_connect",
		Channel:      model.ChannelCHTTPS,
		Direction:    model.DirectionRequest,
		Decision:     model.Allow,
		Reason:       "ALLOW",
		LatencyMs:    3,
		MaskStatus:   "MASKED",
		UnmaskStatus: "RESTORED",
		MappingRefs:  []string{"ref-a", "ref-b"},
	})
	// Ensure async writer flushes.
	time.Sleep(80 * time.Millisecond)

	items, err := l.ListRecent(5)
	if err != nil {
		t.Fatalf("list recent: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("expected one audit item, got %d", len(items))
	}
	got := items[0]
	if got.Channel != model.ChannelCHTTPS || got.Direction != model.DirectionRequest {
		t.Fatalf("expected channel/direction roundtrip, got %s/%s", got.Channel, got.Direction)
	}
	if got.Action != "EGRESS" {
		t.Fatalf("expected action roundtrip, got %s", got.Action)
	}
	if got.MaskStatus != "MASKED" || got.UnmaskStatus != "RESTORED" {
		t.Fatalf("unexpected mask statuses: %s/%s", got.MaskStatus, got.UnmaskStatus)
	}
	if len(got.MappingRefs) != 2 {
		t.Fatalf("expected mapping refs roundtrip, got %+v", got.MappingRefs)
	}
}

func TestListRecentHonorsLargeLimit(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "audit.db")

	l, err := NewLogger(dbPath, 64, 1, 1)
	if err != nil {
		t.Fatalf("new logger: %v", err)
	}
	defer func() { _ = l.Close(context.Background()) }()

	for i := 0; i < 620; i++ {
		if _, err := l.db.Exec(`
INSERT INTO audit_events (ts_unix, request_id, session_id, method, tool_name, decision, reason, latency_ms, channel, direction, repo)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			time.Now().Unix()+int64(i),
			fmt.Sprintf("req-%03d", i),
			"s1",
			"single_entry/openai_compatible",
			"single_entry_proxy",
			string(model.Allow),
			"SEC-ALLOW-000",
			0,
			string(model.ChannelLHTTP),
			string(model.DirectionRequest),
			fmt.Sprintf("/repo/%03d", i),
		); err != nil {
			t.Fatalf("insert audit event %d: %v", i, err)
		}
	}

	items, err := l.ListRecent(5000)
	if err != nil {
		t.Fatalf("list recent: %v", err)
	}
	if len(items) != 620 {
		t.Fatalf("expected 620 audit items, got %d", len(items))
	}
	if items[0].RequestID != "req-000" || items[len(items)-1].RequestID != "req-619" {
		t.Fatalf("unexpected ordering: first=%q last=%q", items[0].RequestID, items[len(items)-1].RequestID)
	}
}

func TestSymbolMapPruningByRetentionAndCap(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "audit.db")

	l, err := NewLogger(dbPath, 64, 1, 1)
	if err != nil {
		t.Fatalf("new logger: %v", err)
	}
	defer func() { _ = l.Close(context.Background()) }()

	now := time.Now().Unix()
	old := time.Now().Add(-48 * time.Hour).Unix()
	for i := 0; i < 6; i++ {
		ts := now
		if i == 0 {
			ts = old
		}
		if _, err := l.db.Exec(`
INSERT INTO symbol_maps (session_id, scope_id, raw_symbol, obfuscated_symbol, created_unix, updated_unix)
VALUES (?, ?, ?, ?, ?, ?)`,
			"s1",
			fmt.Sprintf("scope-%d", i),
			fmt.Sprintf("raw-%d", i),
			fmt.Sprintf("obf-%d", i),
			ts,
			ts,
		); err != nil {
			t.Fatalf("insert symbol map %d: %v", i, err)
		}
	}

	// Force a low cap to validate row-cap pruning behavior.
	l.mappingMaxRows = 2
	if err := l.prune(); err != nil {
		t.Fatalf("prune: %v", err)
	}

	var rows int
	if err := l.db.QueryRow(`SELECT COUNT(1) FROM symbol_maps`).Scan(&rows); err != nil {
		t.Fatalf("count symbol maps: %v", err)
	}
	if rows != 2 {
		t.Fatalf("expected 2 symbol maps after prune, got %d", rows)
	}

	cutoff := time.Now().Add(-l.retention).Unix()
	var stale int
	if err := l.db.QueryRow(`SELECT COUNT(1) FROM symbol_maps WHERE updated_unix < ?`, cutoff).Scan(&stale); err != nil {
		t.Fatalf("count stale symbol maps: %v", err)
	}
	if stale != 0 {
		t.Fatalf("expected stale symbol maps to be pruned, got %d", stale)
	}
}

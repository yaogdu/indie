package enterprise

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"indie/internal/model"
)

func TestOutboxQuotaRiskAwareEviction(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit.db")
	ob, err := NewOutbox(OutboxConfig{
		SQLitePath: path,
		MaxRecords: 3,
		MaxBytes:   1 << 20,
	})
	if err != nil {
		t.Fatalf("NewOutbox: %v", err)
	}
	defer ob.Close()

	ob.Enqueue(model.AuditEvent{RequestID: "1", Decision: model.Allow, EventHash: "h1", Reason: "a"})
	ob.Enqueue(model.AuditEvent{RequestID: "2", Decision: model.Allow, EventHash: "h2", Reason: "b"})
	ob.Enqueue(model.AuditEvent{RequestID: "3", Decision: model.Deny, EventHash: "h3", Reason: "c"})
	ob.Enqueue(model.AuditEvent{RequestID: "4", Decision: model.Approve, EventHash: "h4", Reason: "d"})

	stats := ob.Stats()
	if stats.Depth != 3 {
		t.Fatalf("expected depth 3 after eviction, got %d", stats.Depth)
	}
	rows, err := ob.db.Query(`SELECT event_hash, decision FROM enterprise_outbox ORDER BY created_unix ASC, id ASC`)
	if err != nil {
		t.Fatalf("query outbox: %v", err)
	}
	defer rows.Close()
	seen := map[string]string{}
	for rows.Next() {
		var h, d string
		if err := rows.Scan(&h, &d); err != nil {
			t.Fatalf("scan row: %v", err)
		}
		seen[h] = d
	}
	if _, ok := seen["h1"]; ok {
		t.Fatalf("expected oldest ALLOW record to be evicted first")
	}
	if len(seen) != 3 {
		t.Fatalf("expected 3 records retained, got %d", len(seen))
	}
}

func TestOutboxFlushRetryAndAckDeletion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit.db")
	var callCount int32
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		cur := atomic.AddInt32(&callCount, 1)
		if cur == 1 {
			return &http.Response{StatusCode: http.StatusBadGateway, Body: io.NopCloser(bytes.NewReader(nil)), Header: make(http.Header)}, nil
		}
		resp := outboxBatchResponse{AckedHashes: []string{"h1"}}
		raw, _ := json.Marshal(resp)
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(raw)), Header: make(http.Header)}, nil
	})}
	ob, err := NewOutbox(OutboxConfig{
		SQLitePath:   path,
		MaxRecords:   100,
		MaxBytes:     1 << 20,
		SendEndpoint: "https://control.local/api/v1/audit/ingest",
		BatchSize:    10,
		HTTPClient:   client,
	})
	if err != nil {
		t.Fatalf("NewOutbox: %v", err)
	}
	defer ob.Close()

	ob.Enqueue(model.AuditEvent{RequestID: "1", Decision: model.Deny, EventHash: "h1", Reason: "deny"})
	ob.flushOnce(context.Background())
	if stats := ob.Stats(); stats.Depth != 1 || stats.Retries == 0 {
		t.Fatalf("expected retry without deletion, got %+v", stats)
	}
	ob.flushOnce(context.Background())
	if stats := ob.Stats(); stats.Depth != 0 {
		t.Fatalf("expected acked record deleted, got %+v", stats)
	}
}

func TestDeriveHTTPSURLFromWS(t *testing.T) {
	got := DeriveHTTPSURLFromWS("wss://cp.example.com/ws/control", "/api/v1/audit/ingest")
	if got != "https://cp.example.com/ws/api/v1/audit/ingest" {
		t.Fatalf("unexpected derived url: %s", got)
	}
}

func TestOutboxStoresDedupeFields(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit.db")
	ob, err := NewOutbox(OutboxConfig{SQLitePath: path, MaxRecords: 10, MaxBytes: 1 << 20})
	if err != nil {
		t.Fatalf("NewOutbox: %v", err)
	}
	defer ob.Close()
	ob.Enqueue(model.AuditEvent{RequestID: "req-1", Decision: model.Allow, EventHash: "hash-1", Reason: "ok", Timestamp: time.Now()})
	var eventHash, eventUUID string
	if err := ob.db.QueryRow(`SELECT event_hash, event_uuid FROM enterprise_outbox LIMIT 1`).Scan(&eventHash, &eventUUID); err != nil {
		t.Fatalf("query dedupe fields: %v", err)
	}
	if eventHash != "hash-1" || eventUUID != "req-1" {
		t.Fatalf("unexpected dedupe fields hash=%s uuid=%s", eventHash, eventUUID)
	}
}

func outboxDepth(db *sql.DB) int {
	var n int
	_ = db.QueryRow(`SELECT COUNT(1) FROM enterprise_outbox`).Scan(&n)
	return n
}

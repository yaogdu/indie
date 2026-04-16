package runner

import (
	"context"
	"testing"
	"time"

	"indie/internal/audit"
	"indie/internal/config"
	"indie/internal/cost"
	"indie/internal/model"
	"indie/internal/pricing"
)

func TestAuditEventFromCallPersistsUsageIdentity(t *testing.T) {
	call := &model.ToolCall{
		RequestID: "req-1",
		SessionID: "sess-1",
		Method:    "tools/call",
		ToolName:  "read_file",
		Channel:   model.ChannelLHTTP,
		Provider:  "openai",
		Identity: map[string]string{
			"repo_path": "/repo/demo",
		},
		Params: []byte(`{"model":"gpt-5.4","input_tokens":120,"output_tokens":45}`),
	}
	event := auditEventFromCall(config.Config{Protocol: "openai_compatible"}, call, model.Allow, "SEC-ALLOW-000", 0)
	if got := event.Identity["model"]; got != "gpt-5.4" {
		t.Fatalf("expected model persisted, got %q", got)
	}
	if got := event.Identity["input_tokens"]; got != "120" {
		t.Fatalf("expected input_tokens=120, got %q", got)
	}
	if got := event.Identity["output_tokens"]; got != "45" {
		t.Fatalf("expected output_tokens=45, got %q", got)
	}
}

func TestRestoreCostEngineFromAudit(t *testing.T) {
	dbPath := t.TempDir() + "/audit.db"
	logger, err := audit.NewLogger(dbPath, 16, 7, 1)
	if err != nil {
		t.Fatalf("new audit logger: %v", err)
	}
	defer func() { _ = logger.Close(context.Background()) }()

	now := time.Now().UTC().Add(-2 * time.Minute)
	logger.Log(model.AuditEvent{
		Timestamp: now,
		RequestID: "req-restore-1",
		SessionID: "sess-restore-1",
		Repo:      "/repo/restore",
		Protocol:  "openai_compatible",
		Provider:  "openai",
		APIKey:    "sk-restore",
		Method:    "tools/call",
		ToolName:  "single_entry_proxy",
		Channel:   model.ChannelLHTTP,
		Decision:  model.Allow,
		Reason:    "SEC-ALLOW-000",
		Identity: map[string]string{
			"repo_path":     "/repo/restore",
			"model":         "gpt-5.4",
			"input_tokens":  "200",
			"output_tokens": "50",
		},
	})

	deadline := time.Now().Add(2 * time.Second)
	for {
		events, listErr := logger.ListSince(time.Now().Add(-1*time.Hour), 10)
		if listErr == nil && len(events) > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("audit event did not flush in time")
		}
		time.Sleep(25 * time.Millisecond)
	}

	engine := cost.NewEngine(cost.Options{
		Config:      cost.Config{Enabled: true, TaskBudgetUSD: 10},
		SessionTTL:  time.Hour,
		MaxSessions: 32,
		Rates:       pricing.Rates{Default: pricing.ModelRate{InputPer1KUSD: 0.01, OutputPer1KUSD: 0.02}},
	})
	defer engine.Close()

	restored, err := restoreCostEngineFromAudit(logger, engine, time.Hour, 100)
	if err != nil {
		t.Fatalf("restoreCostEngineFromAudit: %v", err)
	}
	if restored != 1 {
		t.Fatalf("expected 1 restored event, got %d", restored)
	}
	snap := engine.Snapshot()
	if snap.ActiveSessions != 1 {
		t.Fatalf("expected 1 active session, got %d", snap.ActiveSessions)
	}
	if len(snap.Sessions) != 1 || snap.Sessions[0].SessionID != "sess-restore-1" {
		t.Fatalf("unexpected sessions snapshot: %#v", snap.Sessions)
	}
	if snap.Sessions[0].InputTokens != 200 || snap.Sessions[0].OutputTokens != 50 {
		t.Fatalf("unexpected token counts: %#v", snap.Sessions[0])
	}
	if len(snap.APIKeys) != 1 || snap.APIKeys[0].APIKey != "sk-restore" {
		t.Fatalf("unexpected api key snapshot: %#v", snap.APIKeys)
	}
	if len(snap.Repos) != 1 || snap.Repos[0].RepoPath != "/repo/restore" {
		t.Fatalf("unexpected repo snapshot: %#v", snap.Repos)
	}
}

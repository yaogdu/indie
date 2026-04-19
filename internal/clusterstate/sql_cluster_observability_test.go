package clusterstate

import (
	"database/sql"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"indie/internal/cost"
	"indie/internal/model"
	"indie/internal/pricing"
)

func TestSQLStoresShareApprovalsAndAnalyticsAcrossWorkers(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cluster-shared.db")
	dbA, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open sqlite A: %v", err)
	}
	defer dbA.Close()
	dbB, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open sqlite B: %v", err)
	}
	defer dbB.Close()

	opts := SQLRuntimeOptions{
		AnalyticsConfig:      cost.Config{Enabled: true, TaskBudgetUSD: 100},
		AnalyticsRates:       pricing.Rates{Default: pricing.ModelRate{InputPer1KUSD: 0.001, OutputPer1KUSD: 0.002}},
		ApprovalPollInterval: 10 * time.Millisecond,
	}
	storesA, err := newSQLStores(dbA, BackendSQLite, opts)
	if err != nil {
		t.Fatalf("new sql stores A: %v", err)
	}
	storesB, err := newSQLStores(dbB, BackendSQLite, opts)
	if err != nil {
		t.Fatalf("new sql stores B: %v", err)
	}

	pending, err := storesA.Approvals.Create(&model.ToolCall{RequestID: "req-cross-worker", SessionID: "sess-1", ToolName: "shell_exec"}, "SEC-004", time.Minute)
	if err != nil {
		t.Fatalf("create approval: %v", err)
	}
	if _, err := storesB.Approvals.Resolve(pending.RequestID, pending.Nonce, model.Allow); err != nil {
		t.Fatalf("resolve approval from worker B: %v", err)
	}
	decision, resolved, err := storesA.Approvals.Wait(pending.RequestID, time.Second)
	if err != nil {
		t.Fatalf("wait approval from worker A: %v", err)
	}
	if decision != model.Allow || resolved.Status != "APPROVED" {
		t.Fatalf("unexpected cross-worker approval result: decision=%s resolved=%#v", decision, resolved)
	}

	now := time.Now().UTC()
	storesA.Audit.Log(model.AuditEvent{
		Timestamp:      now.Add(-2 * time.Minute),
		RequestID:      "audit-a",
		SessionID:      "sess-shared",
		Repo:           "/repo/shared",
		NodeID:         "worker-a",
		DeploymentMode: "clustered-active-active",
		Method:         "http/request",
		ToolName:       "responses",
		Channel:        model.ChannelLHTTP,
		Decision:       model.Allow,
		Reason:         "ok",
	})
	storesB.Audit.Log(model.AuditEvent{
		Timestamp:      now.Add(-1 * time.Minute),
		RequestID:      "audit-b",
		SessionID:      "sess-shared",
		Repo:           "/repo/shared",
		NodeID:         "worker-b",
		DeploymentMode: "clustered-active-active",
		Method:         "http/request",
		ToolName:       "responses",
		Channel:        model.ChannelLHTTP,
		Decision:       model.Allow,
		Reason:         "ok",
	})
	auditItems, err := storesA.Audit.ListRecent(10)
	if err != nil {
		t.Fatalf("list recent audit: %v", err)
	}
	if len(auditItems) != 2 {
		t.Fatalf("expected 2 audit items, got %#v", auditItems)
	}
	if auditItems[0].NodeID != "worker-a" || auditItems[1].NodeID != "worker-b" {
		t.Fatalf("expected node ids preserved in audit feed, got %#v", auditItems)
	}

	storesA.Analytics.Observe(&model.ToolCall{
		SessionID: "sess-shared",
		Provider:  "openai",
		APIKey:    "sk-openai-1",
		Method:    "responses.create",
		Channel:   model.ChannelLHTTP,
		Identity: map[string]string{
			"repo_path":       "/repo/shared",
			"node_id":         "worker-a",
			"deployment_mode": "clustered-active-active",
		},
		Params: json.RawMessage(`{"model":"gpt-5.4","input_tokens":1200,"output_tokens":200}`),
	})
	storesB.Analytics.Observe(&model.ToolCall{
		SessionID: "sess-shared",
		Provider:  "openai",
		APIKey:    "sk-openai-1",
		Method:    "responses.create",
		Channel:   model.ChannelLHTTP,
		Identity: map[string]string{
			"repo_path":       "/repo/shared",
			"node_id":         "worker-b",
			"deployment_mode": "clustered-active-active",
		},
		Params: json.RawMessage(`{"model":"gpt-5.4","input_tokens":800,"output_tokens":100}`),
	})
	storesB.Analytics.Observe(&model.ToolCall{
		SessionID: "sess-other",
		Provider:  "claude",
		APIKey:    "sk-ant-1",
		Method:    "claude.messages",
		Channel:   model.ChannelCHTTPS,
		Identity: map[string]string{
			"repo_path":       "/repo/other",
			"node_id":         "worker-b",
			"deployment_mode": "clustered-active-active",
		},
		Params: json.RawMessage(`{"model":"claude-4.6","input_tokens":500,"output_tokens":50}`),
	})

	snapshot := storesA.Analytics.Snapshot()
	if snapshot.ActiveSessions != 2 || snapshot.ActiveRepos != 2 || snapshot.ActiveAPIKeys != 2 {
		t.Fatalf("unexpected shared analytics snapshot: %#v", snapshot)
	}
	if len(snapshot.Models) != 2 {
		t.Fatalf("expected model rollups from shared analytics, got %#v", snapshot.Models)
	}
	sessionByID := map[string]cost.SessionSnapshot{}
	for _, item := range snapshot.Sessions {
		sessionByID[item.SessionID] = item
	}
	shared := sessionByID["sess-shared"]
	if shared.NodeID != "worker-b" || shared.DeploymentMode != "clustered-active-active" {
		t.Fatalf("expected latest node identity on sess-shared, got %#v", shared)
	}
	if len(shared.NodeBreakdown) != 2 {
		t.Fatalf("expected cross-worker node breakdown on shared session, got %#v", shared.NodeBreakdown)
	}
	repoBreakdowns := map[string][]cost.NodeCostBreakdown{}
	for _, item := range snapshot.Repos {
		repoBreakdowns[item.RepoPath] = item.NodeBreakdown
	}
	if len(repoBreakdowns["/repo/shared"]) != 2 {
		t.Fatalf("expected /repo/shared to retain 2-node breakdown, got %#v", repoBreakdowns["/repo/shared"])
	}
}

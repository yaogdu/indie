package clusterstate

import (
	"database/sql"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"indie/internal/approval"
	"indie/internal/cost"
	"indie/internal/model"
	"indie/internal/pricing"
)

func TestSQLStoresSupportSharedStateFlows(t *testing.T) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "cluster.db"))
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer db.Close()

	stores, err := newSQLStores(db, BackendSQLite, SQLRuntimeOptions{
		AnalyticsConfig: cost.Config{Enabled: true, TaskBudgetUSD: 0.007},
		AnalyticsRates: pricing.Rates{
			Default: pricing.ModelRate{InputPer1KUSD: 0.001, OutputPer1KUSD: 0.002},
		},
		ApprovalPollInterval: 10 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("new sql stores: %v", err)
	}
	if profile := stores.Profile(); profile.Approvals != BackendSQLite || profile.Audit != BackendSQLite || profile.Analytics != BackendSQLite || profile.ConfigVersions != BackendSQLite || profile.Nodes != BackendSQLite {
		t.Fatalf("unexpected sql profile: %#v", profile)
	}

	pending, err := stores.Approvals.Create(&model.ToolCall{RequestID: "sql-approve-1", SessionID: "sess-1", ToolName: "shell_exec"}, "SEC-004", time.Minute)
	if err != nil {
		t.Fatalf("create approval: %v", err)
	}
	if len(stores.Approvals.ListPending(10)) != 1 {
		t.Fatalf("expected pending approval")
	}
	if _, err := stores.Approvals.Resolve(pending.RequestID, pending.Nonce, model.Allow); err != nil {
		t.Fatalf("resolve approval: %v", err)
	}
	decision, resolved, err := stores.Approvals.Wait(pending.RequestID, time.Second)
	if err != nil {
		t.Fatalf("wait approval: %v", err)
	}
	if decision != model.Allow || resolved.Status != approval.StatusApproved {
		t.Fatalf("unexpected approval resolution: decision=%s pending=%#v", decision, resolved)
	}

	stores.Audit.Log(model.AuditEvent{
		Timestamp: time.Now().UTC(),
		RequestID: "audit-1",
		SessionID: "sess-1",
		Method:    "tools/call",
		ToolName:  "shell_exec",
		Decision:  model.Allow,
		Reason:    "ok",
		Identity:  map[string]string{"repo_path": "/repo/a"},
	})
	stores.Audit.Log(model.AuditEvent{
		Timestamp: time.Now().UTC().Add(time.Second),
		RequestID: "audit-2",
		SessionID: "sess-1",
		Method:    "tools/call",
		ToolName:  "shell_exec",
		Decision:  model.Deny,
		Reason:    "blocked",
		Identity:  map[string]string{"repo_path": "/repo/a"},
	})
	auditEntries, err := stores.Audit.ListRecent(10)
	if err != nil {
		t.Fatalf("list audit recent: %v", err)
	}
	if len(auditEntries) != 2 || auditEntries[0].RequestID != "audit-1" || auditEntries[1].RequestID != "audit-2" {
		t.Fatalf("unexpected audit entries: %#v", auditEntries)
	}
	verified, err := stores.Audit.VerifyChain(10)
	if err != nil {
		t.Fatalf("verify audit chain: %v", err)
	}
	if !verified.OK || verified.Checked != 2 {
		t.Fatalf("unexpected verify result: %#v", verified)
	}

	result1 := stores.Analytics.Observe(&model.ToolCall{
		SessionID: "sess-1",
		Provider:  "openai",
		APIKey:    "sk-test-1",
		Method:    "responses.create",
		Channel:   model.ChannelLHTTP,
		Identity:  map[string]string{"repo_path": "/repo/a"},
		Params:    json.RawMessage(`{"model":"gpt-5.4","input_tokens":2000,"output_tokens":1000}`),
	})
	result2 := stores.Analytics.Observe(&model.ToolCall{
		SessionID: "sess-2",
		Provider:  "claude",
		APIKey:    "sk-ant-test-1",
		Method:    "claude.messages",
		Channel:   model.ChannelCHTTPS,
		Identity:  map[string]string{"repo_path": "/repo/b"},
		Params:    json.RawMessage(`{"model":"claude-4.6","input_tokens":4000,"output_tokens":2000}`),
	})
	if result1.TotalUSD <= 0 || result1.Model != "gpt-5.4" {
		t.Fatalf("unexpected analytics result1: %#v", result1)
	}
	if result2.TotalUSD <= result1.TotalUSD || result2.Protocol != "claude_code" {
		t.Fatalf("unexpected analytics result2: %#v", result2)
	}
	snapshot := stores.Analytics.Snapshot()
	if snapshot.ActiveSessions != 2 || snapshot.ActiveRepos != 2 || snapshot.ActiveAPIKeys != 2 {
		t.Fatalf("unexpected analytics snapshot: %#v", snapshot)
	}
	if snapshot.Sessions[0].SessionID != "sess-2" || snapshot.Sessions[0].Provider != "claude" {
		t.Fatalf("unexpected session ordering: %#v", snapshot.Sessions)
	}
	if blocked, total := stores.Analytics.IsBlocked("sess-2"); !blocked || total <= 0.007 {
		t.Fatalf("expected sess-2 blocked, got blocked=%v total=%f", blocked, total)
	}

	version, err := stores.ConfigVersions.Put(ConfigVersion{Version: "v1", ClusterID: "prod-a", NodeID: "worker-a", AppliedAt: time.Now().UTC()})
	if err != nil {
		t.Fatalf("put config version: %v", err)
	}
	if _, err := stores.ConfigVersions.Put(ConfigVersion{Version: "v2", ClusterID: "prod-a", NodeID: "worker-b", AppliedAt: time.Now().UTC().Add(time.Minute)}); err != nil {
		t.Fatalf("put config version 2: %v", err)
	}
	fetched, ok, err := stores.ConfigVersions.Get(version.Version)
	if err != nil || !ok || fetched.Version != version.Version {
		t.Fatalf("unexpected fetched config version: ok=%v err=%v item=%#v", ok, err, fetched)
	}
	latest, ok, err := stores.ConfigVersions.Latest()
	if err != nil || !ok || latest.Version != "v2" {
		t.Fatalf("unexpected latest config version: ok=%v err=%v item=%#v", ok, err, latest)
	}

	node, err := stores.Nodes.Upsert(NodeRegistration{NodeID: "worker-a", ClusterID: "prod-a", State: NodeStateReady, Ready: true, ListenAddrs: []string{"127.0.0.1:17780"}})
	if err != nil {
		t.Fatalf("upsert node: %v", err)
	}
	if node.NodeID != "worker-a" || !node.Ready {
		t.Fatalf("unexpected node registration: %#v", node)
	}
	if _, err := stores.Nodes.Heartbeat("worker-a", time.Now().UTC().Add(time.Second)); err != nil {
		t.Fatalf("heartbeat node: %v", err)
	}
	node, err = stores.Nodes.SetState("worker-a", NodeStateDraining, time.Now().UTC().Add(2*time.Second))
	if err != nil {
		t.Fatalf("set state node: %v", err)
	}
	if node.State != NodeStateDraining || node.Ready {
		t.Fatalf("unexpected node state: %#v", node)
	}
	nodes, err := stores.Nodes.List("prod-a", 10)
	if err != nil {
		t.Fatalf("list nodes: %v", err)
	}
	if len(nodes) != 1 || nodes[0].NodeID != "worker-a" {
		t.Fatalf("unexpected nodes list: %#v", nodes)
	}
}

func TestNewPostgresStoresRequiresDB(t *testing.T) {
	if _, err := NewPostgresStores(nil, PostgresStoreOptions{}); err == nil {
		t.Fatalf("expected nil db to fail")
	}
}

func TestSQLConfigVersionStoreMergesNodeCoverage(t *testing.T) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "cluster-coverage.db"))
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer db.Close()
	stores, err := newSQLStores(db, BackendSQLite, SQLRuntimeOptions{})
	if err != nil {
		t.Fatalf("new sql stores: %v", err)
	}
	appliedAt := time.Date(2026, 4, 18, 12, 0, 0, 0, time.UTC)
	if _, err := stores.ConfigVersions.Put(ConfigVersion{Version: "cfg-hash", Hash: "cfg-hash", ClusterID: "cluster-prod", NodeID: "worker-a", AppliedAt: appliedAt}); err != nil {
		t.Fatalf("put worker-a version: %v", err)
	}
	if _, err := stores.ConfigVersions.Put(ConfigVersion{Version: "cfg-hash", Hash: "cfg-hash", ClusterID: "cluster-prod", NodeID: "worker-b", AppliedAt: appliedAt.Add(time.Minute)}); err != nil {
		t.Fatalf("put worker-b version: %v", err)
	}
	item, ok, err := stores.ConfigVersions.Get("cfg-hash")
	if err != nil || !ok {
		t.Fatalf("get merged version: ok=%v err=%v", ok, err)
	}
	nodes := ConfigVersionCoveredNodes(item)
	if len(nodes) != 2 || nodes[0] != "worker-a" || nodes[1] != "worker-b" {
		t.Fatalf("unexpected merged nodes: %#v metadata=%#v", nodes, item.Metadata)
	}
}

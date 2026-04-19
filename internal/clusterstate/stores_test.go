package clusterstate

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"indie/internal/approval"
	"indie/internal/audit"
	"indie/internal/cost"
	"indie/internal/model"
	"indie/internal/pricing"
)

func TestLocalStoresProfileAndAdapters(t *testing.T) {
	approvals := approval.NewStore()
	defer approvals.Close()

	auditLogger, err := audit.NewLogger(filepath.Join(t.TempDir(), "audit.db"), 16, 7, 1)
	if err != nil {
		t.Fatalf("new audit logger: %v", err)
	}
	defer func() {
		if err := auditLogger.Close(context.Background()); err != nil {
			t.Fatalf("close audit logger: %v", err)
		}
	}()

	analytics := cost.NewEngine(cost.Options{
		Config: cost.Config{Enabled: true},
		Rates: pricing.Rates{
			Default: pricing.ModelRate{InputPer1KUSD: 0.001, OutputPer1KUSD: 0.002},
		},
	})
	defer analytics.Close()

	stores := NewLocalStores(
		NewApprovalAdapter(approvals, BackendMemory),
		NewAuditAdapter(auditLogger, BackendSQLite),
		NewAnalyticsAdapter(analytics, BackendMemory),
	)
	profile := stores.Profile()
	if profile.Approvals != BackendMemory || profile.Audit != BackendSQLite || profile.Analytics != BackendMemory {
		t.Fatalf("unexpected profile: %#v", profile)
	}
	if profile.ConfigVersions != BackendMemory || profile.Nodes != BackendMemory {
		t.Fatalf("expected memory-backed foundations, got %#v", profile)
	}

	pending, err := stores.Approvals.Create(&model.ToolCall{
		RequestID: "approve-1",
		SessionID: "sess-1",
		ToolName:  "shell_exec",
	}, "SEC-004", time.Minute)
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
		t.Fatalf("unexpected resolution: decision=%s resolved=%#v", decision, resolved)
	}
	if len(stores.Approvals.ListHistory(10)) != 1 {
		t.Fatalf("expected resolved approval in history")
	}

	inserted := make(chan model.AuditEvent, 1)
	auditLogger.SetInsertHook(func(event model.AuditEvent) {
		inserted <- event
	})
	stores.Audit.Log(model.AuditEvent{
		Timestamp: time.Now().UTC(),
		RequestID: "audit-1",
		SessionID: "sess-1",
		Method:    "tools/call",
		ToolName:  "shell_exec",
		Decision:  model.Allow,
		Reason:    "ok",
	})
	select {
	case event := <-inserted:
		if event.RequestID != "audit-1" {
			t.Fatalf("unexpected insert hook event: %#v", event)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for audit insert")
	}
	entries, err := stores.Audit.ListRecent(10)
	if err != nil {
		t.Fatalf("list recent audit: %v", err)
	}
	if len(entries) == 0 || entries[0].RequestID != "audit-1" {
		t.Fatalf("unexpected audit entries: %#v", entries)
	}
	verified, err := stores.Audit.VerifyChain(10)
	if err != nil {
		t.Fatalf("verify audit chain: %v", err)
	}
	if !verified.OK || verified.Checked == 0 {
		t.Fatalf("unexpected audit verify result: %#v", verified)
	}

	result := stores.Analytics.Observe(&model.ToolCall{
		SessionID: "sess-1",
		Provider:  "openai",
		APIKey:    "key-1",
		Method:    "responses.create",
		Channel:   model.ChannelLHTTP,
		Identity:  map[string]string{"repo_path": "/repo/a"},
		Params:    json.RawMessage(`{"model":"gpt-5.4","input_tokens":2000,"output_tokens":1000}`),
	})
	if result.Model != "gpt-5.4" || result.Input != 2000 || result.Output != 1000 {
		t.Fatalf("unexpected analytics result: %#v", result)
	}
	snapshot := stores.Analytics.Snapshot()
	if snapshot.ActiveSessions != 1 || snapshot.ActiveRepos != 1 || snapshot.ActiveAPIKeys != 1 {
		t.Fatalf("unexpected analytics snapshot: %#v", snapshot)
	}
	if snapshot.Sessions[0].Provider != "openai" || snapshot.Sessions[0].RepoPath != "/repo/a" {
		t.Fatalf("unexpected session snapshot: %#v", snapshot.Sessions)
	}
}

func TestMemoryConfigVersionStore(t *testing.T) {
	store := NewMemoryConfigVersionStore()
	if _, err := store.Put(ConfigVersion{}); err != ErrConfigVersionRequired {
		t.Fatalf("expected ErrConfigVersionRequired, got %v", err)
	}

	olderAt := time.Date(2026, 4, 17, 10, 0, 0, 0, time.UTC)
	newerAt := olderAt.Add(5 * time.Minute)
	older, err := store.Put(ConfigVersion{
		Version:        "v1",
		ClusterID:      "prod-a",
		DeploymentMode: "clustered active-active",
		NodeID:         "worker-a",
		Source:         "dashboard",
		Hash:           "sha256:111",
		AppliedAt:      olderAt,
		Metadata:       map[string]string{"ticket": "OPS-1"},
	})
	if err != nil {
		t.Fatalf("put older config version: %v", err)
	}
	newer, err := store.Put(ConfigVersion{Version: "v2", AppliedAt: newerAt})
	if err != nil {
		t.Fatalf("put newer config version: %v", err)
	}
	older.Metadata["ticket"] = "mutated"

	fetched, ok, err := store.Get("v1")
	if err != nil || !ok {
		t.Fatalf("get v1 failed: ok=%v err=%v", ok, err)
	}
	if fetched.Metadata["ticket"] != "OPS-1" {
		t.Fatalf("metadata should be cloned, got %#v", fetched)
	}

	latest, ok, err := store.Latest()
	if err != nil || !ok {
		t.Fatalf("latest failed: ok=%v err=%v", ok, err)
	}
	if latest.Version != newer.Version {
		t.Fatalf("expected latest=%s, got %#v", newer.Version, latest)
	}

	listed, err := store.List(10)
	if err != nil {
		t.Fatalf("list config versions: %v", err)
	}
	if len(listed) != 2 || listed[0].Version != "v2" || listed[1].Version != "v1" {
		t.Fatalf("unexpected config version order: %#v", listed)
	}
}

func TestMemoryNodeRegistry(t *testing.T) {
	registry := NewMemoryNodeRegistry()
	if _, err := registry.Upsert(NodeRegistration{}); err != ErrNodeIDRequired {
		t.Fatalf("expected ErrNodeIDRequired, got %v", err)
	}

	registeredAt := time.Date(2026, 4, 17, 10, 0, 0, 0, time.UTC)
	node, err := registry.Upsert(NodeRegistration{
		NodeID:         " worker-a ",
		ClusterID:      "prod-a",
		DeploymentMode: "clustered active-active",
		Version:        "1.2.3",
		State:          NodeStateReady,
		RegisteredAt:   registeredAt,
		ListenAddrs:    []string{" 127.0.0.1:17780 ", ""},
		Channels:       []model.TrafficChannel{model.ChannelLHTTP, model.ChannelCHTTPS},
		Metadata:       map[string]string{"zone": " cn-east-1 "},
	})
	if err != nil {
		t.Fatalf("upsert node: %v", err)
	}
	if node.NodeID != "worker-a" || !node.Ready || node.State != NodeStateReady {
		t.Fatalf("unexpected normalized node: %#v", node)
	}
	if len(node.ListenAddrs) != 1 || node.ListenAddrs[0] != "127.0.0.1:17780" {
		t.Fatalf("unexpected listen addrs: %#v", node.ListenAddrs)
	}
	if node.Metadata["zone"] != "cn-east-1" {
		t.Fatalf("unexpected metadata: %#v", node.Metadata)
	}

	heartbeatAt := registeredAt.Add(30 * time.Second)
	node, err = registry.Heartbeat("worker-a", heartbeatAt)
	if err != nil {
		t.Fatalf("heartbeat node: %v", err)
	}
	if !node.LastHeartbeat.Equal(heartbeatAt) {
		t.Fatalf("unexpected heartbeat timestamp: %#v", node)
	}

	node, err = registry.SetState("worker-a", NodeStateDraining, heartbeatAt.Add(15*time.Second))
	if err != nil {
		t.Fatalf("set node state: %v", err)
	}
	if node.Ready || node.State != NodeStateDraining {
		t.Fatalf("unexpected drain state: %#v", node)
	}

	_, ok, err := registry.Get("worker-a")
	if err != nil || !ok {
		t.Fatalf("get node failed: ok=%v err=%v", ok, err)
	}
	listed, err := registry.List("prod-a", 10)
	if err != nil {
		t.Fatalf("list nodes: %v", err)
	}
	if len(listed) != 1 || listed[0].NodeID != "worker-a" {
		t.Fatalf("unexpected node list: %#v", listed)
	}

	if _, err := registry.Heartbeat("missing", time.Time{}); err != ErrNodeNotFound {
		t.Fatalf("expected ErrNodeNotFound, got %v", err)
	}
	if _, err := registry.SetState("worker-a", "", time.Time{}); err != ErrNodeStateRequired {
		t.Fatalf("expected ErrNodeStateRequired, got %v", err)
	}
}

package cp

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"indie/internal/audit"
	"indie/internal/clusterstate"
	"indie/internal/cost"
	"indie/internal/model"
	"indie/internal/pricing"
	"indie/internal/runtimeconfig"
)

func TestPolicyTemplateCatalogAndDraftCreation(t *testing.T) {
	catalog, err := loadPolicyTemplateCatalog()
	if err != nil {
		t.Fatalf("load policy template catalog: %v", err)
	}
	items := catalog.List()
	if len(items) < 3 {
		t.Fatalf("expected at least 3 policy templates, got %d", len(items))
	}
	detail, ok := catalog.Get("internet-standard")
	if !ok {
		t.Fatalf("expected internet-standard template")
	}
	if detail.RuleCount == 0 || detail.TestReport.Failed != 0 || detail.ValidateReport.HasErrors() {
		t.Fatalf("unexpected template detail: %#v", detail)
	}

	server := NewServer(Options{
		AccessToken:  "cp-token",
		Stores:       &clusterstate.Stores{Nodes: clusterstate.NewMemoryNodeRegistry()},
		RuntimeStore: NewMemoryRuntimeStore(),
		Now:          func() time.Time { return time.Date(2026, 4, 18, 8, 0, 0, 0, time.UTC) },
	})
	mux := server.buildMux()

	var listResp policyTemplateListResponse
	getJSONWithToken(t, mux, "/api/v1/policies/templates", "cp-token", &listResp)
	if len(listResp.Items) < 3 {
		t.Fatalf("expected template list, got %#v", listResp)
	}

	var detailResp PolicyTemplateDetail
	getJSONWithToken(t, mux, "/api/v1/policies/templates/internet-standard", "cp-token", &detailResp)
	if detailResp.ID != "internet-standard" || !strings.Contains(detailResp.YAMLContent, "SEC-004") {
		t.Fatalf("unexpected template detail response: %#v", detailResp)
	}

	body, err := json.Marshal(map[string]any{"draft_id": "ops-template-draft"})
	if err != nil {
		t.Fatalf("marshal template create draft request: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/policies/templates/internet-standard/drafts", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer cp-token")
	res := httptest.NewRecorder()
	mux.ServeHTTP(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("expected create draft 200, got %d body=%s", res.Code, res.Body.String())
	}
	var created policyTemplateDraftResponse
	if err := json.Unmarshal(res.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode template draft response: %v", err)
	}
	if created.Draft.DraftID != "ops-template-draft" || created.Template.ID != "internet-standard" {
		t.Fatalf("unexpected template draft response: %#v", created)
	}

	var saved PolicyDraft
	getJSONWithToken(t, mux, "/api/v1/policies/drafts/ops-template-draft", "cp-token", &saved)
	if saved.DraftID != "ops-template-draft" || saved.TestReport.Failed != 0 {
		t.Fatalf("unexpected saved draft: %#v", saved)
	}
}

func TestSidecarInventoryDetailAuditQueryAndExport(t *testing.T) {
	stores, closeStores := newTestOpsStores(t)
	defer closeStores()

	now := time.Date(2026, 4, 18, 9, 30, 0, 0, time.UTC)
	for _, node := range []clusterstate.NodeRegistration{
		{
			NodeID:         "worker-a",
			ClusterID:      "cluster-prod",
			DeploymentMode: "clustered-active-active",
			Version:        "v1.4.0",
			State:          clusterstate.NodeStateReady,
			Ready:          true,
			RegisteredAt:   now.Add(-10 * time.Minute),
			LastHeartbeat:  now.Add(-15 * time.Second),
			Metadata:       map[string]string{"console_listen": "127.0.0.1:17800"},
		},
		{
			NodeID:         "worker-b",
			ClusterID:      "cluster-prod",
			DeploymentMode: "clustered-active-active",
			Version:        "v1.4.0",
			State:          clusterstate.NodeStateDraining,
			Ready:          false,
			RegisteredAt:   now.Add(-15 * time.Minute),
			LastHeartbeat:  now.Add(-20 * time.Second),
		},
	} {
		if _, err := stores.Nodes.Upsert(node); err != nil {
			t.Fatalf("upsert node %s: %v", node.NodeID, err)
		}
	}

	runtimeStore := NewMemoryRuntimeStore()
	if _, err := runtimeStore.SavePolicyVersion(PolicyVersion{Version: "policy-v001", Sequence: 1, PublishedAt: now, PolicyHash: "hash-1", YAML: "version: 1\nrules: []"}); err != nil {
		t.Fatalf("save policy version: %v", err)
	}
	if _, err := runtimeStore.SavePublishDelivery(PublishDelivery{Version: "policy-v001", Sequence: 1, NodeID: "worker-a", Status: "APPLIED", UpdatedAt: now}); err != nil {
		t.Fatalf("save publish delivery worker-a: %v", err)
	}
	if _, err := runtimeStore.SavePublishDelivery(PublishDelivery{Version: "policy-v001", Sequence: 1, NodeID: "worker-b", Status: "SENT", UpdatedAt: now.Add(-time.Minute)}); err != nil {
		t.Fatalf("save publish delivery worker-b: %v", err)
	}

	seedAnalytics(t, stores.Analytics, now)
	seedAuditEvents(t, stores.Audit, now)

	server := NewServer(Options{
		AccessToken:       "cp-token",
		ClusterID:         "cluster-prod",
		SharedStateDriver: "sqlite",
		Stores:            stores,
		RuntimeStore:      runtimeStore,
		Now:               func() time.Time { return now },
	})
	mux := server.buildMux()

	var inventory sidecarInventoryResponse
	getJSONWithToken(t, mux, "/api/v1/sidecars?repo=app-a&policy_status=APPLIED&hours=24", "cp-token", &inventory)
	if inventory.Matched != 1 || len(inventory.Items) != 1 {
		t.Fatalf("unexpected inventory response: %#v", inventory)
	}
	if inventory.Items[0].Node.NodeID != "worker-a" || inventory.Items[0].RecentAuditTotal < 2 || inventory.Items[0].RecentCostUSD <= 0 {
		t.Fatalf("unexpected filtered inventory item: %#v", inventory.Items[0])
	}

	var detail sidecarDetailResponse
	getJSONWithToken(t, mux, "/api/v1/sidecars/worker-a?hours=24", "cp-token", &detail)
	if detail.Item.Node.NodeID != "worker-a" || detail.RecentAudit.Matched != 2 || detail.RecentCost.Sessions != 1 {
		t.Fatalf("unexpected sidecar detail: %#v", detail)
	}

	var auditResp auditQueryResponse
	getJSONWithToken(t, mux, "/api/v1/audits/query?decision=DENY&repo=app-a&hours=24", "cp-token", &auditResp)
	if auditResp.Matched != 1 || len(auditResp.Items) != 1 || auditResp.Items[0].NodeID != "worker-a" {
		t.Fatalf("unexpected audit query response: %#v", auditResp)
	}
	if auditResp.Summary.Total != 1 || len(auditResp.Summary.Nodes) == 0 || auditResp.Summary.Nodes[0].Value != "worker-a" {
		t.Fatalf("unexpected audit summary: %#v", auditResp.Summary)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/audits/export?repo=app-a&format=csv", nil)
	req.Header.Set("Authorization", "Bearer cp-token")
	res := httptest.NewRecorder()
	mux.ServeHTTP(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("expected audit export 200, got %d body=%s", res.Code, res.Body.String())
	}
	csvBody := res.Body.String()
	if !strings.Contains(csvBody, "timestamp,request_id,session_id") || !strings.Contains(csvBody, "worker-a") || !strings.Contains(csvBody, "/srv/app-a") {
		t.Fatalf("unexpected audit export csv: %s", csvBody)
	}

	var overview clusterOverviewResponse
	getJSONWithToken(t, mux, "/api/v1/cluster/overview", "cp-token", &overview)
	if overview.TemplateCount < 3 || overview.RecentAudit.Total < 3 || overview.RecentCost.ActiveSessions != 2 {
		t.Fatalf("unexpected enriched overview response: %#v", overview)
	}
}

func TestDashboardHTMLRendersOperatorViews(t *testing.T) {
	server := NewServer(Options{AccessToken: "cp-token", Stores: &clusterstate.Stores{Nodes: clusterstate.NewMemoryNodeRegistry()}})
	res := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/?token=cp-token", nil)
	server.buildMux().ServeHTTP(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", res.Code)
	}
	body := res.Body.String()
	for _, snippet := range []string{"Overview", "Contract", "Control HA", "Sidecars", "Policies", "Audit", "Settings", "/api/v1/cluster/contract", "/api/v1/control-plane/ha", "/api/v1/sidecars", "/api/v1/policies/templates", "/api/v1/audits/query", "/api/v1/settings", "/api/v1/config/versions", "/api/v1/config/rollback"} {
		if !strings.Contains(body, snippet) {
			t.Fatalf("expected dashboard html to contain %q", snippet)
		}
	}
}

func TestControlPlaneSettingsAPIAndRollback(t *testing.T) {
	root := repoRootFromTestFile(t)
	tmp := t.TempDir()
	now := time.Date(2026, 4, 18, 11, 0, 0, 0, time.UTC)
	cfg := defaultControlPlaneConfigForTest(root, tmp)
	configPath := filepath.Join(tmp, "indie.yaml")
	writeControlPlaneConfigFixture(t, configPath, cfg)
	configStore, err := runtimeconfig.NewStore(cfg.Audit.SQLitePath)
	if err != nil {
		t.Fatalf("open runtime config store: %v", err)
	}
	defer func() { _ = configStore.Close() }()
	startup, err := recordControlPlaneConfigVersion(configStore, configPath, "startup", "startup config snapshot", nil, nil, nil, 0)
	if err != nil {
		t.Fatalf("record startup config version: %v", err)
	}
	if startup.Path != "indie.yaml" {
		t.Fatalf("expected relative control-plane config version path, got %#v", startup)
	}
	server := NewServer(Options{
		AccessToken:           cfg.ControlPlane.AccessToken,
		ClusterID:             cfg.Deployment.ClusterID,
		SharedStateDriver:     cfg.SharedStateDriver(),
		Stores:                &clusterstate.Stores{Nodes: clusterstate.NewMemoryNodeRegistry()},
		RuntimeStore:          NewMemoryRuntimeStore(),
		StaleAfter:            cfg.ControlPlaneStaleAfter(),
		WebSocketPath:         cfg.ControlPlane.WebSocketPath,
		AuditIngestPath:       cfg.ControlPlane.AuditIngestPath,
		IngestMaxBatchRecords: cfg.ControlPlane.IngestMaxBatchRecords,
		PublishAckTimeout:     cfg.ControlPlanePublishAckTimeout(),
		PolicySigningKeyPath:  cfg.ControlPlane.PolicySigningKeyPath,
		PolicySigningKID:      cfg.ControlPlane.PolicySigningKID,
		PolicyPublicKeysPath:  cfg.Enterprise.Policy.PublicKeysPath,
		ConfigPath:            configPath,
		ConfigStore:           configStore,
		Config:                cfg,
		Now:                   func() time.Time { return now },
	})
	mux := server.buildMux()

	var settingsResp map[string]any
	getJSONWithToken(t, mux, "/api/v1/settings", cfg.ControlPlane.AccessToken, &settingsResp)
	if settingsResp["config_path"] == "" {
		t.Fatalf("expected config path in settings response: %#v", settingsResp)
	}

	body, err := json.Marshal(map[string]any{
		"deployment.cluster_id":        "cluster-updated",
		"control_plane.websocket_path": "/ws/restart-only",
	})
	if err != nil {
		t.Fatalf("marshal settings patch: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/settings", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+cfg.ControlPlane.AccessToken)
	res := httptest.NewRecorder()
	mux.ServeHTTP(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("expected settings update 200, got %d body=%s", res.Code, res.Body.String())
	}
	var updateResp map[string]any
	if err := json.Unmarshal(res.Body.Bytes(), &updateResp); err != nil {
		t.Fatalf("decode settings update response: %v", err)
	}
	if got := server.runtimeConfigSnapshot().Deployment.ClusterID; got != "cluster-updated" {
		t.Fatalf("expected hot-applied cluster id, got %q", got)
	}
	if got := server.runtimeConfigSnapshot().ControlPlane.WebSocketPath; got != cfg.ControlPlane.WebSocketPath {
		t.Fatalf("expected restart-only websocket path to remain %q, got %q", cfg.ControlPlane.WebSocketPath, got)
	}
	applied := updateResp["applied_runtime_fields"].([]any)
	restart := updateResp["restart_required_fields"].([]any)
	if len(applied) != 1 || applied[0].(string) != "deployment.cluster_id" {
		t.Fatalf("unexpected applied fields: %#v", applied)
	}
	if len(restart) != 1 || restart[0].(string) != "control_plane.websocket_path" {
		t.Fatalf("unexpected restart fields: %#v", restart)
	}

	var versionsResp controlPlaneConfigVersionsResponse
	getJSONWithToken(t, mux, "/api/v1/config/versions", cfg.ControlPlane.AccessToken, &versionsResp)
	if len(versionsResp.Items) < 2 {
		t.Fatalf("expected startup + update versions, got %#v", versionsResp)
	}
	if versionsResp.Items[0].DisplayPath == "" {
		t.Fatalf("expected display path on config versions response, got %#v", versionsResp.Items[0])
	}

	rollbackBody, err := json.Marshal(controlPlaneRollbackRequest{VersionID: startup.ID})
	if err != nil {
		t.Fatalf("marshal rollback request: %v", err)
	}
	rollbackReq := httptest.NewRequest(http.MethodPost, "/api/v1/config/rollback", bytes.NewReader(rollbackBody))
	rollbackReq.Header.Set("Content-Type", "application/json")
	rollbackReq.Header.Set("Authorization", "Bearer "+cfg.ControlPlane.AccessToken)
	rollbackRes := httptest.NewRecorder()
	mux.ServeHTTP(rollbackRes, rollbackReq)
	if rollbackRes.Code != http.StatusOK {
		t.Fatalf("expected rollback 200, got %d body=%s", rollbackRes.Code, rollbackRes.Body.String())
	}
	if got := server.runtimeConfigSnapshot().Deployment.ClusterID; got != cfg.Deployment.ClusterID {
		t.Fatalf("expected rollback to restore cluster id %q, got %q", cfg.Deployment.ClusterID, got)
	}
}

func newTestOpsStores(t *testing.T) (*clusterstate.Stores, func()) {
	t.Helper()
	auditLogger, err := audit.NewLogger(filepath.Join(t.TempDir(), "audit.db"), 64, 7, 1)
	if err != nil {
		t.Fatalf("create audit logger: %v", err)
	}
	analytics := cost.NewEngine(cost.Options{
		Config:      cost.Config{Enabled: true, TaskBudgetUSD: 100},
		SessionTTL:  10 * time.Minute,
		MaxSessions: 100,
		Rates:       pricing.Rates{Default: pricing.ModelRate{InputPer1KUSD: 0.01, OutputPer1KUSD: 0.03}, Models: map[string]pricing.ModelRate{}},
	})
	stores := &clusterstate.Stores{
		Audit:          clusterstate.NewAuditAdapter(auditLogger, clusterstate.BackendSQLite),
		Analytics:      clusterstate.NewAnalyticsAdapter(analytics, clusterstate.BackendMemory),
		ConfigVersions: clusterstate.NewMemoryConfigVersionStore(),
		Nodes:          clusterstate.NewMemoryNodeRegistry(),
	}
	return stores, func() {
		analytics.Close()
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := auditLogger.Close(ctx); err != nil {
			t.Fatalf("close audit logger: %v", err)
		}
	}
}

func seedAnalytics(t *testing.T, store clusterstate.AnalyticsStore, now time.Time) {
	t.Helper()
	calls := []*model.ToolCall{
		{
			SessionID: "sess-a",
			Provider:  "openai",
			APIKey:    "sk-openai-a",
			Method:    "responses.create",
			ToolName:  "responses",
			Channel:   model.ChannelLHTTP,
			Params:    mustRawJSON(map[string]any{"model": "gpt-5.4", "input_tokens": 1200, "output_tokens": 200}),
			Identity: map[string]string{
				"repo_path":       "/srv/app-a",
				"node_id":         "worker-a",
				"deployment_mode": "clustered-active-active",
			},
		},
		{
			SessionID: "sess-b",
			Provider:  "anthropic",
			APIKey:    "sk-claude-b",
			Method:    "claude_code/tool_use",
			ToolName:  "claude_code",
			Channel:   model.ChannelLIPC,
			Params:    mustRawJSON(map[string]any{"model": "claude-4.6", "input_tokens": 800, "output_tokens": 120}),
			Identity: map[string]string{
				"repo_path":       "/srv/app-b",
				"node_id":         "worker-b",
				"deployment_mode": "clustered-active-active",
			},
		},
	}
	for _, call := range calls {
		store.ObserveAt(call, now)
	}
}

func seedAuditEvents(t *testing.T, store clusterstate.AuditStore, now time.Time) {
	t.Helper()
	store.Log(model.AuditEvent{Timestamp: now.Add(-3 * time.Minute), RequestID: "req-1", SessionID: "sess-a", Repo: "/srv/app-a", NodeID: "worker-a", Protocol: "openai-compatible", Provider: "openai", Method: "responses.create", ToolName: "responses", Channel: model.ChannelLHTTP, Direction: model.DirectionRequest, Decision: model.Deny, Reason: "SEC-001"})
	store.Log(model.AuditEvent{Timestamp: now.Add(-2 * time.Minute), RequestID: "req-2", SessionID: "sess-a", Repo: "/srv/app-a", NodeID: "worker-a", Protocol: "openai-compatible", Provider: "openai", Method: "responses.create", ToolName: "responses", Channel: model.ChannelLHTTP, Direction: model.DirectionRequest, Decision: model.Allow, Reason: "ALLOW_STANDARD"})
	store.Log(model.AuditEvent{Timestamp: now.Add(-1 * time.Minute), RequestID: "req-3", SessionID: "sess-b", Repo: "/srv/app-b", NodeID: "worker-b", Protocol: "claude-code", Provider: "anthropic", Method: "claude_code/tool_use", ToolName: "claude_code", Channel: model.ChannelLIPC, Direction: model.DirectionRequest, Decision: model.Approve, Reason: "SEC-014"})
	eventually(t, 2*time.Second, "seed audit events visible", func() bool {
		items, err := store.ListRecent(10)
		return err == nil && len(items) >= 3
	})
}

func mustRawJSON(value any) json.RawMessage {
	data, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return data
}

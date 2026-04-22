package dashboard

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"indie/internal/approval"
	"indie/internal/consoleauth"
	"indie/internal/cost"
	"indie/internal/model"
	"indie/internal/runtimeconfig"
	"indie/internal/semantic"
)

func TestWithAuthRejectsQueryTokenOnAPI(t *testing.T) {
	s := &Server{accessToken: "secret-token"}
	h := s.withAuth(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})

	req := httptest.NewRequest(http.MethodGet, "/api/metrics?token=secret-token", nil)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rr.Code)
	}
}

func TestWithAuthBootstrapCookieOnRoot(t *testing.T) {
	s := &Server{accessToken: "secret-token"}
	h := s.withAuth(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/?token=secret-token", nil)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	if rr.Code != http.StatusFound {
		t.Fatalf("expected 302 redirect, got %d", rr.Code)
	}
	if loc := rr.Header().Get("Location"); loc != "/" {
		t.Fatalf("unexpected redirect location: %q", loc)
	}
	if !strings.Contains(rr.Header().Get("Set-Cookie"), authCookieName+"=") {
		t.Fatalf("expected auth cookie to be set")
	}
}

func TestWithAuthAcceptsCookieOnAPI(t *testing.T) {
	s := &Server{accessToken: "secret-token"}
	h := s.withAuth(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})

	req := httptest.NewRequest(http.MethodGet, "/api/metrics", nil)
	req.AddCookie(&http.Cookie{
		Name:  authCookieName,
		Value: "secret-token",
	})
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	if rr.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", rr.Code)
	}
}

func TestHandleAuthLoginSetsCookie(t *testing.T) {
	s := &Server{accessToken: "secret-token"}
	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", bytes.NewBufferString(`{"token":"secret-token"}`))
	rr := httptest.NewRecorder()
	s.handleAuthLogin(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}
	if !strings.Contains(rr.Header().Get("Set-Cookie"), authCookieName+"=") {
		t.Fatalf("expected auth cookie to be set")
	}
}

func TestHandleAuthLoginRejectsBadToken(t *testing.T) {
	s := &Server{accessToken: "secret-token"}
	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", bytes.NewBufferString(`{"token":"wrong"}`))
	rr := httptest.NewRecorder()
	s.handleAuthLogin(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rr.Code)
	}
}

func TestWithAuthLegacyTokenViewerPassesAdminWrapper(t *testing.T) {
	s := &Server{accessToken: "secret-token"}
	h := s.withAuth(s.withAdmin(func(w http.ResponseWriter, r *http.Request) {
		viewer, ok := viewerFromContext(r.Context())
		if !ok {
			t.Fatal("expected viewer in request context")
		}
		if !isLegacyTokenViewer(viewer) {
			t.Fatalf("expected legacy token viewer, got %#v", viewer)
		}
		w.WriteHeader(http.StatusNoContent)
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/settings", nil)
	req.AddCookie(&http.Cookie{Name: authCookieName, Value: "secret-token"})
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	if rr.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", rr.Code)
	}
}

func TestHandleAuthMeReturnsLegacyTokenMode(t *testing.T) {
	s := &Server{accessToken: "secret-token"}
	h := s.withAuth(s.handleAuthMe)

	req := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	req.AddCookie(&http.Cookie{Name: authCookieName, Value: "secret-token"})
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}
	var payload map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if payload["mode"] != "token" {
		t.Fatalf("expected token mode, got %#v", payload["mode"])
	}
	if payload["legacy_token"] != true {
		t.Fatalf("expected legacy_token=true, got %#v", payload["legacy_token"])
	}
}

func TestWithAdminRejectsMemberViewer(t *testing.T) {
	s := &Server{}
	h := s.withAdmin(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})

	req := httptest.NewRequest(http.MethodGet, "/api/settings", nil)
	req = withViewer(req, consoleauth.Viewer{User: runtimeconfig.ConsoleUser{ID: 42, Username: "member-a", Role: runtimeconfig.ConsoleUserRoleMember}})
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	if rr.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", rr.Code)
	}
}

func TestIndexHTMLContainsTrafficHotspotHelpers(t *testing.T) {
	if !strings.Contains(indexHTML, "function inferAuditProvider(item)") {
		t.Fatalf("expected index HTML to define inferAuditProvider for traffic hotspots")
	}
	if !strings.Contains(indexHTML, "function inferAuditProtocol(item)") {
		t.Fatalf("expected index HTML to define inferAuditProtocol for traffic hotspots")
	}
	if !strings.Contains(indexHTML, "function renderTrafficHotspots(filtered)") {
		t.Fatalf("expected index HTML to define renderTrafficHotspots")
	}
	if !strings.Contains(indexHTML, "function summarizeCountMap(map, limit)") {
		t.Fatalf("expected index HTML to define summarizeCountMap for model rollups")
	}
	if !strings.Contains(indexHTML, "Active Models") {
		t.Fatalf("expected index HTML to render Active Models hotspot")
	}
	if strings.Count(indexHTML, "<th>Models</th>") < 2 {
		t.Fatalf("expected index HTML to render Models columns for API key and repo cost tables")
	}
}

func jsFunctionBody(t *testing.T, src, name string) string {
	t.Helper()
	marker := "function " + name + "("
	start := strings.Index(src, marker)
	if start < 0 {
		t.Fatalf("expected index HTML to define %s", name)
	}
	braceOffset := strings.Index(src[start:], "{")
	if braceOffset < 0 {
		t.Fatalf("expected %s to have a function body", name)
	}
	depth := 1
	bodyStart := start + braceOffset + 1
	for i := bodyStart; i < len(src); i++ {
		switch src[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return src[bodyStart:i]
			}
		}
	}
	t.Fatalf("expected %s to terminate", name)
	return ""
}

func TestIndexHTMLInferenceHelpersDoNotMutuallyRecurse(t *testing.T) {
	protocolHintBody := jsFunctionBody(t, indexHTML, "auditProtocolHint")
	providerHintBody := jsFunctionBody(t, indexHTML, "auditProviderHint")
	protocolBody := jsFunctionBody(t, indexHTML, "inferAuditProtocol")
	providerBody := jsFunctionBody(t, indexHTML, "inferAuditProvider")

	if strings.Contains(protocolHintBody, "inferAuditProvider(") {
		t.Fatalf("expected auditProtocolHint to avoid inferAuditProvider recursion")
	}
	if strings.Contains(providerHintBody, "inferAuditProtocol(") {
		t.Fatalf("expected auditProviderHint to avoid inferAuditProtocol recursion")
	}
	if strings.Contains(protocolBody, "inferAuditProvider(") {
		t.Fatalf("expected inferAuditProtocol to rely on hint helpers, not inferAuditProvider")
	}
	if strings.Contains(providerBody, "inferAuditProtocol(") {
		t.Fatalf("expected inferAuditProvider to rely on hint helpers, not inferAuditProtocol")
	}
}

func TestIndexHTMLContainsBilingualDashboardHooks(t *testing.T) {
	checks := []string{
		"function bilingualLabel(v)",
		"function bilingualRuntimeMessage(msg)",
		"function applyLanguageControl()",
		"function setLanguageMode(mode, opts)",
		"id=\"language_switch\"",
		"lang-chip",
		"总览",
		"轮换访问令牌",
		"Traffic Details",
	}
	for _, needle := range checks {
		if !strings.Contains(indexHTML, needle) {
			t.Fatalf("expected bilingual dashboard HTML to contain %q", needle)
		}
	}
}

func TestHandleUISchema(t *testing.T) {
	s := &Server{}
	req := httptest.NewRequest(http.MethodGet, "/api/ui/schema", nil)
	rr := httptest.NewRecorder()
	s.handleUISchema(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}

	var body map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if body["title"] == "" {
		t.Fatalf("expected non-empty title")
	}
	endpoints, ok := body["endpoints"].(map[string]any)
	if !ok {
		t.Fatalf("expected endpoints map in schema")
	}
	if endpoints["overview"] != "/api/overview" {
		t.Fatalf("expected overview endpoint in schema, got %v", endpoints["overview"])
	}
	if endpoints["export_approvals_history"] != "/api/approvals/history/export?limit=50000" {
		t.Fatalf("expected export_approvals_history endpoint in schema, got %v", endpoints["export_approvals_history"])
	}
	if endpoints["settings"] != "/api/settings" {
		t.Fatalf("expected settings endpoint in schema, got %v", endpoints["settings"])
	}
	if endpoints["runtime_baseline"] != "/api/runtime/baseline" {
		t.Fatalf("expected runtime_baseline endpoint in schema, got %v", endpoints["runtime_baseline"])
	}
	if endpoints["system"] != "/api/system" {
		t.Fatalf("expected system endpoint in schema, got %v", endpoints["system"])
	}
	if endpoints["restart_service"] != "/api/restart" {
		t.Fatalf("expected restart_service endpoint in schema, got %v", endpoints["restart_service"])
	}
}

func TestHandleSettingsUsesProvider(t *testing.T) {
	s := &Server{}
	s.SetSettingsProvider(func() map[string]any {
		return map[string]any{
			"mode": "strict",
		}
	})
	req := httptest.NewRequest(http.MethodGet, "/api/settings", nil)
	rr := httptest.NewRecorder()
	s.handleSettings(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if body["mode"] != "strict" {
		t.Fatalf("expected provider setting mode=strict, got %v", body["mode"])
	}
}

func TestHandleSystemUsesProvider(t *testing.T) {
	s := &Server{}
	s.SetSystemProvider(func() map[string]any {
		return map[string]any{
			"pricing": map[string]any{"remote_enabled": true},
		}
	})
	req := httptest.NewRequest(http.MethodGet, "/api/system", nil)
	rr := httptest.NewRecorder()
	s.handleSystem(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	pricing, ok := body["pricing"].(map[string]any)
	if !ok || pricing["remote_enabled"] != true {
		t.Fatalf("expected pricing.remote_enabled=true, got %#v", body)
	}
}

func TestHandleSettingsPostUsesUpdater(t *testing.T) {
	s := &Server{}
	s.SetSettingsUpdater(func(changes map[string]any) (map[string]any, error) {
		if got := changes["mode"]; got != "observation" {
			t.Fatalf("expected mode=observation, got %v", got)
		}
		return map[string]any{
			"ok":             true,
			"changed_fields": []string{"mode"},
		}, nil
	})
	req := httptest.NewRequest(http.MethodPost, "/api/settings", bytes.NewBufferString(`{"changes":{"mode":"observation"}}`))
	rr := httptest.NewRecorder()
	s.handleSettings(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if ok, _ := body["ok"].(bool); !ok {
		t.Fatalf("expected ok=true, got %v", body["ok"])
	}
}

func TestHandleSettingsPostUpdaterBadRequest(t *testing.T) {
	s := &Server{}
	s.SetSettingsUpdater(func(map[string]any) (map[string]any, error) {
		return nil, fmt.Errorf("%w: invalid field", ErrBadSettingsRequest)
	})
	req := httptest.NewRequest(http.MethodPost, "/api/settings", bytes.NewBufferString(`{"changes":{"mode":"bad"}}`))
	rr := httptest.NewRecorder()
	s.handleSettings(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestHandleSettingsPostRequiresUpdater(t *testing.T) {
	s := &Server{}
	req := httptest.NewRequest(http.MethodPost, "/api/settings", bytes.NewBufferString(`{"changes":{"mode":"strict"}}`))
	rr := httptest.NewRecorder()
	s.handleSettings(rr, req)
	if rr.Code != http.StatusNotImplemented {
		t.Fatalf("expected 501, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestHandleRestartRequiresHook(t *testing.T) {
	s := &Server{}
	req := httptest.NewRequest(http.MethodPost, "/api/restart", bytes.NewBufferString(`{"reason":"test"}`))
	rr := httptest.NewRecorder()
	s.handleRestart(rr, req)
	if rr.Code != http.StatusNotImplemented {
		t.Fatalf("expected 501, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestHandleRestartInvokesHook(t *testing.T) {
	s := &Server{}
	called := false
	gotReason := ""
	s.SetRestartHook(func(reason string) error {
		called = true
		gotReason = reason
		return nil
	})

	req := httptest.NewRequest(http.MethodPost, "/api/restart", bytes.NewBufferString(`{"reason":"manual-test"}`))
	rr := httptest.NewRecorder()
	s.handleRestart(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}
	if !called {
		t.Fatalf("expected restart hook to be called")
	}
	if gotReason != "manual-test" {
		t.Fatalf("expected reason manual-test, got %q", gotReason)
	}
}

func TestUISchemaAuditColumnsIncludeExpectedSecurityAndIdentityFields(t *testing.T) {
	schema := defaultUISchema()
	var audits uiTable
	found := false
	for _, table := range schema.Tables {
		if table.ID == "audits" {
			audits = table
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("audits table not found in UI schema")
	}
	required := map[string]bool{
		"protocol":      false,
		"provider":      false,
		"api_key":       false,
		"channel":       false,
		"direction":     false,
		"mask_status":   false,
		"unmask_status": false,
	}
	for _, col := range audits.Columns {
		if _, ok := required[col.Key]; ok {
			required[col.Key] = true
		}
	}
	for key, ok := range required {
		if !ok {
			t.Fatalf("expected audits schema to contain column %s", key)
		}
	}
}

func TestEnrichAuditEventsWithCost(t *testing.T) {
	in := []model.AuditEvent{
		{
			RequestID: "r1",
			SessionID: "s1",
			Method:    "http/request",
			ToolName:  "fs_read",
		},
		{
			RequestID: "r2",
			SessionID: "s2",
			Method:    "claude_code/tool_use",
			ToolName:  "shell_exec",
		},
	}

	snap := cost.Snapshot{
		Sessions: []cost.SessionSnapshot{
			{
				SessionID: "s1",
				Protocol:  "openai_compatible",
				Provider:  "openai",
				APIKey:    "sk-openai-1",
			},
		},
	}

	got := enrichAuditEventsWithCost(in, snap)
	if len(got) != 2 {
		t.Fatalf("expected 2 items, got %d", len(got))
	}
	if got[0].Protocol != "openai_compatible" || got[0].Provider != "openai" || got[0].APIKey != "sk-openai-1" {
		t.Fatalf("unexpected enriched item: %#v", got[0])
	}
	if got[1].Protocol != "claude_code" {
		t.Fatalf("expected fallback protocol claude_code, got %q", got[1].Protocol)
	}
}

func TestHandleOverviewWithNilDeps(t *testing.T) {
	s := &Server{}
	req := httptest.NewRequest(http.MethodGet, "/api/overview", nil)
	rr := httptest.NewRecorder()
	s.handleOverview(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
	body := rr.Body.String()
	for _, expected := range []string{`"metrics"`, `"cost"`, `"semantic"`, `"audits"`, `"approvals"`, `"approvals_history"`} {
		if !strings.Contains(body, expected) {
			t.Fatalf("expected overview body to include %s, got %s", expected, body)
		}
	}
}

func TestHandleOverviewRejectsInvalidApprovalHistoryFilter(t *testing.T) {
	s := &Server{}
	req := httptest.NewRequest(http.MethodGet, "/api/overview?approvals_history_status=BAD", nil)
	rr := httptest.NewRecorder()
	s.handleOverview(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid filter, got %d", rr.Code)
	}
}

func TestHandleApprovalHistoryFilters(t *testing.T) {
	store := approval.NewStore()
	defer store.Close()

	approved := mustCreateResolvedApproval(t, store, "req-approved", model.Allow)
	_ = mustCreateResolvedApproval(t, store, "req-denied", model.Deny)
	mustCreatePendingApproval(t, store, "req-pending")

	s := &Server{approvals: store}
	req := httptest.NewRequest(http.MethodGet, "/api/approvals/history?status=APPROVED&limit=10", nil)
	rr := httptest.NewRecorder()
	s.handleApprovalHistory(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}
	var body struct {
		Items []approval.Pending `json:"items"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if len(body.Items) != 1 {
		t.Fatalf("expected one filtered item, got %d", len(body.Items))
	}
	if body.Items[0].RequestID != approved.RequestID {
		t.Fatalf("unexpected filtered item: %s", body.Items[0].RequestID)
	}

	badReq := httptest.NewRequest(http.MethodGet, "/api/approvals/history?status=INVALID", nil)
	badRR := httptest.NewRecorder()
	s.handleApprovalHistory(badRR, badReq)
	if badRR.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid status filter, got %d", badRR.Code)
	}
}

func TestHandleApprovalHistoryExport(t *testing.T) {
	store := approval.NewStore()
	defer store.Close()

	approved := mustCreateResolvedApproval(t, store, "req-export-approved", model.Allow)
	denied := mustCreateResolvedApproval(t, store, "req-export-denied", model.Deny)

	s := &Server{approvals: store}
	req := httptest.NewRequest(http.MethodGet, "/api/approvals/history/export?status=DENIED&limit=10", nil)
	rr := httptest.NewRecorder()
	s.handleApprovalHistoryExport(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}
	if ct := rr.Header().Get("Content-Type"); !strings.Contains(ct, "application/x-ndjson") {
		t.Fatalf("unexpected content-type: %s", ct)
	}
	body := rr.Body.String()
	if !strings.Contains(body, denied.RequestID) {
		t.Fatalf("expected export to include denied request %s", denied.RequestID)
	}
	if strings.Contains(body, approved.RequestID) {
		t.Fatalf("expected export to exclude approved request %s", approved.RequestID)
	}
}

func mustCreatePendingApproval(t *testing.T, store *approval.Store, requestID string) approval.Pending {
	t.Helper()
	p, err := store.Create(&model.ToolCall{
		RequestID: requestID,
		SessionID: "s-" + requestID,
		ToolName:  "shell_exec",
	}, "SEC-004", 0)
	if err != nil {
		t.Fatalf("create pending approval %s: %v", requestID, err)
	}
	return p
}

func mustCreateResolvedApproval(t *testing.T, store *approval.Store, requestID string, decision model.Decision) approval.Pending {
	t.Helper()
	p := mustCreatePendingApproval(t, store, requestID)
	time.Sleep(5 * time.Millisecond)
	resolved, err := store.Resolve(p.RequestID, p.Nonce, decision)
	if err != nil {
		t.Fatalf("resolve approval %s: %v", requestID, err)
	}
	return resolved
}

func TestFilterAuditEventsByQuery(t *testing.T) {
	now := time.Now().UTC()
	items := []model.AuditEvent{
		{
			Timestamp: now.Add(-2 * time.Minute),
			RequestID: "r-1",
			SessionID: "s-openai",
			Protocol:  "openai_compatible",
			Provider:  "openai",
			Method:    "http/request",
			ToolName:  "https_connect",
			Channel:   model.ChannelCHTTPS,
			Decision:  model.Deny,
			Reason:    "C_HTTPS_UNKNOWN_EGRESS:DOMAIN_NOT_ALLOWLISTED:bad.example.com",
		},
		{
			Timestamp: now.Add(-1 * time.Minute),
			RequestID: "r-2",
			SessionID: "s-claude",
			Protocol:  "claude_code",
			Provider:  "claude",
			Method:    "tools/call",
			ToolName:  "read_file",
			Channel:   model.ChannelLIPC,
			Decision:  model.Allow,
			Reason:    "SEC-ALLOW-000",
		},
	}

	values := url.Values{
		"channel":  []string{"C-HTTPS"},
		"decision": []string{"DENY"},
	}
	filtered, err := filterAuditEventsByQuery(items, values)
	if err != nil {
		t.Fatalf("filter by channel+decision: %v", err)
	}
	if len(filtered) != 1 || filtered[0].RequestID != "r-1" {
		t.Fatalf("unexpected filtered result: %#v", filtered)
	}

	values = url.Values{
		"provider": []string{"claude"},
		"window":   []string{"10m"},
	}
	filtered, err = filterAuditEventsByQuery(items, values)
	if err != nil {
		t.Fatalf("filter by provider+window: %v", err)
	}
	if len(filtered) != 1 || filtered[0].RequestID != "r-2" {
		t.Fatalf("unexpected provider filter result: %#v", filtered)
	}

	if _, err := filterAuditEventsByQuery(items, url.Values{"window": []string{"bad-window"}}); err == nil {
		t.Fatalf("expected invalid window to return error")
	}
}

func TestPaginateAuditEventsHighVolumeStability(t *testing.T) {
	base := time.Now().UTC()
	items := make([]model.AuditEvent, 0, 10000)
	for i := 0; i < 10000; i++ {
		items = append(items, model.AuditEvent{
			Timestamp: base.Add(time.Duration(i) * time.Second),
			RequestID: fmt.Sprintf("req-%05d", i),
			SessionID: fmt.Sprintf("s-%02d", i%37),
			Channel:   model.ChannelCHTTPS,
			Decision:  model.Allow,
			Method:    "https/connect",
			ToolName:  "https_connect",
		})
	}

	page1, total1, hasMore1 := paginateAuditEvents(items, 1, 128)
	page2, total2, hasMore2 := paginateAuditEvents(items, 2, 128)
	lastPage, totalLast, hasMoreLast := paginateAuditEvents(items, 79, 128)

	if total1 != 10000 || total2 != 10000 || totalLast != 10000 {
		t.Fatalf("unexpected totals: %d/%d/%d", total1, total2, totalLast)
	}
	if len(page1) != 128 || len(page2) != 128 {
		t.Fatalf("unexpected page lengths: %d/%d", len(page1), len(page2))
	}
	if !hasMore1 || !hasMore2 {
		t.Fatalf("expected has_more=true on first pages")
	}
	if hasMoreLast {
		t.Fatalf("expected last page has_more=false")
	}
	if len(lastPage) != 16 {
		t.Fatalf("expected tail page length=16, got %d", len(lastPage))
	}

	seen := make(map[string]struct{}, len(page1)+len(page2))
	for _, item := range append(page1, page2...) {
		if _, ok := seen[item.RequestID]; ok {
			t.Fatalf("duplicate request id across pages: %s", item.RequestID)
		}
		seen[item.RequestID] = struct{}{}
	}
}

func TestPaginateTrafficEventsHighVolumeStability(t *testing.T) {
	base := time.Now().UTC()
	items := make([]model.AuditEvent, 0, 12000)
	for i := 0; i < 12000; i++ {
		items = append(items, model.AuditEvent{
			Timestamp: base.Add(time.Duration(i) * time.Second),
			RequestID: fmt.Sprintf("traffic-%05d", i),
			SessionID: fmt.Sprintf("ts-%02d", i%51),
			Channel:   model.ChannelCHTTPS,
			Decision:  model.Allow,
			Method:    "https/connect",
			ToolName:  "https_connect",
		})
	}

	traffic := filterTrafficAuditEvents(items)
	page1, total1, hasMore1 := paginateAuditEvents(traffic, 1, 200)
	page2, total2, hasMore2 := paginateAuditEvents(traffic, 2, 200)
	lastPage, totalLast, hasMoreLast := paginateAuditEvents(traffic, 60, 200)

	if total1 != 12000 || total2 != 12000 || totalLast != 12000 {
		t.Fatalf("unexpected totals: %d/%d/%d", total1, total2, totalLast)
	}
	if len(page1) != 200 || len(page2) != 200 {
		t.Fatalf("unexpected page lengths: %d/%d", len(page1), len(page2))
	}
	if !hasMore1 || !hasMore2 {
		t.Fatalf("expected has_more=true on early traffic pages")
	}
	if hasMoreLast {
		t.Fatalf("expected last traffic page has_more=false")
	}
	if len(lastPage) != 200 {
		t.Fatalf("expected tail page length=200, got %d", len(lastPage))
	}
	if page1[0].RequestID == page2[0].RequestID {
		t.Fatalf("expected different page slices, got duplicate request %s", page1[0].RequestID)
	}
}

func TestHandleSemanticAlertsIncludesBlockedItems(t *testing.T) {
	eng := semantic.NewEngine(semantic.Options{
		Config:      semantic.Config{Enabled: true, WindowSeconds: 300, RiskThreshold: 10, RiskyBurst: 4},
		QueueSize:   8,
		Workers:     1,
		SessionTTL:  5 * time.Minute,
		MaxSessions: 10,
	})
	defer eng.Close()
	eng.BlockSession("sem-dashboard", "drift detected", "req-1", "shell_exec", 11)

	s := &Server{semantic: eng}
	req := httptest.NewRequest(http.MethodGet, "/api/semantic/alerts", nil)
	rr := httptest.NewRecorder()
	s.handleSemanticAlerts(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	blocked, ok := body["blocked_items"].([]any)
	if !ok || len(blocked) != 1 {
		t.Fatalf("expected one blocked item, got %#v", body["blocked_items"])
	}
}

func TestHandleSemanticUnblock(t *testing.T) {
	eng := semantic.NewEngine(semantic.Options{
		Config:      semantic.Config{Enabled: true, WindowSeconds: 300, RiskThreshold: 10, RiskyBurst: 4},
		QueueSize:   8,
		Workers:     1,
		SessionTTL:  5 * time.Minute,
		MaxSessions: 10,
	})
	defer eng.Close()
	eng.BlockSession("sem-dashboard", "drift detected", "req-1", "shell_exec", 11)

	s := &Server{semantic: eng}
	req := httptest.NewRequest(http.MethodPost, "/api/semantic/unblock", bytes.NewBufferString(`{"session_id":"sem-dashboard"}`))
	rr := httptest.NewRecorder()
	s.handleSemanticUnblock(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}
	if blocked, _ := eng.IsBlocked("sem-dashboard"); blocked {
		t.Fatalf("expected blocked session to be cleared")
	}
}

func TestIndexHTMLContainsPolicyOpsPanel(t *testing.T) {
	checks := []string{
		"Policy Ops",
		"policy_suggestion_actions",
		"function renderPolicyOps()",
		"/api/policy/suggestions/promote",
		"/api/config/rollback",
	}
	for _, needle := range checks {
		if !strings.Contains(indexHTML, needle) {
			t.Fatalf("expected index HTML to contain %q", needle)
		}
	}
}

func TestHandleUISchemaIncludesPolicyEndpoints(t *testing.T) {
	schema := defaultUISchema()
	if schema.Endpoints["config_versions"] != "/api/config/versions" {
		t.Fatalf("expected config_versions endpoint, got %q", schema.Endpoints["config_versions"])
	}
	if schema.Endpoints["policy_suggestions"] != "/api/policy/suggestions" {
		t.Fatalf("expected policy_suggestions endpoint, got %q", schema.Endpoints["policy_suggestions"])
	}
	if schema.Endpoints["policy_action"] != "/api/policy/suggestions/action" {
		t.Fatalf("expected policy_action endpoint, got %q", schema.Endpoints["policy_action"])
	}
}

func TestHandleRuntimeBaselineRequiresProvider(t *testing.T) {
	s := &Server{}
	req := httptest.NewRequest(http.MethodGet, "/api/runtime/baseline", nil)
	rr := httptest.NewRecorder()
	s.handleRuntimeBaseline(rr, req)
	if rr.Code != http.StatusNotImplemented {
		t.Fatalf("expected 501, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestHandleRuntimeBaselineUsesProvider(t *testing.T) {
	s := &Server{}
	s.SetRuntimeBaselineProvider(func() (map[string]any, error) {
		return map[string]any{
			"ok": true,
			"current": map[string]any{
				"documents": map[string]any{
					"dashboard.runtime_settings": map[string]any{"mode": "strict"},
				},
			},
		}, nil
	})
	req := httptest.NewRequest(http.MethodGet, "/api/runtime/baseline", nil)
	rr := httptest.NewRecorder()
	s.handleRuntimeBaseline(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if ok, _ := body["ok"].(bool); !ok {
		t.Fatalf("expected ok=true, got %#v", body)
	}
}

func TestIndexHTMLContainsRuntimeBaselinePanel(t *testing.T) {
	checks := []string{
		"Runtime Baseline",
		"function renderRuntimeBaselinePanel()",
		"runtime_baseline_panel",
		"btn_runtime_baseline_copy",
	}
	for _, needle := range checks {
		if !strings.Contains(indexHTML, needle) {
			t.Fatalf("expected index HTML to contain %q", needle)
		}
	}
}

func TestHandleConfigVersionsUsesProvider(t *testing.T) {
	s := &Server{}
	s.SetConfigVersionsProvider(func(scope string, limit int) (map[string]any, error) {
		if scope != "config" {
			t.Fatalf("expected scope=config, got %q", scope)
		}
		if limit != 25 {
			t.Fatalf("expected limit=25, got %d", limit)
		}
		return map[string]any{"items": []map[string]any{{"id": 7}}}, nil
	})
	req := httptest.NewRequest(http.MethodGet, "/api/config/versions?scope=config&limit=25", nil)
	rr := httptest.NewRecorder()
	s.handleConfigVersions(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	items, ok := body["items"].([]any)
	if !ok || len(items) != 1 {
		t.Fatalf("expected one item, got %#v", body)
	}
}

func TestHandleConfigRollbackRequiresHook(t *testing.T) {
	s := &Server{}
	req := httptest.NewRequest(http.MethodPost, "/api/config/rollback", bytes.NewBufferString(`{"version_id":3}`))
	rr := httptest.NewRecorder()
	s.handleConfigRollback(rr, req)
	if rr.Code != http.StatusNotImplemented {
		t.Fatalf("expected 501, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestHandlePolicySuggestionsUsesProvider(t *testing.T) {
	s := &Server{}
	s.SetPolicySuggestionsProvider(func(status string, limit int) (map[string]any, error) {
		if status != "pending_review" {
			t.Fatalf("expected status=pending_review, got %q", status)
		}
		if limit != 10 {
			t.Fatalf("expected limit=10, got %d", limit)
		}
		return map[string]any{"items": []map[string]any{{"id": 9, "status": status}}}, nil
	})
	req := httptest.NewRequest(http.MethodGet, "/api/policy/suggestions?status=pending_review&limit=10", nil)
	rr := httptest.NewRecorder()
	s.handlePolicySuggestions(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestHandlePolicySuggestionPromoteRequiresEvidenceKey(t *testing.T) {
	s := &Server{}
	s.SetPolicySuggestionPromoteHook(func(PolicySuggestionPromoteRequest) (map[string]any, error) {
		return map[string]any{"ok": true}, nil
	})
	req := httptest.NewRequest(http.MethodPost, "/api/policy/suggestions/promote", bytes.NewBufferString(`{"mode":"guardrail"}`))
	rr := httptest.NewRecorder()
	s.handlePolicySuggestionPromote(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestHandlePolicySuggestionActionUsesHook(t *testing.T) {
	s := &Server{}
	s.SetPolicySuggestionActionHook(func(req PolicySuggestionActionRequest) (map[string]any, error) {
		if req.ID != 12 || req.Action != "validate" {
			t.Fatalf("unexpected request: %#v", req)
		}
		return map[string]any{"ok": true, "item": map[string]any{"id": req.ID, "status": "validated"}}, nil
	})
	req := httptest.NewRequest(http.MethodPost, "/api/policy/suggestions/action", bytes.NewBufferString(`{"id":12,"action":"validate"}`))
	rr := httptest.NewRecorder()
	s.handlePolicySuggestionAction(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestHandleUpstreamGovernanceRequiresProvider(t *testing.T) {
	s := &Server{}
	req := httptest.NewRequest(http.MethodGet, "/api/upstream/governance", nil)
	rr := httptest.NewRecorder()
	s.handleUpstreamGovernance(rr, req)
	if rr.Code != http.StatusNotImplemented {
		t.Fatalf("expected 501, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestHandleUpstreamGovernanceUsesProvider(t *testing.T) {
	s := &Server{}
	s.SetUpstreamGovernanceProvider(func() (map[string]any, error) {
		return map[string]any{
			"ok": true,
			"document": map[string]any{
				"enabled": true,
			},
		}, nil
	})
	req := httptest.NewRequest(http.MethodGet, "/api/upstream/governance", nil)
	rr := httptest.NewRecorder()
	s.handleUpstreamGovernance(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestHandleUpstreamGovernancePostUsesUpdater(t *testing.T) {
	s := &Server{}
	s.SetUpstreamGovernanceUpdater(func(payload map[string]any) (map[string]any, error) {
		doc, _ := payload["document"].(map[string]any)
		if got := doc["enabled"]; got != true {
			t.Fatalf("expected enabled=true, got %#v", payload)
		}
		return map[string]any{"ok": true}, nil
	})
	req := httptest.NewRequest(http.MethodPost, "/api/upstream/governance", bytes.NewBufferString(`{"document":{"enabled":true}}`))
	rr := httptest.NewRecorder()
	s.handleUpstreamGovernance(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestHandleUISchemaIncludesUpstreamGovernanceEndpoint(t *testing.T) {
	schema := defaultUISchema()
	if schema.Endpoints["upstream_governance"] != "/api/upstream/governance" {
		t.Fatalf("expected upstream_governance endpoint, got %q", schema.Endpoints["upstream_governance"])
	}
	if schema.Endpoints["transparent_interception"] != "/api/transparent/interception" {
		t.Fatalf("expected transparent_interception endpoint, got %q", schema.Endpoints["transparent_interception"])
	}
}

func TestHandleTransparentInterceptionRequiresProvider(t *testing.T) {
	s := &Server{}
	req := httptest.NewRequest(http.MethodGet, "/api/transparent/interception", nil)
	rr := httptest.NewRecorder()
	s.handleTransparentInterception(rr, req)
	if rr.Code != http.StatusNotImplemented {
		t.Fatalf("expected 501, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestHandleTransparentInterceptionUsesProvider(t *testing.T) {
	s := &Server{}
	s.SetTransparentInterceptionProvider(func() (map[string]any, error) {
		return map[string]any{
			"ok": true,
			"document": map[string]any{
				"enabled": true,
			},
		}, nil
	})
	req := httptest.NewRequest(http.MethodGet, "/api/transparent/interception", nil)
	rr := httptest.NewRecorder()
	s.handleTransparentInterception(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestHandleTransparentInterceptionPostUsesUpdater(t *testing.T) {
	s := &Server{}
	s.SetTransparentInterceptionUpdater(func(payload map[string]any) (map[string]any, error) {
		doc, _ := payload["document"].(map[string]any)
		if got := doc["enabled"]; got != true {
			t.Fatalf("expected enabled=true, got %#v", payload)
		}
		return map[string]any{"ok": true}, nil
	})
	req := httptest.NewRequest(http.MethodPost, "/api/transparent/interception", bytes.NewBufferString(`{"document":{"enabled":true}}`))
	rr := httptest.NewRecorder()
	s.handleTransparentInterception(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}
}

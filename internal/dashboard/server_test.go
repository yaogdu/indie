package dashboard

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"indie/internal/approval"
	"indie/internal/model"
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

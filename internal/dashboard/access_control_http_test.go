package dashboard

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"indie/internal/consoleauth"
	"indie/internal/runtimeconfig"
)

func newAccessControlTestServer(t *testing.T) (*Server, *consoleauth.Service, *runtimeconfig.Store, *map[string]any) {
	t.Helper()
	store, err := runtimeconfig.NewStore(filepath.Join(t.TempDir(), "runtime.db"))
	if err != nil {
		t.Fatalf("new runtime store: %v", err)
	}
	service := consoleauth.New(store, time.Hour)
	if err := service.EnsureBootstrapAdmin(context.Background()); err != nil {
		t.Fatalf("ensure bootstrap admin: %v", err)
	}
	governanceDoc := map[string]any{
		"deployment_intent":         "workstation",
		"admission_mode":            "allow_all",
		"unknown_credential_policy": "observe",
	}
	s := NewServer("", "", nil, nil, nil, nil, nil)
	s.SetConsoleAuth(service)
	s.SetAccessGovernanceProvider(func() (map[string]any, error) {
		return map[string]any{
			"ok":       true,
			"document": map[string]any{"deployment_intent": governanceDoc["deployment_intent"], "admission_mode": governanceDoc["admission_mode"], "unknown_credential_policy": governanceDoc["unknown_credential_policy"]},
			"source":   "test",
		}, nil
	})
	s.SetAccessGovernanceUpdater(func(payload map[string]any) (map[string]any, error) {
		raw, ok := payload["document"].(map[string]any)
		if !ok {
			return nil, fmt.Errorf("document is required")
		}
		for _, key := range []string{"deployment_intent", "admission_mode", "unknown_credential_policy"} {
			if v, exists := raw[key]; exists {
				governanceDoc[key] = v
			}
		}
		return map[string]any{
			"ok":       true,
			"document": map[string]any{"deployment_intent": governanceDoc["deployment_intent"], "admission_mode": governanceDoc["admission_mode"], "unknown_credential_policy": governanceDoc["unknown_credential_policy"]},
			"source":   "test",
		}, nil
	})
	t.Cleanup(func() {
		_ = store.Close()
	})
	return s, service, store, &governanceDoc
}

func dashboardJSONRequest(t *testing.T, s *Server, method, path string, body any, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	var reader *bytes.Reader
	if body == nil {
		reader = bytes.NewReader(nil)
	} else {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		reader = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, path, reader)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for _, cookie := range cookies {
		if cookie != nil {
			req.AddCookie(cookie)
		}
	}
	rr := httptest.NewRecorder()
	s.buildMux().ServeHTTP(rr, req)
	return rr
}

func decodeBodyMap(t *testing.T, rr *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var payload map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v; body=%s", err, rr.Body.String())
	}
	return payload
}

func loginDashboardSession(t *testing.T, s *Server, username, password string) (*http.Cookie, map[string]any) {
	t.Helper()
	rr := dashboardJSONRequest(t, s, http.MethodPost, "/api/auth/login", map[string]any{
		"username": username,
		"password": password,
	})
	if rr.Code != http.StatusOK {
		t.Fatalf("login failed: %d %s", rr.Code, rr.Body.String())
	}
	res := rr.Result()
	defer res.Body.Close()
	var sessionCookie *http.Cookie
	for _, cookie := range res.Cookies() {
		if cookie.Name == authSessionCookieName {
			sessionCookie = cookie
			break
		}
	}
	if sessionCookie == nil {
		t.Fatalf("expected session cookie, got headers=%v", rr.Header())
	}
	return sessionCookie, decodeBodyMap(t, rr)
}

func TestDashboardSessionLoginAndPasswordChangeFlow(t *testing.T) {
	s, _, _, _ := newAccessControlTestServer(t)
	adminCookie, loginPayload := loginDashboardSession(t, s, consoleauth.DefaultBootstrapUsername, consoleauth.DefaultBootstrapPassword)
	if loginPayload["mode"] != "session" {
		t.Fatalf("expected session mode, got %#v", loginPayload["mode"])
	}

	meRR := dashboardJSONRequest(t, s, http.MethodGet, "/api/auth/me", nil, adminCookie)
	if meRR.Code != http.StatusOK {
		t.Fatalf("auth/me failed: %d %s", meRR.Code, meRR.Body.String())
	}
	mePayload := decodeBodyMap(t, meRR)
	if mePayload["mode"] != "session" {
		t.Fatalf("expected auth/me session mode, got %#v", mePayload["mode"])
	}
	userMap, _ := mePayload["user"].(map[string]any)
	if userMap["force_password_change"] != true {
		t.Fatalf("expected bootstrap force_password_change=true, got %#v", userMap["force_password_change"])
	}

	changeRR := dashboardJSONRequest(t, s, http.MethodPost, "/api/account/password", map[string]any{
		"current_password": consoleauth.DefaultBootstrapPassword,
		"new_password":     "admin-reset-001",
	}, adminCookie)
	if changeRR.Code != http.StatusOK {
		t.Fatalf("password change failed: %d %s", changeRR.Code, changeRR.Body.String())
	}
	_, loginPayload = loginDashboardSession(t, s, consoleauth.DefaultBootstrapUsername, "admin-reset-001")
	if loginPayload["mode"] != "session" {
		t.Fatalf("expected session mode after password change, got %#v", loginPayload["mode"])
	}
}

func TestDashboardAccessControlAdminMemberScopes(t *testing.T) {
	s, service, _, governanceDoc := newAccessControlTestServer(t)
	ctx := context.Background()
	adminCookie, _ := loginDashboardSession(t, s, consoleauth.DefaultBootstrapUsername, consoleauth.DefaultBootstrapPassword)

	createUserRR := dashboardJSONRequest(t, s, http.MethodPost, "/api/access/users", map[string]any{
		"username": "member-a",
		"password": "member-pass-001",
		"role":     runtimeconfig.ConsoleUserRoleMember,
	}, adminCookie)
	if createUserRR.Code != http.StatusOK {
		t.Fatalf("create user failed: %d %s", createUserRR.Code, createUserRR.Body.String())
	}
	memberCookie, _ := loginDashboardSession(t, s, "member-a", "member-pass-001")
	memberViewer, ok, err := service.ViewerForSession(ctx, memberCookie.Value)
	if err != nil || !ok {
		t.Fatalf("resolve member viewer: ok=%v err=%v", ok, err)
	}

	memberCreateCredRR := dashboardJSONRequest(t, s, http.MethodPost, "/api/access/credentials", map[string]any{
		"owner_user_id": 999,
		"label":         "member-openai",
		"kind":          runtimeconfig.CredentialKindAPIKey,
		"provider":      "openai",
		"profile_id":    "openai-main",
		"secret":        "sk-member-1234567890",
	}, memberCookie)
	if memberCreateCredRR.Code != http.StatusOK {
		t.Fatalf("member create credential failed: %d %s", memberCreateCredRR.Code, memberCreateCredRR.Body.String())
	}
	memberCredPayload := decodeBodyMap(t, memberCreateCredRR)
	memberCred, _ := memberCredPayload["credential"].(map[string]any)
	if int(memberCred["owner_user_id"].(float64)) != int(memberViewer.User.ID) {
		t.Fatalf("expected member-owned credential, got %#v", memberCred)
	}

	adminCreateCredRR := dashboardJSONRequest(t, s, http.MethodPost, "/api/access/credentials", map[string]any{
		"owner_user_id": 1,
		"label":         "admin-openai",
		"kind":          runtimeconfig.CredentialKindAPIKey,
		"provider":      "openai",
		"profile_id":    "openai-admin",
		"secret":        "sk-admin-1234567890",
	}, adminCookie)
	if adminCreateCredRR.Code != http.StatusOK {
		t.Fatalf("admin create credential failed: %d %s", adminCreateCredRR.Code, adminCreateCredRR.Body.String())
	}

	memberCredListRR := dashboardJSONRequest(t, s, http.MethodGet, "/api/access/credentials", nil, memberCookie)
	if memberCredListRR.Code != http.StatusOK {
		t.Fatalf("member credentials failed: %d %s", memberCredListRR.Code, memberCredListRR.Body.String())
	}
	memberListPayload := decodeBodyMap(t, memberCredListRR)
	memberItems, _ := memberListPayload["items"].([]any)
	if len(memberItems) != 1 {
		t.Fatalf("expected member to see one credential, got %#v", memberListPayload["items"])
	}

	memberUsersRR := dashboardJSONRequest(t, s, http.MethodGet, "/api/access/users", nil, memberCookie)
	if memberUsersRR.Code != http.StatusForbidden {
		t.Fatalf("expected member users endpoint to return 403, got %d %s", memberUsersRR.Code, memberUsersRR.Body.String())
	}
	memberGovRR := dashboardJSONRequest(t, s, http.MethodGet, "/api/access/governance", nil, memberCookie)
	if memberGovRR.Code != http.StatusForbidden {
		t.Fatalf("expected member governance endpoint to return 403, got %d %s", memberGovRR.Code, memberGovRR.Body.String())
	}

	adminUsersRR := dashboardJSONRequest(t, s, http.MethodGet, "/api/access/users", nil, adminCookie)
	if adminUsersRR.Code != http.StatusOK {
		t.Fatalf("admin users failed: %d %s", adminUsersRR.Code, adminUsersRR.Body.String())
	}
	adminUsersPayload := decodeBodyMap(t, adminUsersRR)
	adminUsers, _ := adminUsersPayload["items"].([]any)
	if len(adminUsers) < 2 {
		t.Fatalf("expected admin to see at least two users, got %#v", adminUsersPayload["items"])
	}

	adminGovPatchRR := dashboardJSONRequest(t, s, http.MethodPatch, "/api/access/governance", map[string]any{
		"document": map[string]any{
			"deployment_intent":         "shared_gateway",
			"admission_mode":            "registered_only",
			"unknown_credential_policy": "reject",
		},
	}, adminCookie)
	if adminGovPatchRR.Code != http.StatusOK {
		t.Fatalf("admin governance patch failed: %d %s", adminGovPatchRR.Code, adminGovPatchRR.Body.String())
	}
	if (*governanceDoc)["deployment_intent"] != "shared_gateway" || (*governanceDoc)["unknown_credential_policy"] != "reject" {
		t.Fatalf("expected governance document update, got %#v", *governanceDoc)
	}
}

func TestLegacyTokenCannotChangeAccountPassword(t *testing.T) {
	s, _, _, _ := newAccessControlTestServer(t)
	s.SetAccessToken("legacy-token-001")
	rr := dashboardJSONRequest(t, s, http.MethodPost, "/api/account/password", map[string]any{
		"current_password": "ignored",
		"new_password":     "ignored-too",
	}, &http.Cookie{Name: authCookieName, Value: "legacy-token-001"})
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d %s", rr.Code, rr.Body.String())
	}
	if !bytes.Contains(rr.Body.Bytes(), []byte("legacy token sessions cannot change account password")) {
		t.Fatalf("expected legacy-token password-change guard, got %s", rr.Body.String())
	}
}

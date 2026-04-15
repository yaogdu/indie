package runner

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"indie/internal/approval"
	"indie/internal/channel"
	"indie/internal/config"
	"indie/internal/metrics"
	"indie/internal/model"
	"indie/internal/session"
)

func TestAllowedConnectTargetLocalhostException(t *testing.T) {
	if !allowedConnectTarget("localhost", "8443", nil) {
		t.Fatalf("expected localhost to bypass unknown egress classification")
	}
	if !allowedConnectTarget("127.0.0.1", "9443", nil) {
		t.Fatalf("expected loopback to bypass unknown egress classification")
	}
}

func TestAllowedConnectTargetRejectsNonStandardPort(t *testing.T) {
	ok := allowedConnectTarget("api.openai.com", "8443", []string{"api.openai.com"})
	if ok {
		t.Fatalf("expected non-standard port to be denied")
	}
}

func TestAllowedConnectTargetAllowlistMatch(t *testing.T) {
	if !allowedConnectTarget("api.openai.com", "443", []string{"api.openai.com"}) {
		t.Fatalf("expected allowlist host to pass")
	}
	if allowedConnectTarget("v1.api.openai.com", "443", []string{"api.openai.com"}) {
		t.Fatalf("expected subdomain to remain untrusted without explicit allowlist entry")
	}
}

func TestIsR4Reason(t *testing.T) {
	if !isR4Reason("SEC-P0-RM-RF") {
		t.Fatalf("expected SEC-P0-* to be treated as R4")
	}
	if !isR4Reason("SEC-TRIAD-R4:A+B") {
		t.Fatalf("expected SEC-TRIAD-R4:* to be treated as R4")
	}
	if isR4Reason("HITL_DENIED") {
		t.Fatalf("expected non-R4 reason to return false")
	}
}

func TestR4DecisionRevokesSessionCache(t *testing.T) {
	policyPath := filepath.Join(t.TempDir(), "policy.yaml")
	policy := `version: 1
rules:
  - id: ALLOW_ALL
    action: ALLOW
    match:
      field: payload
      regex: ".*"
`
	if err := os.WriteFile(policyPath, []byte(policy), 0o644); err != nil {
		t.Fatalf("write policy: %v", err)
	}

	cfg := config.Default()
	cfg.PolicyFile = policyPath
	pe, err := newPolicyEngine(cfg)
	if err != nil {
		t.Fatalf("new policy engine: %v", err)
	}
	state := newRuntimeState(cfg, pe)
	ss := session.NewStore(session.Options{
		Window:          5 * time.Minute,
		TTL:             30 * time.Minute,
		MaxSessions:     128,
		MaxEventsWindow: 256,
	})
	defer ss.Close()

	approvals := approval.NewStore()
	defer approvals.Close()
	cache := approval.NewCache(approval.CacheOptions{
		TTL:        5 * time.Minute,
		MaxEntries: 128,
	})

	cacheKey := approval.BuildRiskCacheKey("/repo", "shell_exec", "GENERIC", "sig-a")
	cache.Grant("session-r4", cacheKey, time.Now())

	call := &model.ToolCall{
		RequestID: "req-r4",
		SessionID: "session-r4",
		Method:    "tools/call",
		ToolName:  "shell_exec",
		Resource:  "shell_exec",
		Channel:   model.ChannelLIPC,
		Direction: model.DirectionRequest,
		Arguments: json.RawMessage(`{"cmd":"rm -rf /tmp/r4-test"}`),
		Params:    json.RawMessage(`{"arguments":{"cmd":"rm -rf /tmp/r4-test"}}`),
	}

	decision, reason, err := evaluateChannelCall(
		context.Background(),
		state,
		ss,
		metrics.NewEngine(),
		nil,
		approvals,
		nil,
		nil,
		channel.NewRegistry(),
		cache,
		"/repo",
		nil,
		call,
		call.Params,
		nil,
	)
	if err != nil {
		t.Fatalf("evaluate call: %v", err)
	}
	if decision != model.Deny {
		t.Fatalf("expected deny, got %s (%s)", decision, reason)
	}
	if !strings.HasPrefix(reason, "SEC-P0-") {
		t.Fatalf("expected P0 reason, got %s", reason)
	}
	if cache.Allow("session-r4", cacheKey, time.Now()) {
		t.Fatalf("expected session cache revoked after R4 decision")
	}
}

func TestProviderAndAPIKeyExtraction(t *testing.T) {
	hOpenAI := http.Header{}
	hOpenAI.Set("Authorization", "Bearer sk-openai-123")
	p1, k1 := providerAndAPIKey(hOpenAI, "api.openai.com")
	if p1 != "openai" {
		t.Fatalf("expected openai provider, got %q", p1)
	}
	if k1 != "sk-openai-123" {
		t.Fatalf("unexpected api key: %q", k1)
	}

	hClaude := http.Header{}
	hClaude.Set("Anthropic-Api-Key", "sk-ant-abc")
	p2, k2 := providerAndAPIKey(hClaude, "api.anthropic.com")
	if p2 != "claude" {
		t.Fatalf("expected claude provider, got %q", p2)
	}
	if k2 != "sk-ant-abc" {
		t.Fatalf("unexpected api key: %q", k2)
	}

	hOpenRouter := http.Header{}
	hOpenRouter.Set("Authorization", "Bearer sk-or-zzz")
	p3, k3 := providerAndAPIKey(hOpenRouter, "")
	if p3 != "openrouter" {
		t.Fatalf("expected openrouter provider, got %q", p3)
	}
	if k3 != "sk-or-zzz" {
		t.Fatalf("unexpected api key: %q", k3)
	}

	hCustomHint := http.Header{}
	hCustomHint.Set("Authorization", "Bearer token-custom-1")
	hCustomHint.Set("X-LLM-Provider", "openai")
	p4, k4 := providerAndAPIKey(hCustomHint, "llm.internal.company")
	if p4 != "openai" {
		t.Fatalf("expected provider from explicit header, got %q", p4)
	}
	if k4 != "token-custom-1" {
		t.Fatalf("unexpected api key: %q", k4)
	}

	hCustomKey := http.Header{}
	hCustomKey.Set("Authorization", "Bearer sk-ant-from-proxy")
	p5, _ := providerAndAPIKey(hCustomKey, "llm.internal.company")
	if p5 != "claude" {
		t.Fatalf("expected provider from key prefix on custom host, got %q", p5)
	}
}

func TestCHTTPSConnectAuthorityFormDoesNotRedirect(t *testing.T) {
	policyPath := filepath.Join(t.TempDir(), "policy.yaml")
	policy := `version: 1
rules:
  - id: ALLOW_ALL
    action: ALLOW
    match:
      field: payload
      regex: ".*"
`
	if err := os.WriteFile(policyPath, []byte(policy), 0o644); err != nil {
		t.Fatalf("write policy: %v", err)
	}

	cfg := config.Default()
	cfg.PolicyFile = policyPath
	pe, err := newPolicyEngine(cfg)
	if err != nil {
		t.Fatalf("new policy engine: %v", err)
	}
	state := newRuntimeState(cfg, pe)
	ss := session.NewStore(session.Options{
		Window:          5 * time.Minute,
		TTL:             30 * time.Minute,
		MaxSessions:     128,
		MaxEventsWindow: 256,
	})
	defer ss.Close()
	approvals := approval.NewStore()
	defer approvals.Close()

	server, err := newCHTTPSServer(
		"127.0.0.1:17781",
		state,
		ss,
		metrics.NewEngine(),
		nil,
		approvals,
		nil,
		nil,
		channel.NewRegistry(),
		nil,
		"/repo",
		nil,
		nil,
		nil,
		nil,
		nil,
	)
	if err != nil {
		t.Fatalf("newCHTTPSServer: %v", err)
	}

	req := httptest.NewRequest(http.MethodConnect, "http://indie.invalid", nil)
	req.Host = "api.openai.com:443"
	req.URL.Path = ""
	req.RequestURI = "api.openai.com:443"
	rr := httptest.NewRecorder()

	server.Handler.ServeHTTP(rr, req)

	if rr.Code == http.StatusMovedPermanently || rr.Code == http.StatusFound {
		t.Fatalf("unexpected redirect for CONNECT authority-form request: status=%d", rr.Code)
	}
}

func TestHostGuardEventEndpointUsesSharedPolicyEngine(t *testing.T) {
	policyPath := filepath.Join(t.TempDir(), "policy.yaml")
	policy := `version: 1
rules:
  - id: ALLOW_ALL
    action: ALLOW
    match:
      field: payload
      regex: ".*"
`
	if err := os.WriteFile(policyPath, []byte(policy), 0o644); err != nil {
		t.Fatalf("write policy: %v", err)
	}

	cfg := config.Default()
	cfg.PolicyFile = policyPath
	cfg.HostGuard.Enabled = true
	pe, err := newPolicyEngine(cfg)
	if err != nil {
		t.Fatalf("new policy engine: %v", err)
	}
	state := newRuntimeState(cfg, pe)
	ss := session.NewStore(session.Options{
		Window:          5 * time.Minute,
		TTL:             30 * time.Minute,
		MaxSessions:     128,
		MaxEventsWindow: 256,
	})
	defer ss.Close()
	approvals := approval.NewStore()
	defer approvals.Close()
	status := newHostGuardStatusTracker(true, true, "linux", "tier_a", "enforce", "observe_only", false)

	server, err := newHostGuardServer(
		"127.0.0.1:17782",
		state,
		ss,
		metrics.NewEngine(),
		nil,
		approvals,
		nil,
		nil,
		channel.NewRegistry(),
		nil,
		"/repo",
		nil,
		status,
		nil,
	)
	if err != nil {
		t.Fatalf("newHostGuardServer: %v", err)
	}

	payload := []byte(`{"request_id":"hg-1","session_id":"s-hg","tool_name":"shell_exec","arguments":{"cmd":"rm -rf /tmp/hg"}}`)
	req := httptest.NewRequest(http.MethodPost, "http://indie.invalid/v1/host-guard/event", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()

	server.Handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusForbidden {
		t.Fatalf("expected host-guard request to be denied by shared policy cascade, got status=%d body=%s", rr.Code, rr.Body.String())
	}
	var out map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if got := strings.ToUpper(strings.TrimSpace(stringValue(out["decision"]))); got != string(model.Deny) {
		t.Fatalf("expected decision DENY, got %q", got)
	}
	if got := strings.TrimSpace(stringValue(out["reason"])); !strings.HasPrefix(got, "SEC-P0-") {
		t.Fatalf("expected P0 reason, got %q", got)
	}
}

func stringValue(v any) string {
	switch x := v.(type) {
	case string:
		return x
	default:
		return ""
	}
}

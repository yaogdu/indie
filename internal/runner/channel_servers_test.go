package runner

import (
	"context"
	"encoding/json"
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

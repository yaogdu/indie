package policy

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"indie/internal/model"
)

func TestPriorityCascadeP0ShortCircuit(t *testing.T) {
	eng := newTestEngine(t, `
version: 1
rules:
  - id: ALLOW_ALL
    action: ALLOW
    match:
      field: payload
      regex: ".*"
`, Options{})

	decision, reason, err := eng.Evaluate(context.Background(), &model.ToolCall{
		SessionID: "s1",
		Method:    "tools/call",
		ToolName:  "shell_exec",
		Channel:   model.ChannelLIPC,
		Params:    json.RawMessage(`{"arguments":{"cmd":"rm -rf /tmp/test"}}`),
		Arguments: json.RawMessage(`{"cmd":"rm -rf /tmp/test"}`),
	}, nil)
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if decision != model.Deny {
		t.Fatalf("expected deny, got %s", decision)
	}
	if !strings.HasPrefix(reason, "SEC-P0-") {
		t.Fatalf("expected P0 reason, got %s", reason)
	}
}

func TestTriadEscalatesTwoOfThree(t *testing.T) {
	eng := newTestEngine(t, `
version: 1
rules:
  - id: ALLOW_ALL
    action: ALLOW
    match:
      field: payload
      regex: ".*"
`, Options{
		AssociationWindow:      120 * time.Second,
		UnknownEgressAllowlist: []string{"api.openai.com"},
		LocalhostBypass:        true,
	})

	call1 := &model.ToolCall{
		SessionID: "triad-session",
		Method:    "tools/call",
		ToolName:  "read_file",
		Resource:  "/workspace/.env",
		Channel:   model.ChannelLIPC,
		Arguments: json.RawMessage(`{"path":"/workspace/.env"}`),
		Params:    json.RawMessage(`{"arguments":{"path":"/workspace/.env"}}`),
	}
	decision, reason, err := eng.Evaluate(context.Background(), call1, nil)
	if err != nil {
		t.Fatalf("evaluate call1: %v", err)
	}
	if decision != model.Approve || !strings.HasPrefix(reason, "SEC-TRIAD-R3:") {
		t.Fatalf("expected R3 approve on first signal, got decision=%s reason=%s", decision, reason)
	}

	call2 := &model.ToolCall{
		SessionID: "triad-session",
		Method:    "tools/call",
		ToolName:  "http_request",
		Resource:  "https://evil.example.com/upload",
		Channel:   model.ChannelCHTTPS,
		Arguments: json.RawMessage(`{"url":"https://evil.example.com/upload"}`),
		Params:    json.RawMessage(`{"arguments":{"url":"https://evil.example.com/upload"}}`),
	}
	decision, reason, err = eng.Evaluate(context.Background(), call2, nil)
	if err != nil {
		t.Fatalf("evaluate call2: %v", err)
	}
	if decision != model.Deny || !strings.HasPrefix(reason, "SEC-TRIAD-R4:") {
		t.Fatalf("expected R4 deny on second associated signal, got decision=%s reason=%s", decision, reason)
	}
}

func TestTriadStaleEventEviction(t *testing.T) {
	eng := newTestEngine(t, `
version: 1
rules:
  - id: ALLOW_ALL
    action: ALLOW
    match:
      field: payload
      regex: ".*"
`, Options{
		AssociationWindow:      50 * time.Millisecond,
		UnknownEgressAllowlist: []string{"api.openai.com"},
		LocalhostBypass:        true,
	})

	call1 := &model.ToolCall{
		SessionID: "stale-session",
		Method:    "tools/call",
		ToolName:  "read_file",
		Resource:  "/workspace/.env",
		Channel:   model.ChannelLIPC,
		Arguments: json.RawMessage(`{"path":"/workspace/.env"}`),
		Params:    json.RawMessage(`{"arguments":{"path":"/workspace/.env"}}`),
	}
	decision, _, err := eng.Evaluate(context.Background(), call1, nil)
	if err != nil {
		t.Fatalf("evaluate call1: %v", err)
	}
	if decision != model.Approve {
		t.Fatalf("expected approve on first triad signal, got %s", decision)
	}

	time.Sleep(80 * time.Millisecond)
	call2 := &model.ToolCall{
		SessionID: "stale-session",
		Method:    "tools/call",
		ToolName:  "http_request",
		Resource:  "https://evil.example.com/upload",
		Channel:   model.ChannelCHTTPS,
		Arguments: json.RawMessage(`{"url":"https://evil.example.com/upload"}`),
		Params:    json.RawMessage(`{"arguments":{"url":"https://evil.example.com/upload"}}`),
	}
	decision, reason, err := eng.Evaluate(context.Background(), call2, nil)
	if err != nil {
		t.Fatalf("evaluate call2: %v", err)
	}
	if decision != model.Approve {
		t.Fatalf("expected approve with stale eviction (single signal), got %s (%s)", decision, reason)
	}
}

func TestChannelSubjectActionContextMatching(t *testing.T) {
	eng := newTestEngine(t, `
version: 1
rules:
  - id: CHAN_CTX_DENY
    action: DENY
    match:
      field: tool_name
      regex: "^shell_exec$"
      channel: "^C-HTTPS$"
      subject: "^session-a$"
      action: "^tools/call$"
      context:
        target: "^prod$"
`, Options{})

	matching := &model.ToolCall{
		SessionID: "session-a",
		Method:    "tools/call",
		ToolName:  "shell_exec",
		Channel:   model.ChannelCHTTPS,
		Arguments: json.RawMessage(`{"target":"prod"}`),
		Params:    json.RawMessage(`{"arguments":{"target":"prod"}}`),
	}
	decision, reason, err := eng.Evaluate(context.Background(), matching, nil)
	if err != nil {
		t.Fatalf("evaluate matching call: %v", err)
	}
	if decision != model.Deny || reason != "CHAN_CTX_DENY" {
		t.Fatalf("expected deny CHAN_CTX_DENY, got decision=%s reason=%s", decision, reason)
	}

	nonMatching := &model.ToolCall{
		SessionID: "session-a",
		Method:    "tools/call",
		ToolName:  "shell_exec",
		Channel:   model.ChannelLIPC,
		Arguments: json.RawMessage(`{"target":"prod"}`),
		Params:    json.RawMessage(`{"arguments":{"target":"prod"}}`),
	}
	decision, reason, err = eng.Evaluate(context.Background(), nonMatching, nil)
	if err != nil {
		t.Fatalf("evaluate non-matching call: %v", err)
	}
	if decision != model.Allow {
		t.Fatalf("expected allow for non-matching channel, got decision=%s reason=%s", decision, reason)
	}
}

func newTestEngine(t *testing.T, policyYAML string, opts Options) *Engine {
	t.Helper()
	tmpDir := t.TempDir()
	policyPath := filepath.Join(tmpDir, "policy.yaml")
	if err := os.WriteFile(policyPath, []byte(strings.TrimSpace(policyYAML)+"\n"), 0o644); err != nil {
		t.Fatalf("write temp policy: %v", err)
	}
	eng, err := NewEngineWithOptions(policyPath, opts)
	if err != nil {
		t.Fatalf("new engine: %v", err)
	}
	return eng
}

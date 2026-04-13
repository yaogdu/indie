package runner

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestParseInboundRequestOpenAI(t *testing.T) {
	payload := []byte(`{"jsonrpc":"2.0","id":"1","method":"tools/call","params":{"session_id":"s1","name":"read_file","arguments":{"path":"/tmp/x"}}}`)
	req, err := parseInboundRequest("openai_compatible", payload)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	if req == nil || req.Call == nil {
		t.Fatalf("expected parsed call")
	}
	if req.Call.ToolName != "read_file" {
		t.Fatalf("unexpected tool name: %s", req.Call.ToolName)
	}
	if !req.HasResponse {
		t.Fatalf("expected response id")
	}
	if req.Protocol != "openai_compatible" {
		t.Fatalf("unexpected parsed protocol: %s", req.Protocol)
	}
}

func TestParseInboundRequestClaude(t *testing.T) {
	payload := []byte(`{"type":"assistant","id":"evt-1","message":{"content":[{"type":"tool_use","id":"tu-1","name":"Bash","input":{"cmd":"ls -la"}}]}}`)
	req, err := parseInboundRequest("claude_code", payload)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	if req == nil || req.Call == nil {
		t.Fatalf("expected parsed claude tool_use")
	}
	if !strings.EqualFold(req.Call.ToolName, "Bash") {
		t.Fatalf("unexpected tool name: %s", req.Call.ToolName)
	}
	if req.Call.Method != "claude_code/tool_use" {
		t.Fatalf("unexpected method: %s", req.Call.Method)
	}
	if req.Protocol != "claude_code" {
		t.Fatalf("unexpected parsed protocol: %s", req.Protocol)
	}
}

func TestParseInboundRequestAutoSupportsOpenAIAndClaude(t *testing.T) {
	openPayload := []byte(`{"jsonrpc":"2.0","id":"1","method":"tools/call","params":{"session_id":"s1","name":"read_file","arguments":{"path":"/tmp/x"}}}`)
	openReq, err := parseInboundRequest("auto", openPayload)
	if err != nil {
		t.Fatalf("openai parse error: %v", err)
	}
	if openReq == nil || openReq.Call == nil {
		t.Fatalf("expected parsed openai call in auto mode")
	}
	if openReq.Protocol != "openai_compatible" {
		t.Fatalf("expected openai_compatible protocol, got %s", openReq.Protocol)
	}

	claudePayload := []byte(`{"type":"assistant","id":"evt-1","message":{"content":[{"type":"tool_use","id":"tu-1","name":"Bash","input":{"cmd":"ls -la"}}]}}`)
	claudeReq, err := parseInboundRequest("auto", claudePayload)
	if err != nil {
		t.Fatalf("claude parse error: %v", err)
	}
	if claudeReq == nil || claudeReq.Call == nil {
		t.Fatalf("expected parsed claude call in auto mode")
	}
	if claudeReq.Protocol != "claude_code" {
		t.Fatalf("expected claude_code protocol, got %s", claudeReq.Protocol)
	}
}

func TestDenyPayloadClaudeShape(t *testing.T) {
	id, _ := json.Marshal("evt-1")
	raw := denyPayload("claude_code", id, "SEMANTIC_DRIFT_BLOCKED")
	if len(raw) == 0 {
		t.Fatalf("expected payload")
	}
	var data map[string]any
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatalf("unmarshal payload: %v", err)
	}
	if data["type"] != "error" {
		t.Fatalf("expected type=error")
	}
	errObj, ok := data["error"].(map[string]any)
	if !ok {
		t.Fatalf("missing error object")
	}
	msg, _ := errObj["message"].(string)
	if !strings.Contains(msg, "SEMANTIC_DRIFT_BLOCKED") {
		t.Fatalf("unexpected error message: %s", msg)
	}
}

package risk

import (
	"encoding/json"
	"testing"

	"indie/internal/model"
)

func TestBuildRiskSignatureStableAcrossParamOrder(t *testing.T) {
	callA := &model.ToolCall{
		ToolName:  "shell_exec",
		Method:    "tools/call",
		Channel:   model.ChannelLIPC,
		Direction: model.DirectionRequest,
		Arguments: json.RawMessage(`{"cmd":"echo hi","path":"/repo/src/test_123.go","url":"https://api.anthropic.com/v1/messages?trace=1"}`),
	}
	callB := &model.ToolCall{
		ToolName:  "shell_exec",
		Method:    "tools/call",
		Channel:   model.ChannelLIPC,
		Direction: model.DirectionRequest,
		Arguments: json.RawMessage(`{"url":"https://api.anthropic.com/v1/messages?trace=2","path":"/repo/src/test_456.go","cmd":"echo hi"}`),
	}

	gotA := BuildRiskSignature(callA, "/repo")
	gotB := BuildRiskSignature(callB, "/repo")
	if gotA == "" || gotB == "" {
		t.Fatalf("expected non-empty risk signatures")
	}
	if gotA != gotB {
		t.Fatalf("expected stable signature across key order and canonicalized inputs, got %s != %s", gotA, gotB)
	}
}

func TestBuildRiskSignatureChangesOnSemanticDrift(t *testing.T) {
	base := &model.ToolCall{
		ToolName:  "read_file",
		Method:    "tools/call",
		Channel:   model.ChannelLIPC,
		Direction: model.DirectionRequest,
		Arguments: json.RawMessage(`{"path":"./src/main.go"}`),
	}
	changed := &model.ToolCall{
		ToolName:  "read_file",
		Method:    "tools/call",
		Channel:   model.ChannelLIPC,
		Direction: model.DirectionRequest,
		Arguments: json.RawMessage(`{"path":"./.ssh/id_rsa"}`),
	}

	gotBase := BuildRiskSignature(base, "/repo")
	gotChanged := BuildRiskSignature(changed, "/repo")
	if gotBase == gotChanged {
		t.Fatalf("expected different signatures for semantic drift")
	}
}

func TestBuildRiskSignatureCanonicalizesURLNoise(t *testing.T) {
	callA := &model.ToolCall{
		ToolName:  "http_fetch",
		Method:    "tools/call",
		Channel:   model.ChannelLIPC,
		Direction: model.DirectionRequest,
		Arguments: json.RawMessage(`{"url":"https://api.openai.com/v1/chat/completions?ts=1&x=abc"}`),
	}
	callB := &model.ToolCall{
		ToolName:  "http_fetch",
		Method:    "tools/call",
		Channel:   model.ChannelLIPC,
		Direction: model.DirectionRequest,
		Arguments: json.RawMessage(`{"url":"https://api.openai.com/v1/chat/completions?ts=9&x=zzz"}`),
	}

	gotA := BuildRiskSignature(callA, "")
	gotB := BuildRiskSignature(callB, "")
	if gotA != gotB {
		t.Fatalf("expected query params to be ignored in destination signature")
	}
}

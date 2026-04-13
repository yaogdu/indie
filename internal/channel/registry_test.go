package channel

import (
	"testing"
	"time"

	"indie/internal/model"
)

func TestRegistryNormalizeDefaultChannel(t *testing.T) {
	r := NewRegistry()
	call := &model.ToolCall{
		RequestID: "r1",
		SessionID: "s1",
		Method:    "tools/call",
		ToolName:  "read_file",
		Received:  time.Now(),
	}
	req, err := r.Normalize(call)
	if err != nil {
		t.Fatalf("normalize: %v", err)
	}
	if req.Channel != model.ChannelLIPC {
		t.Fatalf("expected default channel L-IPC, got %s", req.Channel)
	}
	if req.Direction != model.DirectionRequest {
		t.Fatalf("expected default direction REQUEST, got %s", req.Direction)
	}
}

func TestRegistryNormalizeUnknownChannel(t *testing.T) {
	r := NewRegistry()
	call := &model.ToolCall{
		RequestID: "r1",
		SessionID: "s1",
		Method:    "tools/call",
		ToolName:  "read_file",
		Channel:   "UNKNOWN",
		Received:  time.Now(),
	}
	_, err := r.Normalize(call)
	if err == nil {
		t.Fatalf("expected normalize to fail for unknown channel")
	}
}

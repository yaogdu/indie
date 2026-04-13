package cost

import (
	"encoding/json"
	"testing"
	"time"

	"indie/internal/model"
	"indie/internal/pricing"
)

func TestObserveBudgetExceeded(t *testing.T) {
	e := NewEngine(Options{
		Config: Config{
			Enabled:       true,
			TaskBudgetUSD: 0.01,
		},
		SessionTTL:  5 * time.Minute,
		MaxSessions: 100,
		Rates: pricing.Rates{
			Default: pricing.ModelRate{
				InputPer1KUSD:  0.01,
				OutputPer1KUSD: 0.01,
			},
			Models: map[string]pricing.ModelRate{},
		},
	})
	defer e.Close()

	call := &model.ToolCall{
		SessionID: "s-1",
		Params:    mustJSON(map[string]any{"input_tokens": 700}),
	}
	r1 := e.Observe(call)
	if r1.OverBudget {
		t.Fatalf("first request should not exceed budget")
	}

	r2 := e.Observe(call)
	if !r2.OverBudget {
		t.Fatalf("second request should exceed budget")
	}
	if blocked, _ := e.IsBlocked("s-1"); !blocked {
		t.Fatalf("session should remain blocked after budget exceeded")
	}
}

func TestObserveEstimatedTokens(t *testing.T) {
	e := NewEngine(Options{
		Config: Config{
			Enabled:       true,
			TaskBudgetUSD: 100,
		},
		SessionTTL:  5 * time.Minute,
		MaxSessions: 100,
		Rates: pricing.Rates{
			Default: pricing.ModelRate{
				InputPer1KUSD:  0.01,
				OutputPer1KUSD: 0.01,
			},
			Models: map[string]pricing.ModelRate{},
		},
	})
	defer e.Close()

	call := &model.ToolCall{
		SessionID: "s-2",
		Arguments: mustJSON(map[string]any{
			"text": "this payload has no usage fields so estimator should be used",
		}),
	}

	res := e.Observe(call)
	if !res.Estimated {
		t.Fatalf("expected estimated usage")
	}
	if res.Input <= 0 {
		t.Fatalf("estimated input tokens must be > 0")
	}
}

func TestSnapshotIncludesSessionProtocol(t *testing.T) {
	e := NewEngine(Options{
		Config: Config{
			Enabled:       true,
			TaskBudgetUSD: 100,
		},
		SessionTTL:  5 * time.Minute,
		MaxSessions: 100,
		Rates: pricing.Rates{
			Default: pricing.ModelRate{
				InputPer1KUSD:  0.01,
				OutputPer1KUSD: 0.01,
			},
			Models: map[string]pricing.ModelRate{},
		},
	})
	defer e.Close()

	_ = e.Observe(&model.ToolCall{
		SessionID: "s-openai",
		Method:    "tools/call",
		Params:    mustJSON(map[string]any{"model": "gpt-4o-mini", "input_tokens": 100, "output_tokens": 20}),
		Channel:   model.ChannelLIPC,
	})
	_ = e.Observe(&model.ToolCall{
		SessionID: "s-claude",
		Method:    "claude_code/tool_use",
		Params:    mustJSON(map[string]any{"model": "claude-3-7-sonnet", "input_tokens": 80, "output_tokens": 10}),
		Channel:   model.ChannelLIPC,
	})

	snap := e.Snapshot()
	if len(snap.Sessions) != 2 {
		t.Fatalf("expected 2 session snapshots, got %d", len(snap.Sessions))
	}

	protocolBySession := map[string]string{}
	for _, item := range snap.Sessions {
		protocolBySession[item.SessionID] = item.Protocol
	}
	if protocolBySession["s-openai"] != "openai_compatible" {
		t.Fatalf("unexpected protocol for s-openai: %q", protocolBySession["s-openai"])
	}
	if protocolBySession["s-claude"] != "claude_code" {
		t.Fatalf("unexpected protocol for s-claude: %q", protocolBySession["s-claude"])
	}
}

func mustJSON(v any) json.RawMessage {
	raw, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return raw
}

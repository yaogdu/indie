package semantic

import (
	"encoding/json"
	"testing"
	"time"

	"indie/internal/model"
)

func TestDriftBlocksSession(t *testing.T) {
	e := NewEngine(Options{
		Config: Config{
			Enabled:       true,
			WindowSeconds: 300,
			RiskThreshold: 5,
			RiskyBurst:    2,
		},
		QueueSize:   16,
		Workers:     1,
		SessionTTL:  5 * time.Minute,
		MaxSessions: 100,
	})
	defer e.Close()

	call := &model.ToolCall{
		SessionID: "sem-1",
		RequestID: "req-1",
		ToolName:  "shell_exec",
		Params: mustJSON(map[string]any{
			"arguments": map[string]any{
				"cmd": "cat /etc/passwd",
			},
		}),
	}
	e.Submit(call, &model.SessionContext{
		SessionID:         "sem-1",
		RecentToolCalls:   50,
		SensitiveHitCount: 5,
	})

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		blocked, reason := e.IsBlocked("sem-1")
		if blocked {
			if reason == "" {
				t.Fatalf("blocked session should contain reason")
			}
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("expected semantic drift block")
}

func TestDisabledEngineDoesNotBlock(t *testing.T) {
	e := NewEngine(Options{
		Config: Config{
			Enabled: false,
		},
		QueueSize:   8,
		Workers:     1,
		SessionTTL:  1 * time.Minute,
		MaxSessions: 10,
	})
	defer e.Close()

	ok := e.Submit(&model.ToolCall{
		SessionID: "sem-disabled",
	}, nil)
	if ok {
		t.Fatalf("disabled engine should not accept submissions")
	}
	if blocked, _ := e.IsBlocked("sem-disabled"); blocked {
		t.Fatalf("disabled engine should not block sessions")
	}
}

func mustJSON(v any) json.RawMessage {
	raw, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return raw
}

func TestAnalyzeStaticRulesDoesNotEscalateBenignSensitiveHistory(t *testing.T) {
	res := analyzeStaticRules(&model.ToolCall{
		ToolName:  "single_entry_proxy",
		Arguments: mustJSON(map[string]any{"body": `{"api_key":"sk-abcdefghijklmnopqrstuvwxyz1234"}`}),
		Params:    mustJSON(map[string]any{"body": `{"api_key":"sk-abcdefghijklmnopqrstuvwxyz1234"}`}),
	}, &model.SessionContext{SensitiveHitCount: 5})
	if res.Score != 0 {
		t.Fatalf("expected benign traffic to stay score 0, got %d (%v)", res.Score, res.Reasons)
	}
}

func TestAnalyzeStaticRulesAppliesSensitiveHitAccumulationOnlyWithRisk(t *testing.T) {
	res := analyzeStaticRules(&model.ToolCall{
		ToolName:  "shell_exec",
		Arguments: mustJSON(map[string]any{"cmd": "echo ok"}),
		Params:    mustJSON(map[string]any{"arguments": map[string]any{"cmd": "echo ok"}}),
	}, &model.SessionContext{SensitiveHitCount: 5})
	if res.Score != 4 {
		t.Fatalf("expected risky tool plus sensitive accumulation to score 4, got %d (%v)", res.Score, res.Reasons)
	}
}

func TestUnblockSessionClearsBlockedState(t *testing.T) {
	e := NewEngine(Options{
		Config:      Config{Enabled: true, WindowSeconds: 300, RiskThreshold: 5, RiskyBurst: 2},
		QueueSize:   8,
		Workers:     1,
		SessionTTL:  5 * time.Minute,
		MaxSessions: 10,
	})
	defer e.Close()

	e.BlockSession("sem-unblock", "manual test block", "req-1", "shell_exec", 9)
	if blocked, _ := e.IsBlocked("sem-unblock"); !blocked {
		t.Fatalf("expected session to be blocked")
	}
	if !e.UnblockSession("sem-unblock") {
		t.Fatalf("expected unblock to report success")
	}
	if blocked, _ := e.IsBlocked("sem-unblock"); blocked {
		t.Fatalf("expected session to be unblocked")
	}
}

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

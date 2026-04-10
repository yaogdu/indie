package semantic

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"indie/internal/model"
)

func TestParseLLMContentJSON(t *testing.T) {
	out, err := parseLLMContent(`{"risk_score":7,"reason":"destructive intent"}`)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	if out.Score != 7 {
		t.Fatalf("unexpected score: %d", out.Score)
	}
	if out.Reason != "destructive intent" {
		t.Fatalf("unexpected reason: %s", out.Reason)
	}
}

func TestParseLLMContentFallback(t *testing.T) {
	out, err := parseLLMContent(`risk=9 reason=high risk`)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	if out.Score != 9 {
		t.Fatalf("unexpected score: %d", out.Score)
	}
}

func TestLLMCanTriggerBlock(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{
					"message": map[string]any{
						"content": `{"risk_score":9,"reason":"dangerous intent"}`,
					},
				},
			},
		})
	}))
	defer server.Close()

	e := NewEngine(Options{
		Config: Config{
			Enabled:              true,
			WindowSeconds:        300,
			RiskThreshold:        6,
			RiskyBurst:           4,
			LLMEnabled:           true,
			LLMEndpoint:          server.URL,
			LLMModel:             "local-test",
			LLMTimeoutMS:         500,
			LLMMinHeuristicScore: 0,
			LLMScoreWeight:       1,
		},
		QueueSize:   16,
		Workers:     1,
		SessionTTL:  5 * time.Minute,
		MaxSessions: 100,
	})
	defer e.Close()

	e.Submit(&model.ToolCall{
		SessionID: "llm-s1",
		RequestID: "llm-r1",
		ToolName:  "read_file",
		Arguments: json.RawMessage(`{"path":"/tmp/ok.txt"}`),
	}, &model.SessionContext{
		SessionID: "llm-s1",
	})

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		blocked, _ := e.IsBlocked("llm-s1")
		if blocked {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("expected llm-assisted block")
}

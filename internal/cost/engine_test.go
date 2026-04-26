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

func TestSnapshotIncludesSessionIngressMode(t *testing.T) {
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
		SessionID: "s-ingress",
		Method:    "http/request",
		Channel:   model.ChannelLHTTP,
		Identity: map[string]string{
			"ingress_mode": "base_url",
			"repo_path":    "/repo/ingress",
		},
		Params: mustJSON(map[string]any{"model": "gpt-5.4", "input_tokens": 42, "output_tokens": 7}),
	})

	snap := e.Snapshot()
	if len(snap.Sessions) != 1 {
		t.Fatalf("expected one session snapshot, got %d", len(snap.Sessions))
	}
	if got := snap.Sessions[0].IngressMode; got != "base_url" {
		t.Fatalf("expected ingress_mode=base_url, got %q", got)
	}
}

func TestSnapshotIncludesAPIKeyAggregation(t *testing.T) {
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
		SessionID: "s1",
		Method:    "tools/call",
		Provider:  "openai",
		APIKey:    "sk-openai-1",
		Params:    mustJSON(map[string]any{"model": "gpt-4o-mini", "input_tokens": 100, "output_tokens": 20}),
		Channel:   model.ChannelLIPC,
	})
	_ = e.Observe(&model.ToolCall{
		SessionID: "s2",
		Method:    "claude_code/tool_use",
		Provider:  "claude",
		APIKey:    "sk-ant-1",
		Params:    mustJSON(map[string]any{"model": "claude-3-7-sonnet", "input_tokens": 80, "output_tokens": 10}),
		Channel:   model.ChannelLIPC,
	})
	_ = e.Observe(&model.ToolCall{
		SessionID: "s1",
		Method:    "tools/call",
		Provider:  "openai",
		APIKey:    "sk-openai-1",
		Params:    mustJSON(map[string]any{"model": "gpt-4o-mini", "input_tokens": 50, "output_tokens": 5}),
		Channel:   model.ChannelLIPC,
	})

	snap := e.Snapshot()
	if len(snap.APIKeys) != 2 {
		t.Fatalf("expected 2 api key snapshots, got %d", len(snap.APIKeys))
	}

	byKey := map[string]APIKeySnapshot{}
	for _, item := range snap.APIKeys {
		byKey[item.APIKey] = item
	}

	openaiItem, ok := byKey["sk-openai-1"]
	if !ok {
		t.Fatalf("missing openai api key snapshot")
	}
	if openaiItem.Provider != "openai" {
		t.Fatalf("expected openai provider, got %q", openaiItem.Provider)
	}
	if openaiItem.InputTokens != 150 || openaiItem.OutputTokens != 25 {
		t.Fatalf("unexpected openai tokens: in=%d out=%d", openaiItem.InputTokens, openaiItem.OutputTokens)
	}
	if openaiItem.Sessions != 1 {
		t.Fatalf("expected openai sessions=1, got %d", openaiItem.Sessions)
	}
	if openaiItem.TotalUSD <= 0 {
		t.Fatalf("expected openai cost > 0")
	}

	claudeItem, ok := byKey["sk-ant-1"]
	if !ok {
		t.Fatalf("missing claude api key snapshot")
	}
	if claudeItem.Provider != "claude" {
		t.Fatalf("expected claude provider, got %q", claudeItem.Provider)
	}
	if claudeItem.Sessions != 1 {
		t.Fatalf("expected claude sessions=1, got %d", claudeItem.Sessions)
	}
}

func TestProviderDetectionWithoutOfficialHost(t *testing.T) {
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
		SessionID: "s-custom-codex",
		Method:    "http/request",
		Params:    mustJSON(map[string]any{"model": "codex-5.4", "input_tokens": 20, "output_tokens": 5}),
		Channel:   model.ChannelLHTTP,
	})
	_ = e.Observe(&model.ToolCall{
		SessionID: "s-custom-claude",
		Method:    "http/request",
		APIKey:    "sk-ant-proxy-123",
		Params:    mustJSON(map[string]any{"input_tokens": 10, "output_tokens": 2}),
		Channel:   model.ChannelLHTTP,
	})

	snap := e.Snapshot()
	bySession := map[string]SessionSnapshot{}
	for _, item := range snap.Sessions {
		bySession[item.SessionID] = item
	}

	if got := bySession["s-custom-codex"].Provider; got != "openai" {
		t.Fatalf("expected codex model to map provider=openai, got %q", got)
	}
	if got := bySession["s-custom-claude"].Provider; got != "claude" {
		t.Fatalf("expected sk-ant key to map provider=claude, got %q", got)
	}
}

func TestSnapshotIncludesRepoAggregation(t *testing.T) {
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
		SessionID: "s-r1",
		Method:    "tools/call",
		Channel:   model.ChannelLIPC,
		Identity:  map[string]string{"repo_path": "/repo/a"},
		Params:    mustJSON(map[string]any{"input_tokens": 100, "output_tokens": 10}),
	})
	_ = e.Observe(&model.ToolCall{
		SessionID: "s-r2",
		Method:    "tools/call",
		Channel:   model.ChannelLIPC,
		Identity:  map[string]string{"repo_path": "/repo/a"},
		Params:    mustJSON(map[string]any{"input_tokens": 50, "output_tokens": 5}),
	})
	_ = e.Observe(&model.ToolCall{
		SessionID: "s-r3",
		Method:    "tools/call",
		Channel:   model.ChannelLIPC,
		Identity:  map[string]string{"repo_path": "/repo/b"},
		Params:    mustJSON(map[string]any{"input_tokens": 20, "output_tokens": 2}),
	})

	snap := e.Snapshot()
	if snap.ActiveRepos != 2 {
		t.Fatalf("expected active repos=2, got %d", snap.ActiveRepos)
	}
	if len(snap.Repos) != 2 {
		t.Fatalf("expected 2 repo snapshots, got %d", len(snap.Repos))
	}
	byRepo := map[string]RepoSnapshot{}
	for _, item := range snap.Repos {
		byRepo[item.RepoPath] = item
	}
	if got := byRepo["/repo/a"].Sessions; got != 2 {
		t.Fatalf("expected /repo/a sessions=2, got %d", got)
	}
	if got := byRepo["/repo/b"].Sessions; got != 1 {
		t.Fatalf("expected /repo/b sessions=1, got %d", got)
	}
}

func TestSnapshotSplitsSingleSessionAcrossMultipleRepos(t *testing.T) {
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
		SessionID: "s-multi-repo",
		Method:    "tools/call",
		Channel:   model.ChannelLIPC,
		Identity:  map[string]string{"repo_path": "/repo/a"},
		Params:    mustJSON(map[string]any{"model": "gpt-5.4", "input_tokens": 100, "output_tokens": 10}),
	})
	_ = e.Observe(&model.ToolCall{
		SessionID: "s-multi-repo",
		Method:    "tools/call",
		Channel:   model.ChannelLIPC,
		Identity:  map[string]string{"repo_path": "/repo/b"},
		Params:    mustJSON(map[string]any{"model": "gpt-5.4", "input_tokens": 50, "output_tokens": 5}),
	})

	snap := e.Snapshot()
	if snap.ActiveSessions != 1 {
		t.Fatalf("expected one logical session, got %d", snap.ActiveSessions)
	}
	if snap.ActiveRepos != 2 {
		t.Fatalf("expected two repo rows, got %d", snap.ActiveRepos)
	}
	if len(snap.Sessions) != 1 {
		t.Fatalf("expected one session snapshot, got %d", len(snap.Sessions))
	}
	if len(snap.Sessions[0].RepoBreakdown) != 2 {
		t.Fatalf("expected repo breakdown to retain both repos, got %#v", snap.Sessions[0].RepoBreakdown)
	}
	byRepo := map[string]RepoSnapshot{}
	for _, item := range snap.Repos {
		byRepo[item.RepoPath] = item
	}
	if got := byRepo["/repo/a"].Sessions; got != 1 {
		t.Fatalf("expected /repo/a sessions=1, got %d", got)
	}
	if got := byRepo["/repo/b"].Sessions; got != 1 {
		t.Fatalf("expected /repo/b sessions=1, got %d", got)
	}
	if got := byRepo["/repo/a"].Requests; got != 1 {
		t.Fatalf("expected /repo/a requests=1, got %d", got)
	}
	if got := byRepo["/repo/b"].Requests; got != 1 {
		t.Fatalf("expected /repo/b requests=1, got %d", got)
	}
	if len(snap.Models) != 1 || snap.Models[0].RepoCount != 2 {
		t.Fatalf("expected model repo_count=2, got %#v", snap.Models)
	}
}

func TestSkipConnectTransportCost(t *testing.T) {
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
		SessionID: "http-abcd",
		Method:    "https/connect",
		ToolName:  "https_connect",
		Channel:   model.ChannelCHTTPS,
		Params:    mustJSON(map[string]any{"target": "example.com:443"}),
	})

	snap := e.Snapshot()
	if snap.ActiveSessions != 0 {
		t.Fatalf("expected connect transport call to be skipped from cost snapshot, got sessions=%d", snap.ActiveSessions)
	}
}

func TestCollectModelFromJSONStringBody(t *testing.T) {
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
		SessionID: "s-json-body",
		Method:    "https/mitm_request",
		ToolName:  "https_request",
		Channel:   model.ChannelCHTTPS,
		Params: mustJSON(map[string]any{
			"body": "{\"model\":\"gpt-5.3-codex\",\"messages\":[{\"role\":\"user\",\"content\":\"hi\"}]}",
		}),
	})

	snap := e.Snapshot()
	if len(snap.Sessions) != 1 {
		t.Fatalf("expected one session snapshot, got %d", len(snap.Sessions))
	}
	if got := snap.Sessions[0].Model; got != "gpt-5.3-codex" {
		t.Fatalf("expected model from json body, got %q", got)
	}
}

func mustJSON(v any) json.RawMessage {
	raw, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return raw
}

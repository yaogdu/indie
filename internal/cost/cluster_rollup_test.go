package cost

import (
	"testing"
	"time"

	"indie/internal/model"
	"indie/internal/pricing"
)

func TestSnapshotFromSessionsClusterRollups(t *testing.T) {
	now := time.Now().UTC()
	snapshot := SnapshotFromSessions(
		Config{Enabled: true, TaskBudgetUSD: 100},
		pricing.Rates{Default: pricing.ModelRate{InputPer1KUSD: 0.001, OutputPer1KUSD: 0.002}},
		[]SessionSnapshot{
			{
				SessionID:      "sess-shared",
				RepoPath:       "/repo/a",
				NodeID:         "worker-b",
				DeploymentMode: "clustered-active-active",
				Protocol:       "openai_compatible",
				Channel:        model.ChannelLHTTP,
				Provider:       "openai",
				APIKey:         "sk-openai-1",
				Model:          "gpt-5.4",
				InputTokens:    1500,
				OutputTokens:   300,
				Requests:       3,
				TotalUSD:       2.1,
				LastSeen:       now.Add(-1 * time.Minute),
				NodeBreakdown: []NodeCostBreakdown{
					{NodeID: "worker-a", DeploymentMode: "clustered-active-active", Sessions: 1, InputTokens: 600, OutputTokens: 100, Requests: 1, TotalUSD: 0.7, LastSeen: now.Add(-2 * time.Minute)},
					{NodeID: "worker-b", DeploymentMode: "clustered-active-active", Sessions: 1, InputTokens: 900, OutputTokens: 200, Requests: 2, TotalUSD: 1.4, LastSeen: now.Add(-1 * time.Minute)},
				},
			},
			{
				SessionID:      "sess-second",
				RepoPath:       "/repo/b",
				NodeID:         "worker-a",
				DeploymentMode: "clustered-active-active",
				Protocol:       "openai_compatible",
				Channel:        model.ChannelLHTTP,
				Provider:       "openai",
				APIKey:         "sk-openai-2",
				Model:          "gpt-5.4",
				InputTokens:    700,
				OutputTokens:   120,
				Requests:       2,
				TotalUSD:       0.94,
				LastSeen:       now,
			},
			{
				SessionID:      "sess-claude",
				RepoPath:       "/repo/c",
				NodeID:         "worker-c",
				DeploymentMode: "clustered-active-active",
				Protocol:       "claude_code",
				Channel:        model.ChannelCHTTPS,
				Provider:       "claude",
				APIKey:         "sk-ant-1",
				Model:          "claude-4.6",
				InputTokens:    400,
				OutputTokens:   80,
				Requests:       1,
				TotalUSD:       0.56,
				LastSeen:       now.Add(-30 * time.Second),
			},
		},
	)

	if snapshot.ActiveSessions != 3 || snapshot.ActiveRepos != 3 || snapshot.ActiveAPIKeys != 3 {
		t.Fatalf("unexpected snapshot counts: %#v", snapshot)
	}
	if len(snapshot.Models) != 2 {
		t.Fatalf("expected 2 model rollups, got %d", len(snapshot.Models))
	}

	repoByPath := map[string]RepoSnapshot{}
	for _, item := range snapshot.Repos {
		repoByPath[item.RepoPath] = item
	}
	if got := repoByPath["/repo/a"].Sessions; got != 1 {
		t.Fatalf("expected /repo/a sessions=1, got %d", got)
	}
	if len(repoByPath["/repo/a"].NodeBreakdown) != 2 {
		t.Fatalf("expected /repo/a node breakdown across 2 workers, got %#v", repoByPath["/repo/a"].NodeBreakdown)
	}

	apiKeyByID := map[string]APIKeySnapshot{}
	for _, item := range snapshot.APIKeys {
		apiKeyByID[item.APIKey] = item
	}
	if got := apiKeyByID["sk-openai-1"].Requests; got != 3 {
		t.Fatalf("expected sk-openai-1 requests=3, got %d", got)
	}
	if len(apiKeyByID["sk-openai-1"].NodeBreakdown) != 2 {
		t.Fatalf("expected sk-openai-1 node breakdown across 2 workers, got %#v", apiKeyByID["sk-openai-1"].NodeBreakdown)
	}

	modelByName := map[string]ModelSnapshot{}
	for _, item := range snapshot.Models {
		modelByName[item.Model] = item
	}
	gpt := modelByName["gpt-5.4"]
	if gpt.Sessions != 2 || gpt.RepoCount != 2 || gpt.APIKeyCount != 2 {
		t.Fatalf("unexpected gpt-5.4 model rollup: %#v", gpt)
	}
	if len(gpt.NodeBreakdown) != 2 {
		t.Fatalf("expected gpt-5.4 node breakdown across 2 workers, got %#v", gpt.NodeBreakdown)
	}

	sessionByID := map[string]SessionSnapshot{}
	for _, item := range snapshot.Sessions {
		sessionByID[item.SessionID] = item
	}
	shared := sessionByID["sess-shared"]
	if shared.NodeID != "worker-b" || shared.DeploymentMode != "clustered-active-active" {
		t.Fatalf("unexpected sess-shared latest node identity: %#v", shared)
	}
	if len(shared.NodeBreakdown) != 2 {
		t.Fatalf("expected sess-shared node breakdown across 2 workers, got %#v", shared.NodeBreakdown)
	}
}

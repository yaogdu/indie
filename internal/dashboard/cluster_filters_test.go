package dashboard

import (
	"net/url"
	"strings"
	"testing"
	"time"

	"indie/internal/cost"
	"indie/internal/model"
)

func TestFilterAuditEventsByQueryClusterDimensions(t *testing.T) {
	now := time.Now().UTC()
	items := []model.AuditEvent{
		{
			Timestamp:      now.Add(-2 * time.Minute),
			RequestID:      "r-a",
			SessionID:      "sess-a",
			Repo:           "/repo/a",
			NodeID:         "worker-a",
			DeploymentMode: "clustered-active-active",
			Protocol:       "openai_compatible",
			Provider:       "openai",
			Method:         "http/request",
			ToolName:       "responses",
			Channel:        model.ChannelLHTTP,
			Decision:       model.Allow,
			Reason:         "ok",
		},
		{
			Timestamp:      now.Add(-1 * time.Minute),
			RequestID:      "r-b",
			SessionID:      "sess-b",
			Repo:           "/repo/b",
			NodeID:         "worker-b",
			DeploymentMode: "clustered-active-active",
			Protocol:       "claude_code",
			Provider:       "claude",
			Method:         "tools/call",
			ToolName:       "shell_exec",
			Channel:        model.ChannelLIPC,
			Decision:       model.Deny,
			Reason:         "SEC-004",
		},
	}

	filtered, err := filterAuditEventsByQuery(items, url.Values{
		"node_id":         []string{"worker-b"},
		"deployment_mode": []string{"clustered-active-active"},
	})
	if err != nil {
		t.Fatalf("filter by cluster dimensions: %v", err)
	}
	if len(filtered) != 1 || filtered[0].RequestID != "r-b" {
		t.Fatalf("unexpected cluster-dimension filter result: %#v", filtered)
	}

	filtered, err = filterAuditEventsByQuery(items, url.Values{"keyword": []string{"worker-a"}})
	if err != nil {
		t.Fatalf("filter by keyword on node id: %v", err)
	}
	if len(filtered) != 1 || filtered[0].RequestID != "r-a" {
		t.Fatalf("unexpected keyword filter result: %#v", filtered)
	}
}

func TestEnrichAuditEventsWithCostAddsClusterDimensions(t *testing.T) {
	items := []model.AuditEvent{{
		RequestID: "r-1",
		SessionID: "sess-1",
		Method:    "http/request",
		ToolName:  "responses",
	}}
	snap := cost.Snapshot{Sessions: []cost.SessionSnapshot{{
		SessionID:      "sess-1",
		NodeID:         "worker-a",
		DeploymentMode: "clustered-active-active",
		Protocol:       "openai_compatible",
		Provider:       "openai",
		APIKey:         "sk-openai-1",
		Model:          "gpt-5.4",
	}}}

	got := enrichAuditEventsWithCost(items, snap)
	if len(got) != 1 {
		t.Fatalf("expected one audit item, got %d", len(got))
	}
	if got[0].NodeID != "worker-a" || got[0].DeploymentMode != "clustered-active-active" {
		t.Fatalf("expected cluster identity enrichment, got %#v", got[0])
	}
	if got[0].Provider != "openai" || got[0].Protocol != "openai_compatible" || got[0].APIKey != "sk-openai-1" {
		t.Fatalf("expected provider/protocol/api_key enrichment, got %#v", got[0])
	}
	if modelName := got[0].Identity["model"]; modelName != "gpt-5.4" {
		t.Fatalf("expected model enrichment, got %q", modelName)
	}
}

func TestIndexHTMLContainsClusterObservabilityControls(t *testing.T) {
	for _, needle := range []string{
		"traffic_node",
		"traffic_deployment_mode",
		"audit_node",
		"audit_deployment_mode",
		"cost_node",
		"cost_deployment_mode",
		"ops_cluster_support",
		"ops_cluster_coordination",
		"By Model",
	} {
		if !strings.Contains(indexHTML, needle) {
			t.Fatalf("expected index HTML to contain %q", needle)
		}
	}
}

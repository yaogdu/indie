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

func TestFilterAuditEventsByQueryGovernedIngressDimensions(t *testing.T) {
	now := time.Now().UTC()
	items := []model.AuditEvent{
		{
			Timestamp: now.Add(-2 * time.Minute),
			RequestID: "r-governed-base",
			SessionID: "sess-governed-base",
			Repo:      "/repo/base",
			Method:    "single_entry/responses",
			ToolName:  "responses",
			Channel:   model.ChannelLHTTP,
			Decision:  model.Allow,
			Reason:    "ok",
			Identity: map[string]string{
				"ingress_mode":        "base_url",
				"upstream_profile_id": "openai-team-a",
				"route_source":        "api_key_model_exact",
				"original_target":     "api.openai.com:443/v1/responses",
			},
		},
		{
			Timestamp: now.Add(-1 * time.Minute),
			RequestID: "r-governed-proxy",
			SessionID: "sess-governed-proxy",
			Repo:      "/repo/proxy",
			Method:    "https/mitm_request",
			ToolName:  "https_request",
			Channel:   model.ChannelCHTTPS,
			Decision:  model.Allow,
			Reason:    "ok",
			Identity: map[string]string{
				"ingress_mode":         "explicit_proxy",
				"upstream_profile_id":  "anthropic-team-b",
				"route_source":         "protocol_route:claude_code",
				"original_target_host": "api.anthropic.com",
				"original_target_port": "443",
				"original_target_path": "/v1/messages",
			},
		},
	}

	filtered, err := filterAuditEventsByQuery(items, url.Values{"ingress_mode": []string{"explicit_proxy"}})
	if err != nil {
		t.Fatalf("filter by ingress_mode: %v", err)
	}
	if len(filtered) != 1 || filtered[0].RequestID != "r-governed-proxy" {
		t.Fatalf("unexpected ingress filter result: %#v", filtered)
	}

	filtered, err = filterAuditEventsByQuery(items, url.Values{"upstream_profile_id": []string{"openai-team-a"}})
	if err != nil {
		t.Fatalf("filter by upstream_profile_id: %v", err)
	}
	if len(filtered) != 1 || filtered[0].RequestID != "r-governed-base" {
		t.Fatalf("unexpected upstream profile filter result: %#v", filtered)
	}

	filtered, err = filterAuditEventsByQuery(items, url.Values{"route_source": []string{"protocol_route:claude_code"}})
	if err != nil {
		t.Fatalf("filter by route_source: %v", err)
	}
	if len(filtered) != 1 || filtered[0].RequestID != "r-governed-proxy" {
		t.Fatalf("unexpected route_source filter result: %#v", filtered)
	}

	filtered, err = filterAuditEventsByQuery(items, url.Values{"original_target": []string{"api.anthropic.com:443/v1/messages"}})
	if err != nil {
		t.Fatalf("filter by original_target: %v", err)
	}
	if len(filtered) != 1 || filtered[0].RequestID != "r-governed-proxy" {
		t.Fatalf("unexpected original_target filter result: %#v", filtered)
	}

	filtered, err = filterAuditEventsByQuery(items, url.Values{"keyword": []string{"openai-team-a"}})
	if err != nil {
		t.Fatalf("filter by keyword on upstream profile: %v", err)
	}
	if len(filtered) != 1 || filtered[0].RequestID != "r-governed-base" {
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
		"traffic_ingress_mode",
		"traffic_upstream_profile",
		"traffic_route_source",
		"traffic_original_target",
		"audit_ingress_mode",
		"audit_upstream_profile",
		"audit_route_source",
		"audit_original_target",
		"cost_ingress_mode",
		"Ingress Modes",
		"Original Target",
		"Upstream Profile",
		"Route Source",
		"ops_cluster_support",
		"ops_cluster_coordination",
		"By Model",
	} {
		if !strings.Contains(indexHTML, needle) {
			t.Fatalf("expected index HTML to contain %q", needle)
		}
	}
}

package cp

import (
	"time"

	"indie/internal/cost"
	"indie/internal/model"
)

type valueCount struct {
	Value string `json:"value"`
	Count int    `json:"count"`
}

type costBucket struct {
	Label             string    `json:"label"`
	Provider          string    `json:"provider,omitempty"`
	Protocol          string    `json:"protocol,omitempty"`
	Sessions          int       `json:"sessions,omitempty"`
	Requests          int64     `json:"requests"`
	EstimatedRequests int64     `json:"estimated_requests,omitempty"`
	InputTokens       int64     `json:"input_tokens"`
	OutputTokens      int64     `json:"output_tokens"`
	TotalUSD          float64   `json:"total_usd"`
	LastSeen          time.Time `json:"last_seen,omitempty"`
}

type auditActivitySummary struct {
	WindowStart time.Time    `json:"window_start"`
	WindowEnd   time.Time    `json:"window_end"`
	Total       int          `json:"total"`
	LatestAt    time.Time    `json:"latest_at,omitempty"`
	Decisions   []valueCount `json:"decisions,omitempty"`
	Channels    []valueCount `json:"channels,omitempty"`
	Providers   []valueCount `json:"providers,omitempty"`
	Protocols   []valueCount `json:"protocols,omitempty"`
	Nodes       []valueCount `json:"nodes,omitempty"`
	Repos       []valueCount `json:"repos,omitempty"`
	Sessions    []valueCount `json:"sessions,omitempty"`
}

type auditQueryFilter struct {
	ClusterID string `json:"cluster_id,omitempty"`
	Hours     int    `json:"hours"`
	Limit     int    `json:"limit"`
	NodeID    string `json:"node_id,omitempty"`
	Decision  string `json:"decision,omitempty"`
	Channel   string `json:"channel,omitempty"`
	Provider  string `json:"provider,omitempty"`
	Protocol  string `json:"protocol,omitempty"`
	Repo      string `json:"repo,omitempty"`
	SessionID string `json:"session_id,omitempty"`
	Keyword   string `json:"keyword,omitempty"`
}

type auditQueryResponse struct {
	GeneratedAt time.Time            `json:"generated_at"`
	Filters     auditQueryFilter     `json:"filters"`
	WindowStart time.Time            `json:"window_start"`
	WindowEnd   time.Time            `json:"window_end"`
	Scanned     int                  `json:"scanned"`
	Matched     int                  `json:"matched"`
	Items       []model.AuditEvent   `json:"items"`
	Summary     auditActivitySummary `json:"summary"`
}

type sidecarInventoryFilter struct {
	ClusterID    string `json:"cluster_id,omitempty"`
	Hours        int    `json:"hours"`
	Limit        int    `json:"limit"`
	Query        string `json:"query,omitempty"`
	Health       string `json:"health,omitempty"`
	Version      string `json:"version,omitempty"`
	Repo         string `json:"repo,omitempty"`
	PolicyStatus string `json:"policy_status,omitempty"`
	Connected    string `json:"connected,omitempty"`
}

type sidecarInventoryItem struct {
	Node               nodeView  `json:"node"`
	PrimaryRepo        string    `json:"primary_repo,omitempty"`
	RecentRepos        []string  `json:"recent_repos,omitempty"`
	RecentProviders    []string  `json:"recent_providers,omitempty"`
	RecentProtocols    []string  `json:"recent_protocols,omitempty"`
	RecentModels       []string  `json:"recent_models,omitempty"`
	RecentAuditTotal   int       `json:"recent_audit_total"`
	RecentAllow        int       `json:"recent_allow"`
	RecentDeny         int       `json:"recent_deny"`
	RecentApprove      int       `json:"recent_approve"`
	RecentAuditAt      time.Time `json:"recent_audit_at,omitempty"`
	RecentCostUSD      float64   `json:"recent_cost_usd"`
	RecentRequests     int64     `json:"recent_requests"`
	RecentInputTokens  int64     `json:"recent_input_tokens"`
	RecentOutputTokens int64     `json:"recent_output_tokens"`
	RecentSessions     int       `json:"recent_sessions"`
}

type sidecarInventoryAggregates struct {
	Health       []valueCount `json:"health,omitempty"`
	PolicyStatus []valueCount `json:"policy_status,omitempty"`
	Repos        []valueCount `json:"repos,omitempty"`
}

type sidecarInventoryResponse struct {
	GeneratedAt time.Time                  `json:"generated_at"`
	Filters     sidecarInventoryFilter     `json:"filters"`
	WindowStart time.Time                  `json:"window_start"`
	WindowEnd   time.Time                  `json:"window_end"`
	Total       int                        `json:"total"`
	Matched     int                        `json:"matched"`
	Items       []sidecarInventoryItem     `json:"items"`
	Aggregates  sidecarInventoryAggregates `json:"aggregates"`
}

type sidecarCostContext struct {
	Sessions          int                    `json:"sessions"`
	RepoCount         int                    `json:"repo_count"`
	APIKeyCount       int                    `json:"api_key_count"`
	ModelCount        int                    `json:"model_count"`
	Requests          int64                  `json:"requests"`
	EstimatedRequests int64                  `json:"estimated_requests"`
	InputTokens       int64                  `json:"input_tokens"`
	OutputTokens      int64                  `json:"output_tokens"`
	TotalUSD          float64                `json:"total_usd"`
	LastSeen          time.Time              `json:"last_seen,omitempty"`
	TopRepos          []costBucket           `json:"top_repos,omitempty"`
	TopAPIKeys        []costBucket           `json:"top_api_keys,omitempty"`
	TopModels         []costBucket           `json:"top_models,omitempty"`
	SessionItems      []cost.SessionSnapshot `json:"session_items,omitempty"`
}

type sidecarDetailResponse struct {
	GeneratedAt time.Time            `json:"generated_at"`
	WindowStart time.Time            `json:"window_start"`
	WindowEnd   time.Time            `json:"window_end"`
	Item        sidecarInventoryItem `json:"item"`
	RecentAudit auditQueryResponse   `json:"recent_audit"`
	RecentCost  sidecarCostContext   `json:"recent_cost"`
}

type clusterCostSummary struct {
	ActiveSessions    int          `json:"active_sessions"`
	ActiveRepos       int          `json:"active_repos"`
	ActiveAPIKeys     int          `json:"active_api_keys"`
	ActiveModels      int          `json:"active_models"`
	BlockedSessions   int          `json:"blocked_sessions"`
	BlockedAPIKeys    int          `json:"blocked_api_keys"`
	Requests          int64        `json:"requests"`
	EstimatedRequests int64        `json:"estimated_requests"`
	InputTokens       int64        `json:"input_tokens"`
	OutputTokens      int64        `json:"output_tokens"`
	TotalUSD          float64      `json:"total_usd"`
	TopRepos          []costBucket `json:"top_repos,omitempty"`
	TopModels         []costBucket `json:"top_models,omitempty"`
	TopAPIKeys        []costBucket `json:"top_api_keys,omitempty"`
}

type clusterOverviewResponse struct {
	clusterOverview
	RecentAudit   auditActivitySummary `json:"recent_audit"`
	RecentCost    clusterCostSummary   `json:"recent_cost"`
	TemplateCount int                  `json:"template_count"`
	DraftCount    int                  `json:"draft_count"`
	VersionCount  int                  `json:"version_count"`
}

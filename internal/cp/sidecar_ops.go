package cp

import (
	"net/http"
	"sort"
	"strings"
	"time"

	"indie/internal/cost"
	"indie/internal/model"
)

func (s *Server) handleSidecars(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	filter := sidecarInventoryFilterFromRequest(r, s.requestClusterID(r))
	response, err := s.buildSidecarInventoryResponse(filter)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleSidecarDetail(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	nodeID := strings.TrimSpace(strings.TrimPrefix(r.URL.Path, "/api/v1/sidecars/"))
	if nodeID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "node_id is required"})
		return
	}
	filter := sidecarInventoryFilterFromRequest(r, s.requestClusterID(r))
	filter.Limit = 1000
	response, err := s.buildSidecarInventoryResponse(filter)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	var selected *sidecarInventoryItem
	for _, item := range response.Items {
		if item.Node.NodeID == nodeID {
			copyItem := item
			selected = &copyItem
			break
		}
	}
	if selected == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "sidecar not found"})
		return
	}
	auditData := auditQueryResponse{}
	if s.stores != nil && s.stores.Audit != nil {
		queryData, err := s.queryAuditData(auditQueryFilter{
			ClusterID: filter.ClusterID,
			Hours:     filter.Hours,
			Limit:     20,
			NodeID:    nodeID,
		})
		if err == nil {
			auditData = queryData.response()
		}
	}
	costByNode := s.nodeCostContexts(s.analyticsSnapshot())
	writeJSON(w, http.StatusOK, sidecarDetailResponse{
		GeneratedAt: s.now(),
		WindowStart: response.WindowStart,
		WindowEnd:   response.WindowEnd,
		Item:        *selected,
		RecentAudit: auditData,
		RecentCost:  costByNode[nodeID],
	})
}

func sidecarInventoryFilterFromRequest(r *http.Request, clusterID string) sidecarInventoryFilter {
	query := r.URL.Query()
	return sidecarInventoryFilter{
		ClusterID:    clusterID,
		Hours:        parseAuditHours(query.Get("hours"), defaultAuditWindowHours),
		Limit:        parseLimit(query.Get("limit"), 200),
		Query:        strings.TrimSpace(query.Get("query")),
		Health:       strings.TrimSpace(query.Get("health")),
		Version:      strings.TrimSpace(query.Get("version")),
		Repo:         strings.TrimSpace(query.Get("repo")),
		PolicyStatus: strings.TrimSpace(query.Get("policy_status")),
		Connected:    strings.TrimSpace(query.Get("connected")),
	}
}

func (s *Server) buildSidecarInventoryResponse(filter sidecarInventoryFilter) (sidecarInventoryResponse, error) {
	items, err := s.listNodeViews(filter.ClusterID, 1000)
	if err != nil {
		return sidecarInventoryResponse{}, err
	}
	windowEnd := s.now().UTC()
	windowStart := windowEnd.Add(-time.Duration(filter.Hours) * time.Hour)
	auditItems := s.recentClusterAuditEvents(filter.ClusterID, filter.Hours)
	auditByNode, auditReposByNode, auditProvidersByNode, auditProtocolsByNode := summarizeAuditByNode(auditItems)
	costByNode := s.nodeCostContexts(s.analyticsSnapshot())
	allItems := make([]sidecarInventoryItem, 0, len(items))
	for _, node := range items {
		allItems = append(allItems, buildSidecarInventoryItem(node, auditByNode[node.NodeID], auditReposByNode[node.NodeID], auditProvidersByNode[node.NodeID], auditProtocolsByNode[node.NodeID], costByNode[node.NodeID]))
	}
	matchedAll := make([]sidecarInventoryItem, 0, len(allItems))
	for _, item := range allItems {
		if matchesSidecarFilter(item, filter) {
			matchedAll = append(matchedAll, item)
		}
	}
	response := sidecarInventoryResponse{
		GeneratedAt: s.now(),
		Filters:     filter,
		WindowStart: windowStart,
		WindowEnd:   windowEnd,
		Total:       len(allItems),
		Matched:     len(matchedAll),
		Aggregates:  summarizeSidecarAggregates(matchedAll),
	}
	if len(matchedAll) > filter.Limit {
		response.Items = matchedAll[:filter.Limit]
	} else {
		response.Items = matchedAll
	}
	return response, nil
}

func buildSidecarInventoryItem(node nodeView, audit nodeAuditSummary, auditRepos []string, auditProviders []string, auditProtocols []string, costCtx sidecarCostContext) sidecarInventoryItem {
	repos := append([]string(nil), costBucketLabels(costCtx.TopRepos)...)
	repos = appendUniqueStrings(repos, auditRepos...)
	providers := append([]string(nil), labelsFromBuckets(costCtx.TopModels, func(item costBucket) string { return item.Provider })...)
	providers = appendUniqueStrings(providers, auditProviders...)
	protocols := append([]string(nil), labelsFromBuckets(costCtx.TopModels, func(item costBucket) string { return item.Protocol })...)
	protocols = appendUniqueStrings(protocols, auditProtocols...)
	models := costBucketLabels(costCtx.TopModels)
	primaryRepo := ""
	if len(repos) > 0 {
		primaryRepo = repos[0]
	}
	return sidecarInventoryItem{
		Node:               node,
		PrimaryRepo:        primaryRepo,
		RecentRepos:        repos,
		RecentProviders:    providers,
		RecentProtocols:    protocols,
		RecentModels:       models,
		RecentAuditTotal:   audit.Total,
		RecentAllow:        audit.Allow,
		RecentDeny:         audit.Deny,
		RecentApprove:      audit.Approve,
		RecentAuditAt:      audit.LatestAt,
		RecentCostUSD:      costCtx.TotalUSD,
		RecentRequests:     costCtx.Requests,
		RecentInputTokens:  costCtx.InputTokens,
		RecentOutputTokens: costCtx.OutputTokens,
		RecentSessions:     costCtx.Sessions,
	}
}

type nodeAuditSummary struct {
	Total    int
	Allow    int
	Deny     int
	Approve  int
	LatestAt time.Time
}

func summarizeAuditByNode(events []model.AuditEvent) (map[string]nodeAuditSummary, map[string][]string, map[string][]string, map[string][]string) {
	summaries := make(map[string]nodeAuditSummary, 16)
	repos := make(map[string][]string, 16)
	providers := make(map[string][]string, 16)
	protocols := make(map[string][]string, 16)
	for _, event := range events {
		nodeID := strings.TrimSpace(event.NodeID)
		if nodeID == "" {
			continue
		}
		summary := summaries[nodeID]
		summary.Total++
		switch event.Decision {
		case model.Allow:
			summary.Allow++
		case model.Deny:
			summary.Deny++
		case model.Approve:
			summary.Approve++
		}
		if event.Timestamp.After(summary.LatestAt) {
			summary.LatestAt = event.Timestamp
		}
		summaries[nodeID] = summary
		if repo := strings.TrimSpace(event.Repo); repo != "" {
			repos[nodeID] = appendUniqueStrings(repos[nodeID], repo)
		}
		if provider := strings.TrimSpace(event.Provider); provider != "" {
			providers[nodeID] = appendUniqueStrings(providers[nodeID], provider)
		}
		if protocol := strings.TrimSpace(event.Protocol); protocol != "" {
			protocols[nodeID] = appendUniqueStrings(protocols[nodeID], protocol)
		}
	}
	return summaries, repos, providers, protocols
}

func matchesSidecarFilter(item sidecarInventoryItem, filter sidecarInventoryFilter) bool {
	if filter.Health != "" && !strings.EqualFold(item.Node.Health, filter.Health) {
		return false
	}
	if filter.Version != "" && !strings.Contains(strings.ToLower(item.Node.Version), strings.ToLower(filter.Version)) {
		return false
	}
	if filter.Repo != "" {
		matchedRepo := strings.Contains(strings.ToLower(item.PrimaryRepo), strings.ToLower(filter.Repo))
		if !matchedRepo {
			for _, repo := range item.RecentRepos {
				if strings.Contains(strings.ToLower(repo), strings.ToLower(filter.Repo)) {
					matchedRepo = true
					break
				}
			}
		}
		if !matchedRepo {
			return false
		}
	}
	if filter.PolicyStatus != "" && !strings.EqualFold(item.Node.PolicyPublishStatus, filter.PolicyStatus) {
		return false
	}
	if filter.Connected != "" {
		expect, ok := parseConnectedFilter(filter.Connected)
		if ok && item.Node.Connected != expect {
			return false
		}
	}
	if filter.Query != "" {
		blob := strings.ToLower(strings.Join(append([]string{
			item.Node.NodeID,
			item.Node.SessionID,
			item.Node.Version,
			item.Node.DeploymentMode,
			item.PrimaryRepo,
		}, append(append(append([]string{}, item.RecentRepos...), item.RecentProviders...), item.RecentModels...)...), " "))
		if !strings.Contains(blob, strings.ToLower(filter.Query)) {
			return false
		}
	}
	return true
}

func summarizeSidecarAggregates(items []sidecarInventoryItem) sidecarInventoryAggregates {
	healthCounts := map[string]int{}
	policyCounts := map[string]int{}
	repoCounts := map[string]int{}
	for _, item := range items {
		healthCounts[item.Node.Health]++
		status := firstNonEmpty(item.Node.PolicyPublishStatus, "none")
		policyCounts[status]++
		if item.PrimaryRepo != "" {
			repoCounts[item.PrimaryRepo]++
		}
	}
	return sidecarInventoryAggregates{
		Health:       countMapToSlice(healthCounts, 8),
		PolicyStatus: countMapToSlice(policyCounts, 8),
		Repos:        countMapToSlice(repoCounts, 8),
	}
}

func (s *Server) makeOverviewResponse(base clusterOverview, clusterID string) clusterOverviewResponse {
	response := clusterOverviewResponse{clusterOverview: base}
	if s.stores != nil && s.stores.Audit != nil {
		if queryData, err := s.queryAuditData(auditQueryFilter{ClusterID: clusterID, Hours: defaultAuditWindowHours, Limit: maxAuditExportLimit}); err == nil {
			response.RecentAudit = queryData.summary
		}
	}
	response.RecentCost = summarizeClusterCost(s.analyticsSnapshot())
	if drafts, err := s.runtimeStore.ListDrafts(1000); err == nil {
		response.DraftCount = len(drafts)
	}
	if versions, err := s.runtimeStore.ListPolicyVersions(1000); err == nil {
		response.VersionCount = len(versions)
	}
	if catalog, err := loadPolicyTemplateCatalog(); err == nil {
		response.TemplateCount = len(catalog.List())
	}
	return response
}

func (s *Server) recentClusterAuditEvents(clusterID string, hours int) []model.AuditEvent {
	if s.stores == nil || s.stores.Audit == nil {
		return nil
	}
	data, err := s.queryAuditData(auditQueryFilter{ClusterID: clusterID, Hours: hours, Limit: maxAuditExportLimit})
	if err != nil {
		return nil
	}
	return data.items
}

func (s *Server) analyticsSnapshot() cost.Snapshot {
	if s.stores == nil || s.stores.Analytics == nil {
		return cost.Snapshot{}
	}
	return s.stores.Analytics.Snapshot()
}

type nodeCostAccumulator struct {
	ctx          sidecarCostContext
	repoBuckets  map[string]*costBucket
	apiBuckets   map[string]*costBucket
	modelBuckets map[string]*costBucket
}

func (s *Server) nodeCostContexts(snapshot cost.Snapshot) map[string]sidecarCostContext {
	acc := make(map[string]*nodeCostAccumulator, len(snapshot.Sessions))
	for _, session := range snapshot.Sessions {
		nodeID := strings.TrimSpace(session.NodeID)
		if nodeID == "" {
			continue
		}
		current, ok := acc[nodeID]
		if !ok {
			current = &nodeCostAccumulator{
				repoBuckets:  map[string]*costBucket{},
				apiBuckets:   map[string]*costBucket{},
				modelBuckets: map[string]*costBucket{},
			}
			acc[nodeID] = current
		}
		current.ctx.Sessions++
		current.ctx.Requests += session.Requests
		current.ctx.EstimatedRequests += session.EstimatedRequests
		current.ctx.InputTokens += session.InputTokens
		current.ctx.OutputTokens += session.OutputTokens
		current.ctx.TotalUSD += session.TotalUSD
		if session.LastSeen.After(current.ctx.LastSeen) {
			current.ctx.LastSeen = session.LastSeen
		}
		current.ctx.SessionItems = append(current.ctx.SessionItems, session)
		bucketFromSession(current.repoBuckets, firstNonEmpty(session.RepoPath, "(none)"), session.Provider, session.Protocol, session)
		bucketFromSession(current.apiBuckets, firstNonEmpty(session.APIKey, "(none)"), session.Provider, session.Protocol, session)
		bucketFromSession(current.modelBuckets, firstNonEmpty(session.Model, "(none)"), session.Provider, session.Protocol, session)
	}
	out := make(map[string]sidecarCostContext, len(acc))
	for nodeID, current := range acc {
		current.ctx.RepoCount = len(current.repoBuckets)
		current.ctx.APIKeyCount = len(current.apiBuckets)
		current.ctx.ModelCount = len(current.modelBuckets)
		current.ctx.TopRepos = sortBuckets(current.repoBuckets, 6)
		current.ctx.TopAPIKeys = sortBuckets(current.apiBuckets, 6)
		current.ctx.TopModels = sortBuckets(current.modelBuckets, 6)
		sort.Slice(current.ctx.SessionItems, func(i, j int) bool {
			if current.ctx.SessionItems[i].LastSeen.Equal(current.ctx.SessionItems[j].LastSeen) {
				return current.ctx.SessionItems[i].SessionID < current.ctx.SessionItems[j].SessionID
			}
			return current.ctx.SessionItems[i].LastSeen.After(current.ctx.SessionItems[j].LastSeen)
		})
		if len(current.ctx.SessionItems) > 8 {
			current.ctx.SessionItems = current.ctx.SessionItems[:8]
		}
		out[nodeID] = current.ctx
	}
	return out
}

func bucketFromSession(buckets map[string]*costBucket, label string, provider string, protocol string, session cost.SessionSnapshot) {
	bucket, ok := buckets[label]
	if !ok {
		bucket = &costBucket{Label: label, Provider: provider, Protocol: protocol}
		buckets[label] = bucket
	}
	bucket.Sessions++
	bucket.Requests += session.Requests
	bucket.EstimatedRequests += session.EstimatedRequests
	bucket.InputTokens += session.InputTokens
	bucket.OutputTokens += session.OutputTokens
	bucket.TotalUSD += session.TotalUSD
	if session.LastSeen.After(bucket.LastSeen) {
		bucket.LastSeen = session.LastSeen
	}
}

func sortBuckets(buckets map[string]*costBucket, limit int) []costBucket {
	items := make([]costBucket, 0, len(buckets))
	for _, bucket := range buckets {
		items = append(items, *bucket)
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].TotalUSD == items[j].TotalUSD {
			if items[i].Requests == items[j].Requests {
				return items[i].Label < items[j].Label
			}
			return items[i].Requests > items[j].Requests
		}
		return items[i].TotalUSD > items[j].TotalUSD
	})
	if limit > 0 && len(items) > limit {
		items = items[:limit]
	}
	return items
}

func summarizeClusterCost(snapshot cost.Snapshot) clusterCostSummary {
	summary := clusterCostSummary{
		ActiveSessions:  snapshot.ActiveSessions,
		ActiveRepos:     snapshot.ActiveRepos,
		ActiveAPIKeys:   snapshot.ActiveAPIKeys,
		ActiveModels:    len(snapshot.Models),
		BlockedSessions: snapshot.BlockedSessions,
		BlockedAPIKeys:  snapshot.BlockedAPIKeys,
		TotalUSD:        snapshot.TotalUSD,
	}
	for _, session := range snapshot.Sessions {
		summary.Requests += session.Requests
		summary.EstimatedRequests += session.EstimatedRequests
		summary.InputTokens += session.InputTokens
		summary.OutputTokens += session.OutputTokens
	}
	repoBuckets := map[string]*costBucket{}
	for _, repo := range snapshot.Repos {
		bucket := &costBucket{
			Label:             repo.RepoPath,
			Sessions:          repo.Sessions,
			Requests:          repo.Requests,
			EstimatedRequests: repo.EstimatedRequests,
			InputTokens:       repo.InputTokens,
			OutputTokens:      repo.OutputTokens,
			TotalUSD:          repo.TotalUSD,
			LastSeen:          repo.LastSeen,
		}
		repoBuckets[repo.RepoPath] = bucket
	}
	modelBuckets := map[string]*costBucket{}
	for _, item := range snapshot.Models {
		label := item.Model
		if label == "" {
			label = item.Protocol
		}
		modelBuckets[label] = &costBucket{
			Label:             label,
			Provider:          item.Provider,
			Protocol:          item.Protocol,
			Sessions:          item.Sessions,
			Requests:          item.Requests,
			EstimatedRequests: item.EstimatedRequests,
			InputTokens:       item.InputTokens,
			OutputTokens:      item.OutputTokens,
			TotalUSD:          item.TotalUSD,
			LastSeen:          item.LastSeen,
		}
	}
	apiBuckets := map[string]*costBucket{}
	for _, item := range snapshot.APIKeys {
		label := item.APIKey
		if label == "" {
			label = item.Provider
		}
		apiBuckets[label] = &costBucket{
			Label:             label,
			Provider:          item.Provider,
			Protocol:          item.Protocol,
			Sessions:          item.Sessions,
			Requests:          item.Requests,
			EstimatedRequests: item.EstimatedRequests,
			InputTokens:       item.InputTokens,
			OutputTokens:      item.OutputTokens,
			TotalUSD:          item.TotalUSD,
			LastSeen:          item.LastSeen,
		}
	}
	summary.TopRepos = sortBuckets(repoBuckets, 6)
	summary.TopModels = sortBuckets(modelBuckets, 6)
	summary.TopAPIKeys = sortBuckets(apiBuckets, 6)
	return summary
}

func appendUniqueStrings(dst []string, values ...string) []string {
	seen := make(map[string]struct{}, len(dst))
	for _, item := range dst {
		seen[strings.ToLower(item)] = struct{}{}
	}
	for _, value := range values {
		trimmed := strings.TrimSpace(value)
		if trimmed == "" {
			continue
		}
		key := strings.ToLower(trimmed)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		dst = append(dst, trimmed)
	}
	return dst
}

func costBucketLabels(items []costBucket) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		out = appendUniqueStrings(out, item.Label)
	}
	return out
}

func labelsFromBuckets(items []costBucket, pick func(costBucket) string) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		out = appendUniqueStrings(out, pick(item))
	}
	return out
}

func parseConnectedFilter(raw string) (bool, bool) {
	raw = strings.TrimSpace(strings.ToLower(raw))
	switch raw {
	case "1", "true", "yes", "connected":
		return true, true
	case "0", "false", "no", "disconnected", "offline":
		return false, true
	default:
		return false, false
	}
}

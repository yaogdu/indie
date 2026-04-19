package cp

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"indie/internal/model"
)

const (
	defaultAuditWindowHours = 24
	defaultAuditQueryLimit  = 200
	maxAuditExportLimit     = 5000
)

type auditQueryData struct {
	generatedAt time.Time
	filter      auditQueryFilter
	windowStart time.Time
	windowEnd   time.Time
	scanned     int
	matched     int
	items       []model.AuditEvent
	summary     auditActivitySummary
}

func (s *Server) handleAuditQuery(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	data, err := s.queryAuditData(auditQueryFilterFromRequest(r, s.requestClusterID(r), defaultAuditQueryLimit))
	if err != nil {
		status := http.StatusInternalServerError
		if strings.Contains(err.Error(), "unavailable") {
			status = http.StatusServiceUnavailable
		}
		writeJSON(w, status, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, data.response())
}

func (s *Server) handleAuditExport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	filter := auditQueryFilterFromRequest(r, s.requestClusterID(r), 1000)
	if filter.Limit <= 0 || filter.Limit > maxAuditExportLimit {
		filter.Limit = maxAuditExportLimit
	}
	data, err := s.queryAuditData(filter)
	if err != nil {
		status := http.StatusInternalServerError
		if strings.Contains(err.Error(), "unavailable") {
			status = http.StatusServiceUnavailable
		}
		writeJSON(w, status, map[string]any{"error": err.Error()})
		return
	}
	format := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("format")))
	if format == "" {
		format = "ndjson"
	}
	filename := fmt.Sprintf("indie-control-plane-audit-%s.%s", s.now().UTC().Format("20060102-150405"), format)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
	switch format {
	case "json":
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(data.response())
	case "csv":
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		writeAuditCSV(w, data.items)
	default:
		w.Header().Set("Content-Type", "application/x-ndjson; charset=utf-8")
		enc := json.NewEncoder(w)
		for _, item := range chronologicalEvents(data.items) {
			_ = enc.Encode(item)
		}
	}
}

func writeAuditCSV(w http.ResponseWriter, items []model.AuditEvent) {
	writer := csv.NewWriter(w)
	_ = writer.Write([]string{"timestamp", "request_id", "session_id", "repo", "node_id", "protocol", "provider", "api_key", "tool_name", "method", "action", "channel", "direction", "decision", "reason"})
	for _, item := range chronologicalEvents(items) {
		_ = writer.Write([]string{
			item.Timestamp.UTC().Format(time.RFC3339),
			item.RequestID,
			item.SessionID,
			item.Repo,
			item.NodeID,
			item.Protocol,
			item.Provider,
			item.APIKey,
			item.ToolName,
			item.Method,
			item.Action,
			string(item.Channel),
			string(item.Direction),
			string(item.Decision),
			item.Reason,
		})
	}
	writer.Flush()
}

func (d auditQueryData) response() auditQueryResponse {
	return auditQueryResponse{
		GeneratedAt: d.generatedAt,
		Filters:     d.filter,
		WindowStart: d.windowStart,
		WindowEnd:   d.windowEnd,
		Scanned:     d.scanned,
		Matched:     d.matched,
		Items:       cloneAuditEvents(d.items),
		Summary:     d.summary,
	}
}

func (s *Server) queryAuditData(filter auditQueryFilter) (auditQueryData, error) {
	now := s.now().UTC()
	if filter.Hours <= 0 {
		filter.Hours = defaultAuditWindowHours
	}
	if filter.Limit <= 0 {
		filter.Limit = defaultAuditQueryLimit
	}
	filter.NodeID = strings.TrimSpace(filter.NodeID)
	filter.Decision = strings.ToUpper(strings.TrimSpace(filter.Decision))
	filter.Channel = strings.ToUpper(strings.TrimSpace(filter.Channel))
	filter.Provider = strings.TrimSpace(filter.Provider)
	filter.Protocol = strings.TrimSpace(filter.Protocol)
	filter.Repo = strings.TrimSpace(filter.Repo)
	filter.SessionID = strings.TrimSpace(filter.SessionID)
	filter.Keyword = strings.TrimSpace(filter.Keyword)
	filter.ClusterID = strings.TrimSpace(filter.ClusterID)
	windowStart := now.Add(-time.Duration(filter.Hours) * time.Hour)
	if s.stores == nil || s.stores.Audit == nil {
		return auditQueryData{}, fmt.Errorf("audit store unavailable")
	}
	sourceLimit := filter.Limit * 10
	if sourceLimit < 5000 {
		sourceLimit = 5000
	}
	if sourceLimit > 50000 {
		sourceLimit = 50000
	}
	events, err := s.stores.Audit.ListSince(windowStart, sourceLimit)
	if err != nil {
		return auditQueryData{}, err
	}
	clusterNodes, err := s.clusterNodeSet(filter.ClusterID)
	if err != nil {
		return auditQueryData{}, err
	}
	matched := make([]model.AuditEvent, 0, len(events))
	for _, event := range events {
		if !auditEventMatches(event, filter, clusterNodes) {
			continue
		}
		matched = append(matched, event)
	}
	sort.Slice(matched, func(i, j int) bool {
		if matched[i].Timestamp.Equal(matched[j].Timestamp) {
			return matched[i].RecordID > matched[j].RecordID
		}
		return matched[i].Timestamp.After(matched[j].Timestamp)
	})
	resultItems := matched
	if len(resultItems) > filter.Limit {
		resultItems = resultItems[:filter.Limit]
	}
	return auditQueryData{
		generatedAt: now,
		filter:      filter,
		windowStart: windowStart,
		windowEnd:   now,
		scanned:     len(events),
		matched:     len(matched),
		items:       cloneAuditEvents(resultItems),
		summary:     summarizeAuditEvents(matched, windowStart, now),
	}, nil
}

func auditQueryFilterFromRequest(r *http.Request, clusterID string, fallbackLimit int) auditQueryFilter {
	query := r.URL.Query()
	return auditQueryFilter{
		ClusterID: clusterID,
		Hours:     parseAuditHours(query.Get("hours"), defaultAuditWindowHours),
		Limit:     parseLimit(query.Get("limit"), fallbackLimit),
		NodeID:    query.Get("node_id"),
		Decision:  query.Get("decision"),
		Channel:   query.Get("channel"),
		Provider:  query.Get("provider"),
		Protocol:  query.Get("protocol"),
		Repo:      query.Get("repo"),
		SessionID: query.Get("session_id"),
		Keyword:   query.Get("keyword"),
	}
}

func parseAuditHours(raw string, fallback int) int {
	if fallback <= 0 {
		fallback = defaultAuditWindowHours
	}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return fallback
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value <= 0 {
		return fallback
	}
	if value > 720 {
		return 720
	}
	return value
}

func (s *Server) clusterNodeSet(clusterID string) (map[string]struct{}, error) {
	clusterID = strings.TrimSpace(clusterID)
	if clusterID == "" || s.stores == nil || s.stores.Nodes == nil {
		return nil, nil
	}
	nodes, err := s.stores.Nodes.List(clusterID, 1000)
	if err != nil {
		return nil, err
	}
	if len(nodes) == 0 {
		return map[string]struct{}{}, nil
	}
	out := make(map[string]struct{}, len(nodes))
	for _, node := range nodes {
		out[node.NodeID] = struct{}{}
	}
	return out, nil
}

func auditEventMatches(event model.AuditEvent, filter auditQueryFilter, clusterNodes map[string]struct{}) bool {
	if len(clusterNodes) > 0 {
		if _, ok := clusterNodes[event.NodeID]; !ok {
			return false
		}
	}
	if filter.NodeID != "" && !strings.Contains(strings.ToLower(event.NodeID), strings.ToLower(filter.NodeID)) {
		return false
	}
	if filter.Decision != "" && !strings.EqualFold(string(event.Decision), filter.Decision) {
		return false
	}
	if filter.Channel != "" && !strings.EqualFold(string(event.Channel), filter.Channel) {
		return false
	}
	if filter.Provider != "" && !strings.Contains(strings.ToLower(event.Provider), strings.ToLower(filter.Provider)) {
		return false
	}
	if filter.Protocol != "" && !strings.Contains(strings.ToLower(event.Protocol), strings.ToLower(filter.Protocol)) {
		return false
	}
	if filter.Repo != "" && !strings.Contains(strings.ToLower(event.Repo), strings.ToLower(filter.Repo)) {
		return false
	}
	if filter.SessionID != "" && !strings.Contains(strings.ToLower(event.SessionID), strings.ToLower(filter.SessionID)) {
		return false
	}
	if filter.Keyword != "" && !strings.Contains(strings.ToLower(auditSearchBlob(event)), strings.ToLower(filter.Keyword)) {
		return false
	}
	return true
}

func auditSearchBlob(event model.AuditEvent) string {
	parts := []string{
		event.RequestID,
		event.SessionID,
		event.Repo,
		event.NodeID,
		event.Protocol,
		event.Provider,
		event.APIKey,
		event.Subject,
		event.Method,
		event.Action,
		event.ToolName,
		string(event.Channel),
		string(event.Direction),
		string(event.Decision),
		event.Reason,
	}
	for key, value := range event.Identity {
		parts = append(parts, key, value)
	}
	parts = append(parts, event.MappingRefs...)
	return strings.Join(parts, " ")
}

func summarizeAuditEvents(events []model.AuditEvent, windowStart, windowEnd time.Time) auditActivitySummary {
	decisionCounts := map[string]int{}
	channelCounts := map[string]int{}
	providerCounts := map[string]int{}
	protocolCounts := map[string]int{}
	nodeCounts := map[string]int{}
	repoCounts := map[string]int{}
	sessionCounts := map[string]int{}
	latest := time.Time{}
	for _, event := range events {
		decisionCounts[string(event.Decision)]++
		channelCounts[string(event.Channel)]++
		providerCounts[event.Provider]++
		protocolCounts[event.Protocol]++
		nodeCounts[event.NodeID]++
		repoCounts[event.Repo]++
		sessionCounts[event.SessionID]++
		if event.Timestamp.After(latest) {
			latest = event.Timestamp
		}
	}
	return auditActivitySummary{
		WindowStart: windowStart,
		WindowEnd:   windowEnd,
		Total:       len(events),
		LatestAt:    latest,
		Decisions:   countMapToSlice(decisionCounts, 8),
		Channels:    countMapToSlice(channelCounts, 8),
		Providers:   countMapToSlice(providerCounts, 8),
		Protocols:   countMapToSlice(protocolCounts, 8),
		Nodes:       countMapToSlice(nodeCounts, 8),
		Repos:       countMapToSlice(repoCounts, 8),
		Sessions:    countMapToSlice(sessionCounts, 8),
	}
}

func countMapToSlice(values map[string]int, limit int) []valueCount {
	items := make([]valueCount, 0, len(values))
	for key, count := range values {
		key = strings.TrimSpace(key)
		if key == "" || count <= 0 {
			continue
		}
		items = append(items, valueCount{Value: key, Count: count})
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].Count == items[j].Count {
			return items[i].Value < items[j].Value
		}
		return items[i].Count > items[j].Count
	})
	if limit > 0 && len(items) > limit {
		items = items[:limit]
	}
	return items
}

func cloneAuditEvents(items []model.AuditEvent) []model.AuditEvent {
	if len(items) == 0 {
		return nil
	}
	out := make([]model.AuditEvent, 0, len(items))
	for _, item := range items {
		copyItem := item
		copyItem.Identity = cloneMap(item.Identity)
		copyItem.MappingRefs = append([]string(nil), item.MappingRefs...)
		out = append(out, copyItem)
	}
	return out
}

func chronologicalEvents(items []model.AuditEvent) []model.AuditEvent {
	out := cloneAuditEvents(items)
	sort.Slice(out, func(i, j int) bool {
		if out[i].Timestamp.Equal(out[j].Timestamp) {
			return out[i].RecordID < out[j].RecordID
		}
		return out[i].Timestamp.Before(out[j].Timestamp)
	})
	return out
}

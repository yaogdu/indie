package runner

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"indie/internal/audit"
	"indie/internal/cost"
	"indie/internal/model"
)

func restoreCostEngineFromAudit(auditLogger *audit.Logger, costEngine *cost.Engine, window time.Duration, limit int) (int, error) {
	if auditLogger == nil || costEngine == nil {
		return 0, nil
	}
	if window <= 0 {
		window = 24 * time.Hour
	}
	if limit <= 0 {
		limit = 5000
	}
	events, err := auditLogger.ListSince(time.Now().Add(-window), limit)
	if err != nil {
		return 0, err
	}
	restored := 0
	for _, event := range events {
		if event.SessionID == "" {
			continue
		}
		if event.Decision != model.Allow && !strings.HasPrefix(strings.TrimSpace(event.Reason), "OBSERVE:") {
			continue
		}
		call, ok := costRestoreCallFromAudit(event)
		if !ok {
			continue
		}
		costEngine.ObserveAt(call, event.Timestamp)
		restored++
	}
	return restored, nil
}

func costRestoreCallFromAudit(event model.AuditEvent) (*model.ToolCall, bool) {
	identity := make(map[string]string, len(event.Identity)+1)
	for k, v := range event.Identity {
		key := strings.TrimSpace(k)
		if key == "" {
			continue
		}
		identity[key] = strings.TrimSpace(v)
	}
	if strings.TrimSpace(event.Repo) != "" && strings.TrimSpace(identity["repo_path"]) == "" {
		identity["repo_path"] = strings.TrimSpace(event.Repo)
	}
	if strings.TrimSpace(event.NodeID) != "" && strings.TrimSpace(identity["node_id"]) == "" {
		identity["node_id"] = strings.TrimSpace(event.NodeID)
	}
	if strings.TrimSpace(event.DeploymentMode) != "" && strings.TrimSpace(identity["deployment_mode"]) == "" {
		identity["deployment_mode"] = strings.TrimSpace(event.DeploymentMode)
	}
	params := map[string]any{}
	if modelName := strings.TrimSpace(identity["model"]); modelName != "" {
		params["model"] = modelName
	}
	if input, ok := parseRestoreInt64(identity["input_tokens"]); ok {
		params["input_tokens"] = input
	}
	if output, ok := parseRestoreInt64(identity["output_tokens"]); ok {
		params["output_tokens"] = output
	}
	if len(params) == 0 {
		return nil, false
	}
	raw, _ := json.Marshal(params)
	return &model.ToolCall{
		RequestID: event.RequestID,
		SessionID: event.SessionID,
		Method:    event.Method,
		ToolName:  event.ToolName,
		Channel:   event.Channel,
		Direction: event.Direction,
		Provider:  event.Provider,
		APIKey:    event.APIKey,
		Identity:  identity,
		Params:    raw,
		Arguments: raw,
		Received:  event.Timestamp,
	}, true
}

func parseRestoreInt64(raw string) (int64, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, false
	}
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return 0, false
	}
	return value, true
}

package runner

import (
	"strconv"
	"strings"
	"time"

	"indie/internal/config"
	"indie/internal/cost"
	"indie/internal/model"
)

func ensureRepoIdentity(call *model.ToolCall, repoRoot string) {
	if call == nil {
		return
	}
	repoRoot = strings.TrimSpace(repoRoot)
	if repoRoot == "" {
		return
	}
	if call.Identity == nil {
		call.Identity = make(map[string]string, 1)
	}
	if strings.TrimSpace(call.Identity["repo_path"]) == "" {
		call.Identity["repo_path"] = repoRoot
	}
}

func auditProtocolForCall(cfg config.Config, call *model.ToolCall) string {
	if call != nil {
		if strings.EqualFold(strings.TrimSpace(call.Provider), "claude") {
			return "claude_code"
		}
	}
	p := strings.ToLower(strings.TrimSpace(cfg.Protocol))
	switch p {
	case "", "auto":
		if call != nil && strings.EqualFold(strings.TrimSpace(call.Provider), "claude") {
			return "claude_code"
		}
		return "openai_compatible"
	case "openai_compatible", "claude_code":
		return p
	default:
		return p
	}
}

func auditProviderForCall(cfg config.Config, call *model.ToolCall) string {
	if call != nil {
		if v := strings.TrimSpace(call.Provider); v != "" {
			return strings.ToLower(v)
		}
	}
	switch auditProtocolForCall(cfg, call) {
	case "claude_code":
		return "claude"
	case "openai_compatible":
		return "openai"
	default:
		return ""
	}
}

func auditIdentityForCall(call *model.ToolCall) map[string]string {
	if call == nil {
		return nil
	}
	identity := make(map[string]string, len(call.Identity)+4)
	for k, v := range call.Identity {
		key := strings.TrimSpace(k)
		if key == "" {
			continue
		}
		identity[key] = strings.TrimSpace(v)
	}
	input, output, modelName, estimated := cost.ExtractUsage(call.Params, call.Arguments)
	if modelName != "" && strings.TrimSpace(identity["model"]) == "" {
		identity["model"] = strings.TrimSpace(modelName)
	}
	if input > 0 {
		identity["input_tokens"] = strconv.FormatInt(input, 10)
	}
	if output > 0 {
		identity["output_tokens"] = strconv.FormatInt(output, 10)
	}
	if estimated {
		identity["usage_estimated"] = "true"
	}
	if len(identity) == 0 {
		return nil
	}
	return identity
}

func auditEventFromCall(cfg config.Config, call *model.ToolCall, decision model.Decision, reason string, latency time.Duration) model.AuditEvent {
	if call == nil {
		return model.AuditEvent{
			Timestamp: time.Now(),
			Decision:  decision,
			Reason:    reason,
			LatencyMs: latency.Milliseconds(),
		}
	}
	return model.AuditEvent{
		Timestamp:      time.Now(),
		RequestID:      call.RequestID,
		SessionID:      call.SessionID,
		Repo:           auditRepoForCall(call),
		NodeID:         firstNonEmpty(strings.TrimSpace(identityValue(call, "node_id")), deploymentNodeID(cfg)),
		DeploymentMode: firstNonEmpty(strings.TrimSpace(identityValue(call, "deployment_mode")), cfg.DeploymentMode()),
		Protocol:       auditProtocolForCall(cfg, call),
		Provider:       auditProviderForCall(cfg, call),
		APIKey:         strings.TrimSpace(call.APIKey),
		Subject:        call.Subject,
		Identity:       auditIdentityForCall(call),
		Method:         call.Method,
		Action:         auditActionForCall(call),
		ToolName:       call.ToolName,
		Channel:        call.Channel,
		Direction:      call.Direction,
		Decision:       decision,
		Reason:         reason,
		LatencyMs:      latency.Milliseconds(),
	}
}

func auditRepoForCall(call *model.ToolCall) string {
	if call == nil || call.Identity == nil {
		return ""
	}
	for _, key := range []string{"repo_path", "repo_root", "repo_remote"} {
		if repo := strings.TrimSpace(call.Identity[key]); repo != "" {
			return repo
		}
	}
	return ""
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func identityValue(call *model.ToolCall, key string) string {
	if call == nil || call.Identity == nil {
		return ""
	}
	return strings.TrimSpace(call.Identity[strings.TrimSpace(key)])
}

func auditActionForCall(call *model.ToolCall) string {
	if call == nil {
		return ""
	}
	if call.Identity != nil {
		if action := strings.TrimSpace(call.Identity["host_guard_action"]); action != "" {
			return action
		}
	}
	if action := strings.TrimSpace(call.Method); action != "" {
		return action
	}
	return strings.TrimSpace(call.ToolName)
}

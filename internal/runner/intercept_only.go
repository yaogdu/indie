package runner

import (
	"encoding/json"
	"strings"

	"indie/internal/model"
)

const (
	interceptActionRead   = "READ"
	interceptActionWrite  = "WRITE"
	interceptActionExec   = "EXEC"
	interceptActionEgress = "EGRESS"
	interceptActionLog    = "LOG"

	interceptTargetLocal  = "LOCAL"
	interceptTargetCloud  = "CLOUD"
	interceptTargetSystem = "SYSTEM"
)

func interceptOnlyDecision(call *model.ToolCall) (deny bool, reason string, action string, target string) {
	action = classifyInterceptAction(call)
	target = classifyInterceptTarget(call)
	if (action == interceptActionWrite || action == interceptActionExec || action == interceptActionEgress) &&
		(target == interceptTargetCloud || target == interceptTargetSystem) {
		return true, "INTERCEPT_ONLY_BLOCKED", action, target
	}
	return false, "INTERCEPT_ONLY_ALLOW", action, target
}

func classifyInterceptAction(call *model.ToolCall) string {
	if call == nil {
		return interceptActionRead
	}
	text := strings.ToLower(call.Method + " " + call.ToolName + " " + call.Resource + " " + string(call.Arguments) + " " + string(call.Params))
	switch {
	case strings.Contains(text, "log"), strings.Contains(text, "audit"):
		return interceptActionLog
	case strings.Contains(text, "http://"), strings.Contains(text, "https://"), strings.Contains(text, "endpoint"), strings.Contains(text, "host"), strings.Contains(text, "domain"):
		return interceptActionEgress
	case strings.Contains(text, "exec"), strings.Contains(text, "shell"), strings.Contains(text, "bash"), strings.Contains(text, "sh -"), strings.Contains(text, "terminal"), strings.Contains(text, "command"):
		return interceptActionExec
	case strings.Contains(text, "write"), strings.Contains(text, "edit"), strings.Contains(text, "update"), strings.Contains(text, "create"), strings.Contains(text, "delete"), strings.Contains(text, "rm "), strings.Contains(text, "chmod"), strings.Contains(text, "truncate"):
		return interceptActionWrite
	default:
		return interceptActionRead
	}
}

func classifyInterceptTarget(call *model.ToolCall) string {
	if call == nil {
		return interceptTargetLocal
	}
	text := strings.ToLower(call.Resource + " " + string(call.Arguments) + " " + string(call.Params))
	if strings.Contains(text, "http://") || strings.Contains(text, "https://") || strings.Contains(text, "domain") || strings.Contains(text, "host") || strings.Contains(text, "endpoint") {
		return interceptTargetCloud
	}
	if strings.Contains(text, "/etc/") || strings.Contains(text, ".ssh") || strings.Contains(text, "keychain") || strings.Contains(text, "system32") || strings.Contains(text, "powershell") || strings.Contains(text, "registry") {
		return interceptTargetSystem
	}

	// If JSON includes url/endpoint/host fields treat as CLOUD.
	for _, raw := range []json.RawMessage{call.Arguments, call.Params} {
		var obj map[string]any
		if len(raw) == 0 || json.Unmarshal(raw, &obj) != nil {
			continue
		}
		for _, key := range []string{"url", "endpoint", "host", "domain", "destination"} {
			if val, ok := obj[key]; ok {
				if s, ok := val.(string); ok && strings.TrimSpace(s) != "" {
					return interceptTargetCloud
				}
			}
		}
	}
	return interceptTargetLocal
}

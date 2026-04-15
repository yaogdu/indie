package hostguard

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"strings"
	"time"

	"indie/internal/model"
)

const (
	ModeEnforce     = "enforce"
	ModeObserveOnly = "observe_only"

	TierAuto = "auto"
	TierA    = "tier_a"
	TierB    = "tier_b"

	CoverageUnsupported = "unsupported"
	CoverageObserveOnly = "observe_only"
	CoverageFull        = "full"
)

type Event struct {
	RequestID string            `json:"request_id,omitempty"`
	SessionID string            `json:"session_id,omitempty"`
	Subject   string            `json:"subject,omitempty"`
	Identity  map[string]string `json:"identity,omitempty"`

	Action   string `json:"action,omitempty"`
	ToolName string `json:"tool_name,omitempty"`
	Method   string `json:"method,omitempty"`
	Resource string `json:"resource,omitempty"`

	Arguments json.RawMessage `json:"arguments,omitempty"`
	Params    json.RawMessage `json:"params,omitempty"`
}

func SupportedOS(goos string) bool {
	switch strings.ToLower(strings.TrimSpace(goos)) {
	case "darwin", "linux":
		return true
	default:
		return false
	}
}

func IsSupportedRuntime() bool {
	return SupportedOS(currentGOOS())
}

func IsPrivilegedRuntime() bool {
	return currentIsPrivileged()
}

func NormalizeMode(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case ModeObserveOnly:
		return ModeObserveOnly
	default:
		return ModeEnforce
	}
}

func NormalizeTier(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case TierA:
		return TierA
	case TierB:
		return TierB
	default:
		return TierAuto
	}
}

func CoverageMode(tier, mode string, supported, privileged bool) string {
	if !supported {
		return CoverageUnsupported
	}
	if NormalizeMode(mode) == ModeObserveOnly {
		return CoverageObserveOnly
	}
	switch NormalizeTier(tier) {
	case TierB:
		if privileged {
			return CoverageFull
		}
		return CoverageObserveOnly
	default:
		return CoverageObserveOnly
	}
}

func NormalizeAction(action, toolName, resource string, arguments, params json.RawMessage) string {
	raw := strings.TrimSpace(strings.ToUpper(action))
	switch raw {
	case model.ActionExec, model.ActionWrite, model.ActionEgress:
		return raw
	}

	candidates := strings.ToLower(toolName + " " + resource + " " + string(arguments) + " " + string(params))
	if strings.Contains(candidates, ".env") ||
		strings.Contains(candidates, "id_rsa") ||
		strings.Contains(candidates, "/etc/") ||
		strings.Contains(candidates, "write_file") ||
		strings.Contains(candidates, "fs_write") ||
		strings.Contains(candidates, "save") {
		return model.ActionWrite
	}
	if strings.Contains(candidates, "http://") ||
		strings.Contains(candidates, "https://") ||
		strings.Contains(candidates, "curl ") ||
		strings.Contains(candidates, "wget ") ||
		strings.Contains(candidates, "nc ") ||
		strings.Contains(candidates, "connect") {
		return model.ActionEgress
	}
	return model.ActionExec
}

func BuildToolCall(event Event) *model.ToolCall {
	requestID := strings.TrimSpace(event.RequestID)
	if requestID == "" {
		requestID = "hg-" + randomHex(6)
	}
	sessionID := strings.TrimSpace(event.SessionID)
	if sessionID == "" {
		sessionID = requestID
	}
	action := NormalizeAction(event.Action, event.ToolName, event.Resource, event.Arguments, event.Params)
	method := strings.TrimSpace(event.Method)
	if method == "" {
		method = action
	}
	toolName := strings.TrimSpace(event.ToolName)
	if toolName == "" {
		toolName = "host_guard_" + strings.ToLower(action)
	}
	resource := strings.TrimSpace(event.Resource)
	if resource == "" {
		resource = toolName
	}
	params := event.Params
	if len(params) == 0 {
		params = buildDefaultParams(action, toolName, resource, event.Arguments)
	}

	call := &model.ToolCall{
		RequestID: requestID,
		SessionID: sessionID,
		Subject:   strings.TrimSpace(event.Subject),
		Identity:  copyIdentity(event.Identity),
		Method:    method,
		ToolName:  toolName,
		Resource:  resource,
		Params:    params,
		Arguments: event.Arguments,
		Received:  time.Now(),
		Channel:   model.ChannelHostGuard,
		Direction: model.DirectionRequest,
	}
	if call.Identity == nil {
		call.Identity = make(map[string]string, 2)
	}
	call.Identity["host_guard_action"] = action
	return call
}

func buildDefaultParams(action, toolName, resource string, arguments json.RawMessage) json.RawMessage {
	payload := map[string]any{
		"action":   action,
		"tool":     toolName,
		"resource": resource,
	}
	if len(arguments) > 0 {
		var root any
		if err := json.Unmarshal(arguments, &root); err == nil {
			payload["arguments"] = root
		}
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil
	}
	return raw
}

func copyIdentity(input map[string]string) map[string]string {
	if len(input) == 0 {
		return nil
	}
	out := make(map[string]string, len(input))
	for k, v := range input {
		key := strings.TrimSpace(k)
		if key == "" {
			continue
		}
		out[key] = strings.TrimSpace(v)
	}
	return out
}

func randomHex(n int) string {
	if n <= 0 {
		n = 6
	}
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "000000"
	}
	return hex.EncodeToString(buf)
}

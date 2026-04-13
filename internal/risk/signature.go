package risk

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/url"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"indie/internal/model"
)

var (
	digitSuffixPattern = regexp.MustCompile(`(?i)^(.*?[_-])\d+(\.[a-z0-9_]+)$`)
)

type signaturePayload struct {
	ToolName    string                 `json:"tool_name"`
	Resource    string                 `json:"resource"`
	Method      string                 `json:"method"`
	Channel     model.TrafficChannel   `json:"channel"`
	Direction   model.TrafficDirection `json:"direction"`
	Arguments   any                    `json:"arguments,omitempty"`
	Params      any                    `json:"params,omitempty"`
	Destination string                 `json:"destination,omitempty"`
}

// BuildRiskSignature computes a canonical signature for request semantics.
// The signature is stable across parameter ordering and strips noisy URL query
// components. repoRoot can be empty; when provided it is used to canonicalize
// absolute paths into project-relative forms.
func BuildRiskSignature(call *model.ToolCall, repoRoot string) string {
	if call == nil {
		return ""
	}
	if repoRoot != "" {
		if abs, err := filepath.Abs(repoRoot); err == nil {
			repoRoot = filepath.Clean(abs)
		}
	}

	payload := signaturePayload{
		ToolName:    strings.TrimSpace(call.ToolName),
		Resource:    canonicalizeString(call.Resource, repoRoot),
		Method:      strings.TrimSpace(call.Method),
		Channel:     call.Channel,
		Direction:   call.Direction,
		Arguments:   canonicalizeRaw(call.Arguments, repoRoot),
		Params:      canonicalizeRaw(call.Params, repoRoot),
		Destination: extractDestination(call, repoRoot),
	}
	if payload.Channel == "" {
		payload.Channel = model.ChannelLIPC
	}
	if payload.Direction == "" {
		payload.Direction = model.DirectionRequest
	}

	raw, err := json.Marshal(payload)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func canonicalizeRaw(raw json.RawMessage, repoRoot string) any {
	if len(raw) == 0 {
		return nil
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return canonicalizeString(string(raw), repoRoot)
	}
	return canonicalizeValue(v, repoRoot)
}

func canonicalizeValue(v any, repoRoot string) any {
	switch value := v.(type) {
	case map[string]any:
		keys := make([]string, 0, len(value))
		for k := range value {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		out := make(map[string]any, len(value))
		for _, k := range keys {
			out[k] = canonicalizeValue(value[k], repoRoot)
		}
		return out
	case []any:
		out := make([]any, len(value))
		for i, item := range value {
			out[i] = canonicalizeValue(item, repoRoot)
		}
		return out
	case string:
		return canonicalizeString(value, repoRoot)
	default:
		return value
	}
}

func canonicalizeString(value, repoRoot string) string {
	v := strings.TrimSpace(value)
	if v == "" {
		return ""
	}
	if out, ok := canonicalizeURL(v); ok {
		return out
	}
	if looksLikePath(v) {
		v = canonicalizePath(v, repoRoot)
	}
	if m := digitSuffixPattern.FindStringSubmatch(v); len(m) == 3 {
		return m[1] + "*" + m[2]
	}
	return v
}

func canonicalizePath(path, repoRoot string) string {
	p := filepath.Clean(path)
	if filepath.IsAbs(p) {
		if repoRoot != "" {
			if rel, err := filepath.Rel(repoRoot, p); err == nil && rel != "." && !strings.HasPrefix(rel, "..") {
				return "./" + filepath.ToSlash(rel)
			}
		}
		return filepath.ToSlash(p)
	}
	if strings.HasPrefix(p, "..") {
		return filepath.ToSlash(p)
	}
	p = strings.TrimPrefix(p, "./")
	return "./" + filepath.ToSlash(p)
}

func looksLikePath(v string) bool {
	if strings.Contains(v, "/") || strings.Contains(v, `\`) {
		return true
	}
	if strings.HasPrefix(v, ".") {
		return true
	}
	return false
}

func canonicalizeURL(raw string) (string, bool) {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return "", false
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	path := filepath.ToSlash(filepath.Clean("/" + strings.TrimSpace(u.EscapedPath())))
	if path == "." || path == "/" {
		path = "/"
	}
	port := u.Port()
	if port != "" && !isDefaultPort(u.Scheme, port) {
		host = net.JoinHostPort(host, port)
	}
	return host + path, true
}

func isDefaultPort(scheme, port string) bool {
	switch strings.ToLower(strings.TrimSpace(scheme)) {
	case "http":
		return port == "80"
	case "https":
		return port == "443"
	default:
		return false
	}
}

func extractDestination(call *model.ToolCall, repoRoot string) string {
	for _, raw := range []json.RawMessage{call.Arguments, call.Params} {
		if len(raw) == 0 {
			continue
		}
		var data map[string]any
		if err := json.Unmarshal(raw, &data); err != nil {
			continue
		}
		for _, key := range []string{"url", "endpoint", "host", "domain", "destination"} {
			value, ok := data[key]
			if !ok {
				continue
			}
			if s, ok := value.(string); ok {
				return canonicalizeString(s, repoRoot)
			}
		}
	}
	return ""
}

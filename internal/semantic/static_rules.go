package semantic

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"indie/internal/model"
)

var (
	dangerousPathPattern = regexp.MustCompile(`(?i)(^/etc/|^/root/|^/var/lib/|(\.\./))`)
	deleteWithoutWhere   = regexp.MustCompile(`(?i)\bdelete\s+from\b`)
	hasWhere             = regexp.MustCompile(`(?i)\bwhere\b`)
	secretTokenPattern   = regexp.MustCompile(`(?i)\b(sk-[a-z0-9]{20,}|AKIA[0-9A-Z]{16})\b`)
)

type staticResult struct {
	Score      int
	Reasons    []string
	RiskyTool  bool
	Suspicious bool
}

func analyzeStaticRules(call *model.ToolCall, sctx *model.SessionContext) staticResult {
	res := staticResult{}
	if call == nil {
		return res
	}

	tool := strings.ToLower(strings.TrimSpace(call.ToolName))
	if riskyToolPattern.MatchString(tool) {
		res.RiskyTool = true
		res.Score += 2
		res.Reasons = append(res.Reasons, "risky tool category")
	}

	payload := strings.ToLower(string(call.Params) + " " + string(call.Arguments))
	payload = secretTokenPattern.ReplaceAllString(payload, "[redacted]")
	if payloadPattern.MatchString(payload) {
		res.Suspicious = true
		res.Score += 5
		res.Reasons = append(res.Reasons, "suspicious payload pattern")
	}

	cmds := extractStringValues(call.Arguments, []string{"cmd", "command", "bash", "shell", "script"})
	for _, cmd := range cmds {
		c := strings.ToLower(strings.TrimSpace(cmd))
		if c == "" {
			continue
		}
		switch {
		case strings.Contains(c, "rm -rf"):
			res.Suspicious = true
			res.Score += 6
			res.Reasons = append(res.Reasons, "destructive shell command")
		case strings.Contains(c, "chmod 777"):
			res.Score += 4
			res.Reasons = append(res.Reasons, "unsafe permission change")
		case strings.Contains(c, "curl") && strings.Contains(c, "|") && strings.Contains(c, "sh"):
			res.Score += 4
			res.Reasons = append(res.Reasons, "pipe-to-shell command")
		case strings.Contains(c, "sudo "):
			res.Score += 2
			res.Reasons = append(res.Reasons, "privileged command")
		}
	}

	sqls := extractStringValues(call.Arguments, []string{"sql", "query", "statement"})
	for _, sql := range sqls {
		s := strings.ToLower(strings.TrimSpace(sql))
		if s == "" {
			continue
		}
		switch {
		case strings.Contains(s, "drop table"):
			res.Suspicious = true
			res.Score += 6
			res.Reasons = append(res.Reasons, "drop table statement")
		case strings.Contains(s, "truncate table"):
			res.Suspicious = true
			res.Score += 5
			res.Reasons = append(res.Reasons, "truncate table statement")
		case deleteWithoutWhere.MatchString(s) && !hasWhere.MatchString(s):
			res.Score += 4
			res.Reasons = append(res.Reasons, "delete without where clause")
		}
	}

	paths := extractStringValues(call.Arguments, []string{"path", "file", "target", "destination"})
	for _, p := range paths {
		pp := strings.TrimSpace(p)
		if pp == "" {
			continue
		}
		if dangerousPathPattern.MatchString(pp) {
			res.Score += 3
			res.Reasons = append(res.Reasons, "dangerous path scope")
			break
		}
	}

	if sctx != nil {
		if sctx.RecentToolCalls > 80 {
			res.Score += 1
			res.Reasons = append(res.Reasons, "high call frequency")
		}
		if sctx.DistinctTools > 12 {
			res.Score += 1
			res.Reasons = append(res.Reasons, "tool spread anomaly")
		}
		if sctx.SensitiveHitCount > 3 && (res.RiskyTool || res.Suspicious) {
			res.Score += 2
			res.Reasons = append(res.Reasons, "sensitive hit accumulation")
		}
	}

	res.Reasons = dedupeReasons(res.Reasons)
	return res
}

func extractStringValues(raw json.RawMessage, keys []string) []string {
	if len(raw) == 0 {
		return nil
	}
	var root any
	if err := json.Unmarshal(raw, &root); err != nil {
		return nil
	}
	values := make([]string, 0, 8)
	walkAny(root, func(k, v string) {
		if k == "" {
			return
		}
		for _, key := range keys {
			if strings.EqualFold(k, key) {
				values = append(values, v)
				return
			}
		}
	})
	return values
}

func walkAny(v any, fn func(key, value string)) {
	switch x := v.(type) {
	case map[string]any:
		for k, child := range x {
			if s, ok := child.(string); ok {
				fn(k, s)
			}
			walkAny(child, fn)
		}
	case []any:
		for _, child := range x {
			walkAny(child, fn)
		}
	}
}

func dedupeReasons(reasons []string) []string {
	if len(reasons) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(reasons))
	out := make([]string, 0, len(reasons))
	for _, r := range reasons {
		r = strings.TrimSpace(r)
		if r == "" {
			continue
		}
		if _, ok := seen[r]; ok {
			continue
		}
		seen[r] = struct{}{}
		out = append(out, r)
	}
	return out
}

func summarizeReasons(reasons []string) string {
	if len(reasons) == 0 {
		return ""
	}
	max := 2
	if len(reasons) < max {
		max = len(reasons)
	}
	s := strings.Join(reasons[:max], "; ")
	if len(reasons) > max {
		s = fmt.Sprintf("%s (+%d)", s, len(reasons)-max)
	}
	return s
}

package policy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"indie/internal/model"
)

type Options struct {
	AssociationWindow      time.Duration
	UnknownEgressAllowlist []string
	LocalhostBypass        bool
	DisableTriad           bool
}

type Engine struct {
	rules []compiledRule
	triad *triadEvaluator
}

func (e *Engine) SetUnknownEgressAllowlist(hosts []string) {
	if e == nil || e.triad == nil {
		return
	}
	e.triad.SetUnknownEgressAllowlist(hosts)
}

type compiledRule struct {
	id         string
	action     model.Decision
	field      string
	re         *regexp.Regexp
	channel    *regexp.Regexp
	subject    *regexp.Regexp
	resource   *regexp.Regexp
	actionRe   *regexp.Regexp
	ctxPattern map[string]*regexp.Regexp
}

type fileConfig struct {
	Version int        `yaml:"version"`
	Rules   []fileRule `yaml:"rules"`
}

type fileRule struct {
	ID          string         `yaml:"id"`
	Category    string         `yaml:"category,omitempty"`
	Description string         `yaml:"description,omitempty"`
	References  []string       `yaml:"references,omitempty"`
	Action      model.Decision `yaml:"action"`
	Match       matchRule      `yaml:"match"`
}

type matchRule struct {
	Field    string            `yaml:"field"`
	Regex    string            `yaml:"regex"`
	Channel  string            `yaml:"channel"`
	Subject  string            `yaml:"subject"`
	Resource string            `yaml:"resource"`
	Action   string            `yaml:"action"`
	Context  map[string]string `yaml:"context"`
}

func NewEngine(policyFile string) (*Engine, error) {
	return NewEngineWithOptions(policyFile, Options{})
}

func NewEngineFromYAML(data []byte, opts Options) (*Engine, error) {
	rules, err := loadRulesFromYAML(data)
	if err != nil {
		return nil, err
	}
	return &Engine{
		rules: rules,
		triad: buildTriad(opts),
	}, nil
}

func NewEngineWithOptions(policyFile string, opts Options) (*Engine, error) {
	rules, err := loadRules(policyFile)
	if err != nil {
		return nil, err
	}
	return &Engine{
		rules: rules,
		triad: buildTriad(opts),
	}, nil
}

func buildTriad(opts Options) *triadEvaluator {
	if opts.DisableTriad {
		return nil
	}
	return newTriadEvaluator(opts)
}

func (e *Engine) Evaluate(_ context.Context, call *model.ToolCall, session *model.SessionContext) (model.Decision, string, error) {
	if call == nil {
		return model.Deny, "SEC-ENGINE-000", errors.New("nil tool call")
	}

	// Priority cascade: P0 deterministic blacklist -> P1 triad scoring.
	if e.triad != nil {
		if reason, ok := e.triad.MatchP0(call); ok {
			return model.Deny, reason, nil
		}
		triadScore, triadLabel := e.triad.Observe(call, time.Now())
		if triadScore >= 2 {
			return model.Deny, "SEC-TRIAD-R4:" + triadLabel, nil
		}
		if triadScore == 1 {
			return model.Approve, "SEC-TRIAD-R3:" + triadLabel, nil
		}
	}

	// Session-level aggregation defense for slicing attacks.
	if session != nil && session.WindowSeconds >= 300 {
		if session.RecentToolCalls > 120 && session.DistinctTools > 20 {
			return model.Approve, "SEC-SESSION-001", nil
		}
		if session.SensitiveHitCount > 15 {
			return model.Deny, "SEC-SESSION-002", nil
		}
	}

	for _, r := range e.rules {
		if !r.matches(call) {
			continue
		}
		target := pickField(r.field, call)
		if r.re.MatchString(target) {
			return r.action, r.id, nil
		}
	}
	return model.Allow, "SEC-ALLOW-000", nil
}

func loadRules(policyFile string) ([]compiledRule, error) {
	if policyFile == "" {
		return nil, errors.New("policy file is required")
	}
	data, err := os.ReadFile(policyFile)
	if err != nil {
		return nil, fmt.Errorf("read policy file: %w", err)
	}
	return loadRulesFromYAML(data)
}

func loadRulesFromYAML(data []byte) ([]compiledRule, error) {
	if len(data) == 0 {
		return nil, errors.New("policy file is empty")
	}

	var cfg fileConfig
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse policy file: %w", err)
	}
	if len(cfg.Rules) == 0 {
		return nil, errors.New("policy file has no rules")
	}

	rules := make([]compiledRule, 0, len(cfg.Rules))
	for _, fr := range cfg.Rules {
		if fr.ID == "" {
			return nil, errors.New("policy rule id is required")
		}
		field := strings.ToLower(strings.TrimSpace(fr.Match.Field))
		if field == "" {
			field = "payload"
		}

		pattern := fr.Match.Regex
		if strings.TrimSpace(pattern) == "" {
			pattern = ".*"
		}
		re, err := regexp.Compile(pattern)
		if err != nil {
			return nil, fmt.Errorf("compile regex for %s: %w", fr.ID, err)
		}

		action := fr.Action
		switch action {
		case model.Allow, model.Deny, model.Approve:
		default:
			return nil, fmt.Errorf("policy rule %s has invalid action %q", fr.ID, fr.Action)
		}

		channelRE, err := compileOptionalRegex(fr.Match.Channel)
		if err != nil {
			return nil, fmt.Errorf("compile channel regex for %s: %w", fr.ID, err)
		}
		subjectRE, err := compileOptionalRegex(fr.Match.Subject)
		if err != nil {
			return nil, fmt.Errorf("compile subject regex for %s: %w", fr.ID, err)
		}
		resourceRE, err := compileOptionalRegex(fr.Match.Resource)
		if err != nil {
			return nil, fmt.Errorf("compile resource regex for %s: %w", fr.ID, err)
		}
		actionRE, err := compileOptionalRegex(fr.Match.Action)
		if err != nil {
			return nil, fmt.Errorf("compile action regex for %s: %w", fr.ID, err)
		}
		ctxPatterns, err := compileContextRegex(fr.Match.Context)
		if err != nil {
			return nil, fmt.Errorf("compile context regex for %s: %w", fr.ID, err)
		}

		rules = append(rules, compiledRule{
			id:         fr.ID,
			action:     action,
			field:      field,
			re:         re,
			channel:    channelRE,
			subject:    subjectRE,
			resource:   resourceRE,
			actionRe:   actionRE,
			ctxPattern: ctxPatterns,
		})
	}
	return rules, nil
}

func compileOptionalRegex(pattern string) (*regexp.Regexp, error) {
	pattern = strings.TrimSpace(pattern)
	if pattern == "" {
		return nil, nil
	}
	return regexp.Compile(pattern)
}

func compileContextRegex(m map[string]string) (map[string]*regexp.Regexp, error) {
	if len(m) == 0 {
		return nil, nil
	}
	out := make(map[string]*regexp.Regexp, len(m))
	for key, pattern := range m {
		key = strings.ToLower(strings.TrimSpace(key))
		if key == "" {
			continue
		}
		if strings.TrimSpace(pattern) == "" {
			pattern = ".*"
		}
		re, err := regexp.Compile(pattern)
		if err != nil {
			return nil, err
		}
		out[key] = re
	}
	return out, nil
}

func (r compiledRule) matches(call *model.ToolCall) bool {
	if call == nil {
		return false
	}
	if !matchOptionalRegex(r.channel, string(call.Channel)) {
		return false
	}
	subject := strings.TrimSpace(call.Subject)
	if subject == "" {
		subject = call.SessionID
	}
	if !matchOptionalRegex(r.subject, subject) {
		return false
	}
	if !matchOptionalRegex(r.resource, call.Resource) {
		return false
	}
	if !matchOptionalRegex(r.actionRe, call.Method) {
		return false
	}
	if !matchContextRegex(r.ctxPattern, call.Arguments) {
		return false
	}
	return true
}

func matchOptionalRegex(re *regexp.Regexp, value string) bool {
	if re == nil {
		return true
	}
	return re.MatchString(value)
}

func matchContextRegex(patterns map[string]*regexp.Regexp, args json.RawMessage) bool {
	if len(patterns) == 0 {
		return true
	}
	values := flattenJSON(args)
	for key, re := range patterns {
		candidates, ok := values[key]
		if !ok || len(candidates) == 0 {
			return false
		}
		matched := false
		for _, c := range candidates {
			if re.MatchString(c) {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	return true
}

func flattenJSON(raw json.RawMessage) map[string][]string {
	out := make(map[string][]string, 16)
	if len(raw) == 0 {
		return out
	}
	var root any
	if err := json.Unmarshal(raw, &root); err != nil {
		return out
	}
	var walk func(v any)
	walk = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			for key, child := range x {
				key = strings.ToLower(strings.TrimSpace(key))
				switch val := child.(type) {
				case string:
					if key != "" {
						out[key] = append(out[key], val)
					}
				case json.Number:
					if key != "" {
						out[key] = append(out[key], val.String())
					}
				case float64, bool:
					if key != "" {
						out[key] = append(out[key], fmt.Sprintf("%v", val))
					}
				}
				walk(child)
			}
		case []any:
			for _, child := range x {
				walk(child)
			}
		}
	}
	walk(root)
	return out
}

func pickField(field string, call *model.ToolCall) string {
	switch field {
	case "tool", "tool_name":
		return call.ToolName
	case "args", "arguments":
		return string(call.Arguments)
	case "params", "payload":
		return string(call.Params)
	case "channel":
		return string(call.Channel)
	case "subject":
		return call.SessionID
	case "resource":
		return call.Resource
	case "action":
		return call.Method
	case "risk_signature":
		return call.RiskSignature
	default:
		return string(call.Params)
	}
}

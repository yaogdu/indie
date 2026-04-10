package policy

import (
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"

	"indie/internal/model"
)

type Engine struct {
	rules []compiledRule
}

type compiledRule struct {
	id     string
	action model.Decision
	field  string
	re     *regexp.Regexp
}

type fileConfig struct {
	Version int        `yaml:"version"`
	Rules   []fileRule `yaml:"rules"`
}

type fileRule struct {
	ID     string         `yaml:"id"`
	Action model.Decision `yaml:"action"`
	Match  matchRule      `yaml:"match"`
}

type matchRule struct {
	Field string `yaml:"field"`
	Regex string `yaml:"regex"`
}

func NewEngine(policyFile string) (*Engine, error) {
	rules, err := loadRules(policyFile)
	if err != nil {
		return nil, err
	}
	return &Engine{rules: rules}, nil
}

func (e *Engine) Evaluate(_ context.Context, call *model.ToolCall, session *model.SessionContext) (model.Decision, string, error) {
	if call == nil {
		return model.Deny, "SEC-ENGINE-000", errors.New("nil tool call")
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
		if fr.Match.Regex == "" {
			return nil, fmt.Errorf("policy rule %s has empty regex", fr.ID)
		}

		re, err := regexp.Compile(fr.Match.Regex)
		if err != nil {
			return nil, fmt.Errorf("compile regex for %s: %w", fr.ID, err)
		}

		action := fr.Action
		switch action {
		case model.Allow, model.Deny, model.Approve:
		default:
			return nil, fmt.Errorf("policy rule %s has invalid action %q", fr.ID, fr.Action)
		}

		rules = append(rules, compiledRule{
			id:     fr.ID,
			action: action,
			field:  field,
			re:     re,
		})
	}
	return rules, nil
}

func pickField(field string, call *model.ToolCall) string {
	switch field {
	case "tool", "tool_name":
		return call.ToolName
	case "args", "arguments":
		return string(call.Arguments)
	default:
		return string(call.Params)
	}
}

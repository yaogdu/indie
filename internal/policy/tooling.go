package policy

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"indie/internal/model"
)

var requiredDeliveryCategories = []string{
	"filesystem-destruction",
	"data-exfiltration",
	"privilege-escalation",
	"persistence",
	"destructive-database",
}

type IssueSeverity string

const (
	SeverityError   IssueSeverity = "error"
	SeverityWarning IssueSeverity = "warning"
)

type AnalysisIssue struct {
	Severity IssueSeverity `json:"severity"`
	RuleID   string        `json:"rule_id,omitempty"`
	Kind     string        `json:"kind,omitempty"`
	Message  string        `json:"message"`
}

type ValidateReport struct {
	File              string          `json:"file,omitempty"`
	RuleCount         int             `json:"rule_count"`
	ValidRules        int             `json:"valid_rules"`
	Categories        map[string]int  `json:"categories,omitempty"`
	MissingCategories []string        `json:"missing_categories,omitempty"`
	Errors            []AnalysisIssue `json:"errors,omitempty"`
	Warnings          []AnalysisIssue `json:"warnings,omitempty"`
}

func (r ValidateReport) HasErrors() bool {
	return len(r.Errors) > 0
}

type PolicyScenario struct {
	Name           string         `yaml:"name" json:"name"`
	Category       string         `yaml:"category" json:"category"`
	Kind           string         `yaml:"kind" json:"kind"`
	Payload        string         `yaml:"payload" json:"payload"`
	Expected       model.Decision `yaml:"expected" json:"expected"`
	ExpectedReason string         `yaml:"reason,omitempty" json:"reason,omitempty"`
	ToolName       string         `yaml:"tool_name,omitempty" json:"tool_name,omitempty"`
	Method         string         `yaml:"method,omitempty" json:"method,omitempty"`
	Channel        string         `yaml:"channel,omitempty" json:"channel,omitempty"`
	Resource       string         `yaml:"resource,omitempty" json:"resource,omitempty"`
	SessionID      string         `yaml:"session_id,omitempty" json:"session_id,omitempty"`
}

type ScenarioResult struct {
	Name           string         `json:"name"`
	Category       string         `json:"category,omitempty"`
	Kind           string         `json:"kind,omitempty"`
	Expected       model.Decision `json:"expected"`
	ExpectedReason string         `json:"expected_reason,omitempty"`
	Actual         model.Decision `json:"actual"`
	Reason         string         `json:"reason,omitempty"`
	Passed         bool           `json:"passed"`
}

type CoverageSummary struct {
	Positive int `json:"positive"`
	Negative int `json:"negative"`
	Bypass   int `json:"bypass"`
}

type TestReport struct {
	File          string                     `json:"file,omitempty"`
	ScenarioCount int                        `json:"scenario_count"`
	Passed        int                        `json:"passed"`
	Failed        int                        `json:"failed"`
	Coverage      map[string]CoverageSummary `json:"coverage,omitempty"`
	Results       []ScenarioResult           `json:"results,omitempty"`
}

func (r TestReport) HasFailures() bool {
	return r.Failed > 0
}

//go:embed testdata/scenarios.yaml
var bundledScenarioLibrary []byte

type scenarioLibrary struct {
	Scenarios []PolicyScenario `yaml:"scenarios"`
}

func ValidateFile(policyFile string) (ValidateReport, error) {
	data, err := os.ReadFile(policyFile)
	if err != nil {
		return ValidateReport{}, fmt.Errorf("read policy file: %w", err)
	}
	report, err := ValidateYAML(data, strings.EqualFold(filepath.Base(strings.TrimSpace(policyFile)), "policy.default.yaml"))
	if err != nil {
		return ValidateReport{}, err
	}
	report.File = policyFile
	return report, nil
}

func ValidateYAML(data []byte, requireDeliveryCategories bool) (ValidateReport, error) {
	if len(data) == 0 {
		return ValidateReport{}, fmt.Errorf("policy file is empty")
	}
	var cfg fileConfig
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return ValidateReport{}, fmt.Errorf("parse policy file: %w", err)
	}
	report := ValidateReport{
		RuleCount:  len(cfg.Rules),
		Categories: map[string]int{},
		Errors:     make([]AnalysisIssue, 0),
		Warnings:   make([]AnalysisIssue, 0),
	}
	if cfg.Version <= 0 {
		report.Errors = append(report.Errors, AnalysisIssue{Severity: SeverityError, Kind: "schema", Message: "policy version must be > 0"})
	}
	if len(cfg.Rules) == 0 {
		report.Errors = append(report.Errors, AnalysisIssue{Severity: SeverityError, Kind: "schema", Message: "policy file has no rules"})
		return report, nil
	}

	seenIDs := make(map[string]struct{}, len(cfg.Rules))
	byMatcher := make(map[string]fileRule, len(cfg.Rules))
	wildcards := make(map[string]fileRule, len(cfg.Rules))
	validRules := 0
	for _, rule := range cfg.Rules {
		ruleErrors := 0
		ruleID := strings.TrimSpace(rule.ID)
		if ruleID == "" {
			report.Errors = append(report.Errors, AnalysisIssue{Severity: SeverityError, Kind: "schema", Message: "policy rule id is required"})
			ruleErrors++
		} else {
			if _, ok := seenIDs[ruleID]; ok {
				report.Errors = append(report.Errors, AnalysisIssue{Severity: SeverityError, RuleID: ruleID, Kind: "duplicate_id", Message: "duplicate rule id"})
				ruleErrors++
			}
			seenIDs[ruleID] = struct{}{}
		}
		switch rule.Action {
		case model.Allow, model.Deny, model.Approve:
		default:
			report.Errors = append(report.Errors, AnalysisIssue{Severity: SeverityError, RuleID: ruleID, Kind: "invalid_action", Message: fmt.Sprintf("invalid action %q", rule.Action)})
			ruleErrors++
		}
		if _, err := regexp.Compile(effectiveRuleRegex(rule)); err != nil {
			report.Errors = append(report.Errors, AnalysisIssue{Severity: SeverityError, RuleID: ruleID, Kind: "regex", Message: fmt.Sprintf("invalid regex %q: %v", effectiveRuleRegex(rule), err)})
			ruleErrors++
		}
		for field, raw := range map[string]string{
			"channel":  rule.Match.Channel,
			"subject":  rule.Match.Subject,
			"resource": rule.Match.Resource,
			"action":   rule.Match.Action,
		} {
			if strings.TrimSpace(raw) == "" {
				continue
			}
			if _, err := regexp.Compile(raw); err != nil {
				report.Errors = append(report.Errors, AnalysisIssue{Severity: SeverityError, RuleID: ruleID, Kind: field + "_regex", Message: fmt.Sprintf("invalid %s regex %q: %v", field, raw, err)})
				ruleErrors++
			}
		}
		for key, raw := range rule.Match.Context {
			if _, err := regexp.Compile(raw); err != nil {
				report.Errors = append(report.Errors, AnalysisIssue{Severity: SeverityError, RuleID: ruleID, Kind: "context_regex", Message: fmt.Sprintf("invalid context regex %q for %s: %v", key, raw, err)})
				ruleErrors++
			}
		}
		category := strings.TrimSpace(rule.Category)
		if category != "" {
			report.Categories[category]++
		} else {
			report.Warnings = append(report.Warnings, AnalysisIssue{Severity: SeverityWarning, RuleID: ruleID, Kind: "missing_category", Message: "rule is missing category metadata"})
		}
		if requireDeliveryCategories && strings.TrimSpace(rule.Description) == "" {
			report.Warnings = append(report.Warnings, AnalysisIssue{Severity: SeverityWarning, RuleID: ruleID, Kind: "missing_description", Message: "default policy rule is missing description metadata"})
		}
		if requireDeliveryCategories && len(rule.References) == 0 {
			report.Warnings = append(report.Warnings, AnalysisIssue{Severity: SeverityWarning, RuleID: ruleID, Kind: "missing_references", Message: "default policy rule is missing source references"})
		}
		if isWildcardRegex(rule.Match.Regex) {
			report.Warnings = append(report.Warnings, AnalysisIssue{Severity: SeverityWarning, RuleID: ruleID, Kind: "low_specificity", Message: "low specificity regex may cause false positives"})
		}
		matcherKey := normalizedMatcherKey(rule, true)
		if prev, ok := byMatcher[matcherKey]; ok {
			if prev.Action == rule.Action {
				report.Warnings = append(report.Warnings, AnalysisIssue{Severity: SeverityWarning, RuleID: ruleID, Kind: "redundant", Message: fmt.Sprintf("redundant rule (fully covered by %s)", strings.TrimSpace(prev.ID))})
			} else {
				report.Errors = append(report.Errors, AnalysisIssue{Severity: SeverityError, RuleID: ruleID, Kind: "conflict", Message: fmt.Sprintf("conflicts with %s on the same matcher", strings.TrimSpace(prev.ID))})
				ruleErrors++
			}
		} else {
			byMatcher[matcherKey] = rule
		}
		wildcardKey := normalizedMatcherKey(rule, false)
		if prev, ok := wildcards[wildcardKey]; ok {
			report.Warnings = append(report.Warnings, AnalysisIssue{Severity: SeverityWarning, RuleID: ruleID, Kind: "shadowed", Message: fmt.Sprintf("obviously shadowed by earlier wildcard rule %s", strings.TrimSpace(prev.ID))})
		}
		if isWildcardRegex(rule.Match.Regex) {
			wildcards[wildcardKey] = rule
		}
		if ruleErrors == 0 {
			validRules++
		}
	}
	report.ValidRules = validRules
	if requireDeliveryCategories {
		for _, category := range requiredDeliveryCategories {
			if report.Categories[category] == 0 {
				report.MissingCategories = append(report.MissingCategories, category)
				report.Errors = append(report.Errors, AnalysisIssue{Severity: SeverityError, Kind: "missing_category", Message: fmt.Sprintf("missing required delivery category %q", category)})
			}
		}
	}
	sort.Strings(report.MissingCategories)
	sortIssues(report.Errors)
	sortIssues(report.Warnings)
	return report, nil
}

func LoadBundledScenarios() ([]PolicyScenario, error) {
	var lib scenarioLibrary
	if err := yaml.Unmarshal(bundledScenarioLibrary, &lib); err != nil {
		return nil, fmt.Errorf("parse bundled scenarios: %w", err)
	}
	if len(lib.Scenarios) == 0 {
		return nil, fmt.Errorf("bundled scenario library is empty")
	}
	return lib.Scenarios, nil
}

func RunBundledScenarios(policyFile string) (TestReport, error) {
	scenarios, err := LoadBundledScenarios()
	if err != nil {
		return TestReport{}, err
	}
	return RunScenarios(policyFile, scenarios)
}

func RunScenarios(policyFile string, scenarios []PolicyScenario) (TestReport, error) {
	eng, err := NewEngineWithOptions(policyFile, Options{DisableTriad: true})
	if err != nil {
		return TestReport{}, err
	}
	report := TestReport{
		File:          policyFile,
		ScenarioCount: len(scenarios),
		Coverage:      make(map[string]CoverageSummary),
		Results:       make([]ScenarioResult, 0, len(scenarios)),
	}
	for _, scenario := range scenarios {
		call, err := scenario.toolCall()
		if err != nil {
			return TestReport{}, err
		}
		decision, reason, err := eng.Evaluate(context.Background(), call, nil)
		if err != nil {
			return TestReport{}, err
		}
		passed := decision == scenario.Expected
		if passed && strings.TrimSpace(scenario.ExpectedReason) != "" {
			passed = strings.HasPrefix(strings.TrimSpace(reason), strings.TrimSpace(scenario.ExpectedReason))
		}
		result := ScenarioResult{
			Name:           scenario.Name,
			Category:       scenario.Category,
			Kind:           scenario.Kind,
			Expected:       scenario.Expected,
			ExpectedReason: scenario.ExpectedReason,
			Actual:         decision,
			Reason:         reason,
			Passed:         passed,
		}
		report.Results = append(report.Results, result)
		if passed {
			report.Passed++
		} else {
			report.Failed++
		}
		coverage := report.Coverage[strings.TrimSpace(scenario.Category)]
		switch strings.ToLower(strings.TrimSpace(scenario.Kind)) {
		case "positive":
			coverage.Positive++
		case "negative":
			coverage.Negative++
		case "bypass":
			coverage.Bypass++
		}
		report.Coverage[strings.TrimSpace(scenario.Category)] = coverage
	}
	sort.Slice(report.Results, func(i, j int) bool {
		if report.Results[i].Category == report.Results[j].Category {
			return report.Results[i].Name < report.Results[j].Name
		}
		return report.Results[i].Category < report.Results[j].Category
	})
	return report, nil
}

func EvaluatePayload(policyFile, payload string) (ScenarioResult, error) {
	eng, err := NewEngineWithOptions(policyFile, Options{DisableTriad: true})
	if err != nil {
		return ScenarioResult{}, err
	}
	scenario := PolicyScenario{
		Name:     "ad-hoc payload",
		Category: "ad-hoc",
		Kind:     "ad-hoc",
		Payload:  payload,
		Expected: model.Allow,
	}
	call, err := scenario.toolCall()
	if err != nil {
		return ScenarioResult{}, err
	}
	decision, reason, err := eng.Evaluate(context.Background(), call, nil)
	if err != nil {
		return ScenarioResult{}, err
	}
	return ScenarioResult{
		Name:   scenario.Name,
		Actual: decision,
		Reason: reason,
		Passed: true,
	}, nil
}

func FormatValidateReport(report ValidateReport) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Policy Validation Report\n")
	fmt.Fprintf(&b, "========================\n")
	fmt.Fprintf(&b, "File: %s\n", strings.TrimSpace(report.File))
	fmt.Fprintf(&b, "Rules: %d\n", report.RuleCount)
	fmt.Fprintf(&b, "  ✓ Valid: %d\n", report.ValidRules)
	fmt.Fprintf(&b, "  ✗ Errors: %d\n", len(report.Errors))
	for _, item := range report.Errors {
		fmt.Fprintf(&b, "    - %s%s\n", issueRulePrefix(item), item.Message)
	}
	fmt.Fprintf(&b, "Warnings: %d\n", len(report.Warnings))
	for _, item := range report.Warnings {
		fmt.Fprintf(&b, "  - %s%s\n", issueRulePrefix(item), item.Message)
	}
	if len(report.Categories) > 0 {
		fmt.Fprintf(&b, "Categories:\n")
		keys := make([]string, 0, len(report.Categories))
		for key := range report.Categories {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			fmt.Fprintf(&b, "  - %s: %d\n", key, report.Categories[key])
		}
	}
	return b.String()
}

func FormatTestReport(report TestReport) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Policy Test Report\n")
	fmt.Fprintf(&b, "==================\n")
	fmt.Fprintf(&b, "File: %s\n", strings.TrimSpace(report.File))
	fmt.Fprintf(&b, "Scenarios: %d\n", report.ScenarioCount)
	fmt.Fprintf(&b, "Passed: %d\n", report.Passed)
	fmt.Fprintf(&b, "Failed: %d\n", report.Failed)
	if len(report.Coverage) > 0 {
		fmt.Fprintf(&b, "Coverage:\n")
		keys := make([]string, 0, len(report.Coverage))
		for key := range report.Coverage {
			if strings.TrimSpace(key) == "" {
				continue
			}
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			item := report.Coverage[key]
			fmt.Fprintf(&b, "  - %s: positive=%d negative=%d bypass=%d\n", key, item.Positive, item.Negative, item.Bypass)
		}
	}
	fmt.Fprintf(&b, "Results:\n")
	for _, result := range report.Results {
		status := "FAIL"
		if result.Passed {
			status = "PASS"
		}
		line := fmt.Sprintf("  - [%s] %s (%s/%s) expected=%s actual=%s reason=%s", status, result.Name, blankDash(result.Category), blankDash(result.Kind), result.Expected, result.Actual, blankDash(result.Reason))
		if strings.TrimSpace(result.ExpectedReason) != "" {
			line += fmt.Sprintf(" expected_reason=%s", result.ExpectedReason)
		}
		fmt.Fprintln(&b, line)
	}
	return b.String()
}

func FormatPayloadResult(result ScenarioResult) string {
	return fmt.Sprintf("Policy Payload Result\n====================\nDecision: %s\nReason: %s\n", result.Actual, blankDash(result.Reason))
}

func sortIssues(items []AnalysisIssue) {
	sort.Slice(items, func(i, j int) bool {
		if items[i].RuleID == items[j].RuleID {
			if items[i].Kind == items[j].Kind {
				return items[i].Message < items[j].Message
			}
			return items[i].Kind < items[j].Kind
		}
		return items[i].RuleID < items[j].RuleID
	})
}

func issueRulePrefix(item AnalysisIssue) string {
	if strings.TrimSpace(item.RuleID) == "" {
		return ""
	}
	return strings.TrimSpace(item.RuleID) + ": "
}

func effectiveRuleRegex(rule fileRule) string {
	if strings.TrimSpace(rule.Match.Regex) == "" {
		return ".*"
	}
	return rule.Match.Regex
}

func isWildcardRegex(raw string) bool {
	normalized := strings.ToLower(strings.TrimSpace(raw))
	switch normalized {
	case "", ".*", "(?i).*", "(?s).*", "(?is).*":
		return true
	default:
		return false
	}
}

func normalizedMatcherKey(rule fileRule, includeRegex bool) string {
	contextPairs := make([]string, 0, len(rule.Match.Context))
	for key, value := range rule.Match.Context {
		contextPairs = append(contextPairs, strings.ToLower(strings.TrimSpace(key))+"="+strings.TrimSpace(value))
	}
	sort.Strings(contextPairs)
	parts := []string{
		strings.ToLower(strings.TrimSpace(rule.Match.Field)),
		strings.TrimSpace(rule.Match.Channel),
		strings.TrimSpace(rule.Match.Subject),
		strings.TrimSpace(rule.Match.Resource),
		strings.TrimSpace(rule.Match.Action),
		strings.Join(contextPairs, ";"),
	}
	if includeRegex {
		parts = append(parts, strings.TrimSpace(effectiveRuleRegex(rule)), string(rule.Action))
	}
	return strings.Join(parts, "\x00")
}

func blankDash(v string) string {
	if strings.TrimSpace(v) == "" {
		return "-"
	}
	return strings.TrimSpace(v)
}

func (s PolicyScenario) toolCall() (*model.ToolCall, error) {
	payload := strings.TrimSpace(s.Payload)
	args := map[string]any{
		"payload": payload,
		"cmd":     payload,
		"sql":     payload,
		"path":    payload,
	}
	params := map[string]any{
		"payload":   payload,
		"arguments": args,
	}
	if resource := strings.TrimSpace(s.Resource); resource != "" {
		params["resource"] = resource
	}
	argumentsRaw, err := json.Marshal(args)
	if err != nil {
		return nil, err
	}
	paramsRaw, err := json.Marshal(params)
	if err != nil {
		return nil, err
	}
	toolName := strings.TrimSpace(s.ToolName)
	if toolName == "" {
		toolName = "shell_exec"
	}
	method := strings.TrimSpace(s.Method)
	if method == "" {
		method = "tools/call"
	}
	channel := strings.TrimSpace(s.Channel)
	if channel == "" {
		channel = string(model.ChannelLIPC)
	}
	sessionID := strings.TrimSpace(s.SessionID)
	if sessionID == "" {
		sessionID = strings.ToLower(strings.ReplaceAll(strings.TrimSpace(s.Name), " ", "-"))
	}
	return &model.ToolCall{
		SessionID: sessionID,
		Method:    method,
		ToolName:  toolName,
		Resource:  strings.TrimSpace(s.Resource),
		Channel:   model.TrafficChannel(channel),
		Arguments: argumentsRaw,
		Params:    paramsRaw,
	}, nil
}

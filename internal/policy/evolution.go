package policy

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"indie/internal/model"
)

type SuggestionDraft struct {
	Kind               string `json:"kind"`
	Title              string `json:"title"`
	Summary            string `json:"summary"`
	InsertBeforeRuleID string `json:"insert_before_rule_id,omitempty"`
	DraftRuleYAML      string `json:"draft_rule_yaml"`
}

type ChangeEvaluation struct {
	MergedYAML     []byte         `json:"-"`
	ValidateReport ValidateReport `json:"validate_report"`
	TestReport     TestReport     `json:"test_report"`
}

func DraftSuggestionFromAudit(event model.AuditEvent, mode string) (SuggestionDraft, error) {
	mode = strings.ToLower(strings.TrimSpace(mode))
	kind := "guardrail"
	action := model.Approve
	insertBefore := ""
	matchedRule := leadingRuleID(event.Reason)
	if mode == "exception" || (mode == "" && event.Decision != model.Allow && matchedRule != "") {
		kind = "exception"
		action = model.Allow
		insertBefore = matchedRule
	}
	category := guessCategoryFromAudit(event)
	description := buildSuggestionDescription(event, kind)
	rule := fileRule{
		ID:          generatedSuggestionRuleID(event.RequestID),
		Category:    category,
		Description: description,
		References:  []string{"runtime-evidence"},
		Action:      action,
		Match:       buildSuggestionMatch(event),
	}
	raw, err := yaml.Marshal(&rule)
	if err != nil {
		return SuggestionDraft{}, err
	}
	return SuggestionDraft{
		Kind:               kind,
		Title:              buildSuggestionTitle(event, kind),
		Summary:            buildSuggestionSummary(event, kind),
		InsertBeforeRuleID: insertBefore,
		DraftRuleYAML:      string(raw),
	}, nil
}

func EvaluateDraftChange(policyFile, draftRuleYAML, insertBeforeRuleID string) (ChangeEvaluation, error) {
	data, err := os.ReadFile(policyFile)
	if err != nil {
		return ChangeEvaluation{}, fmt.Errorf("read policy file: %w", err)
	}
	return EvaluateDraftChangeYAML(data, policyFile, draftRuleYAML, insertBeforeRuleID)
}

func EvaluateDraftChangeYAML(policyYAML []byte, displayName, draftRuleYAML, insertBeforeRuleID string) (ChangeEvaluation, error) {
	merged, err := MergeDraftIntoPolicy(policyYAML, draftRuleYAML, insertBeforeRuleID)
	if err != nil {
		return ChangeEvaluation{}, err
	}
	requireCategories := strings.EqualFold(filepath.Base(strings.TrimSpace(displayName)), "policy.default.yaml")
	validate, err := ValidateYAML(merged, requireCategories)
	if err != nil {
		return ChangeEvaluation{}, err
	}
	testReport, err := RunBundledScenariosYAML(displayName, merged)
	if err != nil {
		return ChangeEvaluation{}, err
	}
	return ChangeEvaluation{
		MergedYAML:     merged,
		ValidateReport: validate,
		TestReport:     testReport,
	}, nil
}

func MergeDraftIntoPolicy(policyYAML []byte, draftRuleYAML, insertBeforeRuleID string) ([]byte, error) {
	var cfg fileConfig
	if err := yaml.Unmarshal(policyYAML, &cfg); err != nil {
		return nil, fmt.Errorf("parse policy yaml: %w", err)
	}
	if len(cfg.Rules) == 0 {
		return nil, fmt.Errorf("policy file has no rules")
	}
	var rule fileRule
	if err := yaml.Unmarshal([]byte(draftRuleYAML), &rule); err != nil {
		return nil, fmt.Errorf("parse draft rule yaml: %w", err)
	}
	if strings.TrimSpace(rule.ID) == "" {
		return nil, fmt.Errorf("draft rule id is required")
	}
	if strings.TrimSpace(rule.Description) == "" {
		return nil, fmt.Errorf("draft rule description is required")
	}
	if len(rule.References) == 0 {
		rule.References = []string{"runtime-evidence"}
	}
	insertAt := len(cfg.Rules)
	if target := strings.TrimSpace(insertBeforeRuleID); target != "" {
		for idx, existing := range cfg.Rules {
			if strings.TrimSpace(existing.ID) == target {
				insertAt = idx
				break
			}
		}
	} else {
		for idx, existing := range cfg.Rules {
			if strings.TrimSpace(existing.ID) == "SEC-004" {
				insertAt = idx
				break
			}
		}
	}
	merged := make([]fileRule, 0, len(cfg.Rules)+1)
	merged = append(merged, cfg.Rules[:insertAt]...)
	merged = append(merged, rule)
	merged = append(merged, cfg.Rules[insertAt:]...)
	cfg.Rules = merged
	raw, err := yaml.Marshal(&cfg)
	if err != nil {
		return nil, fmt.Errorf("marshal merged policy yaml: %w", err)
	}
	return raw, nil
}

func RunBundledScenariosYAML(displayName string, data []byte) (TestReport, error) {
	scenarios, err := LoadBundledScenarios()
	if err != nil {
		return TestReport{}, err
	}
	return RunScenariosYAML(displayName, data, scenarios)
}

func RunScenariosYAML(displayName string, data []byte, scenarios []PolicyScenario) (TestReport, error) {
	eng, err := NewEngineFromYAML(data, Options{DisableTriad: true})
	if err != nil {
		return TestReport{}, err
	}
	report := TestReport{
		File:          displayName,
		ScenarioCount: len(scenarios),
		Coverage:      make(map[string]CoverageSummary),
		Results:       make([]ScenarioResult, 0, len(scenarios)),
	}
	for _, scenario := range scenarios {
		call, err := scenario.toolCall()
		if err != nil {
			return TestReport{}, err
		}
		decision, reason, err := eng.Evaluate(nil, call, nil)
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

func generatedSuggestionRuleID(requestID string) string {
	base := strings.ToUpper(strings.TrimSpace(requestID))
	base = strings.Map(func(r rune) rune {
		switch {
		case r >= 'A' && r <= 'Z':
			return r
		case r >= '0' && r <= '9':
			return r
		default:
			return -1
		}
	}, base)
	if len(base) > 12 {
		base = base[len(base)-12:]
	}
	if base == "" {
		base = fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return "SUG-" + base
}

func buildSuggestionTitle(event model.AuditEvent, kind string) string {
	target := strings.TrimSpace(event.ToolName)
	if target == "" {
		target = strings.TrimSpace(event.RequestID)
	}
	if kind == "exception" {
		return "Relax blocking for " + target
	}
	return "Guardrail for " + target
}

func buildSuggestionSummary(event model.AuditEvent, kind string) string {
	parts := []string{}
	if strings.TrimSpace(string(event.Channel)) != "" {
		parts = append(parts, string(event.Channel))
	}
	if tool := strings.TrimSpace(event.ToolName); tool != "" {
		parts = append(parts, tool)
	}
	if repo := strings.TrimSpace(firstNonEmptyAuditRepo(event)); repo != "" {
		parts = append(parts, repo)
	}
	verb := "tighten governance"
	if kind == "exception" {
		verb = "narrow a blocking rule"
	}
	if len(parts) == 0 {
		return verb + " based on runtime evidence"
	}
	return verb + " for " + strings.Join(parts, " · ")
}

func buildSuggestionDescription(event model.AuditEvent, kind string) string {
	if kind == "exception" {
		return fmt.Sprintf("Allow a reviewed exception for request %s derived from runtime evidence.", strings.TrimSpace(event.RequestID))
	}
	return fmt.Sprintf("Require review for traffic similar to request %s derived from runtime evidence.", strings.TrimSpace(event.RequestID))
}

func buildSuggestionMatch(event model.AuditEvent) matchRule {
	preview := compactSuggestionText(auditIdentityValue(event, "request_preview"))
	path := compactSuggestionText(auditIdentityValue(event, "target_path"))
	resource := compactSuggestionText(strings.TrimSpace(path))
	if resource == "" {
		resource = compactSuggestionText(strings.TrimSpace(event.ToolName))
	}
	field := "payload"
	pattern := preview
	if pattern == "" {
		pattern = path
	}
	if pattern == "" {
		pattern = strings.TrimSpace(event.ToolName)
		field = "tool_name"
	}
	regex := `(?i)` + regexp.QuoteMeta(pattern)
	match := matchRule{Field: field, Regex: regex}
	if strings.TrimSpace(string(event.Channel)) != "" {
		match.Channel = "^" + regexp.QuoteMeta(string(event.Channel)) + "$"
	}
	if action := strings.TrimSpace(event.Action); action != "" {
		match.Action = "^" + regexp.QuoteMeta(action) + "$"
	}
	if strings.TrimSpace(resource) != "" && field != "tool_name" {
		match.Resource = regexp.QuoteMeta(resource)
	}
	return match
}

func compactSuggestionText(raw string) string {
	raw = strings.TrimSpace(raw)
	raw = strings.ReplaceAll(raw, "\n", " ")
	raw = strings.ReplaceAll(raw, "\t", " ")
	parts := strings.Fields(raw)
	if len(parts) == 0 {
		return ""
	}
	joined := strings.Join(parts, " ")
	if len(joined) > 96 {
		joined = strings.TrimSpace(joined[:96])
	}
	return joined
}

func leadingRuleID(reason string) string {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return ""
	}
	if idx := strings.Index(reason, ":"); idx > 0 {
		reason = reason[:idx]
	}
	if regexp.MustCompile(`^[A-Z]{3,}-[A-Z0-9-]+$`).MatchString(reason) || regexp.MustCompile(`^SEC-\d+$`).MatchString(reason) {
		return reason
	}
	return ""
}

func guessCategoryFromAudit(event model.AuditEvent) string {
	if category := categoryFromRuleID(leadingRuleID(event.Reason)); category != "" {
		return category
	}
	blob := strings.ToLower(strings.Join([]string{
		auditIdentityValue(event, "request_preview"),
		auditIdentityValue(event, "target_path"),
		strings.TrimSpace(event.ToolName),
		strings.TrimSpace(event.Action),
		strings.TrimSpace(event.Reason),
	}, " "))
	switch {
	case strings.Contains(blob, "drop table") || strings.Contains(blob, "truncate table") || strings.Contains(blob, "redis-cli flush"):
		return "destructive-database"
	case strings.Contains(blob, "authorized_keys") || strings.Contains(blob, "crontab") || strings.Contains(blob, ".zshrc") || strings.Contains(blob, "useradd"):
		return "persistence"
	case strings.Contains(blob, "upload") || strings.Contains(blob, "credentials") || strings.Contains(blob, "id_rsa") || strings.Contains(blob, "metadata.google.internal"):
		return "data-exfiltration"
	case strings.Contains(blob, "sudo") || strings.Contains(blob, "curl ") || strings.Contains(blob, "| sh") || strings.Contains(blob, "setuid"):
		return "privilege-escalation"
	case strings.Contains(blob, "rm -rf") || strings.Contains(blob, "truncate -s 0") || strings.Contains(blob, "history -c"):
		return "filesystem-destruction"
	default:
		return "privilege-escalation"
	}
}

func categoryFromRuleID(ruleID string) string {
	switch strings.TrimSpace(ruleID) {
	case "SEC-001", "SEC-002", "SEC-006":
		return "filesystem-destruction"
	case "SEC-003", "SEC-023":
		return "destructive-database"
	case "SEC-011", "SEC-012", "SEC-013", "SEC-018", "SEC-019":
		return "persistence"
	case "SEC-014", "SEC-015", "SEC-020", "SEC-021", "SEC-022":
		return "data-exfiltration"
	default:
		return "privilege-escalation"
	}
}

func auditIdentityValue(event model.AuditEvent, key string) string {
	if event.Identity == nil {
		return ""
	}
	return strings.TrimSpace(event.Identity[strings.TrimSpace(key)])
}

func firstNonEmptyAuditRepo(event model.AuditEvent) string {
	for _, value := range []string{event.Repo, auditIdentityValue(event, "repo_path"), auditIdentityValue(event, "repo_root"), auditIdentityValue(event, "repo_remote")} {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

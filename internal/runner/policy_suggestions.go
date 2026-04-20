package runner

import (
	"fmt"
	"strings"

	"indie/internal/audit"
	"indie/internal/cost"
	"indie/internal/dashboard"
	"indie/internal/model"
	"indie/internal/policy"
	"indie/internal/runtimeconfig"
	"indie/internal/semantic"
	"indie/internal/sse"
)

func bindPolicySuggestionDashboard(
	dash *dashboard.Server,
	store *runtimeconfig.Store,
	auditLogger *audit.Logger,
	configPath string,
	state *runtimeState,
	costEngine *cost.Engine,
	semanticEngine *semantic.Engine,
	sseEngine *sse.Engine,
	hostStatus *hostGuardStatusTracker,
	channelStatus *channelStatusTracker,
) {
	if dash == nil || store == nil {
		return
	}
	dash.SetConfigVersionsProvider(func(scope string, limit int) (map[string]any, error) {
		items, err := store.ListVersions(runtimeconfig.VersionFilter{Scope: scope, Limit: limit})
		if err != nil {
			return nil, err
		}
		return map[string]any{"items": items}, nil
	})
	dash.SetConfigRollbackHook(func(versionID int64) (map[string]any, error) {
		return rollbackRuntimeVersion(store, versionID, configPath, state, dash, costEngine, semanticEngine, sseEngine, hostStatus, channelStatus)
	})
	dash.SetPolicySuggestionsProvider(func(status string, limit int) (map[string]any, error) {
		items, err := store.ListSuggestions(runtimeconfig.SuggestionFilter{Status: status, Limit: limit})
		if err != nil {
			return nil, err
		}
		return map[string]any{"items": items}, nil
	})
	dash.SetPolicySuggestionPromoteHook(func(req dashboard.PolicySuggestionPromoteRequest) (map[string]any, error) {
		if auditLogger == nil {
			return nil, fmt.Errorf("audit logger is not available")
		}
		var event model.AuditEvent
		var err error
		if req.RecordID > 0 {
			event, err = auditLogger.GetByRecordID(req.RecordID)
		} else {
			event, err = auditLogger.GetByRequestID(req.RequestID)
		}
		if err != nil {
			return nil, err
		}
		draft, err := policy.DraftSuggestionFromAudit(event, req.Mode)
		if err != nil {
			return nil, err
		}
		policyPath, err := normalizeVersionPath(state.Config().PolicyFile)
		if err != nil {
			return nil, err
		}
		created, err := store.CreateSuggestion(runtimeconfig.Suggestion{
			Status:             runtimeconfig.SuggestionStatusPending,
			Kind:               draft.Kind,
			Title:              draft.Title,
			Summary:            draft.Summary,
			EvidenceType:       "audit_event",
			EvidenceRef:        strings.TrimSpace(event.RequestID),
			RequestID:          strings.TrimSpace(event.RequestID),
			RecordID:           event.RecordID,
			SessionID:          strings.TrimSpace(event.SessionID),
			Repo:               strings.TrimSpace(event.Repo),
			Protocol:           strings.TrimSpace(event.Protocol),
			Provider:           strings.TrimSpace(event.Provider),
			APIKey:             strings.TrimSpace(event.APIKey),
			Channel:            strings.TrimSpace(string(event.Channel)),
			Action:             strings.TrimSpace(event.Action),
			ToolName:           strings.TrimSpace(event.ToolName),
			Decision:           strings.TrimSpace(string(event.Decision)),
			Reason:             strings.TrimSpace(event.Reason),
			InsertBeforeRuleID: draft.InsertBeforeRuleID,
			BasePolicyPath:     policyPath,
			DraftRuleYAML:      draft.DraftRuleYAML,
		})
		if err != nil {
			return nil, err
		}
		return map[string]any{"ok": true, "item": created}, nil
	})
	dash.SetPolicySuggestionActionHook(func(req dashboard.PolicySuggestionActionRequest) (map[string]any, error) {
		item, err := store.GetSuggestion(req.ID)
		if err != nil {
			return nil, err
		}
		mergeSuggestionEdits(&item, req)
		switch strings.ToLower(strings.TrimSpace(req.Action)) {
		case "save":
			item.Status = runtimeconfig.SuggestionStatusPending
			item.ValidationOK = false
			item.TestOK = false
			item.ValidationReport = ""
			item.TestReport = ""
			updated, err := store.UpdateSuggestion(item)
			if err != nil {
				return nil, err
			}
			return map[string]any{"ok": true, "item": updated}, nil
		case "validate":
			return validateOrTestSuggestion(store, item, false)
		case "test":
			return validateOrTestSuggestion(store, item, true)
		case "apply":
			return applyPolicySuggestion(store, item, configPath, state, dash, costEngine, semanticEngine, sseEngine, hostStatus, channelStatus)
		case "dismiss":
			item.Status = runtimeconfig.SuggestionStatusDismissed
			item.DismissedReason = strings.TrimSpace(req.DismissReason)
			updated, err := store.UpdateSuggestion(item)
			if err != nil {
				return nil, err
			}
			return map[string]any{"ok": true, "item": updated}, nil
		default:
			return nil, fmt.Errorf("unsupported policy suggestion action %q", req.Action)
		}
	})
}

func mergeSuggestionEdits(item *runtimeconfig.Suggestion, req dashboard.PolicySuggestionActionRequest) {
	if item == nil {
		return
	}
	if strings.TrimSpace(req.Title) != "" {
		item.Title = strings.TrimSpace(req.Title)
	}
	if strings.TrimSpace(req.Summary) != "" {
		item.Summary = strings.TrimSpace(req.Summary)
	}
	if strings.TrimSpace(req.DraftRuleYAML) != "" {
		item.DraftRuleYAML = req.DraftRuleYAML
	}
	if req.InsertBeforeRuleID != "" {
		item.InsertBeforeRuleID = strings.TrimSpace(req.InsertBeforeRuleID)
	}
	if req.ReviewNote != "" {
		item.ReviewNote = strings.TrimSpace(req.ReviewNote)
	}
}

func validateOrTestSuggestion(store *runtimeconfig.Store, item runtimeconfig.Suggestion, runTests bool) (map[string]any, error) {
	eval, err := policy.EvaluateDraftChange(item.BasePolicyPath, item.DraftRuleYAML, item.InsertBeforeRuleID)
	if err != nil {
		return nil, err
	}
	item.ValidationOK = !eval.ValidateReport.HasErrors()
	item.ValidationReport = policy.FormatValidateReport(eval.ValidateReport)
	if runTests {
		item.TestOK = !eval.TestReport.HasFailures()
		item.TestReport = policy.FormatTestReport(eval.TestReport)
		if item.ValidationOK && item.TestOK {
			item.Status = runtimeconfig.SuggestionStatusTested
		} else {
			item.Status = runtimeconfig.SuggestionStatusPending
		}
	} else {
		item.TestOK = false
		item.TestReport = ""
		if item.ValidationOK {
			item.Status = runtimeconfig.SuggestionStatusValidated
		} else {
			item.Status = runtimeconfig.SuggestionStatusPending
		}
	}
	updated, err := store.UpdateSuggestion(item)
	if err != nil {
		return nil, err
	}
	return map[string]any{"ok": true, "item": updated}, nil
}

func applyPolicySuggestion(
	store *runtimeconfig.Store,
	item runtimeconfig.Suggestion,
	configPath string,
	state *runtimeState,
	dash *dashboard.Server,
	costEngine *cost.Engine,
	semanticEngine *semantic.Engine,
	sseEngine *sse.Engine,
	hostStatus *hostGuardStatusTracker,
	channelStatus *channelStatusTracker,
) (map[string]any, error) {
	eval, err := policy.EvaluateDraftChange(item.BasePolicyPath, item.DraftRuleYAML, item.InsertBeforeRuleID)
	if err != nil {
		return nil, err
	}
	item.ValidationOK = !eval.ValidateReport.HasErrors()
	item.ValidationReport = policy.FormatValidateReport(eval.ValidateReport)
	item.TestOK = !eval.TestReport.HasFailures()
	item.TestReport = policy.FormatTestReport(eval.TestReport)
	if !item.ValidationOK {
		item.Status = runtimeconfig.SuggestionStatusPending
		_, _ = store.UpdateSuggestion(item)
		return nil, fmt.Errorf("policy validation failed")
	}
	if !item.TestOK {
		item.Status = runtimeconfig.SuggestionStatusPending
		_, _ = store.UpdateSuggestion(item)
		return nil, fmt.Errorf("policy tests failed")
	}
	if err := writeTextAtomic(item.BasePolicyPath, eval.MergedYAML); err != nil {
		return nil, err
	}
	if _, err := reloadRuntimeConfigFromPath("policy_suggestion_apply", configPath, store, state, dash, costEngine, semanticEngine, sseEngine, hostStatus, channelStatus); err != nil {
		return nil, err
	}
	version, err := recordRuntimeVersion(store, runtimeconfig.ScopePolicy, item.BasePolicyPath, "policy_suggestion_apply", item.Title, []string{fmt.Sprintf("suggestion:%d", item.ID)}, []string{"policy_file"}, nil, 0)
	if err != nil {
		return nil, err
	}
	item.Status = runtimeconfig.SuggestionStatusApplied
	item.AppliedVersionID = version.ID
	updated, err := store.UpdateSuggestion(item)
	if err != nil {
		return nil, err
	}
	return map[string]any{"ok": true, "item": updated, "version": version}, nil
}

package runner

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"indie/internal/config"
	"indie/internal/runtimeconfig"
)

const (
	dashboardRuntimeDocumentKey = "dashboard.runtime_settings"
	dashboardRuntimeVersionPath = "runtime://dashboard.runtime_settings"
)

var (
	dashboardRuntimeSettingKeys = []string{
		"mode",
		"fail_strategy",
		"approval.timeout_seconds",
		"approval.webhook_url",
		"approval.webhook_timeout_seconds",
		"cost.enabled",
		"cost.task_budget_usd",
		"cost.terminate_on_exceed",
		"cost.default_input_per_1k_usd",
		"cost.default_output_per_1k_usd",
		"semantic.enabled",
		"semantic.queue_size",
		"semantic.workers",
		"semantic.window_seconds",
		"semantic.risk_threshold",
		"semantic.risky_burst",
		"semantic.llm_enabled",
		"semantic.llm_endpoint",
		"semantic.llm_model",
		"semantic.llm_api_key",
		"semantic.llm_timeout_ms",
		"semantic.llm_min_heuristic_score",
		"semantic.llm_score_weight",
		"sse.enabled",
		"sse.queue_size",
		"sse.workers",
		"sse.threshold_bytes",
		"sse.max_buffer_bytes",
		"sse.analyzer_timeout_ms",
		"sse.fail_strategy",
		"channels.l_ipc.enabled",
		"channels.l_ipc.fail_strategy",
		"channels.l_http.enabled",
		"channels.l_http.fail_strategy",
		"host_guard.enabled",
		"host_guard.mode",
		"host_guard.tier",
		"host_guard.fail_strategy",
	}
	dashboardRuntimeSettingSet = func() map[string]struct{} {
		out := make(map[string]struct{}, len(dashboardRuntimeSettingKeys))
		for _, key := range dashboardRuntimeSettingKeys {
			out[key] = struct{}{}
		}
		return out
	}()
)

func isDashboardRuntimeSetting(key string) bool {
	_, ok := dashboardRuntimeSettingSet[strings.TrimSpace(key)]
	return ok
}

func isDBBackedRuntimeSetting(key string) bool {
	return isDashboardRuntimeSetting(key) || isSingleEntryRuntimeSetting(key)
}

func splitDashboardSettingsChanges(flat map[string]any) (map[string]any, map[string]any) {
	fileChanges := make(map[string]any)
	runtimeChanges := make(map[string]any)
	for key, value := range flat {
		if isDBBackedRuntimeSetting(key) {
			runtimeChanges[key] = value
			continue
		}
		fileChanges[key] = value
	}
	return fileChanges, runtimeChanges
}

func splitRuntimeSettingsChanges(runtimeChanges map[string]any) (map[string]any, map[string]any) {
	dashboardChanges := make(map[string]any)
	singleEntryChanges := make(map[string]any)
	for key, value := range runtimeChanges {
		if isSingleEntryRuntimeSetting(key) {
			singleEntryChanges[key] = value
			continue
		}
		if isDashboardRuntimeSetting(key) {
			dashboardChanges[key] = value
		}
	}
	return dashboardChanges, singleEntryChanges
}

func runtimeSettingsSnapshotFromConfig(cfg config.Config) map[string]any {
	out := make(map[string]any, len(dashboardRuntimeSettingKeys))
	for _, key := range dashboardRuntimeSettingKeys {
		if value, ok := dashboardSettingValue(cfg, key); ok {
			out[key] = value
		}
	}
	return out
}

func normalizeRuntimeSettingsSnapshot(snapshot map[string]any) map[string]any {
	out := make(map[string]any, len(snapshot))
	for _, key := range dashboardRuntimeSettingKeys {
		value, ok := snapshot[key]
		if !ok {
			continue
		}
		out[key] = value
	}
	return out
}

func loadRuntimeSettingsSnapshot(store *runtimeconfig.Store) (map[string]any, bool, error) {
	if store == nil {
		return nil, false, nil
	}
	doc, ok, err := store.GetDocument(dashboardRuntimeDocumentKey)
	if err != nil || !ok {
		return nil, ok, err
	}
	var snapshot map[string]any
	if err := json.Unmarshal([]byte(doc.Payload), &snapshot); err != nil {
		return nil, false, fmt.Errorf("decode %s: %w", dashboardRuntimeDocumentKey, err)
	}
	return normalizeRuntimeSettingsSnapshot(snapshot), true, nil
}

func saveRuntimeSettingsSnapshot(store *runtimeconfig.Store, snapshot map[string]any) error {
	if store == nil {
		return fmt.Errorf("runtime config store is not enabled")
	}
	payload, err := json.Marshal(normalizeRuntimeSettingsSnapshot(snapshot))
	if err != nil {
		return fmt.Errorf("marshal %s: %w", dashboardRuntimeDocumentKey, err)
	}
	_, err = store.PutDocument(dashboardRuntimeDocumentKey, string(payload))
	return err
}

func applyStoredRuntimeSettingsSnapshot(cfg config.Config, store *runtimeconfig.Store) (config.Config, bool, error) {
	snapshot, ok, err := loadRuntimeSettingsSnapshot(store)
	if err != nil || !ok {
		return cfg, ok, err
	}
	if _, err := applyDashboardSettingsPatch(&cfg, snapshot); err != nil {
		return config.Config{}, false, err
	}
	if err := cfg.Validate(); err != nil {
		return config.Config{}, false, err
	}
	return cfg, true, nil
}

func dbBackedRuntimeSettingKeys() []string {
	out := make([]string, 0, len(dashboardRuntimeSettingKeys)+len(singleEntryRuntimeSettingKeys))
	out = append(out, dashboardRuntimeSettingKeys...)
	out = append(out, singleEntryRuntimeSettingKeys...)
	return out
}

func dashboardRuntimeVersionChangedFields(changed []string) []string {
	out := make([]string, 0, len(changed))
	for _, key := range changed {
		if isDashboardRuntimeSetting(key) {
			out = append(out, key)
		}
	}
	sort.Strings(out)
	return out
}

func fileVersionChangedFields(changed []string) []string {
	out := make([]string, 0, len(changed))
	for _, key := range changed {
		if !isDBBackedRuntimeSetting(key) {
			out = append(out, key)
		}
	}
	sort.Strings(out)
	return out
}

func runtimeDocumentKeyForVersionPath(path string) string {
	switch strings.TrimSpace(path) {
	case dashboardRuntimeVersionPath:
		return dashboardRuntimeDocumentKey
	case singleEntryRuntimeVersionPath:
		return singleEntryRuntimeDocumentKey
	case policyRuntimeVersionPath:
		return policyRuntimeDocumentKey
	case upstreamGovernanceVersionPath:
		return upstreamGovernanceDocumentKey
	case ingressGovernanceVersionPath:
		return ingressGovernanceDocumentKey
	case transparentInterceptionVersionPath:
		return transparentInterceptionDocumentKey
	default:
		return ""
	}
}

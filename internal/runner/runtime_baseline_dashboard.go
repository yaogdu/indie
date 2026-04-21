package runner

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"indie/internal/config"
	"indie/internal/runtimeconfig"
)

func buildDashboardRuntimeBaselinePayload(runtimeCfg config.Config, store *runtimeconfig.Store) (map[string]any, error) {
	currentDashboard, currentDashboardSource, err := loadDashboardBaselineSnapshot(runtimeCfg, store)
	if err != nil {
		return nil, err
	}
	currentSingleEntry, currentSingleEntrySource, err := loadSingleEntryBaselineSnapshot(runtimeCfg, store)
	if err != nil {
		return nil, err
	}
	currentUpstream, currentUpstreamSource, err := loadUpstreamGovernanceBaselineSnapshot(runtimeCfg, store)
	if err != nil {
		return nil, err
	}
	currentTransparent, currentTransparentSource, err := loadTransparentInterceptionBaselineSnapshot(store)
	if err != nil {
		return nil, err
	}
	currentPolicy, currentPolicySource, err := loadPolicyBaselineSnapshot(runtimeCfg, store)
	if err != nil {
		return nil, err
	}
	currentVersions := loadRuntimeBaselineVersionMetadata(store)
	current, err := buildRuntimeBaselineSection(currentDashboard, currentSingleEntry, currentUpstream, currentTransparent, currentPolicy, currentVersions)
	if err != nil {
		return nil, err
	}
	current["document_sources"] = map[string]any{
		string(dashboardRuntimeDocumentKey):        currentDashboardSource,
		string(singleEntryRuntimeDocumentKey):      currentSingleEntrySource,
		string(upstreamGovernanceDocumentKey):      currentUpstreamSource,
		string(transparentInterceptionDocumentKey): currentTransparentSource,
		string(policyRuntimeDocumentKey):           currentPolicySource,
	}

	defaultPolicyPath, defaultPolicy, err := loadDefaultPolicySeedSource(runtimeCfg)
	if err != nil {
		return nil, err
	}
	defaults, err := buildRuntimeBaselineSection(
		normalizeRuntimeSettingsSnapshot(runtimeSettingsSnapshotFromConfig(config.Default())),
		normalizeSingleEntryRuntimeSnapshot(singleEntryRuntimeSnapshotFromConfig(config.Default())),
		normalizeUpstreamGovernanceSnapshot(upstreamGovernanceSnapshotFromConfig(config.Default())),
		defaultTransparentInterceptionSnapshot(),
		defaultPolicy,
		map[string]any{},
	)
	if err != nil {
		return nil, err
	}
	defaults["document_sources"] = map[string]any{
		string(dashboardRuntimeDocumentKey):        "compiled_default_config",
		string(singleEntryRuntimeDocumentKey):      "compiled_default_config",
		string(upstreamGovernanceDocumentKey):      "compiled_default_config",
		string(transparentInterceptionDocumentKey): "compiled_default_config",
		string(policyRuntimeDocumentKey):           defaultPolicyPath,
	}
	defaults["artifact_paths"] = map[string]any{
		"schema_sql":       "deploy/postgres/00_runtime_shared_state_schema.sql",
		"runtime_seed_sql": "deploy/postgres/05_runtime_defaults_seed.sql",
		"policy_seed_sql":  "deploy/postgres/10_policy_active_default_seed.sql",
	}

	return map[string]any{
		"ok":                  true,
		"shared_state_driver": runtimeCfg.SharedStateDriver(),
		"generated_at":        time.Now().UTC().Format(time.RFC3339),
		"current":             current,
		"defaults":            defaults,
	}, nil
}

func buildRuntimeBaselineSection(dashboardSnapshot map[string]any, singleEntrySnapshot singleEntryRuntimeSnapshot, upstreamSnapshot config.UpstreamGovernanceConfig, transparentSnapshot transparentInterceptionRuntimeSnapshot, policyYAML string, versions map[string]any) (map[string]any, error) {
	runtimeSeedSQL, err := PostgresRuntimeSeedSQL(dashboardSnapshot, singleEntrySnapshot, upstreamSnapshot, transparentSnapshot)
	if err != nil {
		return nil, err
	}
	policySeedSQL, err := PostgresPolicySeedSQL([]byte(policyYAML))
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"documents": map[string]any{
			string(dashboardRuntimeDocumentKey):        cloneAnyMap(dashboardSnapshot),
			string(singleEntryRuntimeDocumentKey):      singleEntryRuntimeSnapshotMap(singleEntrySnapshot),
			string(upstreamGovernanceDocumentKey):      upstreamGovernanceSnapshotMap(upstreamSnapshot),
			string(transparentInterceptionDocumentKey): transparentInterceptionSnapshotMap(transparentSnapshot),
			string(policyRuntimeDocumentKey):           policyYAML,
		},
		"versions": cloneAnyMap(versions),
		"sql": map[string]any{
			"schema":       runtimeconfig.PostgresSchemaSQL(),
			"runtime_seed": runtimeSeedSQL,
			"policy_seed":  policySeedSQL,
			"bundle":       postgresBootstrapBundleSQL(runtimeSeedSQL, policySeedSQL),
		},
	}, nil
}

func loadDashboardBaselineSnapshot(runtimeCfg config.Config, store *runtimeconfig.Store) (map[string]any, string, error) {
	if snapshot, ok, err := loadRuntimeSettingsSnapshot(store); err != nil {
		return nil, "", err
	} else if ok {
		return snapshot, dashboardRuntimeDocumentKey, nil
	}
	return normalizeRuntimeSettingsSnapshot(runtimeSettingsSnapshotFromConfig(runtimeCfg)), "effective_runtime_config", nil
}

func loadSingleEntryBaselineSnapshot(runtimeCfg config.Config, store *runtimeconfig.Store) (singleEntryRuntimeSnapshot, string, error) {
	if snapshot, ok, err := loadSingleEntryRuntimeSnapshot(store); err != nil {
		return singleEntryRuntimeSnapshot{}, "", err
	} else if ok {
		return snapshot, singleEntryRuntimeDocumentKey, nil
	}
	return normalizeSingleEntryRuntimeSnapshot(singleEntryRuntimeSnapshotFromConfig(runtimeCfg)), "effective_runtime_config", nil
}

func loadUpstreamGovernanceBaselineSnapshot(runtimeCfg config.Config, store *runtimeconfig.Store) (config.UpstreamGovernanceConfig, string, error) {
	if snapshot, ok, err := loadUpstreamGovernanceSnapshot(store); err != nil {
		return config.UpstreamGovernanceConfig{}, "", err
	} else if ok {
		return snapshot, upstreamGovernanceDocumentKey, nil
	}
	return normalizeUpstreamGovernanceSnapshot(upstreamGovernanceSnapshotFromConfig(runtimeCfg)), "effective_runtime_config", nil
}

func loadTransparentInterceptionBaselineSnapshot(store *runtimeconfig.Store) (transparentInterceptionRuntimeSnapshot, string, error) {
	if snapshot, ok, err := loadTransparentInterceptionSnapshot(store); err != nil {
		return transparentInterceptionRuntimeSnapshot{}, "", err
	} else if ok {
		return snapshot, transparentInterceptionDocumentKey, nil
	}
	return defaultTransparentInterceptionSnapshot(), "compiled_default_config", nil
}

func loadPolicyBaselineSnapshot(runtimeCfg config.Config, store *runtimeconfig.Store) (string, string, error) {
	if snapshot, ok, err := loadPolicyRuntimeSnapshot(store); err != nil {
		return "", "", err
	} else if ok {
		return snapshot, policyRuntimeDocumentKey, nil
	}
	policyPath, err := normalizeVersionPath(runtimeCfg.PolicyFile)
	if err != nil {
		return "", "", err
	}
	raw, err := os.ReadFile(policyPath)
	if err != nil {
		return "", "", err
	}
	normalized, err := normalizePolicyRuntimeSnapshot(string(raw))
	if err != nil {
		return "", "", err
	}
	return normalized, policyPath, nil
}

func loadDefaultPolicySeedSource(runtimeCfg config.Config) (string, string, error) {
	candidates := make([]string, 0, 3)
	if trimmed := strings.TrimSpace(runtimeCfg.PolicyFile); trimmed != "" {
		candidates = append(candidates, trimmed)
	}
	candidates = append(candidates,
		config.Default().PolicyFile,
		"policy.default.yaml",
	)
	seen := map[string]struct{}{}
	for _, candidate := range candidates {
		normalized, err := normalizeVersionPath(candidate)
		if err != nil {
			continue
		}
		if _, ok := seen[normalized]; ok {
			continue
		}
		seen[normalized] = struct{}{}
		raw, err := os.ReadFile(normalized)
		if err != nil {
			continue
		}
		normalizedPolicy, err := normalizePolicyRuntimeSnapshot(string(raw))
		if err != nil {
			continue
		}
		return normalized, normalizedPolicy, nil
	}
	return "", "", fmt.Errorf("default policy seed source is not available")
}

func loadRuntimeBaselineVersionMetadata(store *runtimeconfig.Store) map[string]any {
	if store == nil {
		return map[string]any{}
	}
	items := []struct {
		Key   string
		Scope string
		Path  string
	}{
		{Key: dashboardRuntimeDocumentKey, Scope: runtimeconfig.ScopeConfig, Path: dashboardRuntimeVersionPath},
		{Key: singleEntryRuntimeDocumentKey, Scope: runtimeconfig.ScopeConfig, Path: singleEntryRuntimeVersionPath},
		{Key: upstreamGovernanceDocumentKey, Scope: runtimeconfig.ScopeConfig, Path: upstreamGovernanceVersionPath},
		{Key: transparentInterceptionDocumentKey, Scope: runtimeconfig.ScopeConfig, Path: transparentInterceptionVersionPath},
		{Key: policyRuntimeDocumentKey, Scope: runtimeconfig.ScopePolicy, Path: policyRuntimeVersionPath},
	}
	out := map[string]any{}
	for _, item := range items {
		versions, err := store.ListVersions(runtimeconfig.VersionFilter{Scope: item.Scope, Path: item.Path, Limit: 1})
		if err != nil || len(versions) == 0 {
			continue
		}
		version := versions[0]
		out[item.Key] = map[string]any{
			"id":             version.ID,
			"scope":          version.Scope,
			"path":           version.Path,
			"source":         version.Source,
			"summary":        version.Summary,
			"created_at":     version.CreatedAt.Format(time.RFC3339),
			"changed_fields": append([]string(nil), version.ChangedFields...),
			"applied_fields": append([]string(nil), version.AppliedFields...),
			"restart_fields": append([]string(nil), version.RestartFields...),
		}
	}
	return out
}

func singleEntryRuntimeSnapshotMap(snapshot singleEntryRuntimeSnapshot) map[string]any {
	normalized := normalizeSingleEntryRuntimeSnapshot(snapshot)
	raw, err := json.Marshal(normalized)
	if err != nil {
		return map[string]any{}
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return map[string]any{}
	}
	return out
}

func upstreamGovernanceSnapshotMap(snapshot config.UpstreamGovernanceConfig) map[string]any {
	normalized := normalizeUpstreamGovernanceSnapshot(snapshot)
	raw, err := json.Marshal(normalized)
	if err != nil {
		return map[string]any{}
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return map[string]any{}
	}
	return out
}

func cloneAnyMap(input map[string]any) map[string]any {
	if len(input) == 0 {
		return map[string]any{}
	}
	keys := make([]string, 0, len(input))
	for key := range input {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	out := make(map[string]any, len(input))
	for _, key := range keys {
		out[key] = input[key]
	}
	return out
}

func postgresBootstrapBundleSQL(runtimeSeedSQL, policySeedSQL string) string {
	parts := []string{
		strings.TrimSpace(runtimeconfig.PostgresSchemaSQL()),
		strings.TrimSpace(runtimeSeedSQL),
		strings.TrimSpace(policySeedSQL),
	}
	return strings.Join(parts, "\n\n") + "\n"
}

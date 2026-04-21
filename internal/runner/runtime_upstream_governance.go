package runner

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"indie/internal/config"
	"indie/internal/runtimeconfig"
)

const (
	upstreamGovernanceDocumentKey = "routing.upstream_governance"
	upstreamGovernanceVersionPath = "runtime://routing.upstream_governance"
)

var upstreamGovernanceChangedFields = []string{
	"routing.upstream_governance.enabled",
	"routing.upstream_governance.default_profile",
	"routing.upstream_governance.profiles",
	"routing.upstream_governance.routes",
}

func upstreamGovernanceSnapshotFromConfig(cfg config.Config) config.UpstreamGovernanceConfig {
	return normalizeUpstreamGovernanceSnapshot(cfg.Routing.UpstreamGovernance)
}

func normalizeUpstreamGovernanceSnapshot(snapshot config.UpstreamGovernanceConfig) config.UpstreamGovernanceConfig {
	out := config.UpstreamGovernanceConfig{
		Enabled:        snapshot.Enabled,
		DefaultProfile: strings.TrimSpace(snapshot.DefaultProfile),
		Profiles:       make([]config.UpstreamProfileConfig, 0, len(snapshot.Profiles)),
		Routes:         make([]config.UpstreamRouteConfig, 0, len(snapshot.Routes)),
	}
	for _, profile := range snapshot.Profiles {
		out.Profiles = append(out.Profiles, config.UpstreamProfileConfig{
			ID:          strings.TrimSpace(profile.ID),
			BaseURL:     strings.TrimSpace(profile.BaseURL),
			Provider:    strings.ToLower(strings.TrimSpace(profile.Provider)),
			Enabled:     profile.Enabled,
			Description: strings.TrimSpace(profile.Description),
		})
	}
	for _, route := range snapshot.Routes {
		out.Routes = append(out.Routes, config.UpstreamRouteConfig{
			ID:        strings.TrimSpace(route.ID),
			APIKey:    strings.TrimSpace(route.APIKey),
			Model:     strings.ToLower(strings.TrimSpace(route.Model)),
			ProfileID: strings.TrimSpace(route.ProfileID),
		})
	}
	return out
}

func saveUpstreamGovernanceSnapshot(store *runtimeconfig.Store, snapshot config.UpstreamGovernanceConfig) error {
	if store == nil {
		return fmt.Errorf("runtime config store is not enabled")
	}
	payload, err := json.Marshal(normalizeUpstreamGovernanceSnapshot(snapshot))
	if err != nil {
		return fmt.Errorf("marshal %s: %w", upstreamGovernanceDocumentKey, err)
	}
	_, err = store.PutDocument(upstreamGovernanceDocumentKey, string(payload))
	return err
}

func loadUpstreamGovernanceSnapshot(store *runtimeconfig.Store) (config.UpstreamGovernanceConfig, bool, error) {
	if store == nil {
		return config.UpstreamGovernanceConfig{}, false, nil
	}
	doc, ok, err := store.GetDocument(upstreamGovernanceDocumentKey)
	if err != nil || !ok {
		return config.UpstreamGovernanceConfig{}, ok, err
	}
	var snapshot config.UpstreamGovernanceConfig
	if err := json.Unmarshal([]byte(doc.Payload), &snapshot); err != nil {
		return config.UpstreamGovernanceConfig{}, false, fmt.Errorf("decode %s: %w", upstreamGovernanceDocumentKey, err)
	}
	return normalizeUpstreamGovernanceSnapshot(snapshot), true, nil
}

func applyStoredUpstreamGovernanceSnapshot(cfg config.Config, store *runtimeconfig.Store) (config.Config, bool, error) {
	snapshot, ok, err := loadUpstreamGovernanceSnapshot(store)
	if err != nil || !ok {
		return cfg, ok, err
	}
	cfg.Routing.UpstreamGovernance = snapshot
	if err := cfg.Validate(); err != nil {
		return config.Config{}, false, err
	}
	return cfg, true, nil
}

func upstreamGovernanceVersionChangedFields(changed []string) []string {
	out := make([]string, 0, len(changed))
	for _, key := range changed {
		for _, candidate := range upstreamGovernanceChangedFields {
			if strings.TrimSpace(key) == candidate {
				out = append(out, candidate)
				break
			}
		}
	}
	return out
}

func buildUpstreamGovernanceDashboardPayload(runtimeCfg config.Config, store *runtimeconfig.Store) (map[string]any, error) {
	snapshot := normalizeUpstreamGovernanceSnapshot(runtimeCfg.Routing.UpstreamGovernance)
	source := "effective_runtime_config"
	if stored, ok, err := loadUpstreamGovernanceSnapshot(store); err != nil {
		return nil, err
	} else if ok {
		snapshot = stored
		source = upstreamGovernanceDocumentKey
	}
	result := map[string]any{
		"ok":           true,
		"document":     upstreamGovernanceSnapshotMap(snapshot),
		"source":       source,
		"generated_at": time.Now().UTC().Format(time.RFC3339),
	}
	if store != nil {
		if versions, err := store.ListVersions(runtimeconfig.VersionFilter{Scope: runtimeconfig.ScopeConfig, Path: upstreamGovernanceVersionPath, Limit: 1}); err == nil && len(versions) > 0 {
			version := versions[0]
			result["version"] = map[string]any{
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
	}
	return result, nil
}

func decodeUpstreamGovernanceDashboardPayload(input map[string]any) (config.UpstreamGovernanceConfig, error) {
	candidate := any(input)
	if raw, ok := input["document"]; ok {
		candidate = raw
	}
	raw, err := json.Marshal(candidate)
	if err != nil {
		return config.UpstreamGovernanceConfig{}, fmt.Errorf("marshal upstream governance payload: %w", err)
	}
	var snapshot config.UpstreamGovernanceConfig
	if err := json.Unmarshal(raw, &snapshot); err != nil {
		return config.UpstreamGovernanceConfig{}, fmt.Errorf("decode upstream governance payload: %w", err)
	}
	return normalizeUpstreamGovernanceSnapshot(snapshot), nil
}

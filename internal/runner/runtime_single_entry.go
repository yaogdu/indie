package runner

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"indie/internal/config"
	"indie/internal/runtimeconfig"
)

const (
	singleEntryRuntimeDocumentKey = "channels.single_entry"
	singleEntryRuntimeVersionPath = "runtime://channels.single_entry"
)

var (
	singleEntryRuntimeSettingKeys = []string{
		"channels.single_entry.enabled",
		"channels.single_entry.max_body_bytes",
		"channels.single_entry.protocol_routes.openai_compatible",
		"channels.single_entry.protocol_routes.claude_code",
		"channels.single_entry.protocol_routes.default",
		"channels.single_entry.provider_aliases",
		"channels.single_entry.model_aliases",
	}
	singleEntryRuntimeSettingSet = func() map[string]struct{} {
		out := make(map[string]struct{}, len(singleEntryRuntimeSettingKeys))
		for _, key := range singleEntryRuntimeSettingKeys {
			out[key] = struct{}{}
		}
		return out
	}()
)

type singleEntryRuntimeSnapshot struct {
	Enabled         bool              `json:"enabled"`
	MaxBodyBytes    int64             `json:"max_body_bytes"`
	ProtocolRoutes  map[string]string `json:"protocol_routes,omitempty"`
	ProviderAliases map[string]string `json:"provider_aliases,omitempty"`
	ModelAliases    map[string]string `json:"model_aliases,omitempty"`
}

func isSingleEntryRuntimeSetting(key string) bool {
	_, ok := singleEntryRuntimeSettingSet[strings.TrimSpace(key)]
	return ok
}

func singleEntryRuntimeSnapshotFromConfig(cfg config.Config) singleEntryRuntimeSnapshot {
	return normalizeSingleEntryRuntimeSnapshot(singleEntryRuntimeSnapshot{
		Enabled:         cfg.Channels.SingleEntry.Enabled,
		MaxBodyBytes:    cfg.Channels.SingleEntry.MaxBodyBytes,
		ProtocolRoutes:  cloneStringMap(cfg.Channels.SingleEntry.ProtocolRoutes),
		ProviderAliases: cloneStringMap(cfg.Channels.SingleEntry.ProviderAliases),
		ModelAliases:    cloneStringMap(cfg.Channels.SingleEntry.ModelAliases),
	})
}

func normalizeSingleEntryRuntimeSnapshot(snapshot singleEntryRuntimeSnapshot) singleEntryRuntimeSnapshot {
	out := singleEntryRuntimeSnapshot{
		Enabled:         snapshot.Enabled,
		MaxBodyBytes:    snapshot.MaxBodyBytes,
		ProtocolRoutes:  map[string]string{},
		ProviderAliases: cloneStringMap(snapshot.ProviderAliases),
		ModelAliases:    cloneStringMap(snapshot.ModelAliases),
	}
	for _, key := range []string{"openai_compatible", "claude_code", "default"} {
		out.ProtocolRoutes[key] = strings.TrimSpace(snapshot.ProtocolRoutes[key])
	}
	return out
}

func (snapshot singleEntryRuntimeSnapshot) apply(cfg config.Config) config.Config {
	normalized := normalizeSingleEntryRuntimeSnapshot(snapshot)
	cfg.Channels.SingleEntry.Enabled = normalized.Enabled
	cfg.Channels.SingleEntry.MaxBodyBytes = normalized.MaxBodyBytes
	cfg.Channels.SingleEntry.ProtocolRoutes = cloneStringMap(normalized.ProtocolRoutes)
	cfg.Channels.SingleEntry.ProviderAliases = cloneStringMap(normalized.ProviderAliases)
	cfg.Channels.SingleEntry.ModelAliases = cloneStringMap(normalized.ModelAliases)
	return cfg
}

func loadSingleEntryRuntimeSnapshot(store *runtimeconfig.Store) (singleEntryRuntimeSnapshot, bool, error) {
	if store == nil {
		return singleEntryRuntimeSnapshot{}, false, nil
	}
	doc, ok, err := store.GetDocument(singleEntryRuntimeDocumentKey)
	if err != nil || !ok {
		return singleEntryRuntimeSnapshot{}, ok, err
	}
	var snapshot singleEntryRuntimeSnapshot
	if err := json.Unmarshal([]byte(doc.Payload), &snapshot); err != nil {
		return singleEntryRuntimeSnapshot{}, false, fmt.Errorf("decode %s: %w", singleEntryRuntimeDocumentKey, err)
	}
	return normalizeSingleEntryRuntimeSnapshot(snapshot), true, nil
}

func saveSingleEntryRuntimeSnapshot(store *runtimeconfig.Store, snapshot singleEntryRuntimeSnapshot) error {
	if store == nil {
		return fmt.Errorf("runtime config store is not enabled")
	}
	payload, err := json.Marshal(normalizeSingleEntryRuntimeSnapshot(snapshot))
	if err != nil {
		return fmt.Errorf("marshal %s: %w", singleEntryRuntimeDocumentKey, err)
	}
	_, err = store.PutDocument(singleEntryRuntimeDocumentKey, string(payload))
	return err
}

func applyStoredSingleEntryRuntimeSnapshot(cfg config.Config, store *runtimeconfig.Store) (config.Config, bool, error) {
	snapshot, ok, err := loadSingleEntryRuntimeSnapshot(store)
	if err != nil || !ok {
		return cfg, ok, err
	}
	cfg = snapshot.apply(cfg)
	if err := cfg.Validate(); err != nil {
		return config.Config{}, false, err
	}
	return cfg, true, nil
}

func buildDashboardSettingsView(fileCfg, runtimeCfg config.Config) map[string]any {
	view := buildDashboardSettingsSnapshot(fileCfg)
	values, _ := view["values"].(map[string]any)
	if values == nil {
		values = map[string]any{}
		view["values"] = values
	}
	for _, key := range dbBackedRuntimeSettingKeys() {
		if value, ok := dashboardSettingValue(runtimeCfg, key); ok {
			values[key] = value
		}
	}
	runtimeSnapshot := buildDashboardSettingsSnapshot(runtimeCfg)
	if runtimeValues, ok := runtimeSnapshot["values"].(map[string]any); ok {
		view["runtime_values"] = runtimeValues
	}
	view["provider"] = "mixed_file_runtime_snapshot"
	view["runtime_provider"] = runtimeSnapshot["provider"]
	view["updated_at"] = time.Now().UTC().Format(time.RFC3339)
	return view
}

func singleEntryVersionPath(path string) bool {
	return strings.TrimSpace(path) == singleEntryRuntimeVersionPath
}

func singleEntryVersionChangedFields(changed []string) []string {
	out := make([]string, 0, len(changed))
	for _, key := range changed {
		if isSingleEntryRuntimeSetting(key) {
			out = append(out, key)
		}
	}
	sort.Strings(out)
	return out
}

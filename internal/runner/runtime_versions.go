package runner

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"indie/internal/config"
	"indie/internal/cost"
	"indie/internal/dashboard"
	"indie/internal/runtimeconfig"
	"indie/internal/semantic"
	"indie/internal/sse"
)

func writeTextAtomic(path string, raw []byte) error {
	if strings.TrimSpace(path) == "" {
		return fmt.Errorf("path is empty")
	}
	if len(raw) == 0 || raw[len(raw)-1] != '\n' {
		raw = append(raw, '\n')
	}
	tmp := fmt.Sprintf("%s.tmp.%d", path, time.Now().UnixNano())
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func normalizeVersionPath(path string) (string, error) {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return "", fmt.Errorf("path is empty")
	}
	if runtimeDocumentKeyForVersionPath(trimmed) != "" {
		return trimmed, nil
	}
	absPath, err := filepath.Abs(trimmed)
	if err != nil {
		return "", err
	}
	return filepath.Clean(absPath), nil
}

func versionSnapshot(store *runtimeconfig.Store, path string) (string, error) {
	if key := runtimeDocumentKeyForVersionPath(path); key != "" {
		doc, ok, err := store.GetDocument(key)
		if err != nil {
			return "", err
		}
		if !ok {
			return "", fmt.Errorf("runtime document %s not found", key)
		}
		return doc.Payload, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

func restoreVersionSnapshot(store *runtimeconfig.Store, path string, snapshot string) error {
	if key := runtimeDocumentKeyForVersionPath(path); key != "" {
		_, err := store.PutDocument(key, snapshot)
		return err
	}
	return writeTextAtomic(path, []byte(snapshot))
}

func recordRuntimeVersion(store *runtimeconfig.Store, scope, path, source, summary string, changed, applied, restart []string, rollbackOfID int64) (runtimeconfig.Version, error) {
	if store == nil {
		return runtimeconfig.Version{}, nil
	}
	normalizedPath, err := normalizeVersionPath(path)
	if err != nil {
		return runtimeconfig.Version{}, err
	}
	snapshot, err := versionSnapshot(store, normalizedPath)
	if err != nil {
		return runtimeconfig.Version{}, err
	}
	parentID := int64(0)
	if latest, err := store.ListVersions(runtimeconfig.VersionFilter{Scope: scope, Path: normalizedPath, Limit: 1}); err == nil && len(latest) > 0 {
		parentID = latest[0].ID
	}
	return store.RecordVersion(runtimeconfig.Version{
		Scope:               strings.TrimSpace(scope),
		Path:                normalizedPath,
		Source:              strings.TrimSpace(source),
		Summary:             strings.TrimSpace(summary),
		ChangedFields:       append([]string(nil), changed...),
		AppliedFields:       append([]string(nil), applied...),
		RestartFields:       append([]string(nil), restart...),
		Snapshot:            snapshot,
		ParentVersionID:     parentID,
		RollbackOfVersionID: rollbackOfID,
	})
}

func rollbackRuntimeVersion(
	store *runtimeconfig.Store,
	versionID int64,
	configPath string,
	state *runtimeState,
	dash *dashboard.Server,
	costEngine *cost.Engine,
	semanticEngine *semantic.Engine,
	sseEngine *sse.Engine,
	hostStatus *hostGuardStatusTracker,
	channelStatus *channelStatusTracker,
) (map[string]any, error) {
	if store == nil {
		return nil, fmt.Errorf("runtime config store is not enabled")
	}
	version, err := store.GetVersion(versionID)
	if err != nil {
		return nil, err
	}
	if err := restoreVersionSnapshot(store, version.Path, version.Snapshot); err != nil {
		return nil, err
	}
	result := map[string]any{
		"ok":                  true,
		"restored_version_id": version.ID,
		"scope":               version.Scope,
		"path":                version.Path,
	}
	if strings.TrimSpace(version.Scope) == runtimeconfig.ScopeConfig || strings.TrimSpace(version.Scope) == runtimeconfig.ScopePolicy {
		outcome, reloadErr := reloadRuntimeConfigFromPath("dashboard_rollback", configPath, store, state, dash, costEngine, semanticEngine, sseEngine, hostStatus, channelStatus)
		if reloadErr != nil {
			return nil, reloadErr
		}
		restored, err := recordRuntimeVersion(store, version.Scope, version.Path, "dashboard_rollback", fmt.Sprintf("rollback to version %d", version.ID), version.ChangedFields, nil, nil, version.ID)
		if err != nil {
			return nil, err
		}
		if restored.ID > 0 {
			result["active_version_id"] = restored.ID
		}
		if strings.TrimSpace(version.Scope) == runtimeconfig.ScopeConfig {
			applied, restart, unchanged := classifyDashboardSettingsChanges(version.ChangedFields, outcome)
			if restored.ID > 0 {
				switch strings.TrimSpace(version.Path) {
				case dashboardRuntimeVersionPath:
					if restored, err = store.UpdateVersionMetadata(restored.ID, dashboardRuntimeVersionChangedFields(applied), dashboardRuntimeVersionChangedFields(restart)); err != nil {
						return nil, err
					}
				case singleEntryRuntimeVersionPath:
					if restored, err = store.UpdateVersionMetadata(restored.ID, singleEntryVersionChangedFields(applied), singleEntryVersionChangedFields(restart)); err != nil {
						return nil, err
					}
				case upstreamGovernanceVersionPath:
					if restored, err = store.UpdateVersionMetadata(restored.ID, upstreamGovernanceChangedFields, nil); err != nil {
						return nil, err
					}
					applied = append([]string(nil), upstreamGovernanceChangedFields...)
					restart = nil
					unchanged = nil
				case transparentInterceptionVersionPath:
					if restored, err = store.UpdateVersionMetadata(restored.ID, transparentInterceptionChangedFields, nil); err != nil {
						return nil, err
					}
					applied = append([]string(nil), transparentInterceptionChangedFields...)
					restart = nil
					unchanged = nil
				default:
					if restored, err = store.UpdateVersionMetadata(restored.ID, fileVersionChangedFields(applied), fileVersionChangedFields(restart)); err != nil {
						return nil, err
					}
				}
				result["active_version_id"] = restored.ID
			}
			result["applied_runtime_fields"] = applied
			result["restart_required_fields"] = restart
			result["unchanged_fields"] = unchanged
			settingsSnapshot := buildDashboardSettingsSnapshot(outcome.Effective)
			if fileCfg, loadErr := config.Load(configPath); loadErr == nil {
				settingsSnapshot = buildDashboardSettingsView(fileCfg, outcome.Effective)
			}
			result["settings"] = settingsSnapshot
		} else if restored.ID > 0 {
			if restored, err = store.UpdateVersionMetadata(restored.ID, policyVersionChangedFields(version.Path), nil); err != nil {
				return nil, err
			}
			result["active_version_id"] = restored.ID
		}
	}
	return result, nil
}

func initRuntimeConfigStore(cfg config.Config) (*runtimeconfig.Store, func(), error) {
	store, err := runtimeconfig.OpenStore(cfg.SharedStateDriver(), cfg.SharedStateSQLitePath(), cfg.SharedStatePostgresDSN())
	if err != nil {
		return nil, nil, err
	}
	cleanup := func() {
		_ = store.Close()
	}
	return store, cleanup, nil
}

package runner

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"indie/internal/config"
	"indie/internal/runtimeconfig"
)

type RuntimeMigrationResult struct {
	ConfigPath     string
	SQLitePath     string
	Documents      []string
	StrippedFields []string
}

func MigrateRuntimeSettingsToDB(configPath string, stripYAML bool) (RuntimeMigrationResult, error) {
	if strings.TrimSpace(configPath) == "" {
		return RuntimeMigrationResult{}, fmt.Errorf("config path is empty")
	}
	absPath, err := filepath.Abs(configPath)
	if err != nil {
		return RuntimeMigrationResult{}, err
	}
	cfg, err := config.LoadUnvalidated(absPath)
	if err != nil {
		return RuntimeMigrationResult{}, err
	}
	store, err := runtimeconfig.NewStore(cfg.Audit.SQLitePath)
	if err != nil {
		return RuntimeMigrationResult{}, err
	}
	defer store.Close()
	if _, ok, err := loadRuntimeSettingsSnapshot(store); err != nil {
		return RuntimeMigrationResult{}, err
	} else if !ok {
		if err := saveRuntimeSettingsSnapshot(store, runtimeSettingsSnapshotFromConfig(cfg)); err != nil {
			return RuntimeMigrationResult{}, err
		}
	}
	if _, ok, err := loadSingleEntryRuntimeSnapshot(store); err != nil {
		return RuntimeMigrationResult{}, err
	} else if !ok {
		if err := saveSingleEntryRuntimeSnapshot(store, singleEntryRuntimeSnapshotFromConfig(cfg)); err != nil {
			return RuntimeMigrationResult{}, err
		}
	}
	result := RuntimeMigrationResult{
		ConfigPath: absPath,
		SQLitePath: cfg.Audit.SQLitePath,
		Documents: []string{
			dashboardRuntimeDocumentKey,
			singleEntryRuntimeDocumentKey,
		},
	}
	if !stripYAML {
		return result, nil
	}
	raw, err := os.ReadFile(absPath)
	if err != nil {
		return RuntimeMigrationResult{}, fmt.Errorf("read config: %w", err)
	}
	stripped, strippedFields, err := stripDBBackedRuntimeSettingsYAML(raw)
	if err != nil {
		return RuntimeMigrationResult{}, err
	}
	tmp := fmt.Sprintf("%s.runtime-migrate.%d", absPath, time.Now().UnixNano())
	if err := os.WriteFile(tmp, stripped, 0o600); err != nil {
		return RuntimeMigrationResult{}, fmt.Errorf("write temp config: %w", err)
	}
	defer func() {
		_ = os.Remove(tmp)
	}()
	if _, _, err := loadConfigWithRuntimeOverlay(tmp, cfg.Console.AccessToken, store); err != nil {
		return RuntimeMigrationResult{}, fmt.Errorf("validate stripped config with runtime db overlay: %w", err)
	}
	if err := os.Rename(tmp, absPath); err != nil {
		return RuntimeMigrationResult{}, fmt.Errorf("replace config: %w", err)
	}
	result.StrippedFields = strippedFields
	return result, nil
}

func stripDBBackedRuntimeSettingsYAML(raw []byte) ([]byte, []string, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, nil, fmt.Errorf("parse config yaml: %w", err)
	}
	if len(doc.Content) == 0 {
		return raw, nil, nil
	}
	removed := make([]string, 0, len(dbBackedRuntimeSettingKeys()))
	for _, path := range dbBackedRuntimeSettingKeys() {
		if removeYAMLPath(doc.Content[0], strings.Split(path, ".")) {
			removed = append(removed, path)
		}
	}
	sort.Strings(removed)
	out, err := yaml.Marshal(&doc)
	if err != nil {
		return nil, nil, fmt.Errorf("marshal stripped config yaml: %w", err)
	}
	if len(out) == 0 || out[len(out)-1] != '\n' {
		out = append(out, '\n')
	}
	return out, removed, nil
}

func removeYAMLPath(node *yaml.Node, parts []string) bool {
	if node == nil || node.Kind != yaml.MappingNode || len(parts) == 0 {
		return false
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		key := node.Content[i]
		if key == nil || key.Value != parts[0] {
			continue
		}
		if len(parts) == 1 {
			node.Content = append(node.Content[:i], node.Content[i+2:]...)
			return true
		}
		child := node.Content[i+1]
		if !removeYAMLPath(child, parts[1:]) {
			return false
		}
		if child != nil && child.Kind == yaml.MappingNode && len(child.Content) == 0 {
			node.Content = append(node.Content[:i], node.Content[i+2:]...)
		}
		return true
	}
	return false
}

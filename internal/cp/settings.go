package cp

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"indie/internal/config"
	"indie/internal/runtimeconfig"
)

type controlPlaneSettingField struct {
	Key         string   `json:"key"`
	Group       string   `json:"group"`
	Label       string   `json:"label"`
	Type        string   `json:"type"`
	Help        string   `json:"help,omitempty"`
	Reload      string   `json:"reload"`
	Placeholder string   `json:"placeholder,omitempty"`
	Options     []string `json:"options,omitempty"`
}

type controlPlaneReloadOutcome struct {
	Old       config.Config
	New       config.Config
	Effective config.Config
}

type controlPlaneConfigWriteResult struct {
	ConfigPath    string
	ChangedFields []string
}

var (
	controlPlaneRuntimeMutableSettings = []string{
		"deployment.cluster_id",
		"control_plane.access_token",
		"control_plane.stale_after_seconds",
		"control_plane.ingest_max_batch_records",
		"control_plane.publish_ack_timeout_seconds",
		"control_plane.policy_signing_key_path",
		"control_plane.policy_signing_kid",
		"enterprise.policy.public_keys_path",
	}
	controlPlaneRestartRequiredSettings = []string{
		"control_plane.listen",
		"control_plane.websocket_path",
		"control_plane.audit_ingest_path",
		"storage.shared_state.driver",
		"storage.shared_state.sqlite_path",
		"storage.shared_state.postgres_dsn",
	}
	controlPlaneRuntimeMutableSet  = makeKeySet(controlPlaneRuntimeMutableSettings)
	controlPlaneRestartRequiredSet = makeKeySet(controlPlaneRestartRequiredSettings)
)

func makeKeySet(items []string) map[string]struct{} {
	out := make(map[string]struct{}, len(items))
	for _, item := range items {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		out[item] = struct{}{}
	}
	return out
}

func controlPlaneSettingsFields() []controlPlaneSettingField {
	return []controlPlaneSettingField{
		{Key: "deployment.cluster_id", Group: "Identity", Label: "Cluster ID", Type: "string", Help: "Default cluster id used for overview filters and control-link registration.", Reload: "hot", Placeholder: "cluster-prod"},
		{Key: "control_plane.access_token", Group: "Identity", Label: "Access Token", Type: "password", Help: "Dashboard and API bearer token.", Reload: "hot"},
		{Key: "control_plane.stale_after_seconds", Group: "Runtime", Label: "Stale After (s)", Type: "int", Help: "Heartbeat age threshold before a node is marked stale.", Reload: "hot"},
		{Key: "control_plane.ingest_max_batch_records", Group: "Runtime", Label: "Audit Ingest Max Batch", Type: "int", Help: "Maximum records accepted in one audit ingest request.", Reload: "hot"},
		{Key: "control_plane.publish_ack_timeout_seconds", Group: "Runtime", Label: "Publish ACK Timeout (s)", Type: "int", Help: "How long policy deliveries can remain SENT before timing out.", Reload: "hot"},
		{Key: "control_plane.policy_signing_key_path", Group: "Policy", Label: "Signing Key Path", Type: "string", Help: "Path to the policy signing private key used by publish workflow.", Reload: "hot", Placeholder: "./control-plane-signing-key.json"},
		{Key: "control_plane.policy_signing_kid", Group: "Policy", Label: "Signing Key ID", Type: "string", Help: "KID embedded into published policy envelopes.", Reload: "hot", Placeholder: "control-plane-main"},
		{Key: "enterprise.policy.public_keys_path", Group: "Policy", Label: "Public Keys Path", Type: "string", Help: "Path to the public key bundle distributed to sidecars.", Reload: "hot", Placeholder: "./control-plane-public-keys.json"},
		{Key: "control_plane.listen", Group: "Listeners", Label: "Control Plane Listen", Type: "string", Help: "HTTP listen address for the control-plane server.", Reload: "restart", Placeholder: "127.0.0.1:17900"},
		{Key: "control_plane.websocket_path", Group: "Listeners", Label: "WebSocket Path", Type: "string", Help: "Control-link websocket path for sidecars.", Reload: "restart", Placeholder: "/ws/control"},
		{Key: "control_plane.audit_ingest_path", Group: "Listeners", Label: "Audit Ingest Path", Type: "string", Help: "Primary HTTP path used for sidecar audit ingest.", Reload: "restart", Placeholder: "/api/v1/audit/ingest"},
		{Key: "storage.shared_state.driver", Group: "Storage", Label: "Shared State Driver", Type: "select", Help: "Runtime/shared analytics backend for the control-plane.", Reload: "restart", Options: []string{"sqlite", "postgres"}},
		{Key: "storage.shared_state.sqlite_path", Group: "Storage", Label: "Shared State SQLite Path", Type: "string", Help: "SQLite file path used when driver=sqlite.", Reload: "restart", Placeholder: "./shared-state.db"},
		{Key: "storage.shared_state.postgres_dsn", Group: "Storage", Label: "Shared State Postgres DSN", Type: "password", Help: "PostgreSQL DSN used when driver=postgres.", Reload: "restart", Placeholder: "postgres://user:pass@host:5432/indie"},
	}
}

func controlPlaneSettingsSnapshot(cfg config.Config) map[string]any {
	values := map[string]any{}
	for _, field := range controlPlaneSettingsFields() {
		if value, ok := controlPlaneSettingValue(cfg, field.Key); ok {
			values[field.Key] = value
		}
	}
	return map[string]any{
		"values":           values,
		"fields":           controlPlaneSettingsFields(),
		"runtime_mutable":  append([]string(nil), controlPlaneRuntimeMutableSettings...),
		"restart_required": append([]string(nil), controlPlaneRestartRequiredSettings...),
		"updated_at":       time.Now().UTC().Format(time.RFC3339),
		"settings_version": 1,
		"provider":         "control_plane_runtime_snapshot",
	}
}

func controlPlaneSettingValue(cfg config.Config, key string) (any, bool) {
	switch strings.TrimSpace(key) {
	case "deployment.cluster_id":
		return cfg.Deployment.ClusterID, true
	case "control_plane.listen":
		return cfg.ControlPlane.Listen, true
	case "control_plane.access_token":
		return cfg.ControlPlane.AccessToken, true
	case "control_plane.websocket_path":
		return cfg.ControlPlane.WebSocketPath, true
	case "control_plane.audit_ingest_path":
		return cfg.ControlPlane.AuditIngestPath, true
	case "control_plane.stale_after_seconds":
		return cfg.ControlPlane.StaleAfterSeconds, true
	case "control_plane.ingest_max_batch_records":
		return cfg.ControlPlane.IngestMaxBatchRecords, true
	case "control_plane.publish_ack_timeout_seconds":
		return cfg.ControlPlane.PublishAckTimeoutSeconds, true
	case "control_plane.policy_signing_key_path":
		return cfg.ControlPlane.PolicySigningKeyPath, true
	case "control_plane.policy_signing_kid":
		return cfg.ControlPlane.PolicySigningKID, true
	case "enterprise.policy.public_keys_path":
		return cfg.Enterprise.Policy.PublicKeysPath, true
	case "storage.shared_state.driver":
		return cfg.SharedStateDriver(), true
	case "storage.shared_state.sqlite_path":
		return cfg.Storage.SharedState.SQLitePath, true
	case "storage.shared_state.postgres_dsn":
		return cfg.Storage.SharedState.PostgresDSN, true
	default:
		return nil, false
	}
}

func setControlPlaneSettingValue(cfg *config.Config, key string, value any) error {
	switch strings.TrimSpace(key) {
	case "deployment.cluster_id":
		v, err := castControlPlaneString(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Deployment.ClusterID = strings.TrimSpace(v)
	case "control_plane.listen":
		v, err := castControlPlaneString(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.ControlPlane.Listen = strings.TrimSpace(v)
	case "control_plane.access_token":
		v, err := castControlPlaneString(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.ControlPlane.AccessToken = strings.TrimSpace(v)
	case "control_plane.websocket_path":
		v, err := castControlPlaneString(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.ControlPlane.WebSocketPath = strings.TrimSpace(v)
	case "control_plane.audit_ingest_path":
		v, err := castControlPlaneString(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.ControlPlane.AuditIngestPath = strings.TrimSpace(v)
	case "control_plane.stale_after_seconds":
		v, err := castControlPlaneInt(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.ControlPlane.StaleAfterSeconds = v
	case "control_plane.ingest_max_batch_records":
		v, err := castControlPlaneInt(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.ControlPlane.IngestMaxBatchRecords = v
	case "control_plane.publish_ack_timeout_seconds":
		v, err := castControlPlaneInt(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.ControlPlane.PublishAckTimeoutSeconds = v
	case "control_plane.policy_signing_key_path":
		v, err := castControlPlaneString(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.ControlPlane.PolicySigningKeyPath = strings.TrimSpace(v)
	case "control_plane.policy_signing_kid":
		v, err := castControlPlaneString(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.ControlPlane.PolicySigningKID = strings.TrimSpace(v)
	case "enterprise.policy.public_keys_path":
		v, err := castControlPlaneString(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Enterprise.Policy.PublicKeysPath = strings.TrimSpace(v)
	case "storage.shared_state.driver":
		v, err := castControlPlaneString(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Storage.SharedState.Driver = strings.ToLower(strings.TrimSpace(v))
	case "storage.shared_state.sqlite_path":
		v, err := castControlPlaneString(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Storage.SharedState.SQLitePath = strings.TrimSpace(v)
	case "storage.shared_state.postgres_dsn":
		v, err := castControlPlaneString(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Storage.SharedState.PostgresDSN = strings.TrimSpace(v)
	default:
		return fmt.Errorf("unsupported settings key %q", key)
	}
	return nil
}

func flattenControlPlaneChanges(input map[string]any) map[string]any {
	out := make(map[string]any, len(input))
	var walk func(prefix string, current map[string]any)
	walk = func(prefix string, current map[string]any) {
		for key, value := range current {
			trimmed := strings.TrimSpace(key)
			if trimmed == "" {
				continue
			}
			full := trimmed
			if prefix != "" {
				full = prefix + "." + trimmed
			}
			if nested, ok := value.(map[string]any); ok {
				walk(full, nested)
				continue
			}
			out[full] = value
		}
	}
	walk("", input)
	return out
}

func loadControlPlaneConfigForWrite(path string) (config.Config, error) {
	cfg := config.Default()
	raw, err := os.ReadFile(path)
	if err != nil {
		return cfg, fmt.Errorf("read config: %w", err)
	}
	if err := yaml.Unmarshal(raw, &cfg); err != nil {
		return cfg, fmt.Errorf("parse config: %w", err)
	}
	return cfg, nil
}

func writeControlPlaneConfigAtomic(path string, cfg config.Config) error {
	raw, err := yaml.Marshal(&cfg)
	if err != nil {
		return fmt.Errorf("marshal config yaml: %w", err)
	}
	if len(raw) == 0 || raw[len(raw)-1] != '\n' {
		raw = append(raw, '\n')
	}
	tmp := fmt.Sprintf("%s.tmp.%d", path, time.Now().UnixNano())
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return fmt.Errorf("write temp config: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("replace config: %w", err)
	}
	return nil
}

func updateControlPlaneConfigFromDashboard(configPath string, changes map[string]any) (controlPlaneConfigWriteResult, error) {
	if strings.TrimSpace(configPath) == "" {
		return controlPlaneConfigWriteResult{}, fmt.Errorf("config path is empty")
	}
	absPath, err := filepath.Abs(configPath)
	if err != nil {
		return controlPlaneConfigWriteResult{}, err
	}
	cfg, err := loadControlPlaneConfigForWrite(absPath)
	if err != nil {
		return controlPlaneConfigWriteResult{}, err
	}
	flat := flattenControlPlaneChanges(changes)
	if len(flat) == 0 {
		return controlPlaneConfigWriteResult{}, fmt.Errorf("empty settings patch")
	}
	changed, err := applyControlPlaneSettingsPatch(&cfg, flat)
	if err != nil {
		return controlPlaneConfigWriteResult{}, err
	}
	if len(changed) == 0 {
		return controlPlaneConfigWriteResult{ConfigPath: absPath, ChangedFields: []string{}}, nil
	}
	if err := cfg.Validate(); err != nil {
		return controlPlaneConfigWriteResult{}, err
	}
	if err := writeControlPlaneConfigAtomic(absPath, cfg); err != nil {
		return controlPlaneConfigWriteResult{}, err
	}
	return controlPlaneConfigWriteResult{ConfigPath: absPath, ChangedFields: changed}, nil
}

func applyControlPlaneSettingsPatch(cfg *config.Config, changes map[string]any) ([]string, error) {
	normalized := make(map[string]any, len(changes))
	keys := make([]string, 0, len(changes))
	for key, value := range changes {
		trimmed := strings.TrimSpace(key)
		if trimmed == "" {
			continue
		}
		if _, ok := normalized[trimmed]; !ok {
			keys = append(keys, trimmed)
		}
		normalized[trimmed] = value
	}
	sort.Strings(keys)
	changed := make([]string, 0, len(keys))
	for _, key := range keys {
		value := normalized[key]
		oldValue, _ := controlPlaneSettingValue(*cfg, key)
		if err := setControlPlaneSettingValue(cfg, key, value); err != nil {
			return nil, err
		}
		newValue, _ := controlPlaneSettingValue(*cfg, key)
		if !reflect.DeepEqual(oldValue, newValue) {
			changed = append(changed, key)
		}
	}
	return changed, nil
}

func classifyControlPlaneSettingsChanges(changed []string, outcome controlPlaneReloadOutcome) (applied, restart, unchanged []string) {
	for _, key := range changed {
		oldValue, okOld := controlPlaneSettingValue(outcome.Old, key)
		newValue, okNew := controlPlaneSettingValue(outcome.New, key)
		effectiveValue, okEffective := controlPlaneSettingValue(outcome.Effective, key)
		if !okOld || !okNew || !okEffective {
			unchanged = append(unchanged, key)
			continue
		}
		if !reflect.DeepEqual(oldValue, effectiveValue) {
			applied = append(applied, key)
			continue
		}
		if !reflect.DeepEqual(oldValue, newValue) {
			restart = append(restart, key)
			continue
		}
		unchanged = append(unchanged, key)
	}
	sort.Strings(applied)
	sort.Strings(restart)
	sort.Strings(unchanged)
	return applied, restart, unchanged
}

func recordControlPlaneConfigVersion(store *runtimeconfig.Store, configPath, source, summary string, changed, applied, restart []string, rollbackOfID int64) (runtimeconfig.Version, error) {
	if store == nil {
		return runtimeconfig.Version{}, fmt.Errorf("runtime config store is not enabled")
	}
	storedPath, err := runtimeconfig.NormalizeVersionStoragePath(configPath, configPath)
	if err != nil {
		return runtimeconfig.Version{}, err
	}
	absPath, err := runtimeconfig.ResolveVersionPath(storedPath, configPath)
	if err != nil {
		return runtimeconfig.Version{}, err
	}
	raw, err := os.ReadFile(absPath)
	if err != nil {
		return runtimeconfig.Version{}, err
	}
	parentID := int64(0)
	if latest, err := store.LatestVersionByPaths(runtimeconfig.ScopeConfig, runtimeconfig.VersionPathCandidates(configPath, configPath)...); err == nil && latest.ID > 0 {
		parentID = latest.ID
	}
	recorded, err := store.RecordVersion(runtimeconfig.Version{
		Scope:               runtimeconfig.ScopeConfig,
		Path:                storedPath,
		Source:              strings.TrimSpace(source),
		Summary:             strings.TrimSpace(summary),
		ChangedFields:       append([]string(nil), changed...),
		AppliedFields:       append([]string(nil), applied...),
		RestartFields:       append([]string(nil), restart...),
		Snapshot:            string(raw),
		ParentVersionID:     parentID,
		RollbackOfVersionID: rollbackOfID,
	})
	if err != nil {
		return runtimeconfig.Version{}, err
	}
	return runtimeconfig.VersionWithDisplayPath(recorded, configPath), nil
}

func rollbackControlPlaneConfigVersion(store *runtimeconfig.Store, versionID int64, configPath string, server *Server) (map[string]any, error) {
	if store == nil {
		return nil, fmt.Errorf("runtime config store is not enabled")
	}
	version, err := store.GetVersion(versionID)
	if err != nil {
		return nil, err
	}
	resolvedPath, err := runtimeconfig.ResolveVersionPath(version.Path, configPath)
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(resolvedPath, []byte(version.Snapshot), 0o600); err != nil {
		return nil, err
	}
	newCfg, err := config.Load(resolvedPath)
	if err != nil {
		return nil, err
	}
	outcome := server.applyConfig(newCfg)
	restored, err := recordControlPlaneConfigVersion(store, configPath, "control_plane_settings_rollback", fmt.Sprintf("rollback to version %d", version.ID), version.ChangedFields, nil, nil, version.ID)
	if err != nil {
		return nil, err
	}
	applied, restart, unchanged := classifyControlPlaneSettingsChanges(version.ChangedFields, outcome)
	if restored.ID > 0 {
		if _, err := store.UpdateVersionMetadata(restored.ID, applied, restart); err != nil {
			return nil, err
		}
	}
	return map[string]any{
		"ok":                      true,
		"restored_version_id":     version.ID,
		"active_version_id":       restored.ID,
		"scope":                   version.Scope,
		"path":                    version.Path,
		"display_path":            runtimeconfig.DisplayVersionPath(version.Path, configPath),
		"applied_runtime_fields":  applied,
		"restart_required_fields": restart,
		"unchanged_fields":        unchanged,
		"settings":                controlPlaneSettingsSnapshot(outcome.Effective),
	}, nil
}

func castControlPlaneString(value any) (string, error) {
	switch typed := value.(type) {
	case string:
		return typed, nil
	case fmt.Stringer:
		return typed.String(), nil
	case nil:
		return "", nil
	default:
		return "", fmt.Errorf("expected string, got %T", value)
	}
}

func castControlPlaneInt(value any) (int, error) {
	switch typed := value.(type) {
	case int:
		return typed, nil
	case int32:
		return int(typed), nil
	case int64:
		return int(typed), nil
	case float64:
		return int(typed), nil
	case float32:
		return int(typed), nil
	case string:
		if strings.TrimSpace(typed) == "" {
			return 0, nil
		}
		v, err := strconv.Atoi(strings.TrimSpace(typed))
		if err != nil {
			return 0, err
		}
		return v, nil
	default:
		return 0, fmt.Errorf("expected int, got %T", value)
	}
}

func (s *Server) runtimeConfigSnapshot() config.Config {
	s.configMu.RLock()
	cfg := s.currentConfig
	s.configMu.RUnlock()
	return cfg
}

func (s *Server) currentClusterID() string {
	return strings.TrimSpace(s.runtimeConfigSnapshot().Deployment.ClusterID)
}

func (s *Server) currentAccessToken() string {
	return strings.TrimSpace(s.runtimeConfigSnapshot().ControlPlane.AccessToken)
}

func (s *Server) currentStaleAfter() time.Duration {
	return s.runtimeConfigSnapshot().ControlPlaneStaleAfter()
}

func (s *Server) currentPublishAckTimeout() time.Duration {
	return s.runtimeConfigSnapshot().ControlPlanePublishAckTimeout()
}

func (s *Server) currentIngestMaxBatchRecords() int {
	return s.runtimeConfigSnapshot().ControlPlane.IngestMaxBatchRecords
}

func (s *Server) currentSharedStateDriver() string {
	return s.runtimeConfigSnapshot().SharedStateDriver()
}

func (s *Server) currentWebSocketPath() string {
	return strings.TrimSpace(s.runtimeConfigSnapshot().ControlPlane.WebSocketPath)
}

func (s *Server) currentAuditIngestPath() string {
	return strings.TrimSpace(s.runtimeConfigSnapshot().ControlPlane.AuditIngestPath)
}

func (s *Server) currentPolicySigningConfig() (string, string, string) {
	cfg := s.runtimeConfigSnapshot()
	return strings.TrimSpace(cfg.ControlPlane.PolicySigningKeyPath), strings.TrimSpace(cfg.Enterprise.Policy.PublicKeysPath), strings.TrimSpace(cfg.ControlPlane.PolicySigningKID)
}

func (s *Server) applyConfig(newCfg config.Config) controlPlaneReloadOutcome {
	s.configMu.Lock()
	defer s.configMu.Unlock()
	oldCfg := s.currentConfig
	effectiveCfg := oldCfg
	for _, key := range controlPlaneRuntimeMutableSettings {
		value, ok := controlPlaneSettingValue(newCfg, key)
		if !ok {
			continue
		}
		_ = setControlPlaneSettingValue(&effectiveCfg, key, value)
	}
	s.currentConfig = effectiveCfg
	return controlPlaneReloadOutcome{Old: oldCfg, New: newCfg, Effective: effectiveCfg}
}

func (s *Server) auditIngestPathsForConfig(cfg config.Config) []string {
	paths := []string{cfg.ControlPlane.AuditIngestPath}
	derived := path.Join(path.Dir(cfg.ControlPlane.WebSocketPath), cfg.ControlPlane.AuditIngestPath)
	if derived != cfg.ControlPlane.AuditIngestPath {
		paths = append(paths, derived)
	}
	return paths
}

func deriveControlPlaneConfigFromOptions(opts Options) config.Config {
	cfg := opts.Config
	if reflect.DeepEqual(cfg, config.Config{}) {
		cfg = config.Default()
	}
	if strings.TrimSpace(opts.Listen) != "" {
		cfg.ControlPlane.Listen = strings.TrimSpace(opts.Listen)
	}
	if strings.TrimSpace(opts.AccessToken) != "" {
		cfg.ControlPlane.AccessToken = strings.TrimSpace(opts.AccessToken)
	}
	if strings.TrimSpace(opts.ClusterID) != "" {
		cfg.Deployment.ClusterID = strings.TrimSpace(opts.ClusterID)
	}
	if strings.TrimSpace(opts.SharedStateDriver) != "" {
		cfg.Storage.SharedState.Driver = strings.TrimSpace(opts.SharedStateDriver)
	}
	if opts.StaleAfter > 0 {
		cfg.ControlPlane.StaleAfterSeconds = int(opts.StaleAfter / time.Second)
	}
	if strings.TrimSpace(opts.WebSocketPath) != "" {
		cfg.ControlPlane.WebSocketPath = strings.TrimSpace(opts.WebSocketPath)
	}
	if strings.TrimSpace(opts.AuditIngestPath) != "" {
		cfg.ControlPlane.AuditIngestPath = strings.TrimSpace(opts.AuditIngestPath)
	}
	if opts.IngestMaxBatchRecords > 0 {
		cfg.ControlPlane.IngestMaxBatchRecords = opts.IngestMaxBatchRecords
	}
	if opts.PublishAckTimeout > 0 {
		cfg.ControlPlane.PublishAckTimeoutSeconds = int(opts.PublishAckTimeout / time.Second)
	}
	if strings.TrimSpace(opts.PolicySigningKeyPath) != "" {
		cfg.ControlPlane.PolicySigningKeyPath = strings.TrimSpace(opts.PolicySigningKeyPath)
	}
	if strings.TrimSpace(opts.PolicySigningKID) != "" {
		cfg.ControlPlane.PolicySigningKID = strings.TrimSpace(opts.PolicySigningKID)
	}
	if strings.TrimSpace(opts.PolicyPublicKeysPath) != "" {
		cfg.Enterprise.Policy.PublicKeysPath = strings.TrimSpace(opts.PolicyPublicKeysPath)
	}
	return cfg
}

type controlPlaneSettingsState struct {
	configPath    string
	configStore   *runtimeconfig.Store
	currentConfig config.Config
}

func newControlPlaneSettingsState(opts Options) controlPlaneSettingsState {
	return controlPlaneSettingsState{
		configPath:    strings.TrimSpace(opts.ConfigPath),
		configStore:   opts.ConfigStore,
		currentConfig: deriveControlPlaneConfigFromOptions(opts),
	}
}

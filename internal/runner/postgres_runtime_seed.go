package runner

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"indie/internal/config"
	"indie/internal/runtimeconfig"
)

func DefaultPostgresRuntimeSeedSQL() (string, error) {
	cfg := config.Default()
	// Cluster shared-state seed must keep L-HTTP enabled so seeded runtime docs do not invalidate worker configs.
	cfg.Channels.LHTTP.Enabled = true
	return PostgresRuntimeSeedSQLFromConfig(cfg)
}

func PostgresRuntimeSeedSQLFromConfig(cfg config.Config) (string, error) {
	return PostgresRuntimeSeedSQL(
		normalizeRuntimeSettingsSnapshot(runtimeSettingsSnapshotFromConfig(cfg)),
		normalizeSingleEntryRuntimeSnapshot(singleEntryRuntimeSnapshotFromConfig(cfg)),
		normalizeUpstreamGovernanceSnapshot(upstreamGovernanceSnapshotFromConfig(cfg)),
		defaultTransparentInterceptionSnapshot(),
	)
}

func PostgresRuntimeSeedSQL(dashboardSnapshot map[string]any, singleEntrySnapshot singleEntryRuntimeSnapshot, upstreamSnapshot config.UpstreamGovernanceConfig, transparentSnapshot transparentInterceptionRuntimeSnapshot) (string, error) {
	dashboardSnapshotJSON, err := marshalRuntimeJSON(normalizeRuntimeSettingsSnapshot(dashboardSnapshot))
	if err != nil {
		return "", err
	}
	singleEntrySnapshotJSON, err := marshalRuntimeJSON(normalizeSingleEntryRuntimeSnapshot(singleEntrySnapshot))
	if err != nil {
		return "", err
	}
	upstreamSnapshotJSON, err := marshalRuntimeJSON(normalizeUpstreamGovernanceSnapshot(upstreamSnapshot))
	if err != nil {
		return "", err
	}
	transparentSnapshotJSON, err := marshalRuntimeJSON(normalizeTransparentInterceptionSnapshot(transparentSnapshot))
	if err != nil {
		return "", err
	}
	dashboardChangedJSON, err := marshalRuntimeJSON(sortedStrings(dashboardRuntimeSettingKeys))
	if err != nil {
		return "", err
	}
	singleEntryChangedJSON, err := marshalRuntimeJSON(sortedStrings(singleEntryRuntimeSettingKeys))
	if err != nil {
		return "", err
	}
	upstreamChangedJSON, err := marshalRuntimeJSON(sortedStrings(upstreamGovernanceChangedFields))
	if err != nil {
		return "", err
	}
	transparentChangedJSON, err := marshalRuntimeJSON(sortedStrings(transparentInterceptionChangedFields))
	if err != nil {
		return "", err
	}

	items := []postgresRuntimeSeedItem{
		{
			DocumentKey: dashboardRuntimeDocumentKey,
			Scope:       runtimeconfig.ScopeConfig,
			Path:        dashboardRuntimeVersionPath,
			Summary:     "baseline dashboard.runtime_settings snapshot",
			PayloadJSON: dashboardSnapshotJSON,
			ChangedJSON: dashboardChangedJSON,
		},
		{
			DocumentKey: singleEntryRuntimeDocumentKey,
			Scope:       runtimeconfig.ScopeConfig,
			Path:        singleEntryRuntimeVersionPath,
			Summary:     "baseline channels.single_entry snapshot",
			PayloadJSON: singleEntrySnapshotJSON,
			ChangedJSON: singleEntryChangedJSON,
		},
		{
			DocumentKey: upstreamGovernanceDocumentKey,
			Scope:       runtimeconfig.ScopeConfig,
			Path:        upstreamGovernanceVersionPath,
			Summary:     "baseline routing.upstream_governance snapshot",
			PayloadJSON: upstreamSnapshotJSON,
			ChangedJSON: upstreamChangedJSON,
		},
		{
			DocumentKey: transparentInterceptionDocumentKey,
			Scope:       runtimeconfig.ScopeConfig,
			Path:        transparentInterceptionVersionPath,
			Summary:     "baseline onboarding.transparent_interception snapshot",
			PayloadJSON: transparentSnapshotJSON,
			ChangedJSON: transparentChangedJSON,
		},
	}

	var b strings.Builder
	b.WriteString("-- Baseline runtime document seed for Postgres shared-state bootstrap.\n")
	b.WriteString("-- Safe to apply repeatedly; inserts only when the target rows are missing.\n\n")
	for i, item := range items {
		if i > 0 {
			b.WriteString("\n")
		}
		fmt.Fprintf(&b, "INSERT INTO runtime_documents (key_name, updated_unix, payload_json)\nVALUES (%s, EXTRACT(EPOCH FROM NOW())::BIGINT, %s)\nON CONFLICT (key_name) DO NOTHING;\n\n",
			sqlQuoteLiteral(item.DocumentKey),
			sqlQuoteLiteral(item.PayloadJSON),
		)
		fmt.Fprintf(&b, "INSERT INTO config_versions (created_unix, scope, path, source, summary, changed_fields_json, applied_fields_json, restart_fields_json, snapshot_text, parent_version_id, rollback_of_version_id)\nSELECT EXTRACT(EPOCH FROM NOW())::BIGINT, %s, %s, %s, %s, %s, '[]', '[]', %s, 0, 0\nWHERE NOT EXISTS (\n    SELECT 1 FROM config_versions WHERE scope = %s AND path = %s\n);\n",
			sqlQuoteLiteral(item.Scope),
			sqlQuoteLiteral(item.Path),
			sqlQuoteLiteral(postgresBootstrapSource),
			sqlQuoteLiteral(item.Summary),
			sqlQuoteLiteral(item.ChangedJSON),
			sqlQuoteLiteral(item.PayloadJSON),
			sqlQuoteLiteral(item.Scope),
			sqlQuoteLiteral(item.Path),
		)
	}
	return b.String(), nil
}

type postgresRuntimeSeedItem struct {
	DocumentKey string
	Scope       string
	Path        string
	Summary     string
	PayloadJSON string
	ChangedJSON string
}

func sortedStrings(values []string) []string {
	out := append([]string(nil), values...)
	sort.Strings(out)
	return out
}

func marshalRuntimeJSON(value any) (string, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

package runner

import (
	"encoding/json"
	"fmt"
	"strings"

	"indie/internal/runtimeconfig"
)

const postgresBootstrapSource = "postgres_bootstrap_seed"

func DefaultPostgresPolicySeedSQL(policyYAML []byte) (string, error) {
	return PostgresPolicySeedSQL(policyYAML)
}

func PostgresPolicySeedSQL(policyYAML []byte) (string, error) {
	normalizedPolicy, err := normalizePolicyRuntimeSnapshot(string(policyYAML))
	if err != nil {
		return "", err
	}
	changedJSON, err := json.Marshal(policyVersionChangedFields(policyRuntimeVersionPath))
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString("-- Baseline policy seed for Postgres shared-state bootstrap.\n")
	b.WriteString("-- Safe to apply repeatedly; inserts only when the target rows are missing.\n\n")
	fmt.Fprintf(&b, "INSERT INTO runtime_documents (key_name, updated_unix, payload_json)\nVALUES (%s, EXTRACT(EPOCH FROM NOW())::BIGINT, %s)\nON CONFLICT (key_name) DO NOTHING;\n\n",
		sqlQuoteLiteral(policyRuntimeDocumentKey),
		sqlQuoteLiteral(normalizedPolicy),
	)
	fmt.Fprintf(&b, "INSERT INTO config_versions (created_unix, scope, path, source, summary, changed_fields_json, applied_fields_json, restart_fields_json, snapshot_text, parent_version_id, rollback_of_version_id)\nSELECT EXTRACT(EPOCH FROM NOW())::BIGINT, %s, %s, %s, %s, %s, '[]', '[]', %s, 0, 0\nWHERE NOT EXISTS (\n    SELECT 1 FROM config_versions WHERE scope = %s AND path = %s\n);\n",
		sqlQuoteLiteral(runtimeconfig.ScopePolicy),
		sqlQuoteLiteral(policyRuntimeVersionPath),
		sqlQuoteLiteral(postgresBootstrapSource),
		sqlQuoteLiteral("baseline policy.active snapshot"),
		sqlQuoteLiteral(string(changedJSON)),
		sqlQuoteLiteral(normalizedPolicy),
		sqlQuoteLiteral(runtimeconfig.ScopePolicy),
		sqlQuoteLiteral(policyRuntimeVersionPath),
	)
	return b.String(), nil
}

func sqlQuoteLiteral(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "''") + "'"
}

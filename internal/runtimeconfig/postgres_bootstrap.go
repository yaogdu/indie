package runtimeconfig

import (
	"fmt"
	"strings"
)

func schemaStatements(postgres bool) []string {
	stmts := make([]string, 0, 11)
	if !postgres {
		stmts = append(stmts,
			`PRAGMA journal_mode=WAL;`,
			`PRAGMA synchronous=NORMAL;`,
		)
	}
	stmts = append(stmts,
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS config_versions (
			id %s,
			created_unix BIGINT NOT NULL,
			scope TEXT NOT NULL,
			path TEXT NOT NULL,
			source TEXT NOT NULL,
			summary TEXT NOT NULL DEFAULT '',
			changed_fields_json TEXT NOT NULL DEFAULT '[]',
			applied_fields_json TEXT NOT NULL DEFAULT '[]',
			restart_fields_json TEXT NOT NULL DEFAULT '[]',
			snapshot_text TEXT NOT NULL,
			parent_version_id BIGINT NOT NULL DEFAULT 0,
			rollback_of_version_id BIGINT NOT NULL DEFAULT 0
		);`, serialPrimaryKey(postgres)),
		`CREATE INDEX IF NOT EXISTS idx_config_versions_scope_path_created ON config_versions(scope, path, created_unix DESC);`,
		`CREATE TABLE IF NOT EXISTS runtime_documents (
			key_name TEXT PRIMARY KEY,
			updated_unix BIGINT NOT NULL,
			payload_json TEXT NOT NULL DEFAULT '{}'
		);`,
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS policy_suggestions (
			id %s,
			created_unix BIGINT NOT NULL,
			updated_unix BIGINT NOT NULL,
			status TEXT NOT NULL,
			kind TEXT NOT NULL,
			title TEXT NOT NULL,
			summary TEXT NOT NULL DEFAULT '',
			evidence_type TEXT NOT NULL DEFAULT '',
			evidence_ref TEXT NOT NULL DEFAULT '',
			request_id TEXT NOT NULL DEFAULT '',
			record_id BIGINT NOT NULL DEFAULT 0,
			session_id TEXT NOT NULL DEFAULT '',
			repo TEXT NOT NULL DEFAULT '',
			protocol TEXT NOT NULL DEFAULT '',
			provider TEXT NOT NULL DEFAULT '',
			api_key TEXT NOT NULL DEFAULT '',
			channel TEXT NOT NULL DEFAULT '',
			action TEXT NOT NULL DEFAULT '',
			tool_name TEXT NOT NULL DEFAULT '',
			decision TEXT NOT NULL DEFAULT '',
			reason TEXT NOT NULL DEFAULT '',
			insert_before_rule_id TEXT NOT NULL DEFAULT '',
			base_policy_path TEXT NOT NULL DEFAULT '',
			draft_rule_yaml TEXT NOT NULL DEFAULT '',
			validation_ok INTEGER NOT NULL DEFAULT 0,
			validation_report TEXT NOT NULL DEFAULT '',
			test_ok INTEGER NOT NULL DEFAULT 0,
			test_report TEXT NOT NULL DEFAULT '',
			applied_version_id BIGINT NOT NULL DEFAULT 0,
			dismissed_reason TEXT NOT NULL DEFAULT '',
			review_note TEXT NOT NULL DEFAULT ''
		);`, serialPrimaryKey(postgres)),
		`CREATE INDEX IF NOT EXISTS idx_policy_suggestions_status_updated ON policy_suggestions(status, updated_unix DESC, id DESC);`,
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS console_users (
			id %s,
			created_unix BIGINT NOT NULL,
			updated_unix BIGINT NOT NULL,
			username TEXT NOT NULL UNIQUE,
			password_hash TEXT NOT NULL,
			role TEXT NOT NULL,
			force_password_change INTEGER NOT NULL DEFAULT 0,
			disabled INTEGER NOT NULL DEFAULT 0
		);`, serialPrimaryKey(postgres)),
		`CREATE INDEX IF NOT EXISTS idx_console_users_role_updated ON console_users(role, updated_unix DESC, id DESC);`,
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS console_user_sessions (
			id %s,
			created_unix BIGINT NOT NULL,
			updated_unix BIGINT NOT NULL,
			expires_unix BIGINT NOT NULL,
			user_id BIGINT NOT NULL,
			token_hash TEXT NOT NULL UNIQUE,
			remote_addr TEXT NOT NULL DEFAULT '',
			user_agent TEXT NOT NULL DEFAULT '',
			revoked INTEGER NOT NULL DEFAULT 0
		);`, serialPrimaryKey(postgres)),
		`CREATE INDEX IF NOT EXISTS idx_console_sessions_user_expires ON console_user_sessions(user_id, expires_unix DESC, id DESC);`,
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS console_credentials (
			id %s,
			created_unix BIGINT NOT NULL,
			updated_unix BIGINT NOT NULL,
			last_seen_unix BIGINT NOT NULL DEFAULT 0,
			owner_user_id BIGINT NOT NULL,
			label TEXT NOT NULL,
			kind TEXT NOT NULL,
			provider TEXT NOT NULL DEFAULT '',
			profile_id TEXT NOT NULL DEFAULT '',
			secret_hash TEXT NOT NULL UNIQUE,
			secret_preview TEXT NOT NULL DEFAULT '',
			enabled INTEGER NOT NULL DEFAULT 1
		);`, serialPrimaryKey(postgres)),
		`CREATE INDEX IF NOT EXISTS idx_console_credentials_owner_kind_updated ON console_credentials(owner_user_id, kind, updated_unix DESC, id DESC);`,
	)
	return stmts
}

func PostgresSchemaSQL() string {
	return strings.Join(schemaStatements(true), "\n\n") + "\n"
}

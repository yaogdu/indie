package runtimeconfig

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	_ "modernc.org/sqlite"
)

const (
	ScopeConfig = "config"
	ScopePolicy = "policy"

	SuggestionStatusPending   = "pending_review"
	SuggestionStatusValidated = "validated"
	SuggestionStatusTested    = "tested"
	SuggestionStatusApplied   = "applied"
	SuggestionStatusDismissed = "dismissed"
)

type Store struct {
	db       *sql.DB
	postgres bool
}

type Document struct {
	Key       string    `json:"key"`
	UpdatedAt time.Time `json:"updated_at"`
	Payload   string    `json:"payload"`
}

type Version struct {
	ID                  int64     `json:"id"`
	CreatedAt           time.Time `json:"created_at"`
	Scope               string    `json:"scope"`
	Path                string    `json:"path"`
	DisplayPath         string    `json:"display_path,omitempty"`
	Source              string    `json:"source"`
	Summary             string    `json:"summary,omitempty"`
	ChangedFields       []string  `json:"changed_fields,omitempty"`
	AppliedFields       []string  `json:"applied_fields,omitempty"`
	RestartFields       []string  `json:"restart_fields,omitempty"`
	ParentVersionID     int64     `json:"parent_version_id,omitempty"`
	RollbackOfVersionID int64     `json:"rollback_of_version_id,omitempty"`
	Snapshot            string    `json:"-"`
}

type VersionFilter struct {
	Scope string
	Path  string
	Limit int
}

type Suggestion struct {
	ID                 int64     `json:"id"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`
	Status             string    `json:"status"`
	Kind               string    `json:"kind"`
	Title              string    `json:"title"`
	Summary            string    `json:"summary,omitempty"`
	EvidenceType       string    `json:"evidence_type,omitempty"`
	EvidenceRef        string    `json:"evidence_ref,omitempty"`
	RequestID          string    `json:"request_id,omitempty"`
	RecordID           int64     `json:"record_id,omitempty"`
	SessionID          string    `json:"session_id,omitempty"`
	Repo               string    `json:"repo,omitempty"`
	Protocol           string    `json:"protocol,omitempty"`
	Provider           string    `json:"provider,omitempty"`
	APIKey             string    `json:"api_key,omitempty"`
	Channel            string    `json:"channel,omitempty"`
	Action             string    `json:"action,omitempty"`
	ToolName           string    `json:"tool_name,omitempty"`
	Decision           string    `json:"decision,omitempty"`
	Reason             string    `json:"reason,omitempty"`
	InsertBeforeRuleID string    `json:"insert_before_rule_id,omitempty"`
	BasePolicyPath     string    `json:"base_policy_path,omitempty"`
	DraftRuleYAML      string    `json:"draft_rule_yaml,omitempty"`
	ValidationOK       bool      `json:"validation_ok"`
	ValidationReport   string    `json:"validation_report,omitempty"`
	TestOK             bool      `json:"test_ok"`
	TestReport         string    `json:"test_report,omitempty"`
	AppliedVersionID   int64     `json:"applied_version_id,omitempty"`
	DismissedReason    string    `json:"dismissed_reason,omitempty"`
	ReviewNote         string    `json:"review_note,omitempty"`
}

type SuggestionFilter struct {
	Status string
	Limit  int
}

func NewStore(sqlitePath string) (*Store, error) {
	return OpenStore("sqlite", sqlitePath, "")
}

func OpenStore(driver, sqlitePath, postgresDSN string) (*Store, error) {
	driver = strings.ToLower(strings.TrimSpace(driver))
	switch driver {
	case "", "sqlite":
		if strings.TrimSpace(sqlitePath) == "" {
			return nil, errors.New("sqlite path is required")
		}
		if err := os.MkdirAll(filepath.Dir(sqlitePath), 0o755); err != nil {
			return nil, fmt.Errorf("create sqlite directory: %w", err)
		}
		db, err := sql.Open("sqlite", sqlitePath)
		if err != nil {
			return nil, fmt.Errorf("open sqlite: %w", err)
		}
		db.SetMaxOpenConns(1)
		if err := initSchema(db, false); err != nil {
			_ = db.Close()
			return nil, err
		}
		return &Store{db: db}, nil
	case "postgres":
		dsn := strings.TrimSpace(postgresDSN)
		if dsn == "" {
			return nil, errors.New("postgres dsn is required")
		}
		db, err := sql.Open("pgx", dsn)
		if err != nil {
			return nil, fmt.Errorf("open postgres: %w", err)
		}
		if err := initSchema(db, true); err != nil {
			_ = db.Close()
			return nil, err
		}
		return &Store{db: db, postgres: true}, nil
	default:
		return nil, fmt.Errorf("unsupported runtime config store driver %q", driver)
	}
}

func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

func (s *Store) bind(query string) string {
	return rebindSQL(query, s != nil && s.postgres)
}

func (s *Store) exec(query string, args ...any) (sql.Result, error) {
	if s == nil || s.db == nil {
		return nil, errors.New("store is not initialized")
	}
	return s.db.Exec(s.bind(query), args...)
}

func (s *Store) query(query string, args ...any) (*sql.Rows, error) {
	if s == nil || s.db == nil {
		return nil, errors.New("store is not initialized")
	}
	return s.db.Query(s.bind(query), args...)
}

func (s *Store) queryRow(query string, args ...any) *sql.Row {
	return s.db.QueryRow(s.bind(query), args...)
}

func (s *Store) GetDocument(key string) (Document, bool, error) {
	if s == nil || s.db == nil {
		return Document{}, false, errors.New("store is not initialized")
	}
	key = strings.TrimSpace(key)
	if key == "" {
		return Document{}, false, errors.New("document key is required")
	}
	row := s.queryRow(`SELECT key_name, updated_unix, payload_json FROM runtime_documents WHERE key_name = ?`, key)
	var item Document
	var updatedUnix int64
	if err := row.Scan(&item.Key, &updatedUnix, &item.Payload); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Document{}, false, nil
		}
		return Document{}, false, err
	}
	item.UpdatedAt = time.Unix(updatedUnix, 0).UTC()
	return item, true, nil
}

func (s *Store) PutDocument(key, payload string) (Document, error) {
	if s == nil || s.db == nil {
		return Document{}, errors.New("store is not initialized")
	}
	key = strings.TrimSpace(key)
	if key == "" {
		return Document{}, errors.New("document key is required")
	}
	now := time.Now().UTC().Unix()
	payload = strings.TrimSpace(payload)
	if payload == "" {
		payload = "{}"
	}
	if _, err := s.exec(`INSERT INTO runtime_documents (key_name, updated_unix, payload_json) VALUES (?, ?, ?) ON CONFLICT(key_name) DO UPDATE SET updated_unix = excluded.updated_unix, payload_json = excluded.payload_json`, key, now, payload); err != nil {
		return Document{}, err
	}
	return Document{
		Key:       key,
		UpdatedAt: time.Unix(now, 0).UTC(),
		Payload:   payload,
	}, nil
}

func (s *Store) RecordVersion(v Version) (Version, error) {
	if s == nil || s.db == nil {
		return Version{}, errors.New("store is not initialized")
	}
	v.Scope = strings.TrimSpace(v.Scope)
	v.Path = strings.TrimSpace(v.Path)
	v.Source = strings.TrimSpace(v.Source)
	if v.Scope == "" || v.Path == "" || v.Source == "" {
		return Version{}, errors.New("scope, path, and source are required")
	}
	if v.Snapshot == "" {
		return Version{}, errors.New("snapshot is required")
	}
	if latest, err := s.latestVersion(v.Scope, v.Path); err == nil && latest.ID > 0 && latest.Snapshot == v.Snapshot {
		return latest, nil
	}
	if v.CreatedAt.IsZero() {
		v.CreatedAt = time.Now().UTC()
	}
	changed := encodeStringSlice(v.ChangedFields)
	applied := encodeStringSlice(v.AppliedFields)
	restart := encodeStringSlice(v.RestartFields)
	if s.postgres {
		if err := s.queryRow(`
INSERT INTO config_versions (
	created_unix, scope, path, source, summary, changed_fields_json, applied_fields_json, restart_fields_json, snapshot_text, parent_version_id, rollback_of_version_id
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
RETURNING id`,
			v.CreatedAt.Unix(),
			v.Scope,
			v.Path,
			v.Source,
			strings.TrimSpace(v.Summary),
			changed,
			applied,
			restart,
			v.Snapshot,
			v.ParentVersionID,
			v.RollbackOfVersionID,
		).Scan(&v.ID); err != nil {
			return Version{}, err
		}
		return v, nil
	}
	res, err := s.exec(`
INSERT INTO config_versions (
	created_unix, scope, path, source, summary, changed_fields_json, applied_fields_json, restart_fields_json, snapshot_text, parent_version_id, rollback_of_version_id
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		v.CreatedAt.Unix(),
		v.Scope,
		v.Path,
		v.Source,
		strings.TrimSpace(v.Summary),
		changed,
		applied,
		restart,
		v.Snapshot,
		v.ParentVersionID,
		v.RollbackOfVersionID,
	)
	if err != nil {
		return Version{}, err
	}
	if id, err := res.LastInsertId(); err == nil {
		v.ID = id
	}
	return v, nil
}

func (s *Store) ListVersions(filter VersionFilter) ([]Version, error) {
	if s == nil || s.db == nil {
		return nil, errors.New("store is not initialized")
	}
	limit := filter.Limit
	if limit <= 0 || limit > 1000 {
		limit = 100
	}
	query := `SELECT id, created_unix, scope, path, source, summary, changed_fields_json, applied_fields_json, restart_fields_json, snapshot_text, parent_version_id, rollback_of_version_id FROM config_versions`
	args := make([]any, 0, 3)
	clauses := make([]string, 0, 2)
	if scope := strings.TrimSpace(filter.Scope); scope != "" {
		clauses = append(clauses, "scope = ?")
		args = append(args, scope)
	}
	if path := strings.TrimSpace(filter.Path); path != "" {
		clauses = append(clauses, "path = ?")
		args = append(args, path)
	}
	if len(clauses) > 0 {
		query += " WHERE " + strings.Join(clauses, " AND ")
	}
	query += " ORDER BY id DESC LIMIT ?"
	args = append(args, limit)
	rows, err := s.query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Version, 0, limit)
	for rows.Next() {
		item, err := scanVersion(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *Store) GetVersion(id int64) (Version, error) {
	if s == nil || s.db == nil {
		return Version{}, errors.New("store is not initialized")
	}
	row := s.queryRow(`SELECT id, created_unix, scope, path, source, summary, changed_fields_json, applied_fields_json, restart_fields_json, snapshot_text, parent_version_id, rollback_of_version_id FROM config_versions WHERE id = ?`, id)
	return scanVersion(row)
}

func (s *Store) UpdateVersionMetadata(id int64, applied, restart []string) (Version, error) {
	if s == nil || s.db == nil {
		return Version{}, errors.New("store is not initialized")
	}
	if id <= 0 {
		return Version{}, errors.New("version id is required")
	}
	_, err := s.exec(`
UPDATE config_versions
SET applied_fields_json = ?, restart_fields_json = ?
WHERE id = ?`, encodeStringSlice(applied), encodeStringSlice(restart), id)
	if err != nil {
		return Version{}, err
	}
	return s.GetVersion(id)
}

func (s *Store) CreateSuggestion(item Suggestion) (Suggestion, error) {
	if s == nil || s.db == nil {
		return Suggestion{}, errors.New("store is not initialized")
	}
	if item.CreatedAt.IsZero() {
		item.CreatedAt = time.Now().UTC()
	}
	if item.UpdatedAt.IsZero() {
		item.UpdatedAt = item.CreatedAt
	}
	if strings.TrimSpace(item.Status) == "" {
		item.Status = SuggestionStatusPending
	}
	if strings.TrimSpace(item.Kind) == "" {
		item.Kind = "guardrail"
	}
	if strings.TrimSpace(item.Title) == "" {
		item.Title = "Untitled policy suggestion"
	}
	args := []any{
		item.CreatedAt.Unix(),
		item.UpdatedAt.Unix(),
		strings.TrimSpace(item.Status),
		strings.TrimSpace(item.Kind),
		strings.TrimSpace(item.Title),
		strings.TrimSpace(item.Summary),
		strings.TrimSpace(item.EvidenceType),
		strings.TrimSpace(item.EvidenceRef),
		strings.TrimSpace(item.RequestID),
		item.RecordID,
		strings.TrimSpace(item.SessionID),
		strings.TrimSpace(item.Repo),
		strings.TrimSpace(item.Protocol),
		strings.TrimSpace(item.Provider),
		strings.TrimSpace(item.APIKey),
		strings.TrimSpace(item.Channel),
		strings.TrimSpace(item.Action),
		strings.TrimSpace(item.ToolName),
		strings.TrimSpace(item.Decision),
		strings.TrimSpace(item.Reason),
		strings.TrimSpace(item.InsertBeforeRuleID),
		strings.TrimSpace(item.BasePolicyPath),
		item.DraftRuleYAML,
		boolInt(item.ValidationOK),
		item.ValidationReport,
		boolInt(item.TestOK),
		item.TestReport,
		item.AppliedVersionID,
		strings.TrimSpace(item.DismissedReason),
		strings.TrimSpace(item.ReviewNote),
	}
	if s.postgres {
		if err := s.queryRow(`
INSERT INTO policy_suggestions (
	created_unix, updated_unix, status, kind, title, summary, evidence_type, evidence_ref, request_id, record_id, session_id, repo, protocol, provider, api_key, channel, action, tool_name, decision, reason, insert_before_rule_id, base_policy_path, draft_rule_yaml, validation_ok, validation_report, test_ok, test_report, applied_version_id, dismissed_reason, review_note
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
RETURNING id`, args...).Scan(&item.ID); err != nil {
			return Suggestion{}, err
		}
		return item, nil
	}
	res, err := s.exec(`
INSERT INTO policy_suggestions (
	created_unix, updated_unix, status, kind, title, summary, evidence_type, evidence_ref, request_id, record_id, session_id, repo, protocol, provider, api_key, channel, action, tool_name, decision, reason, insert_before_rule_id, base_policy_path, draft_rule_yaml, validation_ok, validation_report, test_ok, test_report, applied_version_id, dismissed_reason, review_note
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, args...)
	if err != nil {
		return Suggestion{}, err
	}
	if id, err := res.LastInsertId(); err == nil {
		item.ID = id
	}
	return item, nil
}

func (s *Store) ListSuggestions(filter SuggestionFilter) ([]Suggestion, error) {
	if s == nil || s.db == nil {
		return nil, errors.New("store is not initialized")
	}
	limit := filter.Limit
	if limit <= 0 || limit > 1000 {
		limit = 100
	}
	query := `SELECT id, created_unix, updated_unix, status, kind, title, summary, evidence_type, evidence_ref, request_id, record_id, session_id, repo, protocol, provider, api_key, channel, action, tool_name, decision, reason, insert_before_rule_id, base_policy_path, draft_rule_yaml, validation_ok, validation_report, test_ok, test_report, applied_version_id, dismissed_reason, review_note FROM policy_suggestions`
	args := make([]any, 0, 2)
	if status := strings.TrimSpace(filter.Status); status != "" {
		query += ` WHERE status = ?`
		args = append(args, status)
	}
	query += ` ORDER BY updated_unix DESC, id DESC LIMIT ?`
	args = append(args, limit)
	rows, err := s.query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Suggestion, 0, limit)
	for rows.Next() {
		item, err := scanSuggestion(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *Store) GetSuggestion(id int64) (Suggestion, error) {
	if s == nil || s.db == nil {
		return Suggestion{}, errors.New("store is not initialized")
	}
	row := s.queryRow(`SELECT id, created_unix, updated_unix, status, kind, title, summary, evidence_type, evidence_ref, request_id, record_id, session_id, repo, protocol, provider, api_key, channel, action, tool_name, decision, reason, insert_before_rule_id, base_policy_path, draft_rule_yaml, validation_ok, validation_report, test_ok, test_report, applied_version_id, dismissed_reason, review_note FROM policy_suggestions WHERE id = ?`, id)
	return scanSuggestion(row)
}

func (s *Store) UpdateSuggestion(item Suggestion) (Suggestion, error) {
	if s == nil || s.db == nil {
		return Suggestion{}, errors.New("store is not initialized")
	}
	if item.ID <= 0 {
		return Suggestion{}, errors.New("suggestion id is required")
	}
	item.UpdatedAt = time.Now().UTC()
	_, err := s.exec(`
UPDATE policy_suggestions
SET updated_unix = ?, status = ?, kind = ?, title = ?, summary = ?, evidence_type = ?, evidence_ref = ?, request_id = ?, record_id = ?, session_id = ?, repo = ?, protocol = ?, provider = ?, api_key = ?, channel = ?, action = ?, tool_name = ?, decision = ?, reason = ?, insert_before_rule_id = ?, base_policy_path = ?, draft_rule_yaml = ?, validation_ok = ?, validation_report = ?, test_ok = ?, test_report = ?, applied_version_id = ?, dismissed_reason = ?, review_note = ?
WHERE id = ?`,
		item.UpdatedAt.Unix(),
		strings.TrimSpace(item.Status),
		strings.TrimSpace(item.Kind),
		strings.TrimSpace(item.Title),
		strings.TrimSpace(item.Summary),
		strings.TrimSpace(item.EvidenceType),
		strings.TrimSpace(item.EvidenceRef),
		strings.TrimSpace(item.RequestID),
		item.RecordID,
		strings.TrimSpace(item.SessionID),
		strings.TrimSpace(item.Repo),
		strings.TrimSpace(item.Protocol),
		strings.TrimSpace(item.Provider),
		strings.TrimSpace(item.APIKey),
		strings.TrimSpace(item.Channel),
		strings.TrimSpace(item.Action),
		strings.TrimSpace(item.ToolName),
		strings.TrimSpace(item.Decision),
		strings.TrimSpace(item.Reason),
		strings.TrimSpace(item.InsertBeforeRuleID),
		strings.TrimSpace(item.BasePolicyPath),
		item.DraftRuleYAML,
		boolInt(item.ValidationOK),
		item.ValidationReport,
		boolInt(item.TestOK),
		item.TestReport,
		item.AppliedVersionID,
		strings.TrimSpace(item.DismissedReason),
		strings.TrimSpace(item.ReviewNote),
		item.ID,
	)
	if err != nil {
		return Suggestion{}, err
	}
	return item, nil
}

func (s *Store) latestVersion(scope, path string) (Version, error) {
	row := s.queryRow(`SELECT id, created_unix, scope, path, source, summary, changed_fields_json, applied_fields_json, restart_fields_json, snapshot_text, parent_version_id, rollback_of_version_id FROM config_versions WHERE scope = ? AND path = ? ORDER BY id DESC LIMIT 1`, scope, path)
	item, err := scanVersion(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Version{}, nil
		}
		return Version{}, err
	}
	return item, nil
}

func initSchema(db *sql.DB, postgres bool) error {
	for _, stmt := range schemaStatements(postgres) {
		if _, err := db.Exec(rebindSQL(stmt, postgres)); err != nil {
			return fmt.Errorf("init runtime config schema: %w", err)
		}
	}
	return nil
}

func serialPrimaryKey(postgres bool) string {
	if postgres {
		return "BIGSERIAL PRIMARY KEY"
	}
	return "INTEGER PRIMARY KEY AUTOINCREMENT"
}

func rebindSQL(query string, postgres bool) string {
	if !postgres {
		return query
	}
	var b strings.Builder
	b.Grow(len(query) + 16)
	index := 1
	for i := 0; i < len(query); i++ {
		if query[i] != '?' {
			b.WriteByte(query[i])
			continue
		}
		b.WriteString(fmt.Sprintf("$%d", index))
		index++
	}
	return b.String()
}

type versionScanner interface {
	Scan(dest ...any) error
}

func scanVersion(scanner versionScanner) (Version, error) {
	var createdUnix int64
	var changedJSON, appliedJSON, restartJSON string
	var item Version
	if err := scanner.Scan(
		&item.ID,
		&createdUnix,
		&item.Scope,
		&item.Path,
		&item.Source,
		&item.Summary,
		&changedJSON,
		&appliedJSON,
		&restartJSON,
		&item.Snapshot,
		&item.ParentVersionID,
		&item.RollbackOfVersionID,
	); err != nil {
		return Version{}, err
	}
	item.CreatedAt = time.Unix(createdUnix, 0).UTC()
	item.ChangedFields = decodeStringSlice(changedJSON)
	item.AppliedFields = decodeStringSlice(appliedJSON)
	item.RestartFields = decodeStringSlice(restartJSON)
	return item, nil
}

func scanSuggestion(scanner versionScanner) (Suggestion, error) {
	var createdUnix, updatedUnix int64
	var validationOK, testOK int
	var item Suggestion
	if err := scanner.Scan(
		&item.ID,
		&createdUnix,
		&updatedUnix,
		&item.Status,
		&item.Kind,
		&item.Title,
		&item.Summary,
		&item.EvidenceType,
		&item.EvidenceRef,
		&item.RequestID,
		&item.RecordID,
		&item.SessionID,
		&item.Repo,
		&item.Protocol,
		&item.Provider,
		&item.APIKey,
		&item.Channel,
		&item.Action,
		&item.ToolName,
		&item.Decision,
		&item.Reason,
		&item.InsertBeforeRuleID,
		&item.BasePolicyPath,
		&item.DraftRuleYAML,
		&validationOK,
		&item.ValidationReport,
		&testOK,
		&item.TestReport,
		&item.AppliedVersionID,
		&item.DismissedReason,
		&item.ReviewNote,
	); err != nil {
		return Suggestion{}, err
	}
	item.CreatedAt = time.Unix(createdUnix, 0).UTC()
	item.UpdatedAt = time.Unix(updatedUnix, 0).UTC()
	item.ValidationOK = validationOK > 0
	item.TestOK = testOK > 0
	return item, nil
}

func encodeStringSlice(values []string) string {
	if len(values) == 0 {
		return "[]"
	}
	data, err := json.Marshal(values)
	if err != nil {
		return "[]"
	}
	return string(data)
}

func decodeStringSlice(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	var out []string
	if err := json.Unmarshal([]byte(raw), &out); err == nil {
		return out
	}
	return nil
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

package cp

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	_ "modernc.org/sqlite"

	"indie/internal/policy"
)

type PolicyDraft struct {
	DraftID        string                `json:"draft_id"`
	YAML           string                `json:"yaml_content"`
	PolicyHash     string                `json:"policy_hash"`
	ValidateReport policy.ValidateReport `json:"validate_report"`
	TestReport     policy.TestReport     `json:"test_report"`
	UpdatedAt      time.Time             `json:"updated_at"`
}

type PolicyVersion struct {
	Version        string                `json:"version"`
	Sequence       int64                 `json:"sequence"`
	DraftID        string                `json:"draft_id,omitempty"`
	JTI            string                `json:"jti"`
	PolicyHash     string                `json:"policy_hash"`
	Signature      string                `json:"signature,omitempty"`
	YAML           string                `json:"yaml_content"`
	PublishedAt    time.Time             `json:"published_at"`
	ValidateReport policy.ValidateReport `json:"validate_report"`
	TestReport     policy.TestReport     `json:"test_report"`
	Metadata       map[string]string     `json:"metadata,omitempty"`
}

type PublishDelivery struct {
	Version   string    `json:"version"`
	Sequence  int64     `json:"sequence"`
	JTI       string    `json:"jti,omitempty"`
	NodeID    string    `json:"node_id"`
	SessionID string    `json:"session_id,omitempty"`
	Status    string    `json:"status"`
	Reason    string    `json:"reason,omitempty"`
	SentAt    time.Time `json:"sent_at,omitempty"`
	AckedAt   time.Time `json:"acked_at,omitempty"`
	UpdatedAt time.Time `json:"updated_at"`
}

type AuditIngestStatus struct {
	LastSuccessAt time.Time `json:"last_success_at,omitempty"`
	LastFailureAt time.Time `json:"last_failure_at,omitempty"`
	LastError     string    `json:"last_error,omitempty"`
	LastBatchSize int       `json:"last_batch_size,omitempty"`
	LastAcked     int       `json:"last_acked,omitempty"`
	UpdatedAt     time.Time `json:"updated_at,omitempty"`
}

type RuntimeStore interface {
	SaveDraft(draft PolicyDraft) (PolicyDraft, error)
	GetDraft(draftID string) (PolicyDraft, bool, error)
	ListDrafts(limit int) ([]PolicyDraft, error)
	SavePolicyVersion(version PolicyVersion) (PolicyVersion, error)
	GetPolicyVersion(version string) (PolicyVersion, bool, error)
	FindPolicyVersionBySequence(sequence int64) (PolicyVersion, bool, error)
	FindPolicyVersionByJTI(jti string) (PolicyVersion, bool, error)
	ListPolicyVersions(limit int) ([]PolicyVersion, error)
	SavePublishDelivery(delivery PublishDelivery) (PublishDelivery, error)
	ListPublishDeliveries(version string, limit int) ([]PublishDelivery, error)
	MarkAuditHashAccepted(eventHash, eventUUID, nodeID string, acceptedAt time.Time) (bool, error)
	SetAuditIngestStatus(status AuditIngestStatus) error
	GetAuditIngestStatus() (AuditIngestStatus, bool, error)
}

type memoryRuntimeStore struct {
	mu sync.RWMutex

	drafts         map[string]PolicyDraft
	versions       map[string]PolicyVersion
	deliveryByNode map[string]PublishDelivery
	auditHashes    map[string]struct{}
	auditIngest    AuditIngestStatus
	hasAuditIngest bool
}

func NewMemoryRuntimeStore() RuntimeStore {
	return &memoryRuntimeStore{
		drafts:         make(map[string]PolicyDraft, 4),
		versions:       make(map[string]PolicyVersion, 8),
		deliveryByNode: make(map[string]PublishDelivery, 16),
		auditHashes:    make(map[string]struct{}, 64),
	}
}

func (s *memoryRuntimeStore) SaveDraft(draft PolicyDraft) (PolicyDraft, error) {
	draft = normalizePolicyDraft(draft)
	if draft.DraftID == "" {
		return PolicyDraft{}, errors.New("policy draft id is required")
	}
	s.mu.Lock()
	s.drafts[draft.DraftID] = draft
	s.mu.Unlock()
	return clonePolicyDraft(draft), nil
}

func (s *memoryRuntimeStore) GetDraft(draftID string) (PolicyDraft, bool, error) {
	draftID = strings.TrimSpace(draftID)
	s.mu.RLock()
	draft, ok := s.drafts[draftID]
	s.mu.RUnlock()
	if !ok {
		return PolicyDraft{}, false, nil
	}
	return clonePolicyDraft(draft), true, nil
}

func (s *memoryRuntimeStore) ListDrafts(limit int) ([]PolicyDraft, error) {
	if limit <= 0 || limit > 1000 {
		limit = 100
	}
	s.mu.RLock()
	items := make([]PolicyDraft, 0, len(s.drafts))
	for _, item := range s.drafts {
		items = append(items, clonePolicyDraft(item))
	}
	s.mu.RUnlock()
	sort.Slice(items, func(i, j int) bool {
		if items[i].UpdatedAt.Equal(items[j].UpdatedAt) {
			return items[i].DraftID < items[j].DraftID
		}
		return items[i].UpdatedAt.After(items[j].UpdatedAt)
	})
	if len(items) > limit {
		items = items[:limit]
	}
	return items, nil
}

func (s *memoryRuntimeStore) SavePolicyVersion(version PolicyVersion) (PolicyVersion, error) {
	version = normalizePolicyVersion(version)
	if version.Version == "" {
		return PolicyVersion{}, errors.New("policy version is required")
	}
	if version.Sequence <= 0 {
		return PolicyVersion{}, errors.New("policy version sequence must be > 0")
	}
	s.mu.Lock()
	s.versions[version.Version] = version
	s.mu.Unlock()
	return clonePolicyVersion(version), nil
}

func (s *memoryRuntimeStore) GetPolicyVersion(version string) (PolicyVersion, bool, error) {
	version = strings.TrimSpace(version)
	s.mu.RLock()
	item, ok := s.versions[version]
	s.mu.RUnlock()
	if !ok {
		return PolicyVersion{}, false, nil
	}
	return clonePolicyVersion(item), true, nil
}

func (s *memoryRuntimeStore) FindPolicyVersionBySequence(sequence int64) (PolicyVersion, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, item := range s.versions {
		if item.Sequence == sequence {
			return clonePolicyVersion(item), true, nil
		}
	}
	return PolicyVersion{}, false, nil
}

func (s *memoryRuntimeStore) FindPolicyVersionByJTI(jti string) (PolicyVersion, bool, error) {
	jti = strings.TrimSpace(jti)
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, item := range s.versions {
		if item.JTI == jti {
			return clonePolicyVersion(item), true, nil
		}
	}
	return PolicyVersion{}, false, nil
}

func (s *memoryRuntimeStore) ListPolicyVersions(limit int) ([]PolicyVersion, error) {
	if limit <= 0 || limit > 1000 {
		limit = 100
	}
	s.mu.RLock()
	items := make([]PolicyVersion, 0, len(s.versions))
	for _, item := range s.versions {
		items = append(items, clonePolicyVersion(item))
	}
	s.mu.RUnlock()
	sort.Slice(items, func(i, j int) bool {
		if items[i].Sequence == items[j].Sequence {
			return items[i].Version > items[j].Version
		}
		return items[i].Sequence > items[j].Sequence
	})
	if len(items) > limit {
		items = items[:limit]
	}
	return items, nil
}

func (s *memoryRuntimeStore) SavePublishDelivery(delivery PublishDelivery) (PublishDelivery, error) {
	delivery = normalizePublishDelivery(delivery)
	if delivery.Version == "" {
		return PublishDelivery{}, errors.New("publish delivery version is required")
	}
	if delivery.NodeID == "" {
		return PublishDelivery{}, errors.New("publish delivery node_id is required")
	}
	key := delivery.Version + "\x00" + delivery.NodeID
	s.mu.Lock()
	s.deliveryByNode[key] = delivery
	s.mu.Unlock()
	return clonePublishDelivery(delivery), nil
}

func (s *memoryRuntimeStore) ListPublishDeliveries(version string, limit int) ([]PublishDelivery, error) {
	if limit <= 0 || limit > 1000 {
		limit = 100
	}
	version = strings.TrimSpace(version)
	s.mu.RLock()
	items := make([]PublishDelivery, 0, len(s.deliveryByNode))
	for _, item := range s.deliveryByNode {
		if version != "" && item.Version != version {
			continue
		}
		items = append(items, clonePublishDelivery(item))
	}
	s.mu.RUnlock()
	sort.Slice(items, func(i, j int) bool {
		if items[i].UpdatedAt.Equal(items[j].UpdatedAt) {
			if items[i].Version == items[j].Version {
				return items[i].NodeID < items[j].NodeID
			}
			return items[i].Version > items[j].Version
		}
		return items[i].UpdatedAt.After(items[j].UpdatedAt)
	})
	if len(items) > limit {
		items = items[:limit]
	}
	return items, nil
}

func (s *memoryRuntimeStore) MarkAuditHashAccepted(eventHash, _ string, _ string, acceptedAt time.Time) (bool, error) {
	eventHash = strings.TrimSpace(eventHash)
	if eventHash == "" {
		return false, errors.New("audit ingest event_hash is required")
	}
	if acceptedAt.IsZero() {
		acceptedAt = time.Now().UTC()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.auditHashes[eventHash]; ok {
		return false, nil
	}
	s.auditHashes[eventHash] = struct{}{}
	return true, nil
}

func (s *memoryRuntimeStore) SetAuditIngestStatus(status AuditIngestStatus) error {
	status = normalizeAuditIngestStatus(status)
	s.mu.Lock()
	s.auditIngest = status
	s.hasAuditIngest = true
	s.mu.Unlock()
	return nil
}

func (s *memoryRuntimeStore) GetAuditIngestStatus() (AuditIngestStatus, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if !s.hasAuditIngest {
		return AuditIngestStatus{}, false, nil
	}
	return s.auditIngest, true, nil
}

type sqlRuntimeStore struct {
	db       *sql.DB
	postgres bool
}

func OpenSQLRuntimeStore(driver, sqlitePath, postgresDSN string) (RuntimeStore, func(), error) {
	driver = strings.ToLower(strings.TrimSpace(driver))
	switch driver {
	case "", "sqlite":
		path := strings.TrimSpace(sqlitePath)
		if path == "" {
			return nil, func() {}, errors.New("control-plane sqlite path is required")
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return nil, func() {}, fmt.Errorf("create control-plane sqlite dir: %w", err)
		}
		db, err := sql.Open("sqlite", path)
		if err != nil {
			return nil, func() {}, err
		}
		db.SetMaxOpenConns(1)
		store := &sqlRuntimeStore{db: db}
		if err := store.init(); err != nil {
			_ = db.Close()
			return nil, func() {}, err
		}
		return store, func() { _ = db.Close() }, nil
	case "postgres":
		dsn := strings.TrimSpace(postgresDSN)
		if dsn == "" {
			return nil, func() {}, errors.New("control-plane postgres dsn is required")
		}
		db, err := sql.Open("pgx", dsn)
		if err != nil {
			return nil, func() {}, err
		}
		store := &sqlRuntimeStore{db: db, postgres: true}
		if err := store.init(); err != nil {
			_ = db.Close()
			return nil, func() {}, err
		}
		return store, func() { _ = db.Close() }, nil
	default:
		return nil, func() {}, fmt.Errorf("unsupported control-plane runtime store driver %q", driver)
	}
}

func (s *sqlRuntimeStore) init() error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS cp_policy_drafts (
			draft_id TEXT PRIMARY KEY,
			yaml_text TEXT NOT NULL,
			policy_hash TEXT NOT NULL,
			validate_json TEXT NOT NULL DEFAULT '',
			test_json TEXT NOT NULL DEFAULT '',
			updated_unix BIGINT NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_cp_policy_drafts_updated ON cp_policy_drafts(updated_unix DESC);`,
		`CREATE TABLE IF NOT EXISTS cp_policy_versions (
			version TEXT PRIMARY KEY,
			sequence BIGINT NOT NULL,
			draft_id TEXT NOT NULL DEFAULT '',
			jti TEXT NOT NULL DEFAULT '',
			policy_hash TEXT NOT NULL DEFAULT '',
			signature TEXT NOT NULL DEFAULT '',
			yaml_text TEXT NOT NULL,
			validate_json TEXT NOT NULL DEFAULT '',
			test_json TEXT NOT NULL DEFAULT '',
			metadata_json TEXT NOT NULL DEFAULT '',
			published_unix BIGINT NOT NULL
		);`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_cp_policy_versions_sequence ON cp_policy_versions(sequence DESC);`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_cp_policy_versions_jti ON cp_policy_versions(jti);`,
		`CREATE TABLE IF NOT EXISTS cp_publish_deliveries (
			version TEXT NOT NULL,
			sequence BIGINT NOT NULL DEFAULT 0,
			jti TEXT NOT NULL DEFAULT '',
			node_id TEXT NOT NULL,
			session_id TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL,
			reason TEXT NOT NULL DEFAULT '',
			sent_unix BIGINT NOT NULL DEFAULT 0,
			acked_unix BIGINT NOT NULL DEFAULT 0,
			updated_unix BIGINT NOT NULL,
			PRIMARY KEY (version, node_id)
		);`,
		`CREATE INDEX IF NOT EXISTS idx_cp_publish_deliveries_updated ON cp_publish_deliveries(updated_unix DESC);`,
		`CREATE TABLE IF NOT EXISTS cp_audit_ingest_acks (
			event_hash TEXT PRIMARY KEY,
			event_uuid TEXT NOT NULL DEFAULT '',
			node_id TEXT NOT NULL DEFAULT '',
			accepted_unix BIGINT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS cp_audit_ingest_status (
			status_key TEXT PRIMARY KEY,
			last_success_unix BIGINT NOT NULL DEFAULT 0,
			last_failure_unix BIGINT NOT NULL DEFAULT 0,
			last_error TEXT NOT NULL DEFAULT '',
			last_batch_size INTEGER NOT NULL DEFAULT 0,
			last_acked INTEGER NOT NULL DEFAULT 0,
			updated_unix BIGINT NOT NULL DEFAULT 0
		);`,
	}
	for _, stmt := range stmts {
		if _, err := s.db.Exec(stmt); err != nil {
			return fmt.Errorf("init control-plane runtime schema: %w", err)
		}
	}
	return nil
}

func (s *sqlRuntimeStore) SaveDraft(draft PolicyDraft) (PolicyDraft, error) {
	draft = normalizePolicyDraft(draft)
	if draft.DraftID == "" {
		return PolicyDraft{}, errors.New("policy draft id is required")
	}
	_, err := s.db.Exec(rebindSQL(`
	INSERT INTO cp_policy_drafts (draft_id, yaml_text, policy_hash, validate_json, test_json, updated_unix)
	VALUES (?, ?, ?, ?, ?, ?)
	ON CONFLICT (draft_id) DO UPDATE SET
		yaml_text = excluded.yaml_text,
		policy_hash = excluded.policy_hash,
		validate_json = excluded.validate_json,
		test_json = excluded.test_json,
		updated_unix = excluded.updated_unix
	`, s.postgres), draft.DraftID, draft.YAML, draft.PolicyHash, mustJSON(draft.ValidateReport), mustJSON(draft.TestReport), draft.UpdatedAt.Unix())
	if err != nil {
		return PolicyDraft{}, err
	}
	return clonePolicyDraft(draft), nil
}

func (s *sqlRuntimeStore) GetDraft(draftID string) (PolicyDraft, bool, error) {
	draftID = strings.TrimSpace(draftID)
	if draftID == "" {
		return PolicyDraft{}, false, nil
	}
	row := s.db.QueryRow(rebindSQL(`SELECT draft_id, yaml_text, policy_hash, validate_json, test_json, updated_unix FROM cp_policy_drafts WHERE draft_id = ?`, s.postgres), draftID)
	item, err := scanPolicyDraft(row.Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return PolicyDraft{}, false, nil
	}
	if err != nil {
		return PolicyDraft{}, false, err
	}
	return item, true, nil
}

func (s *sqlRuntimeStore) ListDrafts(limit int) ([]PolicyDraft, error) {
	if limit <= 0 || limit > 1000 {
		limit = 100
	}
	rows, err := s.db.Query(rebindSQL(`SELECT draft_id, yaml_text, policy_hash, validate_json, test_json, updated_unix FROM cp_policy_drafts ORDER BY updated_unix DESC, draft_id ASC LIMIT ?`, s.postgres), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]PolicyDraft, 0, limit)
	for rows.Next() {
		item, scanErr := scanPolicyDraft(rows.Scan)
		if scanErr != nil {
			return nil, scanErr
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *sqlRuntimeStore) SavePolicyVersion(version PolicyVersion) (PolicyVersion, error) {
	version = normalizePolicyVersion(version)
	if version.Version == "" {
		return PolicyVersion{}, errors.New("policy version is required")
	}
	if version.Sequence <= 0 {
		return PolicyVersion{}, errors.New("policy version sequence must be > 0")
	}
	_, err := s.db.Exec(rebindSQL(`
	INSERT INTO cp_policy_versions (version, sequence, draft_id, jti, policy_hash, signature, yaml_text, validate_json, test_json, metadata_json, published_unix)
	VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	ON CONFLICT (version) DO UPDATE SET
		sequence = excluded.sequence,
		draft_id = excluded.draft_id,
		jti = excluded.jti,
		policy_hash = excluded.policy_hash,
		signature = excluded.signature,
		yaml_text = excluded.yaml_text,
		validate_json = excluded.validate_json,
		test_json = excluded.test_json,
		metadata_json = excluded.metadata_json,
		published_unix = excluded.published_unix
	`, s.postgres), version.Version, version.Sequence, version.DraftID, version.JTI, version.PolicyHash, version.Signature, version.YAML, mustJSON(version.ValidateReport), mustJSON(version.TestReport), mustJSON(version.Metadata), version.PublishedAt.Unix())
	if err != nil {
		return PolicyVersion{}, err
	}
	return clonePolicyVersion(version), nil
}

func (s *sqlRuntimeStore) GetPolicyVersion(version string) (PolicyVersion, bool, error) {
	version = strings.TrimSpace(version)
	if version == "" {
		return PolicyVersion{}, false, nil
	}
	row := s.db.QueryRow(rebindSQL(`SELECT version, sequence, draft_id, jti, policy_hash, signature, yaml_text, validate_json, test_json, metadata_json, published_unix FROM cp_policy_versions WHERE version = ?`, s.postgres), version)
	item, err := scanPolicyVersion(row.Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return PolicyVersion{}, false, nil
	}
	if err != nil {
		return PolicyVersion{}, false, err
	}
	return item, true, nil
}

func (s *sqlRuntimeStore) FindPolicyVersionBySequence(sequence int64) (PolicyVersion, bool, error) {
	row := s.db.QueryRow(rebindSQL(`SELECT version, sequence, draft_id, jti, policy_hash, signature, yaml_text, validate_json, test_json, metadata_json, published_unix FROM cp_policy_versions WHERE sequence = ?`, s.postgres), sequence)
	item, err := scanPolicyVersion(row.Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return PolicyVersion{}, false, nil
	}
	if err != nil {
		return PolicyVersion{}, false, err
	}
	return item, true, nil
}

func (s *sqlRuntimeStore) FindPolicyVersionByJTI(jti string) (PolicyVersion, bool, error) {
	jti = strings.TrimSpace(jti)
	if jti == "" {
		return PolicyVersion{}, false, nil
	}
	row := s.db.QueryRow(rebindSQL(`SELECT version, sequence, draft_id, jti, policy_hash, signature, yaml_text, validate_json, test_json, metadata_json, published_unix FROM cp_policy_versions WHERE jti = ?`, s.postgres), jti)
	item, err := scanPolicyVersion(row.Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return PolicyVersion{}, false, nil
	}
	if err != nil {
		return PolicyVersion{}, false, err
	}
	return item, true, nil
}

func (s *sqlRuntimeStore) ListPolicyVersions(limit int) ([]PolicyVersion, error) {
	if limit <= 0 || limit > 1000 {
		limit = 100
	}
	rows, err := s.db.Query(rebindSQL(`SELECT version, sequence, draft_id, jti, policy_hash, signature, yaml_text, validate_json, test_json, metadata_json, published_unix FROM cp_policy_versions ORDER BY sequence DESC, published_unix DESC LIMIT ?`, s.postgres), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]PolicyVersion, 0, limit)
	for rows.Next() {
		item, scanErr := scanPolicyVersion(rows.Scan)
		if scanErr != nil {
			return nil, scanErr
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *sqlRuntimeStore) SavePublishDelivery(delivery PublishDelivery) (PublishDelivery, error) {
	delivery = normalizePublishDelivery(delivery)
	if delivery.Version == "" {
		return PublishDelivery{}, errors.New("publish delivery version is required")
	}
	if delivery.NodeID == "" {
		return PublishDelivery{}, errors.New("publish delivery node_id is required")
	}
	_, err := s.db.Exec(rebindSQL(`
	INSERT INTO cp_publish_deliveries (version, sequence, jti, node_id, session_id, status, reason, sent_unix, acked_unix, updated_unix)
	VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	ON CONFLICT (version, node_id) DO UPDATE SET
		sequence = excluded.sequence,
		jti = excluded.jti,
		session_id = excluded.session_id,
		status = excluded.status,
		reason = excluded.reason,
		sent_unix = excluded.sent_unix,
		acked_unix = excluded.acked_unix,
		updated_unix = excluded.updated_unix
	`, s.postgres), delivery.Version, delivery.Sequence, delivery.JTI, delivery.NodeID, delivery.SessionID, delivery.Status, delivery.Reason, unixOrZero(delivery.SentAt), unixOrZero(delivery.AckedAt), delivery.UpdatedAt.Unix())
	if err != nil {
		return PublishDelivery{}, err
	}
	return clonePublishDelivery(delivery), nil
}

func (s *sqlRuntimeStore) ListPublishDeliveries(version string, limit int) ([]PublishDelivery, error) {
	if limit <= 0 || limit > 1000 {
		limit = 100
	}
	version = strings.TrimSpace(version)
	query := `SELECT version, sequence, jti, node_id, session_id, status, reason, sent_unix, acked_unix, updated_unix FROM cp_publish_deliveries`
	args := []any{}
	if version != "" {
		query += ` WHERE version = ?`
		args = append(args, version)
	}
	query += ` ORDER BY updated_unix DESC, version DESC, node_id ASC LIMIT ?`
	args = append(args, limit)
	rows, err := s.db.Query(rebindSQL(query, s.postgres), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]PublishDelivery, 0, limit)
	for rows.Next() {
		item, scanErr := scanPublishDelivery(rows.Scan)
		if scanErr != nil {
			return nil, scanErr
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *sqlRuntimeStore) MarkAuditHashAccepted(eventHash, eventUUID, nodeID string, acceptedAt time.Time) (bool, error) {
	eventHash = strings.TrimSpace(eventHash)
	if eventHash == "" {
		return false, errors.New("audit ingest event_hash is required")
	}
	if acceptedAt.IsZero() {
		acceptedAt = time.Now().UTC()
	}
	res, err := s.db.Exec(rebindSQL(`INSERT INTO cp_audit_ingest_acks (event_hash, event_uuid, node_id, accepted_unix) VALUES (?, ?, ?, ?) ON CONFLICT (event_hash) DO NOTHING`, s.postgres), eventHash, strings.TrimSpace(eventUUID), strings.TrimSpace(nodeID), acceptedAt.Unix())
	if err != nil {
		return false, err
	}
	rowsAffected, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return rowsAffected > 0, nil
}

func (s *sqlRuntimeStore) SetAuditIngestStatus(status AuditIngestStatus) error {
	status = normalizeAuditIngestStatus(status)
	_, err := s.db.Exec(rebindSQL(`
	INSERT INTO cp_audit_ingest_status (status_key, last_success_unix, last_failure_unix, last_error, last_batch_size, last_acked, updated_unix)
	VALUES (?, ?, ?, ?, ?, ?, ?)
	ON CONFLICT (status_key) DO UPDATE SET
		last_success_unix = excluded.last_success_unix,
		last_failure_unix = excluded.last_failure_unix,
		last_error = excluded.last_error,
		last_batch_size = excluded.last_batch_size,
		last_acked = excluded.last_acked,
		updated_unix = excluded.updated_unix
	`, s.postgres), "latest", unixOrZero(status.LastSuccessAt), unixOrZero(status.LastFailureAt), status.LastError, status.LastBatchSize, status.LastAcked, unixOrZero(status.UpdatedAt))
	return err
}

func (s *sqlRuntimeStore) GetAuditIngestStatus() (AuditIngestStatus, bool, error) {
	row := s.db.QueryRow(rebindSQL(`SELECT last_success_unix, last_failure_unix, last_error, last_batch_size, last_acked, updated_unix FROM cp_audit_ingest_status WHERE status_key = ?`, s.postgres), "latest")
	var successUnix, failureUnix, updatedUnix int64
	var lastError string
	var batchSize, acked int
	if err := row.Scan(&successUnix, &failureUnix, &lastError, &batchSize, &acked, &updatedUnix); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return AuditIngestStatus{}, false, nil
		}
		return AuditIngestStatus{}, false, err
	}
	return AuditIngestStatus{
		LastSuccessAt: unixTime(successUnix),
		LastFailureAt: unixTime(failureUnix),
		LastError:     strings.TrimSpace(lastError),
		LastBatchSize: batchSize,
		LastAcked:     acked,
		UpdatedAt:     unixTime(updatedUnix),
	}, true, nil
}

func normalizePolicyDraft(draft PolicyDraft) PolicyDraft {
	draft.DraftID = strings.TrimSpace(draft.DraftID)
	draft.YAML = strings.TrimSpace(draft.YAML)
	draft.PolicyHash = strings.TrimSpace(draft.PolicyHash)
	if draft.UpdatedAt.IsZero() {
		draft.UpdatedAt = time.Now().UTC()
	} else {
		draft.UpdatedAt = draft.UpdatedAt.UTC()
	}
	return draft
}

func normalizePolicyVersion(version PolicyVersion) PolicyVersion {
	version.Version = strings.TrimSpace(version.Version)
	version.DraftID = strings.TrimSpace(version.DraftID)
	version.JTI = strings.TrimSpace(version.JTI)
	version.PolicyHash = strings.TrimSpace(version.PolicyHash)
	version.Signature = strings.TrimSpace(version.Signature)
	version.YAML = strings.TrimSpace(version.YAML)
	version.Metadata = cloneStringMap(version.Metadata)
	if version.PublishedAt.IsZero() {
		version.PublishedAt = time.Now().UTC()
	} else {
		version.PublishedAt = version.PublishedAt.UTC()
	}
	return version
}

func normalizePublishDelivery(delivery PublishDelivery) PublishDelivery {
	delivery.Version = strings.TrimSpace(delivery.Version)
	delivery.JTI = strings.TrimSpace(delivery.JTI)
	delivery.NodeID = strings.TrimSpace(delivery.NodeID)
	delivery.SessionID = strings.TrimSpace(delivery.SessionID)
	delivery.Status = strings.ToUpper(strings.TrimSpace(delivery.Status))
	delivery.Reason = strings.TrimSpace(delivery.Reason)
	if delivery.UpdatedAt.IsZero() {
		delivery.UpdatedAt = time.Now().UTC()
	} else {
		delivery.UpdatedAt = delivery.UpdatedAt.UTC()
	}
	if !delivery.SentAt.IsZero() {
		delivery.SentAt = delivery.SentAt.UTC()
	}
	if !delivery.AckedAt.IsZero() {
		delivery.AckedAt = delivery.AckedAt.UTC()
	}
	return delivery
}

func normalizeAuditIngestStatus(status AuditIngestStatus) AuditIngestStatus {
	status.LastError = strings.TrimSpace(status.LastError)
	if !status.LastSuccessAt.IsZero() {
		status.LastSuccessAt = status.LastSuccessAt.UTC()
	}
	if !status.LastFailureAt.IsZero() {
		status.LastFailureAt = status.LastFailureAt.UTC()
	}
	if status.UpdatedAt.IsZero() {
		status.UpdatedAt = time.Now().UTC()
	} else {
		status.UpdatedAt = status.UpdatedAt.UTC()
	}
	return status
}

func clonePolicyDraft(draft PolicyDraft) PolicyDraft {
	return draft
}

func clonePolicyVersion(version PolicyVersion) PolicyVersion {
	version.Metadata = cloneStringMap(version.Metadata)
	return version
}

func clonePublishDelivery(delivery PublishDelivery) PublishDelivery {
	return delivery
}

func cloneStringMap(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		key := strings.TrimSpace(k)
		if key == "" {
			continue
		}
		out[key] = strings.TrimSpace(v)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func mustJSON(v any) string {
	raw, err := json.Marshal(v)
	if err != nil {
		return "{}"
	}
	return string(raw)
}

func decodeJSON(raw string, target any) error {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "null" {
		return nil
	}
	return json.Unmarshal([]byte(raw), target)
}

func scanPolicyDraft(scan func(dest ...any) error) (PolicyDraft, error) {
	var draft PolicyDraft
	var validateRaw, testRaw string
	var updatedUnix int64
	if err := scan(&draft.DraftID, &draft.YAML, &draft.PolicyHash, &validateRaw, &testRaw, &updatedUnix); err != nil {
		return PolicyDraft{}, err
	}
	if err := decodeJSON(validateRaw, &draft.ValidateReport); err != nil {
		return PolicyDraft{}, err
	}
	if err := decodeJSON(testRaw, &draft.TestReport); err != nil {
		return PolicyDraft{}, err
	}
	draft.UpdatedAt = unixTime(updatedUnix)
	return normalizePolicyDraft(draft), nil
}

func scanPolicyVersion(scan func(dest ...any) error) (PolicyVersion, error) {
	var version PolicyVersion
	var validateRaw, testRaw, metadataRaw string
	var publishedUnix int64
	if err := scan(&version.Version, &version.Sequence, &version.DraftID, &version.JTI, &version.PolicyHash, &version.Signature, &version.YAML, &validateRaw, &testRaw, &metadataRaw, &publishedUnix); err != nil {
		return PolicyVersion{}, err
	}
	if err := decodeJSON(validateRaw, &version.ValidateReport); err != nil {
		return PolicyVersion{}, err
	}
	if err := decodeJSON(testRaw, &version.TestReport); err != nil {
		return PolicyVersion{}, err
	}
	if err := decodeJSON(metadataRaw, &version.Metadata); err != nil {
		return PolicyVersion{}, err
	}
	version.PublishedAt = unixTime(publishedUnix)
	return normalizePolicyVersion(version), nil
}

func scanPublishDelivery(scan func(dest ...any) error) (PublishDelivery, error) {
	var delivery PublishDelivery
	var sentUnix, ackedUnix, updatedUnix int64
	if err := scan(&delivery.Version, &delivery.Sequence, &delivery.JTI, &delivery.NodeID, &delivery.SessionID, &delivery.Status, &delivery.Reason, &sentUnix, &ackedUnix, &updatedUnix); err != nil {
		return PublishDelivery{}, err
	}
	delivery.SentAt = unixTime(sentUnix)
	delivery.AckedAt = unixTime(ackedUnix)
	delivery.UpdatedAt = unixTime(updatedUnix)
	return normalizePublishDelivery(delivery), nil
}

func unixTime(v int64) time.Time {
	if v <= 0 {
		return time.Time{}
	}
	return time.Unix(v, 0).UTC()
}

func unixOrZero(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UTC().Unix()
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

package clusterstate

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	_ "modernc.org/sqlite"

	"indie/internal/approval"
	"indie/internal/audit"
	"indie/internal/cost"
	"indie/internal/model"
	"indie/internal/pricing"
)

type SQLRuntimeOptions struct {
	AnalyticsConfig      cost.Config
	AnalyticsRates       pricing.Rates
	ApprovalPollInterval time.Duration
}

type PostgresStoreOptions struct {
	AnalyticsConfig      cost.Config
	AnalyticsRates       pricing.Rates
	ApprovalPollInterval time.Duration
}

type sqlStoreBundle struct {
	db              *sql.DB
	backend         BackendKind
	analyticsConfig cost.Config
	analyticsRates  pricing.Rates
	approvalPoll    time.Duration
	auditMu         sync.Mutex
	lastAuditHash   string
}

func OpenSQLiteDB(path string) (*sql.DB, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil, errors.New("sqlite path is required")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}

func NewSQLiteStores(db *sql.DB, opts SQLRuntimeOptions) (*Stores, error) {
	return newSQLStores(db, BackendSQLite, opts)
}

func OpenPostgresDB(dsn string) (*sql.DB, error) {
	dsn = strings.TrimSpace(dsn)
	if dsn == "" {
		return nil, errors.New("postgres dsn is required")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}

func NewPostgresStores(db *sql.DB, opts PostgresStoreOptions) (*Stores, error) {
	return newSQLStores(db, BackendPostgres, SQLRuntimeOptions{
		AnalyticsConfig:      opts.AnalyticsConfig,
		AnalyticsRates:       normalizeAnalyticsRates(opts.AnalyticsRates),
		ApprovalPollInterval: opts.ApprovalPollInterval,
	})
}

func newSQLStores(db *sql.DB, backend BackendKind, opts SQLRuntimeOptions) (*Stores, error) {
	if db == nil {
		return nil, errors.New("sql db is required")
	}
	switch backend {
	case BackendSQLite, BackendPostgres:
	default:
		return nil, fmt.Errorf("unsupported sql backend %q", backend)
	}
	if opts.ApprovalPollInterval <= 0 {
		opts.ApprovalPollInterval = 200 * time.Millisecond
	}
	bundle := &sqlStoreBundle{
		db:              db,
		backend:         backend,
		analyticsConfig: opts.AnalyticsConfig,
		analyticsRates:  normalizeAnalyticsRates(opts.AnalyticsRates),
		approvalPoll:    opts.ApprovalPollInterval,
	}
	if err := bundle.initSchema(); err != nil {
		return nil, err
	}
	if err := bundle.loadLastAuditHash(); err != nil {
		return nil, err
	}
	return &Stores{
		Approvals:      &sqlApprovalStore{bundle: bundle},
		Audit:          &sqlAuditStore{bundle: bundle},
		Analytics:      &sqlAnalyticsStore{bundle: bundle},
		ConfigVersions: &sqlConfigVersionStore{bundle: bundle},
		Nodes:          &sqlNodeRegistry{bundle: bundle},
	}, nil
}

func normalizeAnalyticsRates(rates pricing.Rates) pricing.Rates {
	if rates.Default.InputPer1KUSD <= 0 || rates.Default.OutputPer1KUSD <= 0 {
		rates.Default = pricing.BuiltinDefaultRate()
	}
	if rates.Models == nil {
		rates.Models = map[string]pricing.ModelRate{}
	}
	return rates
}

func (b *sqlStoreBundle) BackendKind() BackendKind {
	if b == nil {
		return ""
	}
	return b.backend
}

func (b *sqlStoreBundle) bind(query string) string {
	if b == nil || b.backend != BackendPostgres {
		return query
	}
	var out strings.Builder
	arg := 1
	for _, r := range query {
		if r == '?' {
			out.WriteString("$")
			out.WriteString(strconv.Itoa(arg))
			arg++
			continue
		}
		out.WriteRune(r)
	}
	return out.String()
}

func (b *sqlStoreBundle) exec(query string, args ...any) (sql.Result, error) {
	return b.db.Exec(b.bind(query), args...)
}

func (b *sqlStoreBundle) query(query string, args ...any) (*sql.Rows, error) {
	return b.db.Query(b.bind(query), args...)
}

func (b *sqlStoreBundle) queryRow(query string, args ...any) *sql.Row {
	return b.db.QueryRow(b.bind(query), args...)
}

func (b *sqlStoreBundle) serialPrimaryKey() string {
	if b.backend == BackendPostgres {
		return "BIGSERIAL PRIMARY KEY"
	}
	return "INTEGER PRIMARY KEY AUTOINCREMENT"
}

const postgresSharedStateSchemaLockKey int64 = 0x494e444945434c53

type schemaDB interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func (b *sqlStoreBundle) initSchema() error {
	if b.backend != BackendPostgres {
		return b.runSchemaMigrations(context.Background(), b.db)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	conn, err := b.db.Conn(ctx)
	if err != nil {
		return fmt.Errorf("acquire shared-state schema connection: %w", err)
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, `SELECT pg_advisory_lock($1)`, postgresSharedStateSchemaLockKey); err != nil {
		return fmt.Errorf("acquire shared-state schema lock: %w", err)
	}
	defer func() {
		unlockCtx, unlockCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer unlockCancel()
		_, _ = conn.ExecContext(unlockCtx, `SELECT pg_advisory_unlock($1)`, postgresSharedStateSchemaLockKey)
	}()
	return b.runSchemaMigrations(ctx, conn)
}

func (b *sqlStoreBundle) runSchemaMigrations(ctx context.Context, db schemaDB) error {
	stmts := []string{
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS cluster_approvals (
			request_id TEXT PRIMARY KEY,
			nonce TEXT NOT NULL,
			session_id TEXT NOT NULL DEFAULT '',
			tool_name TEXT NOT NULL DEFAULT '',
			reason TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL,
			created_unix BIGINT NOT NULL,
			updated_unix BIGINT NOT NULL,
			expires_unix BIGINT NULL
		);`),
		`CREATE INDEX IF NOT EXISTS idx_cluster_approvals_pending ON cluster_approvals(status, updated_unix DESC);`,
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS cluster_audit_events (
			id %s,
			ts_unix BIGINT NOT NULL,
			request_id TEXT NOT NULL,
			session_id TEXT NOT NULL DEFAULT '',
			repo TEXT NOT NULL DEFAULT '',
			node_id TEXT NOT NULL DEFAULT '',
			deployment_mode TEXT NOT NULL DEFAULT '',
			protocol TEXT NOT NULL DEFAULT '',
			provider TEXT NOT NULL DEFAULT '',
			api_key TEXT NOT NULL DEFAULT '',
			subject TEXT NOT NULL DEFAULT '',
			identity_json TEXT NOT NULL DEFAULT '',
			method TEXT NOT NULL,
			action TEXT NOT NULL DEFAULT '',
			tool_name TEXT NOT NULL,
			channel TEXT NOT NULL DEFAULT '',
			direction TEXT NOT NULL DEFAULT '',
			decision TEXT NOT NULL,
			reason TEXT NOT NULL,
			latency_ms BIGINT NOT NULL DEFAULT 0,
			mask_status TEXT NOT NULL DEFAULT '',
			unmask_status TEXT NOT NULL DEFAULT '',
			mapping_refs TEXT NOT NULL DEFAULT '',
			prev_hash TEXT NOT NULL DEFAULT '',
			event_hash TEXT NOT NULL DEFAULT ''
		);`, b.serialPrimaryKey()),
		`CREATE INDEX IF NOT EXISTS idx_cluster_audit_ts ON cluster_audit_events(ts_unix);`,
		`CREATE INDEX IF NOT EXISTS idx_cluster_audit_session ON cluster_audit_events(session_id, ts_unix);`,
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS cluster_analytics_events (
			id %s,
			observed_unix BIGINT NOT NULL,
			session_id TEXT NOT NULL,
			repo_path TEXT NOT NULL DEFAULT '',
			node_id TEXT NOT NULL DEFAULT '',
			deployment_mode TEXT NOT NULL DEFAULT '',
			protocol TEXT NOT NULL DEFAULT '',
			channel TEXT NOT NULL DEFAULT '',
			provider TEXT NOT NULL DEFAULT '',
			api_key TEXT NOT NULL DEFAULT '',
			model TEXT NOT NULL DEFAULT '',
			input_tokens BIGINT NOT NULL DEFAULT 0,
			output_tokens BIGINT NOT NULL DEFAULT 0,
			estimated BOOLEAN NOT NULL DEFAULT FALSE,
			delta_usd DOUBLE PRECISION NOT NULL DEFAULT 0
		);`, b.serialPrimaryKey()),
		`CREATE INDEX IF NOT EXISTS idx_cluster_analytics_session ON cluster_analytics_events(session_id, observed_unix);`,
		`CREATE INDEX IF NOT EXISTS idx_cluster_analytics_repo ON cluster_analytics_events(repo_path, observed_unix);`,
		`CREATE INDEX IF NOT EXISTS idx_cluster_analytics_key ON cluster_analytics_events(provider, api_key, observed_unix);`,
		`CREATE TABLE IF NOT EXISTS cluster_config_versions (
			version TEXT PRIMARY KEY,
			cluster_id TEXT NOT NULL DEFAULT '',
			deployment_mode TEXT NOT NULL DEFAULT '',
			node_id TEXT NOT NULL DEFAULT '',
			source TEXT NOT NULL DEFAULT '',
			hash TEXT NOT NULL DEFAULT '',
			applied_unix BIGINT NOT NULL,
			metadata_json TEXT NOT NULL DEFAULT ''
		);`,
		`CREATE INDEX IF NOT EXISTS idx_cluster_config_versions_applied ON cluster_config_versions(applied_unix DESC);`,
		`CREATE TABLE IF NOT EXISTS cluster_node_registrations (
			node_id TEXT PRIMARY KEY,
			cluster_id TEXT NOT NULL DEFAULT '',
			deployment_mode TEXT NOT NULL DEFAULT '',
			version TEXT NOT NULL DEFAULT '',
			state TEXT NOT NULL,
			ready BOOLEAN NOT NULL DEFAULT FALSE,
			registered_unix BIGINT NOT NULL,
			last_heartbeat_unix BIGINT NOT NULL,
			listen_addrs_json TEXT NOT NULL DEFAULT '',
			channels_json TEXT NOT NULL DEFAULT '',
			metadata_json TEXT NOT NULL DEFAULT ''
		);`,
		`CREATE INDEX IF NOT EXISTS idx_cluster_nodes_cluster_heartbeat ON cluster_node_registrations(cluster_id, last_heartbeat_unix DESC);`,
	}
	for _, stmt := range stmts {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			if b.backend == BackendPostgres && isBenignConcurrentSchemaError(err) {
				continue
			}
			return fmt.Errorf("init shared-state schema: %w", err)
		}
	}
	if b.backend == BackendPostgres {
		for _, item := range []struct {
			table      string
			column     string
			definition string
		}{
			{table: "cluster_audit_events", column: "node_id", definition: "TEXT NOT NULL DEFAULT ''"},
			{table: "cluster_audit_events", column: "deployment_mode", definition: "TEXT NOT NULL DEFAULT ''"},
			{table: "cluster_analytics_events", column: "node_id", definition: "TEXT NOT NULL DEFAULT ''"},
			{table: "cluster_analytics_events", column: "deployment_mode", definition: "TEXT NOT NULL DEFAULT ''"},
		} {
			if err := ensurePostgresColumn(ctx, db, item.table, item.column, item.definition); err != nil {
				return err
			}
		}
		return nil
	}
	alter := []string{
		`ALTER TABLE cluster_audit_events ADD COLUMN node_id TEXT NOT NULL DEFAULT '';`,
		`ALTER TABLE cluster_audit_events ADD COLUMN deployment_mode TEXT NOT NULL DEFAULT '';`,
		`ALTER TABLE cluster_analytics_events ADD COLUMN node_id TEXT NOT NULL DEFAULT '';`,
		`ALTER TABLE cluster_analytics_events ADD COLUMN deployment_mode TEXT NOT NULL DEFAULT '';`,
	}
	for _, stmt := range alter {
		if _, err := db.ExecContext(ctx, stmt); err != nil && !isDuplicateColumnError(err) {
			return fmt.Errorf("init shared-state schema: %w", err)
		}
	}
	return nil
}

func ensurePostgresColumn(ctx context.Context, db schemaDB, table, column, definition string) error {
	var exists bool
	err := db.QueryRowContext(ctx, `SELECT EXISTS (
		SELECT 1
		FROM information_schema.columns
		WHERE table_schema = current_schema()
		  AND table_name = $1
		  AND column_name = $2
	)`, table, column).Scan(&exists)
	if err != nil {
		return fmt.Errorf("check shared-state column %s.%s: %w", table, column, err)
	}
	if exists {
		return nil
	}
	stmt := fmt.Sprintf(`ALTER TABLE %s ADD COLUMN %s %s;`, table, column, definition)
	if _, err := db.ExecContext(ctx, stmt); err != nil && !isDuplicateColumnError(err) {
		return fmt.Errorf("init shared-state schema: %w", err)
	}
	return nil
}

func isDuplicateColumnError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(strings.TrimSpace(err.Error()))
	return strings.Contains(msg, "duplicate column") || strings.Contains(msg, "already exists")
}

func isBenignConcurrentSchemaError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(strings.TrimSpace(err.Error()))
	return strings.Contains(msg, "already exists") || strings.Contains(msg, "duplicate")
}

func (b *sqlStoreBundle) loadLastAuditHash() error {
	var hash sql.NullString
	err := b.queryRow(`SELECT event_hash FROM cluster_audit_events ORDER BY id DESC LIMIT 1`).Scan(&hash)
	if errors.Is(err, sql.ErrNoRows) {
		b.lastAuditHash = ""
		return nil
	}
	if err != nil {
		return err
	}
	b.lastAuditHash = strings.TrimSpace(hash.String)
	return nil
}

type sqlApprovalStore struct{ bundle *sqlStoreBundle }

type sqlAuditStore struct{ bundle *sqlStoreBundle }

type sqlAnalyticsStore struct{ bundle *sqlStoreBundle }

type sqlConfigVersionStore struct{ bundle *sqlStoreBundle }

type sqlNodeRegistry struct{ bundle *sqlStoreBundle }

func (s *sqlApprovalStore) BackendKind() BackendKind  { return s.bundle.BackendKind() }
func (s *sqlAuditStore) BackendKind() BackendKind     { return s.bundle.BackendKind() }
func (s *sqlAnalyticsStore) BackendKind() BackendKind { return s.bundle.BackendKind() }
func (s *sqlConfigVersionStore) BackendKind() BackendKind {
	return s.bundle.BackendKind()
}
func (s *sqlNodeRegistry) BackendKind() BackendKind { return s.bundle.BackendKind() }

func (s *sqlApprovalStore) Create(call *model.ToolCall, reason string, timeout time.Duration) (approval.Pending, error) {
	if call == nil {
		return approval.Pending{}, errors.New("nil tool call")
	}
	now := time.Now().UTC()
	requestID := strings.TrimSpace(call.RequestID)
	if requestID == "" {
		requestID = randHex(8)
	}
	pending := approval.Pending{
		RequestID: requestID,
		Nonce:     randHex(8),
		SessionID: strings.TrimSpace(call.SessionID),
		ToolName:  strings.TrimSpace(call.ToolName),
		Reason:    strings.TrimSpace(reason),
		Status:    approval.StatusPending,
		CreatedAt: now,
		UpdatedAt: now,
	}
	var expires any
	if timeout > 0 {
		pending.ExpiresAt = now.Add(timeout)
		expires = pending.ExpiresAt.Unix()
	}
	_, err := s.bundle.exec(`INSERT INTO cluster_approvals (
		request_id, nonce, session_id, tool_name, reason, status, created_unix, updated_unix, expires_unix
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, pending.RequestID, pending.Nonce, pending.SessionID, pending.ToolName, pending.Reason, string(pending.Status), pending.CreatedAt.Unix(), pending.UpdatedAt.Unix(), expires)
	if err != nil {
		return approval.Pending{}, err
	}
	return pending, nil
}

func (s *sqlApprovalStore) Wait(requestID string, timeout time.Duration) (model.Decision, approval.Pending, error) {
	requestID = strings.TrimSpace(requestID)
	if requestID == "" {
		return model.Deny, approval.Pending{}, approval.ErrNotFound
	}
	deadline := time.Now().Add(timeout)
	for {
		pending, ok, err := s.get(requestID)
		if err != nil {
			return model.Deny, approval.Pending{}, err
		}
		if !ok {
			return model.Deny, approval.Pending{}, approval.ErrNotFound
		}
		switch pending.Status {
		case approval.StatusApproved:
			return model.Allow, pending, nil
		case approval.StatusDenied:
			return model.Deny, pending, nil
		case approval.StatusExpired:
			return model.Deny, pending, approval.ErrTimeout
		}
		now := time.Now().UTC()
		if (!pending.ExpiresAt.IsZero() && !now.Before(pending.ExpiresAt)) || (timeout > 0 && !now.Before(deadline)) {
			expired, err := s.setExpired(requestID, now)
			if err != nil {
				return model.Deny, approval.Pending{}, err
			}
			return model.Deny, expired, approval.ErrTimeout
		}
		time.Sleep(s.bundle.approvalPoll)
	}
}

func (s *sqlApprovalStore) Resolve(requestID, nonce string, decision model.Decision) (approval.Pending, error) {
	pending, ok, err := s.get(requestID)
	if err != nil {
		return approval.Pending{}, err
	}
	if !ok {
		return approval.Pending{}, approval.ErrNotFound
	}
	if pending.Nonce != strings.TrimSpace(nonce) {
		return approval.Pending{}, approval.ErrNonce
	}
	now := time.Now().UTC()
	if !pending.ExpiresAt.IsZero() && now.After(pending.ExpiresAt) {
		expired, setErr := s.setExpired(requestID, now)
		if setErr != nil {
			return approval.Pending{}, setErr
		}
		return expired, approval.ErrExpired
	}
	if pending.Status != approval.StatusPending {
		return pending, approval.ErrResolved
	}
	switch decision {
	case model.Allow:
		pending.Status = approval.StatusApproved
	case model.Deny:
		pending.Status = approval.StatusDenied
	default:
		return approval.Pending{}, errors.New("invalid approval decision")
	}
	pending.UpdatedAt = now
	result, err := s.bundle.exec(`UPDATE cluster_approvals SET status = ?, updated_unix = ? WHERE request_id = ? AND status = ?`, string(pending.Status), pending.UpdatedAt.Unix(), pending.RequestID, string(approval.StatusPending))
	if err != nil {
		return approval.Pending{}, err
	}
	rows, _ := result.RowsAffected()
	if rows == 0 {
		current, _, curErr := s.get(requestID)
		if curErr != nil {
			return approval.Pending{}, curErr
		}
		return current, approval.ErrResolved
	}
	return pending, nil
}

func (s *sqlApprovalStore) ListPending(limit int) []approval.Pending {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	nowUnix := time.Now().UTC().Unix()
	rows, err := s.bundle.query(`SELECT request_id, nonce, session_id, tool_name, reason, status, created_unix, updated_unix, expires_unix
		FROM cluster_approvals
		WHERE status = ? AND (expires_unix IS NULL OR expires_unix = 0 OR expires_unix > ?)
		ORDER BY created_unix DESC
		LIMIT ?`, string(approval.StatusPending), nowUnix, limit)
	if err != nil {
		return nil
	}
	defer rows.Close()
	return scanApprovalRows(rows)
}

func (s *sqlApprovalStore) ListHistory(limit int) []approval.Pending {
	if limit <= 0 || limit > 50000 {
		limit = 100
	}
	rows, err := s.bundle.query(`SELECT request_id, nonce, session_id, tool_name, reason, status, created_unix, updated_unix, expires_unix
		FROM cluster_approvals
		WHERE status <> ?
		ORDER BY updated_unix DESC
		LIMIT ?`, string(approval.StatusPending), limit)
	if err != nil {
		return nil
	}
	defer rows.Close()
	return scanApprovalRows(rows)
}

func (s *sqlApprovalStore) get(requestID string) (approval.Pending, bool, error) {
	var pending approval.Pending
	var createdUnix int64
	var updatedUnix int64
	var expiresUnix sql.NullInt64
	err := s.bundle.queryRow(`SELECT request_id, nonce, session_id, tool_name, reason, status, created_unix, updated_unix, expires_unix
		FROM cluster_approvals WHERE request_id = ?`, strings.TrimSpace(requestID)).Scan(
		&pending.RequestID,
		&pending.Nonce,
		&pending.SessionID,
		&pending.ToolName,
		&pending.Reason,
		&pending.Status,
		&createdUnix,
		&updatedUnix,
		&expiresUnix,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return approval.Pending{}, false, nil
	}
	if err != nil {
		return approval.Pending{}, false, err
	}
	pending.CreatedAt = time.Unix(createdUnix, 0).UTC()
	pending.UpdatedAt = time.Unix(updatedUnix, 0).UTC()
	if expiresUnix.Valid && expiresUnix.Int64 > 0 {
		pending.ExpiresAt = time.Unix(expiresUnix.Int64, 0).UTC()
	}
	return pending, true, nil
}

func (s *sqlApprovalStore) setExpired(requestID string, now time.Time) (approval.Pending, error) {
	_, err := s.bundle.exec(`UPDATE cluster_approvals SET status = ?, updated_unix = ? WHERE request_id = ? AND status = ?`, string(approval.StatusExpired), now.Unix(), requestID, string(approval.StatusPending))
	if err != nil {
		return approval.Pending{}, err
	}
	pending, _, err := s.get(requestID)
	if err != nil {
		return approval.Pending{}, err
	}
	return pending, nil
}

func scanApprovalRows(rows *sql.Rows) []approval.Pending {
	items := make([]approval.Pending, 0)
	for rows.Next() {
		var pending approval.Pending
		var createdUnix int64
		var updatedUnix int64
		var expiresUnix sql.NullInt64
		if err := rows.Scan(&pending.RequestID, &pending.Nonce, &pending.SessionID, &pending.ToolName, &pending.Reason, &pending.Status, &createdUnix, &updatedUnix, &expiresUnix); err != nil {
			continue
		}
		pending.CreatedAt = time.Unix(createdUnix, 0).UTC()
		pending.UpdatedAt = time.Unix(updatedUnix, 0).UTC()
		if expiresUnix.Valid && expiresUnix.Int64 > 0 {
			pending.ExpiresAt = time.Unix(expiresUnix.Int64, 0).UTC()
		}
		items = append(items, pending)
	}
	return items
}

func (s *sqlAuditStore) Log(event model.AuditEvent) {
	now := event.Timestamp.UTC()
	if now.IsZero() {
		now = time.Now().UTC()
		event.Timestamp = now
	}
	s.bundle.auditMu.Lock()
	defer s.bundle.auditMu.Unlock()
	prevHash := s.bundle.lastAuditHash
	event.Repo = firstNonEmpty(strings.TrimSpace(event.Repo), repoFromIdentity(event.Identity))
	event.NodeID = firstNonEmpty(strings.TrimSpace(event.NodeID), nodeIDFromIdentity(event.Identity))
	event.DeploymentMode = firstNonEmpty(strings.TrimSpace(event.DeploymentMode), deploymentModeFromIdentity(event.Identity))
	event.Protocol = strings.TrimSpace(event.Protocol)
	event.Provider = strings.TrimSpace(event.Provider)
	event.APIKey = strings.TrimSpace(event.APIKey)
	event.Action = firstNonEmpty(strings.TrimSpace(event.Action), strings.TrimSpace(event.Method))
	event.PrevHash = prevHash
	event.EventHash = hashAuditEventPayload(prevHash, event)
	_, err := s.bundle.exec(`INSERT INTO cluster_audit_events (
		ts_unix, request_id, session_id, repo, node_id, deployment_mode, protocol, provider, api_key, subject, identity_json, method, action, tool_name, channel, direction, decision, reason, latency_ms, mask_status, unmask_status, mapping_refs, prev_hash, event_hash
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		now.Unix(),
		event.RequestID,
		event.SessionID,
		event.Repo,
		event.NodeID,
		event.DeploymentMode,
		event.Protocol,
		event.Provider,
		event.APIKey,
		event.Subject,
		encodeIdentity(event.Identity),
		event.Method,
		event.Action,
		event.ToolName,
		string(event.Channel),
		string(event.Direction),
		string(event.Decision),
		event.Reason,
		event.LatencyMs,
		event.MaskStatus,
		event.UnmaskStatus,
		encodeMappingRefs(event.MappingRefs),
		event.PrevHash,
		event.EventHash,
	)
	if err != nil {
		return
	}
	s.bundle.lastAuditHash = event.EventHash
}

func (s *sqlAuditStore) ListRecent(limit int) ([]model.AuditEvent, error) {
	if limit <= 0 || limit > 50000 {
		limit = 100
	}
	rows, err := s.bundle.query(`SELECT id, ts_unix, request_id, session_id, repo, node_id, deployment_mode, protocol, provider, api_key, subject, identity_json, method, action, tool_name, channel, direction, decision, reason, latency_ms, mask_status, unmask_status, mapping_refs, prev_hash, event_hash
	FROM (
		SELECT id, ts_unix, request_id, session_id, repo, node_id, deployment_mode, protocol, provider, api_key, subject, identity_json, method, action, tool_name, channel, direction, decision, reason, latency_ms, mask_status, unmask_status, mapping_refs, prev_hash, event_hash
		FROM cluster_audit_events
		ORDER BY id DESC
		LIMIT ?
	)
	ORDER BY id ASC`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanAuditRows(rows)
}

func (s *sqlAuditStore) ListSince(since time.Time, limit int) ([]model.AuditEvent, error) {
	if limit <= 0 || limit > 50000 {
		limit = 5000
	}
	rows, err := s.bundle.query(`SELECT id, ts_unix, request_id, session_id, repo, node_id, deployment_mode, protocol, provider, api_key, subject, identity_json, method, action, tool_name, channel, direction, decision, reason, latency_ms, mask_status, unmask_status, mapping_refs, prev_hash, event_hash
	FROM cluster_audit_events
	WHERE ts_unix >= ?
	ORDER BY id ASC
	LIMIT ?`, since.UTC().Unix(), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanAuditRows(rows)
}

func (s *sqlAuditStore) VerifyChain(limit int) (audit.VerifyResult, error) {
	if limit <= 0 || limit > 50000 {
		limit = 1000
	}
	entries, err := s.ListRecent(limit)
	if err != nil {
		return audit.VerifyResult{}, err
	}
	result := audit.VerifyResult{OK: true, Checked: len(entries)}
	if len(entries) == 0 {
		return result, nil
	}
	result.AnchorID = entries[0].RecordID
	result.LastID = entries[len(entries)-1].RecordID
	prevHash := entries[0].PrevHash
	for i, entry := range entries {
		if entry.PrevHash != prevHash {
			result.OK = false
			result.BrokenID = entry.RecordID
			return result, nil
		}
		expected := hashAuditEventPayload(prevHash, entry)
		if entry.EventHash != expected {
			result.OK = false
			result.BrokenID = entry.RecordID
			return result, nil
		}
		prevHash = entry.EventHash
		if i == 0 {
			continue
		}
	}
	return result, nil
}

func scanAuditRows(rows *sql.Rows) ([]model.AuditEvent, error) {
	out := make([]model.AuditEvent, 0)
	for rows.Next() {
		var event model.AuditEvent
		var tsUnix int64
		var identityJSON string
		var mappingRefs string
		var channel string
		var direction string
		var decision string
		if err := rows.Scan(
			&event.RecordID,
			&tsUnix,
			&event.RequestID,
			&event.SessionID,
			&event.Repo,
			&event.NodeID,
			&event.DeploymentMode,
			&event.Protocol,
			&event.Provider,
			&event.APIKey,
			&event.Subject,
			&identityJSON,
			&event.Method,
			&event.Action,
			&event.ToolName,
			&channel,
			&direction,
			&decision,
			&event.Reason,
			&event.LatencyMs,
			&event.MaskStatus,
			&event.UnmaskStatus,
			&mappingRefs,
			&event.PrevHash,
			&event.EventHash,
		); err != nil {
			return nil, err
		}
		event.Timestamp = time.Unix(tsUnix, 0).UTC()
		event.Channel = model.TrafficChannel(channel)
		event.Direction = model.TrafficDirection(direction)
		event.Decision = model.Decision(decision)
		event.Identity = decodeIdentity(identityJSON)
		event.MappingRefs = decodeMappingRefs(mappingRefs)
		event.Repo = firstNonEmpty(strings.TrimSpace(event.Repo), repoFromIdentity(event.Identity))
		event.NodeID = firstNonEmpty(strings.TrimSpace(event.NodeID), nodeIDFromIdentity(event.Identity))
		event.DeploymentMode = firstNonEmpty(strings.TrimSpace(event.DeploymentMode), deploymentModeFromIdentity(event.Identity))
		out = append(out, event)
	}
	return out, rows.Err()
}

func (s *sqlAnalyticsStore) Observe(call *model.ToolCall) cost.Result {
	return s.ObserveAt(call, time.Now().UTC())
}

func (s *sqlAnalyticsStore) ObserveAt(call *model.ToolCall, now time.Time) cost.Result {
	if shouldSkipCostObservation(call) {
		return cost.Result{}
	}
	now = now.UTC()
	sessionID := strings.TrimSpace(call.SessionID)
	if sessionID == "" {
		sessionID = "default"
	}
	protocol := detectProtocol(call)
	input, output, modelName, estimated := cost.ExtractUsage(call.Params, call.Arguments)
	provider := detectProvider(call, modelName, protocol)
	repoPath := repoPathFromCall(call)
	nodeID, deploymentMode := nodeIdentityFromCall(call)
	rate := s.bundle.analyticsRates.RateForModel(modelName)
	delta := float64(input)/1000.0*rate.InputPer1KUSD + float64(output)/1000.0*rate.OutputPer1KUSD
	if _, err := s.bundle.exec(`INSERT INTO cluster_analytics_events (
		observed_unix, session_id, repo_path, node_id, deployment_mode, protocol, channel, provider, api_key, model, input_tokens, output_tokens, estimated, delta_usd
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, now.Unix(), sessionID, repoPath, nodeID, deploymentMode, protocol, string(call.Channel), provider, strings.TrimSpace(call.APIKey), modelName, input, output, estimated, delta); err != nil {
		return cost.Result{SessionID: sessionID, Protocol: protocol, Model: modelName, Input: input, Output: output, Estimated: estimated, DeltaUSD: delta, BudgetUSD: s.bundle.analyticsConfig.TaskBudgetUSD}
	}
	totalUSD, totalInput, totalOutput, requests, estimatedRequests, err := s.sessionTotals(sessionID)
	if err != nil {
		return cost.Result{SessionID: sessionID, Protocol: protocol, Model: modelName, Input: input, Output: output, Estimated: estimated, DeltaUSD: delta, BudgetUSD: s.bundle.analyticsConfig.TaskBudgetUSD}
	}
	overBudget := s.bundle.analyticsConfig.TaskBudgetUSD > 0 && totalUSD > s.bundle.analyticsConfig.TaskBudgetUSD
	return cost.Result{
		SessionID:  sessionID,
		Protocol:   protocol,
		Model:      modelName,
		Input:      totalInput,
		Output:     totalOutput,
		Estimated:  estimatedRequests > 0 && estimatedRequests == requests,
		DeltaUSD:   delta,
		TotalUSD:   totalUSD,
		BudgetUSD:  s.bundle.analyticsConfig.TaskBudgetUSD,
		OverBudget: overBudget,
	}
}

func (s *sqlAnalyticsStore) IsBlocked(sessionID string) (bool, float64) {
	totalUSD, _, _, _, _, err := s.sessionTotals(sessionID)
	if err != nil {
		return false, 0
	}
	if s.bundle.analyticsConfig.TaskBudgetUSD <= 0 {
		return false, totalUSD
	}
	return totalUSD > s.bundle.analyticsConfig.TaskBudgetUSD, totalUSD
}

func (s *sqlAnalyticsStore) Snapshot() cost.Snapshot {
	sessions, err := s.sessionSnapshots()
	if err != nil {
		return cost.Snapshot{
			Enabled:            s.bundle.analyticsConfig.Enabled,
			BudgetUSD:          s.bundle.analyticsConfig.TaskBudgetUSD,
			DefaultInputPer1K:  s.bundle.analyticsRates.Default.InputPer1KUSD,
			DefaultOutputPer1K: s.bundle.analyticsRates.Default.OutputPer1KUSD,
		}
	}
	return cost.SnapshotFromSessions(s.bundle.analyticsConfig, s.bundle.analyticsRates, sessions)
}

func (s *sqlAnalyticsStore) sessionTotals(sessionID string) (totalUSD float64, inputTokens int64, outputTokens int64, requests int64, estimatedRequests int64, err error) {
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		sessionID = "default"
	}
	err = s.bundle.queryRow(`SELECT COALESCE(SUM(delta_usd), 0), COALESCE(SUM(input_tokens), 0), COALESCE(SUM(output_tokens), 0), COUNT(*), COALESCE(SUM(CASE WHEN estimated THEN 1 ELSE 0 END), 0)
		FROM cluster_analytics_events WHERE session_id = ?`, sessionID).Scan(&totalUSD, &inputTokens, &outputTokens, &requests, &estimatedRequests)
	return
}

func (s *sqlAnalyticsStore) sessionSnapshots() ([]cost.SessionSnapshot, error) {
	nodesBySession, err := s.sessionNodeBreakdowns()
	if err != nil {
		return nil, err
	}
	rows, err := s.bundle.query(`WITH session_rollup AS (
		SELECT session_id,
			SUM(input_tokens) AS input_tokens,
			SUM(output_tokens) AS output_tokens,
			COUNT(*) AS requests,
			COALESCE(SUM(CASE WHEN estimated THEN 1 ELSE 0 END), 0) AS estimated_requests,
			SUM(delta_usd) AS total_usd,
			MAX(observed_unix) AS last_seen_unix
		FROM cluster_analytics_events
		GROUP BY session_id
	), session_last AS (
		SELECT session_id, repo_path, node_id, deployment_mode, protocol, channel, provider, api_key, model,
			ROW_NUMBER() OVER (PARTITION BY session_id ORDER BY observed_unix DESC, id DESC) AS rn
		FROM cluster_analytics_events
	)
	SELECT r.session_id, COALESCE(l.repo_path, ''), COALESCE(l.node_id, ''), COALESCE(l.deployment_mode, ''), COALESCE(l.protocol, ''), COALESCE(l.channel, ''), COALESCE(l.provider, ''), COALESCE(l.api_key, ''), COALESCE(l.model, ''),
		r.input_tokens, r.output_tokens, r.requests, r.estimated_requests, r.total_usd, r.last_seen_unix
	FROM session_rollup r
	JOIN session_last l ON l.session_id = r.session_id AND l.rn = 1`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]cost.SessionSnapshot, 0)
	for rows.Next() {
		var item cost.SessionSnapshot
		var channel string
		var lastSeenUnix int64
		if err := rows.Scan(&item.SessionID, &item.RepoPath, &item.NodeID, &item.DeploymentMode, &item.Protocol, &channel, &item.Provider, &item.APIKey, &item.Model, &item.InputTokens, &item.OutputTokens, &item.Requests, &item.EstimatedRequests, &item.TotalUSD, &lastSeenUnix); err != nil {
			return nil, err
		}
		item.Channel = model.TrafficChannel(channel)
		item.LastSeen = time.Unix(lastSeenUnix, 0).UTC()
		item.Blocked = s.bundle.analyticsConfig.TaskBudgetUSD > 0 && item.TotalUSD > s.bundle.analyticsConfig.TaskBudgetUSD
		item.NodeBreakdown = nodesBySession[strings.TrimSpace(item.SessionID)]
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *sqlAnalyticsStore) sessionNodeBreakdowns() (map[string][]cost.NodeCostBreakdown, error) {
	rows, err := s.bundle.query(`SELECT session_id, COALESCE(node_id, ''), COALESCE(deployment_mode, ''),
		COALESCE(SUM(input_tokens), 0), COALESCE(SUM(output_tokens), 0), COUNT(*), COALESCE(SUM(CASE WHEN estimated THEN 1 ELSE 0 END), 0), COALESCE(SUM(delta_usd), 0), COALESCE(MAX(observed_unix), 0)
	FROM cluster_analytics_events
	GROUP BY session_id, node_id, deployment_mode`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string][]cost.NodeCostBreakdown, 32)
	for rows.Next() {
		var sessionID string
		var item cost.NodeCostBreakdown
		var lastSeenUnix int64
		if err := rows.Scan(&sessionID, &item.NodeID, &item.DeploymentMode, &item.InputTokens, &item.OutputTokens, &item.Requests, &item.EstimatedRequests, &item.TotalUSD, &lastSeenUnix); err != nil {
			return nil, err
		}
		item.Sessions = 1
		item.LastSeen = time.Unix(lastSeenUnix, 0).UTC()
		out[strings.TrimSpace(sessionID)] = append(out[strings.TrimSpace(sessionID)], item)
	}
	return out, rows.Err()
}

func (s *sqlConfigVersionStore) Put(version ConfigVersion) (ConfigVersion, error) {
	version = normalizeConfigVersion(version)
	if version.Version == "" {
		return ConfigVersion{}, ErrConfigVersionRequired
	}
	if existing, ok, err := s.Get(version.Version); err != nil {
		return ConfigVersion{}, err
	} else if ok {
		version = mergeConfigVersionCoverage(existing, version)
	}
	_, err := s.bundle.exec(`INSERT INTO cluster_config_versions (
		version, cluster_id, deployment_mode, node_id, source, hash, applied_unix, metadata_json
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	ON CONFLICT(version) DO UPDATE SET cluster_id = excluded.cluster_id, deployment_mode = excluded.deployment_mode, node_id = excluded.node_id, source = excluded.source, hash = excluded.hash, applied_unix = excluded.applied_unix, metadata_json = excluded.metadata_json`, version.Version, version.ClusterID, version.DeploymentMode, version.NodeID, version.Source, version.Hash, version.AppliedAt.Unix(), encodeStringMap(version.Metadata))
	if err != nil {
		return ConfigVersion{}, err
	}
	return cloneConfigVersion(version), nil
}

func (s *sqlConfigVersionStore) Get(version string) (ConfigVersion, bool, error) {
	version = strings.TrimSpace(version)
	if version == "" {
		return ConfigVersion{}, false, nil
	}
	row := s.bundle.queryRow(`SELECT version, cluster_id, deployment_mode, node_id, source, hash, applied_unix, metadata_json FROM cluster_config_versions WHERE version = ?`, version)
	item, err := scanConfigVersion(row)
	if errors.Is(err, sql.ErrNoRows) {
		return ConfigVersion{}, false, nil
	}
	if err != nil {
		return ConfigVersion{}, false, err
	}
	return item, true, nil
}

func (s *sqlConfigVersionStore) Latest() (ConfigVersion, bool, error) {
	row := s.bundle.queryRow(`SELECT version, cluster_id, deployment_mode, node_id, source, hash, applied_unix, metadata_json FROM cluster_config_versions ORDER BY applied_unix DESC, version DESC LIMIT 1`)
	item, err := scanConfigVersion(row)
	if errors.Is(err, sql.ErrNoRows) {
		return ConfigVersion{}, false, nil
	}
	if err != nil {
		return ConfigVersion{}, false, err
	}
	return item, true, nil
}

func (s *sqlConfigVersionStore) List(limit int) ([]ConfigVersion, error) {
	if limit <= 0 || limit > 1000 {
		limit = 100
	}
	rows, err := s.bundle.query(`SELECT version, cluster_id, deployment_mode, node_id, source, hash, applied_unix, metadata_json FROM cluster_config_versions ORDER BY applied_unix DESC, version DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]ConfigVersion, 0)
	for rows.Next() {
		item, err := scanConfigVersion(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func scanConfigVersion(scanner interface{ Scan(dest ...any) error }) (ConfigVersion, error) {
	var item ConfigVersion
	var appliedUnix int64
	var metadataJSON string
	if err := scanner.Scan(&item.Version, &item.ClusterID, &item.DeploymentMode, &item.NodeID, &item.Source, &item.Hash, &appliedUnix, &metadataJSON); err != nil {
		return ConfigVersion{}, err
	}
	item.AppliedAt = time.Unix(appliedUnix, 0).UTC()
	item.Metadata = decodeStringMap(metadataJSON)
	return cloneConfigVersion(item), nil
}

func (s *sqlNodeRegistry) Upsert(node NodeRegistration) (NodeRegistration, error) {
	nodeID := strings.TrimSpace(node.NodeID)
	if nodeID == "" {
		return NodeRegistration{}, ErrNodeIDRequired
	}
	if existing, ok, err := s.Get(nodeID); err == nil && ok {
		if node.RegisteredAt.IsZero() {
			node.RegisteredAt = existing.RegisteredAt
		}
		if node.LastHeartbeat.IsZero() {
			node.LastHeartbeat = existing.LastHeartbeat
		}
	}
	node = normalizeNodeRegistration(node, time.Now().UTC())
	_, err := s.bundle.exec(`INSERT INTO cluster_node_registrations (
		node_id, cluster_id, deployment_mode, version, state, ready, registered_unix, last_heartbeat_unix, listen_addrs_json, channels_json, metadata_json
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	ON CONFLICT(node_id) DO UPDATE SET cluster_id = excluded.cluster_id, deployment_mode = excluded.deployment_mode, version = excluded.version, state = excluded.state, ready = excluded.ready, registered_unix = excluded.registered_unix, last_heartbeat_unix = excluded.last_heartbeat_unix, listen_addrs_json = excluded.listen_addrs_json, channels_json = excluded.channels_json, metadata_json = excluded.metadata_json`, node.NodeID, node.ClusterID, node.DeploymentMode, node.Version, string(node.State), node.Ready, node.RegisteredAt.Unix(), node.LastHeartbeat.Unix(), encodeStrings(node.ListenAddrs), encodeChannels(node.Channels), encodeStringMap(node.Metadata))
	if err != nil {
		return NodeRegistration{}, err
	}
	return cloneNodeRegistration(node), nil
}

func (s *sqlNodeRegistry) Heartbeat(nodeID string, at time.Time) (NodeRegistration, error) {
	nodeID = strings.TrimSpace(nodeID)
	if nodeID == "" {
		return NodeRegistration{}, ErrNodeIDRequired
	}
	if at.IsZero() {
		at = time.Now().UTC()
	} else {
		at = at.UTC()
	}
	result, err := s.bundle.exec(`UPDATE cluster_node_registrations SET last_heartbeat_unix = ? WHERE node_id = ?`, at.Unix(), nodeID)
	if err != nil {
		return NodeRegistration{}, err
	}
	rows, _ := result.RowsAffected()
	if rows == 0 {
		return NodeRegistration{}, ErrNodeNotFound
	}
	node, _, err := s.Get(nodeID)
	return node, err
}

func (s *sqlNodeRegistry) SetState(nodeID string, state NodeState, at time.Time) (NodeRegistration, error) {
	nodeID = strings.TrimSpace(nodeID)
	if nodeID == "" {
		return NodeRegistration{}, ErrNodeIDRequired
	}
	state = NodeState(strings.TrimSpace(string(state)))
	if state == "" {
		return NodeRegistration{}, ErrNodeStateRequired
	}
	if at.IsZero() {
		at = time.Now().UTC()
	} else {
		at = at.UTC()
	}
	ready := state == NodeStateReady
	result, err := s.bundle.exec(`UPDATE cluster_node_registrations SET state = ?, ready = ?, last_heartbeat_unix = ? WHERE node_id = ?`, string(state), ready, at.Unix(), nodeID)
	if err != nil {
		return NodeRegistration{}, err
	}
	rows, _ := result.RowsAffected()
	if rows == 0 {
		return NodeRegistration{}, ErrNodeNotFound
	}
	node, _, err := s.Get(nodeID)
	return node, err
}

func (s *sqlNodeRegistry) Get(nodeID string) (NodeRegistration, bool, error) {
	nodeID = strings.TrimSpace(nodeID)
	if nodeID == "" {
		return NodeRegistration{}, false, nil
	}
	row := s.bundle.queryRow(`SELECT node_id, cluster_id, deployment_mode, version, state, ready, registered_unix, last_heartbeat_unix, listen_addrs_json, channels_json, metadata_json FROM cluster_node_registrations WHERE node_id = ?`, nodeID)
	item, err := scanNodeRegistration(row)
	if errors.Is(err, sql.ErrNoRows) {
		return NodeRegistration{}, false, nil
	}
	if err != nil {
		return NodeRegistration{}, false, err
	}
	return item, true, nil
}

func (s *sqlNodeRegistry) List(clusterID string, limit int) ([]NodeRegistration, error) {
	if limit <= 0 || limit > 1000 {
		limit = 100
	}
	clusterID = strings.TrimSpace(clusterID)
	var rows *sql.Rows
	var err error
	if clusterID == "" {
		rows, err = s.bundle.query(`SELECT node_id, cluster_id, deployment_mode, version, state, ready, registered_unix, last_heartbeat_unix, listen_addrs_json, channels_json, metadata_json FROM cluster_node_registrations ORDER BY last_heartbeat_unix DESC, node_id ASC LIMIT ?`, limit)
	} else {
		rows, err = s.bundle.query(`SELECT node_id, cluster_id, deployment_mode, version, state, ready, registered_unix, last_heartbeat_unix, listen_addrs_json, channels_json, metadata_json FROM cluster_node_registrations WHERE cluster_id = ? ORDER BY last_heartbeat_unix DESC, node_id ASC LIMIT ?`, clusterID, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]NodeRegistration, 0)
	for rows.Next() {
		item, err := scanNodeRegistration(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func scanNodeRegistration(scanner interface{ Scan(dest ...any) error }) (NodeRegistration, error) {
	var item NodeRegistration
	var state string
	var registeredUnix int64
	var lastHeartbeatUnix int64
	var listenJSON string
	var channelsJSON string
	var metadataJSON string
	if err := scanner.Scan(&item.NodeID, &item.ClusterID, &item.DeploymentMode, &item.Version, &state, &item.Ready, &registeredUnix, &lastHeartbeatUnix, &listenJSON, &channelsJSON, &metadataJSON); err != nil {
		return NodeRegistration{}, err
	}
	item.State = NodeState(state)
	item.RegisteredAt = time.Unix(registeredUnix, 0).UTC()
	item.LastHeartbeat = time.Unix(lastHeartbeatUnix, 0).UTC()
	item.ListenAddrs = decodeStrings(listenJSON)
	item.Channels = decodeChannels(channelsJSON)
	item.Metadata = decodeStringMap(metadataJSON)
	return cloneNodeRegistration(item), nil
}

func repoFromIdentity(identity map[string]string) string {
	if len(identity) == 0 {
		return ""
	}
	for _, key := range []string{"repo_path", "repo_root", "repo_remote"} {
		if repo := strings.TrimSpace(identity[key]); repo != "" {
			return repo
		}
	}
	return ""
}

func nodeIDFromIdentity(identity map[string]string) string {
	if len(identity) == 0 {
		return ""
	}
	return strings.TrimSpace(identity["node_id"])
}

func deploymentModeFromIdentity(identity map[string]string) string {
	if len(identity) == 0 {
		return ""
	}
	return strings.TrimSpace(identity["deployment_mode"])
}

func nodeIdentityFromCall(call *model.ToolCall) (string, string) {
	if call == nil || call.Identity == nil {
		return "", ""
	}
	return strings.TrimSpace(call.Identity["node_id"]), strings.TrimSpace(call.Identity["deployment_mode"])
}

func encodeMappingRefs(refs []string) string {
	if len(refs) == 0 {
		return ""
	}
	data, err := json.Marshal(refs)
	if err != nil {
		return ""
	}
	return string(data)
}

func decodeMappingRefs(raw string) []string {
	var refs []string
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	if err := json.Unmarshal([]byte(raw), &refs); err != nil {
		return nil
	}
	return refs
}

func encodeIdentity(identity map[string]string) string { return encodeStringMap(identity) }
func decodeIdentity(raw string) map[string]string      { return decodeStringMap(raw) }

func encodeStringMap(values map[string]string) string {
	if len(values) == 0 {
		return ""
	}
	data, err := json.Marshal(values)
	if err != nil {
		return ""
	}
	return string(data)
}

func decodeStringMap(raw string) map[string]string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var out map[string]string
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return nil
	}
	return out
}

func encodeStrings(values []string) string {
	if len(values) == 0 {
		return ""
	}
	data, err := json.Marshal(values)
	if err != nil {
		return ""
	}
	return string(data)
}

func decodeStrings(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var out []string
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return nil
	}
	return out
}

func encodeChannels(channels []model.TrafficChannel) string {
	if len(channels) == 0 {
		return ""
	}
	items := make([]string, 0, len(channels))
	for _, channel := range channels {
		items = append(items, string(channel))
	}
	data, err := json.Marshal(items)
	if err != nil {
		return ""
	}
	return string(data)
}

func decodeChannels(raw string) []model.TrafficChannel {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var items []string
	if err := json.Unmarshal([]byte(raw), &items); err != nil {
		return nil
	}
	out := make([]model.TrafficChannel, 0, len(items))
	for _, item := range items {
		out = append(out, model.TrafficChannel(item))
	}
	return out
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func hashAuditEventPayload(prevHash string, e model.AuditEvent) string {
	body, _ := json.Marshal(struct {
		TSUnix         int64  `json:"ts_unix"`
		RequestID      string `json:"request_id"`
		SessionID      string `json:"session_id"`
		Repo           string `json:"repo"`
		NodeID         string `json:"node_id"`
		DeploymentMode string `json:"deployment_mode"`
		Protocol       string `json:"protocol"`
		Provider       string `json:"provider"`
		APIKey         string `json:"api_key"`
		Subject        string `json:"subject"`
		Identity       string `json:"identity"`
		Method         string `json:"method"`
		Action         string `json:"action"`
		ToolName       string `json:"tool_name"`
		Channel        string `json:"channel"`
		Direction      string `json:"direction"`
		Decision       string `json:"decision"`
		Reason         string `json:"reason"`
		LatencyMs      int64  `json:"latency_ms"`
		MaskStatus     string `json:"mask_status"`
		UnmaskStatus   string `json:"unmask_status"`
		MappingRefs    string `json:"mapping_refs"`
	}{
		TSUnix:         e.Timestamp.Unix(),
		RequestID:      e.RequestID,
		SessionID:      e.SessionID,
		Repo:           firstNonEmpty(strings.TrimSpace(e.Repo), repoFromIdentity(e.Identity)),
		NodeID:         firstNonEmpty(strings.TrimSpace(e.NodeID), nodeIDFromIdentity(e.Identity)),
		DeploymentMode: firstNonEmpty(strings.TrimSpace(e.DeploymentMode), deploymentModeFromIdentity(e.Identity)),
		Protocol:       strings.TrimSpace(e.Protocol),
		Provider:       strings.TrimSpace(e.Provider),
		APIKey:         strings.TrimSpace(e.APIKey),
		Subject:        e.Subject,
		Identity:       encodeIdentity(e.Identity),
		Method:         e.Method,
		Action:         firstNonEmpty(strings.TrimSpace(e.Action), strings.TrimSpace(e.Method)),
		ToolName:       e.ToolName,
		Channel:        string(e.Channel),
		Direction:      string(e.Direction),
		Decision:       string(e.Decision),
		Reason:         e.Reason,
		LatencyMs:      e.LatencyMs,
		MaskStatus:     e.MaskStatus,
		UnmaskStatus:   e.UnmaskStatus,
		MappingRefs:    encodeMappingRefs(e.MappingRefs),
	})
	sum := sha256.Sum256(append([]byte(prevHash), body...))
	return hex.EncodeToString(sum[:])
}

func randHex(n int) string {
	if n <= 0 {
		n = 8
	}
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 16)
	}
	return hex.EncodeToString(buf)
}

func shouldSkipCostObservation(call *model.ToolCall) bool {
	if call == nil {
		return true
	}
	tool := strings.ToLower(strings.TrimSpace(call.ToolName))
	method := strings.ToLower(strings.TrimSpace(call.Method))
	if tool == "https_connect" {
		return true
	}
	if method == "https/connect" || method == "http/connect" {
		return true
	}
	return false
}

func detectProtocol(call *model.ToolCall) string {
	if call == nil {
		return "other"
	}
	method := strings.ToLower(strings.TrimSpace(call.Method))
	switch {
	case strings.Contains(method, "claude"):
		return "claude_code"
	case method == "tools/call", method == "call_tool", method == "tool.call":
		return "openai_compatible"
	case strings.HasPrefix(method, "https/"), strings.HasPrefix(method, "http/"), strings.HasPrefix(method, "https_"), strings.HasPrefix(method, "http_"):
		return "openai_compatible"
	}
	if call.Channel == model.ChannelLIPC || call.Channel == model.ChannelLHTTP || call.Channel == model.ChannelCHTTPS {
		return "openai_compatible"
	}
	return "other"
}

func detectProvider(call *model.ToolCall, modelName, protocol string) string {
	if call == nil {
		return ""
	}
	if p := normalizeProvider(call.Provider); p != "" {
		return p
	}
	if p := providerFromAPIKey(call.APIKey); p != "" {
		return p
	}
	if p := providerFromModel(modelName); p != "" {
		return p
	}
	method := strings.ToLower(strings.TrimSpace(call.Method))
	if strings.Contains(method, "claude") {
		return "claude"
	}
	switch strings.ToLower(strings.TrimSpace(protocol)) {
	case "claude_code":
		return "claude"
	case "openai_compatible":
		return "openai"
	default:
		return ""
	}
}

func normalizeProvider(provider string) string {
	p := strings.ToLower(strings.TrimSpace(provider))
	switch p {
	case "", "other":
		return p
	case "claude_code", "anthropic", "claude":
		return "claude"
	case "openai_compatible", "openai":
		return "openai"
	case "google", "gemini":
		return "google"
	default:
		return p
	}
}

func providerFromModel(modelName string) string {
	m := strings.ToLower(strings.TrimSpace(modelName))
	switch {
	case m == "":
		return ""
	case strings.HasPrefix(m, "claude"):
		return "claude"
	case strings.HasPrefix(m, "gpt"), strings.HasPrefix(m, "o1"), strings.HasPrefix(m, "o3"), strings.HasPrefix(m, "o4"), strings.HasPrefix(m, "text-embedding"), strings.HasPrefix(m, "omni"), strings.HasPrefix(m, "codex"):
		return "openai"
	case strings.HasPrefix(m, "gemini"):
		return "google"
	case strings.HasPrefix(m, "deepseek"):
		return "deepseek"
	case strings.HasPrefix(m, "qwen"):
		return "qwen"
	case strings.HasPrefix(m, "grok"):
		return "xai"
	default:
		return ""
	}
}

func providerFromAPIKey(apiKey string) string {
	lower := strings.ToLower(strings.TrimSpace(apiKey))
	switch {
	case strings.HasPrefix(lower, "sk-ant-"):
		return "claude"
	case strings.HasPrefix(lower, "sk-or-"):
		return "openrouter"
	case strings.HasPrefix(lower, "sk-"):
		return "openai"
	default:
		return ""
	}
}

func repoPathFromCall(call *model.ToolCall) string {
	if call == nil || call.Identity == nil {
		return ""
	}
	for _, key := range []string{"repo_path", "repo_root", "repo_remote"} {
		if value := strings.TrimSpace(call.Identity[key]); value != "" {
			return value
		}
	}
	return ""
}

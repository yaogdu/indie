package audit

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"

	"indie/internal/model"
)

type Logger struct {
	db             *sql.DB
	sqlitePath     string
	retention      time.Duration
	maxSizeBytes   int64
	mappingMaxRows int

	ch       chan model.AuditEvent
	stopCh   chan struct{}
	wg       sync.WaitGroup
	lastHash string

	hookMu     sync.RWMutex
	insertHook func(model.AuditEvent)
}

type VerifyResult struct {
	OK         bool  `json:"ok"`
	Checked    int   `json:"checked"`
	LegacyRows int   `json:"legacy_rows"`
	AnchorID   int64 `json:"anchor_id"`
	LastID     int64 `json:"last_id"`
	BrokenID   int64 `json:"broken_id,omitempty"`
}

type SymbolMapStats struct {
	RowCount      int64  `json:"row_count"`
	MaxRows       int    `json:"max_rows"`
	RetentionDays int    `json:"retention_days"`
	OldestUpdated string `json:"oldest_updated,omitempty"`
	NewestUpdated string `json:"newest_updated,omitempty"`
}

func NewLogger(sqlitePath string, buffer int, retentionDays int, maxSizeGB int64) (*Logger, error) {
	if sqlitePath == "" {
		return nil, fmt.Errorf("sqlite path is required")
	}
	if err := os.MkdirAll(filepath.Dir(sqlitePath), 0o755); err != nil {
		return nil, fmt.Errorf("create sqlite directory: %w", err)
	}

	db, err := sql.Open("sqlite", sqlitePath)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	db.SetMaxOpenConns(1) // single-writer database

	if err := initSchema(db); err != nil {
		_ = db.Close()
		if strings.Contains(strings.ToLower(err.Error()), "not a database") {
			return nil, fmt.Errorf("%w (path=%s; existing file is not sqlite, move/delete it or change audit.sqlite_path)", err, sqlitePath)
		}
		return nil, err
	}

	lastHash, err := loadLastHash(db)
	if err != nil {
		_ = db.Close()
		return nil, err
	}

	l := &Logger{
		db:             db,
		sqlitePath:     sqlitePath,
		retention:      time.Duration(retentionDays) * 24 * time.Hour,
		maxSizeBytes:   maxSizeGB * 1024 * 1024 * 1024,
		mappingMaxRows: deriveMappingRowCap(maxSizeGB),
		ch:             make(chan model.AuditEvent, buffer),
		stopCh:         make(chan struct{}),
		lastHash:       lastHash,
	}
	l.wg.Add(2)
	go l.writerLoop()
	go l.pruneLoop()
	return l, nil
}

func (l *Logger) Close(ctx context.Context) error {
	close(l.stopCh)
	done := make(chan struct{})
	go func() {
		l.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-ctx.Done():
		return ctx.Err()
	}
	return l.db.Close()
}

func (l *Logger) Log(event model.AuditEvent) {
	select {
	case l.ch <- event:
	default:
		// Drop when channel is full to avoid blocking the proxy path.
	}
}

func (l *Logger) SetInsertHook(hook func(model.AuditEvent)) {
	l.hookMu.Lock()
	l.insertHook = hook
	l.hookMu.Unlock()
}

func (l *Logger) Ping(ctx context.Context) error {
	return l.db.PingContext(ctx)
}

func (l *Logger) ListRecent(limit int) ([]model.AuditEvent, error) {
	if limit <= 0 || limit > 50000 {
		limit = 100
	}
	rows, err := l.db.Query(`
SELECT id, ts_unix, request_id, session_id, repo, node_id, deployment_mode, protocol, provider, api_key, subject, identity_json, method, action, tool_name, channel, direction, decision, reason, latency_ms, mask_status, unmask_status, mapping_refs, prev_hash, event_hash
FROM (
  SELECT id, ts_unix, request_id, session_id, repo, node_id, deployment_mode, protocol, provider, api_key, subject, identity_json, method, action, tool_name, channel, direction, decision, reason, latency_ms, mask_status, unmask_status, mapping_refs, prev_hash, event_hash
  FROM audit_events
  ORDER BY id DESC
  LIMIT ?
) t
ORDER BY id ASC`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]model.AuditEvent, 0, limit)
	for rows.Next() {
		var ts int64
		var decision string
		var channel string
		var direction string
		var identityJSON string
		var mappingRefs string
		var e model.AuditEvent
		if err := rows.Scan(
			&e.RecordID,
			&ts,
			&e.RequestID,
			&e.SessionID,
			&e.Repo,
			&e.NodeID,
			&e.DeploymentMode,
			&e.Protocol,
			&e.Provider,
			&e.APIKey,
			&e.Subject,
			&identityJSON,
			&e.Method,
			&e.Action,
			&e.ToolName,
			&channel,
			&direction,
			&decision,
			&e.Reason,
			&e.LatencyMs,
			&e.MaskStatus,
			&e.UnmaskStatus,
			&mappingRefs,
			&e.PrevHash,
			&e.EventHash,
		); err != nil {
			return nil, err
		}
		e.Timestamp = time.Unix(ts, 0)
		e.Decision = model.Decision(decision)
		e.Channel = model.TrafficChannel(channel)
		e.Direction = model.TrafficDirection(direction)
		e.Action = strings.TrimSpace(e.Action)
		if e.Action == "" {
			e.Action = strings.TrimSpace(e.Method)
		}
		e.Identity = decodeIdentity(identityJSON)
		e.Repo = firstNonEmpty(strings.TrimSpace(e.Repo), repoFromIdentity(e.Identity))
		e.NodeID = firstNonEmpty(strings.TrimSpace(e.NodeID), nodeIDFromIdentity(e.Identity))
		e.DeploymentMode = firstNonEmpty(strings.TrimSpace(e.DeploymentMode), deploymentModeFromIdentity(e.Identity))
		e.MappingRefs = decodeMappingRefs(mappingRefs)
		out = append(out, e)
	}
	return out, rows.Err()
}

func (l *Logger) ListSince(since time.Time, limit int) ([]model.AuditEvent, error) {
	if limit <= 0 || limit > 50000 {
		limit = 5000
	}
	cutoff := since.UTC().Unix()
	rows, err := l.db.Query(`
SELECT id, ts_unix, request_id, session_id, repo, node_id, deployment_mode, protocol, provider, api_key, subject, identity_json, method, action, tool_name, channel, direction, decision, reason, latency_ms, mask_status, unmask_status, mapping_refs, prev_hash, event_hash
FROM audit_events
WHERE ts_unix >= ?
ORDER BY id ASC
LIMIT ?`, cutoff, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]model.AuditEvent, 0, limit)
	for rows.Next() {
		var ts int64
		var decision string
		var channel string
		var direction string
		var identityJSON string
		var mappingRefs string
		var e model.AuditEvent
		if err := rows.Scan(
			&e.RecordID,
			&ts,
			&e.RequestID,
			&e.SessionID,
			&e.Repo,
			&e.NodeID,
			&e.DeploymentMode,
			&e.Protocol,
			&e.Provider,
			&e.APIKey,
			&e.Subject,
			&identityJSON,
			&e.Method,
			&e.Action,
			&e.ToolName,
			&channel,
			&direction,
			&decision,
			&e.Reason,
			&e.LatencyMs,
			&e.MaskStatus,
			&e.UnmaskStatus,
			&mappingRefs,
			&e.PrevHash,
			&e.EventHash,
		); err != nil {
			return nil, err
		}
		e.Timestamp = time.Unix(ts, 0)
		e.Decision = model.Decision(decision)
		e.Channel = model.TrafficChannel(channel)
		e.Direction = model.TrafficDirection(direction)
		e.Action = strings.TrimSpace(e.Action)
		if e.Action == "" {
			e.Action = strings.TrimSpace(e.Method)
		}
		e.Identity = decodeIdentity(identityJSON)
		e.Repo = firstNonEmpty(strings.TrimSpace(e.Repo), repoFromIdentity(e.Identity))
		e.NodeID = firstNonEmpty(strings.TrimSpace(e.NodeID), nodeIDFromIdentity(e.Identity))
		e.DeploymentMode = firstNonEmpty(strings.TrimSpace(e.DeploymentMode), deploymentModeFromIdentity(e.Identity))
		e.MappingRefs = decodeMappingRefs(mappingRefs)
		out = append(out, e)
	}
	return out, rows.Err()
}

func (l *Logger) ExportNDJSON(w io.Writer, limit int) error {
	if limit <= 0 || limit > 500000 {
		limit = 10000
	}
	rows, err := l.db.Query(`
SELECT id, ts_unix, request_id, session_id, repo, node_id, deployment_mode, protocol, provider, api_key, subject, identity_json, method, action, tool_name, channel, direction, decision, reason, latency_ms, mask_status, unmask_status, mapping_refs, prev_hash, event_hash
FROM audit_events
ORDER BY id DESC
LIMIT ?`, limit)
	if err != nil {
		return err
	}
	defer rows.Close()

	enc := json.NewEncoder(w)
	for rows.Next() {
		var ts int64
		var decision string
		var channel string
		var direction string
		var identityJSON string
		var mappingRefs string
		var e model.AuditEvent
		if err := rows.Scan(
			&e.RecordID,
			&ts,
			&e.RequestID,
			&e.SessionID,
			&e.Repo,
			&e.NodeID,
			&e.DeploymentMode,
			&e.Protocol,
			&e.Provider,
			&e.APIKey,
			&e.Subject,
			&identityJSON,
			&e.Method,
			&e.Action,
			&e.ToolName,
			&channel,
			&direction,
			&decision,
			&e.Reason,
			&e.LatencyMs,
			&e.MaskStatus,
			&e.UnmaskStatus,
			&mappingRefs,
			&e.PrevHash,
			&e.EventHash,
		); err != nil {
			return err
		}
		e.Timestamp = time.Unix(ts, 0)
		e.Decision = model.Decision(decision)
		e.Channel = model.TrafficChannel(channel)
		e.Direction = model.TrafficDirection(direction)
		e.Action = strings.TrimSpace(e.Action)
		if e.Action == "" {
			e.Action = strings.TrimSpace(e.Method)
		}
		e.Identity = decodeIdentity(identityJSON)
		e.Repo = firstNonEmpty(strings.TrimSpace(e.Repo), repoFromIdentity(e.Identity))
		e.NodeID = firstNonEmpty(strings.TrimSpace(e.NodeID), nodeIDFromIdentity(e.Identity))
		e.DeploymentMode = firstNonEmpty(strings.TrimSpace(e.DeploymentMode), deploymentModeFromIdentity(e.Identity))
		e.MappingRefs = decodeMappingRefs(mappingRefs)
		if err := enc.Encode(e); err != nil {
			return err
		}
	}
	return rows.Err()
}

func (l *Logger) GetSymbolMapStats() (SymbolMapStats, error) {
	var rows int64
	var minUpdated int64
	var maxUpdated int64
	if err := l.db.QueryRow(`
SELECT COUNT(1), COALESCE(MIN(updated_unix), 0), COALESCE(MAX(updated_unix), 0)
FROM symbol_maps`).Scan(&rows, &minUpdated, &maxUpdated); err != nil {
		return SymbolMapStats{}, err
	}
	stats := SymbolMapStats{
		RowCount:      rows,
		MaxRows:       l.mappingMaxRows,
		RetentionDays: int(l.retention.Hours() / 24),
	}
	if minUpdated > 0 {
		stats.OldestUpdated = time.Unix(minUpdated, 0).UTC().Format(time.RFC3339)
	}
	if maxUpdated > 0 {
		stats.NewestUpdated = time.Unix(maxUpdated, 0).UTC().Format(time.RFC3339)
	}
	return stats, nil
}

func (l *Logger) VerifyChain(limit int) (VerifyResult, error) {
	if limit <= 0 || limit > 500000 {
		limit = 10000
	}

	rows, err := l.db.Query(`
SELECT id, ts_unix, request_id, session_id, repo, node_id, deployment_mode, protocol, provider, api_key, subject, identity_json, method, action, tool_name, channel, direction, decision, reason, latency_ms, mask_status, unmask_status, mapping_refs, prev_hash, event_hash
FROM (
  SELECT id, ts_unix, request_id, session_id, repo, node_id, deployment_mode, protocol, provider, api_key, subject, identity_json, method, action, tool_name, channel, direction, decision, reason, latency_ms, mask_status, unmask_status, mapping_refs, prev_hash, event_hash
  FROM audit_events
  ORDER BY id DESC
  LIMIT ?
) t
ORDER BY id ASC`, limit)
	if err != nil {
		return VerifyResult{}, err
	}
	defer rows.Close()

	result := VerifyResult{
		OK: true,
	}

	anchored := false
	prevHash := ""
	for rows.Next() {
		var ts int64
		var decision string
		var channel string
		var direction string
		var identityJSON string
		var mappingRefs string
		var e model.AuditEvent
		if err := rows.Scan(
			&e.RecordID,
			&ts,
			&e.RequestID,
			&e.SessionID,
			&e.Repo,
			&e.NodeID,
			&e.DeploymentMode,
			&e.Protocol,
			&e.Provider,
			&e.APIKey,
			&e.Subject,
			&identityJSON,
			&e.Method,
			&e.Action,
			&e.ToolName,
			&channel,
			&direction,
			&decision,
			&e.Reason,
			&e.LatencyMs,
			&e.MaskStatus,
			&e.UnmaskStatus,
			&mappingRefs,
			&e.PrevHash,
			&e.EventHash,
		); err != nil {
			return VerifyResult{}, err
		}
		e.Timestamp = time.Unix(ts, 0)
		e.Decision = model.Decision(decision)
		e.Channel = model.TrafficChannel(channel)
		e.Direction = model.TrafficDirection(direction)
		e.Action = strings.TrimSpace(e.Action)
		if e.Action == "" {
			e.Action = strings.TrimSpace(e.Method)
		}
		e.Identity = decodeIdentity(identityJSON)
		e.Repo = firstNonEmpty(strings.TrimSpace(e.Repo), repoFromIdentity(e.Identity))
		e.NodeID = firstNonEmpty(strings.TrimSpace(e.NodeID), nodeIDFromIdentity(e.Identity))
		e.DeploymentMode = firstNonEmpty(strings.TrimSpace(e.DeploymentMode), deploymentModeFromIdentity(e.Identity))
		e.MappingRefs = decodeMappingRefs(mappingRefs)
		result.LastID = e.RecordID

		if e.EventHash == "" {
			result.LegacyRows++
			continue
		}

		expected := hashEventPayload(e.PrevHash, e)
		if e.EventHash != expected {
			result.OK = false
			result.BrokenID = e.RecordID
			return result, nil
		}

		if !anchored {
			result.AnchorID = e.RecordID
			anchored = true
		} else if e.PrevHash != prevHash {
			result.OK = false
			result.BrokenID = e.RecordID
			return result, nil
		}
		prevHash = e.EventHash
		result.Checked++
	}

	if err := rows.Err(); err != nil {
		return VerifyResult{}, err
	}
	return result, nil
}

func initSchema(db *sql.DB) error {
	stmts := []string{
		`PRAGMA journal_mode=WAL;`,
		`PRAGMA synchronous=NORMAL;`,
		`CREATE TABLE IF NOT EXISTS audit_events (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				ts_unix INTEGER NOT NULL,
				request_id TEXT NOT NULL,
				session_id TEXT NOT NULL,
				repo TEXT NOT NULL DEFAULT '',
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
				latency_ms INTEGER NOT NULL,
				mask_status TEXT NOT NULL DEFAULT '',
				unmask_status TEXT NOT NULL DEFAULT '',
				mapping_refs TEXT NOT NULL DEFAULT '',
				prev_hash TEXT NOT NULL DEFAULT '',
				event_hash TEXT NOT NULL DEFAULT ''
			);`,
		`CREATE INDEX IF NOT EXISTS idx_audit_ts ON audit_events(ts_unix);`,
		`CREATE TABLE IF NOT EXISTS symbol_maps (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				session_id TEXT NOT NULL,
				scope_id TEXT NOT NULL,
				raw_symbol TEXT NOT NULL,
				obfuscated_symbol TEXT NOT NULL,
				created_unix INTEGER NOT NULL,
				updated_unix INTEGER NOT NULL,
				UNIQUE(session_id, scope_id, raw_symbol),
				UNIQUE(session_id, scope_id, obfuscated_symbol)
			);`,
		`CREATE INDEX IF NOT EXISTS idx_symbol_maps_updated ON symbol_maps(updated_unix DESC);`,
	}
	for _, stmt := range stmts {
		if _, err := db.Exec(stmt); err != nil {
			return fmt.Errorf("init sqlite schema: %w", err)
		}
	}
	// Backward-compatible migration for older DB files without chain columns.
	alter := []string{
		`ALTER TABLE audit_events ADD COLUMN prev_hash TEXT NOT NULL DEFAULT '';`,
		`ALTER TABLE audit_events ADD COLUMN event_hash TEXT NOT NULL DEFAULT '';`,
		`ALTER TABLE audit_events ADD COLUMN channel TEXT NOT NULL DEFAULT '';`,
		`ALTER TABLE audit_events ADD COLUMN direction TEXT NOT NULL DEFAULT '';`,
		`ALTER TABLE audit_events ADD COLUMN mask_status TEXT NOT NULL DEFAULT '';`,
		`ALTER TABLE audit_events ADD COLUMN unmask_status TEXT NOT NULL DEFAULT '';`,
		`ALTER TABLE audit_events ADD COLUMN mapping_refs TEXT NOT NULL DEFAULT '';`,
		`ALTER TABLE audit_events ADD COLUMN subject TEXT NOT NULL DEFAULT '';`,
		`ALTER TABLE audit_events ADD COLUMN identity_json TEXT NOT NULL DEFAULT '';`,
		`ALTER TABLE audit_events ADD COLUMN protocol TEXT NOT NULL DEFAULT '';`,
		`ALTER TABLE audit_events ADD COLUMN provider TEXT NOT NULL DEFAULT '';`,
		`ALTER TABLE audit_events ADD COLUMN api_key TEXT NOT NULL DEFAULT '';`,
		`ALTER TABLE audit_events ADD COLUMN repo TEXT NOT NULL DEFAULT '';`,
		`ALTER TABLE audit_events ADD COLUMN node_id TEXT NOT NULL DEFAULT '';`,
		`ALTER TABLE audit_events ADD COLUMN deployment_mode TEXT NOT NULL DEFAULT '';`,
		`ALTER TABLE audit_events ADD COLUMN action TEXT NOT NULL DEFAULT '';`,
	}
	for _, stmt := range alter {
		if _, err := db.Exec(stmt); err != nil && !isDuplicateColumnError(err) {
			return fmt.Errorf("init sqlite schema: %w", err)
		}
	}
	return nil
}

func (l *Logger) writerLoop() {
	defer l.wg.Done()
	for {
		select {
		case <-l.stopCh:
			l.drain()
			return
		case e := <-l.ch:
			_ = l.insert(e)
		}
	}
}

func (l *Logger) drain() {
	for {
		select {
		case e := <-l.ch:
			_ = l.insert(e)
		default:
			return
		}
	}
}

func (l *Logger) insert(e model.AuditEvent) error {
	if e.Timestamp.IsZero() {
		e.Timestamp = time.Now()
	}
	e.PrevHash = l.lastHash
	e.EventHash = hashEventPayload(e.PrevHash, e)

	_, err := l.db.Exec(`
INSERT INTO audit_events (
	ts_unix, request_id, session_id, repo, node_id, deployment_mode, protocol, provider, api_key, subject, identity_json, method, action, tool_name, channel, direction, decision, reason, latency_ms, mask_status, unmask_status, mapping_refs, prev_hash, event_hash
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		e.Timestamp.Unix(),
		e.RequestID,
		e.SessionID,
		firstNonEmpty(strings.TrimSpace(e.Repo), repoFromIdentity(e.Identity)),
		firstNonEmpty(strings.TrimSpace(e.NodeID), nodeIDFromIdentity(e.Identity)),
		firstNonEmpty(strings.TrimSpace(e.DeploymentMode), deploymentModeFromIdentity(e.Identity)),
		strings.TrimSpace(e.Protocol),
		strings.TrimSpace(e.Provider),
		strings.TrimSpace(e.APIKey),
		e.Subject,
		encodeIdentity(e.Identity),
		e.Method,
		firstNonEmpty(strings.TrimSpace(e.Action), strings.TrimSpace(e.Method)),
		e.ToolName,
		string(e.Channel),
		string(e.Direction),
		string(e.Decision),
		e.Reason,
		e.LatencyMs,
		e.MaskStatus,
		e.UnmaskStatus,
		encodeMappingRefs(e.MappingRefs),
		e.PrevHash,
		e.EventHash,
	)
	if err == nil {
		l.lastHash = e.EventHash
		l.hookMu.RLock()
		hook := l.insertHook
		l.hookMu.RUnlock()
		if hook != nil {
			hook(e)
		}
	}
	return err
}

func (l *Logger) pruneLoop() {
	defer l.wg.Done()
	ticker := time.NewTicker(1 * time.Hour)
	defer ticker.Stop()

	for {
		select {
		case <-l.stopCh:
			return
		case <-ticker.C:
			_ = l.prune()
		}
	}
}

func (l *Logger) prune() error {
	cutoff := int64(0)
	if l.retention > 0 {
		cutoff = time.Now().Add(-l.retention).Unix()
		if _, err := l.db.Exec(`DELETE FROM audit_events WHERE ts_unix < ?`, cutoff); err != nil {
			return err
		}
		if _, err := l.db.Exec(`DELETE FROM symbol_maps WHERE updated_unix < ?`, cutoff); err != nil {
			return err
		}
	}

	if err := l.pruneSymbolMapRowCap(); err != nil {
		return err
	}

	if l.maxSizeBytes <= 0 {
		return nil
	}
	stat, err := os.Stat(l.sqlitePath)
	if err != nil {
		return err
	}
	for stat.Size() > l.maxSizeBytes {
		deletedRows := int64(0)
		if res, err := l.db.Exec(`DELETE FROM audit_events WHERE id IN (
			SELECT id FROM audit_events ORDER BY id ASC LIMIT 1000
		)`); err != nil {
			return err
		} else if n, err := res.RowsAffected(); err == nil {
			deletedRows += n
		}
		if res, err := l.db.Exec(`DELETE FROM symbol_maps WHERE id IN (
			SELECT id FROM symbol_maps ORDER BY updated_unix ASC, id ASC LIMIT 1000
		)`); err != nil {
			return err
		} else if n, err := res.RowsAffected(); err == nil {
			deletedRows += n
		}
		if _, err := l.db.Exec(`VACUUM`); err != nil {
			return err
		}
		stat, err = os.Stat(l.sqlitePath)
		if err != nil {
			return err
		}
		if deletedRows == 0 {
			break
		}
	}
	if cutoff > 0 {
		// Best effort compaction for retention-based deletes.
		_, _ = l.db.Exec(`VACUUM`)
	}
	return nil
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

func (l *Logger) pruneSymbolMapRowCap() error {
	if l.mappingMaxRows <= 0 {
		return nil
	}
	var rows int
	if err := l.db.QueryRow(`SELECT COUNT(1) FROM symbol_maps`).Scan(&rows); err != nil {
		return err
	}
	if rows <= l.mappingMaxRows {
		return nil
	}
	toDelete := rows - l.mappingMaxRows
	_, err := l.db.Exec(`DELETE FROM symbol_maps WHERE id IN (
		SELECT id FROM symbol_maps ORDER BY updated_unix ASC, id ASC LIMIT ?
	)`, toDelete)
	return err
}

func deriveMappingRowCap(maxSizeGB int64) int {
	if maxSizeGB <= 0 {
		return 200000
	}
	if maxSizeGB > 1_000_000 {
		maxSizeGB = 1_000_000
	}
	capRows := int(maxSizeGB * 50000)
	if capRows < 5000 {
		capRows = 5000
	}
	return capRows
}

func loadLastHash(db *sql.DB) (string, error) {
	var h string
	err := db.QueryRow(`SELECT event_hash FROM audit_events ORDER BY id DESC LIMIT 1`).Scan(&h)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", nil
		}
		// Compatible with an empty table without rows.
		if strings.Contains(strings.ToLower(err.Error()), "no rows") {
			return "", nil
		}
		return "", err
	}
	return strings.TrimSpace(h), nil
}

func isDuplicateColumnError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "duplicate column name")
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
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	var refs []string
	if err := json.Unmarshal([]byte(raw), &refs); err == nil {
		return refs
	}
	return nil
}

func encodeIdentity(identity map[string]string) string {
	if len(identity) == 0 {
		return ""
	}
	data, err := json.Marshal(identity)
	if err != nil {
		return ""
	}
	return string(data)
}

func decodeIdentity(raw string) map[string]string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	var identity map[string]string
	if err := json.Unmarshal([]byte(raw), &identity); err == nil {
		return identity
	}
	return nil
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func hashEventPayload(prevHash string, e model.AuditEvent) string {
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

type auditEventScanner interface {
	Scan(dest ...any) error
}

func (l *Logger) GetByRequestID(requestID string) (model.AuditEvent, error) {
	requestID = strings.TrimSpace(requestID)
	if requestID == "" {
		return model.AuditEvent{}, errors.New("request id is required")
	}
	row := l.db.QueryRow(`
SELECT id, ts_unix, request_id, session_id, repo, node_id, deployment_mode, protocol, provider, api_key, subject, identity_json, method, action, tool_name, channel, direction, decision, reason, latency_ms, mask_status, unmask_status, mapping_refs, prev_hash, event_hash
FROM audit_events
WHERE request_id = ?
ORDER BY id DESC
LIMIT 1`, requestID)
	return scanAuditEvent(row)
}

func (l *Logger) GetByRecordID(recordID int64) (model.AuditEvent, error) {
	if recordID <= 0 {
		return model.AuditEvent{}, errors.New("record id is required")
	}
	row := l.db.QueryRow(`
SELECT id, ts_unix, request_id, session_id, repo, node_id, deployment_mode, protocol, provider, api_key, subject, identity_json, method, action, tool_name, channel, direction, decision, reason, latency_ms, mask_status, unmask_status, mapping_refs, prev_hash, event_hash
FROM audit_events
WHERE id = ?`, recordID)
	return scanAuditEvent(row)
}

func scanAuditEvent(scanner auditEventScanner) (model.AuditEvent, error) {
	var ts int64
	var decision string
	var channel string
	var direction string
	var identityJSON string
	var mappingRefs string
	var e model.AuditEvent
	if err := scanner.Scan(
		&e.RecordID,
		&ts,
		&e.RequestID,
		&e.SessionID,
		&e.Repo,
		&e.NodeID,
		&e.DeploymentMode,
		&e.Protocol,
		&e.Provider,
		&e.APIKey,
		&e.Subject,
		&identityJSON,
		&e.Method,
		&e.Action,
		&e.ToolName,
		&channel,
		&direction,
		&decision,
		&e.Reason,
		&e.LatencyMs,
		&e.MaskStatus,
		&e.UnmaskStatus,
		&mappingRefs,
		&e.PrevHash,
		&e.EventHash,
	); err != nil {
		return model.AuditEvent{}, err
	}
	e.Timestamp = time.Unix(ts, 0)
	e.Decision = model.Decision(decision)
	e.Channel = model.TrafficChannel(channel)
	e.Direction = model.TrafficDirection(direction)
	e.Action = strings.TrimSpace(e.Action)
	if e.Action == "" {
		e.Action = strings.TrimSpace(e.Method)
	}
	e.Identity = decodeIdentity(identityJSON)
	e.Repo = firstNonEmpty(strings.TrimSpace(e.Repo), repoFromIdentity(e.Identity))
	e.NodeID = firstNonEmpty(strings.TrimSpace(e.NodeID), nodeIDFromIdentity(e.Identity))
	e.DeploymentMode = firstNonEmpty(strings.TrimSpace(e.DeploymentMode), deploymentModeFromIdentity(e.Identity))
	e.MappingRefs = decodeMappingRefs(mappingRefs)
	return e, nil
}

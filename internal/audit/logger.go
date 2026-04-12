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
	db           *sql.DB
	sqlitePath   string
	retention    time.Duration
	maxSizeBytes int64

	ch       chan model.AuditEvent
	stopCh   chan struct{}
	wg       sync.WaitGroup
	lastHash string
}

type VerifyResult struct {
	OK         bool  `json:"ok"`
	Checked    int   `json:"checked"`
	LegacyRows int   `json:"legacy_rows"`
	AnchorID   int64 `json:"anchor_id"`
	LastID     int64 `json:"last_id"`
	BrokenID   int64 `json:"broken_id,omitempty"`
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
		db:           db,
		sqlitePath:   sqlitePath,
		retention:    time.Duration(retentionDays) * 24 * time.Hour,
		maxSizeBytes: maxSizeGB * 1024 * 1024 * 1024,
		ch:           make(chan model.AuditEvent, buffer),
		stopCh:       make(chan struct{}),
		lastHash:     lastHash,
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

func (l *Logger) Ping(ctx context.Context) error {
	return l.db.PingContext(ctx)
}

func (l *Logger) ListRecent(limit int) ([]model.AuditEvent, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := l.db.Query(`
SELECT id, ts_unix, request_id, session_id, method, tool_name, decision, reason, latency_ms, prev_hash, event_hash
FROM (
  SELECT id, ts_unix, request_id, session_id, method, tool_name, decision, reason, latency_ms, prev_hash, event_hash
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
		var e model.AuditEvent
		if err := rows.Scan(&e.RecordID, &ts, &e.RequestID, &e.SessionID, &e.Method, &e.ToolName, &decision, &e.Reason, &e.LatencyMs, &e.PrevHash, &e.EventHash); err != nil {
			return nil, err
		}
		e.Timestamp = time.Unix(ts, 0)
		e.Decision = model.Decision(decision)
		out = append(out, e)
	}
	return out, rows.Err()
}

func (l *Logger) ExportNDJSON(w io.Writer, limit int) error {
	if limit <= 0 || limit > 500000 {
		limit = 10000
	}
	rows, err := l.db.Query(`
SELECT id, ts_unix, request_id, session_id, method, tool_name, decision, reason, latency_ms, prev_hash, event_hash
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
		var e model.AuditEvent
		if err := rows.Scan(&e.RecordID, &ts, &e.RequestID, &e.SessionID, &e.Method, &e.ToolName, &decision, &e.Reason, &e.LatencyMs, &e.PrevHash, &e.EventHash); err != nil {
			return err
		}
		e.Timestamp = time.Unix(ts, 0)
		e.Decision = model.Decision(decision)
		if err := enc.Encode(e); err != nil {
			return err
		}
	}
	return rows.Err()
}

func (l *Logger) VerifyChain(limit int) (VerifyResult, error) {
	if limit <= 0 || limit > 500000 {
		limit = 10000
	}

	rows, err := l.db.Query(`
SELECT id, ts_unix, request_id, session_id, method, tool_name, decision, reason, latency_ms, prev_hash, event_hash
FROM (
  SELECT id, ts_unix, request_id, session_id, method, tool_name, decision, reason, latency_ms, prev_hash, event_hash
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
		var e model.AuditEvent
		if err := rows.Scan(&e.RecordID, &ts, &e.RequestID, &e.SessionID, &e.Method, &e.ToolName, &decision, &e.Reason, &e.LatencyMs, &e.PrevHash, &e.EventHash); err != nil {
			return VerifyResult{}, err
		}
		e.Timestamp = time.Unix(ts, 0)
		e.Decision = model.Decision(decision)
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
			method TEXT NOT NULL,
			tool_name TEXT NOT NULL,
			decision TEXT NOT NULL,
			reason TEXT NOT NULL,
			latency_ms INTEGER NOT NULL,
			prev_hash TEXT NOT NULL DEFAULT '',
			event_hash TEXT NOT NULL DEFAULT ''
		);`,
		`CREATE INDEX IF NOT EXISTS idx_audit_ts ON audit_events(ts_unix);`,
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
	ts_unix, request_id, session_id, method, tool_name, decision, reason, latency_ms, prev_hash, event_hash
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		e.Timestamp.Unix(),
		e.RequestID,
		e.SessionID,
		e.Method,
		e.ToolName,
		string(e.Decision),
		e.Reason,
		e.LatencyMs,
		e.PrevHash,
		e.EventHash,
	)
	if err == nil {
		l.lastHash = e.EventHash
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
	if l.retention > 0 {
		cutoff := time.Now().Add(-l.retention).Unix()
		if _, err := l.db.Exec(`DELETE FROM audit_events WHERE ts_unix < ?`, cutoff); err != nil {
			return err
		}
	}

	if l.maxSizeBytes <= 0 {
		return nil
	}
	stat, err := os.Stat(l.sqlitePath)
	if err != nil {
		return err
	}
	for stat.Size() > l.maxSizeBytes {
		if _, err := l.db.Exec(`DELETE FROM audit_events WHERE id IN (
			SELECT id FROM audit_events ORDER BY id ASC LIMIT 1000
		)`); err != nil {
			return err
		}
		if _, err := l.db.Exec(`VACUUM`); err != nil {
			return err
		}
		stat, err = os.Stat(l.sqlitePath)
		if err != nil {
			return err
		}
	}
	return nil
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

func hashEventPayload(prevHash string, e model.AuditEvent) string {
	body, _ := json.Marshal(struct {
		TSUnix    int64  `json:"ts_unix"`
		RequestID string `json:"request_id"`
		SessionID string `json:"session_id"`
		Method    string `json:"method"`
		ToolName  string `json:"tool_name"`
		Decision  string `json:"decision"`
		Reason    string `json:"reason"`
		LatencyMs int64  `json:"latency_ms"`
	}{
		TSUnix:    e.Timestamp.Unix(),
		RequestID: e.RequestID,
		SessionID: e.SessionID,
		Method:    e.Method,
		ToolName:  e.ToolName,
		Decision:  string(e.Decision),
		Reason:    e.Reason,
		LatencyMs: e.LatencyMs,
	})
	sum := sha256.Sum256(append([]byte(prevHash), body...))
	return hex.EncodeToString(sum[:])
}

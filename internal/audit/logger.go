package audit

import (
	"context"
	"database/sql"
	"fmt"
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

	ch     chan model.AuditEvent
	stopCh chan struct{}
	wg     sync.WaitGroup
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

	l := &Logger{
		db:           db,
		sqlitePath:   sqlitePath,
		retention:    time.Duration(retentionDays) * 24 * time.Hour,
		maxSizeBytes: maxSizeGB * 1024 * 1024 * 1024,
		ch:           make(chan model.AuditEvent, buffer),
		stopCh:       make(chan struct{}),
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

func (l *Logger) ListRecent(limit int) ([]model.AuditEvent, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := l.db.Query(`
SELECT ts_unix, request_id, session_id, method, tool_name, decision, reason, latency_ms
FROM audit_events
ORDER BY id DESC
LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]model.AuditEvent, 0, limit)
	for rows.Next() {
		var ts int64
		var decision string
		var e model.AuditEvent
		if err := rows.Scan(&ts, &e.RequestID, &e.SessionID, &e.Method, &e.ToolName, &decision, &e.Reason, &e.LatencyMs); err != nil {
			return nil, err
		}
		e.Timestamp = time.Unix(ts, 0)
		e.Decision = model.Decision(decision)
		out = append(out, e)
	}
	return out, rows.Err()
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
			latency_ms INTEGER NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_audit_ts ON audit_events(ts_unix);`,
	}
	for _, stmt := range stmts {
		if _, err := db.Exec(stmt); err != nil {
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
	_, err := l.db.Exec(`
INSERT INTO audit_events (
	ts_unix, request_id, session_id, method, tool_name, decision, reason, latency_ms
) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		e.Timestamp.Unix(),
		e.RequestID,
		e.SessionID,
		e.Method,
		e.ToolName,
		string(e.Decision),
		e.Reason,
		e.LatencyMs,
	)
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

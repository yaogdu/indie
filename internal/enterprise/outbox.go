package enterprise

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"

	"indie/internal/model"
)

type OutboxConfig struct {
	SQLitePath     string
	MaxRecords     int
	MaxBytes       int64
	SendEndpoint   string
	BatchSize      int
	SendInterval   time.Duration
	RequestTimeout time.Duration
	HTTPClient     *http.Client
}

type OutboxStats struct {
	Depth        int
	PendingBytes int64
	Retries      int64
	Overflow     int64
	LastAckAt    time.Time
}

type Outbox struct {
	mu sync.RWMutex

	db     *sql.DB
	cfg    OutboxConfig
	client *http.Client

	overflow  int64
	retries   int64
	lastAckAt time.Time
	onStats   func(OutboxStats)
}

type outboxRecord struct {
	ID        int64
	EventHash string
	EventUUID string
	Decision  string
	Payload   string
}

type outboxBatchRequest struct {
	Records []outboxBatchRecord `json:"records"`
}

type outboxBatchRecord struct {
	EventHash string          `json:"event_hash"`
	EventUUID string          `json:"event_uuid"`
	Decision  string          `json:"decision"`
	Payload   json.RawMessage `json:"payload"`
}

type outboxBatchResponse struct {
	AckedHashes []string `json:"acked_hashes"`
}

func NewOutbox(cfg OutboxConfig) (*Outbox, error) {
	if strings.TrimSpace(cfg.SQLitePath) == "" {
		return nil, errors.New("outbox sqlite path is required")
	}
	if cfg.MaxRecords <= 0 {
		cfg.MaxRecords = 100000
	}
	if cfg.MaxBytes <= 0 {
		cfg.MaxBytes = 500 * 1024 * 1024
	}
	if cfg.BatchSize <= 0 {
		cfg.BatchSize = 200
	}
	if cfg.SendInterval <= 0 {
		cfg.SendInterval = 2 * time.Second
	}
	if cfg.RequestTimeout <= 0 {
		cfg.RequestTimeout = 5 * time.Second
	}
	if err := os.MkdirAll(filepath.Dir(cfg.SQLitePath), 0o755); err != nil {
		return nil, fmt.Errorf("create outbox sqlite dir: %w", err)
	}
	db, err := sql.Open("sqlite", cfg.SQLitePath)
	if err != nil {
		return nil, fmt.Errorf("open outbox sqlite: %w", err)
	}
	db.SetMaxOpenConns(1)
	if err := initOutboxSchema(db); err != nil {
		_ = db.Close()
		return nil, err
	}
	ob := &Outbox{db: db, cfg: cfg}
	if cfg.HTTPClient != nil {
		ob.client = cfg.HTTPClient
	} else {
		ob.client = &http.Client{Timeout: cfg.RequestTimeout}
	}
	return ob, nil
}

func initOutboxSchema(db *sql.DB) error {
	stmts := []string{
		`PRAGMA journal_mode=WAL;`,
		`CREATE TABLE IF NOT EXISTS enterprise_outbox (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			event_hash TEXT NOT NULL,
			event_uuid TEXT NOT NULL,
			decision TEXT NOT NULL,
			payload_json TEXT NOT NULL,
			size_bytes INTEGER NOT NULL,
			created_unix INTEGER NOT NULL,
			last_attempt_unix INTEGER NOT NULL DEFAULT 0,
			retry_count INTEGER NOT NULL DEFAULT 0
		);`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_enterprise_outbox_hash ON enterprise_outbox(event_hash);`,
		`CREATE INDEX IF NOT EXISTS idx_enterprise_outbox_created ON enterprise_outbox(created_unix, id);`,
	}
	for _, stmt := range stmts {
		if _, err := db.Exec(stmt); err != nil {
			return fmt.Errorf("init enterprise outbox schema: %w", err)
		}
	}
	return nil
}

func (o *Outbox) Close() error {
	if o == nil || o.db == nil {
		return nil
	}
	return o.db.Close()
}

func (o *Outbox) SetStatsHook(hook func(OutboxStats)) {
	o.mu.Lock()
	o.onStats = hook
	o.mu.Unlock()
}

func (o *Outbox) Enqueue(event model.AuditEvent) {
	if o == nil {
		return
	}
	payload, err := json.Marshal(event)
	if err != nil {
		return
	}
	eventHash := strings.TrimSpace(event.EventHash)
	if eventHash == "" {
		sum := sha256.Sum256(payload)
		eventHash = hex.EncodeToString(sum[:])
	}
	eventUUID := strings.TrimSpace(event.RequestID)
	if eventUUID == "" {
		eventUUID = eventHash
	}
	decision := strings.TrimSpace(string(event.Decision))
	if decision == "" {
		decision = string(model.Allow)
	}
	_, _ = o.db.Exec(`
INSERT OR IGNORE INTO enterprise_outbox (
	event_hash, event_uuid, decision, payload_json, size_bytes, created_unix
) VALUES (?, ?, ?, ?, ?, ?)
`, eventHash, eventUUID, decision, string(payload), len(payload), time.Now().Unix())
	_ = o.enforceQuota()
	o.publishStats()
}

func (o *Outbox) Start(ctx context.Context) {
	if o == nil {
		return
	}
	ticker := time.NewTicker(o.cfg.SendInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			o.flushOnce(ctx)
		}
	}
}

func (o *Outbox) flushOnce(ctx context.Context) {
	if strings.TrimSpace(o.cfg.SendEndpoint) == "" {
		o.publishStats()
		return
	}
	records, err := o.nextBatch(o.cfg.BatchSize)
	if err != nil || len(records) == 0 {
		o.publishStats()
		return
	}

	batch := outboxBatchRequest{Records: make([]outboxBatchRecord, 0, len(records))}
	ids := make([]int64, 0, len(records))
	for _, r := range records {
		ids = append(ids, r.ID)
		batch.Records = append(batch.Records, outboxBatchRecord{
			EventHash: r.EventHash,
			EventUUID: r.EventUUID,
			Decision:  r.Decision,
			Payload:   json.RawMessage(r.Payload),
		})
	}
	raw, _ := json.Marshal(batch)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, o.cfg.SendEndpoint, bytes.NewReader(raw))
	if err != nil {
		o.markRetried(ids)
		o.publishStats()
		return
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := o.client.Do(req)
	if err != nil {
		o.markRetried(ids)
		o.publishStats()
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		o.markRetried(ids)
		o.publishStats()
		return
	}

	var ack outboxBatchResponse
	_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&ack)
	acked := ack.AckedHashes
	if len(acked) == 0 {
		acked = make([]string, 0, len(records))
		for _, r := range records {
			acked = append(acked, r.EventHash)
		}
	}
	if len(acked) > 0 {
		_ = o.deleteAcked(acked)
		o.mu.Lock()
		o.lastAckAt = time.Now()
		o.mu.Unlock()
	}
	o.publishStats()
}

func (o *Outbox) nextBatch(limit int) ([]outboxRecord, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := o.db.Query(`
SELECT id, event_hash, event_uuid, decision, payload_json
FROM enterprise_outbox
ORDER BY created_unix ASC, id ASC
LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]outboxRecord, 0, limit)
	for rows.Next() {
		var r outboxRecord
		if err := rows.Scan(&r.ID, &r.EventHash, &r.EventUUID, &r.Decision, &r.Payload); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (o *Outbox) deleteAcked(hashes []string) error {
	if len(hashes) == 0 {
		return nil
	}
	query := `DELETE FROM enterprise_outbox WHERE event_hash IN (` + strings.TrimRight(strings.Repeat("?,", len(hashes)), ",") + `)`
	args := make([]any, len(hashes))
	for i, h := range hashes {
		args[i] = h
	}
	_, err := o.db.Exec(query, args...)
	return err
}

func (o *Outbox) markRetried(ids []int64) {
	if len(ids) == 0 {
		return
	}
	query := `UPDATE enterprise_outbox SET retry_count = retry_count + 1, last_attempt_unix = ? WHERE id IN (` + strings.TrimRight(strings.Repeat("?,", len(ids)), ",") + `)`
	args := make([]any, 0, len(ids)+1)
	args = append(args, time.Now().Unix())
	for _, id := range ids {
		args = append(args, id)
	}
	_, _ = o.db.Exec(query, args...)
	o.mu.Lock()
	o.retries += int64(len(ids))
	o.mu.Unlock()
}

func (o *Outbox) enforceQuota() error {
	for {
		count, totalBytes, err := o.currentUsage()
		if err != nil {
			return err
		}
		if count <= o.cfg.MaxRecords && totalBytes <= o.cfg.MaxBytes {
			return nil
		}
		deleted, err := o.evictOldestByDecision(string(model.Allow), 1)
		if err != nil {
			return err
		}
		if deleted == 0 {
			deleted, err = o.evictOldestAny(1)
			if err != nil {
				return err
			}
			if deleted == 0 {
				return nil
			}
		}
		o.mu.Lock()
		o.overflow += int64(deleted)
		o.mu.Unlock()
	}
}

func (o *Outbox) evictOldestByDecision(decision string, limit int) (int64, error) {
	if limit <= 0 {
		limit = 64
	}
	res, err := o.db.Exec(`
DELETE FROM enterprise_outbox
WHERE id IN (
	SELECT id FROM enterprise_outbox
	WHERE decision = ?
	ORDER BY created_unix ASC, id ASC
	LIMIT ?
)`, decision, limit)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return n, nil
}

func (o *Outbox) evictOldestAny(limit int) (int64, error) {
	if limit <= 0 {
		limit = 64
	}
	res, err := o.db.Exec(`
DELETE FROM enterprise_outbox
WHERE id IN (
	SELECT id FROM enterprise_outbox
	ORDER BY created_unix ASC, id ASC
	LIMIT ?
)`, limit)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return n, nil
}

func (o *Outbox) currentUsage() (int, int64, error) {
	var count int
	var total int64
	if err := o.db.QueryRow(`
SELECT COUNT(1), COALESCE(SUM(size_bytes), 0)
FROM enterprise_outbox`).Scan(&count, &total); err != nil {
		return 0, 0, err
	}
	return count, total, nil
}

func (o *Outbox) Stats() OutboxStats {
	count, total, _ := o.currentUsage()
	o.mu.RLock()
	defer o.mu.RUnlock()
	return OutboxStats{
		Depth:        count,
		PendingBytes: total,
		Retries:      o.retries,
		Overflow:     o.overflow,
		LastAckAt:    o.lastAckAt,
	}
}

func (o *Outbox) publishStats() {
	stats := o.Stats()
	o.mu.RLock()
	hook := o.onStats
	o.mu.RUnlock()
	if hook != nil {
		hook(stats)
	}
}

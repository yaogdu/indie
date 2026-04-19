package approval

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"

	"indie/internal/model"
)

var (
	ErrNotFound = errors.New("approval request not found")
	ErrNonce    = errors.New("invalid nonce")
	ErrExpired  = errors.New("approval request expired")
	ErrResolved = errors.New("approval request already resolved")
	ErrTimeout  = errors.New("approval wait timeout")
)

type Status string

const (
	StatusPending  Status = "PENDING"
	StatusApproved Status = "APPROVED"
	StatusDenied   Status = "DENIED"
	StatusExpired  Status = "EXPIRED"
)

type Pending struct {
	RequestID string    `json:"request_id"`
	Nonce     string    `json:"nonce,omitempty"`
	SessionID string    `json:"session_id"`
	ToolName  string    `json:"tool_name"`
	Reason    string    `json:"reason"`
	Status    Status    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	ExpiresAt time.Time `json:"expires_at"`
}

type Store struct {
	mu    sync.RWMutex
	items map[string]*entry

	db                *sql.DB
	resolvedRetention time.Duration

	stopCh chan struct{}
	wg     sync.WaitGroup
}

type entry struct {
	pending  Pending
	resolved bool
	decision model.Decision
	ch       chan model.Decision
}

type StoreOptions struct {
	SQLitePath        string
	ResolvedRetention time.Duration
}

type HistoryFilter struct {
	Limit       int
	Statuses    []Status
	UpdatedFrom time.Time
	UpdatedTo   time.Time
}

func NewStore() *Store {
	s, err := NewStoreWithOptions(StoreOptions{})
	if err != nil {
		// In-memory fallback should always succeed.
		fallback := &Store{
			items:             make(map[string]*entry, 256),
			resolvedRetention: 7 * 24 * time.Hour,
			stopCh:            make(chan struct{}),
		}
		fallback.wg.Add(1)
		go fallback.janitor()
		return fallback
	}
	return s
}

func NewStoreWithSQLite(sqlitePath string) (*Store, error) {
	return NewStoreWithOptions(StoreOptions{
		SQLitePath: sqlitePath,
	})
}

func NewStoreWithOptions(opts StoreOptions) (*Store, error) {
	retention := opts.ResolvedRetention
	if retention <= 0 {
		retention = 7 * 24 * time.Hour
	}
	s := &Store{
		items:             make(map[string]*entry, 256),
		resolvedRetention: retention,
		stopCh:            make(chan struct{}),
	}
	if strings.TrimSpace(opts.SQLitePath) != "" {
		if err := os.MkdirAll(filepath.Dir(opts.SQLitePath), 0o755); err != nil {
			return nil, fmt.Errorf("create approval sqlite directory: %w", err)
		}
		db, err := sql.Open("sqlite", opts.SQLitePath)
		if err != nil {
			return nil, fmt.Errorf("open approval sqlite: %w", err)
		}
		db.SetMaxOpenConns(1)
		if err := initSchema(db); err != nil {
			_ = db.Close()
			return nil, err
		}
		s.db = db
		if err := s.loadFromDB(); err != nil {
			_ = db.Close()
			return nil, err
		}
	}
	s.wg.Add(1)
	go s.janitor()
	return s, nil
}

func (s *Store) Close() {
	close(s.stopCh)
	s.wg.Wait()
	if s.db != nil {
		_ = s.db.Close()
	}
}

func (s *Store) Create(call *model.ToolCall, reason string, timeout time.Duration) (Pending, error) {
	if call == nil {
		return Pending{}, errors.New("nil tool call")
	}
	now := time.Now()
	reqID := call.RequestID
	if reqID == "" {
		reqID = randHex(8)
	}
	p := Pending{
		RequestID: reqID,
		Nonce:     randHex(8),
		SessionID: call.SessionID,
		ToolName:  call.ToolName,
		Reason:    reason,
		Status:    StatusPending,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if timeout > 0 {
		p.ExpiresAt = now.Add(timeout)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	e := &entry{
		pending: p,
		ch:      make(chan model.Decision, 1),
	}
	s.items[p.RequestID] = e
	if err := s.upsertLocked(e); err != nil {
		delete(s.items, p.RequestID)
		return Pending{}, err
	}
	return p, nil
}

func (s *Store) Wait(requestID string, timeout time.Duration) (model.Decision, Pending, error) {
	s.mu.RLock()
	e, ok := s.items[requestID]
	s.mu.RUnlock()
	if !ok {
		return model.Deny, Pending{}, ErrNotFound
	}

	if timeout <= 0 {
		d := <-e.ch
		s.mu.RLock()
		cur := e.pending
		s.mu.RUnlock()
		return d, cur, nil
	}

	select {
	case d := <-e.ch:
		s.mu.RLock()
		cur := e.pending
		s.mu.RUnlock()
		return d, cur, nil
	case <-time.After(timeout):
		s.mu.Lock()
		defer s.mu.Unlock()
		cur, ok := s.items[requestID]
		if !ok {
			return model.Deny, Pending{}, ErrNotFound
		}
		if cur.resolved {
			return cur.decision, cur.pending, nil
		}
		cur.resolved = true
		cur.decision = model.Deny
		cur.pending.Status = StatusExpired
		cur.pending.UpdatedAt = time.Now()
		if err := s.upsertLocked(cur); err != nil {
			return model.Deny, cur.pending, err
		}
		return model.Deny, cur.pending, ErrTimeout
	}
}

func (s *Store) Resolve(requestID, nonce string, decision model.Decision) (Pending, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	e, ok := s.items[requestID]
	if !ok {
		return Pending{}, ErrNotFound
	}
	if e.pending.Nonce != nonce {
		return Pending{}, ErrNonce
	}
	if !e.pending.ExpiresAt.IsZero() && time.Now().After(e.pending.ExpiresAt) {
		e.pending.Status = StatusExpired
		e.pending.UpdatedAt = time.Now()
		e.resolved = true
		e.decision = model.Deny
		return e.pending, ErrExpired
	}
	if e.resolved {
		return e.pending, ErrResolved
	}

	switch decision {
	case model.Allow:
		e.pending.Status = StatusApproved
	case model.Deny:
		e.pending.Status = StatusDenied
	default:
		return Pending{}, errors.New("invalid approval decision")
	}
	e.pending.UpdatedAt = time.Now()
	e.resolved = true
	e.decision = decision
	if err := s.upsertLocked(e); err != nil {
		return Pending{}, err
	}
	select {
	case e.ch <- decision:
	default:
	}
	return e.pending, nil
}

func (s *Store) ListPending(limit int) []Pending {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	now := time.Now()

	s.mu.RLock()
	items := make([]Pending, 0, len(s.items))
	for _, e := range s.items {
		if e.pending.Status != StatusPending {
			continue
		}
		if e.pending.ExpiresAt.IsZero() || now.Before(e.pending.ExpiresAt) {
			items = append(items, e.pending)
		}
	}
	s.mu.RUnlock()

	sort.Slice(items, func(i, j int) bool {
		return items[i].CreatedAt.After(items[j].CreatedAt)
	})
	if len(items) > limit {
		items = items[:limit]
	}
	return items
}

func (s *Store) ListHistory(limit int) []Pending {
	return s.QueryHistory(HistoryFilter{Limit: limit})
}

func (s *Store) QueryHistory(filter HistoryFilter) []Pending {
	limit := filter.Limit
	if limit <= 0 {
		limit = 100
	} else if limit > 50000 {
		limit = 50000
	}

	statusSet := make(map[Status]struct{}, len(filter.Statuses))
	for _, status := range filter.Statuses {
		if status == "" {
			continue
		}
		statusSet[status] = struct{}{}
	}
	from := filter.UpdatedFrom
	to := filter.UpdatedTo
	if !from.IsZero() && !to.IsZero() && to.Before(from) {
		return []Pending{}
	}

	s.mu.RLock()
	items := make([]Pending, 0, len(s.items))
	for _, e := range s.items {
		p := e.pending
		if p.Status == StatusPending {
			continue
		}
		if len(statusSet) > 0 {
			if _, ok := statusSet[p.Status]; !ok {
				continue
			}
		}
		if !from.IsZero() && p.UpdatedAt.Before(from) {
			continue
		}
		if !to.IsZero() && p.UpdatedAt.After(to) {
			continue
		}
		items = append(items, p)
	}
	s.mu.RUnlock()

	sort.Slice(items, func(i, j int) bool {
		return items[i].UpdatedAt.After(items[j].UpdatedAt)
	})
	if len(items) > limit {
		items = items[:limit]
	}
	return items
}

func (s *Store) janitor() {
	defer s.wg.Done()
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-s.stopCh:
			return
		case now := <-ticker.C:
			s.cleanup(now)
		}
	}
}

func (s *Store) cleanup(now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, e := range s.items {
		if e.pending.Status == StatusPending && !e.pending.ExpiresAt.IsZero() && now.After(e.pending.ExpiresAt) {
			e.pending.Status = StatusExpired
			e.pending.UpdatedAt = now
			e.resolved = true
			e.decision = model.Deny
			_ = s.upsertLocked(e)
		}
		if e.resolved && now.Sub(e.pending.UpdatedAt) > s.resolvedRetention {
			_ = s.deleteLocked(id)
			delete(s.items, id)
		}
	}
}

func (s *Store) loadFromDB() error {
	if s.db == nil {
		return nil
	}
	rows, err := s.db.Query(`
SELECT request_id, nonce, session_id, tool_name, reason, status, created_unix, updated_unix, expires_unix, decision
FROM approval_requests`)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var (
			reqID, nonce, sessionID, toolName, reason string
			statusStr                                 string
			decisionStr                               string
			createdUnix, updatedUnix, expiresUnix     int64
		)
		if err := rows.Scan(&reqID, &nonce, &sessionID, &toolName, &reason, &statusStr, &createdUnix, &updatedUnix, &expiresUnix, &decisionStr); err != nil {
			return err
		}
		p := Pending{
			RequestID: reqID,
			Nonce:     nonce,
			SessionID: sessionID,
			ToolName:  toolName,
			Reason:    reason,
			Status:    Status(statusStr),
			CreatedAt: unixOrZero(createdUnix),
			UpdatedAt: unixOrZero(updatedUnix),
			ExpiresAt: unixOrZero(expiresUnix),
		}
		if p.Status == "" {
			p.Status = StatusPending
		}
		d := model.Decision(decisionStr)
		if d == "" {
			switch p.Status {
			case StatusApproved:
				d = model.Allow
			case StatusDenied, StatusExpired:
				d = model.Deny
			}
		}
		e := &entry{
			pending:  p,
			resolved: p.Status != StatusPending,
			decision: d,
			ch:       make(chan model.Decision, 1),
		}
		s.items[p.RequestID] = e
	}
	return rows.Err()
}

func (s *Store) upsertLocked(e *entry) error {
	if s.db == nil || e == nil {
		return nil
	}
	if e.pending.RequestID == "" {
		return errors.New("missing request_id")
	}
	_, err := s.db.Exec(`
INSERT INTO approval_requests(
	request_id, nonce, session_id, tool_name, reason, status, created_unix, updated_unix, expires_unix, decision
) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(request_id) DO UPDATE SET
	nonce=excluded.nonce,
	session_id=excluded.session_id,
	tool_name=excluded.tool_name,
	reason=excluded.reason,
	status=excluded.status,
	created_unix=excluded.created_unix,
	updated_unix=excluded.updated_unix,
	expires_unix=excluded.expires_unix,
	decision=excluded.decision`,
		e.pending.RequestID,
		e.pending.Nonce,
		e.pending.SessionID,
		e.pending.ToolName,
		e.pending.Reason,
		string(e.pending.Status),
		toUnix(e.pending.CreatedAt),
		toUnix(e.pending.UpdatedAt),
		toUnix(e.pending.ExpiresAt),
		string(e.decision),
	)
	return err
}

func (s *Store) deleteLocked(requestID string) error {
	if s.db == nil || requestID == "" {
		return nil
	}
	_, err := s.db.Exec(`DELETE FROM approval_requests WHERE request_id = ?`, requestID)
	return err
}

func initSchema(db *sql.DB) error {
	stmts := []string{
		`PRAGMA journal_mode=WAL;`,
		`PRAGMA synchronous=NORMAL;`,
		`PRAGMA busy_timeout=2000;`,
		`CREATE TABLE IF NOT EXISTS approval_requests (
			request_id TEXT PRIMARY KEY,
			nonce TEXT NOT NULL,
			session_id TEXT NOT NULL,
			tool_name TEXT NOT NULL,
			reason TEXT NOT NULL,
			status TEXT NOT NULL,
			created_unix INTEGER NOT NULL,
			updated_unix INTEGER NOT NULL,
			expires_unix INTEGER NOT NULL DEFAULT 0,
			decision TEXT NOT NULL DEFAULT ''
		);`,
		`CREATE INDEX IF NOT EXISTS idx_approval_status_updated ON approval_requests(status, updated_unix DESC);`,
	}
	for _, stmt := range stmts {
		if _, err := db.Exec(stmt); err != nil {
			return fmt.Errorf("init approval schema: %w", err)
		}
	}
	return nil
}

func toUnix(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.Unix()
}

func unixOrZero(v int64) time.Time {
	if v <= 0 {
		return time.Time{}
	}
	return time.Unix(v, 0)
}

func randHex(size int) string {
	buf := make([]byte, size)
	if _, err := rand.Read(buf); err != nil {
		return time.Now().UTC().Format("20060102150405")
	}
	return hex.EncodeToString(buf)
}

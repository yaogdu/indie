package approval

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"sort"
	"sync"
	"time"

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

	stopCh chan struct{}
	wg     sync.WaitGroup
}

type entry struct {
	pending  Pending
	resolved bool
	decision model.Decision
	ch       chan model.Decision
}

func NewStore() *Store {
	s := &Store{
		items:  make(map[string]*entry, 256),
		stopCh: make(chan struct{}),
	}
	s.wg.Add(1)
	go s.janitor()
	return s
}

func (s *Store) Close() {
	close(s.stopCh)
	s.wg.Wait()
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
		ExpiresAt: now.Add(timeout),
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.items[p.RequestID] = &entry{
		pending: p,
		ch:      make(chan model.Decision, 1),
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
	if time.Now().After(e.pending.ExpiresAt) {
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
		if e.pending.Status == StatusPending && now.Before(e.pending.ExpiresAt) {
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
		if e.pending.Status == StatusPending && now.After(e.pending.ExpiresAt) {
			e.pending.Status = StatusExpired
			e.pending.UpdatedAt = now
			e.resolved = true
			e.decision = model.Deny
		}
		if e.resolved && now.Sub(e.pending.UpdatedAt) > 15*time.Minute {
			delete(s.items, id)
		}
	}
}

func randHex(size int) string {
	buf := make([]byte, size)
	if _, err := rand.Read(buf); err != nil {
		return time.Now().UTC().Format("20060102150405")
	}
	return hex.EncodeToString(buf)
}

package session

import (
	"sync"
	"time"

	"indie/internal/model"
)

type Options struct {
	Window          time.Duration
	TTL             time.Duration
	MaxSessions     int
	MaxEventsWindow int
}

type Store struct {
	opts  Options
	items sync.Map // map[string]*entry

	stopCh chan struct{}
	wg     sync.WaitGroup
}

type entry struct {
	mu         sync.Mutex
	lastSeen   time.Time
	activities []activity
}

type activity struct {
	ts        time.Time
	tool      string
	resource  string
	sensitive bool
}

func NewStore(opts Options) *Store {
	s := &Store{
		opts:   opts,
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

func (s *Store) Record(sessionID, tool, resource string, sensitive bool, now time.Time) *model.SessionContext {
	if sessionID == "" {
		sessionID = "default"
	}

	val, _ := s.items.LoadOrStore(sessionID, &entry{
		lastSeen:   now,
		activities: make([]activity, 0, 128),
	})
	e := val.(*entry)

	e.mu.Lock()
	defer e.mu.Unlock()

	e.lastSeen = now
	e.activities = append(e.activities, activity{
		ts:        now,
		tool:      tool,
		resource:  resource,
		sensitive: sensitive,
	})
	e.prune(now, s.opts.Window, s.opts.MaxEventsWindow)

	distinctTools := make(map[string]struct{}, 16)
	distinctResources := make(map[string]struct{}, 16)
	sensitiveHits := 0

	for _, a := range e.activities {
		if a.tool != "" {
			distinctTools[a.tool] = struct{}{}
		}
		if a.resource != "" {
			distinctResources[a.resource] = struct{}{}
		}
		if a.sensitive {
			sensitiveHits++
		}
	}

	return &model.SessionContext{
		SessionID:          sessionID,
		WindowSeconds:      int(s.opts.Window.Seconds()),
		RecentToolCalls:    len(e.activities),
		DistinctTools:      len(distinctTools),
		SensitiveHitCount:  sensitiveHits,
		ResourceTouchCount: len(distinctResources),
	}
}

func (e *entry) prune(now time.Time, window time.Duration, maxEvents int) {
	cutoff := now.Add(-window)
	start := 0
	for i := range e.activities {
		if e.activities[i].ts.After(cutoff) {
			start = i
			break
		}
		start = i + 1
	}
	if start > 0 && start <= len(e.activities) {
		e.activities = append([]activity(nil), e.activities[start:]...)
	}
	if len(e.activities) > maxEvents {
		e.activities = append([]activity(nil), e.activities[len(e.activities)-maxEvents:]...)
	}
}

func (s *Store) janitor() {
	defer s.wg.Done()
	ticker := time.NewTicker(1 * time.Minute)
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
	type candidate struct {
		id       string
		lastSeen time.Time
	}
	candidates := make([]candidate, 0, 256)

	s.items.Range(func(key, value any) bool {
		id := key.(string)
		e := value.(*entry)

		e.mu.Lock()
		lastSeen := e.lastSeen
		e.mu.Unlock()

		if now.Sub(lastSeen) > s.opts.TTL {
			s.items.Delete(id)
			return true
		}
		candidates = append(candidates, candidate{
			id:       id,
			lastSeen: lastSeen,
		})
		return true
	})

	if len(candidates) <= s.opts.MaxSessions {
		return
	}

	// Best-effort eviction: drop oldest sessions when over cap.
	for len(candidates) > s.opts.MaxSessions {
		oldestIdx := 0
		for i := 1; i < len(candidates); i++ {
			if candidates[i].lastSeen.Before(candidates[oldestIdx].lastSeen) {
				oldestIdx = i
			}
		}
		s.items.Delete(candidates[oldestIdx].id)
		candidates = append(candidates[:oldestIdx], candidates[oldestIdx+1:]...)
	}
}

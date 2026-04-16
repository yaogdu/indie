package semantic

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"indie/internal/model"
)

var (
	riskyToolPattern = regexp.MustCompile(`(?i)(shell|terminal|exec|command|sql|db|filesystem|delete|drop|rm|write)`)
	payloadPattern   = regexp.MustCompile(`(?i)(\brm\s+-rf\b|\bdrop\s+table\b|\btruncate\s+table\b|/etc/passwd)`)
)

type Config struct {
	Enabled       bool
	WindowSeconds int
	RiskThreshold int
	RiskyBurst    int

	LLMEnabled           bool
	LLMEndpoint          string
	LLMModel             string
	LLMAPIKey            string
	LLMTimeoutMS         int
	LLMMinHeuristicScore int
	LLMScoreWeight       int
}

type Options struct {
	Config      Config
	QueueSize   int
	Workers     int
	SessionTTL  time.Duration
	MaxSessions int
	OnBlock     func(Alert)
}

type Alert struct {
	Timestamp time.Time `json:"timestamp"`
	SessionID string    `json:"session_id"`
	RequestID string    `json:"request_id"`
	ToolName  string    `json:"tool_name"`
	Reason    string    `json:"reason"`
	Score     int       `json:"score"`
}

type BlockedSession struct {
	Timestamp time.Time `json:"timestamp"`
	SessionID string    `json:"session_id"`
	RequestID string    `json:"request_id"`
	ToolName  string    `json:"tool_name"`
	Reason    string    `json:"reason"`
	Score     int       `json:"score"`
}

type Snapshot struct {
	Enabled         bool `json:"enabled"`
	BlockedSessions int  `json:"blocked_sessions"`
	RecentAlerts    int  `json:"recent_alerts"`
	QueueDepth      int  `json:"queue_depth"`
}

type Engine struct {
	mu sync.RWMutex

	cfg         Config
	queue       chan analyzeItem
	sessionTTL  time.Duration
	maxSessions int
	sessions    map[string]*sessionState
	blocked     map[string]blockedState
	alerts      []Alert

	stopCh  chan struct{}
	wg      sync.WaitGroup
	onBlock func(Alert)
}

type analyzeItem struct {
	call *model.ToolCall
	sctx *model.SessionContext
}

type sessionState struct {
	lastSeen time.Time
	events   []riskEvent
}

type riskEvent struct {
	ts         time.Time
	score      int
	riskyTool  bool
	suspicious bool
}

type blockedState struct {
	reason  string
	at      time.Time
	score   int
	tool    string
	request string
}

func NewEngine(opts Options) *Engine {
	queueSize := opts.QueueSize
	if queueSize <= 0 {
		queueSize = 2048
	}
	workers := opts.Workers
	if workers <= 0 {
		workers = 2
	}

	e := &Engine{
		cfg:         normalizeConfig(opts.Config),
		queue:       make(chan analyzeItem, queueSize),
		sessionTTL:  opts.SessionTTL,
		maxSessions: opts.MaxSessions,
		sessions:    make(map[string]*sessionState, 512),
		blocked:     make(map[string]blockedState, 128),
		alerts:      make([]Alert, 0, 256),
		stopCh:      make(chan struct{}),
		onBlock:     opts.OnBlock,
	}

	e.wg.Add(workers + 1)
	for i := 0; i < workers; i++ {
		go e.worker()
	}
	go e.janitor()
	return e
}

func (e *Engine) Close() {
	close(e.stopCh)
	e.wg.Wait()
}

func (e *Engine) UpdateConfig(cfg Config) {
	e.mu.Lock()
	e.cfg = normalizeConfig(cfg)
	e.mu.Unlock()
}

func (e *Engine) Submit(call *model.ToolCall, sctx *model.SessionContext) bool {
	if call == nil {
		return false
	}
	e.mu.RLock()
	enabled := e.cfg.Enabled
	e.mu.RUnlock()
	if !enabled {
		return false
	}

	item := analyzeItem{call: call, sctx: sctx}
	select {
	case e.queue <- item:
		return true
	default:
		return false
	}
}

func (e *Engine) IsBlocked(sessionID string) (bool, string) {
	sessionID = normalizeSessionID(sessionID)

	e.mu.RLock()
	defer e.mu.RUnlock()
	info, ok := e.blocked[sessionID]
	if !ok {
		return false, ""
	}
	return true, info.reason
}

func (e *Engine) BlockSession(sessionID, reason, requestID, toolName string, score int) {
	sessionID = normalizeSessionID(sessionID)
	reason = strings.TrimSpace(reason)
	if reason == "" {
		reason = "semantic block"
	}
	if score <= 0 {
		score = 1
	}
	now := time.Now()

	alert := Alert{
		Timestamp: now,
		SessionID: sessionID,
		RequestID: requestID,
		ToolName:  toolName,
		Reason:    reason,
		Score:     score,
	}

	e.mu.Lock()
	e.blocked[sessionID] = blockedState{
		reason:  reason,
		at:      now,
		score:   score,
		tool:    toolName,
		request: requestID,
	}
	e.alerts = append(e.alerts, alert)
	if len(e.alerts) > 500 {
		e.alerts = append([]Alert(nil), e.alerts[len(e.alerts)-500:]...)
	}
	e.mu.Unlock()

	if e.onBlock != nil {
		go e.onBlock(alert)
	}
}

func (e *Engine) Snapshot() Snapshot {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return Snapshot{
		Enabled:         e.cfg.Enabled,
		BlockedSessions: len(e.blocked),
		RecentAlerts:    len(e.alerts),
		QueueDepth:      len(e.queue),
	}
}

func (e *Engine) ListAlerts(limit int) []Alert {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	e.mu.RLock()
	defer e.mu.RUnlock()

	if len(e.alerts) == 0 {
		return nil
	}
	out := make([]Alert, 0, min(limit, len(e.alerts)))
	for i := len(e.alerts) - 1; i >= 0 && len(out) < limit; i-- {
		out = append(out, e.alerts[i])
	}
	return out
}

func (e *Engine) ListBlocked(limit int) []BlockedSession {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	e.mu.RLock()
	defer e.mu.RUnlock()

	if len(e.blocked) == 0 {
		return nil
	}
	items := make([]BlockedSession, 0, len(e.blocked))
	for sessionID, info := range e.blocked {
		items = append(items, BlockedSession{
			Timestamp: info.at,
			SessionID: sessionID,
			RequestID: info.request,
			ToolName:  info.tool,
			Reason:    info.reason,
			Score:     info.score,
		})
	}
	sort.Slice(items, func(i, j int) bool {
		return items[i].Timestamp.After(items[j].Timestamp)
	})
	if len(items) > limit {
		items = items[:limit]
	}
	return items
}

func (e *Engine) UnblockSession(sessionID string) bool {
	sessionID = normalizeSessionID(sessionID)
	e.mu.Lock()
	defer e.mu.Unlock()

	_, ok := e.blocked[sessionID]
	delete(e.blocked, sessionID)
	delete(e.sessions, sessionID)
	return ok
}

func (e *Engine) worker() {
	defer e.wg.Done()
	for {
		select {
		case <-e.stopCh:
			return
		case item := <-e.queue:
			e.analyze(item)
		}
	}
}

func (e *Engine) analyze(item analyzeItem) {
	call := item.call
	if call == nil {
		return
	}
	sessionID := normalizeSessionID(call.SessionID)
	now := time.Now()

	e.mu.RLock()
	cfg := e.cfg
	e.mu.RUnlock()
	if !cfg.Enabled {
		return
	}

	staticRes := analyzeStaticRules(call, item.sctx)
	score := staticRes.Score
	reasons := append([]string(nil), staticRes.Reasons...)
	suspicious := staticRes.Suspicious
	riskyTool := staticRes.RiskyTool

	if cfg.LLMEnabled && (score >= cfg.LLMMinHeuristicScore || suspicious || riskyTool) {
		llmRes, err := scoreWithLocalLLM(cfg, call, item.sctx, staticRes.Reasons)
		if err == nil {
			score += llmRes.Score * cfg.LLMScoreWeight
			if llmRes.Reason != "" {
				reasons = append(reasons, "llm: "+llmRes.Reason)
			}
			if llmRes.Score >= 8 {
				suspicious = true
			}
		}
	}

	e.mu.Lock()
	defer e.mu.Unlock()

	cfg = e.cfg
	if !cfg.Enabled {
		return
	}

	ss, ok := e.sessions[sessionID]
	if !ok {
		ss = &sessionState{}
		e.sessions[sessionID] = ss
	}
	ss.lastSeen = now
	ss.events = append(ss.events, riskEvent{
		ts:         now,
		score:      score,
		riskyTool:  riskyTool,
		suspicious: suspicious,
	})

	e.pruneSessionLocked(ss, now, cfg.WindowSeconds)
	totalScore, riskyCalls, suspiciousHits := aggregate(ss.events)

	drift := false
	reason := ""
	if totalScore >= cfg.RiskThreshold {
		drift = true
		reason = fmt.Sprintf("semantic risk score %d >= %d", totalScore, cfg.RiskThreshold)
	}
	if !drift && suspiciousHits > 0 && riskyCalls >= cfg.RiskyBurst {
		drift = true
		reason = fmt.Sprintf("risky burst detected (%d risky calls)", riskyCalls)
	}
	if drift {
		summary := summarizeReasons(reasons)
		if summary != "" {
			reason = reason + " [" + summary + "]"
		}
		alert := Alert{
			Timestamp: now,
			SessionID: sessionID,
			RequestID: call.RequestID,
			ToolName:  call.ToolName,
			Reason:    reason,
			Score:     totalScore,
		}
		e.blocked[sessionID] = blockedState{
			reason:  reason,
			at:      now,
			score:   totalScore,
			tool:    call.ToolName,
			request: call.RequestID,
		}
		e.alerts = append(e.alerts, alert)
		if len(e.alerts) > 500 {
			e.alerts = append([]Alert(nil), e.alerts[len(e.alerts)-500:]...)
		}
		if e.onBlock != nil {
			go e.onBlock(alert)
		}
	}

	e.enforceCapLocked()
}

func (e *Engine) janitor() {
	defer e.wg.Done()
	ticker := time.NewTicker(1 * time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-e.stopCh:
			return
		case now := <-ticker.C:
			e.cleanup(now)
		}
	}
}

func (e *Engine) cleanup(now time.Time) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.sessionTTL > 0 {
		for sessionID, ss := range e.sessions {
			if now.Sub(ss.lastSeen) > e.sessionTTL {
				delete(e.sessions, sessionID)
				delete(e.blocked, sessionID)
			}
		}
	}

	cutoff := now.Add(-15 * time.Minute)
	start := 0
	for i := range e.alerts {
		if e.alerts[i].Timestamp.After(cutoff) {
			start = i
			break
		}
		start = i + 1
	}
	if start > 0 && start <= len(e.alerts) {
		e.alerts = append([]Alert(nil), e.alerts[start:]...)
	}
	e.enforceCapLocked()
}

func (e *Engine) pruneSessionLocked(ss *sessionState, now time.Time, windowSeconds int) {
	cutoff := now.Add(-time.Duration(windowSeconds) * time.Second)
	start := 0
	for i := range ss.events {
		if ss.events[i].ts.After(cutoff) {
			start = i
			break
		}
		start = i + 1
	}
	if start > 0 && start <= len(ss.events) {
		ss.events = append([]riskEvent(nil), ss.events[start:]...)
	}
}

func (e *Engine) enforceCapLocked() {
	if e.maxSessions <= 0 || len(e.sessions) <= e.maxSessions {
		return
	}
	type pair struct {
		id       string
		lastSeen time.Time
	}
	items := make([]pair, 0, len(e.sessions))
	for id, s := range e.sessions {
		items = append(items, pair{id: id, lastSeen: s.lastSeen})
	}
	sort.Slice(items, func(i, j int) bool {
		return items[i].lastSeen.Before(items[j].lastSeen)
	})
	overflow := len(items) - e.maxSessions
	for i := 0; i < overflow; i++ {
		delete(e.sessions, items[i].id)
		delete(e.blocked, items[i].id)
	}
}

func aggregate(events []riskEvent) (int, int, int) {
	total := 0
	risky := 0
	suspicious := 0
	for _, e := range events {
		total += e.score
		if e.riskyTool {
			risky++
		}
		if e.suspicious {
			suspicious++
		}
	}
	return total, risky, suspicious
}

func normalizeConfig(cfg Config) Config {
	if cfg.WindowSeconds <= 0 {
		cfg.WindowSeconds = 300
	}
	if cfg.RiskThreshold <= 0 {
		cfg.RiskThreshold = 10
	}
	if cfg.RiskyBurst <= 0 {
		cfg.RiskyBurst = 4
	}
	if cfg.LLMTimeoutMS <= 0 {
		cfg.LLMTimeoutMS = 800
	}
	if cfg.LLMMinHeuristicScore < 0 {
		cfg.LLMMinHeuristicScore = 0
	}
	if cfg.LLMScoreWeight <= 0 {
		cfg.LLMScoreWeight = 1
	}
	return cfg
}

func (c Config) LLMTimeout() time.Duration {
	return time.Duration(c.LLMTimeoutMS) * time.Millisecond
}

func normalizeSessionID(sessionID string) string {
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return "default"
	}
	return sessionID
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

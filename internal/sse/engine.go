package sse

import (
	"context"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"indie/internal/model"
)

type Action string

const (
	ActionAllow Action = "ALLOW"
	ActionAlert Action = "ALERT"
	ActionDeny  Action = "DENY"
)

type RuleConfig struct {
	ID              string
	Action          Action
	Pattern         string
	SignalDimension string
}

type Config struct {
	Enabled         bool
	ThresholdBytes  int
	MaxBufferBytes  int
	QueueSize       int
	Workers         int
	AnalyzerTimeout time.Duration
	FailStrategy    model.FailStrategy
}

type Result struct {
	Timestamp       time.Time `json:"timestamp"`
	SessionID       string    `json:"session_id"`
	Action          Action    `json:"action"`
	Reason          string    `json:"reason"`
	SignalDimension string    `json:"signal_dimension,omitempty"`
	TimedOut        bool      `json:"timed_out"`
	ContentBytes    int       `json:"content_bytes"`
	TriggeredBy     string    `json:"triggered_by"`
}

type Engine struct {
	mu sync.Mutex

	cfg      Config
	rules    []compiledRule
	sessions map[string]*streamState
	queue    chan analyzeJob
	stopCh   chan struct{}
	wg       sync.WaitGroup

	onResult  func(Result)
	analyzeFn func(analyzeJob, []compiledRule) Result

	processedTotal atomic.Int64
	alertTotal     atomic.Int64
	denyTotal      atomic.Int64
	timeoutTotal   atomic.Int64
	droppedJobs    atomic.Int64

	lastMu     sync.RWMutex
	lastResult Result
}

type Snapshot struct {
	Enabled         bool   `json:"enabled"`
	ThresholdBytes  int    `json:"threshold_bytes"`
	MaxBufferBytes  int    `json:"max_buffer_bytes"`
	QueueDepth      int    `json:"queue_depth"`
	QueueCapacity   int    `json:"queue_capacity"`
	ActiveSessions  int    `json:"active_sessions"`
	RuleCount       int    `json:"rule_count"`
	FailStrategy    string `json:"fail_strategy"`
	ProcessedTotal  int64  `json:"processed_total"`
	AlertTotal      int64  `json:"alert_total"`
	DenyTotal       int64  `json:"deny_total"`
	TimeoutTotal    int64  `json:"timeout_total"`
	DroppedJobs     int64  `json:"dropped_jobs"`
	LastResultAt    string `json:"last_result_at,omitempty"`
	LastResultAct   string `json:"last_result_action,omitempty"`
	LastResultWhy   string `json:"last_result_reason,omitempty"`
	LastResultBytes int    `json:"last_result_content_bytes,omitempty"`
}

type compiledRule struct {
	id     string
	action Action
	re     *regexp.Regexp
	signal string
}

type analyzeJob struct {
	sessionID   string
	content     string
	triggeredBy string
	at          time.Time
}

type streamState struct {
	parser *Parser
	ring   []byte
}

func NewEngine(cfg Config, rules []RuleConfig, onResult func(Result)) (*Engine, error) {
	cfg = normalizeConfig(cfg)
	compiled := make([]compiledRule, 0, len(rules))
	for _, rc := range rules {
		id := strings.TrimSpace(rc.ID)
		if id == "" {
			id = "SSE_RULE"
		}
		pattern := strings.TrimSpace(rc.Pattern)
		if pattern == "" {
			continue
		}
		re, err := regexp.Compile(pattern)
		if err != nil {
			return nil, err
		}
		action := rc.Action
		switch action {
		case ActionAllow, ActionAlert, ActionDeny:
		default:
			action = ActionAlert
		}
		compiled = append(compiled, compiledRule{
			id:     id,
			action: action,
			re:     re,
			signal: strings.TrimSpace(rc.SignalDimension),
		})
	}
	e := &Engine{
		cfg:       cfg,
		rules:     compiled,
		sessions:  make(map[string]*streamState, 256),
		queue:     make(chan analyzeJob, cfg.QueueSize),
		stopCh:    make(chan struct{}),
		onResult:  onResult,
		analyzeFn: evaluateRules,
	}
	e.wg.Add(cfg.Workers)
	for i := 0; i < cfg.Workers; i++ {
		go e.worker()
	}
	return e, nil
}

func normalizeConfig(cfg Config) Config {
	if cfg.ThresholdBytes <= 0 {
		cfg.ThresholdBytes = 4 * 1024
	}
	if cfg.MaxBufferBytes <= 0 {
		cfg.MaxBufferBytes = 64 * 1024
	}
	if cfg.QueueSize <= 0 {
		cfg.QueueSize = 256
	}
	if cfg.Workers <= 0 {
		cfg.Workers = 1
	}
	if cfg.AnalyzerTimeout <= 0 {
		cfg.AnalyzerTimeout = 500 * time.Millisecond
	}
	if cfg.FailStrategy != model.FailOpen && cfg.FailStrategy != model.FailClosed {
		cfg.FailStrategy = model.FailOpen
	}
	return cfg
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

func (e *Engine) Snapshot() Snapshot {
	e.mu.Lock()
	cfg := e.cfg
	sessionCount := len(e.sessions)
	ruleCount := len(e.rules)
	queueDepth := len(e.queue)
	queueCap := cap(e.queue)
	e.mu.Unlock()

	e.lastMu.RLock()
	last := e.lastResult
	e.lastMu.RUnlock()

	snap := Snapshot{
		Enabled:        cfg.Enabled,
		ThresholdBytes: cfg.ThresholdBytes,
		MaxBufferBytes: cfg.MaxBufferBytes,
		QueueDepth:     queueDepth,
		QueueCapacity:  queueCap,
		ActiveSessions: sessionCount,
		RuleCount:      ruleCount,
		FailStrategy:   string(cfg.FailStrategy),
		ProcessedTotal: e.processedTotal.Load(),
		AlertTotal:     e.alertTotal.Load(),
		DenyTotal:      e.denyTotal.Load(),
		TimeoutTotal:   e.timeoutTotal.Load(),
		DroppedJobs:    e.droppedJobs.Load(),
	}
	if !last.Timestamp.IsZero() {
		snap.LastResultAt = last.Timestamp.UTC().Format(time.RFC3339)
		snap.LastResultAct = string(last.Action)
		snap.LastResultWhy = last.Reason
		snap.LastResultBytes = last.ContentBytes
	}
	return snap
}

func (e *Engine) Feed(sessionID string, chunk []byte) {
	if len(chunk) == 0 {
		return
	}
	sessionID = normalizeSessionID(sessionID)

	e.mu.Lock()
	if !e.cfg.Enabled {
		e.mu.Unlock()
		return
	}
	st, ok := e.sessions[sessionID]
	if !ok {
		st = &streamState{
			parser: NewParser(),
			ring:   make([]byte, 0, e.cfg.ThresholdBytes*2),
		}
		e.sessions[sessionID] = st
	}
	events := st.parser.Feed(chunk)
	cfg := e.cfg
	e.mu.Unlock()

	for _, ev := range events {
		if !ev.IsData {
			continue
		}
		e.mu.Lock()
		st2 := e.sessions[sessionID]
		if st2 != nil {
			st2.ring = append(st2.ring, ev.Data...)
			st2.ring = append(st2.ring, '\n')
			if len(st2.ring) > cfg.MaxBufferBytes {
				st2.ring = append([]byte(nil), st2.ring[len(st2.ring)-cfg.MaxBufferBytes:]...)
			}
			if len(st2.ring) >= cfg.ThresholdBytes {
				e.enqueueAnalyzeLocked(sessionID, string(st2.ring), "threshold")
				st2.ring = st2.ring[:0]
			}
			if ev.StopSignal && len(st2.ring) > 0 {
				e.enqueueAnalyzeLocked(sessionID, string(st2.ring), "stop")
				st2.ring = st2.ring[:0]
			}
		}
		e.mu.Unlock()
	}
}

func (e *Engine) FlushSession(sessionID string) {
	sessionID = normalizeSessionID(sessionID)
	e.mu.Lock()
	defer e.mu.Unlock()
	st := e.sessions[sessionID]
	if st == nil || len(st.ring) == 0 {
		return
	}
	e.enqueueAnalyzeLocked(sessionID, string(st.ring), "flush")
	st.ring = st.ring[:0]
}

func (e *Engine) enqueueAnalyzeLocked(sessionID, content, trigger string) {
	job := analyzeJob{
		sessionID:   sessionID,
		content:     content,
		triggeredBy: trigger,
		at:          time.Now(),
	}
	select {
	case e.queue <- job:
	default:
		// Non-blocking ingestion: drop when queue is full.
		e.droppedJobs.Add(1)
	}
}

func (e *Engine) worker() {
	defer e.wg.Done()
	for {
		select {
		case <-e.stopCh:
			return
		case job := <-e.queue:
			e.analyze(job)
		}
	}
}

func (e *Engine) analyze(job analyzeJob) {
	cfg := e.cfg
	ctx, cancel := context.WithTimeout(context.Background(), cfg.AnalyzerTimeout)
	defer cancel()

	done := make(chan Result, 1)
	analyzeFn := e.analyzeFn
	if analyzeFn == nil {
		analyzeFn = evaluateRules
	}
	go func() {
		done <- analyzeFn(job, e.rules)
	}()

	var result Result
	select {
	case res := <-done:
		result = res
	case <-ctx.Done():
		result = Result{
			Timestamp:    time.Now(),
			SessionID:    job.sessionID,
			Reason:       "SSE_ANALYZER_TIMEOUT",
			TimedOut:     true,
			ContentBytes: len(job.content),
			TriggeredBy:  job.triggeredBy,
		}
		if cfg.FailStrategy == model.FailClosed {
			result.Action = ActionDeny
		} else {
			result.Action = ActionAllow
		}
	}
	if e.onResult != nil {
		e.onResult(result)
	}
	e.processedTotal.Add(1)
	if result.Action == ActionAlert {
		e.alertTotal.Add(1)
	}
	if result.Action == ActionDeny {
		e.denyTotal.Add(1)
	}
	if result.TimedOut {
		e.timeoutTotal.Add(1)
	}
	e.lastMu.Lock()
	e.lastResult = result
	e.lastMu.Unlock()
}

func evaluateRules(job analyzeJob, rules []compiledRule) Result {
	out := Result{
		Timestamp:    time.Now(),
		SessionID:    job.sessionID,
		Action:       ActionAllow,
		Reason:       "SSE_ALLOW_DEFAULT",
		ContentBytes: len(job.content),
		TriggeredBy:  job.triggeredBy,
	}
	content := job.content
	for _, rule := range rules {
		if !rule.re.MatchString(content) {
			continue
		}
		switch rule.action {
		case ActionDeny:
			out.Action = ActionDeny
			out.Reason = rule.id
			out.SignalDimension = rule.signal
			return out
		case ActionAlert:
			if out.Action != ActionDeny {
				out.Action = ActionAlert
				out.Reason = rule.id
				if out.SignalDimension == "" {
					out.SignalDimension = rule.signal
				}
			}
		}
	}
	return out
}

func normalizeSessionID(sessionID string) string {
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return "default"
	}
	return sessionID
}

type Event struct {
	Event      string
	Data       string
	IsData     bool
	StopSignal bool
}

type Parser struct {
	pending   string
	eventName string
	dataLines []string
}

func NewParser() *Parser {
	return &Parser{
		dataLines: make([]string, 0, 8),
	}
}

func (p *Parser) Feed(chunk []byte) []Event {
	if len(chunk) == 0 {
		return nil
	}
	p.pending += string(chunk)
	out := make([]Event, 0, 4)
	for {
		idx := strings.IndexByte(p.pending, '\n')
		if idx < 0 {
			break
		}
		line := p.pending[:idx]
		p.pending = p.pending[idx+1:]
		line = strings.TrimSuffix(line, "\r")
		if line == "" {
			if ev, ok := p.flushEvent(); ok {
				out = append(out, ev)
			}
			continue
		}
		if strings.HasPrefix(line, ":") {
			continue
		}
		switch {
		case strings.HasPrefix(line, "event:"):
			p.eventName = strings.TrimSpace(line[len("event:"):])
		case strings.HasPrefix(line, "data:"):
			p.dataLines = append(p.dataLines, strings.TrimSpace(line[len("data:"):]))
		}
	}
	return out
}

func (p *Parser) flushEvent() (Event, bool) {
	if len(p.dataLines) == 0 {
		p.eventName = ""
		return Event{}, false
	}
	data := strings.Join(p.dataLines, "\n")
	eventName := p.eventName
	p.dataLines = p.dataLines[:0]
	p.eventName = ""
	stop := strings.EqualFold(eventName, "done") || strings.EqualFold(data, "[DONE]") || strings.Contains(strings.ToLower(data), `"finish_reason":"stop"`)
	return Event{
		Event:      eventName,
		Data:       data,
		IsData:     true,
		StopSignal: stop,
	}, true
}

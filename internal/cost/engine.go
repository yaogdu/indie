package cost

import (
	"encoding/json"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"indie/internal/model"
	"indie/internal/pricing"
)

type Config struct {
	Enabled            bool
	TaskBudgetUSD      float64
	TerminateOnExceed  bool
	DefaultInputPer1K  float64
	DefaultOutputPer1K float64
}

type Options struct {
	Config      Config
	SessionTTL  time.Duration
	MaxSessions int
	Rates       pricing.Rates
}

type Result struct {
	SessionID  string  `json:"session_id"`
	Protocol   string  `json:"protocol"`
	Model      string  `json:"model"`
	Input      int64   `json:"input_tokens"`
	Output     int64   `json:"output_tokens"`
	Estimated  bool    `json:"estimated"`
	DeltaUSD   float64 `json:"delta_usd"`
	TotalUSD   float64 `json:"total_usd"`
	BudgetUSD  float64 `json:"budget_usd"`
	OverBudget bool    `json:"over_budget"`
}

type Snapshot struct {
	Enabled            bool              `json:"enabled"`
	BudgetUSD          float64           `json:"budget_usd"`
	ActiveSessions     int               `json:"active_sessions"`
	BlockedSessions    int               `json:"blocked_sessions"`
	ActiveRepos        int               `json:"active_repos"`
	ActiveAPIKeys      int               `json:"active_api_keys"`
	BlockedAPIKeys     int               `json:"blocked_api_keys"`
	TotalUSD           float64           `json:"total_usd"`
	DefaultInputPer1K  float64           `json:"default_input_per_1k_usd"`
	DefaultOutputPer1K float64           `json:"default_output_per_1k_usd"`
	Sessions           []SessionSnapshot `json:"sessions,omitempty"`
	Repos              []RepoSnapshot    `json:"repos,omitempty"`
	APIKeys            []APIKeySnapshot  `json:"api_keys,omitempty"`
}

type SessionSnapshot struct {
	SessionID         string               `json:"session_id"`
	RepoPath          string               `json:"repo_path,omitempty"`
	Protocol          string               `json:"protocol"`
	Channel           model.TrafficChannel `json:"channel,omitempty"`
	Provider          string               `json:"provider"`
	APIKey            string               `json:"api_key,omitempty"`
	Model             string               `json:"model"`
	InputTokens       int64                `json:"input_tokens"`
	OutputTokens      int64                `json:"output_tokens"`
	Requests          int64                `json:"requests"`
	EstimatedRequests int64                `json:"estimated_requests"`
	TotalUSD          float64              `json:"total_usd"`
	Blocked           bool                 `json:"blocked"`
	LastSeen          time.Time            `json:"last_seen"`
}

type RepoSnapshot struct {
	RepoPath          string    `json:"repo_path"`
	Sessions          int       `json:"sessions"`
	BlockedSessions   int       `json:"blocked_sessions"`
	InputTokens       int64     `json:"input_tokens"`
	OutputTokens      int64     `json:"output_tokens"`
	Requests          int64     `json:"requests"`
	EstimatedRequests int64     `json:"estimated_requests"`
	TotalUSD          float64   `json:"total_usd"`
	LastSeen          time.Time `json:"last_seen"`
}

type APIKeySnapshot struct {
	Provider          string               `json:"provider"`
	APIKey            string               `json:"api_key"`
	Protocol          string               `json:"protocol"`
	Channel           model.TrafficChannel `json:"channel,omitempty"`
	Model             string               `json:"model"`
	InputTokens       int64                `json:"input_tokens"`
	OutputTokens      int64                `json:"output_tokens"`
	Requests          int64                `json:"requests"`
	EstimatedRequests int64                `json:"estimated_requests"`
	Sessions          int                  `json:"sessions"`
	TotalUSD          float64              `json:"total_usd"`
	Blocked           bool                 `json:"blocked"`
	LastSeen          time.Time            `json:"last_seen"`
}

type Engine struct {
	mu          sync.RWMutex
	cfg         Config
	rates       pricing.Rates
	sessionTTL  time.Duration
	maxSessions int
	sessions    map[string]*entry
	apiKeys     map[string]*apiKeyEntry

	stopCh chan struct{}
	wg     sync.WaitGroup
}

type entry struct {
	lastSeen          time.Time
	totalUSD          float64
	blocked           bool
	inputTokens       int64
	outputTokens      int64
	requests          int64
	estimatedRequests int64
	lastModel         string
	lastProtocol      string
	lastChannel       model.TrafficChannel
	lastProvider      string
	lastAPIKey        string
	lastRepoPath      string
}

type apiKeyEntry struct {
	provider          string
	apiKey            string
	lastSeen          time.Time
	totalUSD          float64
	blocked           bool
	inputTokens       int64
	outputTokens      int64
	requests          int64
	estimatedRequests int64
	lastModel         string
	lastProtocol      string
	lastChannel       model.TrafficChannel
	sessions          map[string]struct{}
}

func NewEngine(opts Options) *Engine {
	e := &Engine{
		cfg:         opts.Config,
		rates:       opts.Rates,
		sessionTTL:  opts.SessionTTL,
		maxSessions: opts.MaxSessions,
		sessions:    make(map[string]*entry, 512),
		apiKeys:     make(map[string]*apiKeyEntry, 512),
		stopCh:      make(chan struct{}),
	}
	e.wg.Add(1)
	go e.janitor()
	return e
}

func (e *Engine) Close() {
	close(e.stopCh)
	e.wg.Wait()
}

func (e *Engine) UpdateConfig(cfg Config) {
	e.mu.Lock()
	e.cfg = cfg
	e.mu.Unlock()
}

func (e *Engine) UpdateRates(r pricing.Rates) {
	e.mu.Lock()
	e.rates = r
	e.mu.Unlock()
}

func (e *Engine) Observe(call *model.ToolCall) Result {
	return e.ObserveAt(call, time.Now())
}

func (e *Engine) ObserveAt(call *model.ToolCall, now time.Time) Result {
	if call == nil {
		return Result{}
	}
	if now.IsZero() {
		now = time.Now()
	}
	sessionID := strings.TrimSpace(call.SessionID)
	if sessionID == "" {
		sessionID = "default"
	}

	e.mu.Lock()
	defer e.mu.Unlock()

	protocol := detectProtocol(call)
	provider := normalizeProvider(call.Provider)
	apiKey := strings.TrimSpace(call.APIKey)
	repoPath := repoPathFromCall(call)

	res := Result{
		SessionID: sessionID,
		BudgetUSD: e.cfg.TaskBudgetUSD,
		Protocol:  protocol,
	}
	if !e.cfg.Enabled {
		return res
	}
	if shouldSkipCostObservation(call) {
		return res
	}

	item, ok := e.sessions[sessionID]
	if !ok {
		item = &entry{}
		e.sessions[sessionID] = item
	}
	item.lastSeen = now
	item.lastProtocol = protocol
	if call.Channel != "" {
		item.lastChannel = call.Channel
	}
	if provider == "" {
		provider = item.lastProvider
	}
	if apiKey == "" {
		apiKey = item.lastAPIKey
	}
	if repoPath == "" {
		repoPath = item.lastRepoPath
	}
	if provider != "" {
		item.lastProvider = provider
	}
	if apiKey != "" {
		item.lastAPIKey = apiKey
	}
	if repoPath != "" {
		item.lastRepoPath = repoPath
	}
	if item.blocked {
		item.requests++
		e.observeAPIKeyLocked(sessionID, item.lastProvider, item.lastAPIKey, item.lastProtocol, item.lastChannel, item.lastModel, 0, 0, false, 0, true, now)
		res.TotalUSD = item.totalUSD
		res.OverBudget = true
		res.Model = item.lastModel
		res.Input = item.inputTokens
		res.Output = item.outputTokens
		res.Protocol = item.lastProtocol
		return res
	}

	input, output, modelName, estimated := extractUsage(call.Params, call.Arguments)
	if provider == "" {
		provider = detectProvider(call, modelName, protocol)
	}
	rate := e.rates.RateForModel(modelName)
	delta := float64(input)/1000.0*rate.InputPer1KUSD + float64(output)/1000.0*rate.OutputPer1KUSD

	item.requests++
	item.inputTokens += input
	item.outputTokens += output
	if estimated {
		item.estimatedRequests++
	}
	if modelName != "" {
		item.lastModel = modelName
	}
	if provider != "" {
		item.lastProvider = provider
	}
	if apiKey != "" {
		item.lastAPIKey = apiKey
	}
	item.totalUSD += delta
	if e.cfg.TaskBudgetUSD > 0 && item.totalUSD > e.cfg.TaskBudgetUSD {
		item.blocked = true
	}
	e.observeAPIKeyLocked(sessionID, item.lastProvider, item.lastAPIKey, item.lastProtocol, item.lastChannel, item.lastModel, input, output, estimated, delta, item.blocked, now)

	e.enforceCapLocked()
	e.enforceAPIKeyCapLocked()

	return Result{
		SessionID:  sessionID,
		Model:      modelName,
		Input:      input,
		Output:     output,
		Estimated:  estimated,
		DeltaUSD:   delta,
		TotalUSD:   item.totalUSD,
		BudgetUSD:  e.cfg.TaskBudgetUSD,
		OverBudget: item.blocked,
		Protocol:   item.lastProtocol,
	}
}

func (e *Engine) IsBlocked(sessionID string) (bool, float64) {
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		sessionID = "default"
	}

	e.mu.RLock()
	defer e.mu.RUnlock()
	item, ok := e.sessions[sessionID]
	if !ok {
		return false, 0
	}
	return item.blocked, item.totalUSD
}

func (e *Engine) Snapshot() Snapshot {
	e.mu.RLock()
	defer e.mu.RUnlock()

	var total float64
	blocked := 0
	blockedAPIKeys := 0
	sessions := make([]SessionSnapshot, 0, len(e.sessions))
	reposByPath := make(map[string]*RepoSnapshot, len(e.sessions))
	repos := make([]RepoSnapshot, 0, len(e.sessions))
	apiKeys := make([]APIKeySnapshot, 0, len(e.apiKeys))
	for _, item := range e.sessions {
		total += item.totalUSD
		if item.blocked {
			blocked++
		}
	}
	for sessionID, item := range e.sessions {
		sessions = append(sessions, SessionSnapshot{
			SessionID:         sessionID,
			RepoPath:          item.lastRepoPath,
			Protocol:          item.lastProtocol,
			Channel:           item.lastChannel,
			Provider:          item.lastProvider,
			APIKey:            item.lastAPIKey,
			Model:             item.lastModel,
			InputTokens:       item.inputTokens,
			OutputTokens:      item.outputTokens,
			Requests:          item.requests,
			EstimatedRequests: item.estimatedRequests,
			TotalUSD:          item.totalUSD,
			Blocked:           item.blocked,
			LastSeen:          item.lastSeen.UTC(),
		})
		repoPath := strings.TrimSpace(item.lastRepoPath)
		if repoPath != "" {
			repo := reposByPath[repoPath]
			if repo == nil {
				repo = &RepoSnapshot{RepoPath: repoPath}
				reposByPath[repoPath] = repo
			}
			repo.Sessions++
			if item.blocked {
				repo.BlockedSessions++
			}
			repo.InputTokens += item.inputTokens
			repo.OutputTokens += item.outputTokens
			repo.Requests += item.requests
			repo.EstimatedRequests += item.estimatedRequests
			repo.TotalUSD += item.totalUSD
			if item.lastSeen.After(repo.LastSeen) {
				repo.LastSeen = item.lastSeen.UTC()
			}
		}
	}
	for _, repo := range reposByPath {
		repos = append(repos, *repo)
	}
	for _, item := range e.apiKeys {
		if item.blocked {
			blockedAPIKeys++
		}
		apiKeys = append(apiKeys, APIKeySnapshot{
			Provider:          item.provider,
			APIKey:            item.apiKey,
			Protocol:          item.lastProtocol,
			Channel:           item.lastChannel,
			Model:             item.lastModel,
			InputTokens:       item.inputTokens,
			OutputTokens:      item.outputTokens,
			Requests:          item.requests,
			EstimatedRequests: item.estimatedRequests,
			Sessions:          len(item.sessions),
			TotalUSD:          item.totalUSD,
			Blocked:           item.blocked,
			LastSeen:          item.lastSeen.UTC(),
		})
	}
	sort.Slice(sessions, func(i, j int) bool {
		if sessions[i].TotalUSD == sessions[j].TotalUSD {
			return sessions[i].LastSeen.After(sessions[j].LastSeen)
		}
		return sessions[i].TotalUSD > sessions[j].TotalUSD
	})
	sort.Slice(repos, func(i, j int) bool {
		if repos[i].TotalUSD == repos[j].TotalUSD {
			return repos[i].LastSeen.After(repos[j].LastSeen)
		}
		return repos[i].TotalUSD > repos[j].TotalUSD
	})
	sort.Slice(apiKeys, func(i, j int) bool {
		if apiKeys[i].TotalUSD == apiKeys[j].TotalUSD {
			return apiKeys[i].LastSeen.After(apiKeys[j].LastSeen)
		}
		return apiKeys[i].TotalUSD > apiKeys[j].TotalUSD
	})
	return Snapshot{
		Enabled:            e.cfg.Enabled,
		BudgetUSD:          e.cfg.TaskBudgetUSD,
		ActiveSessions:     len(e.sessions),
		BlockedSessions:    blocked,
		ActiveRepos:        len(repos),
		ActiveAPIKeys:      len(e.apiKeys),
		BlockedAPIKeys:     blockedAPIKeys,
		TotalUSD:           total,
		DefaultInputPer1K:  e.rates.Default.InputPer1KUSD,
		DefaultOutputPer1K: e.rates.Default.OutputPer1KUSD,
		Sessions:           sessions,
		Repos:              repos,
		APIKeys:            apiKeys,
	}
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
		for sessionID, item := range e.sessions {
			if now.Sub(item.lastSeen) > e.sessionTTL {
				delete(e.sessions, sessionID)
			}
		}
		for keyID, item := range e.apiKeys {
			if now.Sub(item.lastSeen) > e.sessionTTL {
				delete(e.apiKeys, keyID)
			}
		}
	}
	e.enforceCapLocked()
	e.enforceAPIKeyCapLocked()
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
	for id, item := range e.sessions {
		items = append(items, pair{id: id, lastSeen: item.lastSeen})
	}
	sort.Slice(items, func(i, j int) bool {
		return items[i].lastSeen.Before(items[j].lastSeen)
	})

	overflow := len(items) - e.maxSessions
	for i := 0; i < overflow; i++ {
		delete(e.sessions, items[i].id)
	}
}

func (e *Engine) enforceAPIKeyCapLocked() {
	maxKeys := e.maxSessions * 4
	if maxKeys <= 0 || len(e.apiKeys) <= maxKeys {
		return
	}
	type pair struct {
		id       string
		lastSeen time.Time
	}
	items := make([]pair, 0, len(e.apiKeys))
	for id, item := range e.apiKeys {
		items = append(items, pair{id: id, lastSeen: item.lastSeen})
	}
	sort.Slice(items, func(i, j int) bool {
		return items[i].lastSeen.Before(items[j].lastSeen)
	})
	overflow := len(items) - maxKeys
	for i := 0; i < overflow; i++ {
		delete(e.apiKeys, items[i].id)
	}
}

func (e *Engine) observeAPIKeyLocked(
	sessionID, provider, apiKey, protocol string,
	channel model.TrafficChannel,
	modelName string,
	input, output int64,
	estimated bool,
	delta float64,
	blocked bool,
	now time.Time,
) {
	apiKey = strings.TrimSpace(apiKey)
	if apiKey == "" {
		return
	}
	provider = normalizeProvider(provider)
	if provider == "" {
		provider = "unknown"
	}
	keyID := provider + "\x00" + apiKey
	item, ok := e.apiKeys[keyID]
	if !ok {
		item = &apiKeyEntry{
			provider: provider,
			apiKey:   apiKey,
			sessions: make(map[string]struct{}, 8),
		}
		e.apiKeys[keyID] = item
	}
	item.lastSeen = now
	item.requests++
	item.inputTokens += input
	item.outputTokens += output
	item.totalUSD += delta
	if estimated {
		item.estimatedRequests++
	}
	if blocked {
		item.blocked = true
	}
	if protocol != "" {
		item.lastProtocol = protocol
	}
	if channel != "" {
		item.lastChannel = channel
	}
	if strings.TrimSpace(modelName) != "" {
		item.lastModel = strings.TrimSpace(modelName)
	}
	if strings.TrimSpace(sessionID) != "" {
		item.sessions[sessionID] = struct{}{}
	}
}

func ExtractUsage(paramsRaw, argsRaw json.RawMessage) (int64, int64, string, bool) {
	return extractUsage(paramsRaw, argsRaw)
}

func extractUsage(paramsRaw, argsRaw json.RawMessage) (int64, int64, string, bool) {
	input, output, modelName := collectUsageRaw(paramsRaw)
	if input == 0 && output == 0 {
		in2, out2, model2 := collectUsageRaw(argsRaw)
		input += in2
		output += out2
		if modelName == "" {
			modelName = model2
		}
	}

	estimated := false
	if input == 0 && output == 0 {
		estimated = true
		base := strings.TrimSpace(string(argsRaw))
		if base == "" {
			base = strings.TrimSpace(string(paramsRaw))
		}
		// Fast approximation: ~1 token / 4 chars.
		estimatedInput := int64(len([]rune(base)) / 4)
		if estimatedInput <= 0 && base != "" {
			estimatedInput = 1
		}
		input = estimatedInput
	}
	return input, output, modelName, estimated
}

func collectUsageRaw(raw json.RawMessage) (int64, int64, string) {
	if len(raw) == 0 {
		return 0, 0, ""
	}
	var root any
	if err := json.Unmarshal(raw, &root); err != nil {
		return 0, 0, ""
	}
	return collectUsageAny(root)
}

func collectUsageAny(v any) (int64, int64, string) {
	switch x := v.(type) {
	case map[string]any:
		var input int64
		var output int64
		modelName := ""
		for k, val := range x {
			lk := strings.ToLower(k)
			switch lk {
			case "input_tokens", "prompt_tokens":
				if n, ok := parseInt64(val); ok {
					input += n
				}
				continue
			case "output_tokens", "completion_tokens":
				if n, ok := parseInt64(val); ok {
					output += n
				}
				continue
			case "model":
				if s, ok := val.(string); ok && modelName == "" {
					modelName = strings.ToLower(strings.TrimSpace(s))
				}
			case "body", "request_body", "response_body":
				if s, ok := val.(string); ok {
					if in2, out2, model2, ok := collectUsageJSONString(s); ok {
						input += in2
						output += out2
						if modelName == "" {
							modelName = model2
						}
					}
				}
			}
			in2, out2, model2 := collectUsageAny(val)
			input += in2
			output += out2
			if modelName == "" {
				modelName = model2
			}
		}
		return input, output, modelName
	case []any:
		var input int64
		var output int64
		modelName := ""
		for _, it := range x {
			in2, out2, model2 := collectUsageAny(it)
			input += in2
			output += out2
			if modelName == "" {
				modelName = model2
			}
		}
		return input, output, modelName
	default:
		return 0, 0, ""
	}
}

func collectUsageJSONString(raw string) (int64, int64, string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, 0, "", false
	}
	if !(strings.HasPrefix(raw, "{") || strings.HasPrefix(raw, "[")) {
		return 0, 0, "", false
	}
	var parsed any
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		return 0, 0, "", false
	}
	in, out, modelName := collectUsageAny(parsed)
	return in, out, modelName, true
}

func parseInt64(v any) (int64, bool) {
	switch n := v.(type) {
	case float64:
		return int64(n), true
	case int64:
		return n, true
	case int:
		return int64(n), true
	case json.Number:
		i, err := n.Int64()
		return i, err == nil
	case string:
		i, err := strconv.ParseInt(strings.TrimSpace(n), 10, 64)
		return i, err == nil
	default:
		return 0, false
	}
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
	}
	return ""
}

func providerFromModel(modelName string) string {
	m := strings.ToLower(strings.TrimSpace(modelName))
	switch {
	case m == "":
		return ""
	case strings.HasPrefix(m, "claude"):
		return "claude"
	case strings.HasPrefix(m, "gpt"),
		strings.HasPrefix(m, "o1"),
		strings.HasPrefix(m, "o3"),
		strings.HasPrefix(m, "o4"),
		strings.HasPrefix(m, "text-embedding"),
		strings.HasPrefix(m, "omni"),
		strings.HasPrefix(m, "codex"):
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

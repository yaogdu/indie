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
	Models             []ModelSnapshot   `json:"models,omitempty"`
}

type NodeCostBreakdown struct {
	NodeID            string    `json:"node_id,omitempty"`
	DeploymentMode    string    `json:"deployment_mode,omitempty"`
	Sessions          int       `json:"sessions,omitempty"`
	InputTokens       int64     `json:"input_tokens"`
	OutputTokens      int64     `json:"output_tokens"`
	Requests          int64     `json:"requests"`
	EstimatedRequests int64     `json:"estimated_requests"`
	TotalUSD          float64   `json:"total_usd"`
	LastSeen          time.Time `json:"last_seen"`
}

type SessionSnapshot struct {
	SessionID         string               `json:"session_id"`
	RepoPath          string               `json:"repo_path,omitempty"`
	RepoBreakdown     []RepoCostSnapshot   `json:"repo_breakdown,omitempty"`
	NodeID            string               `json:"node_id,omitempty"`
	DeploymentMode    string               `json:"deployment_mode,omitempty"`
	IngressMode       string               `json:"ingress_mode,omitempty"`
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
	NodeBreakdown     []NodeCostBreakdown  `json:"node_breakdown,omitempty"`
}

type RepoCostSnapshot struct {
	RepoPath          string              `json:"repo_path"`
	InputTokens       int64               `json:"input_tokens"`
	OutputTokens      int64               `json:"output_tokens"`
	Requests          int64               `json:"requests"`
	EstimatedRequests int64               `json:"estimated_requests"`
	TotalUSD          float64             `json:"total_usd"`
	LastSeen          time.Time           `json:"last_seen"`
	NodeBreakdown     []NodeCostBreakdown `json:"node_breakdown,omitempty"`
}

type RepoSnapshot struct {
	RepoPath          string              `json:"repo_path"`
	Sessions          int                 `json:"sessions"`
	BlockedSessions   int                 `json:"blocked_sessions"`
	InputTokens       int64               `json:"input_tokens"`
	OutputTokens      int64               `json:"output_tokens"`
	Requests          int64               `json:"requests"`
	EstimatedRequests int64               `json:"estimated_requests"`
	TotalUSD          float64             `json:"total_usd"`
	LastSeen          time.Time           `json:"last_seen"`
	NodeBreakdown     []NodeCostBreakdown `json:"node_breakdown,omitempty"`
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
	NodeBreakdown     []NodeCostBreakdown  `json:"node_breakdown,omitempty"`
}

type ModelSnapshot struct {
	Provider          string               `json:"provider"`
	Protocol          string               `json:"protocol"`
	Channel           model.TrafficChannel `json:"channel,omitempty"`
	Model             string               `json:"model"`
	Sessions          int                  `json:"sessions"`
	RepoCount         int                  `json:"repo_count"`
	APIKeyCount       int                  `json:"api_key_count"`
	InputTokens       int64                `json:"input_tokens"`
	OutputTokens      int64                `json:"output_tokens"`
	Requests          int64                `json:"requests"`
	EstimatedRequests int64                `json:"estimated_requests"`
	TotalUSD          float64              `json:"total_usd"`
	Blocked           bool                 `json:"blocked"`
	LastSeen          time.Time            `json:"last_seen"`
	NodeBreakdown     []NodeCostBreakdown  `json:"node_breakdown,omitempty"`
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
	lastSeen           time.Time
	totalUSD           float64
	blocked            bool
	inputTokens        int64
	outputTokens       int64
	requests           int64
	estimatedRequests  int64
	lastModel          string
	lastProtocol       string
	lastChannel        model.TrafficChannel
	lastProvider       string
	lastAPIKey         string
	lastRepoPath       string
	repoBreakdown      map[string]*repoCostEntry
	lastNodeID         string
	lastDeploymentMode string
	lastIngressMode    string
	nodeBreakdown      map[string]*nodeCostEntry
}

type repoCostEntry struct {
	repoPath          string
	lastSeen          time.Time
	inputTokens       int64
	outputTokens      int64
	requests          int64
	estimatedRequests int64
	totalUSD          float64
	nodeBreakdown     map[string]*nodeCostEntry
}

type nodeCostEntry struct {
	nodeID            string
	deploymentMode    string
	sessions          int
	inputTokens       int64
	outputTokens      int64
	requests          int64
	estimatedRequests int64
	totalUSD          float64
	lastSeen          time.Time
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
	nodeID, deploymentMode := nodeIdentityFromCall(call)
	ingressMode := ingressModeFromCall(call)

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
	if nodeID == "" {
		nodeID = item.lastNodeID
	}
	if deploymentMode == "" {
		deploymentMode = item.lastDeploymentMode
	}
	if ingressMode == "" {
		ingressMode = item.lastIngressMode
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
	if nodeID != "" {
		item.lastNodeID = nodeID
	}
	if deploymentMode != "" {
		item.lastDeploymentMode = deploymentMode
	}
	if ingressMode != "" {
		item.lastIngressMode = ingressMode
	}
	if item.blocked {
		item.requests++
		e.observeSessionRepoLocked(item, item.lastRepoPath, item.lastNodeID, item.lastDeploymentMode, 0, 0, false, 0, now)
		e.observeSessionNodeLocked(item, item.lastNodeID, item.lastDeploymentMode, 0, 0, false, 0, now)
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
	e.observeSessionRepoLocked(item, item.lastRepoPath, item.lastNodeID, item.lastDeploymentMode, input, output, estimated, delta, now)
	e.observeSessionNodeLocked(item, item.lastNodeID, item.lastDeploymentMode, input, output, estimated, delta, now)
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

	sessions := make([]SessionSnapshot, 0, len(e.sessions))
	for sessionID, item := range e.sessions {
		sessions = append(sessions, SessionSnapshot{
			SessionID:         sessionID,
			RepoPath:          item.lastRepoPath,
			RepoBreakdown:     cloneRepoBreakdowns(item.repoBreakdown),
			NodeID:            item.lastNodeID,
			DeploymentMode:    item.lastDeploymentMode,
			IngressMode:       item.lastIngressMode,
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
			NodeBreakdown:     cloneNodeBreakdowns(item.nodeBreakdown),
		})
	}
	return SnapshotFromSessions(e.cfg, e.rates, sessions)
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

func (e *Engine) observeSessionNodeLocked(item *entry, nodeID, deploymentMode string, input, output int64, estimated bool, delta float64, now time.Time) {
	if item == nil {
		return
	}
	nodeID = strings.TrimSpace(nodeID)
	deploymentMode = strings.TrimSpace(deploymentMode)
	if nodeID == "" && deploymentMode == "" {
		return
	}
	if item.nodeBreakdown == nil {
		item.nodeBreakdown = make(map[string]*nodeCostEntry, 4)
	}
	key := nodeBreakdownKey(nodeID, deploymentMode)
	node := item.nodeBreakdown[key]
	if node == nil {
		node = &nodeCostEntry{nodeID: nodeID, deploymentMode: deploymentMode, sessions: 1}
		item.nodeBreakdown[key] = node
	}
	node.lastSeen = now.UTC()
	node.requests++
	node.inputTokens += input
	node.outputTokens += output
	node.totalUSD += delta
	if estimated {
		node.estimatedRequests++
	}
}

func (e *Engine) observeSessionRepoLocked(item *entry, repoPath, nodeID, deploymentMode string, input, output int64, estimated bool, delta float64, now time.Time) {
	if item == nil {
		return
	}
	repoPath = strings.TrimSpace(repoPath)
	if repoPath == "" {
		return
	}
	if item.repoBreakdown == nil {
		item.repoBreakdown = make(map[string]*repoCostEntry, 4)
	}
	repo := item.repoBreakdown[repoPath]
	if repo == nil {
		repo = &repoCostEntry{repoPath: repoPath}
		item.repoBreakdown[repoPath] = repo
	}
	repo.lastSeen = now.UTC()
	repo.requests++
	repo.inputTokens += input
	repo.outputTokens += output
	repo.totalUSD += delta
	if estimated {
		repo.estimatedRequests++
	}
	if strings.TrimSpace(nodeID) != "" || strings.TrimSpace(deploymentMode) != "" {
		if repo.nodeBreakdown == nil {
			repo.nodeBreakdown = make(map[string]*nodeCostEntry, 2)
		}
		key := nodeBreakdownKey(nodeID, deploymentMode)
		node := repo.nodeBreakdown[key]
		if node == nil {
			node = &nodeCostEntry{nodeID: strings.TrimSpace(nodeID), deploymentMode: strings.TrimSpace(deploymentMode), sessions: 1}
			repo.nodeBreakdown[key] = node
		}
		node.lastSeen = now.UTC()
		node.requests++
		node.inputTokens += input
		node.outputTokens += output
		node.totalUSD += delta
		if estimated {
			node.estimatedRequests++
		}
	}
}

func SnapshotFromSessions(cfg Config, rates pricing.Rates, sessions []SessionSnapshot) Snapshot {
	normalized := make([]SessionSnapshot, 0, len(sessions))
	for _, session := range sessions {
		session.LastSeen = session.LastSeen.UTC()
		session.NodeID = strings.TrimSpace(session.NodeID)
		session.DeploymentMode = strings.TrimSpace(session.DeploymentMode)
		session.Protocol = strings.TrimSpace(session.Protocol)
		session.Provider = strings.TrimSpace(session.Provider)
		session.APIKey = strings.TrimSpace(session.APIKey)
		session.Model = strings.TrimSpace(session.Model)
		session.RepoPath = strings.TrimSpace(session.RepoPath)
		session.RepoBreakdown = normalizeSessionRepoBreakdowns(session)
		session.NodeBreakdown = normalizeSessionNodeBreakdowns(session)
		normalized = append(normalized, session)
	}
	sort.Slice(normalized, func(i, j int) bool {
		if normalized[i].TotalUSD == normalized[j].TotalUSD {
			return normalized[i].LastSeen.After(normalized[j].LastSeen)
		}
		return normalized[i].TotalUSD > normalized[j].TotalUSD
	})

	reposByPath := make(map[string]*repoAggregate, len(normalized))
	apiKeysByID := make(map[string]*apiKeyAggregate, len(normalized))
	modelsByID := make(map[string]*modelAggregate, len(normalized))
	snapshot := Snapshot{
		Enabled:            cfg.Enabled,
		BudgetUSD:          cfg.TaskBudgetUSD,
		DefaultInputPer1K:  rates.Default.InputPer1KUSD,
		DefaultOutputPer1K: rates.Default.OutputPer1KUSD,
		Sessions:           normalized,
		ActiveSessions:     len(normalized),
	}
	for _, session := range normalized {
		snapshot.TotalUSD += session.TotalUSD
		if session.Blocked {
			snapshot.BlockedSessions++
		}
		for _, repoCost := range sessionRepoBreakdowns(session) {
			repoPath := strings.TrimSpace(repoCost.RepoPath)
			if repoPath == "" {
				continue
			}
			repo := reposByPath[repoPath]
			if repo == nil {
				repo = &repoAggregate{item: RepoSnapshot{RepoPath: repoPath}, nodes: make(map[string]*nodeCostEntry)}
				reposByPath[repoPath] = repo
			}
			repo.item.Sessions++
			if session.Blocked {
				repo.item.BlockedSessions++
			}
			repo.item.InputTokens += repoCost.InputTokens
			repo.item.OutputTokens += repoCost.OutputTokens
			repo.item.Requests += repoCost.Requests
			repo.item.EstimatedRequests += repoCost.EstimatedRequests
			repo.item.TotalUSD += repoCost.TotalUSD
			if repoCost.LastSeen.After(repo.item.LastSeen) {
				repo.item.LastSeen = repoCost.LastSeen
			}
			mergeNodeBreakdowns(repo.nodes, effectiveRepoNodeBreakdowns(repoCost))
		}
		provider := normalizeProvider(session.Provider)
		apiKey := strings.TrimSpace(session.APIKey)
		if provider != "" && apiKey != "" {
			apiKeyID := provider + "\x00" + apiKey
			key := apiKeysByID[apiKeyID]
			if key == nil {
				key = &apiKeyAggregate{item: APIKeySnapshot{Provider: provider, APIKey: apiKey}, nodes: make(map[string]*nodeCostEntry)}
				apiKeysByID[apiKeyID] = key
			}
			key.item.Protocol = session.Protocol
			key.item.Channel = session.Channel
			key.item.Model = session.Model
			key.item.InputTokens += session.InputTokens
			key.item.OutputTokens += session.OutputTokens
			key.item.Requests += session.Requests
			key.item.EstimatedRequests += session.EstimatedRequests
			key.item.Sessions++
			key.item.TotalUSD += session.TotalUSD
			if session.LastSeen.After(key.item.LastSeen) {
				key.item.LastSeen = session.LastSeen
			}
			mergeNodeBreakdowns(key.nodes, effectiveNodeBreakdowns(session))
		}
		modelName := strings.TrimSpace(session.Model)
		if modelName != "" {
			modelID := provider + "\x00" + strings.TrimSpace(session.Protocol) + "\x00" + modelName
			modelAgg := modelsByID[modelID]
			if modelAgg == nil {
				modelAgg = &modelAggregate{item: ModelSnapshot{Provider: provider, Protocol: session.Protocol, Channel: session.Channel, Model: modelName}, repos: make(map[string]struct{}, 4), apiKeys: make(map[string]struct{}, 4), nodes: make(map[string]*nodeCostEntry)}
				modelsByID[modelID] = modelAgg
			}
			modelAgg.item.InputTokens += session.InputTokens
			modelAgg.item.OutputTokens += session.OutputTokens
			modelAgg.item.Requests += session.Requests
			modelAgg.item.EstimatedRequests += session.EstimatedRequests
			modelAgg.item.Sessions++
			modelAgg.item.TotalUSD += session.TotalUSD
			if session.Blocked {
				modelAgg.item.Blocked = true
			}
			if session.LastSeen.After(modelAgg.item.LastSeen) {
				modelAgg.item.LastSeen = session.LastSeen
			}
			for _, repoCost := range sessionRepoBreakdowns(session) {
				if repoPath := strings.TrimSpace(repoCost.RepoPath); repoPath != "" {
					modelAgg.repos[repoPath] = struct{}{}
				}
			}
			if provider != "" && apiKey != "" {
				modelAgg.apiKeys[provider+"\x00"+apiKey] = struct{}{}
			}
			mergeNodeBreakdowns(modelAgg.nodes, effectiveNodeBreakdowns(session))
		}
	}
	for _, repo := range reposByPath {
		repo.item.NodeBreakdown = cloneNodeBreakdowns(repo.nodes)
		snapshot.Repos = append(snapshot.Repos, repo.item)
	}
	for _, key := range apiKeysByID {
		key.item.NodeBreakdown = cloneNodeBreakdowns(key.nodes)
		if cfg.TaskBudgetUSD > 0 && key.item.TotalUSD > cfg.TaskBudgetUSD {
			key.item.Blocked = true
			snapshot.BlockedAPIKeys++
		}
		snapshot.APIKeys = append(snapshot.APIKeys, key.item)
	}
	for _, modelAgg := range modelsByID {
		modelAgg.item.RepoCount = len(modelAgg.repos)
		modelAgg.item.APIKeyCount = len(modelAgg.apiKeys)
		modelAgg.item.NodeBreakdown = cloneNodeBreakdowns(modelAgg.nodes)
		snapshot.Models = append(snapshot.Models, modelAgg.item)
	}
	snapshot.ActiveRepos = len(snapshot.Repos)
	snapshot.ActiveAPIKeys = len(snapshot.APIKeys)
	sort.Slice(snapshot.Repos, func(i, j int) bool {
		if snapshot.Repos[i].TotalUSD == snapshot.Repos[j].TotalUSD {
			return snapshot.Repos[i].LastSeen.After(snapshot.Repos[j].LastSeen)
		}
		return snapshot.Repos[i].TotalUSD > snapshot.Repos[j].TotalUSD
	})
	sort.Slice(snapshot.APIKeys, func(i, j int) bool {
		if snapshot.APIKeys[i].TotalUSD == snapshot.APIKeys[j].TotalUSD {
			return snapshot.APIKeys[i].LastSeen.After(snapshot.APIKeys[j].LastSeen)
		}
		return snapshot.APIKeys[i].TotalUSD > snapshot.APIKeys[j].TotalUSD
	})
	sort.Slice(snapshot.Models, func(i, j int) bool {
		if snapshot.Models[i].TotalUSD == snapshot.Models[j].TotalUSD {
			return snapshot.Models[i].LastSeen.After(snapshot.Models[j].LastSeen)
		}
		return snapshot.Models[i].TotalUSD > snapshot.Models[j].TotalUSD
	})
	return snapshot
}

type repoAggregate struct {
	item  RepoSnapshot
	nodes map[string]*nodeCostEntry
}

type apiKeyAggregate struct {
	item  APIKeySnapshot
	nodes map[string]*nodeCostEntry
}

type modelAggregate struct {
	item    ModelSnapshot
	repos   map[string]struct{}
	apiKeys map[string]struct{}
	nodes   map[string]*nodeCostEntry
}

func effectiveNodeBreakdowns(session SessionSnapshot) []NodeCostBreakdown {
	if len(session.NodeBreakdown) > 0 {
		return session.NodeBreakdown
	}
	nodeID := strings.TrimSpace(session.NodeID)
	deploymentMode := strings.TrimSpace(session.DeploymentMode)
	if nodeID == "" && deploymentMode == "" {
		return nil
	}
	return []NodeCostBreakdown{{
		NodeID:            nodeID,
		DeploymentMode:    deploymentMode,
		Sessions:          1,
		InputTokens:       session.InputTokens,
		OutputTokens:      session.OutputTokens,
		Requests:          session.Requests,
		EstimatedRequests: session.EstimatedRequests,
		TotalUSD:          session.TotalUSD,
		LastSeen:          session.LastSeen.UTC(),
	}}
}

func sessionRepoBreakdowns(session SessionSnapshot) []RepoCostSnapshot {
	if len(session.RepoBreakdown) > 0 {
		return session.RepoBreakdown
	}
	repoPath := strings.TrimSpace(session.RepoPath)
	if repoPath == "" {
		return nil
	}
	return []RepoCostSnapshot{{
		RepoPath:          repoPath,
		InputTokens:       session.InputTokens,
		OutputTokens:      session.OutputTokens,
		Requests:          session.Requests,
		EstimatedRequests: session.EstimatedRequests,
		TotalUSD:          session.TotalUSD,
		LastSeen:          session.LastSeen.UTC(),
		NodeBreakdown:     effectiveNodeBreakdowns(session),
	}}
}

func effectiveRepoNodeBreakdowns(repo RepoCostSnapshot) []NodeCostBreakdown {
	if len(repo.NodeBreakdown) > 0 {
		return repo.NodeBreakdown
	}
	return nil
}

func normalizeSessionRepoBreakdowns(session SessionSnapshot) []RepoCostSnapshot {
	breakdowns := sessionRepoBreakdowns(session)
	if len(breakdowns) == 0 {
		return nil
	}
	repos := make(map[string]*repoCostEntry, len(breakdowns))
	for _, item := range breakdowns {
		repoPath := strings.TrimSpace(item.RepoPath)
		if repoPath == "" {
			continue
		}
		repo := repos[repoPath]
		if repo == nil {
			repo = &repoCostEntry{repoPath: repoPath, nodeBreakdown: make(map[string]*nodeCostEntry, 2)}
			repos[repoPath] = repo
		}
		repo.inputTokens += item.InputTokens
		repo.outputTokens += item.OutputTokens
		repo.requests += item.Requests
		repo.estimatedRequests += item.EstimatedRequests
		repo.totalUSD += item.TotalUSD
		if item.LastSeen.After(repo.lastSeen) {
			repo.lastSeen = item.LastSeen.UTC()
		}
		mergeNodeBreakdowns(repo.nodeBreakdown, item.NodeBreakdown)
	}
	return cloneRepoBreakdowns(repos)
}

func normalizeSessionNodeBreakdowns(session SessionSnapshot) []NodeCostBreakdown {
	breakdowns := effectiveNodeBreakdowns(session)
	if len(breakdowns) == 0 {
		return nil
	}
	nodes := make(map[string]*nodeCostEntry, len(breakdowns))
	mergeNodeBreakdowns(nodes, breakdowns)
	return cloneNodeBreakdowns(nodes)
}

func cloneNodeBreakdowns(nodes map[string]*nodeCostEntry) []NodeCostBreakdown {
	if len(nodes) == 0 {
		return nil
	}
	out := make([]NodeCostBreakdown, 0, len(nodes))
	for _, node := range nodes {
		out = append(out, NodeCostBreakdown{
			NodeID:            strings.TrimSpace(node.nodeID),
			DeploymentMode:    strings.TrimSpace(node.deploymentMode),
			Sessions:          node.sessions,
			InputTokens:       node.inputTokens,
			OutputTokens:      node.outputTokens,
			Requests:          node.requests,
			EstimatedRequests: node.estimatedRequests,
			TotalUSD:          node.totalUSD,
			LastSeen:          node.lastSeen.UTC(),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].TotalUSD == out[j].TotalUSD {
			if out[i].LastSeen.Equal(out[j].LastSeen) {
				if out[i].NodeID == out[j].NodeID {
					return out[i].DeploymentMode < out[j].DeploymentMode
				}
				return out[i].NodeID < out[j].NodeID
			}
			return out[i].LastSeen.After(out[j].LastSeen)
		}
		return out[i].TotalUSD > out[j].TotalUSD
	})
	return out
}

func cloneRepoBreakdowns(repos map[string]*repoCostEntry) []RepoCostSnapshot {
	if len(repos) == 0 {
		return nil
	}
	out := make([]RepoCostSnapshot, 0, len(repos))
	for _, repo := range repos {
		out = append(out, RepoCostSnapshot{
			RepoPath:          strings.TrimSpace(repo.repoPath),
			InputTokens:       repo.inputTokens,
			OutputTokens:      repo.outputTokens,
			Requests:          repo.requests,
			EstimatedRequests: repo.estimatedRequests,
			TotalUSD:          repo.totalUSD,
			LastSeen:          repo.lastSeen.UTC(),
			NodeBreakdown:     cloneNodeBreakdowns(repo.nodeBreakdown),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].TotalUSD == out[j].TotalUSD {
			if out[i].LastSeen.Equal(out[j].LastSeen) {
				return out[i].RepoPath < out[j].RepoPath
			}
			return out[i].LastSeen.After(out[j].LastSeen)
		}
		return out[i].TotalUSD > out[j].TotalUSD
	})
	return out
}

func mergeNodeBreakdowns(dst map[string]*nodeCostEntry, src []NodeCostBreakdown) {
	for _, item := range src {
		key := nodeBreakdownKey(item.NodeID, item.DeploymentMode)
		node := dst[key]
		if node == nil {
			node = &nodeCostEntry{nodeID: strings.TrimSpace(item.NodeID), deploymentMode: strings.TrimSpace(item.DeploymentMode)}
			dst[key] = node
		}
		node.sessions += maxInt(item.Sessions, 1)
		node.inputTokens += item.InputTokens
		node.outputTokens += item.OutputTokens
		node.requests += item.Requests
		node.estimatedRequests += item.EstimatedRequests
		node.totalUSD += item.TotalUSD
		if item.LastSeen.After(node.lastSeen) {
			node.lastSeen = item.LastSeen.UTC()
		}
	}
}

func nodeIdentityFromCall(call *model.ToolCall) (string, string) {
	if call == nil || call.Identity == nil {
		return "", ""
	}
	return strings.TrimSpace(call.Identity["node_id"]), strings.TrimSpace(call.Identity["deployment_mode"])
}

func nodeBreakdownKey(nodeID, deploymentMode string) string {
	return strings.TrimSpace(nodeID) + "\x00" + strings.TrimSpace(deploymentMode)
}

func maxInt(v, fallback int) int {
	if v > 0 {
		return v
	}
	return fallback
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

func ingressModeFromCall(call *model.ToolCall) string {
	if call == nil || call.Identity == nil {
		return ""
	}
	return strings.TrimSpace(call.Identity["ingress_mode"])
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

package clusterstate

import (
	"errors"
	"sort"
	"strings"
	"sync"
	"time"

	"indie/internal/approval"
	"indie/internal/audit"
	"indie/internal/cost"
	"indie/internal/model"
)

type BackendKind string

const (
	BackendMemory   BackendKind = "memory"
	BackendSQLite   BackendKind = "sqlite"
	BackendPostgres BackendKind = "postgres"
	BackendRedis    BackendKind = "redis"
)

var (
	ErrConfigVersionRequired = errors.New("cluster config version is required")
	ErrNodeIDRequired        = errors.New("cluster node id is required")
	ErrNodeStateRequired     = errors.New("cluster node state is required")
	ErrNodeNotFound          = errors.New("cluster node registration not found")
)

type ApprovalStore interface {
	Create(call *model.ToolCall, reason string, timeout time.Duration) (approval.Pending, error)
	Wait(requestID string, timeout time.Duration) (model.Decision, approval.Pending, error)
	Resolve(requestID, nonce string, decision model.Decision) (approval.Pending, error)
	ListPending(limit int) []approval.Pending
	ListHistory(limit int) []approval.Pending
}

type AuditStore interface {
	Log(event model.AuditEvent)
	ListRecent(limit int) ([]model.AuditEvent, error)
	ListSince(since time.Time, limit int) ([]model.AuditEvent, error)
	VerifyChain(limit int) (audit.VerifyResult, error)
}

type AnalyticsStore interface {
	Observe(call *model.ToolCall) cost.Result
	ObserveAt(call *model.ToolCall, now time.Time) cost.Result
	Snapshot() cost.Snapshot
	IsBlocked(sessionID string) (bool, float64)
}

type ConfigVersionStore interface {
	Put(version ConfigVersion) (ConfigVersion, error)
	Get(version string) (ConfigVersion, bool, error)
	Latest() (ConfigVersion, bool, error)
	List(limit int) ([]ConfigVersion, error)
}

type NodeRegistry interface {
	Upsert(node NodeRegistration) (NodeRegistration, error)
	Heartbeat(nodeID string, at time.Time) (NodeRegistration, error)
	SetState(nodeID string, state NodeState, at time.Time) (NodeRegistration, error)
	Get(nodeID string) (NodeRegistration, bool, error)
	List(clusterID string, limit int) ([]NodeRegistration, error)
}

type Stores struct {
	Approvals      ApprovalStore
	Audit          AuditStore
	Analytics      AnalyticsStore
	ConfigVersions ConfigVersionStore
	Nodes          NodeRegistry
}

type Profile struct {
	Approvals      BackendKind `json:"approvals"`
	Audit          BackendKind `json:"audit"`
	Analytics      BackendKind `json:"analytics"`
	ConfigVersions BackendKind `json:"config_versions"`
	Nodes          BackendKind `json:"nodes"`
}

type backendDescriber interface {
	BackendKind() BackendKind
}

func NewLocalStores(approvals ApprovalStore, audits AuditStore, analytics AnalyticsStore) *Stores {
	return &Stores{
		Approvals:      approvals,
		Audit:          audits,
		Analytics:      analytics,
		ConfigVersions: NewMemoryConfigVersionStore(),
		Nodes:          NewMemoryNodeRegistry(),
	}
}

func (s *Stores) Profile() Profile {
	if s == nil {
		return Profile{}
	}
	return Profile{
		Approvals:      backendKindOf(s.Approvals, BackendMemory),
		Audit:          backendKindOf(s.Audit, BackendMemory),
		Analytics:      backendKindOf(s.Analytics, BackendMemory),
		ConfigVersions: backendKindOf(s.ConfigVersions, BackendMemory),
		Nodes:          backendKindOf(s.Nodes, BackendMemory),
	}
}

func backendKindOf(v any, fallback BackendKind) BackendKind {
	if describer, ok := v.(backendDescriber); ok {
		if kind := describer.BackendKind(); kind != "" {
			return kind
		}
	}
	return fallback
}

type ApprovalAdapter struct {
	store   *approval.Store
	backend BackendKind
}

func NewApprovalAdapter(store *approval.Store, backend BackendKind) *ApprovalAdapter {
	if backend == "" {
		backend = BackendMemory
	}
	return &ApprovalAdapter{store: store, backend: backend}
}

func (a *ApprovalAdapter) BackendKind() BackendKind {
	if a == nil {
		return ""
	}
	return a.backend
}

func (a *ApprovalAdapter) Create(call *model.ToolCall, reason string, timeout time.Duration) (approval.Pending, error) {
	return a.store.Create(call, reason, timeout)
}

func (a *ApprovalAdapter) Wait(requestID string, timeout time.Duration) (model.Decision, approval.Pending, error) {
	return a.store.Wait(requestID, timeout)
}

func (a *ApprovalAdapter) Resolve(requestID, nonce string, decision model.Decision) (approval.Pending, error) {
	return a.store.Resolve(requestID, nonce, decision)
}

func (a *ApprovalAdapter) ListPending(limit int) []approval.Pending {
	return a.store.ListPending(limit)
}

func (a *ApprovalAdapter) ListHistory(limit int) []approval.Pending {
	return a.store.ListHistory(limit)
}

type AuditAdapter struct {
	logger  *audit.Logger
	backend BackendKind
}

func NewAuditAdapter(logger *audit.Logger, backend BackendKind) *AuditAdapter {
	if backend == "" {
		backend = BackendSQLite
	}
	return &AuditAdapter{logger: logger, backend: backend}
}

func (a *AuditAdapter) BackendKind() BackendKind {
	if a == nil {
		return ""
	}
	return a.backend
}

func (a *AuditAdapter) Log(event model.AuditEvent) {
	a.logger.Log(event)
}

func (a *AuditAdapter) ListRecent(limit int) ([]model.AuditEvent, error) {
	return a.logger.ListRecent(limit)
}

func (a *AuditAdapter) ListSince(since time.Time, limit int) ([]model.AuditEvent, error) {
	return a.logger.ListSince(since, limit)
}

func (a *AuditAdapter) VerifyChain(limit int) (audit.VerifyResult, error) {
	return a.logger.VerifyChain(limit)
}

type AnalyticsAdapter struct {
	engine  *cost.Engine
	backend BackendKind
}

func NewAnalyticsAdapter(engine *cost.Engine, backend BackendKind) *AnalyticsAdapter {
	if backend == "" {
		backend = BackendMemory
	}
	return &AnalyticsAdapter{engine: engine, backend: backend}
}

func (a *AnalyticsAdapter) BackendKind() BackendKind {
	if a == nil {
		return ""
	}
	return a.backend
}

func (a *AnalyticsAdapter) Observe(call *model.ToolCall) cost.Result {
	return a.engine.Observe(call)
}

func (a *AnalyticsAdapter) ObserveAt(call *model.ToolCall, now time.Time) cost.Result {
	return a.engine.ObserveAt(call, now)
}

func (a *AnalyticsAdapter) Snapshot() cost.Snapshot {
	return a.engine.Snapshot()
}

func (a *AnalyticsAdapter) IsBlocked(sessionID string) (bool, float64) {
	return a.engine.IsBlocked(sessionID)
}

type ConfigVersion struct {
	Version        string            `json:"version"`
	ClusterID      string            `json:"cluster_id,omitempty"`
	DeploymentMode string            `json:"deployment_mode,omitempty"`
	NodeID         string            `json:"node_id,omitempty"`
	Source         string            `json:"source,omitempty"`
	Hash           string            `json:"hash,omitempty"`
	AppliedAt      time.Time         `json:"applied_at"`
	Metadata       map[string]string `json:"metadata,omitempty"`
}

type MemoryConfigVersionStore struct {
	mu    sync.RWMutex
	items map[string]ConfigVersion
}

func NewMemoryConfigVersionStore() *MemoryConfigVersionStore {
	return &MemoryConfigVersionStore{items: make(map[string]ConfigVersion, 8)}
}

func (s *MemoryConfigVersionStore) BackendKind() BackendKind {
	return BackendMemory
}

func (s *MemoryConfigVersionStore) Put(version ConfigVersion) (ConfigVersion, error) {
	version = normalizeConfigVersion(version)
	if version.Version == "" {
		return ConfigVersion{}, ErrConfigVersionRequired
	}
	s.mu.Lock()
	if existing, ok := s.items[version.Version]; ok {
		version = mergeConfigVersionCoverage(existing, version)
	}
	s.items[version.Version] = version
	s.mu.Unlock()
	return cloneConfigVersion(version), nil
}

func (s *MemoryConfigVersionStore) Get(version string) (ConfigVersion, bool, error) {
	version = strings.TrimSpace(version)
	if version == "" {
		return ConfigVersion{}, false, nil
	}
	s.mu.RLock()
	item, ok := s.items[version]
	s.mu.RUnlock()
	if !ok {
		return ConfigVersion{}, false, nil
	}
	return cloneConfigVersion(item), true, nil
}

func (s *MemoryConfigVersionStore) Latest() (ConfigVersion, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if len(s.items) == 0 {
		return ConfigVersion{}, false, nil
	}
	items := make([]ConfigVersion, 0, len(s.items))
	for _, item := range s.items {
		items = append(items, cloneConfigVersion(item))
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].AppliedAt.Equal(items[j].AppliedAt) {
			return items[i].Version > items[j].Version
		}
		return items[i].AppliedAt.After(items[j].AppliedAt)
	})
	return items[0], true, nil
}

func (s *MemoryConfigVersionStore) List(limit int) ([]ConfigVersion, error) {
	if limit <= 0 || limit > 1000 {
		limit = 100
	}
	s.mu.RLock()
	items := make([]ConfigVersion, 0, len(s.items))
	for _, item := range s.items {
		items = append(items, cloneConfigVersion(item))
	}
	s.mu.RUnlock()
	sort.Slice(items, func(i, j int) bool {
		if items[i].AppliedAt.Equal(items[j].AppliedAt) {
			return items[i].Version > items[j].Version
		}
		return items[i].AppliedAt.After(items[j].AppliedAt)
	})
	if len(items) > limit {
		items = items[:limit]
	}
	return items, nil
}

func normalizeConfigVersion(version ConfigVersion) ConfigVersion {
	version.Version = strings.TrimSpace(version.Version)
	version.ClusterID = strings.TrimSpace(version.ClusterID)
	version.DeploymentMode = strings.TrimSpace(version.DeploymentMode)
	version.NodeID = strings.TrimSpace(version.NodeID)
	version.Source = strings.TrimSpace(version.Source)
	version.Hash = strings.TrimSpace(version.Hash)
	if version.AppliedAt.IsZero() {
		version.AppliedAt = time.Now().UTC()
	} else {
		version.AppliedAt = version.AppliedAt.UTC()
	}
	version.Metadata = cloneStringMap(version.Metadata)
	return version
}

func cloneConfigVersion(version ConfigVersion) ConfigVersion {
	version.Metadata = cloneStringMap(version.Metadata)
	return version
}

type NodeState string

const (
	NodeStateStarting NodeState = "STARTING"
	NodeStateReady    NodeState = "READY"
	NodeStateDraining NodeState = "DRAINING"
	NodeStateExited   NodeState = "EXITED"
	NodeStateStale    NodeState = "STALE"
)

type NodeRegistration struct {
	NodeID         string                 `json:"node_id"`
	ClusterID      string                 `json:"cluster_id,omitempty"`
	DeploymentMode string                 `json:"deployment_mode,omitempty"`
	Version        string                 `json:"version,omitempty"`
	State          NodeState              `json:"state"`
	Ready          bool                   `json:"ready"`
	RegisteredAt   time.Time              `json:"registered_at"`
	LastHeartbeat  time.Time              `json:"last_heartbeat"`
	ListenAddrs    []string               `json:"listen_addrs,omitempty"`
	Channels       []model.TrafficChannel `json:"channels,omitempty"`
	Metadata       map[string]string      `json:"metadata,omitempty"`
}

type MemoryNodeRegistry struct {
	mu    sync.RWMutex
	items map[string]NodeRegistration
}

func NewMemoryNodeRegistry() *MemoryNodeRegistry {
	return &MemoryNodeRegistry{items: make(map[string]NodeRegistration, 8)}
}

func (r *MemoryNodeRegistry) BackendKind() BackendKind {
	return BackendMemory
}

func (r *MemoryNodeRegistry) Upsert(node NodeRegistration) (NodeRegistration, error) {
	nodeID := strings.TrimSpace(node.NodeID)
	if nodeID == "" {
		return NodeRegistration{}, ErrNodeIDRequired
	}
	now := time.Now().UTC()
	r.mu.Lock()
	existing, ok := r.items[nodeID]
	normalized := normalizeNodeRegistration(node, now)
	if ok {
		if node.RegisteredAt.IsZero() {
			normalized.RegisteredAt = existing.RegisteredAt
		}
		if node.LastHeartbeat.IsZero() {
			normalized.LastHeartbeat = maxTime(existing.LastHeartbeat, normalized.LastHeartbeat)
		}
	}
	r.items[nodeID] = normalized
	r.mu.Unlock()
	return cloneNodeRegistration(normalized), nil
}

func (r *MemoryNodeRegistry) Heartbeat(nodeID string, at time.Time) (NodeRegistration, error) {
	nodeID = strings.TrimSpace(nodeID)
	if nodeID == "" {
		return NodeRegistration{}, ErrNodeIDRequired
	}
	if at.IsZero() {
		at = time.Now().UTC()
	} else {
		at = at.UTC()
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	node, ok := r.items[nodeID]
	if !ok {
		return NodeRegistration{}, ErrNodeNotFound
	}
	node.LastHeartbeat = at
	r.items[nodeID] = node
	return cloneNodeRegistration(node), nil
}

func (r *MemoryNodeRegistry) SetState(nodeID string, state NodeState, at time.Time) (NodeRegistration, error) {
	nodeID = strings.TrimSpace(nodeID)
	if nodeID == "" {
		return NodeRegistration{}, ErrNodeIDRequired
	}
	state = NodeState(strings.TrimSpace(string(state)))
	if state == "" {
		return NodeRegistration{}, ErrNodeStateRequired
	}
	if at.IsZero() {
		at = time.Now().UTC()
	} else {
		at = at.UTC()
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	node, ok := r.items[nodeID]
	if !ok {
		return NodeRegistration{}, ErrNodeNotFound
	}
	node.State = state
	node.Ready = state == NodeStateReady
	node.LastHeartbeat = at
	r.items[nodeID] = node
	return cloneNodeRegistration(node), nil
}

func (r *MemoryNodeRegistry) Get(nodeID string) (NodeRegistration, bool, error) {
	nodeID = strings.TrimSpace(nodeID)
	if nodeID == "" {
		return NodeRegistration{}, false, nil
	}
	r.mu.RLock()
	node, ok := r.items[nodeID]
	r.mu.RUnlock()
	if !ok {
		return NodeRegistration{}, false, nil
	}
	return cloneNodeRegistration(node), true, nil
}

func (r *MemoryNodeRegistry) List(clusterID string, limit int) ([]NodeRegistration, error) {
	if limit <= 0 || limit > 1000 {
		limit = 100
	}
	clusterID = strings.TrimSpace(clusterID)
	r.mu.RLock()
	items := make([]NodeRegistration, 0, len(r.items))
	for _, item := range r.items {
		if clusterID != "" && item.ClusterID != clusterID {
			continue
		}
		items = append(items, cloneNodeRegistration(item))
	}
	r.mu.RUnlock()
	sort.Slice(items, func(i, j int) bool {
		if items[i].LastHeartbeat.Equal(items[j].LastHeartbeat) {
			return items[i].NodeID < items[j].NodeID
		}
		return items[i].LastHeartbeat.After(items[j].LastHeartbeat)
	})
	if len(items) > limit {
		items = items[:limit]
	}
	return items, nil
}

func normalizeNodeRegistration(node NodeRegistration, now time.Time) NodeRegistration {
	node.NodeID = strings.TrimSpace(node.NodeID)
	node.ClusterID = strings.TrimSpace(node.ClusterID)
	node.DeploymentMode = strings.TrimSpace(node.DeploymentMode)
	node.Version = strings.TrimSpace(node.Version)
	if node.State == "" {
		if node.Ready {
			node.State = NodeStateReady
		} else {
			node.State = NodeStateStarting
		}
	} else {
		node.State = NodeState(strings.TrimSpace(string(node.State)))
	}
	node.Ready = node.State == NodeStateReady
	if node.RegisteredAt.IsZero() {
		node.RegisteredAt = now
	} else {
		node.RegisteredAt = node.RegisteredAt.UTC()
	}
	if node.LastHeartbeat.IsZero() {
		node.LastHeartbeat = node.RegisteredAt
	} else {
		node.LastHeartbeat = node.LastHeartbeat.UTC()
	}
	node.ListenAddrs = cloneStrings(node.ListenAddrs)
	node.Channels = append([]model.TrafficChannel(nil), node.Channels...)
	node.Metadata = cloneStringMap(node.Metadata)
	return node
}

func cloneNodeRegistration(node NodeRegistration) NodeRegistration {
	node.ListenAddrs = cloneStrings(node.ListenAddrs)
	node.Channels = append([]model.TrafficChannel(nil), node.Channels...)
	node.Metadata = cloneStringMap(node.Metadata)
	return node
}

func cloneStrings(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	out := make([]string, 0, len(values))
	for _, value := range values {
		trimmed := strings.TrimSpace(value)
		if trimmed == "" {
			continue
		}
		out = append(out, trimmed)
	}
	return out
}

func cloneStringMap(values map[string]string) map[string]string {
	if len(values) == 0 {
		return nil
	}
	out := make(map[string]string, len(values))
	for key, value := range values {
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		out[key] = strings.TrimSpace(value)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func maxTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

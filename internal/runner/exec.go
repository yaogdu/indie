package runner

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"encoding/hex"

	"github.com/fsnotify/fsnotify"
	"gopkg.in/yaml.v3"

	"indie/internal/approval"
	"indie/internal/audit"
	"indie/internal/auth"
	"indie/internal/channel"
	"indie/internal/clusterstate"
	"indie/internal/config"
	"indie/internal/consoleauth"
	"indie/internal/cost"
	"indie/internal/dashboard"
	"indie/internal/egress"
	"indie/internal/enterprise"
	"indie/internal/hostguard"
	"indie/internal/metrics"
	"indie/internal/model"
	"indie/internal/netutil"
	"indie/internal/obfuscator"
	"indie/internal/policy"
	"indie/internal/pricing"
	"indie/internal/process"
	"indie/internal/protocol/codec"
	"indie/internal/risk"
	"indie/internal/runtimeconfig"
	"indie/internal/semantic"
	"indie/internal/session"
	"indie/internal/sse"
	"indie/internal/ulog"
)

var sensitivePattern = regexp.MustCompile(`(?i)\b(sk-[a-z0-9]{20,}|AKIA[0-9A-Z]{16})\b`)

type runtimeState struct {
	mu                    sync.RWMutex
	cfg                   config.Config
	policy                *policy.Engine
	subject               string
	identity              map[string]string
	interceptEnabled      bool
	interceptReason       string
	interceptEnteredAt    time.Time
	interceptAutoRecover  time.Time
	interceptAutoDuration time.Duration
	interceptHook         func(enabled bool, reason string, now time.Time, autoRecoverAt time.Time)
	preflight             *preflightCircuit
	transparent           transparentInterceptionRuntimeSnapshot
	ingressGovernance     ingressGovernanceSnapshot
	consoleAuth           *consoleauth.Service
}

type pricingWarning struct {
	At      time.Time `json:"at"`
	Message string    `json:"message"`
}

type pricingTracker struct {
	mu sync.RWMutex

	remoteURL      string
	pricingFile    string
	lastRates      pricing.Rates
	lastSyncAt     time.Time
	warningCount   int
	lastWarning    string
	warningsRecent []pricingWarning
}

func newPricingTracker(remoteURL, pricingFile string, rates pricing.Rates) *pricingTracker {
	return &pricingTracker{
		remoteURL:      strings.TrimSpace(remoteURL),
		pricingFile:    strings.TrimSpace(pricingFile),
		lastRates:      rates,
		warningsRecent: make([]pricingWarning, 0, 24),
	}
}

func (p *pricingTracker) RecordWarning(msg string) {
	msg = strings.TrimSpace(msg)
	if msg == "" {
		return
	}
	now := time.Now().UTC()
	p.mu.Lock()
	defer p.mu.Unlock()
	p.warningCount++
	p.lastWarning = msg
	p.warningsRecent = append(p.warningsRecent, pricingWarning{
		At:      now,
		Message: msg,
	})
	if len(p.warningsRecent) > 20 {
		p.warningsRecent = append([]pricingWarning(nil), p.warningsRecent[len(p.warningsRecent)-20:]...)
	}
}

func (p *pricingTracker) RecordRates(r ratesWithTime) {
	p.mu.Lock()
	p.lastRates = r.Rates
	p.lastSyncAt = r.SyncAt.UTC()
	p.mu.Unlock()
}

func (p *pricingTracker) Snapshot() map[string]any {
	p.mu.RLock()
	defer p.mu.RUnlock()
	warnings := make([]pricingWarning, len(p.warningsRecent))
	copy(warnings, p.warningsRecent)

	lastUpdated := ""
	if !p.lastRates.LastUpdated.IsZero() {
		lastUpdated = p.lastRates.LastUpdated.UTC().Format(time.RFC3339)
	}
	lastSync := ""
	if !p.lastSyncAt.IsZero() {
		lastSync = p.lastSyncAt.Format(time.RFC3339)
	}
	return map[string]any{
		"remote_enabled": p.remoteURL != "",
		"remote_url":     p.remoteURL,
		"pricing_file":   p.pricingFile,
		"source":         p.lastRates.Source,
		"stale":          p.lastRates.Stale,
		"last_updated":   lastUpdated,
		"last_sync_at":   lastSync,
		"model_count":    len(p.lastRates.Models),
		"warning_count":  p.warningCount,
		"last_warning":   p.lastWarning,
		"warnings":       warnings,
	}
}

type ratesWithTime struct {
	Rates  pricing.Rates
	SyncAt time.Time
}

type reloadEvent struct {
	Timestamp       time.Time `json:"timestamp"`
	Source          string    `json:"source"`
	Success         bool      `json:"success"`
	Error           string    `json:"error,omitempty"`
	IgnoredCount    int       `json:"ignored_count"`
	GeneratedToken  bool      `json:"generated_token"`
	EffectivePolicy string    `json:"effective_policy,omitempty"`
}

type handoffEvent struct {
	Timestamp         time.Time `json:"timestamp"`
	Status            string    `json:"status"`
	Reason            string    `json:"reason,omitempty"`
	WorkerPID         int       `json:"worker_pid,omitempty"`
	PreviousWorkerPID int       `json:"previous_worker_pid,omitempty"`
	ReplacementPID    int       `json:"replacement_pid,omitempty"`
	Error             string    `json:"error,omitempty"`
}

type lifecycleTracker struct {
	mu sync.RWMutex

	startedAt     time.Time
	workerPID     int
	workerStarted time.Time
	childPID      int
	childStarted  time.Time
	childExited   bool
	childExitAt   time.Time
	childExitErr  string

	reloadCount int
	lastReload  time.Time
	reloads     []reloadEvent

	handoffStatus        string
	handoffReason        string
	handoffRequestedAt   time.Time
	handoffCompletedAt   time.Time
	handoffError         string
	previousWorkerPID    int
	replacementWorkerPID int
	handoffs             []handoffEvent
}

func newLifecycleTracker(now time.Time) *lifecycleTracker {
	return &lifecycleTracker{
		startedAt: now.UTC(),
		reloads:   make([]reloadEvent, 0, 32),
		handoffs:  make([]handoffEvent, 0, 12),
	}
}

func (l *lifecycleTracker) appendHandoffEventLocked(status, reason string, workerPID, previousPID, replacementPID int, err string, now time.Time) {
	l.handoffs = append(l.handoffs, handoffEvent{
		Timestamp:         now.UTC(),
		Status:            strings.TrimSpace(status),
		Reason:            strings.TrimSpace(reason),
		WorkerPID:         workerPID,
		PreviousWorkerPID: previousPID,
		ReplacementPID:    replacementPID,
		Error:             strings.TrimSpace(err),
	})
	if len(l.handoffs) > 10 {
		l.handoffs = append([]handoffEvent(nil), l.handoffs[len(l.handoffs)-10:]...)
	}
}

func (l *lifecycleTracker) SetWorkerStart(pid int, now time.Time) {
	if now.IsZero() {
		now = time.Now()
	}
	l.mu.Lock()
	l.workerPID = pid
	l.workerStarted = now.UTC()
	if l.handoffStatus == "" {
		l.handoffStatus = "active"
	}
	l.mu.Unlock()
}

func (l *lifecycleTracker) SetChildStart(pid int, now time.Time) {
	l.mu.Lock()
	l.childPID = pid
	l.childStarted = now.UTC()
	l.childExited = false
	l.childExitAt = time.Time{}
	l.childExitErr = ""
	l.mu.Unlock()
}

func (l *lifecycleTracker) SetChildExit(err error, now time.Time) {
	l.mu.Lock()
	l.childExited = true
	l.childExitAt = now.UTC()
	if err != nil && !errors.Is(err, io.EOF) {
		l.childExitErr = err.Error()
	} else {
		l.childExitErr = ""
	}
	l.mu.Unlock()
}

func (l *lifecycleTracker) MarkRestartRequested(reason string, now time.Time) {
	if now.IsZero() {
		now = time.Now()
	}
	reason = strings.TrimSpace(reason)
	l.mu.Lock()
	l.handoffStatus = "starting_replacement"
	l.handoffReason = reason
	l.handoffRequestedAt = now.UTC()
	l.handoffCompletedAt = time.Time{}
	l.handoffError = ""
	l.previousWorkerPID = l.workerPID
	l.replacementWorkerPID = 0
	l.appendHandoffEventLocked(l.handoffStatus, reason, l.workerPID, l.previousWorkerPID, 0, "", now)
	l.mu.Unlock()
}

func (l *lifecycleTracker) MarkRestartFailed(reason string, err error, now time.Time) {
	if now.IsZero() {
		now = time.Now()
	}
	reason = strings.TrimSpace(reason)
	errText := ""
	if err != nil {
		errText = err.Error()
	}
	l.mu.Lock()
	if reason == "" {
		reason = l.handoffReason
	}
	l.handoffStatus = "restart_failed"
	l.handoffReason = reason
	l.handoffError = errText
	l.handoffCompletedAt = now.UTC()
	l.appendHandoffEventLocked(l.handoffStatus, reason, l.workerPID, l.previousWorkerPID, l.replacementWorkerPID, errText, now)
	l.mu.Unlock()
}

func (l *lifecycleTracker) MarkRestartDraining(reason string, replacementPID int, now time.Time) {
	if now.IsZero() {
		now = time.Now()
	}
	reason = strings.TrimSpace(reason)
	l.mu.Lock()
	if reason == "" {
		reason = l.handoffReason
	}
	l.handoffStatus = "draining_old"
	l.handoffReason = reason
	l.replacementWorkerPID = replacementPID
	l.handoffCompletedAt = now.UTC()
	l.handoffError = ""
	l.appendHandoffEventLocked(l.handoffStatus, reason, l.workerPID, l.previousWorkerPID, replacementPID, "", now)
	l.mu.Unlock()
}

func (l *lifecycleTracker) MarkRestartActivated(previousPID int, reason string, requestedAt, now time.Time) {
	if previousPID <= 0 && strings.TrimSpace(reason) == "" {
		return
	}
	if now.IsZero() {
		now = time.Now()
	}
	reason = strings.TrimSpace(reason)
	l.mu.Lock()
	l.previousWorkerPID = previousPID
	l.replacementWorkerPID = l.workerPID
	l.handoffStatus = "replacement_active"
	l.handoffReason = reason
	if !requestedAt.IsZero() {
		l.handoffRequestedAt = requestedAt.UTC()
	}
	l.handoffCompletedAt = now.UTC()
	l.handoffError = ""
	l.appendHandoffEventLocked(l.handoffStatus, reason, l.workerPID, previousPID, l.replacementWorkerPID, "", now)
	l.mu.Unlock()
}

func (l *lifecycleTracker) RecordReload(source string, outcome *runtimeReloadOutcome, err error, now time.Time) {
	ev := reloadEvent{
		Timestamp: now.UTC(),
		Source:    strings.TrimSpace(source),
		Success:   err == nil,
	}
	if err != nil {
		ev.Error = err.Error()
	} else if outcome != nil {
		ev.IgnoredCount = len(outcome.Ignored)
		ev.GeneratedToken = outcome.Generated
		ev.EffectivePolicy = outcome.Effective.PolicyFile
	}

	l.mu.Lock()
	defer l.mu.Unlock()
	l.reloadCount++
	l.lastReload = ev.Timestamp
	l.reloads = append(l.reloads, ev)
	if len(l.reloads) > 20 {
		l.reloads = append([]reloadEvent(nil), l.reloads[len(l.reloads)-20:]...)
	}
}

func (l *lifecycleTracker) Snapshot() map[string]any {
	l.mu.RLock()
	defer l.mu.RUnlock()
	events := make([]reloadEvent, len(l.reloads))
	copy(events, l.reloads)
	handoffs := make([]handoffEvent, len(l.handoffs))
	copy(handoffs, l.handoffs)
	lastReload := ""
	if !l.lastReload.IsZero() {
		lastReload = l.lastReload.Format(time.RFC3339)
	}
	started := ""
	if !l.startedAt.IsZero() {
		started = l.startedAt.Format(time.RFC3339)
	}
	workerStarted := ""
	if !l.workerStarted.IsZero() {
		workerStarted = l.workerStarted.Format(time.RFC3339)
	}
	childStarted := ""
	if !l.childStarted.IsZero() {
		childStarted = l.childStarted.Format(time.RFC3339)
	}
	childExit := ""
	if !l.childExitAt.IsZero() {
		childExit = l.childExitAt.Format(time.RFC3339)
	}
	handoffRequested := ""
	if !l.handoffRequestedAt.IsZero() {
		handoffRequested = l.handoffRequestedAt.Format(time.RFC3339)
	}
	handoffCompleted := ""
	if !l.handoffCompletedAt.IsZero() {
		handoffCompleted = l.handoffCompletedAt.Format(time.RFC3339)
	}
	status := strings.TrimSpace(l.handoffStatus)
	if status == "" {
		status = "active"
	}
	return map[string]any{
		"started_at":             started,
		"worker_pid":             l.workerPID,
		"worker_started_at":      workerStarted,
		"child_pid":              l.childPID,
		"child_started_at":       childStarted,
		"child_exited":           l.childExited,
		"child_exited_at":        childExit,
		"child_exit_error":       l.childExitErr,
		"reload_count":           l.reloadCount,
		"last_reload_at":         lastReload,
		"reload_events":          events,
		"handoff_status":         status,
		"handoff_reason":         l.handoffReason,
		"handoff_requested_at":   handoffRequested,
		"handoff_completed_at":   handoffCompleted,
		"handoff_error":          l.handoffError,
		"previous_worker_pid":    l.previousWorkerPID,
		"replacement_worker_pid": l.replacementWorkerPID,
		"handoff_events":         handoffs,
	}
}

func newRuntimeState(cfg config.Config, pe *policy.Engine, consoleAuthSvc ...*consoleauth.Service) *runtimeState {
	var authSvc *consoleauth.Service
	if len(consoleAuthSvc) > 0 {
		authSvc = consoleAuthSvc[0]
	}
	return &runtimeState{
		cfg:               cfg,
		policy:            pe,
		identity:          make(map[string]string, 8),
		transparent:       defaultTransparentInterceptionSnapshot(),
		ingressGovernance: defaultIngressGovernanceSnapshot(cfg),
		consoleAuth:       authSvc,
	}
}

func (s *runtimeState) Snapshot() (config.Config, *policy.Engine) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg, s.policy
}

func (s *runtimeState) Config() config.Config {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg
}

func (s *runtimeState) ConsoleAuth() *consoleauth.Service {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.consoleAuth
}

func (s *runtimeState) TransparentInterceptionSnapshot() transparentInterceptionRuntimeSnapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.transparent
}

func (s *runtimeState) SetTransparentInterceptionSnapshot(snapshot transparentInterceptionRuntimeSnapshot) {
	s.mu.Lock()
	s.transparent = normalizeTransparentInterceptionSnapshot(snapshot)
	s.mu.Unlock()
}

func (s *runtimeState) IngressGovernanceSnapshot() ingressGovernanceSnapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.ingressGovernance
}

func (s *runtimeState) SetIngressGovernanceSnapshot(snapshot ingressGovernanceSnapshot) {
	s.mu.Lock()
	s.ingressGovernance = normalizeIngressGovernanceSnapshot(snapshot)
	s.mu.Unlock()
}

func (s *runtimeState) ChannelEnabled(channel model.TrafficChannel) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg.ChannelEnabled(channel)
}

func (s *runtimeState) Update(cfg config.Config, pe *policy.Engine) {
	s.mu.Lock()
	s.cfg = cfg
	s.policy = pe
	s.mu.Unlock()
}

func (s *runtimeState) SetEnterpriseIdentity(subject string, identity map[string]string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.subject = strings.TrimSpace(subject)
	s.identity = augmentRuntimeIdentity(s.cfg, identity)
}

func (s *runtimeState) EnterpriseIdentity() (string, map[string]string) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	copyIdentity := make(map[string]string, len(s.identity))
	for k, v := range s.identity {
		copyIdentity[k] = v
	}
	return s.subject, copyIdentity
}

func augmentRuntimeIdentity(cfg config.Config, identity map[string]string) map[string]string {
	augmented := make(map[string]string, len(identity)+6)
	for k, v := range identity {
		key := strings.TrimSpace(k)
		if key == "" {
			continue
		}
		augmented[key] = strings.TrimSpace(v)
	}
	augmented["deployment_mode"] = cfg.DeploymentMode()
	if nodeID := deploymentNodeID(cfg); nodeID != "" {
		augmented["node_id"] = nodeID
	}
	if clusterID := strings.TrimSpace(cfg.Deployment.ClusterID); clusterID != "" {
		augmented["cluster_id"] = clusterID
	}
	augmented["l_ipc_scope"] = "node-local"
	augmented["host_guard_scope"] = "node-local"
	return augmented
}

func deploymentNodeID(cfg config.Config) string {
	if nodeID := strings.TrimSpace(cfg.Deployment.NodeID); nodeID != "" {
		return nodeID
	}
	if host, err := os.Hostname(); err == nil {
		if host = strings.TrimSpace(host); host != "" {
			return host
		}
	}
	return "indie-node"
}

func deploymentSystemSnapshot(cfg config.Config) map[string]any {
	nodeLocal := make([]string, 0, len(cfg.NodeLocalChannels()))
	for _, ch := range cfg.NodeLocalChannels() {
		nodeLocal = append(nodeLocal, string(ch))
	}
	gatewayIngress := make([]string, 0, len(cfg.GatewayIngressChannels()))
	for _, ch := range cfg.GatewayIngressChannels() {
		gatewayIngress = append(gatewayIngress, string(ch))
	}
	return map[string]any{
		"mode":                     cfg.DeploymentMode(),
		"node_id":                  deploymentNodeID(cfg),
		"cluster_id":               strings.TrimSpace(cfg.Deployment.ClusterID),
		"node_local_channels":      nodeLocal,
		"gateway_ingress_channels": gatewayIngress,
		"cluster_supported":        cfg.IsClusteredDeployment(),
	}
}

func clusterSupportWarnings(cfg config.Config, sharedProfile clusterstate.Profile, coordinationProfile clusterstate.CoordinationProfile) []string {
	if !cfg.IsClusteredDeployment() {
		return nil
	}
	warnings := make([]string, 0, 4)
	if sharedProfile.Analytics != clusterstate.BackendPostgres || sharedProfile.Audit != clusterstate.BackendPostgres || sharedProfile.Approvals != clusterstate.BackendPostgres || sharedProfile.ConfigVersions != clusterstate.BackendPostgres || sharedProfile.Nodes != clusterstate.BackendPostgres {
		warnings = append(warnings, "clustered-active-active is only fully supported with shared_state driver=postgres")
	}
	if coordinationProfile.Driver != clusterstate.BackendRedis {
		warnings = append(warnings, "clustered-active-active is only fully supported with coordination driver=redis")
	}
	return warnings
}

func clusterSupportSnapshot(cfg config.Config, sharedProfile clusterstate.Profile, coordinationProfile clusterstate.CoordinationProfile) map[string]any {
	warnings := clusterSupportWarnings(cfg, sharedProfile, coordinationProfile)
	return map[string]any{
		"enabled":             cfg.IsClusteredDeployment(),
		"supported_topology":  cfg.IsClusteredDeployment() && len(warnings) == 0,
		"warnings":            warnings,
		"shared_state_driver": cfg.SharedStateDriver(),
		"coordination_driver": coordinationProfile.Driver,
	}
}

func clusterOperationsSnapshot(cfg config.Config, stores *clusterstate.Stores, approvals approval.RuntimeStore, coordinationProfile clusterstate.CoordinationProfile, now time.Time) map[string]any {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	out := map[string]any{
		"enabled":                 cfg.IsClusteredDeployment(),
		"cluster_id":              strings.TrimSpace(cfg.Deployment.ClusterID),
		"coordination_driver":     coordinationProfile.Driver,
		"pending_approval_count":  0,
		"state_counts":            map[string]int{},
		"recent_config_versions":  []clusterstate.ConfigVersion{},
		"recent_approval_history": []approval.Pending{},
	}
	if approvals != nil {
		pending := approvals.ListPending(100)
		history := approvals.QueryHistory(approval.HistoryFilter{Limit: 10})
		out["pending_approval_count"] = len(pending)
		out["recent_pending_approvals"] = pending
		out["recent_approval_history"] = history
	}
	if stores == nil {
		return out
	}
	if stores.ConfigVersions != nil {
		if versions, err := stores.ConfigVersions.List(10); err == nil {
			out["recent_config_versions"] = versions
			if len(versions) > 0 {
				out["latest_config_version"] = versions[0]
			}
		}
	}
	if stores.Nodes == nil {
		return out
	}
	nodes, err := stores.Nodes.List(strings.TrimSpace(cfg.Deployment.ClusterID), 200)
	if err != nil {
		out["node_error"] = err.Error()
		return out
	}
	stateCounts := map[string]int{}
	staleCount := 0
	maxHeartbeatLagSeconds := 0
	heartbeatGrace := defaultClusterHeartbeatInterval * 3
	for _, node := range nodes {
		state := string(node.State)
		if node.State != clusterstate.NodeStateExited && !node.LastHeartbeat.IsZero() {
			lag := int(now.Sub(node.LastHeartbeat).Seconds())
			if lag > maxHeartbeatLagSeconds {
				maxHeartbeatLagSeconds = lag
			}
			if now.Sub(node.LastHeartbeat) > heartbeatGrace {
				state = string(clusterstate.NodeStateStale)
				staleCount++
			}
		}
		stateCounts[state]++
	}
	out["nodes"] = nodes
	out["node_count"] = len(nodes)
	out["stale_nodes"] = staleCount
	out["state_counts"] = stateCounts
	out["max_heartbeat_lag_seconds"] = maxHeartbeatLagSeconds
	return out
}

func (s *runtimeState) ConfigureIntercept(defaultAutoRecover time.Duration, hook func(enabled bool, reason string, now time.Time, autoRecoverAt time.Time)) {
	s.mu.Lock()
	s.interceptAutoDuration = defaultAutoRecover
	s.interceptHook = hook
	s.mu.Unlock()
}

func (s *runtimeState) SetInterceptMode(enabled bool, reason string, now time.Time, autoRecoverAt time.Time) {
	if now.IsZero() {
		now = time.Now()
	}
	reason = strings.TrimSpace(reason)
	var hook func(enabled bool, reason string, now time.Time, autoRecoverAt time.Time)
	s.mu.Lock()
	if enabled && autoRecoverAt.IsZero() && s.interceptAutoDuration > 0 {
		autoRecoverAt = now.Add(s.interceptAutoDuration)
	}
	s.interceptEnabled = enabled
	s.interceptReason = reason
	if enabled {
		s.interceptEnteredAt = now.UTC()
	} else {
		s.interceptEnteredAt = time.Time{}
	}
	s.interceptAutoRecover = autoRecoverAt.UTC()
	hook = s.interceptHook
	s.mu.Unlock()
	if hook != nil {
		hook(enabled, reason, now.UTC(), autoRecoverAt.UTC())
	}
}

func (s *runtimeState) InterceptMode(now time.Time) (enabled bool, reason string, autoRecoverAt time.Time) {
	if now.IsZero() {
		now = time.Now()
	}
	var hook func(enabled bool, reason string, now time.Time, autoRecoverAt time.Time)
	s.mu.Lock()
	if s.interceptEnabled && !s.interceptAutoRecover.IsZero() && now.After(s.interceptAutoRecover) {
		s.interceptEnabled = false
		s.interceptReason = "AUTO_RECOVERY"
		s.interceptEnteredAt = time.Time{}
		s.interceptAutoRecover = time.Time{}
		hook = s.interceptHook
	}
	enabled = s.interceptEnabled
	reason = s.interceptReason
	autoRecoverAt = s.interceptAutoRecover
	s.mu.Unlock()
	if hook != nil {
		hook(false, "AUTO_RECOVERY", now.UTC(), time.Time{})
	}
	return enabled, reason, autoRecoverAt
}

func (s *runtimeState) SetPreflightCircuit(c *preflightCircuit) {
	s.mu.Lock()
	s.preflight = c
	s.mu.Unlock()
}

func (s *runtimeState) PreflightCircuit() *preflightCircuit {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.preflight
}

func (s *runtimeState) SetAccessToken(token string) {
	s.mu.Lock()
	s.cfg.Console.AccessToken = token
	s.mu.Unlock()
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func runStartupPreflight(cfg config.Config) error {
	if cfg.EnterpriseEnabled() {
		cpURL := strings.TrimSpace(cfg.Enterprise.ControlPlane.URL)
		if cpURL == "" {
			return errors.New("enterprise.control_plane.url is required when enterprise.enabled=true")
		}
		if cfg.Enterprise.Policy.PublicKeysPath == "" {
			return errors.New("enterprise.policy.public_keys_path is required when enterprise.enabled=true")
		}
		if _, err := os.Stat(cfg.Enterprise.Policy.PublicKeysPath); err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("enterprise policy key path check failed: %w", err)
			}
			// Key file may be provisioned later by control plane bootstrap path.
		}
		if cfg.Enterprise.Tokens.RefreshTokenPath == "" {
			return errors.New("enterprise.tokens.refresh_token_path is required when enterprise.enabled=true")
		}
		if cfg.Enterprise.BYOCA.Enabled {
			if err := enterprise.ValidateBYOCAConfig(enterprise.BYOCAConfig{
				Enabled:               cfg.Enterprise.BYOCA.Enabled,
				TrustChainPath:        cfg.Enterprise.BYOCA.TrustChainPath,
				PrivateKeyMode:        cfg.Enterprise.BYOCA.PrivateKeyMode,
				KMSSignEndpoint:       cfg.Enterprise.BYOCA.KMSSignEndpoint,
				LocalPrivateKeyPath:   cfg.Enterprise.BYOCA.LocalPrivateKeyPath,
				AllowLocalPrivateKeys: cfg.Enterprise.BYOCA.AllowLocalPrivateKeys,
			}); err != nil {
				return fmt.Errorf("enterprise byoca preflight failed: %w", err)
			}
			if strings.TrimSpace(cfg.Channels.CHTTPS.CAKeyPath) != "" {
				return errors.New("enterprise byoca key-boundary violation: channels.c_https.ca_key_path must be empty when byoca is enabled")
			}
		}
	}
	if cfg.ChannelEnabled(model.ChannelLHTTP) && cfg.Channels.LHTTP.MaxBodyBytes <= 0 {
		return errors.New("channels.l_http.max_body_bytes must be > 0")
	}
	if cfg.ChannelEnabled(model.ChannelCHTTPS) {
		if cfg.Channels.CHTTPS.MaxBodyBytes <= 0 {
			return errors.New("channels.c_https.max_body_bytes must be > 0")
		}
		if len(cfg.Channels.CHTTPS.Allowlist) == 0 && strings.TrimSpace(cfg.Channels.CHTTPS.AllowlistYAML) == "" {
			return errors.New("channels.c_https requires allowlist or allowlist_yaml")
		}
		for _, host := range cfg.Channels.CHTTPS.Allowlist {
			if !isValidInterceptionTarget(host) {
				return fmt.Errorf("invalid channels.c_https.allowlist target %q", host)
			}
		}
		manager, err := obfuscator.NewCAManager(
			cfg.Channels.CHTTPS.CACertPath,
			cfg.Channels.CHTTPS.CAKeyPath,
			time.Duration(cfg.Channels.CHTTPS.LeafTTLSeconds)*time.Second,
		)
		if err != nil {
			return fmt.Errorf("channels.c_https.ca preflight failed: %w", err)
		}
		probeHost := "api.openai.com"
		for _, host := range cfg.Channels.CHTTPS.Allowlist {
			h := strings.TrimSpace(strings.ToLower(host))
			h = strings.TrimPrefix(h, "*.")
			if isValidInterceptionTarget(h) {
				probeHost = h
				break
			}
		}
		if _, err := manager.LeafForHost(probeHost); err != nil {
			return fmt.Errorf("channels.c_https.ca leaf preflight failed: %w", err)
		}
	}
	if cfg.ChannelEnabled(model.ChannelHostGuard) && !hostguard.IsSupportedRuntime() {
		ulog.Warn("host_guard_unsupported", "platform", runtime.GOOS)
	}
	return nil
}

func isValidInterceptionTarget(host string) bool {
	host = strings.TrimSpace(strings.ToLower(host))
	host = strings.TrimPrefix(host, "*.")
	host = strings.Trim(host, ".")
	if host == "" {
		return false
	}
	if host == "localhost" {
		return true
	}
	if strings.ContainsAny(host, " /\\:") {
		return false
	}
	if ip := net.ParseIP(host); ip != nil {
		return true
	}
	return strings.Contains(host, ".")
}

func RunExec(ctx context.Context, configPath string, cfg config.Config, childCmd []string) error {
	if len(childCmd) == 0 {
		return errors.New("missing child command")
	}

	restartAccessToken := restartAccessTokenFallbackFromEnv()
	var generated bool
	cfg, generated, err := ensureAccessToken(cfg, restartAccessToken)
	if err != nil {
		return err
	}
	startupGeneratedToken := generated
	runtimeConfigStore, closeRuntimeConfigStore, err := initRuntimeConfigStore(cfg)
	if err != nil {
		return fmt.Errorf("init runtime config store: %w", err)
	}
	defer closeRuntimeConfigStore()
	consoleAuthSvc := consoleauth.New(runtimeConfigStore, 12*time.Hour)
	if err := consoleAuthSvc.EnsureBootstrapAdmin(ctx); err != nil {
		return fmt.Errorf("init console auth bootstrap: %w", err)
	}
	cfg, err = applyRuntimeOverlays(cfg, runtimeConfigStore)
	if err != nil {
		return err
	}
	if err := runStartupPreflight(cfg); err != nil {
		return fmt.Errorf("startup preflight failed: %w", err)
	}

	pe, policySource, err := newPolicyEngineWithStore(cfg, runtimeConfigStore)
	if err != nil {
		return fmt.Errorf("init policy engine: %w", err)
	}
	state := newRuntimeState(cfg, pe, consoleAuthSvc)
	transparentSnapshot := defaultTransparentInterceptionSnapshot()
	ingressGovernance := defaultIngressGovernanceSnapshot(cfg)
	if runtimeConfigStore != nil {
		if snapshot, ok, err := loadTransparentInterceptionSnapshot(runtimeConfigStore); err != nil {
			return fmt.Errorf("load transparent interception snapshot: %w", err)
		} else if ok {
			transparentSnapshot = snapshot
		}
		if snapshot, ok, err := loadIngressGovernanceSnapshot(runtimeConfigStore); err != nil {
			return fmt.Errorf("load ingress governance snapshot: %w", err)
		} else if ok {
			ingressGovernance = snapshot
		}
	}
	state.SetTransparentInterceptionSnapshot(transparentSnapshot)
	state.SetIngressGovernanceSnapshot(ingressGovernance)
	hostSupported := hostguard.IsSupportedRuntime()
	hostPrivileged := hostguard.IsPrivilegedRuntime()
	hostCoverage := hostguard.CoverageMode(cfg.HostGuard.Tier, cfg.HostGuard.Mode, hostSupported, hostPrivileged)
	hostStatus := newHostGuardStatusTracker(
		cfg.HostGuard.Enabled,
		hostSupported,
		runtime.GOOS,
		hostguard.NormalizeTier(cfg.HostGuard.Tier),
		hostguard.NormalizeMode(cfg.HostGuard.Mode),
		hostCoverage,
		hostPrivileged,
	)
	channelStatus := newChannelStatusTracker(cfg, hostSupported)
	if cfg.HostGuard.Enabled && !hostSupported {
		hostStatus.SetLastError("host_guard unsupported on this platform")
		channelStatus.SetLastError(model.ChannelHostGuard, "host_guard unsupported on this platform")
	}
	repoRoot, _ := os.Getwd()
	if strings.TrimSpace(repoRoot) != "" {
		state.SetEnterpriseIdentity("", map[string]string{
			"repo_path": strings.TrimSpace(repoRoot),
		})
	}
	lifecycle := newLifecycleTracker(time.Now())
	lifecycle.SetWorkerStart(os.Getpid(), time.Now())
	if parentPID, reason, requestedAt := restartMetadataFromEnv(); parentPID > 0 || strings.TrimSpace(reason) != "" {
		lifecycle.MarkRestartActivated(parentPID, reason, requestedAt, time.Now())
	}
	enterpriseStatus := newEnterpriseStatusTracker(cfg.EnterpriseEnabled())
	preflightGuard := newPreflightCircuit()
	state.SetPreflightCircuit(preflightGuard)
	if cfg.EnterpriseEnabled() {
		enterpriseStatus.SetOutbox(0, 0, 0, 0, time.Time{})
		enterpriseStatus.SetIntercept(false, "", time.Time{}, time.Time{})
		enterpriseStatus.SetPreflight(0, false, time.Time{}, "", time.Now())
	}

	ss := session.NewStore(session.Options{
		Window:          cfg.SessionWindow(),
		TTL:             cfg.SessionTTL(),
		MaxSessions:     cfg.Sessions.MaxSessions,
		MaxEventsWindow: cfg.Sessions.MaxEventsWindow,
	})
	defer ss.Close()

	metric := metrics.NewEngine()
	localApprovals, err := approval.NewStoreWithSQLite(cfg.Audit.SQLitePath)
	if err != nil {
		ulog.Warn("approval_store_fallback", "error", err.Error())
		localApprovals = approval.NewStore()
	}
	defer localApprovals.Close()
	var approvals approval.RuntimeStore = localApprovals
	approvalCache := approval.NewCache(approval.CacheOptions{
		TTL:        5 * time.Minute,
		MaxEntries: maxInt(2048, cfg.Sessions.MaxSessions*8),
	})

	auditLogger, err := audit.NewLogger(
		cfg.Audit.SQLitePath,
		cfg.Audit.Buffer,
		cfg.Audit.RetentionDays,
		cfg.Audit.MaxSizeGB,
	)
	if err != nil {
		return fmt.Errorf("init audit logger: %w", err)
	}
	defer func() {
		_ = auditLogger.Close(context.Background())
	}()

	if strings.TrimSpace(configPath) != "" {
		if _, err := recordRuntimeVersionWithConfigPath(runtimeConfigStore, runtimeconfig.ScopeConfig, configPath, configPath, "startup", "startup config snapshot", nil, nil, nil, 0); err != nil {
			return fmt.Errorf("record startup config version: %w", err)
		}
	}
	if _, ok, overlayErr := loadRuntimeSettingsSnapshot(runtimeConfigStore); overlayErr != nil {
		return fmt.Errorf("load startup runtime overlay: %w", overlayErr)
	} else if ok {
		if _, err := recordRuntimeVersion(runtimeConfigStore, runtimeconfig.ScopeConfig, dashboardRuntimeVersionPath, "startup", "startup runtime settings snapshot", dashboardRuntimeSettingKeys, nil, nil, 0); err != nil {
			return fmt.Errorf("record startup runtime settings version: %w", err)
		}
	}
	if _, ok, overlayErr := loadSingleEntryRuntimeSnapshot(runtimeConfigStore); overlayErr != nil {
		return fmt.Errorf("load startup runtime overlay: %w", overlayErr)
	} else if ok {
		if _, err := recordRuntimeVersion(runtimeConfigStore, runtimeconfig.ScopeConfig, singleEntryRuntimeVersionPath, "startup", "startup single-entry runtime snapshot", singleEntryRuntimeSettingKeys, nil, nil, 0); err != nil {
			return fmt.Errorf("record startup single-entry runtime version: %w", err)
		}
	}
	if _, ok, overlayErr := loadUpstreamGovernanceSnapshot(runtimeConfigStore); overlayErr != nil {
		return fmt.Errorf("load startup runtime overlay: %w", overlayErr)
	} else if ok {
		if _, err := recordRuntimeVersion(runtimeConfigStore, runtimeconfig.ScopeConfig, upstreamGovernanceVersionPath, "startup", "startup upstream governance snapshot", upstreamGovernanceChangedFields, nil, nil, 0); err != nil {
			return fmt.Errorf("record startup upstream governance version: %w", err)
		}
	}
	if _, ok, overlayErr := loadTransparentInterceptionSnapshot(runtimeConfigStore); overlayErr != nil {
		return fmt.Errorf("load startup runtime overlay: %w", overlayErr)
	} else if ok {
		if _, err := recordRuntimeVersion(runtimeConfigStore, runtimeconfig.ScopeConfig, transparentInterceptionVersionPath, "startup", "startup transparent interception snapshot", transparentInterceptionChangedFields, nil, nil, 0); err != nil {
			return fmt.Errorf("record startup transparent interception version: %w", err)
		}
	}
	if _, ok, overlayErr := loadIngressGovernanceSnapshot(runtimeConfigStore); overlayErr != nil {
		return fmt.Errorf("load startup runtime overlay: %w", overlayErr)
	} else if ok {
		if _, err := recordRuntimeVersion(runtimeConfigStore, runtimeconfig.ScopeConfig, ingressGovernanceVersionPath, "startup", "startup ingress governance snapshot", ingressGovernanceChangedFields, nil, nil, 0); err != nil {
			return fmt.Errorf("record startup ingress governance version: %w", err)
		}
	}
	if strings.TrimSpace(policySource) != "" {
		if _, err := recordRuntimeVersionWithConfigPath(runtimeConfigStore, runtimeconfig.ScopePolicy, policySource, configPath, "startup", "startup policy snapshot", nil, nil, nil, 0); err != nil {
			return fmt.Errorf("record startup policy version: %w", err)
		}
	}

	defaultAutoRecover := time.Duration(cfg.Enterprise.Intercept.AutoRecoverMinutes) * time.Minute
	state.ConfigureIntercept(defaultAutoRecover, func(enabled bool, reason string, now time.Time, autoRecoverAt time.Time) {
		enterpriseStatus.SetIntercept(enabled, reason, now, autoRecoverAt)
		if auditLogger != nil {
			action := model.Allow
			eventReason := "INTERCEPT_ONLY_DISABLED"
			if enabled {
				action = model.Deny
				eventReason = "INTERCEPT_ONLY_ENABLED"
			}
			if strings.TrimSpace(reason) != "" {
				eventReason += ":" + strings.TrimSpace(reason)
			}
			auditLogger.Log(model.AuditEvent{
				Timestamp: now,
				Method:    "enterprise/intercept",
				ToolName:  "cost_guard",
				Decision:  action,
				Reason:    eventReason,
			})
		}
	})
	if cfg.EnterpriseEnabled() {
		go func() {
			ticker := time.NewTicker(1 * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case now := <-ticker.C:
					state.InterceptMode(now)
				}
			}
		}()
		go func() {
			ticker := time.NewTicker(1 * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case now := <-ticker.C:
					state := preflightGuard.OnTick(now)
					enterpriseStatus.SetPreflight(state.TimeoutStreak, state.Escalated, state.EscalatedUntil, "", now)
					if state.Recovered && auditLogger != nil {
						auditLogger.Log(model.AuditEvent{
							Timestamp: now,
							Method:    "enterprise/preflight",
							ToolName:  "preflight_scanner",
							Decision:  model.Allow,
							Reason:    "PREFLIGHT_CIRCUIT_RECOVERED",
						})
					}
				}
			}
		}()
	}

	stopEnterpriseRuntime := func() {}
	if cfg.EnterpriseEnabled() {
		stopEnterpriseRuntime, err = startEnterpriseRuntime(ctx, cfg, state, enterpriseStatus, auditLogger, repoRoot, childCmd)
		if err != nil {
			return fmt.Errorf("init enterprise runtime: %w", err)
		}
	}
	defer stopEnterpriseRuntime()

	pricingStaleWarning := ""
	if warning, err := pricing.WarnIfStale(cfg.Pricing.File, cfg.PricingMaxStale()); err == nil && warning != "" {
		pricingStaleWarning = warning
		ulog.Warn("pricing_warning", "warning", warning)
	}
	rates, rateWarning, err := pricing.LoadRates(cfg.Pricing.File, cfg.PricingMaxStale(), pricing.ModelRate{
		InputPer1KUSD:  cfg.Cost.DefaultInputPer1K,
		OutputPer1KUSD: cfg.Cost.DefaultOutputPer1K,
	})
	if err != nil {
		return fmt.Errorf("load pricing rates: %w", err)
	}
	if rateWarning != "" {
		ulog.Warn("pricing_warning", "warning", rateWarning)
	}
	pricingState := newPricingTracker(cfg.Pricing.RemoteURL, cfg.Pricing.File, rates)
	pricingState.RecordRates(ratesWithTime{
		Rates:  rates,
		SyncAt: time.Now(),
	})
	if pricingStaleWarning != "" {
		pricingState.RecordWarning(pricingStaleWarning)
	}
	if rateWarning != "" {
		pricingState.RecordWarning(rateWarning)
	}
	costEngine := cost.NewEngine(cost.Options{
		Config:      toCostConfig(cfg.Cost),
		SessionTTL:  cfg.SessionTTL(),
		MaxSessions: cfg.Sessions.MaxSessions,
		Rates:       rates,
	})
	defer costEngine.Close()
	if restored, restoreErr := restoreCostEngineFromAudit(auditLogger, costEngine, cfg.SessionTTL(), maxInt(5000, cfg.Sessions.MaxSessions*32)); restoreErr != nil {
		ulog.Warn("cost_restore_failed", "error", restoreErr.Error())
	} else if restored > 0 {
		ulog.Info("cost_restored_from_audit", "sessions", restored)
	}

	sharedStores, stopSharedStores, err := initSharedStateStores(cfg, rates)
	if err != nil {
		return fmt.Errorf("init shared-state stores: %w", err)
	}
	defer stopSharedStores()
	approvals = selectApprovalRuntimeStore(cfg, approvals, sharedStores)

	coordination, stopCoordination, coordinationProfile, err := initClusterCoordination(ctx, cfg)
	if err != nil {
		return fmt.Errorf("init cluster coordination: %w", err)
	}
	defer stopCoordination()
	_ = coordination

	clusterRuntime := newClusterNodeRuntime(cfg, sharedStores.Nodes, sharedStores.Profile(), coordinationProfile)
	if err := clusterRuntime.start(ctx); err != nil {
		return fmt.Errorf("init cluster node runtime: %w", err)
	}
	defer func() {
		if err := clusterRuntime.Shutdown(); err != nil {
			ulog.Warn("cluster_node_exit_failed", "node_id", deploymentNodeID(cfg), "error", err.Error())
		}
	}()
	var gatewayReadyCheck func() (bool, string)
	if clusterRuntime != nil {
		gatewayReadyCheck = clusterRuntime.ReadyStatus
	}
	if _, ok, err := storeClusterConfigVersion(sharedStores, cfg, configPath, "startup", time.Now()); err != nil {
		ulog.Warn("cluster_config_version_store_failed", "node_id", deploymentNodeID(cfg), "source", "startup", "error", err.Error())
	} else if ok {
		ulog.Info("cluster_config_version_stored", "node_id", deploymentNodeID(cfg), "source", "startup")
	}
	markClusterDraining := func(reason string) {
		if clusterRuntime == nil {
			return
		}
		if err := clusterRuntime.MarkDraining(); err != nil {
			ulog.Warn("cluster_node_drain_failed", "node_id", deploymentNodeID(cfg), "reason", strings.TrimSpace(reason), "error", err.Error())
		}
		publishClusterRolloutSignal(ctx, coordination, state.Config(), clusterstate.NodeStateDraining, reason)
	}

	stopPricingSync, err := pricing.StartRemoteSync(ctx, pricing.RemoteSyncOptions{
		Config: pricing.RemoteConfig{
			URL:             cfg.Pricing.RemoteURL,
			Timeout:         cfg.PricingRequestTimeout(),
			SignatureKey:    cfg.Pricing.SignatureHMACKey,
			SignatureHeader: cfg.Pricing.SignatureHeader,
			PersistFile:     cfg.Pricing.File,
		},
		Interval: cfg.PricingRefreshInterval(),
		MaxAge:   cfg.PricingMaxStale(),
		Fallback: pricing.ModelRate{
			InputPer1KUSD:  cfg.Cost.DefaultInputPer1K,
			OutputPer1KUSD: cfg.Cost.DefaultOutputPer1K,
		},
		OnUpdate: func(updated pricing.Rates) {
			costEngine.UpdateRates(updated)
			pricingState.RecordRates(ratesWithTime{
				Rates:  updated,
				SyncAt: time.Now(),
			})
		},
		OnWarn: func(msg string) {
			ulog.Warn("pricing_warning", "warning", msg)
			pricingState.RecordWarning(msg)
		},
	})
	if err != nil {
		return fmt.Errorf("init pricing remote sync: %w", err)
	}
	defer stopPricingSync()

	semanticEngine := semantic.NewEngine(semantic.Options{
		Config:      toSemanticConfig(cfg.Semantic),
		QueueSize:   cfg.Semantic.QueueSize,
		Workers:     cfg.Semantic.Workers,
		SessionTTL:  cfg.SessionTTL(),
		MaxSessions: cfg.Sessions.MaxSessions,
		OnBlock: func(alert semantic.Alert) {
			auditLogger.Log(model.AuditEvent{
				Timestamp: alert.Timestamp,
				RequestID: alert.RequestID,
				SessionID: alert.SessionID,
				Method:    "semantic/drift",
				ToolName:  alert.ToolName,
				Decision:  model.Deny,
				Reason:    "SEMANTIC_DRIFT:" + alert.Reason,
				LatencyMs: 0,
			})
		},
	})
	defer semanticEngine.Close()

	sseEngine, err := sse.NewEngine(toSSEConfig(cfg.SSE), defaultSSERules(), func(result sse.Result) {
		decision := model.Allow
		reason := "SSE_" + result.Reason
		if result.Action == sse.ActionDeny {
			decision = model.Deny
			if semanticEngine != nil {
				semanticEngine.BlockSession(result.SessionID, reason, "", "sse_stream", 100)
			}
		} else if result.Action == sse.ActionAlert {
			reason = "SSE_ALERT:" + result.Reason
		}
		if auditLogger != nil {
			auditLogger.Log(model.AuditEvent{
				Timestamp: result.Timestamp,
				RequestID: "",
				SessionID: result.SessionID,
				Method:    "sse/analyzer",
				ToolName:  "sse_stream",
				Decision:  decision,
				Reason:    reason,
				LatencyMs: 0,
			})
		}
	})
	if err != nil {
		return fmt.Errorf("init sse analyzer: %w", err)
	}
	defer sseEngine.Close()

	if cfg.Console.Listen != "" && !strings.HasPrefix(cfg.Console.Listen, "127.0.0.1:") && cfg.Console.AccessToken == "" {
		ulog.Warn("dashboard_auth_warning", "reason", "dashboard is not localhost-only and access_token is empty")
	}

	var caManager *obfuscator.CAManager
	var egressStore *egress.Store
	var obfuscationEngine *obfuscator.Engine
	restartReqCh := make(chan string, 1)
	var restartMu sync.Mutex
	restartRequested := false
	isRestartRequested := func() bool {
		restartMu.Lock()
		defer restartMu.Unlock()
		return restartRequested
	}
	scheduleRestart := func(reason string) error {
		reason = strings.TrimSpace(reason)
		if reason == "" {
			reason = "dashboard_manual_restart"
		}
		restartMu.Lock()
		if restartRequested {
			restartMu.Unlock()
			return errors.New("restart already scheduled")
		}
		restartRequested = true
		restartMu.Unlock()
		go func() {
			// Let dashboard handler flush response before process replacement.
			time.Sleep(150 * time.Millisecond)
			restartReqCh <- reason
		}()
		return nil
	}

	var dash *dashboard.Server
	dashCleanup := func() {}
	var settingsWriteMu sync.Mutex
	if cfg.Console.Listen != "" {
		dash = dashboard.NewServer(cfg.Console.Listen, cfg.Console.AccessToken, metric, auditLogger, approvals, costEngine, semanticEngine)
		dash.SetConsoleAuth(consoleAuthSvc)
		if startupGeneratedToken {
			dash.SetStartHook(func() {
				tokenPath, writeErr := writeGeneratedTokenFile(configPath, cfg.Console.AccessToken)
				if writeErr != nil {
					ulog.Warn("dashboard_token_write_failed", "error", writeErr.Error())
					return
				}
				ulog.Info("dashboard_token_generated",
					"access_token_fingerprint", tokenFingerprint(cfg.Console.AccessToken),
					"token_file", tokenPath,
				)
			})
		}
		dash.SetRotateHook(func(token string) {
			state.SetAccessToken(token)
			tokenPath, writeErr := writeGeneratedTokenFile(configPath, token)
			if writeErr != nil {
				ulog.Warn("dashboard_token_write_failed", "error", writeErr.Error())
			}
			ulog.Info("dashboard_token_rotated",
				"access_token_fingerprint", tokenFingerprint(token),
				"token_file", tokenPath,
			)
		})
		dash.SetSettingsProvider(func() map[string]any {
			runtimeCfg := state.Config()
			runtimeSnapshot := buildDashboardSettingsSnapshot(runtimeCfg)

			absConfigPath, err := filepath.Abs(configPath)
			if err != nil {
				return runtimeSnapshot
			}
			fileCfg, err := config.Load(absConfigPath)
			if err != nil {
				return runtimeSnapshot
			}
			return buildDashboardSettingsView(fileCfg, runtimeCfg)
		})
		dash.SetRuntimeBaselineProvider(func() (map[string]any, error) {
			return buildDashboardRuntimeBaselinePayload(state.Config(), runtimeConfigStore)
		})
		dash.SetUpstreamGovernanceProvider(func() (map[string]any, error) {
			return buildUpstreamGovernanceDashboardPayload(state.Config(), runtimeConfigStore)
		})
		dash.SetUpstreamGovernanceUpdater(func(payload map[string]any) (map[string]any, error) {
			settingsWriteMu.Lock()
			defer settingsWriteMu.Unlock()
			snapshot, err := decodeUpstreamGovernanceDashboardPayload(payload)
			if err != nil {
				return nil, fmt.Errorf("%w: %v", dashboard.ErrBadSettingsRequest, err)
			}
			runtimeCfg := state.Config()
			runtimeCfg.Routing.UpstreamGovernance = snapshot
			if err := runtimeCfg.Validate(); err != nil {
				return nil, fmt.Errorf("%w: %v", dashboard.ErrBadSettingsRequest, err)
			}
			if err := saveUpstreamGovernanceSnapshot(runtimeConfigStore, snapshot); err != nil {
				return nil, err
			}
			version, err := recordRuntimeVersion(runtimeConfigStore, runtimeconfig.ScopeConfig, upstreamGovernanceVersionPath, "dashboard_upstream_governance_api", fmt.Sprintf("dashboard upstream governance update (%d profiles, %d routes)", len(snapshot.Profiles), len(snapshot.Routes)), upstreamGovernanceChangedFields, upstreamGovernanceChangedFields, nil, 0)
			if err != nil {
				return nil, err
			}
			outcome, err := reloadRuntimeConfigFromPath("dashboard_upstream_governance_api", configPath, runtimeConfigStore, state, dash, costEngine, semanticEngine, sseEngine, hostStatus, channelStatus)
			if err != nil {
				return nil, err
			}
			result, err := buildUpstreamGovernanceDashboardPayload(outcome.Effective, runtimeConfigStore)
			if err != nil {
				return nil, err
			}
			result["ok"] = true
			result["changed_fields"] = append([]string(nil), upstreamGovernanceChangedFields...)
			result["applied_runtime_fields"] = append([]string(nil), upstreamGovernanceChangedFields...)
			result["restart_required_fields"] = []string{}
			result["unchanged_fields"] = []string{}
			if version.ID > 0 {
				result["version_id"] = version.ID
			}
			return result, nil
		})
		dash.SetTransparentInterceptionProvider(func() (map[string]any, error) {
			return buildTransparentInterceptionDashboardPayload(state.Config(), runtimeConfigStore)
		})
		dash.SetTransparentInterceptionUpdater(func(payload map[string]any) (map[string]any, error) {
			settingsWriteMu.Lock()
			defer settingsWriteMu.Unlock()
			snapshot, err := decodeTransparentInterceptionDashboardPayload(payload)
			if err != nil {
				return nil, fmt.Errorf("%w: %v", dashboard.ErrBadSettingsRequest, err)
			}
			if err := saveTransparentInterceptionSnapshot(runtimeConfigStore, snapshot); err != nil {
				return nil, err
			}
			if helperCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second); true {
				_, helperErr := reconcileTransparentInterceptionHelper(helperCtx, state.Config(), snapshot)
				cancel()
				if helperErr != nil {
					return nil, helperErr
				}
			}
			version, err := recordRuntimeVersion(runtimeConfigStore, runtimeconfig.ScopeConfig, transparentInterceptionVersionPath, "dashboard_transparent_interception_api", fmt.Sprintf("dashboard transparent interception update (%d target hosts)", len(snapshot.TargetHosts)), transparentInterceptionChangedFields, transparentInterceptionChangedFields, nil, 0)
			if err != nil {
				return nil, err
			}
			result, err := buildTransparentInterceptionDashboardPayload(state.Config(), runtimeConfigStore)
			if err != nil {
				return nil, err
			}
			result["ok"] = true
			result["changed_fields"] = append([]string(nil), transparentInterceptionChangedFields...)
			result["applied_runtime_fields"] = append([]string(nil), transparentInterceptionChangedFields...)
			result["restart_required_fields"] = []string{}
			result["unchanged_fields"] = []string{}
			if version.ID > 0 {
				result["version_id"] = version.ID
			}
			return result, nil
		})
		dash.SetAccessGovernanceProvider(func() (map[string]any, error) {
			return buildIngressGovernanceDashboardPayload(state.Config(), runtimeConfigStore)
		})
		dash.SetAccessGovernanceUpdater(func(payload map[string]any) (map[string]any, error) {
			settingsWriteMu.Lock()
			defer settingsWriteMu.Unlock()
			snapshot, err := decodeIngressGovernanceDashboardPayload(payload)
			if err != nil {
				return nil, fmt.Errorf("%w: %v", dashboard.ErrBadSettingsRequest, err)
			}
			if err := saveIngressGovernanceSnapshot(runtimeConfigStore, snapshot); err != nil {
				return nil, err
			}
			state.SetIngressGovernanceSnapshot(snapshot)
			version, err := recordRuntimeVersion(runtimeConfigStore, runtimeconfig.ScopeConfig, ingressGovernanceVersionPath, "dashboard_access_governance_api", fmt.Sprintf("dashboard access governance update (%s/%s)", snapshot.DeploymentIntent, snapshot.AdmissionMode), ingressGovernanceChangedFields, ingressGovernanceChangedFields, nil, 0)
			if err != nil {
				return nil, err
			}
			result, err := buildIngressGovernanceDashboardPayload(state.Config(), runtimeConfigStore)
			if err != nil {
				return nil, err
			}
			result["ok"] = true
			result["changed_fields"] = append([]string(nil), ingressGovernanceChangedFields...)
			result["applied_runtime_fields"] = append([]string(nil), ingressGovernanceChangedFields...)
			result["restart_required_fields"] = []string{}
			result["unchanged_fields"] = []string{}
			if version.ID > 0 {
				result["version_id"] = version.ID
			}
			return result, nil
		})
		dash.SetSystemProvider(func() map[string]any {
			runtimeCfg := state.Config()
			channelSnapshot := channelStatus.Snapshot()
			if c, ok := channelSnapshot["l_http"].(map[string]any); ok {
				c["listen"] = runtimeCfg.Channels.LHTTP.Listen
			}
			if c, ok := channelSnapshot["c_https"].(map[string]any); ok {
				c["listen"] = runtimeCfg.Channels.CHTTPS.Listen
				c["mitm_enabled"] = runtimeCfg.Channels.CHTTPS.MITMEnabled
			}
			if c, ok := channelSnapshot["host_guard"].(map[string]any); ok {
				c["listen"] = runtimeCfg.HostGuard.Listen
				c["mode"] = runtimeCfg.HostGuard.Mode
				c["tier"] = runtimeCfg.HostGuard.Tier
			}
			system := map[string]any{
				"deployment":      deploymentSystemSnapshot(runtimeCfg),
				"cluster_runtime": clusterRuntime.Snapshot(),
				"pricing":         pricingState.Snapshot(),
				"process":         lifecycle.Snapshot(),
				"enterprise":      enterpriseStatus.Snapshot(),
				"host_guard":      hostStatus.Snapshot(),
				"channels":        channelSnapshot,
				"shared_state": map[string]any{
					"driver":              runtimeCfg.SharedStateDriver(),
					"sqlite_path":         runtimeCfg.SharedStateSQLitePath(),
					"postgres_configured": runtimeCfg.SharedStatePostgresDSN() != "",
					"profile":             sharedStores.Profile(),
				},
				"coordination":       coordinationProfile,
				"cluster_support":    clusterSupportSnapshot(runtimeCfg, sharedStores.Profile(), coordinationProfile),
				"cluster_operations": clusterOperationsSnapshot(runtimeCfg, sharedStores, approvals, coordinationProfile, time.Now().UTC()),
			}
			if sseEngine != nil {
				system["sse"] = sseEngine.Snapshot()
			} else {
				system["sse"] = map[string]any{"enabled": false}
			}
			if egressStore != nil {
				system["egress"] = map[string]any{
					"enabled":  true,
					"snapshot": egressStore.Snapshot(10),
				}
			} else {
				system["egress"] = map[string]any{"enabled": false}
			}
			if obfuscationEngine != nil {
				system["symbol_maps_memory"] = map[string]any{
					"enabled":  true,
					"snapshot": obfuscationEngine.Snapshot(),
				}
			} else {
				system["symbol_maps_memory"] = map[string]any{"enabled": false}
			}
			if auditLogger != nil {
				stats, err := auditLogger.GetSymbolMapStats()
				if err != nil {
					system["symbol_maps_sqlite"] = map[string]any{
						"error": err.Error(),
					}
				} else {
					system["symbol_maps_sqlite"] = stats
				}
			}
			return system
		})
		dash.SetRestartHook(scheduleRestart)
		dash.SetApprovalResolveHook(func(item approval.Pending, decision model.Decision) {
			publishClusterApprovalDecision(ctx, coordination, state.Config(), item, decision)
		})
		dash.SetSettingsUpdater(func(changes map[string]any) (map[string]any, error) {
			settingsWriteMu.Lock()
			defer settingsWriteMu.Unlock()
			result, err := updateConfigFromDashboard(configPath, runtimeConfigStore, changes)
			if err != nil {
				return nil, err
			}
			if len(result.ChangedFields) == 0 {
				return map[string]any{
					"ok":                      true,
					"config_path":             result.ConfigPath,
					"changed_fields":          []string{},
					"applied_runtime_fields":  []string{},
					"restart_required_fields": []string{},
					"unchanged_fields":        []string{},
					"ignored_fields":          []string{},
					"settings":                buildDashboardSettingsSnapshot(state.Config()),
				}, nil
			}
			fileVersionID := int64(0)
			dashboardRuntimeVersionID := int64(0)
			singleEntryRuntimeVersionID := int64(0)
			if runtimeConfigStore != nil {
				if len(result.FileChangedFields) > 0 {
					version, versionErr := recordRuntimeVersionWithConfigPath(runtimeConfigStore, runtimeconfig.ScopeConfig, result.ConfigPath, result.ConfigPath, "dashboard_settings_api", fmt.Sprintf("dashboard settings update (%d file fields)", len(result.FileChangedFields)), result.FileChangedFields, nil, nil, 0)
					if versionErr != nil {
						return nil, versionErr
					}
					fileVersionID = version.ID
				}
				if changed := dashboardRuntimeVersionChangedFields(result.RuntimeChangedFields); len(changed) > 0 {
					version, versionErr := recordRuntimeVersion(runtimeConfigStore, runtimeconfig.ScopeConfig, dashboardRuntimeVersionPath, "dashboard_settings_api", fmt.Sprintf("dashboard settings update (%d runtime fields)", len(changed)), changed, nil, nil, 0)
					if versionErr != nil {
						return nil, versionErr
					}
					dashboardRuntimeVersionID = version.ID
				}
				if changed := singleEntryVersionChangedFields(result.RuntimeChangedFields); len(changed) > 0 {
					version, versionErr := recordRuntimeVersion(runtimeConfigStore, runtimeconfig.ScopeConfig, singleEntryRuntimeVersionPath, "dashboard_settings_api", fmt.Sprintf("dashboard settings update (%d single-entry runtime fields)", len(changed)), changed, nil, nil, 0)
					if versionErr != nil {
						return nil, versionErr
					}
					singleEntryRuntimeVersionID = version.ID
				}
			}
			outcome, err := reloadRuntimeConfigFromPath("dashboard_settings_api", result.ConfigPath, runtimeConfigStore, state, dash, costEngine, semanticEngine, sseEngine, hostStatus, channelStatus)
			if err != nil {
				lifecycle.RecordReload("dashboard_settings_api", nil, err, time.Now())
				return nil, err
			}
			lifecycle.RecordReload("dashboard_settings_api", &outcome, nil, time.Now())
			if snapshot, ok, loadErr := loadTransparentInterceptionSnapshot(runtimeConfigStore); loadErr != nil {
				return nil, loadErr
			} else if ok {
				helperCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				_, helperErr := reconcileTransparentInterceptionHelper(helperCtx, outcome.Effective, snapshot)
				cancel()
				if helperErr != nil {
					return nil, helperErr
				}
			}
			if version, ok, verErr := storeClusterConfigVersion(sharedStores, outcome.Effective, result.ConfigPath, "dashboard_settings_api", time.Now()); verErr != nil {
				ulog.Warn("cluster_config_version_store_failed", "node_id", deploymentNodeID(outcome.Effective), "source", "dashboard_settings_api", "error", verErr.Error())
			} else if ok {
				publishClusterConfigInvalidation(ctx, coordination, outcome.Effective, version)
			}
			applied, restart, unchanged := classifyDashboardSettingsChanges(result.ChangedFields, outcome)
			if runtimeConfigStore != nil {
				if fileVersionID > 0 {
					if _, err := runtimeConfigStore.UpdateVersionMetadata(fileVersionID, fileVersionChangedFields(applied), fileVersionChangedFields(restart)); err != nil {
						return nil, err
					}
				}
				if dashboardRuntimeVersionID > 0 {
					if _, err := runtimeConfigStore.UpdateVersionMetadata(dashboardRuntimeVersionID, dashboardRuntimeVersionChangedFields(applied), dashboardRuntimeVersionChangedFields(restart)); err != nil {
						return nil, err
					}
				}
				if singleEntryRuntimeVersionID > 0 {
					if _, err := runtimeConfigStore.UpdateVersionMetadata(singleEntryRuntimeVersionID, singleEntryVersionChangedFields(applied), singleEntryVersionChangedFields(restart)); err != nil {
						return nil, err
					}
				}
			}
			settingsSnapshot := buildDashboardSettingsSnapshot(outcome.Effective)
			if fileCfg, loadErr := config.Load(result.ConfigPath); loadErr == nil {
				settingsSnapshot = buildDashboardSettingsView(fileCfg, outcome.Effective)
			}
			versionID := fileVersionID
			if versionID == 0 {
				versionID = dashboardRuntimeVersionID
			}
			if versionID == 0 {
				versionID = singleEntryRuntimeVersionID
			}
			return map[string]any{
				"ok":                              true,
				"config_path":                     result.ConfigPath,
				"version_id":                      versionID,
				"runtime_version_id":              dashboardRuntimeVersionID,
				"single_entry_runtime_version_id": singleEntryRuntimeVersionID,
				"changed_fields":                  result.ChangedFields,
				"applied_runtime_fields":          applied,
				"restart_required_fields":         restart,
				"unchanged_fields":                unchanged,
				"ignored_fields":                  append([]string(nil), outcome.Ignored...),
				"settings":                        settingsSnapshot,
			}, nil
		})
		bindPolicySuggestionDashboard(ctx, dash, runtimeConfigStore, auditLogger, configPath, state, costEngine, semanticEngine, sseEngine, hostStatus, channelStatus, sharedStores, coordination)
		dashLn, err := netutil.ListenTCP(cfg.Console.Listen)
		if err != nil {
			return fmt.Errorf("init dashboard listener: %w", err)
		}
		var dashCleanupOnce sync.Once
		dashCleanup = func() {
			dashCleanupOnce.Do(func() {
				shutdownCtx, cancel := context.WithTimeout(context.Background(), channelServerShutdownTimeout)
				_ = dash.Shutdown(shutdownCtx)
				cancel()
			})
		}
		go func() {
			<-ctx.Done()
			dashCleanup()
		}()
		go func() {
			if err := dash.Serve(ctx, dashLn); err != nil {
				ulog.Error("dashboard_error", "error", err.Error())
			}
		}()
	}

	defer dashCleanup()

	handleRuntimeReload := func(source string, outcome *runtimeReloadOutcome, reloadErr error) {
		lifecycle.RecordReload(source, outcome, reloadErr, time.Now())
		if reloadErr != nil || outcome == nil || strings.HasPrefix(source, "cluster_") {
			return
		}
		if runtimeConfigStore != nil {
			if strings.TrimSpace(configPath) != "" {
				if _, err := recordRuntimeVersionWithConfigPath(runtimeConfigStore, runtimeconfig.ScopeConfig, configPath, configPath, source, "runtime config reload", nil, nil, nil, 0); err != nil {
					ulog.Warn("runtime_config_version_store_failed", "scope", runtimeconfig.ScopeConfig, "source", source, "error", err.Error())
				}
			}
			if strings.TrimSpace(outcome.PolicyVersionPath) != "" {
				if _, err := recordRuntimeVersionWithConfigPath(runtimeConfigStore, runtimeconfig.ScopePolicy, outcome.PolicyVersionPath, configPath, source, "runtime policy reload", nil, policyVersionChangedFields(outcome.PolicyVersionPath), nil, 0); err != nil {
					ulog.Warn("runtime_config_version_store_failed", "scope", runtimeconfig.ScopePolicy, "source", source, "error", err.Error())
				}
			}
		}
		if version, ok, verErr := storeClusterConfigVersion(sharedStores, outcome.Effective, configPath, source, time.Now()); verErr != nil {
			ulog.Warn("cluster_config_version_store_failed", "node_id", deploymentNodeID(outcome.Effective), "source", source, "error", verErr.Error())
		} else if ok {
			publishClusterConfigInvalidation(ctx, coordination, outcome.Effective, version)
		}
	}

	cleanupReloader, err := startConfigReloader(
		ctx,
		configPath,
		runtimeConfigStore,
		state,
		dash,
		costEngine,
		semanticEngine,
		sseEngine,
		hostStatus,
		channelStatus,
		handleRuntimeReload,
	)
	if err != nil {
		ulog.Warn("config_hot_reload_disabled", "error", err.Error())
	} else {
		defer cleanupReloader()
	}

	cleanupClusterInvalidation, err := startClusterConfigInvalidationSubscriber(
		ctx,
		coordination,
		cfg,
		configPath,
		runtimeConfigStore,
		state,
		dash,
		costEngine,
		semanticEngine,
		sseEngine,
		hostStatus,
		channelStatus,
		handleRuntimeReload,
	)
	if err != nil {
		ulog.Warn("cluster_config_invalidation_subscriber_disabled", "error", err.Error())
	} else {
		defer cleanupClusterInvalidation()
	}

	child, err := process.Start(childCmd[0], childCmd[1:])
	if err != nil {
		return fmt.Errorf("start child process: %w", err)
	}
	if child.Cmd != nil && child.Cmd.Process != nil {
		lifecycle.SetChildStart(child.Cmd.Process.Pid, time.Now())
	}

	wireCodec, err := codec.New(cfg.Protocol)
	if err != nil {
		return err
	}
	adapterRegistry := channel.NewRegistry()
	if cfg.ChannelEnabled(model.ChannelCHTTPS) {
		caManager, err = obfuscator.NewCAManager(
			cfg.Channels.CHTTPS.CACertPath,
			cfg.Channels.CHTTPS.CAKeyPath,
			time.Duration(cfg.Channels.CHTTPS.LeafTTLSeconds)*time.Second,
		)
		if err != nil {
			return fmt.Errorf("init c_https ca manager: %w", err)
		}
		egressStore, err = egress.NewStore(egress.Config{
			Allowlist:     cfg.Channels.CHTTPS.Allowlist,
			AllowlistYAML: cfg.Channels.CHTTPS.AllowlistYAML,
			DefaultTTL:    60 * time.Minute,
		})
		if err != nil {
			return fmt.Errorf("init egress store: %w", err)
		}
		defer egressStore.Close()
		obfuscationEngine = obfuscator.NewEngine(obfuscator.EngineOptions{
			Retention:  time.Duration(cfg.Audit.RetentionDays) * 24 * time.Hour,
			MaxEntries: maxInt(20000, cfg.Sessions.MaxSessions*16),
		})
	}

	outWriter := newFrameWriter(os.Stdout, wireCodec)
	terminateChild := sync.OnceValue(func() struct{} {
		_ = process.Terminate(child, 3*time.Second)
		return struct{}{}
	})
	channelCleanup, err := startChannelIngressServers(
		ctx,
		state,
		ss,
		metric,
		auditLogger,
		approvals,
		costEngine,
		semanticEngine,
		adapterRegistry,
		approvalCache,
		repoRoot,
		caManager,
		obfuscationEngine,
		egressStore,
		func() { _ = terminateChild() },
		gatewayReadyCheck,
		hostStatus,
		channelStatus,
	)
	if err != nil {
		return err
	}
	defer channelCleanup()

	if err := writeManagedPIDFile(configPath, os.Getpid()); err != nil {
		ulog.Warn("managed_pid_file_write_failed", "error", err.Error())
	}
	if err := clusterRuntime.MarkReady(); err != nil {
		return fmt.Errorf("mark cluster node ready: %w", err)
	}

	// Transparent helper probes the C-HTTPS listener /healthz endpoint.
	// Mark the node ready before reconciling so the probe does not race the
	// startup-ready gate and fail with listener_unhealthy.
	helperCtx, cancelTransparentHelper := context.WithTimeout(context.Background(), 5*time.Second)
	if _, helperErr := reconcileTransparentInterceptionHelper(helperCtx, state.Config(), transparentSnapshot); helperErr != nil {
		ulog.Warn("transparent_helper_reconcile_failed", "error", helperErr.Error())
	}
	cancelTransparentHelper()

	publishClusterRolloutSignal(ctx, coordination, state.Config(), clusterstate.NodeStateReady, "startup_ready")
	if err := signalGracefulRestartReadyFromEnv(os.Getpid()); err != nil {
		return fmt.Errorf("restart readiness signal: %w", err)
	}

	managedPIDLossCh := watchManagedPIDOwnership(ctx, managedPIDGuardOptions{
		Path:          managedPIDFilePath(configPath),
		SelfPID:       os.Getpid(),
		CheckInterval: 750 * time.Millisecond,
	})

	proxyErrCh := make(chan error, 2)
	waitErrCh := make(chan error, 1)
	requestSessionMap := &sync.Map{}
	go func() {
		proxyErrCh <- forwardClientToChild(ctx, state, ss, metric, auditLogger, approvals, costEngine, semanticEngine, adapterRegistry, func() {
			_ = terminateChild()
		}, approvalCache, repoRoot, requestSessionMap, wireCodec, outWriter, child.Stdin, os.Stdin, channelStatus)
	}()
	go func() {
		proxyErrCh <- forwardChildToClient(wireCodec, outWriter, child.Stdout, requestSessionMap, sseEngine)
	}()
	go func() {
		waitErrCh <- process.Wait(child)
	}()

	completedProxy := 0
	for {
		select {
		case <-ctx.Done():
			markClusterDraining("context_cancelled")
			_ = process.Terminate(child, 3*time.Second)
			lifecycle.SetChildExit(ctx.Err(), time.Now())
			return ctx.Err()
		case event, ok := <-managedPIDLossCh:
			if !ok {
				managedPIDLossCh = nil
				continue
			}
			ulog.Warn("service_worker_superseded", "owner_pid", event.OwnerPID, "pid_file", event.Path)
			markClusterDraining("worker_superseded")
			dashCleanup()
			channelCleanup()
			_ = process.Terminate(child, 3*time.Second)
			select {
			case werr := <-waitErrCh:
				lifecycle.SetChildExit(werr, time.Now())
			case <-time.After(2 * time.Second):
				lifecycle.SetChildExit(nil, time.Now())
			}
			return nil
		case reason := <-restartReqCh:
			now := time.Now()
			if auditLogger != nil {
				auditLogger.Log(model.AuditEvent{
					Timestamp: now,
					Method:    "system/restart",
					ToolName:  "dashboard",
					Decision:  model.Allow,
					Reason:    "DASHBOARD_RESTART:" + strings.TrimSpace(reason),
					LatencyMs: 0,
				})
			}
			ulog.Warn("service_restart_requested", "source", "dashboard", "reason", reason)
			lifecycle.MarkRestartRequested(reason, now)
			newPID, restartErr := spawnGracefulRestart(reason, state.Config().Console.AccessToken, 20*time.Second)
			if restartErr != nil {
				restartMu.Lock()
				restartRequested = false
				restartMu.Unlock()
				lifecycle.MarkRestartFailed(reason, restartErr, time.Now())
				ulog.Error("service_restart_failed", "reason", reason, "error", restartErr.Error())
				continue
			}
			lifecycle.MarkRestartDraining(reason, newPID, time.Now())
			markClusterDraining(reason)
			ulog.Info("service_restart_handoff_ready", "new_pid", newPID, "reason", reason)
			dashCleanup()
			channelCleanup()
			_ = process.Terminate(child, 3*time.Second)
			select {
			case werr := <-waitErrCh:
				lifecycle.SetChildExit(werr, time.Now())
			case <-time.After(2 * time.Second):
				lifecycle.SetChildExit(nil, time.Now())
			}
			return nil
		case err := <-proxyErrCh:
			completedProxy++
			if isRestartRequested() {
				continue
			}
			if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, context.Canceled) {
				_ = process.Terminate(child, 3*time.Second)
				lifecycle.SetChildExit(err, time.Now())
				return err
			}
			if completedProxy == 2 {
				select {
				case werr := <-waitErrCh:
					lifecycle.SetChildExit(werr, time.Now())
					return werr
				case <-time.After(2 * time.Second):
					_ = process.Terminate(child, 3*time.Second)
					lifecycle.SetChildExit(nil, time.Now())
					return nil
				}
			}
		case err := <-waitErrCh:
			if isRestartRequested() {
				continue
			}
			if err == nil || errors.Is(err, io.EOF) {
				lifecycle.SetChildExit(nil, time.Now())
				return nil
			}
			lifecycle.SetChildExit(err, time.Now())
			return err
		}
	}
}

func startConfigReloader(
	ctx context.Context,
	configPath string,
	runtimeStore *runtimeconfig.Store,
	state *runtimeState,
	dash *dashboard.Server,
	costEngine *cost.Engine,
	semanticEngine *semantic.Engine,
	sseEngine *sse.Engine,
	hostStatus *hostGuardStatusTracker,
	channelStatus *channelStatusTracker,
	onReload func(source string, outcome *runtimeReloadOutcome, reloadErr error),
) (func(), error) {
	if configPath == "" {
		return func() {}, nil
	}
	absConfigPath, err := filepath.Abs(configPath)
	if err != nil {
		return nil, err
	}
	absConfigPath = normalizePath(absConfigPath)

	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}

	watchedDirs := make(map[string]struct{}, 4)
	addWatchDir := func(path string) error {
		if path == "" {
			return nil
		}
		path = normalizePath(path)
		dir := filepath.Dir(path)
		if _, ok := watchedDirs[dir]; ok {
			return nil
		}
		if err := watcher.Add(dir); err != nil {
			return err
		}
		watchedDirs[dir] = struct{}{}
		return nil
	}

	curCfg := state.Config()
	if err := addWatchDir(absConfigPath); err != nil {
		_ = watcher.Close()
		return nil, err
	}
	if err := addWatchDir(curCfg.PolicyFile); err != nil {
		_ = watcher.Close()
		return nil, err
	}

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGUSR1)

	triggerReload := func(source string) {
		outcome, err := reloadRuntimeConfigFromPath(source, absConfigPath, runtimeStore, state, dash, costEngine, semanticEngine, sseEngine, hostStatus, channelStatus)
		if err != nil {
			if onReload != nil {
				onReload(source, nil, err)
			}
			ulog.Warn("hot_reload_failed", "source", source, "error", err.Error())
			return
		}
		if onReload != nil {
			onReload(source, &outcome, nil)
		}
		for _, item := range outcome.Ignored {
			ulog.Info("hot_reload_ignored", "field", item)
		}
		_ = addWatchDir(outcome.Effective.PolicyFile)
		if outcome.Generated {
			tokenPath, writeErr := writeGeneratedTokenFile(absConfigPath, outcome.Effective.Console.AccessToken)
			if writeErr != nil {
				ulog.Warn("dashboard_token_write_failed", "error", writeErr.Error())
			}
			ulog.Info("hot_reload_dashboard_token_generated",
				"access_token_fingerprint", tokenFingerprint(outcome.Effective.Console.AccessToken),
				"token_file", tokenPath,
			)
		}
		ulog.Info("config_reloaded", "config_path", absConfigPath, "source", source)
	}

	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case _, ok := <-sigCh:
				if !ok {
					continue
				}
				triggerReload("sigusr1")
			case ev, ok := <-watcher.Events:
				if !ok {
					return
				}
				if ev.Op&(fsnotify.Write|fsnotify.Create|fsnotify.Rename) == 0 {
					continue
				}
				cfg := state.Config()
				evPath := normalizePath(ev.Name)
				if evPath == normalizePath(absConfigPath) || evPath == normalizePath(cfg.PolicyFile) {
					triggerReload("fsnotify")
				}
			case err, ok := <-watcher.Errors:
				if !ok {
					return
				}
				ulog.Warn("hot_reload_watcher_error", "error", err.Error())
			}
		}
	}()

	cleanup := func() {
		signal.Stop(sigCh)
		_ = watcher.Close()
	}
	return cleanup, nil
}

func startClusterConfigInvalidationSubscriber(
	ctx context.Context,
	coordinator clusterstate.Coordinator,
	cfg config.Config,
	configPath string,
	runtimeStore *runtimeconfig.Store,
	state *runtimeState,
	dash *dashboard.Server,
	costEngine *cost.Engine,
	semanticEngine *semantic.Engine,
	sseEngine *sse.Engine,
	hostStatus *hostGuardStatusTracker,
	channelStatus *channelStatusTracker,
	onReload func(source string, outcome *runtimeReloadOutcome, reloadErr error),
) (func(), error) {
	if coordinator == nil || !cfg.IsClusteredDeployment() || strings.TrimSpace(configPath) == "" {
		return func() {}, nil
	}
	absConfigPath, err := filepath.Abs(configPath)
	if err != nil {
		return nil, err
	}
	absConfigPath = normalizePath(absConfigPath)
	subCtx, cancel := context.WithCancel(ctx)
	messages, closeSub, err := coordinator.Subscribe(subCtx, clusterstate.TopicConfigInvalidation)
	if err != nil {
		cancel()
		return nil, err
	}
	selfNodeID := deploymentNodeID(cfg)
	clusterID := strings.TrimSpace(cfg.Deployment.ClusterID)
	go func() {
		for {
			select {
			case <-subCtx.Done():
				return
			case msg, ok := <-messages:
				if !ok {
					return
				}
				if msg.Topic != clusterstate.TopicConfigInvalidation {
					continue
				}
				if clusterID != "" && strings.TrimSpace(msg.ClusterID) != "" && strings.TrimSpace(msg.ClusterID) != clusterID {
					continue
				}
				if strings.TrimSpace(msg.NodeID) == selfNodeID {
					continue
				}
				outcome, reloadErr := reloadRuntimeConfigFromPath("cluster_invalidation", absConfigPath, runtimeStore, state, dash, costEngine, semanticEngine, sseEngine, hostStatus, channelStatus)
				if reloadErr != nil {
					if onReload != nil {
						onReload("cluster_invalidation", nil, reloadErr)
					}
					ulog.Warn("cluster_config_invalidation_reload_failed", "from_node", strings.TrimSpace(msg.NodeID), "error", reloadErr.Error())
					continue
				}
				if onReload != nil {
					onReload("cluster_invalidation", &outcome, nil)
				}
				for _, item := range outcome.Ignored {
					ulog.Info("hot_reload_ignored", "field", item)
				}
				if outcome.Generated {
					tokenPath, writeErr := writeGeneratedTokenFile(absConfigPath, outcome.Effective.Console.AccessToken)
					if writeErr != nil {
						ulog.Warn("dashboard_token_write_failed", "error", writeErr.Error())
					}
					ulog.Info("hot_reload_dashboard_token_generated",
						"access_token_fingerprint", tokenFingerprint(outcome.Effective.Console.AccessToken),
						"token_file", tokenPath,
					)
				}
				ulog.Info("cluster_config_invalidation_applied", "from_node", strings.TrimSpace(msg.NodeID), "version", strings.TrimSpace(msg.Key), "config_path", absConfigPath)
			}
		}
	}()
	cleanup := func() {
		cancel()
		_ = closeSub()
	}
	return cleanup, nil
}

func normalizePath(path string) string {
	if path == "" {
		return ""
	}
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	return filepath.Clean(path)
}

func ensureAccessToken(cfg config.Config, fallback string) (config.Config, bool, error) {
	if cfg.Console.Listen == "" {
		return cfg, false, nil
	}
	if cfg.Console.AccessToken != "" || !cfg.Console.AutoGenerateToken {
		return cfg, false, nil
	}
	if fallback != "" {
		cfg.Console.AccessToken = fallback
		return cfg, false, nil
	}
	token, err := auth.GenerateToken(32)
	if err != nil {
		return cfg, false, err
	}
	cfg.Console.AccessToken = token
	return cfg, true, nil
}

func tokenFingerprint(token string) string {
	token = strings.TrimSpace(token)
	if token == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:8])
}

func writeGeneratedTokenFile(configPath, token string) (string, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return "", nil
	}
	absConfigPath, err := filepath.Abs(configPath)
	if err != nil {
		return "", err
	}
	tokenPath := filepath.Join(filepath.Dir(absConfigPath), ".indie_dashboard_token")
	if err := os.WriteFile(tokenPath, []byte(token+"\n"), 0o600); err != nil {
		return "", err
	}
	return tokenPath, nil
}

type dashboardSettingField struct {
	Key           string   `json:"key"`
	Group         string   `json:"group"`
	Label         string   `json:"label"`
	LabelZH       string   `json:"label_zh,omitempty"`
	Type          string   `json:"type"`
	Help          string   `json:"help"`
	HelpZH        string   `json:"help_zh,omitempty"`
	Reload        string   `json:"reload"`
	Options       []string `json:"options,omitempty"`
	Placeholder   string   `json:"placeholder,omitempty"`
	PlaceholderZH string   `json:"placeholder_zh,omitempty"`
}

type dashboardConfigWriteResult struct {
	ConfigPath           string
	ChangedFields        []string
	FileChangedFields    []string
	RuntimeChangedFields []string
}

type runtimeReloadOutcome struct {
	Old               config.Config
	New               config.Config
	Effective         config.Config
	PolicyVersionPath string
	Ignored           []string
	Generated         bool
}

var (
	runtimeMutableSettings = []string{
		"mode",
		"fail_strategy",
		"approval.timeout_seconds",
		"approval.webhook_url",
		"approval.webhook_timeout_seconds",
		"cost.*",
		"semantic.*",
		"sse.*",
		"console.access_token",
		"console.auto_generate_token",
		"channels.l_ipc.enabled",
		"channels.l_ipc.fail_strategy",
		"channels.l_http.enabled",
		"channels.l_http.fail_strategy",
		"channels.single_entry.*",
		"channels.c_https.enabled",
		"channels.c_https.fail_strategy",
		"channels.c_https.mitm_enabled",
		"host_guard.enabled",
		"host_guard.mode",
		"host_guard.tier",
		"host_guard.fail_strategy",
	}
	restartRequiredSettings = []string{
		"deployment.mode",
		"deployment.node_id",
		"deployment.cluster_id",
		"storage.shared_state.driver",
		"storage.shared_state.sqlite_path",
		"storage.shared_state.postgres_dsn",
		"storage.coordination.driver",
		"storage.coordination.redis_url",
		"storage.coordination.prefix",
		"storage.coordination.lock_ttl_seconds",
		"protocol",
		"policy_file",
		"channels.l_http.listen",
		"channels.l_http.max_body_bytes",
		"channels.c_https.listen",
		"channels.c_https.max_body_bytes",
		"channels.c_https.upstream_insecure_skip_verify",
		"channels.c_https.allowlist",
		"channels.c_https.allowlist_yaml",
		"channels.c_https.ca_cert_path",
		"channels.c_https.ca_key_path",
		"channels.c_https.leaf_ttl_seconds",
		"host_guard.listen",
		"host_guard.probe_backend",
		"host_guard.poll_interval_seconds",
		"audit.*",
		"sessions.*",
		"pricing.*",
		"console.listen",
	}
)

func dashboardSettingsFields() []dashboardSettingField {
	return []dashboardSettingField{
		{Key: "mode", Group: "Runtime Guard", Label: "Mode", Type: "select", Help: "strict blocks by policy, observation only audits, manual_approval prefers HITL.", Reload: "hot", Options: []string{"strict", "observation", "manual_approval"}},
		{Key: "deployment.mode", Group: "Deployment", Label: "Deployment Mode", Type: "select", Help: "single-node keeps local semantics; clustered-active-active enables cluster runtime contracts.", Reload: "restart", Options: []string{config.DeploymentModeSingleNode, config.DeploymentModeClusteredActiveNode}},
		{Key: "deployment.node_id", Group: "Deployment", Label: "Node ID", Type: "string", Help: "Stable worker identity; defaults to hostname when empty.", Reload: "restart", Placeholder: "worker-a"},
		{Key: "deployment.cluster_id", Group: "Deployment", Label: "Cluster ID", Type: "string", Help: "Cluster identifier required for clustered-active-active mode.", Reload: "restart", Placeholder: "indie-cluster-prod"},
		{Key: "fail_strategy", Group: "Runtime Guard", Label: "Fail Strategy", Type: "select", Help: "fail_closed is safer; fail_open prioritizes availability.", Reload: "hot", Options: []string{string(model.FailClosed), string(model.FailOpen)}},
		{Key: "approval.timeout_seconds", Group: "Runtime Guard", Label: "Approval Timeout (s)", Type: "int", Help: "How long HITL requests can wait before timeout.", Reload: "hot"},
		{Key: "approval.webhook_url", Group: "Runtime Guard", Label: "Approval Feishu Webhook URL", Type: "string", Help: "When set, pending HITL approvals trigger Feishu webhook notifications.", Reload: "hot", Placeholder: "https://open.feishu.cn/open-apis/bot/v2/hook/..."},
		{Key: "approval.webhook_timeout_seconds", Group: "Runtime Guard", Label: "Webhook Timeout (s)", Type: "int", Help: "Timeout for approval webhook delivery requests.", Reload: "hot"},
		{Key: "policy_file", Group: "Runtime Guard", Label: "Policy File", Type: "string", Help: "Bootstrap fallback/import source used when no runtime policy document exists.", Reload: "restart", Placeholder: "./policy.default.yaml"},
		{Key: "cost.enabled", Group: "Cost Guard", Label: "Enable Cost Breaker", Type: "bool", Help: "Enable per-task cost breaker.", Reload: "hot"},
		{Key: "cost.task_budget_usd", Group: "Cost Guard", Label: "Task Budget (USD)", Type: "float", Help: "Budget limit per task/session chain.", Reload: "hot"},
		{Key: "cost.terminate_on_exceed", Group: "Cost Guard", Label: "Terminate Child On Exceed", Type: "bool", Help: "Terminate downstream process when over budget.", Reload: "hot"},
		{Key: "cost.default_input_per_1k_usd", Group: "Cost Guard", Label: "Input Cost / 1K", Type: "float", Help: "Fallback input token rate if pricing feed fails.", Reload: "hot"},
		{Key: "cost.default_output_per_1k_usd", Group: "Cost Guard", Label: "Output Cost / 1K", Type: "float", Help: "Fallback output token rate if pricing feed fails.", Reload: "hot"},
		{Key: "semantic.enabled", Group: "Semantic Engine", Label: "Enable Semantic Drift", Type: "bool", Help: "Enable async semantic drift detection.", Reload: "hot"},
		{Key: "semantic.queue_size", Group: "Semantic Engine", Label: "Semantic Queue Size", Type: "int", Help: "Buffered queue size for semantic analyzer jobs.", Reload: "hot"},
		{Key: "semantic.workers", Group: "Semantic Engine", Label: "Semantic Workers", Type: "int", Help: "Worker pool size for semantic analyzer processing.", Reload: "hot"},
		{Key: "semantic.window_seconds", Group: "Semantic Engine", Label: "Risk Window (s)", Type: "int", Help: "Sliding window for semantic risk accumulation.", Reload: "hot"},
		{Key: "semantic.risk_threshold", Group: "Semantic Engine", Label: "Risk Threshold", Type: "int", Help: "Block session when cumulative semantic score exceeds threshold.", Reload: "hot"},
		{Key: "semantic.risky_burst", Group: "Semantic Engine", Label: "Risky Burst", Type: "int", Help: "Burst count threshold for quick escalation.", Reload: "hot"},
		{Key: "semantic.llm_enabled", Group: "Semantic Engine", Label: "Enable Local SLM/LLM Assist", Type: "bool", Help: "Use local model endpoint to enrich semantic judgement.", Reload: "hot"},
		{Key: "semantic.llm_endpoint", Group: "Semantic Engine", Label: "SLM Endpoint", Type: "string", Help: "Endpoint for semantic LLM scoring.", Reload: "hot", Placeholder: "http://127.0.0.1:11434/v1/chat/completions"},
		{Key: "semantic.llm_model", Group: "Semantic Engine", Label: "SLM Model", Type: "string", Help: "Model name passed to local LLM endpoint.", Reload: "hot", Placeholder: "qwen2.5:3b-instruct"},
		{Key: "semantic.llm_api_key", Group: "Semantic Engine", Label: "SLM API Key", Type: "password", Help: "Optional API key used for semantic LLM scoring.", Reload: "hot", Placeholder: "sk-..."},
		{Key: "semantic.llm_timeout_ms", Group: "Semantic Engine", Label: "SLM Timeout (ms)", Type: "int", Help: "Timeout for semantic model request.", Reload: "hot"},
		{Key: "semantic.llm_min_heuristic_score", Group: "Semantic Engine", Label: "LLM Trigger Min Score", Type: "int", Help: "Only call LLM when heuristic score reaches this value.", Reload: "hot"},
		{Key: "semantic.llm_score_weight", Group: "Semantic Engine", Label: "LLM Score Weight", Type: "int", Help: "Weight multiplier for model-provided score.", Reload: "hot"},
		{Key: "sse.enabled", Group: "Streaming Analyzer", Label: "Enable SSE Analyzer", Type: "bool", Help: "Analyze streaming responses for risky patterns.", Reload: "hot"},
		{Key: "sse.queue_size", Group: "Streaming Analyzer", Label: "SSE Queue Size", Type: "int", Help: "Buffered queue size for streaming analyzer jobs.", Reload: "hot"},
		{Key: "sse.workers", Group: "Streaming Analyzer", Label: "SSE Workers", Type: "int", Help: "Worker pool size for streaming analyzer processing.", Reload: "hot"},
		{Key: "sse.threshold_bytes", Group: "Streaming Analyzer", Label: "SSE Threshold Bytes", Type: "int", Help: "Chunk threshold before analyzer triggers.", Reload: "hot"},
		{Key: "sse.max_buffer_bytes", Group: "Streaming Analyzer", Label: "SSE Max Buffer Bytes", Type: "int", Help: "Upper buffer cap for analyzer.", Reload: "hot"},
		{Key: "sse.analyzer_timeout_ms", Group: "Streaming Analyzer", Label: "SSE Analyzer Timeout (ms)", Type: "int", Help: "Timeout for SSE analyzer loop.", Reload: "hot"},
		{Key: "sse.fail_strategy", Group: "Streaming Analyzer", Label: "SSE Fail Strategy", Type: "select", Help: "Behavior when analyzer fails.", Reload: "hot", Options: []string{string(model.FailOpen), string(model.FailClosed)}},
		{Key: "protocol", Group: "Protocol & Gateway", Label: "Wire Protocol", Type: "select", Help: "auto supports mixed OpenAI-compatible and Claude Code stdio payloads in one instance.", Reload: "restart", Options: []string{"auto", "openai_compatible", "claude_code"}},
		{Key: "channels.l_ipc.enabled", Group: "Protocol & Gateway", Label: "Enable L-IPC (MCP stdio)", Type: "bool", Help: "Enable local stdio MCP interception path.", Reload: "hot"},
		{Key: "channels.l_ipc.fail_strategy", Group: "Protocol & Gateway", Label: "L-IPC Fail Strategy", Type: "select", Help: "Fail behavior for MCP stdio decode/eval failures.", Reload: "hot", Options: []string{string(model.FailClosed), string(model.FailOpen)}},
		{Key: "channels.l_http.enabled", Group: "Protocol & Gateway", Label: "Enable L-HTTP", Type: "bool", Help: "Expose HTTP ingress for intercepted tool calls.", Reload: "hot"},
		{Key: "channels.l_http.fail_strategy", Group: "Protocol & Gateway", Label: "L-HTTP Fail Strategy", Type: "select", Help: "Fail behavior for L-HTTP decode/eval failures.", Reload: "hot", Options: []string{string(model.FailClosed), string(model.FailOpen)}},
		{Key: "channels.l_http.listen", Group: "Protocol & Gateway", Label: "L-HTTP Listen", Type: "string", Help: "Bind address for L-HTTP ingress.", Reload: "restart", Placeholder: "127.0.0.1:17780"},
		{Key: "channels.l_http.max_body_bytes", Group: "Protocol & Gateway", Label: "L-HTTP Max Body", Type: "int64", Help: "Maximum HTTP body bytes for ingress parser.", Reload: "restart"},
		{Key: "channels.single_entry.enabled", Group: "Protocol & Gateway", Label: "Enable Single Entry Auto Routing", Type: "bool", Help: "Use L-HTTP as a single-entry reverse gateway with protocol auto classification.", Reload: "hot"},
		{Key: "channels.single_entry.max_body_bytes", Group: "Protocol & Gateway", Label: "Single Entry Max Body", Type: "int64", Help: "Maximum request body bytes used for classification/proxy.", Reload: "hot"},
		{Key: "channels.single_entry.protocol_routes.openai_compatible", Group: "Protocol & Gateway", Label: "Single Entry OpenAI Upstream", Type: "string", Help: "Upstream base URL for openai_compatible traffic.", Reload: "hot", Placeholder: "https://example.com/openai"},
		{Key: "channels.single_entry.protocol_routes.claude_code", Group: "Protocol & Gateway", Label: "Single Entry Claude Upstream", Type: "string", Help: "Upstream base URL for claude_code traffic.", Reload: "hot", Placeholder: "https://example.com/claude"},
		{Key: "channels.single_entry.protocol_routes.default", Group: "Protocol & Gateway", Label: "Single Entry Default Upstream", Type: "string", Help: "Fallback upstream base URL when protocol route is missing.", Reload: "hot", Placeholder: "https://example.com/default"},
		{Key: "channels.single_entry.provider_aliases", Group: "Protocol & Gateway", Label: "Single Entry Provider Aliases", Type: "string_map", Help: "Alias-to-provider mappings applied before upstream routing. Use one alias=provider pair per line.", Reload: "hot", Placeholder: "codex=openai\nclaude=claude"},
		{Key: "channels.single_entry.model_aliases", Group: "Protocol & Gateway", Label: "Single Entry Model Aliases", Type: "string_map", Help: "Model-name aliases mapped to a provider. Use one alias=provider pair per line.", Reload: "hot", Placeholder: "gpt-5=openai\nclaude-sonnet=claude"},
		{Key: "channels.c_https.enabled", Group: "Protocol & Gateway", Label: "Enable C-HTTPS", Type: "bool", Help: "Expose CONNECT interception gateway.", Reload: "restart"},
		{Key: "channels.c_https.listen", Group: "Protocol & Gateway", Label: "C-HTTPS Listen", Type: "string", Help: "Bind address for C-HTTPS ingress.", Reload: "restart", Placeholder: "127.0.0.1:17781"},
		{Key: "channels.c_https.mitm_enabled", Group: "Protocol & Gateway", Label: "Enable MITM Body Inspection", Type: "bool", Help: "Decrypt HTTPS body for policy/DLP evaluation.", Reload: "restart"},
		{Key: "channels.c_https.upstream_insecure_skip_verify", Group: "Protocol & Gateway", Label: "Skip Upstream TLS Verify", Type: "bool", Help: "Development-only; bypass upstream cert verification.", Reload: "restart"},
		{Key: "channels.c_https.max_body_bytes", Group: "Protocol & Gateway", Label: "C-HTTPS Max Body", Type: "int64", Help: "Maximum decrypted HTTP body bytes inspected by MITM.", Reload: "restart"},
		{Key: "channels.c_https.allowlist", Group: "Protocol & Gateway", Label: "C-HTTPS Allowlist", Type: "string_list", Help: "Allowed destination hosts for outbound CONNECT.", Reload: "restart"},
		{Key: "channels.c_https.allowlist_yaml", Group: "Protocol & Gateway", Label: "C-HTTPS Allowlist YAML", Type: "string", Help: "Optional external allowlist file path.", Reload: "restart", Placeholder: "./allowlist.yaml"},
		{Key: "channels.c_https.ca_cert_path", Group: "Protocol & Gateway", Label: "MITM CA Cert Path", Type: "string", Help: "Root certificate path used for CONNECT MITM.", Reload: "restart", Placeholder: "./certs/indie_ca.crt"},
		{Key: "channels.c_https.ca_key_path", Group: "Protocol & Gateway", Label: "MITM CA Key Path", Type: "string", Help: "Private key path used for CONNECT MITM leaf certs.", Reload: "restart", Placeholder: "./certs/indie_ca.key"},
		{Key: "channels.c_https.leaf_ttl_seconds", Group: "Protocol & Gateway", Label: "MITM Leaf TTL (s)", Type: "int", Help: "Generated leaf certificate TTL.", Reload: "restart"},
		{Key: "host_guard.enabled", Group: "Protocol & Gateway", Label: "Enable Host Guard", Type: "bool", Help: "Enable host-level local operation interception channel.", Reload: "hot"},
		{Key: "host_guard.listen", Group: "Protocol & Gateway", Label: "Host Guard Listen", Type: "string", Help: "Bind address for host guard event ingress.", Reload: "restart", Placeholder: "127.0.0.1:17782"},
		{Key: "host_guard.mode", Group: "Protocol & Gateway", Label: "Host Guard Mode", Type: "select", Help: "enforce returns block decisions; observe_only focuses on telemetry.", Reload: "hot", Options: []string{"enforce", "observe_only"}},
		{Key: "host_guard.tier", Group: "Protocol & Gateway", Label: "Host Guard Tier", Type: "select", Help: "auto/tier_a/tier_b collector mode selection.", Reload: "hot", Options: []string{"auto", "tier_a", "tier_b"}},
		{Key: "host_guard.probe_backend", Group: "Protocol & Gateway", Label: "Host Guard Probe Backend", Type: "string", Help: "Tier-B backend hint (e.g. auditd/ebpf/noop).", Reload: "restart"},
		{Key: "host_guard.poll_interval_seconds", Group: "Protocol & Gateway", Label: "Host Guard Poll Interval (s)", Type: "int", Help: "Polling interval for user-space collector loops.", Reload: "restart"},
		{Key: "host_guard.fail_strategy", Group: "Protocol & Gateway", Label: "Host Guard Fail Strategy", Type: "select", Help: "Fail behavior for host-guard parse/eval failures.", Reload: "hot", Options: []string{string(model.FailClosed), string(model.FailOpen)}},
		{Key: "audit.sqlite_path", Group: "Storage & Console", Label: "Audit SQLite Path", Type: "string", Help: "Local SQLite path for audit ledger.", Reload: "restart", Placeholder: "./audit.db"},
		{Key: "audit.retention_days", Group: "Storage & Console", Label: "Audit Retention (days)", Type: "int", Help: "Retention window for audit data.", Reload: "restart"},
		{Key: "audit.max_size_gb", Group: "Storage & Console", Label: "Audit Max Size (GB)", Type: "int64", Help: "Storage cap before pruning.", Reload: "restart"},
		{Key: "audit.buffer", Group: "Storage & Console", Label: "Audit Async Buffer", Type: "int", Help: "Buffered channel size for async audit writer.", Reload: "restart"},
		{Key: "storage.shared_state.driver", Group: "Storage & Console", Label: "Shared State Driver", Type: "select", Help: "Choose sqlite for local persistence or postgres for cluster-authoritative shared state.", Reload: "restart", Options: []string{"sqlite", "postgres"}},
		{Key: "storage.shared_state.sqlite_path", Group: "Storage & Console", Label: "Shared State SQLite Path", Type: "string", Help: "Optional dedicated SQLite file for shared-state foundations; falls back to audit.sqlite_path when empty.", Reload: "restart", Placeholder: "./cluster-state.db"},
		{Key: "storage.shared_state.postgres_dsn", Group: "Storage & Console", Label: "Shared State Postgres DSN", Type: "password", Help: "Cluster-authoritative Postgres connection string used when shared-state driver=postgres.", Reload: "restart", Placeholder: "postgres://user:pass@host:5432/indie"},
		{Key: "storage.coordination.driver", Group: "Storage & Console", Label: "Coordination Driver", Type: "select", Help: "memory keeps single-node coordination local; redis enables shared cluster fanout and locks.", Reload: "restart", Options: []string{"memory", "redis"}},
		{Key: "storage.coordination.redis_url", Group: "Storage & Console", Label: "Coordination Redis URL", Type: "password", Help: "Redis connection string used when coordination driver=redis.", Reload: "restart", Placeholder: "redis://127.0.0.1:6379/0"},
		{Key: "storage.coordination.prefix", Group: "Storage & Console", Label: "Coordination Prefix", Type: "string", Help: "Redis key/pubsub prefix for cluster coordination primitives.", Reload: "restart", Placeholder: "indie:cluster"},
		{Key: "storage.coordination.lock_ttl_seconds", Group: "Storage & Console", Label: "Coordination Lock TTL (s)", Type: "int", Help: "Default TTL for short-lived distributed locks.", Reload: "restart"},
		{Key: "console.listen", Group: "Storage & Console", Label: "Dashboard Listen", Type: "string", Help: "Dashboard bind address.", Reload: "restart", Placeholder: "127.0.0.1:17800"},
		{Key: "console.access_token", Group: "Storage & Console", Label: "Dashboard Token", Type: "password", Help: "Access token for dashboard login (stored in config).", Reload: "hot"},
		{Key: "console.auto_generate_token", Group: "Storage & Console", Label: "Auto Generate Token", Type: "bool", Help: "Generate token automatically when empty.", Reload: "hot"},
		{Key: "pricing.file", Group: "Pricing Feed", Label: "Pricing File", LabelZH: "定价文件", Type: "string", Help: "Fallback pricing table path.", HelpZH: "当远程定价不可用时使用的本地定价表路径。", Reload: "restart", Placeholder: "./pricing.json", PlaceholderZH: "./pricing.json"},
		{Key: "pricing.max_stale_days", Group: "Pricing Feed", Label: "Pricing Max Stale (days)", LabelZH: "定价最大陈旧天数", Type: "int", Help: "Max age before pricing feed is considered stale.", HelpZH: "定价源超过这个时间后会被视为过期。", Reload: "restart"},
		{Key: "pricing.remote_url", Group: "Pricing Feed", Label: "Pricing Remote URL", LabelZH: "远程定价 URL", Type: "string", Help: "Remote pricing source URL.", HelpZH: "远程定价源地址。", Reload: "restart"},
		{Key: "pricing.refresh_seconds", Group: "Pricing Feed", Label: "Pricing Refresh (s)", LabelZH: "定价刷新间隔（秒）", Type: "int", Help: "Remote pricing refresh interval.", HelpZH: "拉取远程定价源的刷新间隔。", Reload: "restart"},
		{Key: "pricing.request_timeout_seconds", Group: "Pricing Feed", Label: "Pricing Request Timeout (s)", LabelZH: "定价请求超时（秒）", Type: "int", Help: "HTTP timeout for pricing requests.", HelpZH: "远程定价请求的 HTTP 超时时间。", Reload: "restart"},
		{Key: "pricing.signature_header", Group: "Pricing Feed", Label: "Pricing Signature Header", LabelZH: "定价签名请求头", Type: "string", Help: "Header name carrying pricing signature.", HelpZH: "携带定价签名的请求头名称。", Reload: "restart"},
		{Key: "pricing.signature_hmac_key", Group: "Pricing Feed", Label: "Pricing Signature Key", LabelZH: "定价签名密钥", Type: "password", Help: "HMAC key for pricing signature verification.", HelpZH: "用于校验定价签名的 HMAC 密钥。", Reload: "restart"},
	}
}

func buildDashboardSettingsSnapshot(cfg config.Config) map[string]any {
	values := map[string]any{}
	for _, field := range dashboardSettingsFields() {
		if value, ok := dashboardSettingValue(cfg, field.Key); ok {
			values[field.Key] = value
		}
	}
	return map[string]any{
		"values":           values,
		"fields":           dashboardSettingsFields(),
		"runtime_mutable":  append([]string(nil), runtimeMutableSettings...),
		"restart_required": append([]string(nil), restartRequiredSettings...),
		"updated_at":       time.Now().UTC().Format(time.RFC3339),
		"settings_version": 1,
		"provider":         "runner_runtime_snapshot",
	}
}

func updateConfigFromDashboard(configPath string, runtimeStore *runtimeconfig.Store, changes map[string]any) (dashboardConfigWriteResult, error) {
	if strings.TrimSpace(configPath) == "" {
		return dashboardConfigWriteResult{}, fmt.Errorf("%w: config path is empty", dashboard.ErrBadSettingsRequest)
	}
	absPath, err := filepath.Abs(configPath)
	if err != nil {
		return dashboardConfigWriteResult{}, err
	}
	fileCfg, err := loadConfigForWrite(absPath)
	if err != nil {
		return dashboardConfigWriteResult{}, err
	}
	flat := flattenDashboardChanges(changes)
	if len(flat) == 0 {
		return dashboardConfigWriteResult{}, fmt.Errorf("%w: empty settings patch", dashboard.ErrBadSettingsRequest)
	}
	fileChanges, runtimeChanges := splitDashboardSettingsChanges(flat)
	dashboardRuntimeChanges, singleEntryRuntimeChanges := splitRuntimeSettingsChanges(runtimeChanges)
	fileChanged := make([]string, 0, len(fileChanges))
	if len(fileChanges) > 0 {
		fileChanged, err = applyDashboardSettingsPatch(&fileCfg, fileChanges)
		if err != nil {
			return dashboardConfigWriteResult{}, fmt.Errorf("%w: %v", dashboard.ErrBadSettingsRequest, err)
		}
	}
	runtimeCfg, _, err := applyStoredRuntimeSettingsSnapshot(fileCfg, runtimeStore)
	if err != nil {
		return dashboardConfigWriteResult{}, fmt.Errorf("%w: %v", dashboard.ErrBadSettingsRequest, err)
	}
	runtimeCfg, _, err = applyStoredSingleEntryRuntimeSnapshot(runtimeCfg, runtimeStore)
	if err != nil {
		return dashboardConfigWriteResult{}, fmt.Errorf("%w: %v", dashboard.ErrBadSettingsRequest, err)
	}
	runtimeChanged := make([]string, 0, len(runtimeChanges))
	if len(dashboardRuntimeChanges) > 0 {
		updated, patchErr := applyDashboardSettingsPatch(&runtimeCfg, dashboardRuntimeChanges)
		if patchErr != nil {
			return dashboardConfigWriteResult{}, fmt.Errorf("%w: %v", dashboard.ErrBadSettingsRequest, patchErr)
		}
		runtimeChanged = append(runtimeChanged, updated...)
	}
	if len(singleEntryRuntimeChanges) > 0 {
		updated, patchErr := applyDashboardSettingsPatch(&runtimeCfg, singleEntryRuntimeChanges)
		if patchErr != nil {
			return dashboardConfigWriteResult{}, fmt.Errorf("%w: %v", dashboard.ErrBadSettingsRequest, patchErr)
		}
		runtimeChanged = append(runtimeChanged, updated...)
	}
	changed := append(append([]string(nil), fileChanged...), runtimeChanged...)
	sort.Strings(changed)
	if len(changed) == 0 {
		return dashboardConfigWriteResult{
			ConfigPath:           absPath,
			ChangedFields:        []string{},
			FileChangedFields:    []string{},
			RuntimeChangedFields: []string{},
		}, nil
	}
	if err := runtimeCfg.Validate(); err != nil {
		return dashboardConfigWriteResult{}, fmt.Errorf("%w: %v", dashboard.ErrBadSettingsRequest, err)
	}
	if len(fileChanged) > 0 {
		if err := writeConfigAtomic(absPath, fileCfg); err != nil {
			return dashboardConfigWriteResult{}, err
		}
	}
	if len(dashboardRuntimeChanges) > 0 {
		if err := saveRuntimeSettingsSnapshot(runtimeStore, runtimeSettingsSnapshotFromConfig(runtimeCfg)); err != nil {
			return dashboardConfigWriteResult{}, err
		}
	}
	if len(singleEntryRuntimeChanges) > 0 {
		if err := saveSingleEntryRuntimeSnapshot(runtimeStore, singleEntryRuntimeSnapshotFromConfig(runtimeCfg)); err != nil {
			return dashboardConfigWriteResult{}, err
		}
	}
	return dashboardConfigWriteResult{
		ConfigPath:           absPath,
		ChangedFields:        changed,
		FileChangedFields:    append([]string(nil), fileChanged...),
		RuntimeChangedFields: append([]string(nil), runtimeChanged...),
	}, nil
}

func flattenDashboardChanges(input map[string]any) map[string]any {
	out := make(map[string]any, len(input))
	var walk func(prefix string, current map[string]any)
	walk = func(prefix string, current map[string]any) {
		for key, value := range current {
			k := strings.TrimSpace(key)
			if k == "" {
				continue
			}
			full := k
			if prefix != "" {
				full = prefix + "." + k
			}
			if nested, ok := value.(map[string]any); ok && !isDBBackedRuntimeSetting(full) {
				walk(full, nested)
				continue
			}
			out[full] = value
		}
	}
	walk("", input)
	return out
}

func loadConfigForWrite(path string) (config.Config, error) {
	cfg := config.Default()
	raw, err := os.ReadFile(path)
	if err != nil {
		return cfg, fmt.Errorf("read config: %w", err)
	}
	if err := yaml.Unmarshal(raw, &cfg); err != nil {
		return cfg, fmt.Errorf("parse config: %w", err)
	}
	return cfg, nil
}

func writeConfigAtomic(path string, cfg config.Config) error {
	raw, err := yaml.Marshal(&cfg)
	if err != nil {
		return fmt.Errorf("marshal config yaml: %w", err)
	}
	if len(raw) == 0 || raw[len(raw)-1] != '\n' {
		raw = append(raw, '\n')
	}
	tmp := fmt.Sprintf("%s.tmp.%d", path, time.Now().UnixNano())
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return fmt.Errorf("write temp config: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("replace config: %w", err)
	}
	return nil
}

func loadConfigWithRuntimeOverlay(configPath string, accessTokenFallback string, runtimeStore *runtimeconfig.Store) (config.Config, bool, error) {
	cfg, err := config.LoadUnvalidated(configPath)
	if err != nil {
		return config.Config{}, false, err
	}
	cfg, generated, err := ensureAccessToken(cfg, accessTokenFallback)
	if err != nil {
		return config.Config{}, false, err
	}
	cfg, err = applyRuntimeOverlays(cfg, runtimeStore)
	if err != nil {
		return config.Config{}, false, err
	}
	return cfg, generated, nil
}

func applyDashboardSettingsPatch(cfg *config.Config, changes map[string]any) ([]string, error) {
	normalized := make(map[string]any, len(changes))
	keys := make([]string, 0, len(changes))
	for key, value := range changes {
		trimmed := strings.TrimSpace(key)
		if trimmed == "" {
			continue
		}
		if _, exists := normalized[trimmed]; !exists {
			keys = append(keys, trimmed)
		}
		normalized[trimmed] = value
	}
	sort.Strings(keys)

	changed := make([]string, 0, len(keys))
	for _, key := range keys {
		value := normalized[key]
		oldValue, _ := dashboardSettingValue(*cfg, key)
		if err := setDashboardSettingValue(cfg, key, value); err != nil {
			return nil, err
		}
		newValue, _ := dashboardSettingValue(*cfg, key)
		if !reflect.DeepEqual(oldValue, newValue) {
			changed = append(changed, key)
		}
	}
	return changed, nil
}

func setDashboardSettingValue(cfg *config.Config, key string, value any) error {
	switch key {
	case "mode":
		v, err := castString(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Mode = strings.TrimSpace(v)
	case "deployment.mode":
		v, err := castString(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Deployment.Mode = strings.TrimSpace(v)
	case "deployment.node_id":
		v, err := castString(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Deployment.NodeID = strings.TrimSpace(v)
	case "deployment.cluster_id":
		v, err := castString(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Deployment.ClusterID = strings.TrimSpace(v)
	case "storage.shared_state.driver":
		v, err := castString(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Storage.SharedState.Driver = strings.TrimSpace(v)
	case "storage.shared_state.sqlite_path":
		v, err := castString(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Storage.SharedState.SQLitePath = strings.TrimSpace(v)
	case "storage.shared_state.postgres_dsn":
		v, err := castString(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Storage.SharedState.PostgresDSN = strings.TrimSpace(v)
	case "storage.coordination.driver":
		v, err := castString(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Storage.Coordination.Driver = strings.TrimSpace(v)
	case "storage.coordination.redis_url":
		v, err := castString(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Storage.Coordination.RedisURL = strings.TrimSpace(v)
	case "storage.coordination.prefix":
		v, err := castString(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Storage.Coordination.Prefix = strings.TrimSpace(v)
	case "storage.coordination.lock_ttl_seconds":
		v, err := castInt(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Storage.Coordination.LockTTLSeconds = v
	case "fail_strategy":
		v, err := castFailStrategy(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.FailStrategy = v
	case "protocol":
		v, err := castString(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Protocol = strings.TrimSpace(v)
	case "policy_file":
		v, err := castString(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.PolicyFile = strings.TrimSpace(v)
	case "approval.timeout_seconds":
		v, err := castInt(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Approval.TimeoutSeconds = v
	case "approval.webhook_url":
		v, err := castString(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Approval.WebhookURL = strings.TrimSpace(v)
	case "approval.webhook_timeout_seconds":
		v, err := castInt(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Approval.WebhookTimeoutSeconds = v
	case "console.listen":
		v, err := castString(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Console.Listen = strings.TrimSpace(v)
	case "console.access_token":
		v, err := castString(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Console.AccessToken = strings.TrimSpace(v)
	case "console.auto_generate_token":
		v, err := castBool(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Console.AutoGenerateToken = v
	case "audit.sqlite_path":
		v, err := castString(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Audit.SQLitePath = strings.TrimSpace(v)
	case "audit.retention_days":
		v, err := castInt(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Audit.RetentionDays = v
	case "audit.max_size_gb":
		v, err := castInt64(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Audit.MaxSizeGB = v
	case "audit.buffer":
		v, err := castInt(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Audit.Buffer = v
	case "sessions.window_seconds":
		v, err := castInt(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Sessions.WindowSeconds = v
	case "sessions.max_sessions":
		v, err := castInt(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Sessions.MaxSessions = v
	case "sessions.session_ttl_min":
		v, err := castInt(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Sessions.SessionTTLMin = v
	case "sessions.max_events_window":
		v, err := castInt(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Sessions.MaxEventsWindow = v
	case "pricing.file":
		v, err := castString(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Pricing.File = strings.TrimSpace(v)
	case "pricing.max_stale_days":
		v, err := castInt(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Pricing.MaxStaleDays = v
	case "pricing.remote_url":
		v, err := castString(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Pricing.RemoteURL = strings.TrimSpace(v)
	case "pricing.refresh_seconds":
		v, err := castInt(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Pricing.RefreshSeconds = v
	case "pricing.request_timeout_seconds":
		v, err := castInt(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Pricing.RequestTimeoutSeconds = v
	case "pricing.signature_header":
		v, err := castString(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Pricing.SignatureHeader = strings.TrimSpace(v)
	case "pricing.signature_hmac_key":
		v, err := castString(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Pricing.SignatureHMACKey = strings.TrimSpace(v)
	case "cost.enabled":
		v, err := castBool(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Cost.Enabled = v
	case "cost.task_budget_usd":
		v, err := castFloat(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Cost.TaskBudgetUSD = v
	case "cost.terminate_on_exceed":
		v, err := castBool(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Cost.TerminateOnExceed = v
	case "cost.default_input_per_1k_usd":
		v, err := castFloat(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Cost.DefaultInputPer1K = v
	case "cost.default_output_per_1k_usd":
		v, err := castFloat(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Cost.DefaultOutputPer1K = v
	case "semantic.enabled":
		v, err := castBool(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Semantic.Enabled = v
	case "semantic.queue_size":
		v, err := castInt(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Semantic.QueueSize = v
	case "semantic.workers":
		v, err := castInt(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Semantic.Workers = v
	case "semantic.window_seconds":
		v, err := castInt(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Semantic.WindowSeconds = v
	case "semantic.risk_threshold":
		v, err := castInt(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Semantic.RiskThreshold = v
	case "semantic.risky_burst":
		v, err := castInt(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Semantic.RiskyBurst = v
	case "semantic.llm_enabled":
		v, err := castBool(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Semantic.LLMEnabled = v
	case "semantic.llm_endpoint":
		v, err := castString(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Semantic.LLMEndpoint = strings.TrimSpace(v)
	case "semantic.llm_model":
		v, err := castString(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Semantic.LLMModel = strings.TrimSpace(v)
	case "semantic.llm_api_key":
		v, err := castString(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Semantic.LLMAPIKey = strings.TrimSpace(v)
	case "semantic.llm_timeout_ms":
		v, err := castInt(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Semantic.LLMTimeoutMS = v
	case "semantic.llm_min_heuristic_score":
		v, err := castInt(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Semantic.LLMMinHeuristicScore = v
	case "semantic.llm_score_weight":
		v, err := castInt(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Semantic.LLMScoreWeight = v
	case "sse.enabled":
		v, err := castBool(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.SSE.Enabled = v
	case "sse.threshold_bytes":
		v, err := castInt(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.SSE.ThresholdBytes = v
	case "sse.max_buffer_bytes":
		v, err := castInt(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.SSE.MaxBufferBytes = v
	case "sse.queue_size":
		v, err := castInt(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.SSE.QueueSize = v
	case "sse.workers":
		v, err := castInt(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.SSE.Workers = v
	case "sse.analyzer_timeout_ms":
		v, err := castInt(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.SSE.AnalyzerTimeoutMS = v
	case "sse.fail_strategy":
		v, err := castFailStrategy(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.SSE.FailStrategy = v
	case "channels.l_ipc.enabled":
		v, err := castBool(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Channels.LIPC.Enabled = v
	case "channels.l_ipc.fail_strategy":
		v, err := castFailStrategy(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Channels.LIPC.FailStrategy = v
	case "channels.l_http.enabled":
		v, err := castBool(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Channels.LHTTP.Enabled = v
	case "channels.l_http.listen":
		v, err := castString(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Channels.LHTTP.Listen = strings.TrimSpace(v)
	case "channels.l_http.fail_strategy":
		v, err := castFailStrategy(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Channels.LHTTP.FailStrategy = v
	case "channels.l_http.max_body_bytes":
		v, err := castInt64(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Channels.LHTTP.MaxBodyBytes = v
	case "channels.single_entry.enabled":
		v, err := castBool(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Channels.SingleEntry.Enabled = v
	case "channels.single_entry.max_body_bytes":
		v, err := castInt64(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Channels.SingleEntry.MaxBodyBytes = v
	case "channels.single_entry.protocol_routes.openai_compatible":
		v, err := castString(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		if cfg.Channels.SingleEntry.ProtocolRoutes == nil {
			cfg.Channels.SingleEntry.ProtocolRoutes = map[string]string{}
		}
		cfg.Channels.SingleEntry.ProtocolRoutes["openai_compatible"] = strings.TrimSpace(v)
	case "channels.single_entry.protocol_routes.claude_code":
		v, err := castString(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		if cfg.Channels.SingleEntry.ProtocolRoutes == nil {
			cfg.Channels.SingleEntry.ProtocolRoutes = map[string]string{}
		}
		cfg.Channels.SingleEntry.ProtocolRoutes["claude_code"] = strings.TrimSpace(v)
	case "channels.single_entry.protocol_routes.default":
		v, err := castString(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		if cfg.Channels.SingleEntry.ProtocolRoutes == nil {
			cfg.Channels.SingleEntry.ProtocolRoutes = map[string]string{}
		}
		cfg.Channels.SingleEntry.ProtocolRoutes["default"] = strings.TrimSpace(v)
	case "channels.single_entry.provider_aliases":
		v, err := castStringMap(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Channels.SingleEntry.ProviderAliases = v
	case "channels.single_entry.model_aliases":
		v, err := castStringMap(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Channels.SingleEntry.ModelAliases = v
	case "channels.c_https.enabled":
		v, err := castBool(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Channels.CHTTPS.Enabled = v
	case "channels.c_https.listen":
		v, err := castString(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Channels.CHTTPS.Listen = strings.TrimSpace(v)
	case "channels.c_https.fail_strategy":
		v, err := castFailStrategy(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Channels.CHTTPS.FailStrategy = v
	case "channels.c_https.max_body_bytes":
		v, err := castInt64(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Channels.CHTTPS.MaxBodyBytes = v
	case "channels.c_https.mitm_enabled":
		v, err := castBool(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Channels.CHTTPS.MITMEnabled = v
	case "channels.c_https.upstream_insecure_skip_verify":
		v, err := castBool(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Channels.CHTTPS.UpstreamInsecureSkipVerify = v
	case "channels.c_https.allowlist":
		v, err := castStringSlice(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Channels.CHTTPS.Allowlist = v
	case "channels.c_https.allowlist_yaml":
		v, err := castString(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Channels.CHTTPS.AllowlistYAML = strings.TrimSpace(v)
	case "channels.c_https.ca_cert_path":
		v, err := castString(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Channels.CHTTPS.CACertPath = strings.TrimSpace(v)
	case "channels.c_https.ca_key_path":
		v, err := castString(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Channels.CHTTPS.CAKeyPath = strings.TrimSpace(v)
	case "channels.c_https.leaf_ttl_seconds":
		v, err := castInt(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.Channels.CHTTPS.LeafTTLSeconds = v
	case "host_guard.enabled":
		v, err := castBool(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.HostGuard.Enabled = v
	case "host_guard.listen":
		v, err := castString(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.HostGuard.Listen = strings.TrimSpace(v)
	case "host_guard.mode":
		v, err := castString(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.HostGuard.Mode = strings.TrimSpace(v)
	case "host_guard.tier":
		v, err := castString(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.HostGuard.Tier = strings.TrimSpace(v)
	case "host_guard.probe_backend":
		v, err := castString(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.HostGuard.ProbeBackend = strings.TrimSpace(v)
	case "host_guard.poll_interval_seconds":
		v, err := castInt(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.HostGuard.PollIntervalSeconds = v
	case "host_guard.fail_strategy":
		v, err := castFailStrategy(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		cfg.HostGuard.FailStrategy = v
	default:
		return fmt.Errorf("unsupported settings key %q", key)
	}
	return nil
}

func castString(value any) (string, error) {
	switch v := value.(type) {
	case string:
		return v, nil
	default:
		return "", errors.New("must be string")
	}
}

func castBool(value any) (bool, error) {
	switch v := value.(type) {
	case bool:
		return v, nil
	case string:
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "true", "1", "yes", "on":
			return true, nil
		case "false", "0", "no", "off":
			return false, nil
		}
	}
	return false, errors.New("must be bool")
}

func castInt(value any) (int, error) {
	switch v := value.(type) {
	case float64:
		if v != float64(int(v)) {
			return 0, errors.New("must be integer")
		}
		return int(v), nil
	case float32:
		if v != float32(int(v)) {
			return 0, errors.New("must be integer")
		}
		return int(v), nil
	case int:
		return v, nil
	case int64:
		return int(v), nil
	case json.Number:
		n, err := v.Int64()
		return int(n), err
	case string:
		n, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil {
			return 0, errors.New("must be integer")
		}
		return n, nil
	default:
		return 0, errors.New("must be integer")
	}
}

func castInt64(value any) (int64, error) {
	switch v := value.(type) {
	case float64:
		if v != float64(int64(v)) {
			return 0, errors.New("must be int64")
		}
		return int64(v), nil
	case float32:
		if v != float32(int64(v)) {
			return 0, errors.New("must be int64")
		}
		return int64(v), nil
	case int:
		return int64(v), nil
	case int64:
		return v, nil
	case json.Number:
		n, err := v.Int64()
		return n, err
	case string:
		n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
		if err != nil {
			return 0, errors.New("must be int64")
		}
		return n, nil
	default:
		return 0, errors.New("must be int64")
	}
}

func castFloat(value any) (float64, error) {
	switch v := value.(type) {
	case float64:
		return v, nil
	case float32:
		return float64(v), nil
	case int:
		return float64(v), nil
	case int64:
		return float64(v), nil
	case json.Number:
		n, err := v.Float64()
		return n, err
	case string:
		n, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		if err != nil {
			return 0, errors.New("must be number")
		}
		return n, nil
	default:
		return 0, errors.New("must be number")
	}
}

func castFailStrategy(value any) (model.FailStrategy, error) {
	s, err := castString(value)
	if err != nil {
		return "", err
	}
	switch model.FailStrategy(strings.ToLower(strings.TrimSpace(s))) {
	case model.FailClosed:
		return model.FailClosed, nil
	case model.FailOpen:
		return model.FailOpen, nil
	default:
		return "", errors.New("must be fail_closed or fail_open")
	}
}

func castStringSlice(value any) ([]string, error) {
	switch v := value.(type) {
	case []string:
		out := make([]string, 0, len(v))
		for _, item := range v {
			item = strings.TrimSpace(item)
			if item != "" {
				out = append(out, item)
			}
		}
		return out, nil
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			s, ok := item.(string)
			if !ok {
				return nil, errors.New("must be string array")
			}
			s = strings.TrimSpace(s)
			if s != "" {
				out = append(out, s)
			}
		}
		return out, nil
	case string:
		tokens := strings.FieldsFunc(v, func(r rune) bool {
			return r == ',' || r == '\n' || r == ';'
		})
		out := make([]string, 0, len(tokens))
		for _, token := range tokens {
			token = strings.TrimSpace(token)
			if token != "" {
				out = append(out, token)
			}
		}
		return out, nil
	default:
		return nil, errors.New("must be string list")
	}
}

func castStringMap(value any) (map[string]string, error) {
	switch v := value.(type) {
	case map[string]string:
		return cloneStringMap(v), nil
	case map[string]any:
		out := make(map[string]string, len(v))
		for key, raw := range v {
			trimmed := strings.TrimSpace(key)
			if trimmed == "" {
				continue
			}
			str, ok := raw.(string)
			if !ok {
				return nil, errors.New("must be string map")
			}
			out[trimmed] = strings.TrimSpace(str)
		}
		return cloneStringMap(out), nil
	case nil:
		return map[string]string{}, nil
	default:
		return nil, errors.New("must be string map")
	}
}

func dashboardSettingValue(cfg config.Config, key string) (any, bool) {
	switch key {
	case "mode":
		return cfg.Mode, true
	case "deployment.mode":
		return cfg.DeploymentMode(), true
	case "deployment.node_id":
		return cfg.Deployment.NodeID, true
	case "deployment.cluster_id":
		return cfg.Deployment.ClusterID, true
	case "storage.shared_state.driver":
		return cfg.SharedStateDriver(), true
	case "storage.shared_state.sqlite_path":
		return cfg.Storage.SharedState.SQLitePath, true
	case "storage.shared_state.postgres_dsn":
		return cfg.Storage.SharedState.PostgresDSN, true
	case "storage.coordination.driver":
		return cfg.CoordinationDriver(), true
	case "storage.coordination.redis_url":
		return cfg.Storage.Coordination.RedisURL, true
	case "storage.coordination.prefix":
		return cfg.CoordinationPrefix(), true
	case "storage.coordination.lock_ttl_seconds":
		return cfg.Storage.Coordination.LockTTLSeconds, true
	case "fail_strategy":
		return cfg.FailStrategy, true
	case "protocol":
		return cfg.Protocol, true
	case "policy_file":
		return cfg.PolicyFile, true
	case "approval.timeout_seconds":
		return cfg.Approval.TimeoutSeconds, true
	case "approval.webhook_url":
		return cfg.Approval.WebhookURL, true
	case "approval.webhook_timeout_seconds":
		return cfg.Approval.WebhookTimeoutSeconds, true
	case "console.listen":
		return cfg.Console.Listen, true
	case "console.access_token":
		return cfg.Console.AccessToken, true
	case "console.auto_generate_token":
		return cfg.Console.AutoGenerateToken, true
	case "audit.sqlite_path":
		return cfg.Audit.SQLitePath, true
	case "audit.retention_days":
		return cfg.Audit.RetentionDays, true
	case "audit.max_size_gb":
		return cfg.Audit.MaxSizeGB, true
	case "audit.buffer":
		return cfg.Audit.Buffer, true
	case "sessions.window_seconds":
		return cfg.Sessions.WindowSeconds, true
	case "sessions.max_sessions":
		return cfg.Sessions.MaxSessions, true
	case "sessions.session_ttl_min":
		return cfg.Sessions.SessionTTLMin, true
	case "sessions.max_events_window":
		return cfg.Sessions.MaxEventsWindow, true
	case "pricing.file":
		return cfg.Pricing.File, true
	case "pricing.max_stale_days":
		return cfg.Pricing.MaxStaleDays, true
	case "pricing.remote_url":
		return cfg.Pricing.RemoteURL, true
	case "pricing.refresh_seconds":
		return cfg.Pricing.RefreshSeconds, true
	case "pricing.request_timeout_seconds":
		return cfg.Pricing.RequestTimeoutSeconds, true
	case "pricing.signature_header":
		return cfg.Pricing.SignatureHeader, true
	case "pricing.signature_hmac_key":
		return cfg.Pricing.SignatureHMACKey, true
	case "cost.enabled":
		return cfg.Cost.Enabled, true
	case "cost.task_budget_usd":
		return cfg.Cost.TaskBudgetUSD, true
	case "cost.terminate_on_exceed":
		return cfg.Cost.TerminateOnExceed, true
	case "cost.default_input_per_1k_usd":
		return cfg.Cost.DefaultInputPer1K, true
	case "cost.default_output_per_1k_usd":
		return cfg.Cost.DefaultOutputPer1K, true
	case "semantic.enabled":
		return cfg.Semantic.Enabled, true
	case "semantic.queue_size":
		return cfg.Semantic.QueueSize, true
	case "semantic.workers":
		return cfg.Semantic.Workers, true
	case "semantic.window_seconds":
		return cfg.Semantic.WindowSeconds, true
	case "semantic.risk_threshold":
		return cfg.Semantic.RiskThreshold, true
	case "semantic.risky_burst":
		return cfg.Semantic.RiskyBurst, true
	case "semantic.llm_enabled":
		return cfg.Semantic.LLMEnabled, true
	case "semantic.llm_endpoint":
		return cfg.Semantic.LLMEndpoint, true
	case "semantic.llm_model":
		return cfg.Semantic.LLMModel, true
	case "semantic.llm_api_key":
		return cfg.Semantic.LLMAPIKey, true
	case "semantic.llm_timeout_ms":
		return cfg.Semantic.LLMTimeoutMS, true
	case "semantic.llm_min_heuristic_score":
		return cfg.Semantic.LLMMinHeuristicScore, true
	case "semantic.llm_score_weight":
		return cfg.Semantic.LLMScoreWeight, true
	case "sse.enabled":
		return cfg.SSE.Enabled, true
	case "sse.threshold_bytes":
		return cfg.SSE.ThresholdBytes, true
	case "sse.max_buffer_bytes":
		return cfg.SSE.MaxBufferBytes, true
	case "sse.queue_size":
		return cfg.SSE.QueueSize, true
	case "sse.workers":
		return cfg.SSE.Workers, true
	case "sse.analyzer_timeout_ms":
		return cfg.SSE.AnalyzerTimeoutMS, true
	case "sse.fail_strategy":
		return cfg.SSE.FailStrategy, true
	case "channels.l_ipc.enabled":
		return cfg.Channels.LIPC.Enabled, true
	case "channels.l_ipc.fail_strategy":
		return cfg.Channels.LIPC.FailStrategy, true
	case "channels.l_http.enabled":
		return cfg.Channels.LHTTP.Enabled, true
	case "channels.l_http.listen":
		return cfg.Channels.LHTTP.Listen, true
	case "channels.l_http.fail_strategy":
		return cfg.Channels.LHTTP.FailStrategy, true
	case "channels.l_http.max_body_bytes":
		return cfg.Channels.LHTTP.MaxBodyBytes, true
	case "channels.single_entry.enabled":
		return cfg.Channels.SingleEntry.Enabled, true
	case "channels.single_entry.max_body_bytes":
		return cfg.Channels.SingleEntry.MaxBodyBytes, true
	case "channels.single_entry.protocol_routes.openai_compatible":
		return strings.TrimSpace(cfg.Channels.SingleEntry.ProtocolRoutes["openai_compatible"]), true
	case "channels.single_entry.protocol_routes.claude_code":
		return strings.TrimSpace(cfg.Channels.SingleEntry.ProtocolRoutes["claude_code"]), true
	case "channels.single_entry.protocol_routes.default":
		return strings.TrimSpace(cfg.Channels.SingleEntry.ProtocolRoutes["default"]), true
	case "channels.single_entry.provider_aliases":
		return cloneStringMap(cfg.Channels.SingleEntry.ProviderAliases), true
	case "channels.single_entry.model_aliases":
		return cloneStringMap(cfg.Channels.SingleEntry.ModelAliases), true
	case "channels.c_https.enabled":
		return cfg.Channels.CHTTPS.Enabled, true
	case "channels.c_https.listen":
		return cfg.Channels.CHTTPS.Listen, true
	case "channels.c_https.fail_strategy":
		return cfg.Channels.CHTTPS.FailStrategy, true
	case "channels.c_https.max_body_bytes":
		return cfg.Channels.CHTTPS.MaxBodyBytes, true
	case "channels.c_https.mitm_enabled":
		return cfg.Channels.CHTTPS.MITMEnabled, true
	case "channels.c_https.upstream_insecure_skip_verify":
		return cfg.Channels.CHTTPS.UpstreamInsecureSkipVerify, true
	case "channels.c_https.allowlist":
		return append([]string(nil), cfg.Channels.CHTTPS.Allowlist...), true
	case "channels.c_https.allowlist_yaml":
		return cfg.Channels.CHTTPS.AllowlistYAML, true
	case "channels.c_https.ca_cert_path":
		return cfg.Channels.CHTTPS.CACertPath, true
	case "channels.c_https.ca_key_path":
		return cfg.Channels.CHTTPS.CAKeyPath, true
	case "channels.c_https.leaf_ttl_seconds":
		return cfg.Channels.CHTTPS.LeafTTLSeconds, true
	case "host_guard.enabled":
		return cfg.HostGuard.Enabled, true
	case "host_guard.listen":
		return cfg.HostGuard.Listen, true
	case "host_guard.mode":
		return cfg.HostGuard.Mode, true
	case "host_guard.tier":
		return cfg.HostGuard.Tier, true
	case "host_guard.probe_backend":
		return cfg.HostGuard.ProbeBackend, true
	case "host_guard.poll_interval_seconds":
		return cfg.HostGuard.PollIntervalSeconds, true
	case "host_guard.fail_strategy":
		return cfg.HostGuard.FailStrategy, true
	default:
		return nil, false
	}
}

func classifyDashboardSettingsChanges(changed []string, outcome runtimeReloadOutcome) (applied, restart, unchanged []string) {
	for _, key := range changed {
		oldValue, okOld := dashboardSettingValue(outcome.Old, key)
		newValue, okNew := dashboardSettingValue(outcome.New, key)
		effectiveValue, okEffective := dashboardSettingValue(outcome.Effective, key)
		if !okOld || !okNew || !okEffective {
			unchanged = append(unchanged, key)
			continue
		}
		if !reflect.DeepEqual(oldValue, effectiveValue) {
			applied = append(applied, key)
			continue
		}
		if !reflect.DeepEqual(oldValue, newValue) {
			restart = append(restart, key)
			continue
		}
		unchanged = append(unchanged, key)
	}
	sort.Strings(applied)
	sort.Strings(restart)
	sort.Strings(unchanged)
	return applied, restart, unchanged
}

func reloadRuntimeConfigFromPath(
	source string,
	absConfigPath string,
	runtimeStore *runtimeconfig.Store,
	state *runtimeState,
	dash *dashboard.Server,
	costEngine *cost.Engine,
	semanticEngine *semantic.Engine,
	sseEngine *sse.Engine,
	hostStatus *hostGuardStatusTracker,
	channelStatus *channelStatusTracker,
) (runtimeReloadOutcome, error) {
	oldCfg := state.Config()
	newCfg, generated, err := loadConfigWithRuntimeOverlay(absConfigPath, oldCfg.Console.AccessToken, runtimeStore)
	if err != nil {
		return runtimeReloadOutcome{}, err
	}
	effectiveCfg, ignored := applyHotReloadWhitelist(oldCfg, newCfg)

	newPolicy, policySource, err := newPolicyEngineWithStore(effectiveCfg, runtimeStore)
	if err != nil {
		return runtimeReloadOutcome{}, err
	}
	transparentSnapshot := defaultTransparentInterceptionSnapshot()
	if runtimeStore != nil {
		if snapshot, ok, loadErr := loadTransparentInterceptionSnapshot(runtimeStore); loadErr != nil {
			return runtimeReloadOutcome{}, loadErr
		} else if ok {
			transparentSnapshot = snapshot
		}
	}
	state.Update(effectiveCfg, newPolicy)
	state.SetTransparentInterceptionSnapshot(transparentSnapshot)
	if costEngine != nil {
		costEngine.UpdateConfig(toCostConfig(effectiveCfg.Cost))
		rates, _, rateErr := pricing.LoadRates(effectiveCfg.Pricing.File, effectiveCfg.PricingMaxStale(), pricing.ModelRate{
			InputPer1KUSD:  effectiveCfg.Cost.DefaultInputPer1K,
			OutputPer1KUSD: effectiveCfg.Cost.DefaultOutputPer1K,
		})
		if rateErr == nil {
			costEngine.UpdateRates(rates)
		}
	}
	if semanticEngine != nil {
		semanticEngine.UpdateConfig(toSemanticConfig(effectiveCfg.Semantic))
	}
	if sseEngine != nil {
		sseEngine.UpdateConfig(toSSEConfig(effectiveCfg.SSE))
	}
	supported := hostguard.IsSupportedRuntime()
	privileged := hostguard.IsPrivilegedRuntime()
	if hostStatus != nil {
		hostStatus.ApplyRuntimeConfig(effectiveCfg.HostGuard, supported, privileged, runtime.GOOS)
	}
	if channelStatus != nil {
		channelStatus.ApplyConfig(effectiveCfg, supported)
	}
	if dash != nil {
		dash.SetAccessToken(effectiveCfg.Console.AccessToken)
	}

	ulog.Info("config_reloaded_runtime",
		"source", source,
		"policy_file", effectiveCfg.PolicyFile,
		"policy_source", policySource,
		"ignored_count", len(ignored),
	)
	return runtimeReloadOutcome{
		Old:               oldCfg,
		New:               newCfg,
		Effective:         effectiveCfg,
		PolicyVersionPath: policySource,
		Ignored:           ignored,
		Generated:         generated,
	}, nil
}

// applyHotReloadWhitelist restricts runtime changes to a known-safe subset.
// Dynamic fields:
// - mode / fail_strategy
// - approval.timeout_seconds
// - console.access_token / console.auto_generate_token
// - cost.enabled / task_budget_usd / terminate_on_exceed / default rates
// - semantic.enabled / semantic window + thresholds / llm scoring parameters
// - sse.* analyzer config
// - channel runtime toggles (enabled/fail_strategy, c_https.mitm_enabled)
// - host_guard runtime toggles (enabled/mode/tier/fail_strategy)
// Static-only (restart required): policy_file, protocol, pricing remote sync parameters, listen/body/cert paths.
func applyHotReloadWhitelist(oldCfg, newCfg config.Config) (config.Config, []string) {
	merged := oldCfg
	ignored := make([]string, 0, 8)

	merged.Mode = newCfg.Mode
	merged.FailStrategy = newCfg.FailStrategy
	merged.Approval = newCfg.Approval
	merged.Console.AccessToken = newCfg.Console.AccessToken
	merged.Console.AutoGenerateToken = newCfg.Console.AutoGenerateToken
	merged.Cost = newCfg.Cost
	merged.Semantic.Enabled = newCfg.Semantic.Enabled
	merged.Semantic.QueueSize = newCfg.Semantic.QueueSize
	merged.Semantic.Workers = newCfg.Semantic.Workers
	merged.Semantic.WindowSeconds = newCfg.Semantic.WindowSeconds
	merged.Semantic.RiskThreshold = newCfg.Semantic.RiskThreshold
	merged.Semantic.RiskyBurst = newCfg.Semantic.RiskyBurst
	merged.Semantic.LLMEnabled = newCfg.Semantic.LLMEnabled
	merged.Semantic.LLMEndpoint = newCfg.Semantic.LLMEndpoint
	merged.Semantic.LLMModel = newCfg.Semantic.LLMModel
	merged.Semantic.LLMAPIKey = newCfg.Semantic.LLMAPIKey
	merged.Semantic.LLMTimeoutMS = newCfg.Semantic.LLMTimeoutMS
	merged.Semantic.LLMMinHeuristicScore = newCfg.Semantic.LLMMinHeuristicScore
	merged.Semantic.LLMScoreWeight = newCfg.Semantic.LLMScoreWeight
	merged.SSE = newCfg.SSE
	merged.Channels.LIPC.Enabled = newCfg.Channels.LIPC.Enabled
	merged.Channels.LIPC.FailStrategy = newCfg.Channels.LIPC.FailStrategy
	merged.Channels.LHTTP.Enabled = newCfg.Channels.LHTTP.Enabled
	merged.Channels.LHTTP.FailStrategy = newCfg.Channels.LHTTP.FailStrategy
	merged.Channels.SingleEntry.Enabled = newCfg.Channels.SingleEntry.Enabled
	merged.Channels.SingleEntry.MaxBodyBytes = newCfg.Channels.SingleEntry.MaxBodyBytes
	if merged.Channels.SingleEntry.ProtocolRoutes == nil {
		merged.Channels.SingleEntry.ProtocolRoutes = map[string]string{}
	}
	for _, key := range []string{"openai_compatible", "claude_code", "default"} {
		merged.Channels.SingleEntry.ProtocolRoutes[key] = strings.TrimSpace(newCfg.Channels.SingleEntry.ProtocolRoutes[key])
	}
	merged.Channels.SingleEntry.ProviderAliases = cloneStringMap(newCfg.Channels.SingleEntry.ProviderAliases)
	merged.Channels.SingleEntry.ModelAliases = cloneStringMap(newCfg.Channels.SingleEntry.ModelAliases)
	merged.Channels.CHTTPS.Enabled = newCfg.Channels.CHTTPS.Enabled
	merged.Channels.CHTTPS.FailStrategy = newCfg.Channels.CHTTPS.FailStrategy
	merged.Channels.CHTTPS.MITMEnabled = newCfg.Channels.CHTTPS.MITMEnabled
	merged.HostGuard.Enabled = newCfg.HostGuard.Enabled
	merged.HostGuard.Mode = newCfg.HostGuard.Mode
	merged.HostGuard.Tier = newCfg.HostGuard.Tier
	merged.HostGuard.FailStrategy = newCfg.HostGuard.FailStrategy

	if oldCfg.Console.Listen != newCfg.Console.Listen {
		ignored = append(ignored, "console.listen")
	}
	if oldCfg.Audit.SQLitePath != newCfg.Audit.SQLitePath {
		ignored = append(ignored, "audit.sqlite_path")
	}
	if oldCfg.Audit.Buffer != newCfg.Audit.Buffer {
		ignored = append(ignored, "audit.buffer")
	}
	if oldCfg.Audit.RetentionDays != newCfg.Audit.RetentionDays {
		ignored = append(ignored, "audit.retention_days")
	}
	if oldCfg.Audit.MaxSizeGB != newCfg.Audit.MaxSizeGB {
		ignored = append(ignored, "audit.max_size_gb")
	}
	if oldCfg.Sessions.WindowSeconds != newCfg.Sessions.WindowSeconds {
		ignored = append(ignored, "sessions.window_seconds")
	}
	if oldCfg.Sessions.MaxSessions != newCfg.Sessions.MaxSessions {
		ignored = append(ignored, "sessions.max_sessions")
	}
	if oldCfg.Sessions.SessionTTLMin != newCfg.Sessions.SessionTTLMin {
		ignored = append(ignored, "sessions.session_ttl_min")
	}
	if oldCfg.Sessions.MaxEventsWindow != newCfg.Sessions.MaxEventsWindow {
		ignored = append(ignored, "sessions.max_events_window")
	}
	if oldCfg.Pricing.File != newCfg.Pricing.File {
		ignored = append(ignored, "pricing.file")
	}
	if oldCfg.Pricing.MaxStaleDays != newCfg.Pricing.MaxStaleDays {
		ignored = append(ignored, "pricing.max_stale_days")
	}
	if oldCfg.Pricing.RemoteURL != newCfg.Pricing.RemoteURL {
		ignored = append(ignored, "pricing.remote_url")
	}
	if oldCfg.Pricing.RefreshSeconds != newCfg.Pricing.RefreshSeconds {
		ignored = append(ignored, "pricing.refresh_seconds")
	}
	if oldCfg.Pricing.RequestTimeoutSeconds != newCfg.Pricing.RequestTimeoutSeconds {
		ignored = append(ignored, "pricing.request_timeout_seconds")
	}
	if oldCfg.Pricing.SignatureHeader != newCfg.Pricing.SignatureHeader {
		ignored = append(ignored, "pricing.signature_header")
	}
	if oldCfg.Pricing.SignatureHMACKey != newCfg.Pricing.SignatureHMACKey {
		ignored = append(ignored, "pricing.signature_hmac_key")
	}
	if oldCfg.Protocol != newCfg.Protocol {
		ignored = append(ignored, "protocol")
	}
	if oldCfg.PolicyFile != newCfg.PolicyFile {
		ignored = append(ignored, "policy_file")
	}
	if oldCfg.Channels.LHTTP.Listen != newCfg.Channels.LHTTP.Listen {
		ignored = append(ignored, "channels.l_http.listen")
	}
	if oldCfg.Channels.LHTTP.MaxBodyBytes != newCfg.Channels.LHTTP.MaxBodyBytes {
		ignored = append(ignored, "channels.l_http.max_body_bytes")
	}
	if oldCfg.Channels.CHTTPS.Listen != newCfg.Channels.CHTTPS.Listen {
		ignored = append(ignored, "channels.c_https.listen")
	}
	if oldCfg.Channels.CHTTPS.MaxBodyBytes != newCfg.Channels.CHTTPS.MaxBodyBytes {
		ignored = append(ignored, "channels.c_https.max_body_bytes")
	}
	if oldCfg.Channels.CHTTPS.UpstreamInsecureSkipVerify != newCfg.Channels.CHTTPS.UpstreamInsecureSkipVerify {
		ignored = append(ignored, "channels.c_https.upstream_insecure_skip_verify")
	}
	if oldCfg.Channels.CHTTPS.AllowlistYAML != newCfg.Channels.CHTTPS.AllowlistYAML || !stringSliceEqual(oldCfg.Channels.CHTTPS.Allowlist, newCfg.Channels.CHTTPS.Allowlist) {
		ignored = append(ignored, "channels.c_https.allowlist")
	}
	if oldCfg.Channels.CHTTPS.CACertPath != newCfg.Channels.CHTTPS.CACertPath {
		ignored = append(ignored, "channels.c_https.ca_cert_path")
	}
	if oldCfg.Channels.CHTTPS.CAKeyPath != newCfg.Channels.CHTTPS.CAKeyPath {
		ignored = append(ignored, "channels.c_https.ca_key_path")
	}
	if oldCfg.Channels.CHTTPS.LeafTTLSeconds != newCfg.Channels.CHTTPS.LeafTTLSeconds {
		ignored = append(ignored, "channels.c_https.leaf_ttl_seconds")
	}
	if oldCfg.HostGuard.Listen != newCfg.HostGuard.Listen {
		ignored = append(ignored, "host_guard.listen")
	}
	if oldCfg.HostGuard.ProbeBackend != newCfg.HostGuard.ProbeBackend {
		ignored = append(ignored, "host_guard.probe_backend")
	}
	if oldCfg.HostGuard.PollIntervalSeconds != newCfg.HostGuard.PollIntervalSeconds {
		ignored = append(ignored, "host_guard.poll_interval_seconds")
	}
	return merged, ignored
}

func stringSliceEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func cloneStringMap(src map[string]string) map[string]string {
	if len(src) == 0 {
		return map[string]string{}
	}
	out := make(map[string]string, len(src))
	for k, v := range src {
		key := strings.TrimSpace(k)
		if key == "" {
			continue
		}
		out[key] = strings.TrimSpace(v)
	}
	return out
}

func forwardClientToChild(
	ctx context.Context,
	state *runtimeState,
	ss *session.Store,
	metric *metrics.Engine,
	auditLogger *audit.Logger,
	approvals approval.RuntimeStore,
	costEngine *cost.Engine,
	semanticEngine *semantic.Engine,
	adapterRegistry *channel.Registry,
	terminateChild func(),
	approvalCache *approval.Cache,
	repoRoot string,
	requestSessionMap *sync.Map,
	wireCodec codec.Codec,
	clientWriter *frameWriter,
	childIn io.WriteCloser,
	in io.Reader,
	channelStatus *channelStatusTracker,
) error {
	reader := bufio.NewReader(in)
	childWriter := bufio.NewWriter(childIn)
	defer func() {
		_ = childWriter.Flush()
		_ = childIn.Close()
	}()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		payload, err := wireCodec.ReadPayload(reader)
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			channelStatus.SetLastError(model.ChannelLIPC, err.Error())
			return err
		}

		cfg, pe := state.Snapshot()
		if !state.ChannelEnabled(model.ChannelLIPC) {
			if err := wireCodec.WritePayload(childWriter, payload); err != nil {
				channelStatus.SetLastError(model.ChannelLIPC, err.Error())
				return err
			}
			if err := childWriter.Flush(); err != nil {
				channelStatus.SetLastError(model.ChannelLIPC, err.Error())
				return err
			}
			channelStatus.MarkEvent(model.ChannelLIPC, time.Now())
			channelStatus.ClearLastError(model.ChannelLIPC)
			continue
		}

		inReq, err := parseInboundRequest(cfg.Protocol, payload)
		if err != nil {
			if cfg.ChannelFailStrategy(model.ChannelLIPC) == model.FailClosed {
				channelStatus.SetLastError(model.ChannelLIPC, err.Error())
				return fmt.Errorf("decode request payload: %w", err)
			}
			if err := wireCodec.WritePayload(childWriter, payload); err != nil {
				channelStatus.SetLastError(model.ChannelLIPC, err.Error())
				return err
			}
			if err := childWriter.Flush(); err != nil {
				channelStatus.SetLastError(model.ChannelLIPC, err.Error())
				return err
			}
			channelStatus.MarkEvent(model.ChannelLIPC, time.Now())
			channelStatus.ClearLastError(model.ChannelLIPC)
			continue
		}
		if inReq == nil || inReq.Call == nil {
			if err := wireCodec.WritePayload(childWriter, payload); err != nil {
				channelStatus.SetLastError(model.ChannelLIPC, err.Error())
				return err
			}
			if err := childWriter.Flush(); err != nil {
				channelStatus.SetLastError(model.ChannelLIPC, err.Error())
				return err
			}
			channelStatus.MarkEvent(model.ChannelLIPC, time.Now())
			channelStatus.ClearLastError(model.ChannelLIPC)
			continue
		}

		call := inReq.Call
		if call.Channel == "" {
			call.Channel = model.ChannelLIPC
		}
		if call.Direction == "" {
			call.Direction = model.DirectionRequest
		}
		if subject, identity := state.EnterpriseIdentity(); subject != "" || len(identity) > 0 {
			call.Subject = subject
			call.Identity = identity
		}
		ensureRepoIdentity(call, repoRoot)
		call.RiskSignature = risk.BuildRiskSignature(call, "")
		if adapterRegistry != nil {
			nreq, normalizeErr := adapterRegistry.Normalize(call)
			if normalizeErr != nil {
				if cfg.ChannelFailStrategy(call.Channel) == model.FailClosed {
					return fmt.Errorf("normalize request: %w", normalizeErr)
				}
				ulog.Warn("channel_normalize_failed",
					"request_id", call.RequestID,
					"session_id", call.SessionID,
					"channel", call.Channel,
					"error", normalizeErr.Error(),
				)
			} else {
				call.Channel = nreq.Channel
				call.Direction = nreq.Direction
				call.Resource = nreq.Resource
				if nreq.RiskSignature != "" {
					call.RiskSignature = nreq.RiskSignature
				}
			}
		}
		sensitive := sensitivePattern.Match(payload)
		sctx := ss.Record(call.SessionID, call.ToolName, call.Resource, sensitive, time.Now())
		if requestSessionMap != nil && call.RequestID != "" {
			requestSessionMap.Store(call.RequestID, call.SessionID)
		}

		metric.ObserveChannelCall(call.Channel)
		observationMode := strings.EqualFold(cfg.Mode, "observation")

		denyCurrent := func(reason string, latency time.Duration) error {
			channelStatus.MarkEvent(model.ChannelLIPC, time.Now())
			channelStatus.ClearLastError(model.ChannelLIPC)
			metric.ObserveChannelDenied(call.Channel)
			auditLogger.Log(auditEventFromCall(cfg, call, model.Deny, reason, latency))
			ulog.Warn("tool_call_denied",
				"request_id", call.RequestID,
				"session_id", call.SessionID,
				"tool_name", call.ToolName,
				"decision", model.Deny,
				"reason", reason,
				"latency_ms", latency.Milliseconds(),
			)
			if !inReq.HasResponse {
				return nil
			}
			respProtocol := strings.TrimSpace(inReq.Protocol)
			if respProtocol == "" {
				respProtocol = cfg.Protocol
			}
			if err := clientWriter.Write(denyPayload(respProtocol, inReq.ResponseID, reason)); err != nil {
				channelStatus.SetLastError(model.ChannelLIPC, err.Error())
				return err
			}
			return nil
		}

		forwardAllowed := func(allowReason string, latency time.Duration) error {
			if costEngine != nil {
				costResult := costEngine.Observe(call)
				if costResult.OverBudget && !observationMode {
					if cfg.EnterpriseEnabled() {
						state.SetInterceptMode(true, "BUDGET_HARD_THRESHOLD", time.Now(), time.Time{})
						if deny, reason, action, target := interceptOnlyDecision(call); deny {
							return denyCurrent(fmt.Sprintf("%s:%s:%s", reason, action, target), latency)
						}
						allowReason = "INTERCEPT_ONLY_ALLOW"
					} else {
						reason := "COST_BUDGET_EXCEEDED"
						if cfg.Cost.TerminateOnExceed && terminateChild != nil {
							reason = "COST_BUDGET_EXCEEDED_TERMINATED"
							go terminateChild()
						}
						return denyCurrent(reason, latency)
					}
				}
			}
			if semanticEngine != nil {
				semanticEngine.Submit(call, sctx)
			}

			auditLogger.Log(auditEventFromCall(cfg, call, model.Allow, allowReason, latency))
			ulog.Info("tool_call_allowed",
				"request_id", call.RequestID,
				"session_id", call.SessionID,
				"tool_name", call.ToolName,
				"decision", model.Allow,
				"reason", allowReason,
				"latency_ms", latency.Milliseconds(),
			)
			if err := wireCodec.WritePayload(childWriter, payload); err != nil {
				channelStatus.SetLastError(model.ChannelLIPC, err.Error())
				return err
			}
			if err := childWriter.Flush(); err != nil {
				channelStatus.SetLastError(model.ChannelLIPC, err.Error())
				return err
			}
			channelStatus.MarkEvent(model.ChannelLIPC, time.Now())
			channelStatus.ClearLastError(model.ChannelLIPC)
			return nil
		}

		if !observationMode {
			if guard := state.PreflightCircuit(); guard != nil && shouldRunPreflight(call) {
				now := time.Now()
				circuitState := guard.OnTick(now)
				if circuitState.Escalated {
					if err := denyCurrent("PREFLIGHT_CIRCUIT_FAIL_CLOSED", 0); err != nil {
						return err
					}
					continue
				}
				scanCtx, cancelScan := context.WithTimeout(ctx, 2*time.Second)
				scanErr := runPreflightScanner(scanCtx, call)
				cancelScan()
				if scanErr != nil {
					if errors.Is(scanErr, context.DeadlineExceeded) || errors.Is(scanErr, context.Canceled) {
						timeoutState := guard.OnTimeout(now)
						if timeoutState.EscalatedNow && auditLogger != nil {
							auditLogger.Log(auditEventFromCall(cfg, call, model.Deny, "PREFLIGHT_CIRCUIT_ESCALATED", 0))
						}
						if timeoutState.Escalated {
							if err := denyCurrent("PREFLIGHT_TIMEOUT_FAIL_CLOSED", 0); err != nil {
								return err
							}
							continue
						}
						if auditLogger != nil {
							auditLogger.Log(auditEventFromCall(cfg, call, model.Allow, "PREFLIGHT_TIMEOUT_FAIL_OPEN", 0))
						}
					} else {
						guard.OnSuccess(now)
						if err := denyCurrent("PREFLIGHT_BLOCKED", 0); err != nil {
							return err
						}
						continue
					}
				} else {
					guard.OnSuccess(now)
				}
			}

			if enabled, modeReason, _ := state.InterceptMode(time.Now()); enabled {
				if deny, reason, action, target := interceptOnlyDecision(call); deny {
					if err := denyCurrent(fmt.Sprintf("%s:%s:%s:%s", reason, action, target, strings.TrimSpace(modeReason)), 0); err != nil {
						return err
					}
					continue
				}
			}
			if semanticEngine != nil {
				if blocked, reason := semanticEngine.IsBlocked(call.SessionID); blocked {
					if reason == "" {
						reason = "SEMANTIC_DRIFT_BLOCKED"
					}
					if err := denyCurrent("SEMANTIC_DRIFT_BLOCKED: "+reason, 0); err != nil {
						return err
					}
					continue
				}
			}
			if costEngine != nil {
				if blocked, _ := costEngine.IsBlocked(call.SessionID); blocked {
					if cfg.EnterpriseEnabled() {
						state.SetInterceptMode(true, "BUDGET_HARD_THRESHOLD", time.Now(), time.Time{})
					} else {
						if err := denyCurrent("COST_BUDGET_EXCEEDED", 0); err != nil {
							return err
						}
						continue
					}
				}
			}
		}

		start := time.Now()
		decision, reason, evalErr := model.Deny, "SEC-POLICY-000", error(nil)
		if pe == nil {
			evalErr = errors.New("nil policy engine")
		} else {
			decision, reason, evalErr = pe.Evaluate(ctx, call, sctx)
		}
		latency := time.Since(start)

		if evalErr != nil {
			if cfg.ChannelFailStrategy(call.Channel) == model.FailOpen {
				decision = model.Allow
				reason = "SEC-FAIL-OPEN"
			} else {
				decision = model.Deny
				reason = "SEC-FAIL-CLOSED"
			}
		}

		if observationMode {
			if costEngine != nil {
				_ = costEngine.Observe(call)
			}
			if semanticEngine != nil {
				semanticEngine.Submit(call, sctx)
			}
			auditLogger.Log(auditEventFromCall(cfg, call, decision, "OBSERVE:"+reason, latency))
			ulog.Info("tool_call_observed",
				"request_id", call.RequestID,
				"session_id", call.SessionID,
				"tool_name", call.ToolName,
				"decision", decision,
				"reason", reason,
				"latency_ms", latency.Milliseconds(),
			)
			if err := wireCodec.WritePayload(childWriter, payload); err != nil {
				channelStatus.SetLastError(model.ChannelLIPC, err.Error())
				return err
			}
			if err := childWriter.Flush(); err != nil {
				channelStatus.SetLastError(model.ChannelLIPC, err.Error())
				return err
			}
			channelStatus.MarkEvent(model.ChannelLIPC, time.Now())
			channelStatus.ClearLastError(model.ChannelLIPC)
			continue
		}

		if decision == model.Allow {
			if err := forwardAllowed(reason, latency); err != nil {
				return err
			}
			continue
		}

		if decision == model.Approve {
			cacheKey := ""
			if approvalCache != nil {
				targetClass := approval.TargetClass(call)
				cacheKey = approval.BuildRiskCacheKey(repoRoot, call.ToolName, targetClass, call.RiskSignature)
				if approvalCache.Allow(call.SessionID, cacheKey, time.Now()) {
					if err := forwardAllowed("HITL_CACHE_HIT", latency); err != nil {
						return err
					}
					continue
				}
			}
			pending, err := approvals.Create(call, reason, cfg.ApprovalTimeout())
			if err != nil {
				decision = model.Deny
				reason = "SEC-HITL-ERR"
			} else {
				notifyApprovalWebhook(cfg, pending, call)
				metric.Observe(metrics.EventPendingInc)
				waitDecision, finalState, waitErr := approvals.Wait(pending.RequestID, cfg.ApprovalTimeout())
				metric.Observe(metrics.EventPendingDec)

				if waitErr == nil && waitDecision == model.Allow {
					metric.ObserveApprovalLatency(finalState.UpdatedAt.Sub(finalState.CreatedAt))
					if approvalCache != nil && cacheKey != "" {
						approvalCache.Grant(call.SessionID, cacheKey, finalState.UpdatedAt)
					}
					if err := forwardAllowed("HITL_APPROVED", latency); err != nil {
						return err
					}
					continue
				}

				decision = model.Deny
				switch {
				case errors.Is(waitErr, approval.ErrTimeout):
					reason = "HITL_TIMEOUT"
				case waitErr == nil:
					reason = "HITL_DENIED"
				default:
					reason = "HITL_ERROR"
				}
			}
		}
		if decision == model.Deny && approvalCache != nil && isR4Reason(reason) {
			approvalCache.RevokeSession(call.SessionID)
		}
		if err := denyCurrent(reason, latency); err != nil {
			return err
		}
	}
}

func forwardChildToClient(
	wireCodec codec.Codec,
	writer *frameWriter,
	out io.Reader,
	requestSessionMap *sync.Map,
	sseEngine *sse.Engine,
) error {
	reader := bufio.NewReader(out)
	for {
		payload, err := wireCodec.ReadPayload(reader)
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
		if sseEngine != nil && (bytes.Contains(payload, []byte("data:")) || bytes.Contains(payload, []byte("event:"))) {
			sessionID := "default"
			if reqID := extractResponseID(payload); reqID != "" && requestSessionMap != nil {
				if val, ok := requestSessionMap.Load(reqID); ok {
					if sid, ok := val.(string); ok && sid != "" {
						sessionID = sid
					}
				}
			}
			sseEngine.Feed(sessionID, payload)
			if bytes.Contains(bytes.ToLower(payload), []byte("[done]")) || bytes.Contains(bytes.ToLower(payload), []byte(`"finish_reason":"stop"`)) {
				sseEngine.FlushSession(sessionID)
			}
		}
		if err := writer.Write(payload); err != nil {
			return err
		}
	}
}

type frameWriter struct {
	mu    sync.Mutex
	w     *bufio.Writer
	codec codec.Codec
}

func newFrameWriter(w io.Writer, c codec.Codec) *frameWriter {
	return &frameWriter{
		w:     bufio.NewWriter(w),
		codec: c,
	}
}

func (w *frameWriter) Write(payload []byte) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := w.codec.WritePayload(w.w, payload); err != nil {
		return err
	}
	return w.w.Flush()
}

func isToolCallMethod(method string) bool {
	switch method {
	case "tools/call", "call_tool", "tool.call":
		return true
	default:
		return false
	}
}

type inboundRequest struct {
	Call        *model.ToolCall
	ResponseID  json.RawMessage
	HasResponse bool
	Protocol    string
}

func parseInboundRequest(protocol string, payload []byte) (*inboundRequest, error) {
	switch strings.ToLower(strings.TrimSpace(protocol)) {
	case "claude", "claude_code":
		return parseClaudeRequest(payload)
	case "auto", "mixed":
		openReq, openErr := parseOpenAICompatibleRequest(payload)
		if openErr == nil && openReq != nil {
			return openReq, nil
		}
		claudeReq, claudeErr := parseClaudeRequest(payload)
		if claudeErr == nil && claudeReq != nil {
			return claudeReq, nil
		}
		if openErr != nil && claudeErr != nil {
			return nil, openErr
		}
		return nil, nil
	default:
		return parseOpenAICompatibleRequest(payload)
	}
}

func parseOpenAICompatibleRequest(payload []byte) (*inboundRequest, error) {
	var env model.RPCEnvelope
	if err := json.Unmarshal(payload, &env); err != nil {
		return nil, err
	}
	if !isToolCallMethod(env.Method) {
		return nil, nil
	}
	call := buildToolCall(env)
	return &inboundRequest{
		Call:        call,
		ResponseID:  env.ID,
		HasResponse: len(env.ID) > 0,
		Protocol:    "openai_compatible",
	}, nil
}

func parseClaudeRequest(payload []byte) (*inboundRequest, error) {
	var root map[string]any
	if err := json.Unmarshal(payload, &root); err != nil {
		return nil, err
	}

	toolObj, ok := findClaudeToolUse(root)
	if !ok {
		return nil, nil
	}

	toolName := pickMapString(toolObj, "name", "tool_name", "toolName")
	if toolName == "" {
		return nil, nil
	}

	requestID := pickMapString(root, "id", "request_id", "requestId")
	if requestID == "" {
		requestID = pickMapString(toolObj, "id", "tool_use_id", "toolUseId")
	}
	sessionID := pickMapString(root, "session_id", "sessionId", "session")
	if sessionID == "" {
		sessionID = requestID
	}
	if sessionID == "" {
		sessionID = "default"
	}

	args := pickAnyRaw(toolObj, "input", "arguments", "params")
	respID := pickRawID(requestID)

	return &inboundRequest{
		Call: &model.ToolCall{
			RequestID: requestID,
			SessionID: sessionID,
			Method:    "claude_code/tool_use",
			ToolName:  toolName,
			Resource:  toolName,
			Params:    json.RawMessage(payload),
			Arguments: args,
			Received:  time.Now(),
			Channel:   model.ChannelLIPC,
			Direction: model.DirectionRequest,
		},
		ResponseID:  respID,
		HasResponse: len(respID) > 0,
		Protocol:    "claude_code",
	}, nil
}

func findClaudeToolUse(v any) (map[string]any, bool) {
	switch x := v.(type) {
	case map[string]any:
		t, _ := x["type"].(string)
		if (strings.EqualFold(t, "tool_use") || strings.EqualFold(t, "tool_call")) && pickMapString(x, "name", "tool_name", "toolName") != "" {
			return x, true
		}
		if nested, ok := x["tool_use"].(map[string]any); ok {
			return nested, true
		}
		for _, child := range x {
			if obj, ok := findClaudeToolUse(child); ok {
				return obj, true
			}
		}
	case []any:
		for _, child := range x {
			if obj, ok := findClaudeToolUse(child); ok {
				return obj, true
			}
		}
	}
	return nil, false
}

func initClusterCoordination(ctx context.Context, cfg config.Config) (clusterstate.Coordinator, func(), clusterstate.CoordinationProfile, error) {
	opts := clusterstate.CoordinationOptions{
		RedisURL:       cfg.CoordinationRedisURL(),
		Prefix:         cfg.CoordinationPrefix(),
		DefaultLockTTL: cfg.CoordinationLockTTL(),
	}
	switch cfg.CoordinationDriver() {
	case "memory":
		coordinator := clusterstate.NewMemoryCoordinator(opts)
		return coordinator, func() { _ = coordinator.Close() }, clusterstate.CoordinationProfileFor(coordinator, opts), nil
	case "redis":
		coordinator, err := clusterstate.NewRedisCoordinator(ctx, opts)
		if err != nil {
			return nil, func() {}, clusterstate.CoordinationProfileFor(nil, opts), err
		}
		return coordinator, func() { _ = coordinator.Close() }, clusterstate.CoordinationProfileFor(coordinator, opts), nil
	default:
		return nil, func() {}, clusterstate.CoordinationProfileFor(nil, opts), fmt.Errorf("unsupported coordination driver %q", cfg.CoordinationDriver())
	}
}

func initSharedStateStores(cfg config.Config, rates pricing.Rates) (*clusterstate.Stores, func(), error) {
	opts := clusterstate.SQLRuntimeOptions{
		AnalyticsConfig:      toCostConfig(cfg.Cost),
		AnalyticsRates:       rates,
		ApprovalPollInterval: 200 * time.Millisecond,
	}
	switch cfg.SharedStateDriver() {
	case "sqlite":
		db, err := clusterstate.OpenSQLiteDB(cfg.SharedStateSQLitePath())
		if err != nil {
			return nil, func() {}, err
		}
		stores, err := clusterstate.NewSQLiteStores(db, opts)
		if err != nil {
			_ = db.Close()
			return nil, func() {}, err
		}
		return stores, func() { _ = db.Close() }, nil
	case "postgres":
		db, err := clusterstate.OpenPostgresDB(cfg.SharedStatePostgresDSN())
		if err != nil {
			return nil, func() {}, err
		}
		stores, err := clusterstate.NewPostgresStores(db, clusterstate.PostgresStoreOptions{
			AnalyticsConfig:      toCostConfig(cfg.Cost),
			AnalyticsRates:       rates,
			ApprovalPollInterval: 200 * time.Millisecond,
		})
		if err != nil {
			_ = db.Close()
			return nil, func() {}, err
		}
		return stores, func() { _ = db.Close() }, nil
	default:
		return nil, func() {}, fmt.Errorf("unsupported shared-state driver %q", cfg.SharedStateDriver())
	}
}

func toCostConfig(cfg config.CostConfig) cost.Config {
	return cost.Config{
		Enabled:            cfg.Enabled,
		TaskBudgetUSD:      cfg.TaskBudgetUSD,
		TerminateOnExceed:  cfg.TerminateOnExceed,
		DefaultInputPer1K:  cfg.DefaultInputPer1K,
		DefaultOutputPer1K: cfg.DefaultOutputPer1K,
	}
}

func toSemanticConfig(cfg config.SemanticConfig) semantic.Config {
	return semantic.Config{
		Enabled:              cfg.Enabled,
		WindowSeconds:        cfg.WindowSeconds,
		RiskThreshold:        cfg.RiskThreshold,
		RiskyBurst:           cfg.RiskyBurst,
		LLMEnabled:           cfg.LLMEnabled,
		LLMEndpoint:          cfg.LLMEndpoint,
		LLMModel:             cfg.LLMModel,
		LLMAPIKey:            cfg.LLMAPIKey,
		LLMTimeoutMS:         cfg.LLMTimeoutMS,
		LLMMinHeuristicScore: cfg.LLMMinHeuristicScore,
		LLMScoreWeight:       cfg.LLMScoreWeight,
	}
}

func toSSEConfig(cfg config.SSEConfig) sse.Config {
	return sse.Config{
		Enabled:         cfg.Enabled,
		ThresholdBytes:  cfg.ThresholdBytes,
		MaxBufferBytes:  cfg.MaxBufferBytes,
		QueueSize:       cfg.QueueSize,
		Workers:         cfg.Workers,
		AnalyzerTimeout: time.Duration(cfg.AnalyzerTimeoutMS) * time.Millisecond,
		FailStrategy:    cfg.FailStrategy,
	}
}

func defaultSSERules() []sse.RuleConfig {
	return []sse.RuleConfig{
		{
			ID:              "SSE_DENY_EXPLOIT",
			Action:          sse.ActionDeny,
			Pattern:         `(?i)(curl|wget).*\|.*(sh|bash|python|node)`,
			SignalDimension: "A",
		},
		{
			ID:              "SSE_ALERT_UNSAFE_PERM",
			Action:          sse.ActionAlert,
			Pattern:         `(?i)\bchmod\s+777\b`,
			SignalDimension: "A",
		},
	}
}

func buildToolCall(env model.RPCEnvelope) *model.ToolCall {
	var params map[string]json.RawMessage
	_ = json.Unmarshal(env.Params, &params)

	requestID := normalizeID(env.ID)
	sessionID := pickString(params, "session_id", "sessionId", "session")
	if sessionID == "" {
		sessionID = requestID
	}
	toolName := pickString(params, "name", "tool_name", "toolName")
	args := pickRaw(params, "arguments", "input", "params")

	return &model.ToolCall{
		RequestID: requestID,
		SessionID: sessionID,
		Method:    env.Method,
		ToolName:  toolName,
		Resource:  toolName,
		Params:    env.Params,
		Arguments: args,
		Received:  time.Now(),
		Channel:   model.ChannelLIPC,
		Direction: model.DirectionRequest,
	}
}

func pickMapString(data map[string]any, keys ...string) string {
	for _, key := range keys {
		v, ok := data[key]
		if !ok {
			continue
		}
		switch val := v.(type) {
		case string:
			out := strings.TrimSpace(val)
			if out != "" {
				return out
			}
		case json.Number:
			return val.String()
		case float64:
			return strings.TrimSpace(fmt.Sprintf("%.0f", val))
		}
	}
	return ""
}

func pickAnyRaw(data map[string]any, keys ...string) json.RawMessage {
	for _, key := range keys {
		v, ok := data[key]
		if !ok {
			continue
		}
		raw, err := json.Marshal(v)
		if err == nil {
			return raw
		}
	}
	return nil
}

func pickRawID(id string) json.RawMessage {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil
	}
	raw, err := json.Marshal(id)
	if err != nil {
		return nil
	}
	return raw
}

func pickString(params map[string]json.RawMessage, keys ...string) string {
	for _, key := range keys {
		raw, ok := params[key]
		if !ok {
			continue
		}
		var v string
		if err := json.Unmarshal(raw, &v); err == nil {
			return v
		}
	}
	return ""
}

func pickRaw(params map[string]json.RawMessage, keys ...string) json.RawMessage {
	for _, key := range keys {
		raw, ok := params[key]
		if ok {
			return raw
		}
	}
	return nil
}

func normalizeID(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return s
	}
	return string(raw)
}

func extractResponseID(payload []byte) string {
	var env struct {
		ID json.RawMessage `json:"id"`
	}
	if err := json.Unmarshal(payload, &env); err != nil {
		return ""
	}
	return normalizeID(env.ID)
}

func isR4Reason(reason string) bool {
	reason = strings.TrimSpace(strings.ToUpper(reason))
	return strings.HasPrefix(reason, "SEC-P0-") || strings.HasPrefix(reason, "SEC-TRIAD-R4")
}

func denyPayload(protocol string, id json.RawMessage, reason string) []byte {
	if len(id) == 0 {
		return nil
	}
	if strings.EqualFold(protocol, "claude") || strings.EqualFold(protocol, "claude_code") {
		resp := map[string]any{
			"type": "error",
			"id":   normalizeID(id),
			"error": map[string]any{
				"code":    "indie_blocked",
				"message": "indie blocked tool call: " + reason,
			},
		}
		raw, _ := json.Marshal(resp)
		return raw
	}
	resp := model.RPCEnvelope{
		JSONRPC: "2.0",
		ID:      id,
		Error: &model.RPCError{
			Code:    -32001,
			Message: "indie blocked tool call: " + reason,
		},
	}
	raw, _ := json.Marshal(resp)
	return raw
}

package runner

import (
	"context"
	"errors"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"indie/internal/clusterstate"
	"indie/internal/config"
	"indie/internal/model"
	"indie/internal/ulog"
)

const defaultClusterHeartbeatInterval = 5 * time.Second

type clusterNodeRuntime struct {
	cfg                 config.Config
	nodes               clusterstate.NodeRegistry
	sharedProfile       clusterstate.Profile
	coordinationProfile clusterstate.CoordinationProfile
	heartbeatInterval   time.Duration

	cancelOnce sync.Once
	cancel     context.CancelFunc

	mu           sync.RWMutex
	registration clusterstate.NodeRegistration
}

func newClusterNodeRuntime(cfg config.Config, nodes clusterstate.NodeRegistry, sharedProfile clusterstate.Profile, coordinationProfile clusterstate.CoordinationProfile) *clusterNodeRuntime {
	if !cfg.IsClusteredDeployment() || nodes == nil {
		return nil
	}
	return &clusterNodeRuntime{
		cfg:                 cfg,
		nodes:               nodes,
		sharedProfile:       sharedProfile,
		coordinationProfile: coordinationProfile,
		heartbeatInterval:   defaultClusterHeartbeatInterval,
	}
}

func (r *clusterNodeRuntime) start(parent context.Context) error {
	if r == nil {
		return nil
	}
	now := time.Now().UTC()
	registered, err := r.nodes.Upsert(clusterNodeRegistration(r.cfg, r.sharedProfile, r.coordinationProfile, now))
	if err != nil {
		return err
	}
	r.setRegistration(registered)
	ctx, cancel := context.WithCancel(parent)
	r.cancel = cancel
	go r.heartbeatLoop(ctx)
	return nil
}

func (r *clusterNodeRuntime) MarkReady() error {
	return r.setState(clusterstate.NodeStateReady, time.Now().UTC())
}

func (r *clusterNodeRuntime) MarkDraining() error {
	return r.setState(clusterstate.NodeStateDraining, time.Now().UTC())
}

func (r *clusterNodeRuntime) Shutdown() error {
	if r == nil {
		return nil
	}
	r.cancelOnce.Do(func() {
		if r.cancel != nil {
			r.cancel()
		}
	})
	return r.setState(clusterstate.NodeStateExited, time.Now().UTC())
}

func (r *clusterNodeRuntime) ReadyStatus() (bool, string) {
	if r == nil {
		return true, config.DeploymentModeSingleNode
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	state := strings.TrimSpace(string(r.registration.State))
	if state == "" {
		state = string(clusterstate.NodeStateStarting)
	}
	return r.registration.Ready, state
}

func (r *clusterNodeRuntime) Snapshot() map[string]any {
	if r == nil {
		return map[string]any{"enabled": false}
	}
	r.mu.RLock()
	reg := r.registration
	r.mu.RUnlock()
	lastHeartbeat := ""
	if !reg.LastHeartbeat.IsZero() {
		lastHeartbeat = reg.LastHeartbeat.Format(time.RFC3339)
	}
	registeredAt := ""
	if !reg.RegisteredAt.IsZero() {
		registeredAt = reg.RegisteredAt.Format(time.RFC3339)
	}
	return map[string]any{
		"enabled":           true,
		"node_id":           reg.NodeID,
		"cluster_id":        reg.ClusterID,
		"deployment_mode":   reg.DeploymentMode,
		"state":             reg.State,
		"ready":             reg.Ready,
		"registered_at":     registeredAt,
		"last_heartbeat_at": lastHeartbeat,
		"heartbeat_seconds": int(r.heartbeatInterval.Seconds()),
		"listen_addrs":      append([]string(nil), reg.ListenAddrs...),
		"channels":          append([]model.TrafficChannel(nil), reg.Channels...),
		"metadata":          cloneStringMap(reg.Metadata),
		"version":           reg.Version,
	}
}

func (r *clusterNodeRuntime) heartbeatLoop(ctx context.Context) {
	interval := r.heartbeatInterval
	if interval <= 0 {
		interval = defaultClusterHeartbeatInterval
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			if err := r.heartbeat(now.UTC()); err != nil {
				ulog.Warn("cluster_node_heartbeat_failed", "node_id", r.nodeID(), "error", err.Error())
			}
		}
	}
}

func (r *clusterNodeRuntime) heartbeat(now time.Time) error {
	if r == nil {
		return nil
	}
	nodeID := r.nodeID()
	if nodeID == "" {
		return clusterstate.ErrNodeIDRequired
	}
	registered, err := r.nodes.Heartbeat(nodeID, now)
	if err == nil {
		r.setRegistration(registered)
		return nil
	}
	if !errors.Is(err, clusterstate.ErrNodeNotFound) {
		return err
	}
	r.mu.RLock()
	current := r.registration
	r.mu.RUnlock()
	current.LastHeartbeat = now.UTC()
	registered, err = r.nodes.Upsert(current)
	if err != nil {
		return err
	}
	r.setRegistration(registered)
	return nil
}

func (r *clusterNodeRuntime) setState(state clusterstate.NodeState, now time.Time) error {
	if r == nil {
		return nil
	}
	registered, err := r.nodes.SetState(r.nodeID(), state, now)
	if err != nil {
		if errors.Is(err, clusterstate.ErrNodeNotFound) {
			r.mu.RLock()
			current := r.registration
			r.mu.RUnlock()
			current.State = state
			current.Ready = state == clusterstate.NodeStateReady
			current.LastHeartbeat = now.UTC()
			registered, err = r.nodes.Upsert(current)
		}
		if err != nil {
			return err
		}
	}
	r.setRegistration(registered)
	return nil
}

func (r *clusterNodeRuntime) nodeID() string {
	if r == nil {
		return ""
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	if nodeID := strings.TrimSpace(r.registration.NodeID); nodeID != "" {
		return nodeID
	}
	return deploymentNodeID(r.cfg)
}

func (r *clusterNodeRuntime) setRegistration(node clusterstate.NodeRegistration) {
	r.mu.Lock()
	r.registration = node
	r.mu.Unlock()
}

func clusterNodeRegistration(cfg config.Config, sharedProfile clusterstate.Profile, coordinationProfile clusterstate.CoordinationProfile, now time.Time) clusterstate.NodeRegistration {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	return clusterstate.NodeRegistration{
		NodeID:         deploymentNodeID(cfg),
		ClusterID:      strings.TrimSpace(cfg.Deployment.ClusterID),
		DeploymentMode: cfg.DeploymentMode(),
		Version:        runtimeBinaryVersion(),
		State:          clusterstate.NodeStateStarting,
		Ready:          false,
		RegisteredAt:   now.UTC(),
		LastHeartbeat:  now.UTC(),
		ListenAddrs:    clusterNodeListenAddrs(cfg),
		Channels:       clusterNodeChannels(cfg),
		Metadata:       clusterNodeMetadata(cfg, sharedProfile, coordinationProfile),
	}
}

func clusterNodeListenAddrs(cfg config.Config) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, 4)
	add := func(raw string) {
		value := strings.TrimSpace(raw)
		if value == "" {
			return
		}
		if _, ok := seen[value]; ok {
			return
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	add(cfg.Channels.LHTTP.Listen)
	add(cfg.Channels.CHTTPS.Listen)
	add(cfg.HostGuard.Listen)
	add(cfg.Console.Listen)
	return out
}

func clusterNodeChannels(cfg config.Config) []model.TrafficChannel {
	channels := make([]model.TrafficChannel, 0, 4)
	for _, channel := range []model.TrafficChannel{model.ChannelLIPC, model.ChannelLHTTP, model.ChannelCHTTPS, model.ChannelHostGuard} {
		if cfg.ChannelEnabled(channel) {
			channels = append(channels, channel)
		}
	}
	return channels
}

func clusterNodeMetadata(cfg config.Config, sharedProfile clusterstate.Profile, coordinationProfile clusterstate.CoordinationProfile) map[string]string {
	warnings := clusterSupportWarnings(cfg, sharedProfile, coordinationProfile)
	metadata := map[string]string{
		"single_entry_enabled":       boolString(cfg.Channels.SingleEntry.Enabled),
		"gateway_scope":              "shared-cluster-ingress",
		"l_ipc_scope":                "node-local",
		"host_guard_scope":           "node-local",
		"shared_state_driver":        cfg.SharedStateDriver(),
		"shared_state_profile":       formatClusterSharedStateProfile(sharedProfile),
		"coordination_driver":        string(coordinationProfile.Driver),
		"cluster_supported_topology": boolString(cfg.IsClusteredDeployment() && len(warnings) == 0),
	}
	if len(warnings) > 0 {
		metadata["cluster_support_warnings"] = strings.Join(warnings, "\n")
	}
	if console := strings.TrimSpace(cfg.Console.Listen); console != "" {
		metadata["console_listen"] = console
	}
	if hostGuard := strings.TrimSpace(cfg.HostGuard.Listen); hostGuard != "" {
		metadata["host_guard_listen"] = hostGuard
	}
	return metadata
}

func clusterNodeMetadataForControlLink(cfg config.Config) map[string]string {
	return clusterNodeMetadata(cfg, clusterstate.Profile{}, clusterstate.CoordinationProfile{})
}

func runtimeBinaryVersion() string {
	if info, ok := debug.ReadBuildInfo(); ok {
		version := strings.TrimSpace(info.Main.Version)
		if version != "" {
			return version
		}
	}
	return "(devel)"
}

func formatClusterSharedStateProfile(profile clusterstate.Profile) string {
	parts := []string{
		"approvals=" + string(profile.Approvals),
		"audit=" + string(profile.Audit),
		"analytics=" + string(profile.Analytics),
		"config_versions=" + string(profile.ConfigVersions),
		"nodes=" + string(profile.Nodes),
	}
	return strings.Join(parts, ",")
}

func boolString(v bool) string {
	if v {
		return "true"
	}
	return "false"
}

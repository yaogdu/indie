package cp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"indie/internal/clusterstate"
	"indie/internal/enterprise"
)

type serverHAState struct {
	coordinator clusterstate.Coordinator
	profile     clusterstate.CoordinationProfile
	instanceID  string

	writeLeaseTTL time.Duration
	instanceTTL   time.Duration
	sessionTTL    time.Duration

	startOnce sync.Once
	mu        sync.RWMutex
	writable  bool
	lastError string
	updatedAt time.Time
}

type publishHandoffMessage struct {
	TargetInstanceID string                    `json:"target_instance_id"`
	ClusterID        string                    `json:"cluster_id,omitempty"`
	NodeID           string                    `json:"node_id"`
	SessionID        string                    `json:"session_id,omitempty"`
	Version          PolicyVersion             `json:"version"`
	Envelope         enterprise.PolicyEnvelope `json:"envelope"`
	QueuedAt         time.Time                 `json:"queued_at,omitempty"`
}

type controlPlaneHAResponse struct {
	GeneratedAt         time.Time                `json:"generated_at"`
	ClusterID           string                   `json:"cluster_id,omitempty"`
	SelfInstanceID      string                   `json:"self_instance_id,omitempty"`
	CoordinationDriver  string                   `json:"coordination_driver,omitempty"`
	SharedStateDriver   string                   `json:"shared_state_driver,omitempty"`
	WriteLeaseTTLSecond int                      `json:"write_lease_ttl_seconds"`
	Writable            bool                     `json:"writable"`
	WritableInstanceID  string                   `json:"writable_instance_id,omitempty"`
	InstanceCount       int                      `json:"instance_count"`
	SessionCount        int                      `json:"session_count"`
	SessionsByInstance  []valueCount             `json:"sessions_by_instance,omitempty"`
	Warnings            []string                 `json:"warnings,omitempty"`
	Instances           []controlPlaneHAInstance `json:"instances,omitempty"`
}

type controlPlaneHAInstance struct {
	InstanceID          string            `json:"instance_id"`
	ListenAddr          string            `json:"listen_addr,omitempty"`
	Writable            bool              `json:"writable"`
	Role                string            `json:"role,omitempty"`
	Health              string            `json:"health,omitempty"`
	HeartbeatAgeSeconds int64             `json:"heartbeat_age_seconds,omitempty"`
	LastHeartbeat       time.Time         `json:"last_heartbeat,omitempty"`
	SessionCount        int               `json:"session_count"`
	Metadata            map[string]string `json:"metadata,omitempty"`
}

func newServerHAState(opts Options) *serverHAState {
	instanceID := strings.TrimSpace(opts.InstanceID)
	if instanceID == "" {
		instanceID = "control-plane-local"
	}
	leaseTTL := opts.WriteLeaseTTL
	if leaseTTL <= 0 {
		leaseTTL = 15 * time.Second
	}
	instanceTTL := leaseTTL * 2
	if instanceTTL < 30*time.Second {
		instanceTTL = 30 * time.Second
	}
	sessionTTL := opts.StaleAfter * 2
	if sessionTTL < 60*time.Second {
		sessionTTL = 60 * time.Second
	}
	return &serverHAState{
		coordinator:   opts.Coordinator,
		profile:       opts.CoordinationProfile,
		instanceID:    instanceID,
		writeLeaseTTL: leaseTTL,
		instanceTTL:   instanceTTL,
		sessionTTL:    sessionTTL,
		writable:      opts.Coordinator == nil,
	}
}

func (s *Server) startHA(ctx context.Context) {
	if s.ha == nil {
		return
	}
	s.ha.start(ctx, s)
}

func (h *serverHAState) start(ctx context.Context, s *Server) {
	h.startOnce.Do(func() {
		if h.coordinator == nil {
			h.setWritable(true, "", s.now())
			return
		}
		go h.runLeaseAndPresence(ctx, s)
		go h.runPublishSubscriber(ctx, s)
	})
}

func (h *serverHAState) runLeaseAndPresence(ctx context.Context, s *Server) {
	key := h.leaderKey(s.currentClusterID())
	interval := h.writeLeaseTTL / 3
	if interval < time.Second {
		interval = time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	var lease clusterstate.CoordinationLock
	update := func() {
		now := s.now()
		writable := false
		lastErr := ""
		if lease != nil {
			if err := lease.Refresh(ctx, h.writeLeaseTTL); err != nil {
				_ = lease.Release(context.Background())
				lease = nil
				lastErr = err.Error()
			} else {
				writable = true
			}
		}
		if lease == nil {
			candidate, acquired, err := h.coordinator.TryLock(ctx, key, h.writeLeaseTTL)
			if err != nil {
				lastErr = err.Error()
			} else if acquired {
				lease = candidate
				writable = true
			}
		}
		h.setWritable(writable, lastErr, now)
		presence := clusterstate.ControlPlaneInstancePresence{
			ClusterID:     s.currentClusterID(),
			InstanceID:    h.instanceID,
			ListenAddr:    s.addr,
			Writable:      writable,
			LastHeartbeat: now,
			Metadata: map[string]string{
				"shared_state_driver":     s.currentSharedStateDriver(),
				"coordination_driver":     string(h.profile.Driver),
				"websocket_path":          s.currentWebSocketPath(),
				"audit_ingest_path":       s.currentAuditIngestPath(),
				"publish_ack_timeout_sec": fmt.Sprintf("%d", int(s.currentPublishAckTimeout().Seconds())),
			},
		}
		if _, err := h.coordinator.UpsertInstancePresence(ctx, presence, h.instanceTTL); err != nil {
			h.setWritable(writable, err.Error(), now)
		}
	}
	update()
	defer func() {
		_ = h.coordinator.RemoveInstancePresence(context.Background(), s.currentClusterID(), h.instanceID)
		if lease != nil {
			_ = lease.Release(context.Background())
		}
	}()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			update()
		}
	}
}

func (h *serverHAState) runPublishSubscriber(ctx context.Context, s *Server) {
	messages, closeSub, err := h.coordinator.Subscribe(ctx, clusterstate.TopicControlPlanePublish)
	if err != nil {
		h.setWritable(h.isWritable(), err.Error(), s.now())
		return
	}
	defer closeSub()
	for {
		select {
		case <-ctx.Done():
			return
		case msg, ok := <-messages:
			if !ok {
				return
			}
			if msg.Topic != clusterstate.TopicControlPlanePublish {
				continue
			}
			var handoff publishHandoffMessage
			if err := json.Unmarshal(msg.Payload, &handoff); err != nil {
				continue
			}
			if strings.TrimSpace(handoff.TargetInstanceID) != h.instanceID {
				continue
			}
			s.processPublishHandoff(handoff)
		}
	}
}

func (h *serverHAState) leaderKey(clusterID string) string {
	clusterID = strings.TrimSpace(clusterID)
	if clusterID == "" {
		clusterID = "default"
	}
	return "control-plane-leader:" + clusterID
}

func (h *serverHAState) setWritable(writable bool, lastErr string, now time.Time) {
	h.mu.Lock()
	h.writable = writable
	h.lastError = strings.TrimSpace(lastErr)
	h.updatedAt = now.UTC()
	h.mu.Unlock()
}

func (h *serverHAState) isWritable() bool {
	if h == nil || h.coordinator == nil {
		return true
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.writable
}

func (h *serverHAState) snapshot() (bool, string, time.Time) {
	if h == nil {
		return true, "", time.Time{}
	}
	if h.coordinator == nil {
		return true, "", h.updatedAt
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.writable, h.lastError, h.updatedAt
}

func (s *Server) requireWriteLeader(w http.ResponseWriter, r *http.Request) bool {
	if s.ha == nil || s.ha.coordinator == nil {
		return true
	}
	if s.ha.isWritable() {
		return true
	}
	leaderID, err := s.currentWritableInstanceID(r.Context())
	status := http.StatusConflict
	payload := map[string]any{
		"error":             "control-plane instance is not the current write leader",
		"cluster_id":        s.currentClusterID(),
		"self_instance_id":  s.ha.instanceID,
		"writable_instance": leaderID,
	}
	if err != nil {
		status = http.StatusServiceUnavailable
		payload["detail"] = err.Error()
	}
	writeJSON(w, status, payload)
	return false
}

func (s *Server) currentWritableInstanceID(ctx context.Context) (string, error) {
	if s.ha == nil || s.ha.coordinator == nil {
		if s.ha != nil && s.ha.instanceID != "" {
			return s.ha.instanceID, nil
		}
		return "", nil
	}
	instances, err := s.ha.coordinator.ListInstancePresence(ctx, s.currentClusterID())
	if err != nil {
		return "", err
	}
	for _, item := range instances {
		if item.Writable {
			return item.InstanceID, nil
		}
	}
	return "", nil
}

func (s *Server) registerSessionPresence(session *controlLinkSession) {
	if s.ha == nil || s.ha.coordinator == nil || session == nil {
		return
	}
	_, _ = s.ha.coordinator.UpsertSessionPresence(context.Background(), clusterstate.ControlLinkSessionPresence{
		ClusterID:   session.ClusterID,
		InstanceID:  s.ha.instanceID,
		NodeID:      session.NodeID,
		SessionID:   session.SessionID,
		ConnectedAt: session.ConnectedAt,
		LastSeenAt:  session.LastSeenAt,
		Metadata:    cloneMap(session.Metadata),
	}, s.ha.sessionTTL)
}

func (s *Server) touchSessionPresence(nodeID, sessionID string, now time.Time) {
	if s.ha == nil || s.ha.coordinator == nil {
		return
	}
	sessions := s.sessionSnapshot()
	session, ok := sessions[strings.TrimSpace(nodeID)]
	if !ok || session.SessionID != strings.TrimSpace(sessionID) {
		return
	}
	session.LastSeenAt = now.UTC()
	s.registerSessionPresence(&session)
}

func (s *Server) unregisterSessionPresence(session *controlLinkSession) {
	if s.ha == nil || s.ha.coordinator == nil || session == nil {
		return
	}
	_ = s.ha.coordinator.RemoveSessionPresence(context.Background(), session.ClusterID, session.SessionID, session.NodeID)
}

func (s *Server) sessionPresenceByNode(ctx context.Context, nodeID string) (clusterstate.ControlLinkSessionPresence, bool, error) {
	nodeID = strings.TrimSpace(nodeID)
	if nodeID == "" {
		return clusterstate.ControlLinkSessionPresence{}, false, nil
	}
	if s.ha != nil && s.ha.coordinator != nil {
		item, ok, err := s.ha.coordinator.GetSessionPresenceByNode(ctx, s.currentClusterID(), nodeID)
		if err != nil {
			return clusterstate.ControlLinkSessionPresence{}, false, err
		}
		if ok {
			return item, true, nil
		}
	}
	sessions := s.sessionSnapshot()
	if session, ok := sessions[nodeID]; ok {
		return clusterstate.ControlLinkSessionPresence{
			ClusterID:   session.ClusterID,
			InstanceID:  s.selfInstanceID(),
			NodeID:      session.NodeID,
			SessionID:   session.SessionID,
			ConnectedAt: session.ConnectedAt,
			LastSeenAt:  session.LastSeenAt,
			Metadata:    cloneMap(session.Metadata),
		}, true, nil
	}
	return clusterstate.ControlLinkSessionPresence{}, false, nil
}

func (s *Server) dispatchPolicyEnvelope(env enterprise.PolicyEnvelope, version PolicyVersion, now time.Time) []PublishDelivery {
	raw, _ := json.Marshal(env)
	msg := enterprise.ControlMessage{Type: enterprise.MessageTypePolicyUpdate, Payload: raw}
	nodes, err := s.stores.Nodes.List(s.currentClusterID(), 1000)
	if err != nil {
		return nil
	}
	sessions := s.sessionSnapshot()
	out := make([]PublishDelivery, 0, len(nodes))
	seen := map[string]struct{}{}
	for _, node := range nodes {
		seen[node.NodeID] = struct{}{}
		ownership, owned, ownershipErr := s.sessionPresenceByNode(context.Background(), node.NodeID)
		delivery := PublishDelivery{Version: version.Version, Sequence: version.Sequence, JTI: version.JTI, NodeID: node.NodeID, UpdatedAt: now}
		if ownershipErr != nil {
			delivery.Status = "FAILED"
			delivery.Reason = ownershipErr.Error()
			_, _ = s.runtimeStore.SavePublishDelivery(delivery)
			s.updateNodePublishStatus(delivery)
			out = append(out, s.decorateDeliveryStatus(delivery))
			continue
		}
		if !owned {
			delivery.Status = "OFFLINE"
			delivery.Reason = "no active control-link session"
			_, _ = s.runtimeStore.SavePublishDelivery(delivery)
			s.updateNodePublishStatus(delivery)
			out = append(out, s.decorateDeliveryStatus(delivery))
			continue
		}
		delivery.SessionID = ownership.SessionID
		if ownership.InstanceID == s.selfInstanceID() {
			session, connected := sessions[node.NodeID]
			if !connected || (ownership.SessionID != "" && session.SessionID != ownership.SessionID) {
				delivery.Status = "FAILED"
				delivery.Reason = "owning control-link session is not active locally"
				_, _ = s.runtimeStore.SavePublishDelivery(delivery)
				s.updateNodePublishStatus(delivery)
				out = append(out, s.decorateDeliveryStatus(delivery))
				continue
			}
			delivery.SentAt = now
			if err := session.conn.WriteText(mustJSONBytes(msg)); err != nil {
				delivery.Status = "FAILED"
				delivery.Reason = err.Error()
			} else {
				delivery.Status = "SENT"
			}
			_, _ = s.runtimeStore.SavePublishDelivery(delivery)
			s.updateNodePublishStatus(delivery)
			out = append(out, s.decorateDeliveryStatus(delivery))
			continue
		}
		delivery.Status = "QUEUED"
		delivery.Reason = "handoff to control-plane instance " + ownership.InstanceID
		_, _ = s.runtimeStore.SavePublishDelivery(delivery)
		s.updateNodePublishStatus(delivery)
		if err := s.queueRemotePublish(ownership, env, version, now); err != nil {
			delivery.Status = "FAILED"
			delivery.Reason = err.Error()
			delivery.UpdatedAt = s.now()
			_, _ = s.runtimeStore.SavePublishDelivery(delivery)
			s.updateNodePublishStatus(delivery)
		}
		out = append(out, s.decorateDeliveryStatus(delivery))
	}
	for nodeID, session := range sessions {
		if _, ok := seen[nodeID]; ok {
			continue
		}
		delivery := PublishDelivery{Version: version.Version, Sequence: version.Sequence, JTI: version.JTI, NodeID: nodeID, SessionID: session.SessionID, Status: "SENT", SentAt: now, UpdatedAt: now}
		if err := session.conn.WriteText(mustJSONBytes(msg)); err != nil {
			delivery.Status = "FAILED"
			delivery.Reason = err.Error()
		}
		_, _ = s.runtimeStore.SavePublishDelivery(delivery)
		s.updateNodePublishStatus(delivery)
		out = append(out, s.decorateDeliveryStatus(delivery))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].NodeID < out[j].NodeID })
	return out
}

func (s *Server) queueRemotePublish(ownership clusterstate.ControlLinkSessionPresence, env enterprise.PolicyEnvelope, version PolicyVersion, now time.Time) error {
	if s.ha == nil || s.ha.coordinator == nil {
		return fmt.Errorf("control-plane coordinator unavailable for remote publish")
	}
	payload, err := json.Marshal(publishHandoffMessage{
		TargetInstanceID: ownership.InstanceID,
		ClusterID:        ownership.ClusterID,
		NodeID:           ownership.NodeID,
		SessionID:        ownership.SessionID,
		Version:          version,
		Envelope:         env,
		QueuedAt:         now,
	})
	if err != nil {
		return err
	}
	return s.ha.coordinator.Publish(context.Background(), clusterstate.CoordinationMessage{
		Topic:       clusterstate.TopicControlPlanePublish,
		Key:         version.Version + ":" + ownership.NodeID,
		ClusterID:   ownership.ClusterID,
		NodeID:      ownership.NodeID,
		Payload:     payload,
		PublishedAt: now,
	})
}

func (s *Server) processPublishHandoff(handoff publishHandoffMessage) {
	now := s.now()
	raw, _ := json.Marshal(handoff.Envelope)
	msg := enterprise.ControlMessage{Type: enterprise.MessageTypePolicyUpdate, Payload: raw}
	delivery := PublishDelivery{Version: handoff.Version.Version, Sequence: handoff.Version.Sequence, JTI: handoff.Version.JTI, NodeID: handoff.NodeID, SessionID: handoff.SessionID, UpdatedAt: now}
	sessions := s.sessionSnapshot()
	session, ok := sessions[handoff.NodeID]
	if !ok || (handoff.SessionID != "" && session.SessionID != handoff.SessionID) {
		delivery.Status = "FAILED"
		delivery.Reason = "target session is no longer active on owning instance"
		_, _ = s.runtimeStore.SavePublishDelivery(delivery)
		s.updateNodePublishStatus(delivery)
		return
	}
	delivery.SentAt = now
	if err := session.conn.WriteText(mustJSONBytes(msg)); err != nil {
		delivery.Status = "FAILED"
		delivery.Reason = err.Error()
	} else {
		delivery.Status = "SENT"
	}
	_, _ = s.runtimeStore.SavePublishDelivery(delivery)
	s.updateNodePublishStatus(delivery)
}

func (s *Server) selfInstanceID() string {
	if s.ha == nil || strings.TrimSpace(s.ha.instanceID) == "" {
		return "control-plane-local"
	}
	return s.ha.instanceID
}

func (s *Server) handleControlPlaneHA(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	resp, err := s.buildControlPlaneHAResponse(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) buildControlPlaneHAResponse(ctx context.Context) (controlPlaneHAResponse, error) {
	now := s.now()
	writable, lastErr, _ := s.ha.snapshot()
	resp := controlPlaneHAResponse{
		GeneratedAt:         now,
		ClusterID:           s.currentClusterID(),
		SelfInstanceID:      s.selfInstanceID(),
		CoordinationDriver:  string(s.ha.profile.Driver),
		SharedStateDriver:   s.currentSharedStateDriver(),
		WriteLeaseTTLSecond: int(s.ha.writeLeaseTTL.Seconds()),
		Writable:            writable,
	}
	if s.ha == nil || s.ha.coordinator == nil {
		sessions := s.sessionSnapshot()
		resp.WritableInstanceID = s.selfInstanceID()
		resp.InstanceCount = 1
		resp.SessionCount = len(sessions)
		resp.SessionsByInstance = []valueCount{{Value: s.selfInstanceID(), Count: len(sessions)}}
		resp.Instances = []controlPlaneHAInstance{{
			InstanceID:    s.selfInstanceID(),
			ListenAddr:    s.addr,
			Writable:      true,
			Role:          "leader",
			Health:        "healthy",
			LastHeartbeat: now,
			SessionCount:  len(sessions),
			Metadata: map[string]string{
				"shared_state_driver": s.currentSharedStateDriver(),
				"coordination_driver": string(s.ha.profile.Driver),
			},
		}}
		if lastErr != "" {
			resp.Warnings = append(resp.Warnings, lastErr)
		}
		return resp, nil
	}
	instances, err := s.ha.coordinator.ListInstancePresence(ctx, s.currentClusterID())
	if err != nil {
		return controlPlaneHAResponse{}, err
	}
	sessions, err := s.ha.coordinator.ListSessionPresence(ctx, s.currentClusterID())
	if err != nil {
		return controlPlaneHAResponse{}, err
	}
	sessionCounts := map[string]int{}
	for _, session := range sessions {
		sessionCounts[session.InstanceID]++
	}
	leaders := 0
	for _, item := range instances {
		if item.Writable {
			leaders++
			resp.WritableInstanceID = item.InstanceID
		}
		age := int64(0)
		if !item.LastHeartbeat.IsZero() {
			age = int64(now.Sub(item.LastHeartbeat).Seconds())
			if age < 0 {
				age = 0
			}
		}
		health := "healthy"
		if age > int64(s.ha.writeLeaseTTL.Seconds()) {
			health = "stale"
		}
		resp.Instances = append(resp.Instances, controlPlaneHAInstance{
			InstanceID:          item.InstanceID,
			ListenAddr:          item.ListenAddr,
			Writable:            item.Writable,
			Role:                firstNonEmpty(item.Role, map[bool]string{true: "leader", false: "standby"}[item.Writable]),
			Health:              health,
			HeartbeatAgeSeconds: age,
			LastHeartbeat:       item.LastHeartbeat,
			SessionCount:        sessionCounts[item.InstanceID],
			Metadata:            cloneMap(item.Metadata),
		})
	}
	resp.InstanceCount = len(resp.Instances)
	resp.SessionCount = len(sessions)
	resp.SessionsByInstance = summarizeCounts(sessionCounts)
	if leaders == 0 {
		resp.Warnings = append(resp.Warnings, "no writable control-plane leader is currently visible")
	}
	if leaders > 1 {
		resp.Warnings = append(resp.Warnings, fmt.Sprintf("multiple writable control-plane leaders detected (%d)", leaders))
	}
	if string(s.ha.profile.Driver) != string(clusterstate.BackendRedis) {
		resp.Warnings = append(resp.Warnings, "coordination backend is not redis; multi-instance control-plane HA is not supported")
	}
	if lastErr != "" {
		resp.Warnings = append(resp.Warnings, lastErr)
	}
	return resp, nil
}

func summarizeCounts(counts map[string]int) []valueCount {
	items := make([]valueCount, 0, len(counts))
	for key, count := range counts {
		items = append(items, valueCount{Value: key, Count: count})
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].Count == items[j].Count {
			return items[i].Value < items[j].Value
		}
		return items[i].Count > items[j].Count
	})
	return items
}

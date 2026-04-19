package clusterstate

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

var ErrCoordinationLockHeld = errors.New("coordination lock already held")

type CoordinationTopic string

const (
	TopicApprovalDecision    CoordinationTopic = "approval_decision"
	TopicConfigInvalidation  CoordinationTopic = "config_invalidation"
	TopicRolloutSignal       CoordinationTopic = "rollout_signal"
	TopicControlPlanePublish CoordinationTopic = "control_plane_publish"
)

type CoordinationMessage struct {
	Topic       CoordinationTopic `json:"topic"`
	Key         string            `json:"key,omitempty"`
	ClusterID   string            `json:"cluster_id,omitempty"`
	NodeID      string            `json:"node_id,omitempty"`
	Payload     json.RawMessage   `json:"payload,omitempty"`
	PublishedAt time.Time         `json:"published_at"`
}

type ControlPlaneInstancePresence struct {
	ClusterID     string            `json:"cluster_id,omitempty"`
	InstanceID    string            `json:"instance_id"`
	ListenAddr    string            `json:"listen_addr,omitempty"`
	Writable      bool              `json:"writable"`
	Role          string            `json:"role,omitempty"`
	LastHeartbeat time.Time         `json:"last_heartbeat,omitempty"`
	ExpiresAt     time.Time         `json:"expires_at,omitempty"`
	Metadata      map[string]string `json:"metadata,omitempty"`
}

type ControlLinkSessionPresence struct {
	ClusterID   string            `json:"cluster_id,omitempty"`
	InstanceID  string            `json:"instance_id"`
	NodeID      string            `json:"node_id"`
	SessionID   string            `json:"session_id"`
	ConnectedAt time.Time         `json:"connected_at,omitempty"`
	LastSeenAt  time.Time         `json:"last_seen_at,omitempty"`
	ExpiresAt   time.Time         `json:"expires_at,omitempty"`
	Metadata    map[string]string `json:"metadata,omitempty"`
}

type CoordinationLock interface {
	Key() string
	Token() string
	Refresh(ctx context.Context, ttl time.Duration) error
	Release(ctx context.Context) error
}

type Coordinator interface {
	BackendKind() BackendKind
	Publish(ctx context.Context, msg CoordinationMessage) error
	Subscribe(ctx context.Context, topics ...CoordinationTopic) (<-chan CoordinationMessage, func() error, error)
	TryLock(ctx context.Context, key string, ttl time.Duration) (CoordinationLock, bool, error)
	UpsertInstancePresence(ctx context.Context, presence ControlPlaneInstancePresence, ttl time.Duration) (ControlPlaneInstancePresence, error)
	RemoveInstancePresence(ctx context.Context, clusterID, instanceID string) error
	ListInstancePresence(ctx context.Context, clusterID string) ([]ControlPlaneInstancePresence, error)
	UpsertSessionPresence(ctx context.Context, presence ControlLinkSessionPresence, ttl time.Duration) (ControlLinkSessionPresence, error)
	RemoveSessionPresence(ctx context.Context, clusterID, sessionID, nodeID string) error
	GetSessionPresenceByNode(ctx context.Context, clusterID, nodeID string) (ControlLinkSessionPresence, bool, error)
	ListSessionPresence(ctx context.Context, clusterID string) ([]ControlLinkSessionPresence, error)
	Close() error
}

type CoordinationProfile struct {
	Driver          BackendKind `json:"driver"`
	RedisConfigured bool        `json:"redis_configured"`
	Prefix          string      `json:"prefix,omitempty"`
	LockTTLSeconds  int         `json:"lock_ttl_seconds"`
}

type CoordinationOptions struct {
	RedisURL       string
	Prefix         string
	DefaultLockTTL time.Duration
}

type memoryCoordinator struct {
	prefix         string
	defaultLockTTL time.Duration

	mu          sync.RWMutex
	subscribers map[CoordinationTopic]map[chan CoordinationMessage]struct{}
	locks       map[string]*memoryLockState
	instances   map[string]ControlPlaneInstancePresence
	sessions    map[string]ControlLinkSessionPresence
	nodeIndex   map[string]string
}

type memoryLockState struct {
	token     string
	expiresAt time.Time
}

type memoryCoordinationLock struct {
	coordinator *memoryCoordinator
	key         string
	token       string
}

type redisCoordinator struct {
	client         *redis.Client
	prefix         string
	defaultLockTTL time.Duration
}

type redisCoordinationLock struct {
	coordinator *redisCoordinator
	key         string
	token       string
}

func NewMemoryCoordinator(opts CoordinationOptions) Coordinator {
	return &memoryCoordinator{
		prefix:         normalizeCoordinationPrefix(opts.Prefix),
		defaultLockTTL: normalizeLockTTL(opts.DefaultLockTTL),
		subscribers:    make(map[CoordinationTopic]map[chan CoordinationMessage]struct{}),
		locks:          make(map[string]*memoryLockState),
		instances:      make(map[string]ControlPlaneInstancePresence),
		sessions:       make(map[string]ControlLinkSessionPresence),
		nodeIndex:      make(map[string]string),
	}
}

func NewRedisCoordinator(ctx context.Context, opts CoordinationOptions) (Coordinator, error) {
	url := strings.TrimSpace(opts.RedisURL)
	if url == "" {
		return nil, errors.New("coordination redis url is required")
	}
	parsed, err := redis.ParseURL(url)
	if err != nil {
		return nil, err
	}
	client := redis.NewClient(parsed)
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := client.Ping(pingCtx).Err(); err != nil {
		_ = client.Close()
		return nil, err
	}
	return &redisCoordinator{
		client:         client,
		prefix:         normalizeCoordinationPrefix(opts.Prefix),
		defaultLockTTL: normalizeLockTTL(opts.DefaultLockTTL),
	}, nil
}

func CoordinationProfileFor(coordinator Coordinator, opts CoordinationOptions) CoordinationProfile {
	profile := CoordinationProfile{
		Driver:          BackendMemory,
		RedisConfigured: strings.TrimSpace(opts.RedisURL) != "",
		Prefix:          normalizeCoordinationPrefix(opts.Prefix),
		LockTTLSeconds:  int(normalizeLockTTL(opts.DefaultLockTTL).Seconds()),
	}
	if coordinator != nil {
		profile.Driver = coordinator.BackendKind()
	}
	return profile
}

func (c *memoryCoordinator) BackendKind() BackendKind { return BackendMemory }
func (c *redisCoordinator) BackendKind() BackendKind  { return BackendRedis }

func (c *memoryCoordinator) Publish(_ context.Context, msg CoordinationMessage) error {
	msg = normalizeCoordinationMessage(msg)
	c.mu.RLock()
	targets := make([]chan CoordinationMessage, 0)
	for _, topic := range topicSet(msg.Topic) {
		for ch := range c.subscribers[topic] {
			targets = append(targets, ch)
		}
	}
	c.mu.RUnlock()
	for _, ch := range targets {
		select {
		case ch <- msg:
		default:
		}
	}
	return nil
}

func (c *memoryCoordinator) Subscribe(ctx context.Context, topics ...CoordinationTopic) (<-chan CoordinationMessage, func() error, error) {
	topicList := topicSet(topics...)
	if len(topicList) == 0 {
		return nil, nil, errors.New("coordination topics are required")
	}
	ch := make(chan CoordinationMessage, 64)
	c.mu.Lock()
	for _, topic := range topicList {
		if c.subscribers[topic] == nil {
			c.subscribers[topic] = make(map[chan CoordinationMessage]struct{})
		}
		c.subscribers[topic][ch] = struct{}{}
	}
	c.mu.Unlock()
	closeOnce := sync.Once{}
	closeFn := func() error {
		closeOnce.Do(func() {
			c.mu.Lock()
			for _, topic := range topicList {
				delete(c.subscribers[topic], ch)
				if len(c.subscribers[topic]) == 0 {
					delete(c.subscribers, topic)
				}
			}
			c.mu.Unlock()
			safeCloseCoordinationChannel(ch)
		})
		return nil
	}
	go func() {
		<-ctx.Done()
		_ = closeFn()
	}()
	return ch, closeFn, nil
}

func (c *memoryCoordinator) TryLock(_ context.Context, key string, ttl time.Duration) (CoordinationLock, bool, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return nil, false, errors.New("coordination lock key is required")
	}
	ttl = chooseLockTTL(ttl, c.defaultLockTTL)
	now := time.Now().UTC()
	c.mu.Lock()
	defer c.mu.Unlock()
	c.cleanupExpiredLocked(now)
	if existing, ok := c.locks[key]; ok && now.Before(existing.expiresAt) {
		return nil, false, nil
	}
	token := randomToken()
	c.locks[key] = &memoryLockState{token: token, expiresAt: now.Add(ttl)}
	return &memoryCoordinationLock{coordinator: c, key: key, token: token}, true, nil
}

func (c *memoryCoordinator) UpsertInstancePresence(_ context.Context, presence ControlPlaneInstancePresence, ttl time.Duration) (ControlPlaneInstancePresence, error) {
	presence, err := normalizeInstancePresence(presence, ttl)
	if err != nil {
		return ControlPlaneInstancePresence{}, err
	}
	now := time.Now().UTC()
	c.mu.Lock()
	c.cleanupExpiredLocked(now)
	c.instances[instanceRegistryKey(presence.ClusterID, presence.InstanceID)] = presence
	c.mu.Unlock()
	return cloneInstancePresence(presence), nil
}

func (c *memoryCoordinator) RemoveInstancePresence(_ context.Context, clusterID, instanceID string) error {
	clusterID = strings.TrimSpace(clusterID)
	instanceID = strings.TrimSpace(instanceID)
	if instanceID == "" {
		return errors.New("coordination instance_id is required")
	}
	c.mu.Lock()
	delete(c.instances, instanceRegistryKey(clusterID, instanceID))
	c.mu.Unlock()
	return nil
}

func (c *memoryCoordinator) ListInstancePresence(_ context.Context, clusterID string) ([]ControlPlaneInstancePresence, error) {
	clusterID = strings.TrimSpace(clusterID)
	now := time.Now().UTC()
	c.mu.Lock()
	c.cleanupExpiredLocked(now)
	items := make([]ControlPlaneInstancePresence, 0, len(c.instances))
	for _, item := range c.instances {
		if clusterID != "" && item.ClusterID != clusterID {
			continue
		}
		items = append(items, cloneInstancePresence(item))
	}
	c.mu.Unlock()
	sort.Slice(items, func(i, j int) bool {
		if items[i].Writable != items[j].Writable {
			return items[i].Writable
		}
		if items[i].ClusterID == items[j].ClusterID {
			return items[i].InstanceID < items[j].InstanceID
		}
		return items[i].ClusterID < items[j].ClusterID
	})
	return items, nil
}

func (c *memoryCoordinator) UpsertSessionPresence(_ context.Context, presence ControlLinkSessionPresence, ttl time.Duration) (ControlLinkSessionPresence, error) {
	presence, err := normalizeSessionPresence(presence, ttl)
	if err != nil {
		return ControlLinkSessionPresence{}, err
	}
	now := time.Now().UTC()
	key := sessionRegistryKey(presence.ClusterID, presence.SessionID)
	nodeKey := nodeRegistryKey(presence.ClusterID, presence.NodeID)
	c.mu.Lock()
	c.cleanupExpiredLocked(now)
	if prev, ok := c.sessions[key]; ok && prev.NodeID != "" && prev.NodeID != presence.NodeID {
		delete(c.nodeIndex, nodeRegistryKey(prev.ClusterID, prev.NodeID))
	}
	c.sessions[key] = presence
	c.nodeIndex[nodeKey] = key
	c.mu.Unlock()
	return cloneSessionPresence(presence), nil
}

func (c *memoryCoordinator) RemoveSessionPresence(_ context.Context, clusterID, sessionID, nodeID string) error {
	clusterID = strings.TrimSpace(clusterID)
	sessionID = strings.TrimSpace(sessionID)
	nodeID = strings.TrimSpace(nodeID)
	if sessionID == "" && nodeID == "" {
		return errors.New("coordination session_id or node_id is required")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if sessionID == "" {
		if key, ok := c.nodeIndex[nodeRegistryKey(clusterID, nodeID)]; ok {
			if current, ok := c.sessions[key]; ok {
				sessionID = current.SessionID
				nodeID = current.NodeID
			}
		}
	}
	if sessionID != "" {
		delete(c.sessions, sessionRegistryKey(clusterID, sessionID))
	}
	if nodeID != "" {
		delete(c.nodeIndex, nodeRegistryKey(clusterID, nodeID))
	}
	return nil
}

func (c *memoryCoordinator) GetSessionPresenceByNode(_ context.Context, clusterID, nodeID string) (ControlLinkSessionPresence, bool, error) {
	clusterID = strings.TrimSpace(clusterID)
	nodeID = strings.TrimSpace(nodeID)
	if nodeID == "" {
		return ControlLinkSessionPresence{}, false, nil
	}
	now := time.Now().UTC()
	c.mu.Lock()
	defer c.mu.Unlock()
	c.cleanupExpiredLocked(now)
	key, ok := c.nodeIndex[nodeRegistryKey(clusterID, nodeID)]
	if !ok {
		return ControlLinkSessionPresence{}, false, nil
	}
	item, ok := c.sessions[key]
	if !ok {
		delete(c.nodeIndex, nodeRegistryKey(clusterID, nodeID))
		return ControlLinkSessionPresence{}, false, nil
	}
	return cloneSessionPresence(item), true, nil
}

func (c *memoryCoordinator) ListSessionPresence(_ context.Context, clusterID string) ([]ControlLinkSessionPresence, error) {
	clusterID = strings.TrimSpace(clusterID)
	now := time.Now().UTC()
	c.mu.Lock()
	c.cleanupExpiredLocked(now)
	items := make([]ControlLinkSessionPresence, 0, len(c.sessions))
	for _, item := range c.sessions {
		if clusterID != "" && item.ClusterID != clusterID {
			continue
		}
		items = append(items, cloneSessionPresence(item))
	}
	c.mu.Unlock()
	sort.Slice(items, func(i, j int) bool {
		if items[i].ClusterID == items[j].ClusterID {
			if items[i].NodeID == items[j].NodeID {
				return items[i].SessionID < items[j].SessionID
			}
			return items[i].NodeID < items[j].NodeID
		}
		return items[i].ClusterID < items[j].ClusterID
	})
	return items, nil
}

func (c *memoryCoordinator) Close() error {
	c.mu.Lock()
	toClose := make(map[chan CoordinationMessage]struct{})
	for _, subscribers := range c.subscribers {
		for ch := range subscribers {
			toClose[ch] = struct{}{}
		}
	}
	c.subscribers = map[CoordinationTopic]map[chan CoordinationMessage]struct{}{}
	c.locks = map[string]*memoryLockState{}
	c.instances = map[string]ControlPlaneInstancePresence{}
	c.sessions = map[string]ControlLinkSessionPresence{}
	c.nodeIndex = map[string]string{}
	c.mu.Unlock()
	for ch := range toClose {
		safeCloseCoordinationChannel(ch)
	}
	return nil
}

func (l *memoryCoordinationLock) Key() string   { return l.key }
func (l *memoryCoordinationLock) Token() string { return l.token }

func (l *memoryCoordinationLock) Refresh(_ context.Context, ttl time.Duration) error {
	ttl = chooseLockTTL(ttl, l.coordinator.defaultLockTTL)
	now := time.Now().UTC()
	l.coordinator.mu.Lock()
	defer l.coordinator.mu.Unlock()
	l.coordinator.cleanupExpiredLocked(now)
	state, ok := l.coordinator.locks[l.key]
	if !ok || state.token != l.token || !now.Before(state.expiresAt) {
		return ErrCoordinationLockHeld
	}
	state.expiresAt = now.Add(ttl)
	return nil
}

func (l *memoryCoordinationLock) Release(_ context.Context) error {
	l.coordinator.mu.Lock()
	defer l.coordinator.mu.Unlock()
	state, ok := l.coordinator.locks[l.key]
	if !ok {
		return nil
	}
	if state.token != l.token {
		return ErrCoordinationLockHeld
	}
	delete(l.coordinator.locks, l.key)
	return nil
}

func (c *redisCoordinator) Publish(ctx context.Context, msg CoordinationMessage) error {
	msg = normalizeCoordinationMessage(msg)
	payload, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	return c.client.Publish(ctx, c.topicName(msg.Topic), payload).Err()
}

func (c *redisCoordinator) Subscribe(ctx context.Context, topics ...CoordinationTopic) (<-chan CoordinationMessage, func() error, error) {
	topicList := topicSet(topics...)
	if len(topicList) == 0 {
		return nil, nil, errors.New("coordination topics are required")
	}
	channels := make([]string, 0, len(topicList))
	for _, topic := range topicList {
		channels = append(channels, c.topicName(topic))
	}
	pubsub := c.client.Subscribe(ctx, channels...)
	if _, err := pubsub.Receive(ctx); err != nil {
		_ = pubsub.Close()
		return nil, nil, err
	}
	out := make(chan CoordinationMessage, 64)
	closeOnce := sync.Once{}
	closeFn := func() error {
		var err error
		closeOnce.Do(func() {
			err = pubsub.Close()
			close(out)
		})
		return err
	}
	go func() {
		defer closeFn()
		for {
			msg, err := pubsub.ReceiveMessage(ctx)
			if err != nil {
				return
			}
			var decoded CoordinationMessage
			if err := json.Unmarshal([]byte(msg.Payload), &decoded); err != nil {
				continue
			}
			decoded = normalizeCoordinationMessage(decoded)
			select {
			case out <- decoded:
			case <-ctx.Done():
				return
			}
		}
	}()
	return out, closeFn, nil
}

func (c *redisCoordinator) TryLock(ctx context.Context, key string, ttl time.Duration) (CoordinationLock, bool, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return nil, false, errors.New("coordination lock key is required")
	}
	ttl = chooseLockTTL(ttl, c.defaultLockTTL)
	token := randomToken()
	acquired, err := c.client.SetNX(ctx, c.lockName(key), token, ttl).Result()
	if err != nil {
		return nil, false, err
	}
	if !acquired {
		return nil, false, nil
	}
	return &redisCoordinationLock{coordinator: c, key: key, token: token}, true, nil
}

func (c *redisCoordinator) UpsertInstancePresence(ctx context.Context, presence ControlPlaneInstancePresence, ttl time.Duration) (ControlPlaneInstancePresence, error) {
	presence, err := normalizeInstancePresence(presence, ttl)
	if err != nil {
		return ControlPlaneInstancePresence{}, err
	}
	payload, err := json.Marshal(presence)
	if err != nil {
		return ControlPlaneInstancePresence{}, err
	}
	if err := c.client.Set(ctx, c.instanceKey(presence.ClusterID, presence.InstanceID), payload, ttl).Err(); err != nil {
		return ControlPlaneInstancePresence{}, err
	}
	return cloneInstancePresence(presence), nil
}

func (c *redisCoordinator) RemoveInstancePresence(ctx context.Context, clusterID, instanceID string) error {
	clusterID = strings.TrimSpace(clusterID)
	instanceID = strings.TrimSpace(instanceID)
	if instanceID == "" {
		return errors.New("coordination instance_id is required")
	}
	return c.client.Del(ctx, c.instanceKey(clusterID, instanceID)).Err()
}

func (c *redisCoordinator) ListInstancePresence(ctx context.Context, clusterID string) ([]ControlPlaneInstancePresence, error) {
	clusterID = strings.TrimSpace(clusterID)
	keys, err := c.scanKeys(ctx, c.instancePattern(clusterID))
	if err != nil {
		return nil, err
	}
	items := make([]ControlPlaneInstancePresence, 0, len(keys))
	now := time.Now().UTC()
	for _, key := range keys {
		payload, err := c.client.Get(ctx, key).Bytes()
		if err != nil {
			if errors.Is(err, redis.Nil) {
				continue
			}
			return nil, err
		}
		var item ControlPlaneInstancePresence
		if err := json.Unmarshal(payload, &item); err != nil {
			continue
		}
		item = normalizeLoadedInstancePresence(item)
		if !item.ExpiresAt.IsZero() && !now.Before(item.ExpiresAt) {
			_ = c.client.Del(ctx, key).Err()
			continue
		}
		items = append(items, item)
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].Writable != items[j].Writable {
			return items[i].Writable
		}
		if items[i].ClusterID == items[j].ClusterID {
			return items[i].InstanceID < items[j].InstanceID
		}
		return items[i].ClusterID < items[j].ClusterID
	})
	return items, nil
}

func (c *redisCoordinator) UpsertSessionPresence(ctx context.Context, presence ControlLinkSessionPresence, ttl time.Duration) (ControlLinkSessionPresence, error) {
	presence, err := normalizeSessionPresence(presence, ttl)
	if err != nil {
		return ControlLinkSessionPresence{}, err
	}
	payload, err := json.Marshal(presence)
	if err != nil {
		return ControlLinkSessionPresence{}, err
	}
	pipe := c.client.TxPipeline()
	pipe.Set(ctx, c.sessionKey(presence.ClusterID, presence.SessionID), payload, ttl)
	pipe.Set(ctx, c.nodeKey(presence.ClusterID, presence.NodeID), presence.SessionID, ttl)
	if _, err := pipe.Exec(ctx); err != nil {
		return ControlLinkSessionPresence{}, err
	}
	return cloneSessionPresence(presence), nil
}

func (c *redisCoordinator) RemoveSessionPresence(ctx context.Context, clusterID, sessionID, nodeID string) error {
	clusterID = strings.TrimSpace(clusterID)
	sessionID = strings.TrimSpace(sessionID)
	nodeID = strings.TrimSpace(nodeID)
	if sessionID == "" && nodeID == "" {
		return errors.New("coordination session_id or node_id is required")
	}
	if sessionID == "" && nodeID != "" {
		value, err := c.client.Get(ctx, c.nodeKey(clusterID, nodeID)).Result()
		if err != nil && !errors.Is(err, redis.Nil) {
			return err
		}
		sessionID = strings.TrimSpace(value)
	}
	if nodeID == "" && sessionID != "" {
		payload, err := c.client.Get(ctx, c.sessionKey(clusterID, sessionID)).Bytes()
		if err == nil {
			var current ControlLinkSessionPresence
			if json.Unmarshal(payload, &current) == nil {
				nodeID = strings.TrimSpace(current.NodeID)
			}
		} else if err != nil && !errors.Is(err, redis.Nil) {
			return err
		}
	}
	pipe := c.client.TxPipeline()
	if sessionID != "" {
		pipe.Del(ctx, c.sessionKey(clusterID, sessionID))
	}
	if nodeID != "" {
		pipe.Del(ctx, c.nodeKey(clusterID, nodeID))
	}
	_, err := pipe.Exec(ctx)
	return err
}

func (c *redisCoordinator) GetSessionPresenceByNode(ctx context.Context, clusterID, nodeID string) (ControlLinkSessionPresence, bool, error) {
	clusterID = strings.TrimSpace(clusterID)
	nodeID = strings.TrimSpace(nodeID)
	if nodeID == "" {
		return ControlLinkSessionPresence{}, false, nil
	}
	sessionID, err := c.client.Get(ctx, c.nodeKey(clusterID, nodeID)).Result()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return ControlLinkSessionPresence{}, false, nil
		}
		return ControlLinkSessionPresence{}, false, err
	}
	payload, err := c.client.Get(ctx, c.sessionKey(clusterID, sessionID)).Bytes()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			_ = c.client.Del(ctx, c.nodeKey(clusterID, nodeID)).Err()
			return ControlLinkSessionPresence{}, false, nil
		}
		return ControlLinkSessionPresence{}, false, err
	}
	var item ControlLinkSessionPresence
	if err := json.Unmarshal(payload, &item); err != nil {
		return ControlLinkSessionPresence{}, false, err
	}
	item = normalizeLoadedSessionPresence(item)
	if !item.ExpiresAt.IsZero() && !time.Now().UTC().Before(item.ExpiresAt) {
		_ = c.RemoveSessionPresence(ctx, clusterID, item.SessionID, item.NodeID)
		return ControlLinkSessionPresence{}, false, nil
	}
	return item, true, nil
}

func (c *redisCoordinator) ListSessionPresence(ctx context.Context, clusterID string) ([]ControlLinkSessionPresence, error) {
	clusterID = strings.TrimSpace(clusterID)
	keys, err := c.scanKeys(ctx, c.sessionPattern(clusterID))
	if err != nil {
		return nil, err
	}
	items := make([]ControlLinkSessionPresence, 0, len(keys))
	now := time.Now().UTC()
	for _, key := range keys {
		payload, err := c.client.Get(ctx, key).Bytes()
		if err != nil {
			if errors.Is(err, redis.Nil) {
				continue
			}
			return nil, err
		}
		var item ControlLinkSessionPresence
		if err := json.Unmarshal(payload, &item); err != nil {
			continue
		}
		item = normalizeLoadedSessionPresence(item)
		if !item.ExpiresAt.IsZero() && !now.Before(item.ExpiresAt) {
			_ = c.RemoveSessionPresence(ctx, item.ClusterID, item.SessionID, item.NodeID)
			continue
		}
		items = append(items, item)
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].ClusterID == items[j].ClusterID {
			if items[i].NodeID == items[j].NodeID {
				return items[i].SessionID < items[j].SessionID
			}
			return items[i].NodeID < items[j].NodeID
		}
		return items[i].ClusterID < items[j].ClusterID
	})
	return items, nil
}

func (c *redisCoordinator) Close() error {
	return c.client.Close()
}

func (l *redisCoordinationLock) Key() string   { return l.key }
func (l *redisCoordinationLock) Token() string { return l.token }

func (l *redisCoordinationLock) Refresh(ctx context.Context, ttl time.Duration) error {
	ttl = chooseLockTTL(ttl, l.coordinator.defaultLockTTL)
	const script = `if redis.call("GET", KEYS[1]) == ARGV[1] then return redis.call("PEXPIRE", KEYS[1], ARGV[2]) else return 0 end`
	ok, err := l.coordinator.client.Eval(ctx, script, []string{l.coordinator.lockName(l.key)}, l.token, ttl.Milliseconds()).Int64()
	if err != nil {
		return err
	}
	if ok == 0 {
		return ErrCoordinationLockHeld
	}
	return nil
}

func (l *redisCoordinationLock) Release(ctx context.Context) error {
	const script = `if redis.call("GET", KEYS[1]) == ARGV[1] then return redis.call("DEL", KEYS[1]) else return 0 end`
	removed, err := l.coordinator.client.Eval(ctx, script, []string{l.coordinator.lockName(l.key)}, l.token).Int64()
	if err != nil {
		return err
	}
	if removed == 0 {
		return ErrCoordinationLockHeld
	}
	return nil
}

func (c *memoryCoordinator) cleanupExpiredLocked(now time.Time) {
	for key, state := range c.locks {
		if !now.Before(state.expiresAt) {
			delete(c.locks, key)
		}
	}
	for key, item := range c.instances {
		if !item.ExpiresAt.IsZero() && !now.Before(item.ExpiresAt) {
			delete(c.instances, key)
		}
	}
	for key, item := range c.sessions {
		if !item.ExpiresAt.IsZero() && !now.Before(item.ExpiresAt) {
			delete(c.sessions, key)
			delete(c.nodeIndex, nodeRegistryKey(item.ClusterID, item.NodeID))
		}
	}
	for key, sessionKey := range c.nodeIndex {
		item, ok := c.sessions[sessionKey]
		if !ok || (!item.ExpiresAt.IsZero() && !now.Before(item.ExpiresAt)) {
			delete(c.nodeIndex, key)
		}
	}
}

func (c *redisCoordinator) scanKeys(ctx context.Context, pattern string) ([]string, error) {
	cursor := uint64(0)
	keys := make([]string, 0)
	for {
		batch, next, err := c.client.Scan(ctx, cursor, pattern, 200).Result()
		if err != nil {
			return nil, err
		}
		keys = append(keys, batch...)
		cursor = next
		if cursor == 0 {
			break
		}
	}
	return keys, nil
}

func (c *redisCoordinator) topicName(topic CoordinationTopic) string {
	return fmt.Sprintf("%s:topic:%s", c.prefix, strings.TrimSpace(string(topic)))
}

func (c *redisCoordinator) lockName(key string) string {
	return fmt.Sprintf("%s:lock:%s", c.prefix, strings.TrimSpace(key))
}

func (c *redisCoordinator) instanceKey(clusterID, instanceID string) string {
	return fmt.Sprintf("%s:cp:instance:%s:%s", c.prefix, strings.TrimSpace(clusterID), strings.TrimSpace(instanceID))
}

func (c *redisCoordinator) instancePattern(clusterID string) string {
	return fmt.Sprintf("%s:cp:instance:%s:*", c.prefix, strings.TrimSpace(clusterID))
}

func (c *redisCoordinator) sessionKey(clusterID, sessionID string) string {
	return fmt.Sprintf("%s:cp:session:%s:%s", c.prefix, strings.TrimSpace(clusterID), strings.TrimSpace(sessionID))
}

func (c *redisCoordinator) sessionPattern(clusterID string) string {
	return fmt.Sprintf("%s:cp:session:%s:*", c.prefix, strings.TrimSpace(clusterID))
}

func (c *redisCoordinator) nodeKey(clusterID, nodeID string) string {
	return fmt.Sprintf("%s:cp:node:%s:%s", c.prefix, strings.TrimSpace(clusterID), strings.TrimSpace(nodeID))
}

func normalizeCoordinationPrefix(prefix string) string {
	prefix = strings.TrimSpace(prefix)
	if prefix == "" {
		return "indie:cluster"
	}
	return strings.TrimSuffix(prefix, ":")
}

func normalizeLockTTL(ttl time.Duration) time.Duration {
	if ttl <= 0 {
		return 15 * time.Second
	}
	return ttl
}

func chooseLockTTL(ttl, fallback time.Duration) time.Duration {
	if ttl > 0 {
		return ttl
	}
	return normalizeLockTTL(fallback)
}

func normalizeCoordinationMessage(msg CoordinationMessage) CoordinationMessage {
	msg.Topic = CoordinationTopic(strings.TrimSpace(string(msg.Topic)))
	msg.Key = strings.TrimSpace(msg.Key)
	msg.ClusterID = strings.TrimSpace(msg.ClusterID)
	msg.NodeID = strings.TrimSpace(msg.NodeID)
	if msg.PublishedAt.IsZero() {
		msg.PublishedAt = time.Now().UTC()
	} else {
		msg.PublishedAt = msg.PublishedAt.UTC()
	}
	return msg
}

func normalizeInstancePresence(item ControlPlaneInstancePresence, ttl time.Duration) (ControlPlaneInstancePresence, error) {
	item.ClusterID = strings.TrimSpace(item.ClusterID)
	item.InstanceID = strings.TrimSpace(item.InstanceID)
	item.ListenAddr = strings.TrimSpace(item.ListenAddr)
	item.Role = strings.TrimSpace(item.Role)
	item.Metadata = cloneStringMap(item.Metadata)
	if item.InstanceID == "" {
		return ControlPlaneInstancePresence{}, errors.New("coordination instance_id is required")
	}
	if item.LastHeartbeat.IsZero() {
		item.LastHeartbeat = time.Now().UTC()
	} else {
		item.LastHeartbeat = item.LastHeartbeat.UTC()
	}
	if item.Role == "" {
		if item.Writable {
			item.Role = "leader"
		} else {
			item.Role = "standby"
		}
	}
	ttl = chooseLockTTL(ttl, 30*time.Second)
	item.ExpiresAt = item.LastHeartbeat.Add(ttl).UTC()
	return item, nil
}

func normalizeLoadedInstancePresence(item ControlPlaneInstancePresence) ControlPlaneInstancePresence {
	item.ClusterID = strings.TrimSpace(item.ClusterID)
	item.InstanceID = strings.TrimSpace(item.InstanceID)
	item.ListenAddr = strings.TrimSpace(item.ListenAddr)
	item.Role = strings.TrimSpace(item.Role)
	item.Metadata = cloneStringMap(item.Metadata)
	if !item.LastHeartbeat.IsZero() {
		item.LastHeartbeat = item.LastHeartbeat.UTC()
	}
	if !item.ExpiresAt.IsZero() {
		item.ExpiresAt = item.ExpiresAt.UTC()
	}
	return item
}

func normalizeSessionPresence(item ControlLinkSessionPresence, ttl time.Duration) (ControlLinkSessionPresence, error) {
	item.ClusterID = strings.TrimSpace(item.ClusterID)
	item.InstanceID = strings.TrimSpace(item.InstanceID)
	item.NodeID = strings.TrimSpace(item.NodeID)
	item.SessionID = strings.TrimSpace(item.SessionID)
	item.Metadata = cloneStringMap(item.Metadata)
	if item.InstanceID == "" {
		return ControlLinkSessionPresence{}, errors.New("coordination session instance_id is required")
	}
	if item.NodeID == "" {
		return ControlLinkSessionPresence{}, errors.New("coordination session node_id is required")
	}
	if item.SessionID == "" {
		return ControlLinkSessionPresence{}, errors.New("coordination session session_id is required")
	}
	if item.ConnectedAt.IsZero() {
		item.ConnectedAt = time.Now().UTC()
	} else {
		item.ConnectedAt = item.ConnectedAt.UTC()
	}
	if item.LastSeenAt.IsZero() {
		item.LastSeenAt = item.ConnectedAt
	} else {
		item.LastSeenAt = item.LastSeenAt.UTC()
	}
	ttl = chooseLockTTL(ttl, 60*time.Second)
	item.ExpiresAt = item.LastSeenAt.Add(ttl).UTC()
	return item, nil
}

func normalizeLoadedSessionPresence(item ControlLinkSessionPresence) ControlLinkSessionPresence {
	item.ClusterID = strings.TrimSpace(item.ClusterID)
	item.InstanceID = strings.TrimSpace(item.InstanceID)
	item.NodeID = strings.TrimSpace(item.NodeID)
	item.SessionID = strings.TrimSpace(item.SessionID)
	item.Metadata = cloneStringMap(item.Metadata)
	if !item.ConnectedAt.IsZero() {
		item.ConnectedAt = item.ConnectedAt.UTC()
	}
	if !item.LastSeenAt.IsZero() {
		item.LastSeenAt = item.LastSeenAt.UTC()
	}
	if !item.ExpiresAt.IsZero() {
		item.ExpiresAt = item.ExpiresAt.UTC()
	}
	return item
}

func instanceRegistryKey(clusterID, instanceID string) string {
	return strings.TrimSpace(clusterID) + "\x00" + strings.TrimSpace(instanceID)
}

func sessionRegistryKey(clusterID, sessionID string) string {
	return strings.TrimSpace(clusterID) + "\x00" + strings.TrimSpace(sessionID)
}

func nodeRegistryKey(clusterID, nodeID string) string {
	return strings.TrimSpace(clusterID) + "\x00" + strings.TrimSpace(nodeID)
}

func cloneInstancePresence(item ControlPlaneInstancePresence) ControlPlaneInstancePresence {
	item.Metadata = cloneStringMap(item.Metadata)
	return item
}

func cloneSessionPresence(item ControlLinkSessionPresence) ControlLinkSessionPresence {
	item.Metadata = cloneStringMap(item.Metadata)
	return item
}

func topicSet(topics ...CoordinationTopic) []CoordinationTopic {
	seen := make(map[CoordinationTopic]struct{}, len(topics))
	out := make([]CoordinationTopic, 0, len(topics))
	for _, topic := range topics {
		topic = CoordinationTopic(strings.TrimSpace(string(topic)))
		if topic == "" {
			continue
		}
		if _, ok := seen[topic]; ok {
			continue
		}
		seen[topic] = struct{}{}
		out = append(out, topic)
	}
	return out
}

func safeCloseCoordinationChannel(ch chan CoordinationMessage) {
	defer func() {
		_ = recover()
	}()
	close(ch)
}

func randomToken() string {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(buf)
}

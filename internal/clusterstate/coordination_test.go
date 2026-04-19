package clusterstate

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	miniredis "github.com/alicebob/miniredis/v2"
)

func TestMemoryCoordinatorPublishSubscribeAndLock(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	coordinator := NewMemoryCoordinator(CoordinationOptions{Prefix: "indie:test", DefaultLockTTL: 2 * time.Second})
	defer coordinator.Close()

	messages, closeSub, err := coordinator.Subscribe(ctx, TopicApprovalDecision, TopicConfigInvalidation)
	if err != nil {
		t.Fatalf("subscribe memory coordination: %v", err)
	}
	defer closeSub()

	payload := json.RawMessage(`{"version":"v2"}`)
	if err := coordinator.Publish(ctx, CoordinationMessage{Topic: TopicConfigInvalidation, Key: "config:v2", Payload: payload}); err != nil {
		t.Fatalf("publish memory coordination: %v", err)
	}
	select {
	case msg := <-messages:
		if msg.Topic != TopicConfigInvalidation || msg.Key != "config:v2" || string(msg.Payload) != string(payload) {
			t.Fatalf("unexpected coordination message: %#v", msg)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for memory coordination message")
	}

	lock, acquired, err := coordinator.TryLock(ctx, "rollout:worker-a", time.Second)
	if err != nil {
		t.Fatalf("acquire memory lock: %v", err)
	}
	if !acquired {
		t.Fatal("expected first memory lock acquisition to succeed")
	}
	if _, acquired, err := coordinator.TryLock(ctx, "rollout:worker-a", time.Second); err != nil || acquired {
		t.Fatalf("expected second memory lock acquisition to fail, acquired=%v err=%v", acquired, err)
	}
	if err := lock.Refresh(ctx, 2*time.Second); err != nil {
		t.Fatalf("refresh memory lock: %v", err)
	}
	if err := lock.Release(ctx); err != nil {
		t.Fatalf("release memory lock: %v", err)
	}
	if _, acquired, err := coordinator.TryLock(ctx, "rollout:worker-a", time.Second); err != nil || !acquired {
		t.Fatalf("expected memory lock reacquisition after release, acquired=%v err=%v", acquired, err)
	}
}

func TestRedisCoordinatorPublishSubscribeAndLock(t *testing.T) {
	mini := miniredis.RunT(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	coordinator, err := NewRedisCoordinator(ctx, CoordinationOptions{
		RedisURL:       "redis://" + mini.Addr() + "/0",
		Prefix:         "indie:test",
		DefaultLockTTL: 2 * time.Second,
	})
	if err != nil {
		t.Fatalf("new redis coordinator: %v", err)
	}
	defer coordinator.Close()

	messages, closeSub, err := coordinator.Subscribe(ctx, TopicRolloutSignal)
	if err != nil {
		t.Fatalf("subscribe redis coordination: %v", err)
	}
	defer closeSub()

	payload := json.RawMessage(`{"state":"draining"}`)
	if err := coordinator.Publish(ctx, CoordinationMessage{Topic: TopicRolloutSignal, Key: "worker-a", ClusterID: "prod-a", Payload: payload}); err != nil {
		t.Fatalf("publish redis coordination: %v", err)
	}
	select {
	case msg := <-messages:
		if msg.Topic != TopicRolloutSignal || msg.Key != "worker-a" || msg.ClusterID != "prod-a" {
			t.Fatalf("unexpected redis coordination message: %#v", msg)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for redis coordination message")
	}

	lock, acquired, err := coordinator.TryLock(ctx, "approval:req-1", time.Second)
	if err != nil {
		t.Fatalf("acquire redis lock: %v", err)
	}
	if !acquired {
		t.Fatal("expected first redis lock acquisition to succeed")
	}
	if _, acquired, err := coordinator.TryLock(ctx, "approval:req-1", time.Second); err != nil || acquired {
		t.Fatalf("expected second redis lock acquisition to fail, acquired=%v err=%v", acquired, err)
	}
	if err := lock.Refresh(ctx, 2*time.Second); err != nil {
		t.Fatalf("refresh redis lock: %v", err)
	}
	if err := lock.Release(ctx); err != nil {
		t.Fatalf("release redis lock: %v", err)
	}
	if _, acquired, err := coordinator.TryLock(ctx, "approval:req-1", time.Second); err != nil || !acquired {
		t.Fatalf("expected redis lock reacquisition after release, acquired=%v err=%v", acquired, err)
	}
}

func TestRedisCoordinatorLockReacquiresAfterTTLExpiryAcrossCoordinators(t *testing.T) {
	mini := miniredis.RunT(t)
	ctx := context.Background()
	opts := CoordinationOptions{RedisURL: "redis://" + mini.Addr() + "/0", Prefix: "indie:test", DefaultLockTTL: 2 * time.Second}
	leader, err := NewRedisCoordinator(ctx, opts)
	if err != nil {
		t.Fatalf("new leader redis coordinator: %v", err)
	}
	follower, err := NewRedisCoordinator(ctx, opts)
	if err != nil {
		t.Fatalf("new follower redis coordinator: %v", err)
	}
	defer leader.Close()
	defer follower.Close()
	if _, acquired, err := leader.TryLock(ctx, "control-plane:leader", 2*time.Second); err != nil || !acquired {
		t.Fatalf("expected leader acquisition to succeed, acquired=%v err=%v", acquired, err)
	}
	if _, acquired, err := follower.TryLock(ctx, "control-plane:leader", 2*time.Second); err != nil || acquired {
		t.Fatalf("expected follower acquisition to fail while ttl active, acquired=%v err=%v", acquired, err)
	}
	mini.FastForward(3 * time.Second)
	if _, acquired, err := follower.TryLock(ctx, "control-plane:leader", 2*time.Second); err != nil || !acquired {
		t.Fatalf("expected follower acquisition after ttl expiry, acquired=%v err=%v", acquired, err)
	}
}

func TestMemoryCoordinatorPresenceRegistry(t *testing.T) {
	ctx := context.Background()
	coordinator := NewMemoryCoordinator(CoordinationOptions{Prefix: "indie:test", DefaultLockTTL: 2 * time.Second})
	defer coordinator.Close()
	runPresenceRegistryAssertions(t, ctx, coordinator)
}

func TestRedisCoordinatorPresenceRegistry(t *testing.T) {
	mini := miniredis.RunT(t)
	ctx := context.Background()
	coordinator, err := NewRedisCoordinator(ctx, CoordinationOptions{
		RedisURL:       "redis://" + mini.Addr() + "/0",
		Prefix:         "indie:test",
		DefaultLockTTL: 2 * time.Second,
	})
	if err != nil {
		t.Fatalf("new redis coordinator: %v", err)
	}
	defer coordinator.Close()
	runPresenceRegistryAssertions(t, ctx, coordinator)
}

func runPresenceRegistryAssertions(t *testing.T, ctx context.Context, coordinator Coordinator) {
	t.Helper()
	inst, err := coordinator.UpsertInstancePresence(ctx, ControlPlaneInstancePresence{
		ClusterID:     "cluster-prod",
		InstanceID:    "cp-a",
		ListenAddr:    "127.0.0.1:17820",
		Writable:      true,
		LastHeartbeat: time.Now().UTC(),
		Metadata:      map[string]string{"coordination_driver": string(coordinator.BackendKind())},
	}, 3*time.Second)
	if err != nil {
		t.Fatalf("upsert instance presence: %v", err)
	}
	if inst.InstanceID != "cp-a" || !inst.Writable {
		t.Fatalf("unexpected instance presence: %#v", inst)
	}
	instances, err := coordinator.ListInstancePresence(ctx, "cluster-prod")
	if err != nil {
		t.Fatalf("list instance presence: %v", err)
	}
	if len(instances) != 1 || instances[0].InstanceID != "cp-a" {
		t.Fatalf("unexpected instances: %#v", instances)
	}

	session, err := coordinator.UpsertSessionPresence(ctx, ControlLinkSessionPresence{
		ClusterID:   "cluster-prod",
		InstanceID:  "cp-a",
		NodeID:      "worker-a",
		SessionID:   "sess-1",
		ConnectedAt: time.Now().UTC(),
		LastSeenAt:  time.Now().UTC(),
		Metadata:    map[string]string{"protocol": "openai"},
	}, 3*time.Second)
	if err != nil {
		t.Fatalf("upsert session presence: %v", err)
	}
	if session.NodeID != "worker-a" || session.InstanceID != "cp-a" {
		t.Fatalf("unexpected session presence: %#v", session)
	}
	loaded, ok, err := coordinator.GetSessionPresenceByNode(ctx, "cluster-prod", "worker-a")
	if err != nil {
		t.Fatalf("get session by node: %v", err)
	}
	if !ok || loaded.SessionID != "sess-1" || loaded.InstanceID != "cp-a" {
		t.Fatalf("unexpected session lookup: ok=%v item=%#v", ok, loaded)
	}
	allSessions, err := coordinator.ListSessionPresence(ctx, "cluster-prod")
	if err != nil {
		t.Fatalf("list session presence: %v", err)
	}
	if len(allSessions) != 1 || allSessions[0].NodeID != "worker-a" {
		t.Fatalf("unexpected sessions: %#v", allSessions)
	}
	if err := coordinator.RemoveSessionPresence(ctx, "cluster-prod", "sess-1", "worker-a"); err != nil {
		t.Fatalf("remove session presence: %v", err)
	}
	if _, ok, err := coordinator.GetSessionPresenceByNode(ctx, "cluster-prod", "worker-a"); err != nil || ok {
		t.Fatalf("expected session removal, ok=%v err=%v", ok, err)
	}
	if err := coordinator.RemoveInstancePresence(ctx, "cluster-prod", "cp-a"); err != nil {
		t.Fatalf("remove instance presence: %v", err)
	}
	instances, err = coordinator.ListInstancePresence(ctx, "cluster-prod")
	if err != nil {
		t.Fatalf("list instance presence after removal: %v", err)
	}
	if len(instances) != 0 {
		t.Fatalf("expected no instances after removal, got %#v", instances)
	}
}

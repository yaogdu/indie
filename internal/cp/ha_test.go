package cp

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"indie/internal/clusterstate"
	"indie/internal/enterprise"
)

func TestControlPlaneWriteLeaderGatesMutations(t *testing.T) {
	stores, closeStores := newTestControlPlaneStores(t)
	defer closeStores()

	coordinator := clusterstate.NewMemoryCoordinator(clusterstate.CoordinationOptions{Prefix: "indie:test", DefaultLockTTL: 2 * time.Second})
	defer coordinator.Close()
	profile := clusterstate.CoordinationProfileFor(coordinator, clusterstate.CoordinationOptions{Prefix: "indie:test", DefaultLockTTL: 2 * time.Second})
	runtimeStore := NewMemoryRuntimeStore()
	policyYAML := readDefaultPolicyYAML(t)

	serverA := NewServer(Options{AccessToken: "cp-token", ClusterID: "cluster-prod", Stores: stores, RuntimeStore: runtimeStore, Coordinator: coordinator, CoordinationProfile: profile, InstanceID: "cp-a", WriteLeaseTTL: 2 * time.Second, Now: func() time.Time { return time.Now().UTC() }})
	serverB := NewServer(Options{AccessToken: "cp-token", ClusterID: "cluster-prod", Stores: stores, RuntimeStore: runtimeStore, Coordinator: coordinator, CoordinationProfile: profile, InstanceID: "cp-b", WriteLeaseTTL: 2 * time.Second, Now: func() time.Time { return time.Now().UTC() }})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	serverA.startHA(ctx)
	serverB.startHA(ctx)

	leader, standby := waitForLeaderAndStandby(t, serverA, serverB)
	standbyReq := httptest.NewRequest(http.MethodPost, "/api/v1/policies/drafts", bytes.NewReader(mustJSONBytes(policyDraftRequest{DraftID: "draft-a", YAMLContent: policyYAML})))
	standbyReq.Header.Set("Authorization", "Bearer cp-token")
	standbyRes := httptest.NewRecorder()
	standby.buildMux().ServeHTTP(standbyRes, standbyReq)
	if standbyRes.Code != http.StatusConflict {
		t.Fatalf("expected standby write conflict, got %d body=%s", standbyRes.Code, standbyRes.Body.String())
	}

	leaderReq := httptest.NewRequest(http.MethodPost, "/api/v1/policies/drafts", bytes.NewReader(mustJSONBytes(policyDraftRequest{DraftID: "draft-a", YAMLContent: policyYAML})))
	leaderReq.Header.Set("Authorization", "Bearer cp-token")
	leaderRes := httptest.NewRecorder()
	leader.buildMux().ServeHTTP(leaderRes, leaderReq)
	if leaderRes.Code != http.StatusOK {
		t.Fatalf("expected leader write success, got %d body=%s", leaderRes.Code, leaderRes.Body.String())
	}
}

func TestRemotePolicyPublishHandoffAcrossControlPlaneInstances(t *testing.T) {
	stores, closeStores := newTestControlPlaneStores(t)
	defer closeStores()
	root := repoRootFromTestFile(t)
	policyYAML := readDefaultPolicyYAML(t)
	keyDir := t.TempDir()

	coordinator := clusterstate.NewMemoryCoordinator(clusterstate.CoordinationOptions{Prefix: "indie:test", DefaultLockTTL: 2 * time.Second})
	defer coordinator.Close()
	profile := clusterstate.CoordinationProfileFor(coordinator, clusterstate.CoordinationOptions{Prefix: "indie:test", DefaultLockTTL: 2 * time.Second})
	runtimeStore := NewMemoryRuntimeStore()
	nowFn := func() time.Time { return time.Now().UTC() }

	serverA := NewServer(Options{AccessToken: "cp-token", ClusterID: "cluster-prod", Stores: stores, RuntimeStore: runtimeStore, Coordinator: coordinator, CoordinationProfile: profile, InstanceID: "cp-a", WriteLeaseTTL: 2 * time.Second, PolicySigningKeyPath: filepath.Join(keyDir, "cp-signing-key-a.json"), PolicySigningKID: "cp-a", PolicyPublicKeysPath: filepath.Join(keyDir, "cp-public-keys.json"), Now: nowFn})
	serverB := NewServer(Options{AccessToken: "cp-token", ClusterID: "cluster-prod", Stores: stores, RuntimeStore: runtimeStore, Coordinator: coordinator, CoordinationProfile: profile, InstanceID: "cp-b", WriteLeaseTTL: 2 * time.Second, PolicySigningKeyPath: filepath.Join(keyDir, "cp-signing-key-b.json"), PolicySigningKID: "cp-b", PolicyPublicKeysPath: filepath.Join(keyDir, "cp-public-keys.json"), Now: nowFn})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	serverA.startHA(ctx)
	serverB.startHA(ctx)

	leader, standby := waitForLeaderAndStandby(t, serverA, serverB)
	owner := standby
	conn := connectControlLink(t, owner.buildMux(), owner.webSocketPath, urlValues(
		"node_id", "worker-a",
		"cluster_id", "cluster-prod",
		"deployment_mode", "clustered-active-active",
		"version", "v1.2.3",
		"session_id", "sess-remote",
	), "cp-token")
	defer conn.Close()
	eventually(t, 2*time.Second, "session ownership registered", func() bool {
		item, ok, err := leader.sessionPresenceByNode(context.Background(), "worker-a")
		return err == nil && ok && item.InstanceID == owner.selfInstanceID()
	})

	publishCh := make(chan enterprise.PolicyEnvelope, 1)
	go func() {
		frame, err := conn.ReadFrame()
		if err != nil {
			return
		}
		var msg enterprise.ControlMessage
		if json.Unmarshal(frame.payload, &msg) != nil || msg.Type != enterprise.MessageTypePolicyUpdate {
			return
		}
		var env enterprise.PolicyEnvelope
		if json.Unmarshal(msg.Payload, &env) != nil {
			return
		}
		publishCh <- env
	}()

	publishResp, err := runPostPolicyPublish(leader.buildMux(), "cp-token", policyPublishRequest{DraftID: "remote-handoff", YAMLContent: policyYAML, Source: filepath.Join(root, "policy.default.yaml")})
	if err != nil {
		t.Fatalf("publish request failed: %v", err)
	}
	if len(publishResp.Deliveries) != 1 || publishResp.Deliveries[0].Status != "QUEUED" {
		t.Fatalf("expected queued remote delivery, got %#v", publishResp.Deliveries)
	}

	var env enterprise.PolicyEnvelope
	select {
	case env = <-publishCh:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for remote publish handoff")
	}
	eventually(t, 2*time.Second, "remote delivery sent", func() bool {
		items, err := runtimeStore.ListPublishDeliveries(publishResp.Published.Version, 10)
		return err == nil && len(items) == 1 && items[0].Status == "SENT"
	})

	ackRaw, err := json.Marshal(enterprise.PolicyAckPayload{Version: env.Version, VersionLabel: publishResp.Published.Version, JTI: env.JTI, Status: "APPLIED", NodeID: "worker-a", AppliedAtUnix: time.Now().UTC().Unix()})
	if err != nil {
		t.Fatalf("marshal ack payload: %v", err)
	}
	ackMsg, err := json.Marshal(enterprise.ControlMessage{Type: enterprise.MessageTypePolicyAck, Payload: ackRaw})
	if err != nil {
		t.Fatalf("marshal ack message: %v", err)
	}
	if err := conn.WriteText(ackMsg); err != nil {
		t.Fatalf("write ack message: %v", err)
	}
	eventually(t, 2*time.Second, "remote delivery applied", func() bool {
		items, err := runtimeStore.ListPublishDeliveries(publishResp.Published.Version, 10)
		return err == nil && len(items) == 1 && items[0].Status == "APPLIED"
	})
}

func TestControlPlaneHAEndpointReportsInstancesAndSessions(t *testing.T) {
	stores, closeStores := newTestControlPlaneStores(t)
	defer closeStores()
	coordinator := clusterstate.NewMemoryCoordinator(clusterstate.CoordinationOptions{Prefix: "indie:test", DefaultLockTTL: 2 * time.Second})
	defer coordinator.Close()
	profile := clusterstate.CoordinationProfileFor(coordinator, clusterstate.CoordinationOptions{Prefix: "indie:test", DefaultLockTTL: 2 * time.Second})
	server := NewServer(Options{AccessToken: "cp-token", ClusterID: "cluster-prod", Stores: stores, RuntimeStore: NewMemoryRuntimeStore(), Coordinator: coordinator, CoordinationProfile: profile, InstanceID: "cp-a", WriteLeaseTTL: 2 * time.Second, Now: func() time.Time { return time.Now().UTC() }})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	server.startHA(ctx)

	_, err := coordinator.UpsertSessionPresence(ctx, clusterstate.ControlLinkSessionPresence{ClusterID: "cluster-prod", InstanceID: "cp-a", NodeID: "worker-a", SessionID: "sess-a", ConnectedAt: time.Now().UTC(), LastSeenAt: time.Now().UTC()}, 30*time.Second)
	if err != nil {
		t.Fatalf("upsert session presence: %v", err)
	}
	var resp controlPlaneHAResponse
	eventually(t, 2*time.Second, "ha response convergence", func() bool {
		var buildErr error
		resp, buildErr = server.buildControlPlaneHAResponse(context.Background())
		return buildErr == nil && resp.InstanceCount == 1 && resp.SessionCount == 1 && resp.WritableInstanceID == "cp-a" && len(resp.Instances) == 1 && resp.Instances[0].SessionCount == 1
	})
}

func waitForLeaderAndStandby(t *testing.T, a, b *Server) (*Server, *Server) {
	t.Helper()
	var leader *Server
	var standby *Server
	eventually(t, 2*time.Second, "leader election", func() bool {
		aWritable := a.ha.isWritable()
		bWritable := b.ha.isWritable()
		if aWritable == bWritable {
			return false
		}
		if aWritable {
			leader, standby = a, b
		} else {
			leader, standby = b, a
		}
		return true
	})
	return leader, standby
}

func readDefaultPolicyYAML(t *testing.T) string {
	t.Helper()
	root := repoRootFromTestFile(t)
	data, err := os.ReadFile(filepath.Join(root, "policy.default.yaml"))
	if err != nil {
		t.Fatalf("read default policy: %v", err)
	}
	return string(data)
}

func urlValues(parts ...string) url.Values {
	out := make(url.Values, len(parts)/2)
	for i := 0; i+1 < len(parts); i += 2 {
		out[parts[i]] = []string{parts[i+1]}
	}
	return out
}

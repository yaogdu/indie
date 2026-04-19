package cp

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"gopkg.in/yaml.v3"

	"indie/internal/audit"
	"indie/internal/clusterstate"
	"indie/internal/config"
	"indie/internal/enterprise"
	"indie/internal/model"
)

type testWSConn struct {
	conn net.Conn
	br   *bufio.Reader
	mu   sync.Mutex
}

type hijackResponseWriter struct {
	header     http.Header
	statusCode int
	body       bytes.Buffer
	serverConn net.Conn
	clientConn net.Conn
	rw         *bufio.ReadWriter
}

func TestControlLinkAuthAndRegistration(t *testing.T) {
	stores, closeStores := newTestControlPlaneStores(t)
	defer closeStores()

	server := NewServer(Options{
		AccessToken: "cp-token",
		ClusterID:   "cluster-prod",
		Stores:      stores,
		Now:         func() time.Time { return time.Now().UTC() },
	})
	mux := server.buildMux()

	unauthReq := newControlLinkRequest(server.webSocketPath, url.Values{
		"node_id":    []string{"worker-a"},
		"session_id": []string{"sess-a"},
	})
	unauthRes := httptest.NewRecorder()
	mux.ServeHTTP(unauthRes, unauthReq)
	if unauthRes.Code != http.StatusUnauthorized {
		t.Fatalf("expected unauthorized handshake status 401, got %d body=%s", unauthRes.Code, unauthRes.Body.String())
	}

	conn := connectControlLink(t, mux, server.webSocketPath, url.Values{
		"node_id":             []string{"worker-a"},
		"cluster_id":          []string{"cluster-prod"},
		"deployment_mode":     []string{"clustered-active-active"},
		"version":             []string{"v1.2.3"},
		"listen_addrs":        []string{"127.0.0.1:17800,127.0.0.1:17780"},
		"channels":            []string{"l_http,c_https"},
		"meta_console_listen": []string{"127.0.0.1:17800"},
		"session_id":          []string{"sess-a"},
	}, "cp-token")
	defer conn.Close()

	eventually(t, 2*time.Second, "node registration", func() bool {
		node, ok, err := stores.Nodes.Get("worker-a")
		if err != nil || !ok {
			return false
		}
		if node.State != clusterstate.NodeStateReady || !node.Ready {
			return false
		}
		if node.Metadata["control_link_path"] != server.webSocketPath {
			return false
		}
		if node.Metadata["console_listen"] != "127.0.0.1:17800" {
			return false
		}
		return len(node.Channels) == 2 && len(node.ListenAddrs) == 2
	})

	snapshot := server.sessionSnapshot()
	if snapshot["worker-a"].SessionID != "sess-a" {
		t.Fatalf("expected active session sess-a, got %#v", snapshot["worker-a"])
	}

	overview := getControlPlaneOverview(t, mux, "cp-token")
	if overview.ConnectedNodes != 1 || overview.HealthyNodes != 1 {
		t.Fatalf("unexpected overview connectivity counts: %#v", overview)
	}
	if overview.WebSocketPath != "/ws/control" {
		t.Fatalf("expected websocket path /ws/control, got %#v", overview.WebSocketPath)
	}
	if len(overview.AuditIngestPaths) != 2 || overview.AuditIngestPaths[1] != "/ws/api/v1/audit/ingest" {
		t.Fatalf("expected derived audit ingest path, got %#v", overview.AuditIngestPaths)
	}
}

func TestControlLinkReconnectReplacesSessionWithoutMarkingNodeStale(t *testing.T) {
	stores, closeStores := newTestControlPlaneStores(t)
	defer closeStores()

	server := NewServer(Options{
		AccessToken: "cp-token",
		ClusterID:   "cluster-prod",
		Stores:      stores,
		StaleAfter:  5 * time.Second,
		Now:         func() time.Time { return time.Now().UTC() },
	})
	mux := server.buildMux()
	baseQuery := url.Values{
		"node_id":         []string{"worker-a"},
		"cluster_id":      []string{"cluster-prod"},
		"deployment_mode": []string{"clustered-active-active"},
		"version":         []string{"v1.2.3"},
	}

	q1 := cloneValues(baseQuery)
	q1.Set("session_id", "sess-1")
	conn1 := connectControlLink(t, mux, server.webSocketPath, q1, "cp-token")
	defer conn1.Close()
	eventually(t, 2*time.Second, "first session connect", func() bool {
		return server.sessionSnapshot()["worker-a"].SessionID == "sess-1"
	})
	go func() {
		for {
			if _, err := conn1.ReadFrame(); err != nil {
				return
			}
		}
	}()

	q2 := cloneValues(baseQuery)
	q2.Set("session_id", "sess-2")
	conn2 := connectControlLink(t, mux, server.webSocketPath, q2, "cp-token")
	defer conn2.Close()
	eventually(t, 2*time.Second, "reconnect session replace", func() bool {
		node, ok, err := stores.Nodes.Get("worker-a")
		if err != nil || !ok {
			return false
		}
		current := server.sessionSnapshot()["worker-a"]
		return current.SessionID == "sess-2" && node.State == clusterstate.NodeStateReady && node.Ready
	})

	time.Sleep(150 * time.Millisecond)
	node, ok, err := stores.Nodes.Get("worker-a")
	if err != nil || !ok {
		t.Fatalf("get node after reconnect: ok=%v err=%v", ok, err)
	}
	if node.State == clusterstate.NodeStateStale {
		t.Fatalf("expected replaced old session not to mark node stale, got %#v", node)
	}

	if err := conn2.Close(); err != nil {
		t.Fatalf("close latest websocket: %v", err)
	}
	eventually(t, 2*time.Second, "latest session disconnect marks stale", func() bool {
		node, ok, err := stores.Nodes.Get("worker-a")
		if err != nil || !ok {
			return false
		}
		_, connected := server.sessionSnapshot()["worker-a"]
		return !connected && node.State == clusterstate.NodeStateStale
	})
}

func TestPolicyPublishSendsEnvelopeAndRecordsAck(t *testing.T) {
	stores, closeStores := newTestControlPlaneStores(t)
	defer closeStores()
	root := repoRootFromTestFile(t)
	policyYAML, err := os.ReadFile(filepath.Join(root, "policy.default.yaml"))
	if err != nil {
		t.Fatalf("read default policy: %v", err)
	}
	keyDir := t.TempDir()

	server := NewServer(Options{
		AccessToken:          "cp-token",
		ClusterID:            "cluster-prod",
		Stores:               stores,
		RuntimeStore:         NewMemoryRuntimeStore(),
		PolicySigningKeyPath: filepath.Join(keyDir, "cp-signing-key.json"),
		PolicySigningKID:     "cp-test",
		PolicyPublicKeysPath: filepath.Join(keyDir, "cp-public-keys.json"),
		PublishAckTimeout:    5 * time.Second,
		Now:                  func() time.Time { return time.Now().UTC() },
	})
	mux := server.buildMux()

	conn := connectControlLink(t, mux, server.webSocketPath, url.Values{
		"node_id":         []string{"worker-a"},
		"cluster_id":      []string{"cluster-prod"},
		"deployment_mode": []string{"clustered-active-active"},
		"version":         []string{"v1.2.3"},
		"session_id":      []string{"sess-publish"},
	}, "cp-token")
	defer conn.Close()
	eventually(t, 2*time.Second, "publish session connect", func() bool {
		return server.sessionSnapshot()["worker-a"].SessionID == "sess-publish"
	})

	publishCh := make(chan policyPublishResponse, 1)
	errCh := make(chan error, 1)
	go func() {
		resp, err := runPostPolicyPublish(mux, "cp-token", policyPublishRequest{
			YAMLContent: string(policyYAML),
			Source:      "test-suite",
			Metadata:    map[string]string{"scope": "integration"},
		})
		if err != nil {
			errCh <- err
			return
		}
		publishCh <- resp
	}()

	frame, err := conn.ReadFrame()
	if err != nil {
		t.Fatalf("read publish websocket frame: %v", err)
	}
	if frame.opcode != wsOpcodeText {
		t.Fatalf("expected text frame, got %#v", frame)
	}
	var msg enterprise.ControlMessage
	if err := json.Unmarshal(frame.payload, &msg); err != nil {
		t.Fatalf("decode control message: %v", err)
	}
	if msg.Type != enterprise.MessageTypePolicyUpdate {
		t.Fatalf("expected policy.update, got %#v", msg)
	}
	var env enterprise.PolicyEnvelope
	if err := json.Unmarshal(msg.Payload, &env); err != nil {
		t.Fatalf("decode policy envelope: %v", err)
	}
	if env.JTI == "" || env.Signature == "" || env.Version != 1 {
		t.Fatalf("unexpected policy envelope: %#v", env)
	}
	var publishResp policyPublishResponse
	select {
	case err := <-errCh:
		t.Fatalf("publish request failed: %v", err)
	case publishResp = <-publishCh:
	}
	if publishResp.Published.Version != "policy-v001" || publishResp.Published.Sequence != 1 {
		t.Fatalf("unexpected published version: %#v", publishResp.Published)
	}
	if len(publishResp.Deliveries) != 1 || publishResp.Deliveries[0].Status != "SENT" {
		t.Fatalf("expected one sent delivery, got %#v", publishResp.Deliveries)
	}
	if _, err := os.Stat(filepath.Join(keyDir, "cp-public-keys.json")); err != nil {
		t.Fatalf("expected public key file to be written: %v", err)
	}

	ackRaw, err := json.Marshal(enterprise.PolicyAckPayload{
		Version:       env.Version,
		VersionLabel:  publishResp.Published.Version,
		JTI:           env.JTI,
		Status:        "APPLIED",
		NodeID:        "worker-a",
		AppliedAtUnix: time.Now().UTC().Unix(),
	})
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

	eventually(t, 2*time.Second, "delivery ack", func() bool {
		items, err := server.runtimeStore.ListPublishDeliveries(publishResp.Published.Version, 10)
		if err != nil || len(items) != 1 {
			return false
		}
		return items[0].Status == "APPLIED" && items[0].AckedAt.Unix() > 0
	})

	deliveries := getPublishDeliveries(t, mux, "cp-token", publishResp.Published.Version)
	if len(deliveries.Items) != 1 || deliveries.Items[0].Status != "APPLIED" {
		t.Fatalf("expected applied delivery via API, got %#v", deliveries)
	}
	detail := getNodeDetail(t, mux, "cp-token", "worker-a")
	if detail.Item.PolicyVersion != publishResp.Published.Version || detail.Item.PolicyPublishStatus != "APPLIED" {
		t.Fatalf("expected node detail to include applied policy state, got %#v", detail.Item)
	}
}

func TestAuditIngestIsIdempotentAndUpdatesOverview(t *testing.T) {
	stores, closeStores := newTestControlPlaneStores(t)
	defer closeStores()

	server := NewServer(Options{
		AccessToken:       "cp-token",
		ClusterID:         "cluster-prod",
		Stores:            stores,
		RuntimeStore:      NewMemoryRuntimeStore(),
		AuditIngestPath:   "/api/v1/audit/ingest",
		WebSocketPath:     "/ws/control",
		PublishAckTimeout: 5 * time.Second,
		Now:               func() time.Time { return time.Now().UTC() },
	})
	mux := server.buildMux()

	eventPayload, err := json.Marshal(model.AuditEvent{
		RequestID: "evt-1",
		SessionID: "sess-a",
		Repo:      "/tmp/demo",
		NodeID:    "worker-a",
		Method:    "tools/call",
		ToolName:  "shell_exec",
		Decision:  model.Deny,
		Reason:    "SEC-001",
	})
	if err != nil {
		t.Fatalf("marshal audit payload: %v", err)
	}
	first := postAuditIngest(t, mux, server.auditIngestPaths()[1], "cp-token", auditIngestRequest{
		Records: []auditIngestRecord{{EventHash: "hash-1", EventUUID: "uuid-1", Payload: eventPayload}},
	})
	if first.Accepted != 1 || first.Duplicates != 0 || first.Rejected != 0 || len(first.AckedHashes) != 1 {
		t.Fatalf("unexpected first ingest response: %#v", first)
	}
	second := postAuditIngest(t, mux, server.auditIngestPaths()[1], "cp-token", auditIngestRequest{
		Records: []auditIngestRecord{{EventHash: "hash-1", EventUUID: "uuid-1", Payload: eventPayload}},
	})
	if second.Accepted != 0 || second.Duplicates != 1 || second.Rejected != 0 || len(second.AckedHashes) != 1 {
		t.Fatalf("unexpected duplicate ingest response: %#v", second)
	}

	eventually(t, 2*time.Second, "single accepted audit event", func() bool {
		items, err := stores.Audit.ListRecent(20)
		if err != nil {
			return false
		}
		count := 0
		for _, item := range items {
			if item.RequestID == "evt-1" {
				count++
			}
		}
		return count == 1
	})

	overview := getControlPlaneOverview(t, mux, "cp-token")
	if overview.AuditIngestStatus == nil {
		t.Fatalf("expected audit ingest status in overview")
	}
	if overview.AuditIngestStatus.LastBatchSize != 1 || overview.AuditIngestStatus.LastAcked != 1 {
		t.Fatalf("unexpected audit ingest status: %#v", overview.AuditIngestStatus)
	}
}

func TestOpenServerFromConfigUsesControlPlaneDefaults(t *testing.T) {
	root := repoRootFromTestFile(t)
	tmp := t.TempDir()
	cfg := defaultControlPlaneConfigForTest(root, tmp)
	configPath := filepath.Join(tmp, "indie.yaml")
	writeControlPlaneConfigFixture(t, configPath, cfg)

	server, closeFn, err := OpenServerFromConfig(configPath, cfg)
	if err != nil {
		t.Fatalf("open control-plane server from config: %v", err)
	}
	defer closeFn()
	if server.addr != cfg.ControlPlane.Listen {
		t.Fatalf("expected listen from config, got %q", server.addr)
	}
	if server.publishAckTimeout != cfg.ControlPlanePublishAckTimeout() {
		t.Fatalf("expected publish ack timeout %s, got %s", cfg.ControlPlanePublishAckTimeout(), server.publishAckTimeout)
	}
	if server.webSocketPath != cfg.ControlPlane.WebSocketPath {
		t.Fatalf("expected websocket path %q, got %q", cfg.ControlPlane.WebSocketPath, server.webSocketPath)
	}
	if server.auditIngestPath != cfg.ControlPlane.AuditIngestPath {
		t.Fatalf("expected audit ingest path %q, got %q", cfg.ControlPlane.AuditIngestPath, server.auditIngestPath)
	}

	readyReq := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	readyRes := httptest.NewRecorder()
	server.buildMux().ServeHTTP(readyRes, readyReq)
	if readyRes.Code != http.StatusOK {
		t.Fatalf("expected readyz 200, got %d body=%s", readyRes.Code, readyRes.Body.String())
	}
}

func newTestControlPlaneStores(t *testing.T) (*clusterstate.Stores, func()) {
	t.Helper()
	auditLogger, err := audit.NewLogger(filepath.Join(t.TempDir(), "audit.db"), 32, 7, 1)
	if err != nil {
		t.Fatalf("create audit logger: %v", err)
	}
	stores := &clusterstate.Stores{
		Audit:          clusterstate.NewAuditAdapter(auditLogger, clusterstate.BackendSQLite),
		ConfigVersions: clusterstate.NewMemoryConfigVersionStore(),
		Nodes:          clusterstate.NewMemoryNodeRegistry(),
	}
	return stores, func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := auditLogger.Close(ctx); err != nil {
			t.Fatalf("close audit logger: %v", err)
		}
	}
}

func defaultControlPlaneConfigForTest(root, tmp string) config.Config {
	cfg := config.Default()
	cfg.Pricing.File = filepath.Join(root, "pricing.json")
	cfg.Audit.SQLitePath = filepath.Join(tmp, "audit.db")
	cfg.Storage.SharedState.Driver = "sqlite"
	cfg.Storage.SharedState.SQLitePath = filepath.Join(tmp, "shared-state.db")
	cfg.ControlPlane.Listen = "127.0.0.1:17820"
	cfg.ControlPlane.AccessToken = "cp-token"
	cfg.ControlPlane.PolicySigningKeyPath = filepath.Join(tmp, "cp-signing-key.json")
	cfg.Enterprise.Policy.PublicKeysPath = filepath.Join(tmp, "cp-public-keys.json")
	cfg.Deployment.ClusterID = "cluster-prod"
	return cfg
}

func writeControlPlaneConfigFixture(t *testing.T, path string, cfg config.Config) {
	t.Helper()
	raw, err := yaml.Marshal(&cfg)
	if err != nil {
		t.Fatalf("marshal control-plane config fixture: %v", err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatalf("write control-plane config fixture: %v", err)
	}
}

func getControlPlaneOverview(t *testing.T, mux http.Handler, token string) clusterOverview {
	t.Helper()
	var overview clusterOverview
	getJSONWithToken(t, mux, "/api/v1/cluster/overview", token, &overview)
	return overview
}

func getNodeDetail(t *testing.T, mux http.Handler, token, nodeID string) clusterNodeDetailResponse {
	t.Helper()
	var detail clusterNodeDetailResponse
	getJSONWithToken(t, mux, "/api/v1/cluster/nodes/"+nodeID, token, &detail)
	return detail
}

func getPublishDeliveries(t *testing.T, mux http.Handler, token, version string) publishDeliveryListResponse {
	t.Helper()
	var out publishDeliveryListResponse
	getJSONWithToken(t, mux, "/api/v1/policies/deliveries?version="+url.QueryEscape(version), token, &out)
	return out
}

func runPostPolicyPublish(mux http.Handler, token string, payload policyPublishRequest) (policyPublishResponse, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return policyPublishResponse{}, err
	}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/policies/publish", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	res := httptest.NewRecorder()
	mux.ServeHTTP(res, req)
	if res.Code != http.StatusOK {
		return policyPublishResponse{}, fmt.Errorf("publish status=%d body=%s", res.Code, res.Body.String())
	}
	var out policyPublishResponse
	if err := json.Unmarshal(res.Body.Bytes(), &out); err != nil {
		return policyPublishResponse{}, err
	}
	return out, nil
}

func postAuditIngest(t *testing.T, mux http.Handler, ingestPath, token string, payload auditIngestRequest) auditIngestResponse {
	t.Helper()
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal audit ingest request: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, ingestPath, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	res := httptest.NewRecorder()
	mux.ServeHTTP(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("expected audit ingest 200, got %d body=%s", res.Code, res.Body.String())
	}
	var out auditIngestResponse
	if err := json.Unmarshal(res.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode audit ingest response: %v", err)
	}
	return out
}

func getJSONWithToken(t *testing.T, mux http.Handler, target, token string, out any) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, target, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	res := httptest.NewRecorder()
	mux.ServeHTTP(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("expected 200 from %s, got %d body=%s", target, res.Code, res.Body.String())
	}
	if err := json.Unmarshal(res.Body.Bytes(), out); err != nil {
		t.Fatalf("decode response from %s: %v", target, err)
	}
}

func newControlLinkRequest(wsPath string, query url.Values) *http.Request {
	target := wsPath
	if encoded := query.Encode(); encoded != "" {
		target += "?" + encoded
	}
	req := httptest.NewRequest(http.MethodGet, target, nil)
	req.RemoteAddr = "127.0.0.1:34567"
	req.Header.Set("Connection", "Upgrade")
	req.Header.Set("Upgrade", "websocket")
	req.Header.Set("Sec-WebSocket-Version", "13")
	req.Header.Set("Sec-WebSocket-Key", randomSecKey())
	return req
}

func connectControlLink(t *testing.T, mux http.Handler, wsPath string, query url.Values, token string) *testWSConn {
	t.Helper()
	req := newControlLinkRequest(wsPath, query)
	if strings.TrimSpace(token) != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	hw := newHijackResponseWriter()
	go mux.ServeHTTP(hw, req)

	br := bufio.NewReader(hw.clientConn)
	resp, err := http.ReadResponse(br, req)
	if err != nil {
		t.Fatalf("read websocket handshake: %v", err)
	}
	if resp.StatusCode != http.StatusSwitchingProtocols {
		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		t.Fatalf("expected websocket 101, got %d body=%s", resp.StatusCode, string(body))
	}
	if strings.TrimSpace(resp.Header.Get("Sec-WebSocket-Accept")) != wsAcceptValue(req.Header.Get("Sec-WebSocket-Key")) {
		t.Fatalf("unexpected websocket accept header: %#v", resp.Header)
	}
	return &testWSConn{conn: hw.clientConn, br: br}
}

func newHijackResponseWriter() *hijackResponseWriter {
	serverConn, clientConn := net.Pipe()
	return &hijackResponseWriter{
		header:     make(http.Header),
		serverConn: serverConn,
		clientConn: clientConn,
		rw:         bufio.NewReadWriter(bufio.NewReader(serverConn), bufio.NewWriter(serverConn)),
	}
}

func (w *hijackResponseWriter) Header() http.Header {
	return w.header
}

func (w *hijackResponseWriter) WriteHeader(statusCode int) {
	w.statusCode = statusCode
}

func (w *hijackResponseWriter) Write(data []byte) (int, error) {
	if w.statusCode == 0 {
		w.statusCode = http.StatusOK
	}
	return w.body.Write(data)
}

func (w *hijackResponseWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	return w.serverConn, w.rw, nil
}

func (c *testWSConn) Close() error {
	if c == nil || c.conn == nil {
		return nil
	}
	return c.conn.Close()
}

func (c *testWSConn) WriteText(payload []byte) error {
	return c.writeFrame(wsOpcodeText, payload)
}

func (c *testWSConn) writeFrame(op wsOpcode, payload []byte) error {
	if len(payload) > math.MaxInt32 {
		return fmt.Errorf("payload too large")
	}
	c.mu.Lock()
	defer c.mu.Unlock()

	header := make([]byte, 2, 14)
	header[0] = 0x80 | byte(op)
	maskBit := byte(0x80)
	n := len(payload)
	switch {
	case n <= 125:
		header[1] = maskBit | byte(n)
	case n <= 65535:
		header[1] = maskBit | 126
		header = append(header, 0, 0)
		binary.BigEndian.PutUint16(header[len(header)-2:], uint16(n))
	default:
		header[1] = maskBit | 127
		header = append(header, make([]byte, 8)...)
		binary.BigEndian.PutUint64(header[len(header)-8:], uint64(n))
	}
	maskKey := make([]byte, 4)
	if _, err := rand.Read(maskKey); err != nil {
		return err
	}
	header = append(header, maskKey...)
	masked := make([]byte, n)
	for i := 0; i < n; i++ {
		masked[i] = payload[i] ^ maskKey[i%4]
	}
	if _, err := c.conn.Write(header); err != nil {
		return err
	}
	if n == 0 {
		return nil
	}
	_, err := c.conn.Write(masked)
	return err
}

func (c *testWSConn) ReadFrame() (wsFrame, error) {
	header := make([]byte, 2)
	if _, err := io.ReadFull(c.br, header); err != nil {
		return wsFrame{}, err
	}
	if header[0]&0x80 == 0 {
		return wsFrame{}, fmt.Errorf("fragmented websocket frames are not supported")
	}
	op := wsOpcode(header[0] & 0x0F)
	masked := header[1]&0x80 != 0
	lengthCode := int(header[1] & 0x7F)
	payloadLen := 0
	switch lengthCode {
	case 126:
		var ext [2]byte
		if _, err := io.ReadFull(c.br, ext[:]); err != nil {
			return wsFrame{}, err
		}
		payloadLen = int(binary.BigEndian.Uint16(ext[:]))
	case 127:
		var ext [8]byte
		if _, err := io.ReadFull(c.br, ext[:]); err != nil {
			return wsFrame{}, err
		}
		n := binary.BigEndian.Uint64(ext[:])
		if n > math.MaxInt32 {
			return wsFrame{}, fmt.Errorf("websocket frame too large")
		}
		payloadLen = int(n)
	default:
		payloadLen = lengthCode
	}
	var maskKey [4]byte
	if masked {
		if _, err := io.ReadFull(c.br, maskKey[:]); err != nil {
			return wsFrame{}, err
		}
	}
	payload := make([]byte, payloadLen)
	if payloadLen > 0 {
		if _, err := io.ReadFull(c.br, payload); err != nil {
			return wsFrame{}, err
		}
	}
	if masked {
		for i := 0; i < len(payload); i++ {
			payload[i] ^= maskKey[i%4]
		}
	}
	return wsFrame{opcode: op, payload: payload}, nil
}

func cloneValues(src url.Values) url.Values {
	out := make(url.Values, len(src))
	for key, values := range src {
		out[key] = append([]string(nil), values...)
	}
	return out
}

func randomSecKey() string {
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		panic(err)
	}
	return base64.StdEncoding.EncodeToString(raw)
}

func eventually(t *testing.T, timeout time.Duration, label string, fn func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if fn() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", label)
}

func repoRootFromTestFile(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
}

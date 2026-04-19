package cp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"indie/internal/clusterstate"
	"indie/internal/config"
	"indie/internal/enterprise"
	"indie/internal/model"
	"indie/internal/netutil"
	"indie/internal/policy"
	"indie/internal/runtimeconfig"
)

const defaultStaleAfter = 20 * time.Second

type Options struct {
	Listen                string
	AccessToken           string
	ClusterID             string
	SharedStateDriver     string
	Stores                *clusterstate.Stores
	RuntimeStore          RuntimeStore
	StaleAfter            time.Duration
	WebSocketPath         string
	AuditIngestPath       string
	IngestMaxBatchRecords int
	PublishAckTimeout     time.Duration
	PolicySigningKeyPath  string
	PolicySigningKID      string
	PolicyPublicKeysPath  string
	ConfigPath            string
	ConfigStore           *runtimeconfig.Store
	Config                config.Config
	Coordinator           clusterstate.Coordinator
	CoordinationProfile   clusterstate.CoordinationProfile
	InstanceID            string
	WriteLeaseTTL         time.Duration
	Now                   func() time.Time
}

type Server struct {
	addr                  string
	accessToken           string
	clusterID             string
	sharedStateDriver     string
	stores                *clusterstate.Stores
	runtimeStore          RuntimeStore
	staleAfter            time.Duration
	webSocketPath         string
	auditIngestPath       string
	ingestMaxBatchRecords int
	publishAckTimeout     time.Duration
	policySigningKeyPath  string
	policySigningKID      string
	policyPublicKeysPath  string
	configPath            string
	configStore           *runtimeconfig.Store
	now                   func() time.Time

	settingsMu    sync.Mutex
	configMu      sync.RWMutex
	currentConfig config.Config

	srvMu  sync.Mutex
	server *http.Server

	sessionMu sync.RWMutex
	sessions  map[string]*controlLinkSession
	ha        *serverHAState
}

type controlLinkSession struct {
	NodeID      string            `json:"node_id"`
	SessionID   string            `json:"session_id"`
	ClusterID   string            `json:"cluster_id,omitempty"`
	RemoteAddr  string            `json:"remote_addr,omitempty"`
	ConnectedAt time.Time         `json:"connected_at"`
	LastSeenAt  time.Time         `json:"last_seen_at"`
	Metadata    map[string]string `json:"metadata,omitempty"`
	conn        *wsServerConn
}

type clusterOverview struct {
	ClusterID             string             `json:"cluster_id,omitempty"`
	GeneratedAt           time.Time          `json:"generated_at"`
	SharedStateDriver     string             `json:"shared_state_driver,omitempty"`
	StaleAfterSeconds     int                `json:"stale_after_seconds"`
	TotalNodes            int                `json:"total_nodes"`
	ConnectedNodes        int                `json:"connected_nodes"`
	ReadyNodes            int                `json:"ready_nodes"`
	HealthyNodes          int                `json:"healthy_nodes"`
	DrainingNodes         int                `json:"draining_nodes"`
	StaleNodes            int                `json:"stale_nodes"`
	ExitedNodes           int                `json:"exited_nodes"`
	StartingNodes         int                `json:"starting_nodes"`
	PendingApprovals      int                `json:"pending_approvals"`
	LatestConfigVersion   string             `json:"latest_config_version,omitempty"`
	LatestConfigHash      string             `json:"latest_config_hash,omitempty"`
	LatestConfigSource    string             `json:"latest_config_source,omitempty"`
	NodeStateCounts       map[string]int     `json:"node_state_counts,omitempty"`
	NodeHealthCounts      map[string]int     `json:"node_health_counts,omitempty"`
	WebSocketPath         string             `json:"websocket_path,omitempty"`
	AuditIngestPaths      []string           `json:"audit_ingest_paths,omitempty"`
	PublishedPolicy       *PolicyVersion     `json:"published_policy,omitempty"`
	PublishStatusCounts   map[string]int     `json:"publish_status_counts,omitempty"`
	AuditIngestStatus     *AuditIngestStatus `json:"audit_ingest_status,omitempty"`
	RecentPublishDelivery []PublishDelivery  `json:"recent_publish_deliveries,omitempty"`
}

type clusterNodesResponse struct {
	ClusterID         string     `json:"cluster_id,omitempty"`
	GeneratedAt       time.Time  `json:"generated_at"`
	StaleAfterSeconds int        `json:"stale_after_seconds"`
	Limit             int        `json:"limit"`
	Total             int        `json:"total"`
	Items             []nodeView `json:"items"`
}

type clusterNodeDetailResponse struct {
	ClusterID         string    `json:"cluster_id,omitempty"`
	GeneratedAt       time.Time `json:"generated_at"`
	StaleAfterSeconds int       `json:"stale_after_seconds"`
	Item              nodeView  `json:"item"`
}

type nodeView struct {
	NodeID               string                 `json:"node_id"`
	ClusterID            string                 `json:"cluster_id,omitempty"`
	DeploymentMode       string                 `json:"deployment_mode,omitempty"`
	Version              string                 `json:"version,omitempty"`
	State                string                 `json:"state"`
	Ready                bool                   `json:"ready"`
	Connected            bool                   `json:"connected"`
	Health               string                 `json:"health"`
	RegisteredAt         time.Time              `json:"registered_at"`
	LastHeartbeat        time.Time              `json:"last_heartbeat"`
	HeartbeatAgeSeconds  int64                  `json:"heartbeat_age_seconds"`
	SessionID            string                 `json:"session_id,omitempty"`
	ConnectedAt          time.Time              `json:"connected_at,omitempty"`
	ControlLastSeenAt    time.Time              `json:"control_last_seen_at,omitempty"`
	ListenAddrs          []string               `json:"listen_addrs,omitempty"`
	Channels             []model.TrafficChannel `json:"channels,omitempty"`
	Metadata             map[string]string      `json:"metadata,omitempty"`
	NodeLocalDiagnostics map[string]string      `json:"node_local_diagnostics,omitempty"`
	PolicyVersion        string                 `json:"policy_version,omitempty"`
	PolicyPublishStatus  string                 `json:"policy_publish_status,omitempty"`
	PolicyPublishReason  string                 `json:"policy_publish_reason,omitempty"`
	PolicyUpdatedAt      time.Time              `json:"policy_updated_at,omitempty"`
}

type policyDraftListResponse struct {
	GeneratedAt time.Time     `json:"generated_at"`
	Items       []PolicyDraft `json:"items"`
}

type policyVersionListResponse struct {
	GeneratedAt time.Time       `json:"generated_at"`
	Items       []PolicyVersion `json:"items"`
}

type publishDeliveryListResponse struct {
	GeneratedAt             time.Time         `json:"generated_at"`
	PublishAckTimeoutSecond int               `json:"publish_ack_timeout_seconds"`
	Items                   []PublishDelivery `json:"items"`
}

type policyDraftRequest struct {
	DraftID     string            `json:"draft_id"`
	YAMLContent string            `json:"yaml_content"`
	Metadata    map[string]string `json:"metadata,omitempty"`
}

type policyValidateRequest struct {
	YAMLContent string `json:"yaml_content"`
}

type policyPublishRequest struct {
	DraftID     string            `json:"draft_id"`
	YAMLContent string            `json:"yaml_content"`
	Source      string            `json:"source,omitempty"`
	Metadata    map[string]string `json:"metadata,omitempty"`
}

type policyPublishResponse struct {
	Published  PolicyVersion     `json:"published"`
	Deliveries []PublishDelivery `json:"deliveries"`
}

type auditIngestRequest struct {
	Records []auditIngestRecord `json:"records"`
}

type auditIngestRecord struct {
	EventHash string          `json:"event_hash"`
	EventUUID string          `json:"event_uuid"`
	Decision  string          `json:"decision"`
	Payload   json.RawMessage `json:"payload"`
}

type auditIngestResponse struct {
	AckedHashes []string `json:"acked_hashes"`
	Accepted    int      `json:"accepted"`
	Duplicates  int      `json:"duplicates"`
	Rejected    int      `json:"rejected"`
}

func NewServer(opts Options) *Server {
	staleAfter := opts.StaleAfter
	if staleAfter <= 0 {
		staleAfter = defaultStaleAfter
	}
	nowFn := opts.Now
	if nowFn == nil {
		nowFn = func() time.Time { return time.Now().UTC() }
	}
	runtimeStore := opts.RuntimeStore
	if runtimeStore == nil {
		runtimeStore = NewMemoryRuntimeStore()
	}
	webSocketPath := strings.TrimSpace(opts.WebSocketPath)
	if webSocketPath == "" {
		webSocketPath = "/ws/control"
	}
	auditIngestPath := strings.TrimSpace(opts.AuditIngestPath)
	if auditIngestPath == "" {
		auditIngestPath = "/api/v1/audit/ingest"
	}
	if !strings.HasPrefix(webSocketPath, "/") {
		webSocketPath = "/" + webSocketPath
	}
	if !strings.HasPrefix(auditIngestPath, "/") {
		auditIngestPath = "/" + auditIngestPath
	}
	if opts.IngestMaxBatchRecords <= 0 {
		opts.IngestMaxBatchRecords = 200
	}
	if opts.PublishAckTimeout <= 0 {
		opts.PublishAckTimeout = 30 * time.Second
	}
	settingsState := newControlPlaneSettingsState(opts)
	return &Server{
		addr:                  strings.TrimSpace(opts.Listen),
		accessToken:           strings.TrimSpace(opts.AccessToken),
		clusterID:             strings.TrimSpace(opts.ClusterID),
		sharedStateDriver:     strings.TrimSpace(opts.SharedStateDriver),
		stores:                opts.Stores,
		runtimeStore:          runtimeStore,
		staleAfter:            staleAfter,
		webSocketPath:         webSocketPath,
		auditIngestPath:       auditIngestPath,
		ingestMaxBatchRecords: opts.IngestMaxBatchRecords,
		publishAckTimeout:     opts.PublishAckTimeout,
		policySigningKeyPath:  strings.TrimSpace(opts.PolicySigningKeyPath),
		policySigningKID:      strings.TrimSpace(opts.PolicySigningKID),
		policyPublicKeysPath:  strings.TrimSpace(opts.PolicyPublicKeysPath),
		configPath:            settingsState.configPath,
		configStore:           settingsState.configStore,
		currentConfig:         settingsState.currentConfig,
		now:                   nowFn,
		sessions:              make(map[string]*controlLinkSession, 8),
		ha:                    newServerHAState(opts),
	}
}

func (s *Server) Start(ctx context.Context) error {
	ln, err := netutil.ListenTCP(s.addr)
	if err != nil {
		return err
	}
	return s.Serve(ctx, ln)
}

func (s *Server) Serve(ctx context.Context, ln net.Listener) error {
	server := &http.Server{
		Addr:              s.addr,
		Handler:           s.buildMux(),
		ReadHeaderTimeout: 2 * time.Second,
	}
	s.srvMu.Lock()
	s.server = server
	s.srvMu.Unlock()
	s.startHA(ctx)
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		_ = server.Shutdown(shutdownCtx)
		cancel()
	}()
	if err := server.Serve(ln); err != nil && err != http.ErrServerClosed {
		return err
	}
	return nil
}

func (s *Server) buildMux() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("/livez", s.handleLive)
	mux.HandleFunc("/readyz", s.handleReady)
	mux.HandleFunc("/api/v1/cluster/overview", s.withAuth(s.handleOverview))
	mux.HandleFunc("/api/v1/cluster/contract", s.withAuth(s.handleClusterContract))
	mux.HandleFunc("/api/v1/cluster/nodes", s.withAuth(s.handleNodes))
	mux.HandleFunc("/api/v1/cluster/nodes/", s.withAuth(s.handleNodeDetail))
	mux.HandleFunc("/api/v1/sidecars", s.withAuth(s.handleSidecars))
	mux.HandleFunc("/api/v1/sidecars/", s.withAuth(s.handleSidecarDetail))
	mux.HandleFunc("/api/v1/policies/drafts", s.withAuth(s.handlePolicyDrafts))
	mux.HandleFunc("/api/v1/policies/drafts/", s.withAuth(s.handlePolicyDraftDetail))
	mux.HandleFunc("/api/v1/policies/templates", s.withAuth(s.handlePolicyTemplates))
	mux.HandleFunc("/api/v1/policies/templates/", s.withAuth(s.handlePolicyTemplateRoute))
	mux.HandleFunc("/api/v1/policies/validate", s.withAuth(s.handlePolicyValidate))
	mux.HandleFunc("/api/v1/policies/test", s.withAuth(s.handlePolicyTest))
	mux.HandleFunc("/api/v1/policies/publish", s.withAuth(s.handlePolicyPublish))
	mux.HandleFunc("/api/v1/policies/versions", s.withAuth(s.handlePolicyVersions))
	mux.HandleFunc("/api/v1/policies/deliveries", s.withAuth(s.handlePolicyDeliveries))
	mux.HandleFunc("/api/v1/settings", s.withAuth(s.handleSettings))
	mux.HandleFunc("/api/v1/config/versions", s.withAuth(s.handleConfigVersions))
	mux.HandleFunc("/api/v1/config/rollback", s.withAuth(s.handleConfigRollback))
	mux.HandleFunc("/api/v1/audits/query", s.withAuth(s.handleAuditQuery))
	mux.HandleFunc("/api/v1/audits/export", s.withAuth(s.handleAuditExport))
	mux.HandleFunc("/api/v1/control-plane/ha", s.withAuth(s.handleControlPlaneHA))
	mux.HandleFunc(s.currentWebSocketPath(), s.withAuth(s.handleControlLinkWS))
	for _, auditPath := range s.auditIngestPaths() {
		mux.HandleFunc(auditPath, s.withAuth(s.handleAuditIngest))
	}
	mux.HandleFunc("/", s.handleIndex)
	return mux
}

func (s *Server) handleLive(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleReady(w http.ResponseWriter, _ *http.Request) {
	if s.stores == nil || s.stores.Nodes == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false, "error": "node registry unavailable"})
		return
	}
	if _, err := s.stores.Nodes.List(s.currentClusterID(), 1); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	if _, err := s.runtimeStore.ListPolicyVersions(1); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleOverview(w http.ResponseWriter, r *http.Request) {
	clusterID := s.requestClusterID(r)
	views, err := s.listNodeViews(clusterID, 1000)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	cfg := s.runtimeConfigSnapshot()
	overview := clusterOverview{
		ClusterID:           clusterID,
		GeneratedAt:         s.now(),
		SharedStateDriver:   cfg.SharedStateDriver(),
		StaleAfterSeconds:   int(cfg.ControlPlaneStaleAfter().Seconds()),
		TotalNodes:          len(views),
		NodeStateCounts:     map[string]int{},
		NodeHealthCounts:    map[string]int{},
		WebSocketPath:       cfg.ControlPlane.WebSocketPath,
		AuditIngestPaths:    s.auditIngestPathsForConfig(cfg),
		PublishStatusCounts: map[string]int{},
	}
	for _, node := range views {
		overview.NodeStateCounts[node.State]++
		overview.NodeHealthCounts[node.Health]++
		if node.Connected {
			overview.ConnectedNodes++
		}
		if node.Ready {
			overview.ReadyNodes++
		}
		switch node.Health {
		case "healthy":
			overview.HealthyNodes++
		case "draining":
			overview.DrainingNodes++
		case "stale":
			overview.StaleNodes++
		case "exited":
			overview.ExitedNodes++
		case "starting":
			overview.StartingNodes++
		}
	}
	if s.stores != nil && s.stores.Approvals != nil {
		overview.PendingApprovals = len(s.stores.Approvals.ListPending(1000))
	}
	if latest, ok := s.latestNonPolicyConfigVersion(); ok {
		overview.LatestConfigVersion = latest.Version
		overview.LatestConfigHash = latest.Hash
		overview.LatestConfigSource = latest.Source
		if overview.ClusterID == "" {
			overview.ClusterID = latest.ClusterID
		}
	}
	if latestVersions, err := s.runtimeStore.ListPolicyVersions(1); err == nil && len(latestVersions) > 0 {
		published := latestVersions[0]
		overview.PublishedPolicy = &published
		deliveries, derr := s.runtimeStore.ListPublishDeliveries(published.Version, 100)
		if derr == nil {
			for _, delivery := range deliveries {
				status := s.decorateDeliveryStatus(delivery).Status
				overview.PublishStatusCounts[status]++
			}
			overview.RecentPublishDelivery = s.decorateDeliveries(deliveries)
		}
	}
	if ingest, ok, err := s.runtimeStore.GetAuditIngestStatus(); err == nil && ok {
		overview.AuditIngestStatus = &ingest
	}
	writeJSON(w, http.StatusOK, s.makeOverviewResponse(overview, clusterID))
}

func (s *Server) handleNodes(w http.ResponseWriter, r *http.Request) {
	limit := parseLimit(r.URL.Query().Get("limit"), 100)
	clusterID := s.requestClusterID(r)
	items, err := s.listNodeViews(clusterID, limit)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, clusterNodesResponse{
		ClusterID:         clusterID,
		GeneratedAt:       s.now(),
		StaleAfterSeconds: int(s.currentStaleAfter().Seconds()),
		Limit:             limit,
		Total:             len(items),
		Items:             items,
	})
}

func (s *Server) handleNodeDetail(w http.ResponseWriter, r *http.Request) {
	nodeID := strings.TrimSpace(strings.TrimPrefix(r.URL.Path, "/api/v1/cluster/nodes/"))
	if nodeID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "node_id is required"})
		return
	}
	if s.stores == nil || s.stores.Nodes == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "node registry unavailable"})
		return
	}
	node, ok, err := s.stores.Nodes.Get(nodeID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "node not found"})
		return
	}
	writeJSON(w, http.StatusOK, clusterNodeDetailResponse{
		ClusterID:         s.requestClusterID(r),
		GeneratedAt:       s.now(),
		StaleAfterSeconds: int(s.currentStaleAfter().Seconds()),
		Item:              s.makeNodeView(node),
	})
}

func (s *Server) handlePolicyDrafts(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		items, err := s.runtimeStore.ListDrafts(parseLimit(r.URL.Query().Get("limit"), 20))
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, policyDraftListResponse{GeneratedAt: s.now(), Items: items})
	case http.MethodPost:
		if !s.requireWriteLeader(w, r) {
			return
		}
		var req policyDraftRequest
		if err := decodeJSONBody(r, 1<<20, &req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		draft, err := s.saveDraft(req)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, draft)
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
	}
}

func (s *Server) handlePolicyDraftDetail(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	draftID := strings.TrimSpace(strings.TrimPrefix(r.URL.Path, "/api/v1/policies/drafts/"))
	if draftID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "draft_id is required"})
		return
	}
	draft, ok, err := s.runtimeStore.GetDraft(draftID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "draft not found"})
		return
	}
	writeJSON(w, http.StatusOK, draft)
}

func (s *Server) handlePolicyValidate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	data, err := s.requirePolicyYAML(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	report, err := policy.ValidateYAML(data, true)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (s *Server) handlePolicyTest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	data, err := s.requirePolicyYAML(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	report, err := policy.RunBundledScenariosYAML("control-plane", data)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (s *Server) handlePolicyPublish(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	if !s.requireWriteLeader(w, r) {
		return
	}
	var req policyPublishRequest
	if err := decodeJSONBody(r, 1<<20, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	policyYAML, draftID, err := s.resolvePublishInput(req)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	validateReport, err := policy.ValidateYAML([]byte(policyYAML), true)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	if validateReport.HasErrors() {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "policy validation failed", "validate_report": validateReport})
		return
	}
	testReport, err := policy.RunBundledScenariosYAML("control-plane", []byte(policyYAML))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	if testReport.Failed > 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "policy tests failed", "test_report": testReport})
		return
	}
	signingKeyPath, publicKeysPath, signingKID := s.currentPolicySigningConfig()
	kid, privateKey, err := ensurePolicySigningKey(signingKeyPath, publicKeysPath, signingKID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	now := s.now()
	sequence := s.nextPolicySequence()
	versionLabel := fmt.Sprintf("policy-v%03d", sequence)
	payloadRaw, _ := json.Marshal(enterprise.PolicyPayload{
		PolicyYAML:   policyYAML,
		Source:       firstNonEmpty(strings.TrimSpace(req.Source), draftID, "control-plane"),
		VersionLabel: versionLabel,
	})
	env := enterprise.PolicyEnvelope{
		Alg:          "ed25519",
		Kid:          kid,
		Version:      sequence,
		IssuedAtUnix: now.Unix(),
		ExpireAtUnix: now.Add(24 * time.Hour).Unix(),
		JTI:          fmt.Sprintf("cp-%d-%s", sequence, strings.ToLower(hex.EncodeToString(sha256Bytes([]byte(versionLabel)))[:12])),
		Payload:      payloadRaw,
	}
	signature, err := enterprise.SignPolicyEnvelope(env, privateKey)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	env.Signature = signature
	version := PolicyVersion{
		Version:        versionLabel,
		Sequence:       sequence,
		DraftID:        draftID,
		JTI:            env.JTI,
		PolicyHash:     hex.EncodeToString(sha256Bytes([]byte(policyYAML))),
		Signature:      signature,
		YAML:           policyYAML,
		PublishedAt:    now,
		ValidateReport: validateReport,
		TestReport:     testReport,
		Metadata:       req.Metadata,
	}
	version, err = s.runtimeStore.SavePolicyVersion(version)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	deliveries := s.dispatchPolicyEnvelope(env, version, now)
	s.logControlPlaneAudit(model.Allow, "control-plane/policy_publish", fmt.Sprintf("POLICY_PUBLISHED version=%s sequence=%d deliveries=%d", version.Version, version.Sequence, len(deliveries)), now)
	writeJSON(w, http.StatusOK, policyPublishResponse{Published: version, Deliveries: deliveries})
}

func (s *Server) handlePolicyVersions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	items, err := s.runtimeStore.ListPolicyVersions(parseLimit(r.URL.Query().Get("limit"), 20))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, policyVersionListResponse{GeneratedAt: s.now(), Items: items})
}

func (s *Server) handlePolicyDeliveries(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	items, err := s.runtimeStore.ListPublishDeliveries(strings.TrimSpace(r.URL.Query().Get("version")), parseLimit(r.URL.Query().Get("limit"), 50))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, publishDeliveryListResponse{GeneratedAt: s.now(), PublishAckTimeoutSecond: int(s.currentPublishAckTimeout().Seconds()), Items: s.decorateDeliveries(items)})
}

func (s *Server) handleAuditIngest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	if s.stores == nil || s.stores.Audit == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "audit store unavailable"})
		return
	}
	var req auditIngestRequest
	if err := decodeJSONBody(r, 8<<20, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	if len(req.Records) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "records are required"})
		return
	}
	if len(req.Records) > s.currentIngestMaxBatchRecords() {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": fmt.Sprintf("records exceed ingest_max_batch_records=%d", s.currentIngestMaxBatchRecords())})
		return
	}
	now := s.now()
	resp := auditIngestResponse{AckedHashes: make([]string, 0, len(req.Records))}
	firstError := ""
	for _, record := range req.Records {
		hash := strings.TrimSpace(record.EventHash)
		if hash == "" {
			resp.Rejected++
			if firstError == "" {
				firstError = "event_hash is required"
			}
			continue
		}
		var event model.AuditEvent
		if err := json.Unmarshal(record.Payload, &event); err != nil {
			resp.Rejected++
			if firstError == "" {
				firstError = "invalid audit payload"
			}
			continue
		}
		accepted, err := s.runtimeStore.MarkAuditHashAccepted(hash, record.EventUUID, strings.TrimSpace(event.NodeID), now)
		if err != nil {
			resp.Rejected++
			if firstError == "" {
				firstError = err.Error()
			}
			continue
		}
		resp.AckedHashes = append(resp.AckedHashes, hash)
		if !accepted {
			resp.Duplicates++
			continue
		}
		if strings.TrimSpace(event.RequestID) == "" {
			event.RequestID = strings.TrimSpace(record.EventUUID)
		}
		event.Timestamp = firstTime(event.Timestamp, now)
		event.EventHash = hash
		s.stores.Audit.Log(event)
		resp.Accepted++
	}
	status := AuditIngestStatus{LastBatchSize: len(req.Records), LastAcked: len(resp.AckedHashes), UpdatedAt: now}
	if firstError == "" {
		status.LastSuccessAt = now
		s.logControlPlaneAudit(model.Allow, "control-plane/audit_ingest", fmt.Sprintf("AUDIT_INGEST_ACCEPTED acked=%d duplicates=%d rejected=%d", len(resp.AckedHashes), resp.Duplicates, resp.Rejected), now)
	} else {
		status.LastFailureAt = now
		status.LastError = firstError
		s.logControlPlaneAudit(model.Deny, "control-plane/audit_ingest", "AUDIT_INGEST_PARTIAL_FAILURE:"+firstError, now)
	}
	_ = s.runtimeStore.SetAuditIngestStatus(status)
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleControlLinkWS(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	registration, err := s.controlLinkRegistration(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	conn, err := upgradeWS(w, r)
	if err != nil {
		return
	}
	now := s.now()
	registration.State = clusterstate.NodeStateReady
	registration.Ready = true
	registration.LastHeartbeat = now
	registration.RegisteredAt = firstTime(registration.RegisteredAt, now)
	if _, err := s.stores.Nodes.Upsert(registration); err != nil {
		_ = conn.Close()
		return
	}
	session := &controlLinkSession{
		NodeID:      registration.NodeID,
		SessionID:   firstNonEmpty(strings.TrimSpace(r.URL.Query().Get("session_id")), fmt.Sprintf("%s-%d", registration.NodeID, now.UnixNano())),
		ClusterID:   registration.ClusterID,
		RemoteAddr:  strings.TrimSpace(r.RemoteAddr),
		ConnectedAt: now,
		LastSeenAt:  now,
		Metadata:    cloneMap(registration.Metadata),
		conn:        conn,
	}
	prev := s.setSession(session)
	s.registerSessionPresence(session)
	if prev != nil {
		s.unregisterSessionPresence(prev)
	}
	if prev != nil && prev.conn != nil {
		_ = prev.conn.WriteClose(nil)
		_ = prev.conn.Close()
	}
	s.logControlPlaneAudit(model.Allow, "control-plane/control_link", fmt.Sprintf("CONTROL_LINK_CONNECTED node_id=%s session_id=%s", session.NodeID, session.SessionID), now)
	go s.serveControlLink(session, registration)
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	if !s.authorized(r) {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
		return
	}
	cfg := s.runtimeConfigSnapshot()
	_ = controlPlaneDashboardHTML.Execute(w, map[string]any{
		"token":               s.tokenForTemplate(r),
		"cluster_id":          cfg.Deployment.ClusterID,
		"websocket_path":      cfg.ControlPlane.WebSocketPath,
		"audit_ingest_path":   cfg.ControlPlane.AuditIngestPath,
		"publish_ack_timeout": int(cfg.ControlPlanePublishAckTimeout().Seconds()),
	})
}

func (s *Server) serveControlLink(session *controlLinkSession, registration clusterstate.NodeRegistration) {
	defer func() {
		now := s.now()
		removed := s.closeSessionIfCurrent(session.NodeID, session.SessionID)
		if removed {
			s.unregisterSessionPresence(session)
		}
		if removed && s.stores != nil && s.stores.Nodes != nil {
			_, _ = s.stores.Nodes.SetState(session.NodeID, clusterstate.NodeStateStale, now)
			s.logControlPlaneAudit(model.Deny, "control-plane/control_link", fmt.Sprintf("CONTROL_LINK_DISCONNECTED node_id=%s session_id=%s", session.NodeID, session.SessionID), now)
		}
		_ = session.conn.Close()
	}()
	for {
		frame, err := session.conn.ReadFrame()
		if err != nil {
			return
		}
		now := s.now()
		s.touchSession(session.NodeID, session.SessionID, now)
		if s.stores != nil && s.stores.Nodes != nil {
			_, _ = s.stores.Nodes.Heartbeat(session.NodeID, now)
		}
		switch frame.opcode {
		case wsOpcodePing:
			_ = session.conn.WritePong(frame.payload)
		case wsOpcodePong:
			// heartbeat already updated
		case wsOpcodeText:
			var msg enterprise.ControlMessage
			if err := json.Unmarshal(frame.payload, &msg); err != nil {
				continue
			}
			s.handleInboundControlMessage(session, registration, msg, now)
		case wsOpcodeClose:
			return
		}
	}
}

func (s *Server) handleInboundControlMessage(session *controlLinkSession, registration clusterstate.NodeRegistration, msg enterprise.ControlMessage, now time.Time) {
	switch strings.TrimSpace(msg.Type) {
	case enterprise.MessageTypeAssetSyncReq:
		s.logControlPlaneAudit(model.Allow, "control-plane/asset_sync", fmt.Sprintf("ASSET_SYNC_REQUEST node_id=%s", session.NodeID), now)
	case enterprise.MessageTypePolicyAck:
		var ack enterprise.PolicyAckPayload
		if err := json.Unmarshal(msg.Payload, &ack); err != nil {
			return
		}
		status := strings.ToUpper(strings.TrimSpace(ack.Status))
		versionLabel := strings.TrimSpace(ack.VersionLabel)
		if versionLabel == "" {
			if version, ok, _ := s.runtimeStore.FindPolicyVersionByJTI(strings.TrimSpace(ack.JTI)); ok {
				versionLabel = version.Version
				ack.Version = version.Sequence
			} else if version, ok, _ := s.runtimeStore.FindPolicyVersionBySequence(ack.Version); ok {
				versionLabel = version.Version
			}
		}
		delivery := PublishDelivery{
			Version:   versionLabel,
			Sequence:  ack.Version,
			JTI:       strings.TrimSpace(ack.JTI),
			NodeID:    firstNonEmpty(strings.TrimSpace(ack.NodeID), session.NodeID),
			SessionID: session.SessionID,
			Status:    firstNonEmpty(status, "ACKED"),
			Reason:    strings.TrimSpace(ack.Reason),
			AckedAt:   unixTime(ack.AppliedAtUnix),
			UpdatedAt: now,
		}
		if delivery.AckedAt.IsZero() {
			delivery.AckedAt = now
		}
		if versionLabel != "" {
			_, _ = s.runtimeStore.SavePublishDelivery(delivery)
			s.updateNodePublishStatus(delivery)
		}
		s.logControlPlaneAudit(model.Allow, "control-plane/policy_ack", fmt.Sprintf("POLICY_ACK node_id=%s version=%s status=%s", delivery.NodeID, delivery.Version, delivery.Status), now)
	case enterprise.MessageTypeModeAck:
		s.logControlPlaneAudit(model.Allow, "control-plane/mode_ack", fmt.Sprintf("MODE_ACK node_id=%s", session.NodeID), now)
	}
}

func (s *Server) setSession(session *controlLinkSession) *controlLinkSession {
	s.sessionMu.Lock()
	defer s.sessionMu.Unlock()
	prev := s.sessions[session.NodeID]
	s.sessions[session.NodeID] = session
	return prev
}

func (s *Server) touchSession(nodeID, sessionID string, now time.Time) {
	s.sessionMu.Lock()
	defer s.sessionMu.Unlock()
	current, ok := s.sessions[nodeID]
	if !ok || current.SessionID != sessionID {
		return
	}
	current.LastSeenAt = now
}

func (s *Server) closeSessionIfCurrent(nodeID, sessionID string) bool {
	s.sessionMu.Lock()
	defer s.sessionMu.Unlock()
	current, ok := s.sessions[nodeID]
	if !ok || current.SessionID != sessionID {
		return false
	}
	delete(s.sessions, nodeID)
	return true
}

func (s *Server) sessionSnapshot() map[string]controlLinkSession {
	s.sessionMu.RLock()
	defer s.sessionMu.RUnlock()
	out := make(map[string]controlLinkSession, len(s.sessions))
	for nodeID, session := range s.sessions {
		if session == nil {
			continue
		}
		out[nodeID] = controlLinkSession{
			NodeID:      session.NodeID,
			SessionID:   session.SessionID,
			ClusterID:   session.ClusterID,
			RemoteAddr:  session.RemoteAddr,
			ConnectedAt: session.ConnectedAt,
			LastSeenAt:  session.LastSeenAt,
			Metadata:    cloneMap(session.Metadata),
			conn:        session.conn,
		}
	}
	return out
}

func (s *Server) listNodeViews(clusterID string, limit int) ([]nodeView, error) {
	if s.stores == nil || s.stores.Nodes == nil {
		return nil, fmt.Errorf("node registry unavailable")
	}
	nodes, err := s.stores.Nodes.List(clusterID, limit)
	if err != nil {
		return nil, err
	}
	views := make([]nodeView, 0, len(nodes))
	for _, node := range nodes {
		views = append(views, s.makeNodeView(node))
	}
	return views, nil
}

func (s *Server) makeNodeView(node clusterstate.NodeRegistration) nodeView {
	now := s.now()
	sessions := s.sessionSnapshot()
	session, connected := sessions[node.NodeID]
	delivery := s.latestDeliveryForNode(node.NodeID)
	age := int64(0)
	if !node.LastHeartbeat.IsZero() {
		age = int64(now.Sub(node.LastHeartbeat).Seconds())
		if age < 0 {
			age = 0
		}
	}
	health := classifyNodeHealth(node, connected, session.LastSeenAt, now, s.currentStaleAfter())
	state := strings.TrimSpace(string(node.State))
	ready := node.Ready
	if health == "stale" {
		state = string(clusterstate.NodeStateStale)
		ready = false
	}
	view := nodeView{
		NodeID:               node.NodeID,
		ClusterID:            node.ClusterID,
		DeploymentMode:       node.DeploymentMode,
		Version:              node.Version,
		State:                state,
		Ready:                ready,
		Connected:            connected,
		Health:               health,
		RegisteredAt:         node.RegisteredAt,
		LastHeartbeat:        node.LastHeartbeat,
		HeartbeatAgeSeconds:  age,
		SessionID:            session.SessionID,
		ConnectedAt:          session.ConnectedAt,
		ControlLastSeenAt:    session.LastSeenAt,
		ListenAddrs:          append([]string(nil), node.ListenAddrs...),
		Channels:             append([]model.TrafficChannel(nil), node.Channels...),
		Metadata:             cloneMap(node.Metadata),
		NodeLocalDiagnostics: buildNodeLocalDiagnostics(node),
	}
	if delivery.Version != "" {
		view.PolicyVersion = delivery.Version
		view.PolicyPublishStatus = s.decorateDeliveryStatus(delivery).Status
		view.PolicyPublishReason = delivery.Reason
		view.PolicyUpdatedAt = delivery.UpdatedAt
	}
	return view
}

func classifyNodeHealth(node clusterstate.NodeRegistration, connected bool, lastSeen time.Time, now time.Time, staleAfter time.Duration) string {
	if staleAfter <= 0 {
		staleAfter = defaultStaleAfter
	}
	state := strings.TrimSpace(string(node.State))
	switch state {
	case string(clusterstate.NodeStateExited):
		return "exited"
	case string(clusterstate.NodeStateDraining):
		return "draining"
	case string(clusterstate.NodeStateStarting):
		return "starting"
	}
	if connected {
		if !lastSeen.IsZero() && now.Sub(lastSeen) > staleAfter {
			return "stale"
		}
		return "healthy"
	}
	if !node.LastHeartbeat.IsZero() && now.Sub(node.LastHeartbeat) > staleAfter {
		return "stale"
	}
	if node.Ready || state == string(clusterstate.NodeStateReady) {
		return "healthy"
	}
	return "unknown"
}

func buildNodeLocalDiagnostics(node clusterstate.NodeRegistration) map[string]string {
	base := strings.TrimSpace(node.Metadata["console_listen"])
	if base == "" {
		return nil
	}
	if !strings.Contains(base, "://") {
		base = "http://" + base
	}
	base = strings.TrimRight(base, "/")
	return map[string]string{
		"dashboard": base + "/",
		"system":    base + "/api/system",
		"readyz":    base + "/readyz",
		"healthz":   base + "/healthz",
	}
}

func (s *Server) requestClusterID(r *http.Request) string {
	clusterID := strings.TrimSpace(r.URL.Query().Get("cluster_id"))
	if clusterID != "" {
		return clusterID
	}
	return s.currentClusterID()
}

func parseLimit(raw string, fallback int) int {
	if fallback <= 0 {
		fallback = 100
	}
	if strings.TrimSpace(raw) == "" {
		return fallback
	}
	v, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || v <= 0 {
		return fallback
	}
	if v > 1000 {
		return 1000
	}
	return v
}

func cloneMap(src map[string]string) map[string]string {
	if len(src) == 0 {
		return nil
	}
	out := make(map[string]string, len(src))
	for k, v := range src {
		k = strings.TrimSpace(k)
		if k == "" {
			continue
		}
		out[k] = strings.TrimSpace(v)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func (s *Server) withAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.authorized(r) {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
			return
		}
		next(w, r)
	}
}

func (s *Server) authorized(r *http.Request) bool {
	if s.currentAccessToken() == "" {
		return true
	}
	if token := strings.TrimSpace(r.URL.Query().Get("token")); token == s.currentAccessToken() {
		return true
	}
	if token := strings.TrimSpace(r.Header.Get("X-Access-Token")); token == s.currentAccessToken() {
		return true
	}
	authz := strings.TrimSpace(r.Header.Get("Authorization"))
	if strings.HasPrefix(strings.ToLower(authz), "bearer ") {
		return strings.TrimSpace(authz[7:]) == s.currentAccessToken()
	}
	return false
}

func (s *Server) tokenForTemplate(r *http.Request) string {
	if s.currentAccessToken() == "" {
		return ""
	}
	return strings.TrimSpace(r.URL.Query().Get("token"))
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func decodeJSONBody(r *http.Request, maxBytes int64, target any) error {
	if maxBytes <= 0 {
		maxBytes = 1 << 20
	}
	defer r.Body.Close()
	decoder := json.NewDecoder(io.LimitReader(r.Body, maxBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	return nil
}

func (s *Server) requirePolicyYAML(r *http.Request) ([]byte, error) {
	var req policyValidateRequest
	if err := decodeJSONBody(r, 1<<20, &req); err != nil {
		return nil, err
	}
	policyYAML := strings.TrimSpace(req.YAMLContent)
	if policyYAML == "" {
		return nil, fmt.Errorf("yaml_content is required")
	}
	return []byte(policyYAML), nil
}

func (s *Server) saveDraft(req policyDraftRequest) (PolicyDraft, error) {
	policyYAML := strings.TrimSpace(req.YAMLContent)
	if policyYAML == "" {
		return PolicyDraft{}, fmt.Errorf("yaml_content is required")
	}
	draftID := firstNonEmpty(strings.TrimSpace(req.DraftID), "default")
	validateReport, err := policy.ValidateYAML([]byte(policyYAML), true)
	if err != nil {
		return PolicyDraft{}, err
	}
	testReport, err := policy.RunBundledScenariosYAML(draftID, []byte(policyYAML))
	if err != nil {
		return PolicyDraft{}, err
	}
	draft := PolicyDraft{
		DraftID:        draftID,
		YAML:           policyYAML,
		PolicyHash:     hex.EncodeToString(sha256Bytes([]byte(policyYAML))),
		ValidateReport: validateReport,
		TestReport:     testReport,
		UpdatedAt:      s.now(),
	}
	return s.runtimeStore.SaveDraft(draft)
}

func (s *Server) resolvePublishInput(req policyPublishRequest) (string, string, error) {
	if policyYAML := strings.TrimSpace(req.YAMLContent); policyYAML != "" {
		draftID := strings.TrimSpace(req.DraftID)
		if draftID != "" {
			if _, err := s.runtimeStore.SaveDraft(PolicyDraft{DraftID: draftID, YAML: policyYAML, PolicyHash: hex.EncodeToString(sha256Bytes([]byte(policyYAML))), UpdatedAt: s.now()}); err != nil {
				return "", "", err
			}
		}
		return policyYAML, draftID, nil
	}
	draftID := firstNonEmpty(strings.TrimSpace(req.DraftID), "default")
	draft, ok, err := s.runtimeStore.GetDraft(draftID)
	if err != nil {
		return "", "", err
	}
	if !ok {
		return "", "", fmt.Errorf("draft %q not found", draftID)
	}
	return draft.YAML, draftID, nil
}

func (s *Server) nextPolicySequence() int64 {
	items, err := s.runtimeStore.ListPolicyVersions(1)
	if err != nil || len(items) == 0 {
		return 1
	}
	if items[0].Sequence < 1 {
		return 1
	}
	return items[0].Sequence + 1
}

func (s *Server) latestDeliveryForNode(nodeID string) PublishDelivery {
	items, err := s.runtimeStore.ListPublishDeliveries("", 1000)
	if err != nil {
		return PublishDelivery{}
	}
	for _, item := range items {
		if item.NodeID == nodeID {
			return s.decorateDeliveryStatus(item)
		}
	}
	return PublishDelivery{}
}

func (s *Server) decorateDeliveries(items []PublishDelivery) []PublishDelivery {
	out := make([]PublishDelivery, 0, len(items))
	for _, item := range items {
		out = append(out, s.decorateDeliveryStatus(item))
	}
	return out
}

func (s *Server) decorateDeliveryStatus(item PublishDelivery) PublishDelivery {
	ackTimeout := s.currentPublishAckTimeout()
	if strings.EqualFold(item.Status, "SENT") && !item.SentAt.IsZero() && ackTimeout > 0 && s.now().Sub(item.SentAt) > ackTimeout {
		item.Status = "TIMEOUT"
		if strings.TrimSpace(item.Reason) == "" {
			item.Reason = fmt.Sprintf("no ACK within %s", ackTimeout)
		}
	}
	return item
}

func (s *Server) updateNodePublishStatus(delivery PublishDelivery) {
	if s.stores == nil || s.stores.Nodes == nil || strings.TrimSpace(delivery.NodeID) == "" {
		return
	}
	node, ok, err := s.stores.Nodes.Get(delivery.NodeID)
	if err != nil || !ok {
		return
	}
	if node.Metadata == nil {
		node.Metadata = map[string]string{}
	}
	node.Metadata["policy_version"] = delivery.Version
	node.Metadata["policy_publish_status"] = delivery.Status
	node.Metadata["policy_publish_reason"] = delivery.Reason
	node.Metadata["policy_publish_updated_at"] = delivery.UpdatedAt.UTC().Format(time.RFC3339)
	_, _ = s.stores.Nodes.Upsert(node)
}

func (s *Server) latestNonPolicyConfigVersion() (clusterstate.ConfigVersion, bool) {
	if s.stores == nil || s.stores.ConfigVersions == nil {
		return clusterstate.ConfigVersion{}, false
	}
	items, err := s.stores.ConfigVersions.List(50)
	if err != nil {
		return clusterstate.ConfigVersion{}, false
	}
	for _, item := range items {
		source := strings.TrimSpace(strings.ToLower(item.Source))
		if strings.HasPrefix(source, "policy") {
			continue
		}
		return item, true
	}
	return clusterstate.ConfigVersion{}, false
}

func (s *Server) controlLinkRegistration(r *http.Request) (clusterstate.NodeRegistration, error) {
	if s.stores == nil || s.stores.Nodes == nil {
		return clusterstate.NodeRegistration{}, fmt.Errorf("node registry unavailable")
	}
	now := s.now()
	nodeID := strings.TrimSpace(r.URL.Query().Get("node_id"))
	if nodeID == "" {
		return clusterstate.NodeRegistration{}, fmt.Errorf("node_id is required")
	}
	registration := clusterstate.NodeRegistration{
		NodeID:         nodeID,
		ClusterID:      firstNonEmpty(strings.TrimSpace(r.URL.Query().Get("cluster_id")), s.currentClusterID()),
		DeploymentMode: strings.TrimSpace(r.URL.Query().Get("deployment_mode")),
		Version:        strings.TrimSpace(r.URL.Query().Get("version")),
		State:          clusterstate.NodeStateReady,
		Ready:          true,
		RegisteredAt:   now,
		LastHeartbeat:  now,
		ListenAddrs:    splitCSV(r.URL.Query().Get("listen_addrs")),
		Channels:       parseTrafficChannels(splitCSV(r.URL.Query().Get("channels"))),
		Metadata:       map[string]string{},
	}
	for key, values := range r.URL.Query() {
		if !strings.HasPrefix(key, "meta_") || len(values) == 0 {
			continue
		}
		registration.Metadata[strings.TrimPrefix(key, "meta_")] = strings.TrimSpace(values[0])
	}
	registration.Metadata["control_link_path"] = s.currentWebSocketPath()
	registration.Metadata["control_remote_addr"] = strings.TrimSpace(r.RemoteAddr)
	return registration, nil
}

func parseTrafficChannels(values []string) []model.TrafficChannel {
	out := make([]model.TrafficChannel, 0, len(values))
	seen := map[model.TrafficChannel]struct{}{}
	for _, raw := range values {
		ch := model.TrafficChannel(strings.TrimSpace(raw))
		if ch == "" {
			continue
		}
		if _, ok := seen[ch]; ok {
			continue
		}
		seen[ch] = struct{}{}
		out = append(out, ch)
	}
	return out
}

func splitCSV(raw string) []string {
	parts := strings.Split(strings.TrimSpace(raw), ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		out = append(out, part)
	}
	return out
}

func (s *Server) auditIngestPaths() []string {
	cfg := s.runtimeConfigSnapshot()
	paths := []string{cfg.ControlPlane.AuditIngestPath}
	derived := path.Join(path.Dir(cfg.ControlPlane.WebSocketPath), cfg.ControlPlane.AuditIngestPath)
	if derived != cfg.ControlPlane.AuditIngestPath {
		paths = append(paths, derived)
	}
	return paths
}

func (s *Server) logControlPlaneAudit(decision model.Decision, method, reason string, now time.Time) {
	if s.stores == nil || s.stores.Audit == nil {
		return
	}
	s.stores.Audit.Log(model.AuditEvent{Timestamp: now, Method: method, ToolName: "control_plane", Decision: decision, Reason: strings.TrimSpace(reason)})
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			return value
		}
	}
	return ""
}

func firstTime(v time.Time, fallback time.Time) time.Time {
	if v.IsZero() {
		return fallback.UTC()
	}
	return v.UTC()
}

func sha256Bytes(data []byte) []byte {
	sum := sha256.Sum256(data)
	return sum[:]
}

func mustJSONBytes(v any) []byte {
	raw, err := json.Marshal(v)
	if err != nil {
		return []byte("{}")
	}
	return raw
}

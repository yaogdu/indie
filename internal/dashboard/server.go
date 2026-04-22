package dashboard

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"indie/internal/approval"
	"indie/internal/audit"
	"indie/internal/auth"
	"indie/internal/consoleauth"
	"indie/internal/cost"
	"indie/internal/metrics"
	"indie/internal/model"
	"indie/internal/netutil"
	"indie/internal/semantic"
	"indie/internal/ulog"
)

const authCookieName = "indie_dashboard_token"

var ErrBadSettingsRequest = errors.New("bad settings request")

type PolicySuggestionPromoteRequest struct {
	RequestID string `json:"request_id"`
	RecordID  int64  `json:"record_id"`
	Mode      string `json:"mode"`
}

type PolicySuggestionActionRequest struct {
	ID                 int64  `json:"id"`
	Action             string `json:"action"`
	Title              string `json:"title,omitempty"`
	Summary            string `json:"summary,omitempty"`
	DraftRuleYAML      string `json:"draft_rule_yaml,omitempty"`
	InsertBeforeRuleID string `json:"insert_before_rule_id,omitempty"`
	ReviewNote         string `json:"review_note,omitempty"`
	DismissReason      string `json:"dismiss_reason,omitempty"`
}

type Server struct {
	addr string

	srvMu  sync.Mutex
	server *http.Server

	tokenMu                    sync.RWMutex
	accessToken                string
	consoleAuth                *consoleauth.Service
	rotateHook                 func(string)
	approvalResolveHook        func(approval.Pending, model.Decision)
	settingsFn                 func() map[string]any
	settingsSet                func(map[string]any) (map[string]any, error)
	systemFn                   func() map[string]any
	configVersionsFn           func(string, int) (map[string]any, error)
	runtimeBaselineFn          func() (map[string]any, error)
	upstreamGovernanceFn       func() (map[string]any, error)
	upstreamGovernanceSet      func(map[string]any) (map[string]any, error)
	transparentInterceptionFn  func() (map[string]any, error)
	transparentInterceptionSet func(map[string]any) (map[string]any, error)
	accessGovernanceFn         func() (map[string]any, error)
	accessGovernanceSet        func(map[string]any) (map[string]any, error)
	configRollbackFn           func(int64) (map[string]any, error)
	policySuggestionsFn        func(string, int) (map[string]any, error)
	policyPromoteFn            func(PolicySuggestionPromoteRequest) (map[string]any, error)
	policyActionFn             func(PolicySuggestionActionRequest) (map[string]any, error)
	restartFn                  func(string) error
	startHook                  func()

	metric    *metrics.Engine
	audit     *audit.Logger
	approvals approval.RuntimeStore
	cost      *cost.Engine
	semantic  *semantic.Engine
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

type uiSchema struct {
	Version          int               `json:"version"`
	Title            string            `json:"title"`
	Subtitle         string            `json:"subtitle"`
	RefreshOptionsMS []int             `json:"refresh_options_ms"`
	Endpoints        map[string]string `json:"endpoints"`
	Cards            []uiCard          `json:"cards"`
	Tables           []uiTable         `json:"tables"`
}

type uiCard struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Path   string `json:"path"`
	Format string `json:"format"`
}

type uiTable struct {
	ID       string     `json:"id"`
	Title    string     `json:"title"`
	ItemPath string     `json:"item_path"`
	Columns  []uiColumn `json:"columns"`
}

type uiColumn struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Type  string `json:"type"`
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func NewServer(
	addr,
	accessToken string,
	metric *metrics.Engine,
	audit *audit.Logger,
	approvals approval.RuntimeStore,
	costEngine *cost.Engine,
	semanticEngine *semantic.Engine,
) *Server {
	return &Server{
		addr:        addr,
		accessToken: accessToken,
		metric:      metric,
		audit:       audit,
		approvals:   approvals,
		cost:        costEngine,
		semantic:    semanticEngine,
	}
}

func (s *Server) buildMux() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("/livez", s.handleLive)
	mux.HandleFunc("/readyz", s.handleReady)
	mux.HandleFunc("/healthz", s.handleReady)
	mux.HandleFunc("/metrics", s.withAuth(s.handlePromMetrics))
	mux.HandleFunc("/api/metrics", s.withAuth(s.handleMetrics))
	mux.HandleFunc("/api/ui/schema", s.withAuth(s.handleUISchema))
	mux.HandleFunc("/api/overview", s.withAuth(s.handleOverview))
	mux.HandleFunc("/api/system", s.withAuth(s.withAdmin(s.handleSystem)))
	mux.HandleFunc("/api/audits", s.withAuth(s.handleAudits))
	mux.HandleFunc("/api/traffic", s.withAuth(s.handleTraffic))
	mux.HandleFunc("/api/audits/export", s.withAuth(s.handleAuditsExport))
	mux.HandleFunc("/api/audits/verify", s.withAuth(s.handleAuditsVerify))
	mux.HandleFunc("/api/approvals", s.withAuth(s.withAdmin(s.handleApprovals)))
	mux.HandleFunc("/api/approvals/history", s.withAuth(s.withAdmin(s.handleApprovalHistory)))
	mux.HandleFunc("/api/approvals/history/export", s.withAuth(s.withAdmin(s.handleApprovalHistoryExport)))
	mux.HandleFunc("/api/approvals/resolve", s.withAuth(s.withAdmin(s.handleApprovalResolve)))
	mux.HandleFunc("/api/cost", s.withAuth(s.handleCost))
	mux.HandleFunc("/api/semantic/alerts", s.withAuth(s.withAdmin(s.handleSemanticAlerts)))
	mux.HandleFunc("/api/semantic/unblock", s.withAuth(s.withAdmin(s.handleSemanticUnblock)))
	mux.HandleFunc("/api/settings", s.withAuth(s.withAdmin(s.handleSettings)))
	mux.HandleFunc("/api/config/versions", s.withAuth(s.withAdmin(s.handleConfigVersions)))
	mux.HandleFunc("/api/runtime/baseline", s.withAuth(s.withAdmin(s.handleRuntimeBaseline)))
	mux.HandleFunc("/api/upstream/governance", s.withAuth(s.withAdmin(s.handleUpstreamGovernance)))
	mux.HandleFunc("/api/transparent/interception", s.withAuth(s.withAdmin(s.handleTransparentInterception)))
	mux.HandleFunc("/api/config/rollback", s.withAuth(s.withAdmin(s.handleConfigRollback)))
	mux.HandleFunc("/api/policy/suggestions", s.withAuth(s.withAdmin(s.handlePolicySuggestions)))
	mux.HandleFunc("/api/policy/suggestions/promote", s.withAuth(s.withAdmin(s.handlePolicySuggestionPromote)))
	mux.HandleFunc("/api/policy/suggestions/action", s.withAuth(s.withAdmin(s.handlePolicySuggestionAction)))
	mux.HandleFunc("/api/restart", s.withAuth(s.withAdmin(s.handleRestart)))
	mux.HandleFunc("/api/auth/login", s.handleAuthLogin)
	mux.HandleFunc("/api/auth/me", s.withAuth(s.handleAuthMe))
	mux.HandleFunc("/api/auth/logout", s.withAuth(s.handleAuthLogout))
	mux.HandleFunc("/api/account/password", s.withAuth(s.handleAccountPassword))
	mux.HandleFunc("/api/access/users", s.withAuth(s.handleAccessUsers))
	mux.HandleFunc("/api/access/users/password", s.withAuth(s.handleAccessUserPassword))
	mux.HandleFunc("/api/access/credentials", s.withAuth(s.handleAccessCredentials))
	mux.HandleFunc("/api/access/governance", s.withAuth(s.withAdmin(s.handleAccessGovernance)))
	mux.HandleFunc("/api/token/rotate", s.withAuth(s.withAdmin(s.handleTokenRotate)))
	mux.HandleFunc("/", s.handleIndex)
	return mux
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
		Handler:           s.withRequestLog(s.buildMux()),
		ReadHeaderTimeout: 2 * time.Second,
	}
	s.srvMu.Lock()
	s.server = server
	s.srvMu.Unlock()

	go func() {
		<-ctx.Done()
		_ = s.Shutdown(context.Background())
	}()
	s.tokenMu.RLock()
	hook := s.startHook
	s.tokenMu.RUnlock()
	if hook != nil {
		hook()
	}

	err := server.Serve(ln)
	if err == http.ErrServerClosed {
		return nil
	}
	return err
}

func (s *Server) Shutdown(ctx context.Context) error {
	s.srvMu.Lock()
	server := s.server
	s.server = nil
	s.srvMu.Unlock()
	if server == nil {
		return nil
	}
	return server.Shutdown(ctx)
}

func (s *Server) withRequestLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		traceID := strings.TrimSpace(r.Header.Get("X-Trace-ID"))
		if traceID == "" {
			traceID = newTraceID()
		}
		w.Header().Set("X-Trace-ID", traceID)

		sw := &statusWriter{
			ResponseWriter: w,
			status:         http.StatusOK,
		}
		next.ServeHTTP(sw, r)
		ulog.Info("dashboard_request",
			"trace_id", traceID,
			"method", r.Method,
			"path", r.URL.Path,
			"status", sw.status,
			"duration_ms", time.Since(start).Milliseconds(),
			"remote_addr", r.RemoteAddr,
		)
	})
}

func (s *Server) withAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tokenExpected := s.AccessToken()
		if r.Method == http.MethodGet && r.URL.Path == "/" {
			queryToken := strings.TrimSpace(r.URL.Query().Get("token"))
			if tokenExpected != "" && queryToken != "" {
				if queryToken != tokenExpected {
					writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
					return
				}
				s.setAuthCookie(w, r, queryToken)
				if r.URL.RawQuery != "" {
					http.Redirect(w, r, "/", http.StatusFound)
					return
				}
			}
		}
		if viewer, ok, err := s.authenticateRequestWithSession(r); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		} else if ok {
			next(w, withViewer(r, viewer))
			return
		}

		if tokenExpected == "" {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
			return
		}
		token := s.extractAuthToken(r)
		if token != tokenExpected {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
			return
		}
		next(w, withViewer(r, legacyTokenViewer()))
	}
}

func (s *Server) extractAuthToken(r *http.Request) string {
	token := strings.TrimSpace(r.Header.Get("X-Access-Token"))
	if token != "" {
		return token
	}
	authz := strings.TrimSpace(r.Header.Get("Authorization"))
	if strings.HasPrefix(strings.ToLower(authz), "bearer ") {
		token = strings.TrimSpace(authz[len("Bearer "):])
		if token != "" {
			return token
		}
	}
	if c, err := r.Cookie(authCookieName); err == nil {
		return strings.TrimSpace(c.Value)
	}
	return ""
}

func (s *Server) setAuthCookie(w http.ResponseWriter, r *http.Request, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     authCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   r.TLS != nil,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int((12 * time.Hour).Seconds()),
	})
}

func (s *Server) AccessToken() string {
	s.tokenMu.RLock()
	defer s.tokenMu.RUnlock()
	return s.accessToken
}

func (s *Server) SetAccessToken(token string) {
	s.tokenMu.Lock()
	s.accessToken = token
	s.tokenMu.Unlock()
}

func (s *Server) SetRotateHook(hook func(string)) {
	s.tokenMu.Lock()
	s.rotateHook = hook
	s.tokenMu.Unlock()
}

func (s *Server) SetApprovalResolveHook(hook func(approval.Pending, model.Decision)) {
	s.tokenMu.Lock()
	s.approvalResolveHook = hook
	s.tokenMu.Unlock()
}

func (s *Server) SetSettingsProvider(provider func() map[string]any) {
	s.tokenMu.Lock()
	s.settingsFn = provider
	s.tokenMu.Unlock()
}

func (s *Server) SetSettingsUpdater(updater func(map[string]any) (map[string]any, error)) {
	s.tokenMu.Lock()
	s.settingsSet = updater
	s.tokenMu.Unlock()
}

func (s *Server) SetSystemProvider(provider func() map[string]any) {
	s.tokenMu.Lock()
	s.systemFn = provider
	s.tokenMu.Unlock()
}
func (s *Server) SetConfigVersionsProvider(provider func(string, int) (map[string]any, error)) {
	s.tokenMu.Lock()
	s.configVersionsFn = provider
	s.tokenMu.Unlock()
}

func (s *Server) SetRuntimeBaselineProvider(provider func() (map[string]any, error)) {
	s.tokenMu.Lock()
	s.runtimeBaselineFn = provider
	s.tokenMu.Unlock()
}

func (s *Server) SetUpstreamGovernanceProvider(provider func() (map[string]any, error)) {
	s.tokenMu.Lock()
	s.upstreamGovernanceFn = provider
	s.tokenMu.Unlock()
}

func (s *Server) SetUpstreamGovernanceUpdater(updater func(map[string]any) (map[string]any, error)) {
	s.tokenMu.Lock()
	s.upstreamGovernanceSet = updater
	s.tokenMu.Unlock()
}

func (s *Server) SetTransparentInterceptionProvider(provider func() (map[string]any, error)) {
	s.tokenMu.Lock()
	s.transparentInterceptionFn = provider
	s.tokenMu.Unlock()
}

func (s *Server) SetTransparentInterceptionUpdater(updater func(map[string]any) (map[string]any, error)) {
	s.tokenMu.Lock()
	s.transparentInterceptionSet = updater
	s.tokenMu.Unlock()
}

func (s *Server) SetConfigRollbackHook(hook func(int64) (map[string]any, error)) {
	s.tokenMu.Lock()
	s.configRollbackFn = hook
	s.tokenMu.Unlock()
}

func (s *Server) SetPolicySuggestionsProvider(provider func(string, int) (map[string]any, error)) {
	s.tokenMu.Lock()
	s.policySuggestionsFn = provider
	s.tokenMu.Unlock()
}

func (s *Server) SetPolicySuggestionPromoteHook(hook func(PolicySuggestionPromoteRequest) (map[string]any, error)) {
	s.tokenMu.Lock()
	s.policyPromoteFn = hook
	s.tokenMu.Unlock()
}

func (s *Server) SetPolicySuggestionActionHook(hook func(PolicySuggestionActionRequest) (map[string]any, error)) {
	s.tokenMu.Lock()
	s.policyActionFn = hook
	s.tokenMu.Unlock()
}

func (s *Server) SetRestartHook(hook func(string) error) {
	s.tokenMu.Lock()
	s.restartFn = hook
	s.tokenMu.Unlock()
}

func (s *Server) SetStartHook(hook func()) {
	s.tokenMu.Lock()
	s.startHook = hook
	s.tokenMu.Unlock()
}

func (s *Server) handleLive(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true,
	})
}

func (s *Server) handleReady(w http.ResponseWriter, _ *http.Request) {
	if s.audit != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
		defer cancel()
		if err := s.audit.Ping(ctx); err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{
				"ok":    false,
				"error": "audit backend not ready",
			})
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true,
	})
}

func (s *Server) handleMetrics(w http.ResponseWriter, _ *http.Request) {
	if s.metric == nil {
		writeJSON(w, http.StatusOK, metrics.Snapshot{})
		return
	}
	writeJSON(w, http.StatusOK, s.metric.Snapshot())
}

func (s *Server) handleUISchema(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	writeJSON(w, http.StatusOK, defaultUISchema())
}

func (s *Server) handleOverview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	auditsLimit := intQuery(r.URL.Query().Get("audits_limit"), 120, 1, 500)
	approvalsLimit := intQuery(r.URL.Query().Get("approvals_limit"), 80, 1, 500)
	approvalsHistoryLimit := intQuery(r.URL.Query().Get("approvals_history_limit"), 80, 1, 500)
	semanticLimit := intQuery(r.URL.Query().Get("semantic_limit"), 50, 1, 500)
	approvalsHistoryFilter, err := parseApprovalHistoryFilterFromQuery(r.URL.Query(), "approvals_history_", approvalsHistoryLimit, 500)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	viewer, hasViewer := s.authViewer(r)
	metricsSnapshot := metrics.Snapshot{}
	if s.metric != nil {
		metricsSnapshot = s.metric.Snapshot()
	}

	var costSnapshot any = map[string]any{"enabled": false}
	var costSnap cost.Snapshot
	if s.cost != nil {
		costSnap = s.cost.Snapshot()
		if hasViewer {
			costSnap = filterCostSnapshotForViewer(costSnap, viewer)
		}
		costSnapshot = costSnap
	}

	semanticPayload := map[string]any{
		"snapshot":      map[string]any{"enabled": false},
		"items":         []any{},
		"blocked_items": []any{},
	}
	if hasViewer && viewer.IsAdmin() && s.semantic != nil {
		semanticPayload = map[string]any{
			"snapshot":      s.semantic.Snapshot(),
			"items":         s.semantic.ListAlerts(semanticLimit),
			"blocked_items": s.semantic.ListBlocked(semanticLimit),
		}
	}

	audits := []model.AuditEvent{}
	if s.audit != nil {
		items, err := s.audit.ListRecent(auditsLimit)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		audits = filterTimelineAuditEvents(enrichAuditEventsWithCost(items, costSnap))
		if hasViewer {
			audits = filterAuditEventsForViewer(audits, viewer)
		}
	}

	approvals := []approval.Pending{}
	if hasViewer && viewer.IsAdmin() && s.approvals != nil {
		approvals = s.approvals.ListPending(approvalsLimit)
	}
	approvalsHistory := []approval.Pending{}
	if hasViewer && viewer.IsAdmin() && s.approvals != nil {
		approvalsHistory = s.approvals.QueryHistory(approvalsHistoryFilter)
	}
	systemPayload := map[string]any{}
	if hasViewer && viewer.IsAdmin() {
		s.tokenMu.RLock()
		systemProvider := s.systemFn
		s.tokenMu.RUnlock()
		if systemProvider != nil {
			if snapshot := systemProvider(); snapshot != nil {
				systemPayload = snapshot
			}
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"metrics":           metricsSnapshot,
		"cost":              costSnapshot,
		"semantic":          semanticPayload,
		"audits":            map[string]any{"items": audits},
		"approvals":         map[string]any{"items": approvals},
		"approvals_history": map[string]any{"items": approvalsHistory},
		"system":            systemPayload,
	})
}

func (s *Server) handleSystem(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	s.tokenMu.RLock()
	provider := s.systemFn
	s.tokenMu.RUnlock()
	out := map[string]any{}
	if provider != nil {
		if snapshot := provider(); snapshot != nil {
			out = snapshot
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handlePromMetrics(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")

	m := metrics.Snapshot{}
	if s.metric != nil {
		m = s.metric.Snapshot()
	}

	costBlocked := 0
	if s.cost != nil {
		costBlocked = s.cost.Snapshot().BlockedSessions
	}

	semanticBlocked := 0
	if s.semantic != nil {
		semanticBlocked = s.semantic.Snapshot().BlockedSessions
	}

	outboxDepth := int64(0)
	outboxPendingBytes := int64(0)
	outboxRetries := int64(0)
	outboxOverflow := int64(0)
	preflightTimeoutStreak := int64(0)
	preflightEscalated := int64(0)
	s.tokenMu.RLock()
	systemProvider := s.systemFn
	s.tokenMu.RUnlock()
	if systemProvider != nil {
		system := systemProvider()
		if enterpriseRaw, ok := system["enterprise"]; ok {
			if enterpriseMap, ok := enterpriseRaw.(map[string]any); ok {
				if outboxRaw, ok := enterpriseMap["outbox"]; ok {
					if outboxMap, ok := outboxRaw.(map[string]any); ok {
						outboxDepth = toInt64Prom(outboxMap["depth"])
						outboxPendingBytes = toInt64Prom(outboxMap["pending_bytes"])
						outboxRetries = toInt64Prom(outboxMap["retry_count"])
						outboxOverflow = toInt64Prom(outboxMap["overflow_count"])
					}
				}
				if preflightRaw, ok := enterpriseMap["preflight"]; ok {
					if preflightMap, ok := preflightRaw.(map[string]any); ok {
						preflightTimeoutStreak = toInt64Prom(preflightMap["timeout_streak"])
						if toInt64Prom(preflightMap["escalated"]) > 0 {
							preflightEscalated = 1
						}
					}
				}
			}
		}
	}

	_, _ = fmt.Fprintf(w, "# HELP indie_tool_calls_qps Tool calls per second in the last 10s window.\n")
	_, _ = fmt.Fprintf(w, "# TYPE indie_tool_calls_qps gauge\n")
	_, _ = fmt.Fprintf(w, "indie_tool_calls_qps %f\n", m.QPS)

	_, _ = fmt.Fprintf(w, "# HELP indie_deny_rate_60s Deny rate percentage in the last 60s window.\n")
	_, _ = fmt.Fprintf(w, "# TYPE indie_deny_rate_60s gauge\n")
	_, _ = fmt.Fprintf(w, "indie_deny_rate_60s %f\n", m.DenyRate)

	_, _ = fmt.Fprintf(w, "# HELP indie_pending_queue Current pending HITL approvals.\n")
	_, _ = fmt.Fprintf(w, "# TYPE indie_pending_queue gauge\n")
	_, _ = fmt.Fprintf(w, "indie_pending_queue %d\n", m.Pending)

	_, _ = fmt.Fprintf(w, "# HELP indie_mtta_seconds Mean time to approve in the last 15m.\n")
	_, _ = fmt.Fprintf(w, "# TYPE indie_mtta_seconds gauge\n")
	_, _ = fmt.Fprintf(w, "indie_mtta_seconds %f\n", m.MTTA)

	_, _ = fmt.Fprintf(w, "# HELP indie_tool_calls_24h_total Tool calls processed in the last 24h window.\n")
	_, _ = fmt.Fprintf(w, "# TYPE indie_tool_calls_24h_total gauge\n")
	_, _ = fmt.Fprintf(w, "indie_tool_calls_24h_total %d\n", m.Processed24h)

	if len(m.Channels) > 0 {
		channels := make([]string, 0, len(m.Channels))
		for channel := range m.Channels {
			channels = append(channels, channel)
		}
		sort.Strings(channels)

		_, _ = fmt.Fprintf(w, "# HELP indie_tool_calls_qps_channel Tool calls per second by traffic channel in the last 10s window.\n")
		_, _ = fmt.Fprintf(w, "# TYPE indie_tool_calls_qps_channel gauge\n")
		for _, channel := range channels {
			snapshot := m.Channels[channel]
			_, _ = fmt.Fprintf(w, "indie_tool_calls_qps_channel{channel=%q} %f\n", channel, snapshot.QPS)
		}

		_, _ = fmt.Fprintf(w, "# HELP indie_deny_rate_60s_channel Deny rate percentage by traffic channel in the last 60s window.\n")
		_, _ = fmt.Fprintf(w, "# TYPE indie_deny_rate_60s_channel gauge\n")
		for _, channel := range channels {
			snapshot := m.Channels[channel]
			_, _ = fmt.Fprintf(w, "indie_deny_rate_60s_channel{channel=%q} %f\n", channel, snapshot.DenyRate)
		}

		_, _ = fmt.Fprintf(w, "# HELP indie_tool_calls_24h_channel_total Tool calls processed by traffic channel in the last 24h window.\n")
		_, _ = fmt.Fprintf(w, "# TYPE indie_tool_calls_24h_channel_total gauge\n")
		for _, channel := range channels {
			snapshot := m.Channels[channel]
			_, _ = fmt.Fprintf(w, "indie_tool_calls_24h_channel_total{channel=%q} %d\n", channel, snapshot.Processed24h)
		}
	}

	_, _ = fmt.Fprintf(w, "# HELP indie_cost_blocked_sessions Sessions blocked by cost breaker.\n")
	_, _ = fmt.Fprintf(w, "# TYPE indie_cost_blocked_sessions gauge\n")
	_, _ = fmt.Fprintf(w, "indie_cost_blocked_sessions %d\n", costBlocked)

	_, _ = fmt.Fprintf(w, "# HELP indie_semantic_blocked_sessions Sessions blocked by semantic drift.\n")
	_, _ = fmt.Fprintf(w, "# TYPE indie_semantic_blocked_sessions gauge\n")
	_, _ = fmt.Fprintf(w, "indie_semantic_blocked_sessions %d\n", semanticBlocked)

	_, _ = fmt.Fprintf(w, "# HELP indie_enterprise_outbox_depth Pending enterprise audit outbox records.\n")
	_, _ = fmt.Fprintf(w, "# TYPE indie_enterprise_outbox_depth gauge\n")
	_, _ = fmt.Fprintf(w, "indie_enterprise_outbox_depth %d\n", outboxDepth)

	_, _ = fmt.Fprintf(w, "# HELP indie_enterprise_outbox_pending_bytes Pending enterprise audit outbox bytes.\n")
	_, _ = fmt.Fprintf(w, "# TYPE indie_enterprise_outbox_pending_bytes gauge\n")
	_, _ = fmt.Fprintf(w, "indie_enterprise_outbox_pending_bytes %d\n", outboxPendingBytes)

	_, _ = fmt.Fprintf(w, "# HELP indie_enterprise_outbox_retries_total Enterprise audit outbox retry attempts.\n")
	_, _ = fmt.Fprintf(w, "# TYPE indie_enterprise_outbox_retries_total gauge\n")
	_, _ = fmt.Fprintf(w, "indie_enterprise_outbox_retries_total %d\n", outboxRetries)

	_, _ = fmt.Fprintf(w, "# HELP indie_enterprise_outbox_overflow_total Enterprise audit outbox overflow evictions.\n")
	_, _ = fmt.Fprintf(w, "# TYPE indie_enterprise_outbox_overflow_total gauge\n")
	_, _ = fmt.Fprintf(w, "indie_enterprise_outbox_overflow_total %d\n", outboxOverflow)

	_, _ = fmt.Fprintf(w, "# HELP indie_preflight_timeout_streak Consecutive preflight scanner timeouts.\n")
	_, _ = fmt.Fprintf(w, "# TYPE indie_preflight_timeout_streak gauge\n")
	_, _ = fmt.Fprintf(w, "indie_preflight_timeout_streak %d\n", preflightTimeoutStreak)

	_, _ = fmt.Fprintf(w, "# HELP indie_preflight_fail_closed_active Whether preflight circuit breaker is in fail-closed mode.\n")
	_, _ = fmt.Fprintf(w, "# TYPE indie_preflight_fail_closed_active gauge\n")
	_, _ = fmt.Fprintf(w, "indie_preflight_fail_closed_active %d\n", preflightEscalated)
}

func toInt64Prom(v any) int64 {
	switch value := v.(type) {
	case int:
		return int64(value)
	case int64:
		return value
	case bool:
		if value {
			return 1
		}
		return 0
	case float64:
		return int64(value)
	case json.Number:
		if n, err := value.Int64(); err == nil {
			return n
		}
		return 0
	default:
		return 0
	}
}

func (s *Server) handleCost(w http.ResponseWriter, r *http.Request) {
	if s.cost == nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"enabled": false,
		})
		return
	}
	snapshot := s.cost.Snapshot()
	if viewer, ok := s.authViewer(r); ok {
		snapshot = filterCostSnapshotForViewer(snapshot, viewer)
	}
	writeJSON(w, http.StatusOK, snapshot)
}

func (s *Server) handleAudits(w http.ResponseWriter, r *http.Request) {
	sourceLimit := intQuery(r.URL.Query().Get("source_limit"), 3000, 1, 50000)
	if raw := r.URL.Query().Get("limit"); raw != "" {
		// Backward-compatible alias for source_limit.
		if n, err := strconv.Atoi(raw); err == nil {
			sourceLimit = intQuery(strconv.Itoa(n), sourceLimit, 1, 50000)
		}
	}
	hasPage := strings.TrimSpace(r.URL.Query().Get("page")) != ""
	hasPageSize := strings.TrimSpace(r.URL.Query().Get("page_size")) != ""
	page := intQuery(r.URL.Query().Get("page"), 1, 1, 1000000)
	pageSize := intQuery(r.URL.Query().Get("page_size"), 100, 1, 1000)
	mode := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("mode")))
	if mode == "" {
		mode = "all"
	}
	if s.audit == nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"items":      []model.AuditEvent{},
			"total":      0,
			"page":       page,
			"page_size":  pageSize,
			"has_more":   false,
			"mode":       mode,
			"source":     0,
			"source_cap": sourceLimit,
		})
		return
	}
	items, err := s.audit.ListRecent(sourceLimit)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	costSnap := cost.Snapshot{}
	if s.cost != nil {
		costSnap = s.cost.Snapshot()
	}
	items = enrichAuditEventsWithCost(items, costSnap)
	switch mode {
	case "timeline":
		items = filterTimelineAuditEvents(items)
	case "traffic":
		items = filterTrafficAuditEvents(items)
	}
	filtered, err := filterAuditEventsByQuery(items, r.URL.Query())
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	items = filtered
	paged := items
	total := len(items)
	hasMore := false
	if hasPage || hasPageSize {
		paged, total, hasMore = paginateAuditEvents(items, page, pageSize)
	} else {
		page = 1
		pageSize = len(items)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items":      paged,
		"total":      total,
		"page":       page,
		"page_size":  pageSize,
		"has_more":   hasMore,
		"mode":       mode,
		"source":     len(items),
		"source_cap": sourceLimit,
	})
}

func (s *Server) handleTraffic(w http.ResponseWriter, r *http.Request) {
	values := r.URL.Query()
	// Keep parity with /api/audits so UI can share pagination contracts.
	q := values
	if q.Get("mode") == "" {
		q = cloneValues(values)
		q.Set("mode", "traffic")
	}
	r2 := *r
	r2.URL = cloneURL(r.URL)
	r2.URL.RawQuery = q.Encode()
	s.handleAudits(w, &r2)
}

func filterAuditEventsByQuery(items []model.AuditEvent, values url.Values) ([]model.AuditEvent, error) {
	if len(items) == 0 {
		return items, nil
	}
	decision := strings.ToUpper(strings.TrimSpace(values.Get("decision")))
	channel := strings.ToUpper(strings.TrimSpace(values.Get("channel")))
	protocol := strings.ToLower(strings.TrimSpace(values.Get("protocol")))
	provider := strings.ToLower(strings.TrimSpace(values.Get("provider")))
	deploymentMode := strings.ToLower(strings.TrimSpace(values.Get("deployment_mode")))
	nodeID := strings.ToLower(strings.TrimSpace(values.Get("node_id")))
	modelFilter := strings.ToLower(strings.TrimSpace(values.Get("model")))
	repo := strings.ToLower(strings.TrimSpace(values.Get("repo")))
	sessionNeedle := strings.ToLower(strings.TrimSpace(values.Get("session")))
	requestNeedle := strings.ToLower(strings.TrimSpace(values.Get("request_id")))
	apiKeyNeedle := strings.ToLower(strings.TrimSpace(values.Get("api_key")))
	ingressMode := strings.ToLower(strings.TrimSpace(values.Get("ingress_mode")))
	upstreamProfile := strings.ToLower(strings.TrimSpace(values.Get("upstream_profile_id")))
	routeSource := strings.ToLower(strings.TrimSpace(values.Get("route_source")))
	originalTarget := strings.ToLower(strings.TrimSpace(values.Get("original_target")))
	keyword := strings.ToLower(strings.TrimSpace(values.Get("keyword")))

	var (
		from time.Time
		to   time.Time
	)
	if raw := strings.TrimSpace(values.Get("window")); raw != "" {
		start, end, err := parseTimeWindow(raw, time.Now())
		if err != nil {
			return nil, fmt.Errorf("invalid window: %w", err)
		}
		from = start
		to = end
	}
	if raw := strings.TrimSpace(values.Get("from")); raw != "" {
		parsed, err := parseTimestamp(raw)
		if err != nil {
			return nil, fmt.Errorf("invalid from: %w", err)
		}
		from = parsed
	}
	if raw := strings.TrimSpace(values.Get("to")); raw != "" {
		parsed, err := parseTimestamp(raw)
		if err != nil {
			return nil, fmt.Errorf("invalid to: %w", err)
		}
		to = parsed
	}
	if !from.IsZero() && !to.IsZero() && to.Before(from) {
		return nil, errors.New("to must be >= from")
	}

	out := make([]model.AuditEvent, 0, len(items))
	for _, item := range items {
		if decision != "" && decision != "ALL" && strings.ToUpper(strings.TrimSpace(string(item.Decision))) != decision {
			continue
		}
		if channel != "" && channel != "ALL" && strings.ToUpper(strings.TrimSpace(string(item.Channel))) != channel {
			continue
		}
		if protocol != "" && protocol != "all" {
			itemProtocol := strings.ToLower(strings.TrimSpace(inferAuditProtocol(item)))
			if itemProtocol != protocol {
				continue
			}
		}
		if provider != "" && provider != "all" {
			itemProvider := strings.ToLower(strings.TrimSpace(inferAuditProvider(item)))
			if itemProvider != provider {
				continue
			}
		}
		itemModel := strings.ToLower(strings.TrimSpace(auditModelFromEvent(item)))
		if modelFilter != "" && modelFilter != "all" && itemModel != modelFilter {
			continue
		}
		itemNodeID := strings.ToLower(strings.TrimSpace(auditNodeIDFromEvent(item)))
		if nodeID != "" && nodeID != "all" && itemNodeID != nodeID {
			continue
		}
		itemDeploymentMode := strings.ToLower(strings.TrimSpace(auditDeploymentModeFromEvent(item)))
		if deploymentMode != "" && deploymentMode != "all" && itemDeploymentMode != deploymentMode {
			continue
		}
		itemRepo := strings.ToLower(strings.TrimSpace(auditRepoFromEvent(item)))
		if repo != "" && repo != "all" && itemRepo != repo {
			continue
		}
		itemIngressMode := strings.ToLower(strings.TrimSpace(auditIngressModeFromEvent(item)))
		if ingressMode != "" && ingressMode != "all" && itemIngressMode != ingressMode {
			continue
		}
		itemUpstreamProfile := strings.ToLower(strings.TrimSpace(auditUpstreamProfileFromEvent(item)))
		if upstreamProfile != "" && upstreamProfile != "all" && itemUpstreamProfile != upstreamProfile {
			continue
		}
		itemRouteSource := strings.ToLower(strings.TrimSpace(auditRouteSourceFromEvent(item)))
		if routeSource != "" && routeSource != "all" && itemRouteSource != routeSource {
			continue
		}
		itemOriginalTarget := strings.ToLower(strings.TrimSpace(auditOriginalTargetFromEvent(item)))
		if originalTarget != "" && !strings.Contains(itemOriginalTarget, originalTarget) {
			continue
		}
		if sessionNeedle != "" && !strings.Contains(strings.ToLower(item.SessionID), sessionNeedle) {
			continue
		}
		if requestNeedle != "" && !strings.Contains(strings.ToLower(item.RequestID), requestNeedle) {
			continue
		}
		if apiKeyNeedle != "" {
			apiKey := strings.ToLower(strings.TrimSpace(item.APIKey))
			if !strings.Contains(apiKey, apiKeyNeedle) {
				continue
			}
		}
		if !from.IsZero() && item.Timestamp.Before(from) {
			continue
		}
		if !to.IsZero() && item.Timestamp.After(to) {
			continue
		}
		if keyword != "" {
			fields := []string{
				strings.ToLower(item.RequestID),
				strings.ToLower(item.SessionID),
				strings.ToLower(item.ToolName),
				strings.ToLower(item.Method),
				strings.ToLower(item.Reason),
				strings.ToLower(string(item.Channel)),
				strings.ToLower(string(item.Decision)),
				itemRepo,
				itemNodeID,
				itemDeploymentMode,
				strings.ToLower(item.Protocol),
				strings.ToLower(item.Provider),
				itemModel,
				strings.ToLower(item.APIKey),
				itemIngressMode,
				itemUpstreamProfile,
				itemRouteSource,
				itemOriginalTarget,
			}
			hit := false
			for _, field := range fields {
				if strings.Contains(field, keyword) {
					hit = true
					break
				}
			}
			if !hit {
				continue
			}
		}
		out = append(out, item)
	}
	return out, nil
}

func filterTimelineAuditEvents(items []model.AuditEvent) []model.AuditEvent {
	return items
}

func filterTrafficAuditEvents(items []model.AuditEvent) []model.AuditEvent {
	if len(items) == 0 {
		return items
	}
	out := make([]model.AuditEvent, 0, len(items))
	for _, item := range items {
		if strings.TrimSpace(string(item.Channel)) == "" {
			continue
		}
		out = append(out, item)
	}
	return out
}

func paginateAuditEvents(items []model.AuditEvent, page, pageSize int) ([]model.AuditEvent, int, bool) {
	total := len(items)
	if total == 0 {
		return []model.AuditEvent{}, 0, false
	}
	start := (page - 1) * pageSize
	if start >= total {
		return []model.AuditEvent{}, total, false
	}
	end := start + pageSize
	if end > total {
		end = total
	}
	paged := make([]model.AuditEvent, end-start)
	copy(paged, items[start:end])
	return paged, total, end < total
}

func cloneValues(src url.Values) url.Values {
	out := make(url.Values, len(src))
	for k, v := range src {
		cp := make([]string, len(v))
		copy(cp, v)
		out[k] = cp
	}
	return out
}

func cloneURL(src *url.URL) *url.URL {
	if src == nil {
		return &url.URL{}
	}
	dst := *src
	return &dst
}

func enrichAuditEventsWithCost(items []model.AuditEvent, snap cost.Snapshot) []model.AuditEvent {
	if len(items) == 0 {
		return items
	}
	sessionsByID := make(map[string]cost.SessionSnapshot, len(snap.Sessions))
	for _, session := range snap.Sessions {
		sid := strings.TrimSpace(session.SessionID)
		if sid == "" {
			continue
		}
		sessionsByID[sid] = session
	}
	out := make([]model.AuditEvent, len(items))
	copy(out, items)
	for i := range out {
		enrichAuditRepoIdentity(&out[i])
		if session, ok := sessionsByID[strings.TrimSpace(out[i].SessionID)]; ok {
			if out[i].Protocol == "" {
				out[i].Protocol = strings.TrimSpace(session.Protocol)
			}
			if out[i].Provider == "" {
				out[i].Provider = strings.TrimSpace(session.Provider)
			}
			if out[i].APIKey == "" {
				out[i].APIKey = strings.TrimSpace(session.APIKey)
			}
			if strings.TrimSpace(out[i].NodeID) == "" {
				out[i].NodeID = strings.TrimSpace(session.NodeID)
			}
			if strings.TrimSpace(out[i].DeploymentMode) == "" {
				out[i].DeploymentMode = strings.TrimSpace(session.DeploymentMode)
			}
			if strings.TrimSpace(auditModelFromEvent(out[i])) == "" && strings.TrimSpace(session.Model) != "" {
				if out[i].Identity == nil {
					out[i].Identity = make(map[string]string, 2)
				}
				out[i].Identity["model"] = strings.TrimSpace(session.Model)
			}
			if strings.TrimSpace(auditIngressModeFromEvent(out[i])) == "" && strings.TrimSpace(session.IngressMode) != "" {
				if out[i].Identity == nil {
					out[i].Identity = make(map[string]string, 1)
				}
				out[i].Identity["ingress_mode"] = strings.TrimSpace(session.IngressMode)
			}
		}
		out[i].NodeID = auditNodeIDFromEvent(out[i])
		out[i].DeploymentMode = auditDeploymentModeFromEvent(out[i])
		out[i].Protocol = inferAuditProtocol(out[i])
		if strings.TrimSpace(out[i].Provider) == "" {
			out[i].Provider = inferAuditProvider(out[i])
		}
		if strings.TrimSpace(out[i].Action) == "" {
			out[i].Action = strings.TrimSpace(out[i].Method)
		}
	}
	return out
}

func enrichAuditRepoIdentity(item *model.AuditEvent) {
	if item == nil {
		return
	}
	repo := strings.TrimSpace(auditRepoFromEvent(*item))
	if repo == "" {
		return
	}
	item.Repo = repo
	if item.Identity == nil {
		item.Identity = make(map[string]string, 1)
	}
	if strings.TrimSpace(item.Identity["repo_path"]) == "" && looksLikeRepoPath(repo) {
		item.Identity["repo_path"] = repo
	}
	if strings.TrimSpace(item.Identity["repo_remote"]) == "" && looksLikeRepoRemote(repo) {
		item.Identity["repo_remote"] = repo
	}
}

func inferAuditProtocol(item model.AuditEvent) string {
	protocol := strings.ToLower(strings.TrimSpace(item.Protocol))
	if protocol != "" && protocol != "other" {
		return protocol
	}
	if item.Identity != nil {
		if inferred := strings.ToLower(strings.TrimSpace(item.Identity["protocol"])); inferred != "" && inferred != "other" {
			return inferred
		}
	}
	provider := strings.ToLower(strings.TrimSpace(item.Provider))
	if provider == "" {
		provider = inferProviderFromAPIKey(item.APIKey)
	}
	if provider == "claude" || provider == "anthropic" {
		return "claude_code"
	}
	channel := strings.ToLower(strings.TrimSpace(string(item.Channel)))
	if channel == strings.ToLower(string(model.ChannelHostGuard)) {
		return "host_guard"
	}
	if channel == strings.ToLower(string(model.ChannelLHTTP)) || channel == strings.ToLower(string(model.ChannelCHTTPS)) {
		return "openai_compatible"
	}
	if strings.Contains(channel, "https") || strings.Contains(channel, "http") {
		return "openai_compatible"
	}
	m := strings.ToLower(strings.TrimSpace(item.Method))
	switch {
	case strings.Contains(m, "claude"):
		return "claude_code"
	case m == "tools/call", m == "call_tool", m == "tool.call":
		return "openai_compatible"
	case strings.HasPrefix(m, "https/"), strings.HasPrefix(m, "http/"), strings.HasPrefix(m, "https_"), strings.HasPrefix(m, "http_"):
		return "openai_compatible"
	default:
		return "other"
	}
}

func inferAuditProvider(item model.AuditEvent) string {
	provider := strings.ToLower(strings.TrimSpace(item.Provider))
	if provider != "" {
		return provider
	}
	if item.Identity != nil {
		if inferred := strings.ToLower(strings.TrimSpace(item.Identity["provider"])); inferred != "" {
			return inferred
		}
	}
	if keyProvider := inferProviderFromAPIKey(item.APIKey); keyProvider != "" {
		return keyProvider
	}
	protocol := strings.ToLower(strings.TrimSpace(item.Protocol))
	if protocol == "" || protocol == "other" {
		protocol = inferAuditProtocol(item)
	}
	switch protocol {
	case "claude_code":
		return "claude"
	case "openai_compatible":
		return "openai"
	}
	if reasonProvider := inferProviderFromReason(item.Reason); reasonProvider != "" {
		return reasonProvider
	}
	m := strings.ToLower(strings.TrimSpace(item.Method))
	switch {
	case strings.Contains(m, "claude"):
		return "claude"
	case strings.Contains(m, "openai"), strings.Contains(m, "responses"):
		return "openai"
	default:
		return ""
	}
}

func auditNodeIDFromEvent(item model.AuditEvent) string {
	if nodeID := strings.TrimSpace(item.NodeID); nodeID != "" {
		return nodeID
	}
	if item.Identity != nil {
		if nodeID := strings.TrimSpace(item.Identity["node_id"]); nodeID != "" {
			return nodeID
		}
	}
	return ""
}

func auditDeploymentModeFromEvent(item model.AuditEvent) string {
	if mode := strings.TrimSpace(item.DeploymentMode); mode != "" {
		return mode
	}
	if item.Identity != nil {
		if mode := strings.TrimSpace(item.Identity["deployment_mode"]); mode != "" {
			return mode
		}
	}
	return ""
}

func auditIngressModeFromEvent(item model.AuditEvent) string {
	if item.Identity != nil {
		if mode := strings.ToLower(strings.TrimSpace(item.Identity["ingress_mode"])); mode != "" {
			return mode
		}
	}
	channel := strings.ToLower(strings.TrimSpace(string(item.Channel)))
	method := strings.ToLower(strings.TrimSpace(item.Method))
	switch {
	case strings.HasPrefix(method, "single_entry/"), channel == strings.ToLower(string(model.ChannelLHTTP)):
		return "base_url"
	case method == "https/connect", method == "http/connect", method == "https/mitm_request", channel == strings.ToLower(string(model.ChannelCHTTPS)):
		return "explicit_proxy"
	default:
		return ""
	}
}

func auditRouteSourceFromEvent(item model.AuditEvent) string {
	if item.Identity == nil {
		return ""
	}
	return strings.TrimSpace(item.Identity["route_source"])
}

func auditUpstreamProfileFromEvent(item model.AuditEvent) string {
	if item.Identity == nil {
		return ""
	}
	return strings.TrimSpace(item.Identity["upstream_profile_id"])
}

func auditOriginalTargetFromEvent(item model.AuditEvent) string {
	if item.Identity == nil {
		return ""
	}
	if raw := strings.TrimSpace(item.Identity["original_target"]); raw != "" {
		return raw
	}
	host := strings.TrimSpace(item.Identity["original_target_host"])
	port := strings.TrimSpace(item.Identity["original_target_port"])
	path := strings.TrimSpace(item.Identity["original_target_path"])
	query := strings.TrimSpace(item.Identity["original_target_query"])
	if host != "" || port != "" || path != "" || query != "" {
		target := host
		if port != "" {
			if target != "" {
				target += ":" + port
			} else {
				target = ":" + port
			}
		}
		target += path
		if query != "" {
			target += "?" + query
		}
		return strings.TrimSpace(target)
	}
	if connectTarget := strings.TrimSpace(item.Identity["connect_target"]); connectTarget != "" && auditIngressModeFromEvent(item) != "base_url" {
		return connectTarget
	}
	return ""
}

func auditModelFromEvent(item model.AuditEvent) string {
	if item.Identity != nil {
		if modelName := strings.TrimSpace(item.Identity["model"]); modelName != "" {
			return modelName
		}
	}
	// Keep backward compatibility with potential future top-level fields.
	if modelName := strings.TrimSpace(item.Action); strings.HasPrefix(strings.ToLower(modelName), "model:") {
		return strings.TrimSpace(strings.TrimPrefix(modelName, "model:"))
	}
	return ""
}

func inferProviderFromAPIKey(raw string) string {
	key := strings.ToLower(strings.TrimSpace(raw))
	switch {
	case strings.HasPrefix(key, "sk-ant-"):
		return "claude"
	case strings.HasPrefix(key, "sk-"):
		return "openai"
	default:
		return ""
	}
}

func inferProviderFromReason(reason string) string {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return ""
	}
	parts := strings.Split(reason, ":")
	if len(parts) == 0 {
		return ""
	}
	host := strings.TrimSpace(parts[len(parts)-1])
	if strings.Contains(host, ":") {
		if h, p, err := net.SplitHostPort(host); err == nil && h != "" && p != "" {
			host = h
		} else if i := strings.LastIndex(host, ":"); i > 0 {
			host = host[:i]
		}
	}
	if strings.Contains(host, " ") || !strings.Contains(host, ".") {
		return ""
	}
	return inferProviderFromHost(host)
}

func inferProviderFromHost(host string) string {
	host = strings.ToLower(strings.TrimSpace(host))
	host = strings.TrimPrefix(host, "*.")
	host = strings.TrimSuffix(host, ".")
	switch {
	case host == "":
		return ""
	case strings.Contains(host, "anthropic.com"):
		return "claude"
	case strings.Contains(host, "openai.com"), strings.Contains(host, "openai.azure.com"):
		return "openai"
	case strings.Contains(host, "openrouter.ai"):
		return "openrouter"
	case strings.Contains(host, "deepseek.com"):
		return "deepseek"
	case strings.Contains(host, "x.ai"), strings.Contains(host, "grok"):
		return "xai"
	case strings.Contains(host, "gemini"), strings.Contains(host, "googleapis.com"):
		return "google"
	default:
		return ""
	}
}

func looksLikeRepoPath(value string) bool {
	value = strings.TrimSpace(value)
	return strings.HasPrefix(value, "/") || strings.HasPrefix(value, "./") || strings.Contains(value, "/")
}

func looksLikeRepoRemote(value string) bool {
	value = strings.TrimSpace(value)
	return strings.Contains(value, "://") || strings.HasSuffix(value, ".git")
}

func auditRepoFromEvent(item model.AuditEvent) string {
	if repo := strings.TrimSpace(item.Repo); repo != "" {
		return repo
	}
	if item.Identity != nil {
		if repoPath := strings.TrimSpace(item.Identity["repo_path"]); repoPath != "" {
			return repoPath
		}
		if repoRoot := strings.TrimSpace(item.Identity["repo_root"]); repoRoot != "" {
			return repoRoot
		}
		if repoRemote := strings.TrimSpace(item.Identity["repo_remote"]); repoRemote != "" {
			return repoRemote
		}
	}
	subject := strings.TrimSpace(item.Subject)
	if subject != "" {
		if strings.HasPrefix(subject, "/") || strings.Contains(subject, "://") || strings.HasSuffix(subject, ".git") {
			return subject
		}
	}
	return ""
}

func (s *Server) handleAuditsExport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	limit := 10000
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil {
			limit = n
		}
	}
	ts := time.Now().UTC().Format("20060102T150405Z")
	w.Header().Set("Content-Type", "application/x-ndjson")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=indie-audits-%s.ndjson", ts))
	if err := s.audit.ExportNDJSON(w, limit); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
}

func (s *Server) handleAuditsVerify(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	limit := 10000
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil {
			limit = n
		}
	}
	result, err := s.audit.VerifyChain(limit)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleApprovals(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	limit := 100
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil {
			limit = n
		}
	}
	items := s.approvals.ListPending(limit)
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleApprovalHistory(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	if s.approvals == nil {
		writeJSON(w, http.StatusOK, map[string]any{"items": []any{}})
		return
	}
	filter, err := parseApprovalHistoryFilterFromQuery(r.URL.Query(), "", 100, 500)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	items := s.approvals.QueryHistory(filter)
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleApprovalHistoryExport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	filter, err := parseApprovalHistoryFilterFromQuery(r.URL.Query(), "", 50000, 50000)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	ts := time.Now().UTC().Format("20060102T150405Z")
	w.Header().Set("Content-Type", "application/x-ndjson")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=indie-approvals-history-%s.ndjson", ts))
	if s.approvals == nil {
		return
	}
	encoder := json.NewEncoder(w)
	for _, item := range s.approvals.QueryHistory(filter) {
		if err := encoder.Encode(item); err != nil {
			return
		}
	}
}

func (s *Server) handleApprovalResolve(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	var req struct {
		RequestID string `json:"request_id"`
		Nonce     string `json:"nonce"`
		Decision  string `json:"decision"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json body"})
		return
	}
	if req.RequestID == "" || req.Nonce == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "request_id and nonce are required"})
		return
	}

	decision := model.Deny
	switch strings.ToUpper(req.Decision) {
	case "ALLOW", "APPROVE":
		decision = model.Allow
	case "DENY":
		decision = model.Deny
	default:
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "decision must be ALLOW or DENY"})
		return
	}

	item, err := s.approvals.Resolve(req.RequestID, req.Nonce, decision)
	if err != nil {
		switch {
		case errors.Is(err, approval.ErrNotFound):
			writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		case errors.Is(err, approval.ErrNonce), errors.Is(err, approval.ErrExpired), errors.Is(err, approval.ErrResolved):
			writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		default:
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		return
	}
	if s.approvalResolveHook != nil {
		s.approvalResolveHook(item, decision)
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) handleSemanticAlerts(w http.ResponseWriter, r *http.Request) {
	if s.semantic == nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"snapshot":      map[string]any{"enabled": false},
			"items":         []any{},
			"blocked_items": []any{},
		})
		return
	}
	limit := 100
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil {
			limit = n
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"snapshot":      s.semantic.Snapshot(),
		"items":         s.semantic.ListAlerts(limit),
		"blocked_items": s.semantic.ListBlocked(limit),
	})
}

func (s *Server) handleSemanticUnblock(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	if s.semantic == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "semantic engine not available"})
		return
	}
	var req struct {
		SessionID string `json:"session_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid semantic unblock payload"})
		return
	}
	req.SessionID = strings.TrimSpace(req.SessionID)
	if req.SessionID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "session_id is required"})
		return
	}
	unblocked := s.semantic.UnblockSession(req.SessionID)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"session_id": req.SessionID,
		"unblocked":  unblocked,
	})
}

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.tokenMu.RLock()
		provider := s.settingsFn
		s.tokenMu.RUnlock()

		settings := map[string]any{
			"values": map[string]any{},
			"runtime_mutable": []string{
				"mode",
				"fail_strategy",
				"policy_file",
				"approval.timeout_seconds",
				"semantic.*",
				"sse.*",
				"cost.*",
			},
			"restart_required": []string{
				"channels.*",
				"protocol",
				"console.listen",
				"audit.*",
				"sessions.*",
				"pricing.*",
			},
		}
		if provider != nil {
			if snapshot := provider(); snapshot != nil {
				settings = snapshot
			}
		}
		writeJSON(w, http.StatusOK, settings)
	case http.MethodPost:
		s.tokenMu.RLock()
		updater := s.settingsSet
		s.tokenMu.RUnlock()
		if updater == nil {
			writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "settings update is not enabled"})
			return
		}

		var req struct {
			Changes map[string]any `json:"changes"`
			Patch   map[string]any `json:"patch"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json body"})
			return
		}
		changes := req.Changes
		if len(changes) == 0 {
			changes = req.Patch
		}
		if len(changes) == 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "changes are required"})
			return
		}
		result, err := updater(changes)
		if err != nil {
			status := http.StatusInternalServerError
			if errors.Is(err, ErrBadSettingsRequest) {
				status = http.StatusBadRequest
			}
			writeJSON(w, status, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, result)
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
	}
}

func (s *Server) handleConfigVersions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	s.tokenMu.RLock()
	provider := s.configVersionsFn
	s.tokenMu.RUnlock()
	if provider == nil {
		writeJSON(w, http.StatusOK, map[string]any{"items": []any{}})
		return
	}
	limit := intQuery(r.URL.Query().Get("limit"), 50, 1, 1000)
	result, err := provider(strings.TrimSpace(r.URL.Query().Get("scope")), limit)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleRuntimeBaseline(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	s.tokenMu.RLock()
	provider := s.runtimeBaselineFn
	s.tokenMu.RUnlock()
	if provider == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "runtime baseline is not enabled"})
		return
	}
	result, err := provider()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleUpstreamGovernance(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.tokenMu.RLock()
		provider := s.upstreamGovernanceFn
		s.tokenMu.RUnlock()
		if provider == nil {
			writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "upstream governance is not enabled"})
			return
		}
		result, err := provider()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, result)
	case http.MethodPost:
		s.tokenMu.RLock()
		updater := s.upstreamGovernanceSet
		s.tokenMu.RUnlock()
		if updater == nil {
			writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "upstream governance update is not enabled"})
			return
		}
		defer r.Body.Close()
		var payload map[string]any
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json body"})
			return
		}
		if len(payload) == 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "document is required"})
			return
		}
		result, err := updater(payload)
		if err != nil {
			status := http.StatusInternalServerError
			if errors.Is(err, ErrBadSettingsRequest) {
				status = http.StatusBadRequest
			}
			writeJSON(w, status, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, result)
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
	}
}

func (s *Server) handleTransparentInterception(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.tokenMu.RLock()
		provider := s.transparentInterceptionFn
		s.tokenMu.RUnlock()
		if provider == nil {
			writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "transparent interception is not enabled"})
			return
		}
		result, err := provider()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, result)
	case http.MethodPost:
		s.tokenMu.RLock()
		updater := s.transparentInterceptionSet
		s.tokenMu.RUnlock()
		if updater == nil {
			writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "transparent interception update is not enabled"})
			return
		}
		defer r.Body.Close()
		var payload map[string]any
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json body"})
			return
		}
		if len(payload) == 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "document is required"})
			return
		}
		result, err := updater(payload)
		if err != nil {
			status := http.StatusInternalServerError
			if errors.Is(err, ErrBadSettingsRequest) {
				status = http.StatusBadRequest
			}
			writeJSON(w, status, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, result)
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
	}
}

func (s *Server) handleConfigRollback(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	s.tokenMu.RLock()
	hook := s.configRollbackFn
	s.tokenMu.RUnlock()
	if hook == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "config rollback is not enabled"})
		return
	}
	var req struct {
		VersionID int64 `json:"version_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid rollback payload"})
		return
	}
	if req.VersionID <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "version_id is required"})
		return
	}
	result, err := hook(req.VersionID)
	if err != nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handlePolicySuggestions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	s.tokenMu.RLock()
	provider := s.policySuggestionsFn
	s.tokenMu.RUnlock()
	if provider == nil {
		writeJSON(w, http.StatusOK, map[string]any{"items": []any{}})
		return
	}
	limit := intQuery(r.URL.Query().Get("limit"), 100, 1, 1000)
	result, err := provider(strings.TrimSpace(r.URL.Query().Get("status")), limit)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handlePolicySuggestionPromote(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	s.tokenMu.RLock()
	hook := s.policyPromoteFn
	s.tokenMu.RUnlock()
	if hook == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "policy suggestion promote is not enabled"})
		return
	}
	var req PolicySuggestionPromoteRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid policy suggestion promote payload"})
		return
	}
	if strings.TrimSpace(req.RequestID) == "" && req.RecordID <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "request_id or record_id is required"})
		return
	}
	result, err := hook(req)
	if err != nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handlePolicySuggestionAction(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	s.tokenMu.RLock()
	hook := s.policyActionFn
	s.tokenMu.RUnlock()
	if hook == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "policy suggestion action is not enabled"})
		return
	}
	var req PolicySuggestionActionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid policy suggestion action payload"})
		return
	}
	if req.ID <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "id is required"})
		return
	}
	if strings.TrimSpace(req.Action) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "action is required"})
		return
	}
	result, err := hook(req)
	if err != nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleRestart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	s.tokenMu.RLock()
	restartFn := s.restartFn
	s.tokenMu.RUnlock()
	if restartFn == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "restart is not enabled"})
		return
	}
	var req struct {
		Reason string `json:"reason"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&req)
	}
	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		reason = "dashboard_manual_restart"
	}
	if err := restartFn(reason); err != nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"message": "restart scheduled",
		"reason":  reason,
	})
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("Expires", "0")
	tokenExpected := s.AccessToken()
	queryToken := strings.TrimSpace(r.URL.Query().Get("token"))
	if tokenExpected != "" && queryToken != "" {
		if queryToken != tokenExpected {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
			return
		}
		s.setAuthCookie(w, r, queryToken)
		if r.URL.RawQuery != "" {
			http.Redirect(w, r, "/", http.StatusFound)
			return
		}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(indexHTML))
}

func (s *Server) handleAuthLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
		Token    string `json:"token"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json body"})
		return
	}
	if service := s.consoleAuthService(); service != nil && strings.TrimSpace(req.Username) != "" {
		viewer, sessionToken, err := service.Login(r.Context(), req.Username, req.Password, r.RemoteAddr, r.UserAgent())
		if err != nil {
			status := http.StatusBadRequest
			if errors.Is(err, consoleauth.ErrInvalidCredentials) {
				status = http.StatusUnauthorized
			}
			writeJSON(w, status, map[string]string{"error": err.Error()})
			return
		}
		s.setSessionCookie(w, r, sessionToken)
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":   true,
			"mode": "session",
			"user": viewer.User,
		})
		return
	}

	tokenExpected := s.AccessToken()
	if tokenExpected == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	if strings.TrimSpace(req.Token) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "username/password or token is required"})
		return
	}
	if strings.TrimSpace(req.Token) != tokenExpected {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	s.setAuthCookie(w, r, tokenExpected)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":   true,
		"mode": "token",
	})
}

func (s *Server) handleTokenRotate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	newToken, err := auth.GenerateToken(32)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	s.SetAccessToken(newToken)
	s.setAuthCookie(w, r, newToken)
	s.tokenMu.RLock()
	hook := s.rotateHook
	s.tokenMu.RUnlock()
	if hook != nil {
		hook(newToken)
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"access_token": newToken,
	})
}

func defaultUISchema() uiSchema {
	return uiSchema{
		Version:  1,
		Title:    "indie dashboard",
		Subtitle: "P0 Console / Local Zero-Trust / Extensible UI",
		RefreshOptionsMS: []int{
			1000,
			2000,
			5000,
			10000,
		},
		Endpoints: map[string]string{
			"readyz":                   "/readyz",
			"overview":                 "/api/overview",
			"system":                   "/api/system",
			"audits":                   "/api/audits",
			"traffic":                  "/api/traffic",
			"settings":                 "/api/settings",
			"config_versions":          "/api/config/versions",
			"runtime_baseline":         "/api/runtime/baseline",
			"upstream_governance":      "/api/upstream/governance",
			"transparent_interception": "/api/transparent/interception",
			"config_rollback":          "/api/config/rollback",
			"policy_suggestions":       "/api/policy/suggestions",
			"policy_promote":           "/api/policy/suggestions/promote",
			"policy_action":            "/api/policy/suggestions/action",
			"restart_service":          "/api/restart",
			"approvals_history":        "/api/approvals/history",
			"export_approvals_history": "/api/approvals/history/export?limit=50000",
			"resolve_approval":         "/api/approvals/resolve",
			"rotate_token":             "/api/token/rotate",
			"export_audits":            "/api/audits/export?limit=50000",
			"verify_chain":             "/api/audits/verify?limit=50000",
			"semantic_unblock":         "/api/semantic/unblock",
		},
		Cards: []uiCard{
			{ID: "qps", Label: "Tool Calls QPS", Path: "metrics.qps", Format: "number:2"},
			{ID: "deny_rate", Label: "Deny Rate (60s)", Path: "metrics.deny_rate", Format: "percent:2"},
			{ID: "pending", Label: "Pending Queue", Path: "metrics.pending", Format: "int"},
			{ID: "mtta", Label: "MTTA (15m)", Path: "metrics.mtta_seconds", Format: "duration_s:2"},
			{ID: "processed_24h", Label: "Processed (24h)", Path: "metrics.processed_24h", Format: "int"},
			{ID: "cost_blocked", Label: "Cost Blocked Sessions", Path: "cost.blocked_sessions", Format: "int"},
			{ID: "drift_blocked", Label: "Drift Blocked Sessions", Path: "semantic.snapshot.blocked_sessions", Format: "int"},
		},
		Tables: []uiTable{
			{
				ID:       "audits",
				Title:    "Audit Timeline",
				ItemPath: "audits.items",
				Columns: []uiColumn{
					{Key: "timestamp", Label: "Timestamp", Type: "text"},
					{Key: "request_id", Label: "Request ID", Type: "text"},
					{Key: "session_id", Label: "Session", Type: "text"},
					{Key: "protocol", Label: "Protocol", Type: "text"},
					{Key: "provider", Label: "Provider", Type: "text"},
					{Key: "node_id", Label: "Node", Type: "text"},
					{Key: "deployment_mode", Label: "Deployment", Type: "text"},
					{Key: "api_key", Label: "API Key", Type: "text"},
					{Key: "action", Label: "Action", Type: "text"},
					{Key: "tool_name", Label: "Tool", Type: "text"},
					{Key: "channel", Label: "Channel", Type: "text"},
					{Key: "direction", Label: "Direction", Type: "text"},
					{Key: "decision", Label: "Decision", Type: "decision_badge"},
					{Key: "mask_status", Label: "Mask", Type: "text"},
					{Key: "unmask_status", Label: "Unmask", Type: "text"},
					{Key: "reason", Label: "Reason", Type: "reason_short"},
					{Key: "_policy", Label: "Policy", Type: "policy_suggestion_actions"},
				},
			},
			{
				ID:       "approvals",
				Title:    "Pending Approvals",
				ItemPath: "approvals.items",
				Columns: []uiColumn{
					{Key: "created_at", Label: "Created", Type: "text"},
					{Key: "request_id", Label: "Request ID", Type: "text"},
					{Key: "session_id", Label: "Session", Type: "text"},
					{Key: "tool_name", Label: "Tool", Type: "text"},
					{Key: "reason", Label: "Reason", Type: "reason_short"},
					{Key: "_action", Label: "Action", Type: "approval_actions"},
				},
			},
			{
				ID:       "semantic",
				Title:    "Semantic Alerts",
				ItemPath: "semantic.items",
				Columns: []uiColumn{
					{Key: "timestamp", Label: "Timestamp", Type: "text"},
					{Key: "session_id", Label: "Session", Type: "text"},
					{Key: "request_id", Label: "Request ID", Type: "text"},
					{Key: "tool_name", Label: "Tool", Type: "text"},
					{Key: "score", Label: "Score", Type: "text"},
					{Key: "reason", Label: "Reason", Type: "reason_short"},
				},
			},
			{
				ID:       "semantic_blocked",
				Title:    "Blocked Sessions",
				ItemPath: "semantic.blocked_items",
				Columns: []uiColumn{
					{Key: "timestamp", Label: "Blocked At", Type: "text"},
					{Key: "session_id", Label: "Session", Type: "text"},
					{Key: "request_id", Label: "Request ID", Type: "text"},
					{Key: "tool_name", Label: "Tool", Type: "text"},
					{Key: "score", Label: "Score", Type: "text"},
					{Key: "reason", Label: "Reason", Type: "reason_short"},
					{Key: "_action", Label: "Action", Type: "semantic_unblock_actions"},
				},
			},
			{
				ID:       "approvals_history",
				Title:    "Approval History",
				ItemPath: "approvals_history.items",
				Columns: []uiColumn{
					{Key: "updated_at", Label: "Updated", Type: "text"},
					{Key: "request_id", Label: "Request ID", Type: "text"},
					{Key: "session_id", Label: "Session", Type: "text"},
					{Key: "tool_name", Label: "Tool", Type: "text"},
					{Key: "status", Label: "Status", Type: "decision_badge"},
					{Key: "reason", Label: "Reason", Type: "reason_short"},
				},
			},
		},
	}
}

func parseApprovalHistoryFilterFromQuery(values url.Values, prefix string, defaultLimit, maxLimit int) (approval.HistoryFilter, error) {
	filter := approval.HistoryFilter{
		Limit: intQuery(values.Get(prefix+"limit"), defaultLimit, 1, maxLimit),
	}

	statuses, err := parseApprovalStatusValues(values, prefix)
	if err != nil {
		return approval.HistoryFilter{}, err
	}
	filter.Statuses = statuses

	windowRaw := strings.TrimSpace(values.Get(prefix + "window"))
	if windowRaw != "" {
		from, to, err := parseTimeWindow(windowRaw, time.Now())
		if err != nil {
			return approval.HistoryFilter{}, err
		}
		filter.UpdatedFrom = from
		filter.UpdatedTo = to
	}

	if raw := strings.TrimSpace(values.Get(prefix + "updated_from")); raw != "" {
		from, err := parseTimestamp(raw)
		if err != nil {
			return approval.HistoryFilter{}, fmt.Errorf("invalid %supdated_from: %w", prefix, err)
		}
		filter.UpdatedFrom = from
	}
	if raw := strings.TrimSpace(values.Get(prefix + "updated_to")); raw != "" {
		to, err := parseTimestamp(raw)
		if err != nil {
			return approval.HistoryFilter{}, fmt.Errorf("invalid %supdated_to: %w", prefix, err)
		}
		filter.UpdatedTo = to
	}
	if !filter.UpdatedFrom.IsZero() && !filter.UpdatedTo.IsZero() && filter.UpdatedTo.Before(filter.UpdatedFrom) {
		return approval.HistoryFilter{}, fmt.Errorf("%supdated_to must be >= %supdated_from", prefix, prefix)
	}
	return filter, nil
}

func parseApprovalStatusValues(values url.Values, prefix string) ([]approval.Status, error) {
	rawValues := make([]string, 0, len(values[prefix+"status"])+len(values[prefix+"statuses"]))
	rawValues = append(rawValues, values[prefix+"status"]...)
	rawValues = append(rawValues, values[prefix+"statuses"]...)
	if len(rawValues) == 0 {
		return nil, nil
	}
	set := make(map[approval.Status]struct{}, 4)
	for _, rawValue := range rawValues {
		parts := strings.Split(rawValue, ",")
		for _, part := range parts {
			token := strings.ToUpper(strings.TrimSpace(part))
			if token == "" || token == "ALL" {
				continue
			}
			switch token {
			case string(approval.StatusApproved), "ALLOW", "ALLOWED":
				set[approval.StatusApproved] = struct{}{}
			case string(approval.StatusDenied), "DENY":
				set[approval.StatusDenied] = struct{}{}
			case string(approval.StatusExpired):
				set[approval.StatusExpired] = struct{}{}
			default:
				return nil, fmt.Errorf("invalid %sstatus value: %s", prefix, token)
			}
		}
	}
	if len(set) == 0 {
		return nil, nil
	}
	out := make([]approval.Status, 0, len(set))
	for _, status := range []approval.Status{approval.StatusApproved, approval.StatusDenied, approval.StatusExpired} {
		if _, ok := set[status]; ok {
			out = append(out, status)
		}
	}
	return out, nil
}

func parseTimeWindow(raw string, now time.Time) (time.Time, time.Time, error) {
	value := strings.ToLower(strings.TrimSpace(raw))
	if value == "" || value == "all" {
		return time.Time{}, time.Time{}, nil
	}
	var d time.Duration
	switch value {
	case "1h":
		d = time.Hour
	case "24h":
		d = 24 * time.Hour
	case "7d":
		d = 7 * 24 * time.Hour
	default:
		if strings.HasSuffix(value, "d") {
			days, err := strconv.Atoi(strings.TrimSuffix(value, "d"))
			if err != nil || days <= 0 {
				return time.Time{}, time.Time{}, errors.New("window must be all, 1h, 24h, 7d, <N>d, or Go duration")
			}
			d = time.Duration(days) * 24 * time.Hour
		} else {
			parsed, err := time.ParseDuration(value)
			if err != nil || parsed <= 0 {
				return time.Time{}, time.Time{}, errors.New("window must be all, 1h, 24h, 7d, <N>d, or Go duration")
			}
			d = parsed
		}
	}
	end := now
	start := now.Add(-d)
	return start, end, nil
}

func parseTimestamp(raw string) (time.Time, error) {
	if ts, err := time.Parse(time.RFC3339, raw); err == nil {
		return ts, nil
	}
	number, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return time.Time{}, errors.New("must be RFC3339 or unix timestamp")
	}
	if number > 1_000_000_000_000 {
		return time.UnixMilli(number), nil
	}
	return time.Unix(number, 0), nil
}

func intQuery(raw string, defaultValue, minValue, maxValue int) int {
	if raw == "" {
		return defaultValue
	}
	value, err := strconv.Atoi(raw)
	if err != nil {
		return defaultValue
	}
	if value < minValue {
		return minValue
	}
	if value > maxValue {
		return maxValue
	}
	return value
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("Expires", "0")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func newTraceID() string {
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 36)
	}
	return hex.EncodeToString(buf)
}

const legacyIndexHTML = `<!doctype html>
<html>
<head>
  <meta charset="utf-8"/>
  <meta name="viewport" content="width=device-width, initial-scale=1"/>
  <title>indie dashboard</title>
  <style>
    :root {
      --bg-1: #f2f7f8;
      --bg-2: #dde7ea;
      --panel: #ffffff;
      --panel-soft: #f7fbfc;
      --line: #c6d4da;
      --ink: #1d2433;
      --ink-soft: #4f5d75;
      --ok: #0f8a62;
      --warn: #b26a12;
      --danger: #b6202c;
      --radius: 14px;
    }
    * { box-sizing: border-box; }
    body {
      margin: 0;
      font-family: "IBM Plex Mono", "SFMono-Regular", Menlo, Consolas, monospace;
      color: var(--ink);
      background:
        radial-gradient(1200px 500px at 15% -10%, #c9e8f5 0%, transparent 55%),
        radial-gradient(1200px 600px at 95% 0%, #dceede 0%, transparent 60%),
        linear-gradient(180deg, var(--bg-1), var(--bg-2));
      min-height: 100vh;
    }
    .wrap {
      width: min(1360px, 96vw);
      margin: 18px auto 36px auto;
      display: grid;
      gap: 14px;
    }
    .hero {
      background: var(--panel);
      border: 1px solid var(--line);
      border-radius: var(--radius);
      padding: 16px 18px;
      box-shadow: 0 8px 24px rgba(15, 45, 65, 0.08);
      display: grid;
      gap: 12px;
    }
    .title-row {
      display: flex;
      gap: 12px;
      align-items: baseline;
      justify-content: space-between;
      flex-wrap: wrap;
    }
    .title {
      font-size: clamp(26px, 5vw, 56px);
      font-weight: 800;
      letter-spacing: 0.5px;
      line-height: 1;
      margin: 0;
      color: #172034;
    }
    .meta {
      color: var(--ink-soft);
      font-size: 12px;
      white-space: nowrap;
    }
    .toolbar {
      display: flex;
      gap: 10px;
      flex-wrap: wrap;
      align-items: center;
    }
    .toolbar input, .toolbar select, .toolbar button {
      font: inherit;
      border-radius: 10px;
      border: 1px solid var(--line);
      background: var(--panel-soft);
      color: var(--ink);
      padding: 8px 10px;
    }
    .toolbar button {
      cursor: pointer;
      transition: transform .12s ease, box-shadow .12s ease, background .12s ease;
    }
    .toolbar button:hover {
      transform: translateY(-1px);
      box-shadow: 0 4px 10px rgba(17, 41, 52, 0.12);
      background: #edf6f8;
    }
    .toolbar .danger { border-color: #e6b4b8; background: #fff3f4; }
    .toolbar .ok { border-color: #abd9ca; background: #f2fffa; }
    .main-nav {
      display: flex;
      flex-wrap: wrap;
      gap: 8px;
    }
    .main-nav a {
      text-decoration: none;
      color: #1b3a4b;
      font-size: 12px;
      border: 1px solid var(--line);
      border-radius: 999px;
      padding: 6px 10px;
      background: #f3f9fb;
      transition: background .12s ease, transform .12s ease;
    }
    .main-nav a:hover { background: #e9f4f8; transform: translateY(-1px); }
    .main-nav a.active { background: #d7edf6; border-color: #96c7d8; color: #0f4056; }
    .meta-row {
      display: flex;
      gap: 14px;
      align-items: center;
      flex-wrap: wrap;
    }
    .layout {
      display: grid;
      grid-template-columns: 260px minmax(0, 1fr);
      gap: 14px;
      align-items: start;
    }
    .sidebar {
      position: sticky;
      top: 10px;
      background: var(--panel);
      border: 1px solid var(--line);
      border-radius: var(--radius);
      box-shadow: 0 8px 24px rgba(15, 45, 65, 0.08);
      padding: 12px;
      display: grid;
      gap: 10px;
    }
    .sidebar h3 {
      margin: 0;
      font-size: 13px;
      color: #274760;
      text-transform: uppercase;
      letter-spacing: 0.08em;
    }
    .sidebar .main-nav {
      display: grid;
      gap: 6px;
    }
    .sidebar .main-nav a {
      border-radius: 10px;
      padding: 8px 10px;
    }
    .settings-box {
      border: 1px solid var(--line);
      border-radius: 10px;
      background: #f8fcfd;
      padding: 8px;
      font-size: 12px;
      display: grid;
      gap: 6px;
    }
    .settings-row {
      display: flex;
      gap: 8px;
      justify-content: space-between;
    }
    .settings-row .k { color: #4f5d75; }
    .settings-row .v { color: #1a2a3f; font-weight: 600; text-align: right; }
    .content {
      min-width: 0;
      display: grid;
      gap: 14px;
    }
    .status {
      font-size: 12px;
      color: var(--ink-soft);
    }
    .status .ok { color: var(--ok); }
    .status .warn { color: var(--warn); }
    .cards {
      display: grid;
      grid-template-columns: repeat(6, minmax(120px, 1fr));
      gap: 10px;
    }
    .card {
      background: var(--panel);
      border: 1px solid var(--line);
      border-radius: 12px;
      padding: 11px;
      min-height: 94px;
      transition: transform .18s ease, box-shadow .18s ease;
      box-shadow: 0 2px 10px rgba(21, 58, 80, 0.05);
    }
    .card:hover { transform: translateY(-2px); box-shadow: 0 8px 14px rgba(21, 58, 80, 0.12); }
    .card .k { color: var(--ink-soft); font-size: 12px; }
    .card .v { margin-top: 8px; font-size: clamp(24px, 4vw, 48px); font-weight: 700; line-height: 1; color: #1d2440; }
    #sections {
      display: grid;
      gap: 14px;
    }
    .section {
      background: var(--panel);
      border: 1px solid var(--line);
      border-radius: var(--radius);
      padding: 12px;
      box-shadow: 0 8px 24px rgba(15, 45, 65, 0.08);
    }
    .section h2 { margin: 0 0 8px 0; font-size: 16px; }
    .table-wrap { overflow: auto; border: 1px solid var(--line); border-radius: 12px; }
    table { width: 100%; border-collapse: collapse; min-width: 760px; background: white; }
    th, td {
      text-align: left;
      padding: 8px 10px;
      border-bottom: 1px solid #e8eef1;
      font-size: 12px;
      white-space: nowrap;
      vertical-align: top;
    }
    th { background: #f5f9fb; color: #334; position: sticky; top: 0; z-index: 1; }
    .badge {
      display: inline-block;
      padding: 2px 8px;
      border-radius: 999px;
      border: 1px solid var(--line);
      font-size: 11px;
      font-weight: 700;
      background: #f6f9fb;
    }
    .badge.allow { color: var(--ok); border-color: #abd9ca; background: #f3fff8; }
    .badge.deny { color: var(--danger); border-color: #e5b1b5; background: #fff3f5; }
    .badge.approve { color: var(--warn); border-color: #f0d1a7; background: #fff8ef; }
    .action-row { display: flex; gap: 6px; }
    .btn-small {
      font: inherit;
      font-size: 11px;
      border: 1px solid var(--line);
      border-radius: 8px;
      background: #f6fafd;
      padding: 4px 8px;
      cursor: pointer;
    }
    .btn-small.allow { border-color: #abd9ca; background: #f2fff8; }
    .btn-small.deny { border-color: #e5b1b5; background: #fff3f5; }
    .login-gate {
      position: fixed;
      inset: 0;
      display: none;
      align-items: center;
      justify-content: center;
      background: rgba(11, 18, 28, 0.42);
      z-index: 50;
      backdrop-filter: blur(2px);
    }
    .login-card {
      width: min(520px, 92vw);
      background: var(--panel);
      border: 1px solid var(--line);
      border-radius: 14px;
      box-shadow: 0 16px 32px rgba(18, 40, 60, 0.24);
      padding: 18px;
      display: grid;
      gap: 12px;
    }
    .login-card h3 {
      margin: 0;
      font-size: 18px;
      color: #1a2940;
    }
    .login-row {
      display: grid;
      grid-template-columns: 1fr auto;
      gap: 8px;
    }
    .login-row input, .login-row button {
      font: inherit;
      border-radius: 10px;
      border: 1px solid var(--line);
      padding: 10px 12px;
      background: #f7fbfc;
    }
    .login-row button {
      cursor: pointer;
      background: #eaf6fb;
    }
    .login-msg {
      min-height: 18px;
      color: var(--warn);
      font-size: 12px;
    }
    @media (max-width: 1200px) { .cards { grid-template-columns: repeat(3, minmax(120px, 1fr)); } }
    @media (max-width: 760px) {
      .wrap { width: 94vw; margin-top: 12px; }
      .cards { grid-template-columns: repeat(2, minmax(120px, 1fr)); }
      .layout { grid-template-columns: 1fr; }
      .sidebar { position: static; }
      .toolbar { display: grid; grid-template-columns: 1fr 1fr; }
      .toolbar input, .toolbar select, .toolbar button { width: 100%; }
    }
  </style>
  <script>
	    const state = {
	      schema: null,
	      overview: {},
	      autoRefreshMs: 1000,
	      paused: false,
	      timer: null,
	      filterDecision: 'ALL',
	      filterKeyword: '',
	      chainStatus: null,
	      approvalHistoryStatus: 'ALL',
	      approvalHistoryWindow: '24h',
	      authRequired: false,
	      settings: {},
	      controlsBound: false,
	      loginControlsBound: false
	    };

    function esc(v) {
      return String(v == null ? '' : v)
        .replaceAll('&', '&amp;')
        .replaceAll('<', '&lt;')
        .replaceAll('>', '&gt;')
        .replaceAll('"', '&quot;')
        .replaceAll("'", '&#39;');
    }

    function shortReason(v) {
      const s = String(v == null ? '' : v);
      return s.length > 120 ? s.slice(0, 117) + '...' : s;
    }

    function getPath(obj, path) {
      if (!path) return obj;
      const parts = String(path).split('.');
      let cur = obj;
      for (const key of parts) {
        if (cur == null || typeof cur !== 'object' || !(key in cur)) {
          return undefined;
        }
        cur = cur[key];
      }
      return cur;
    }

    function formatValue(value, format) {
      const raw = Number(value == null ? 0 : value);
      const parts = String(format || '').split(':');
      const kind = parts[0];
      const precision = Number(parts[1] || '0');

      if (kind === 'int') {
        const n = Number.isFinite(raw) ? raw : 0;
        return String(Math.trunc(n));
      }
      if (kind === 'number') {
        const n = Number.isFinite(raw) ? raw : 0;
        return n.toFixed(precision);
      }
      if (kind === 'percent') {
        const n = Number.isFinite(raw) ? raw : 0;
        return n.toFixed(precision) + '%';
      }
      if (kind === 'duration_s') {
        const n = Number.isFinite(raw) ? raw : 0;
        return n.toFixed(precision) + 's';
      }
      return String(value == null ? '' : value);
    }

	    async function fetchJSON(url, opts) {
	      const res = await fetch(url, opts || {});
	      const text = await res.text();
	      let data = {};
	      try { data = text ? JSON.parse(text) : {}; } catch (_) {}
      if (!res.ok) {
        const msg = data.error || ('HTTP ' + res.status);
        const err = new Error(msg);
        err.status = res.status;
        throw err;
      }
	      return data;
	    }

	    function buildURLWithQuery(base, query) {
	      const params = new URLSearchParams(query || {});
	      const raw = params.toString();
	      if (!raw) return base;
	      return base + (String(base).includes('?') ? '&' : '?') + raw;
	    }

    function renderStatus(msg, level) {
      const el = document.getElementById('status');
      const cls = (level === 'warn' || level === 'error') ? 'warn' : 'ok';
      const time = new Date().toLocaleTimeString();
      el.innerHTML = '<span class="' + cls + '">[' + time + '] ' + esc(msg) + '</span>';
    }

    function showLogin(message) {
      state.authRequired = true;
      const gate = document.getElementById('login_gate');
      if (gate) gate.style.display = 'flex';
      if (message) {
        const msg = document.getElementById('login_message');
        if (msg) msg.textContent = message;
      }
      const input = document.getElementById('login_token');
      if (input) input.focus();
    }

    function hideLogin() {
      state.authRequired = false;
      const gate = document.getElementById('login_gate');
      if (gate) gate.style.display = 'none';
      const msg = document.getElementById('login_message');
      if (msg) msg.textContent = '';
      const input = document.getElementById('login_token');
      if (input) input.value = '';
    }

    async function submitLogin() {
      const input = document.getElementById('login_token');
      const token = String((input && input.value) || '').trim();
      if (!token) {
        showLogin('Please input access token');
        return;
      }
      try {
        await fetchJSON('/api/auth/login', {
          method: 'POST',
          headers: {'Content-Type': 'application/json'},
          body: JSON.stringify({token: token})
        });
        hideLogin();
        renderStatus('Login success');
        await boot();
      } catch (err) {
        showLogin('Login failed: ' + (err && err.message ? err.message : err));
      }
    }

    function bindLoginControls() {
      if (state.loginControlsBound) return;
      state.loginControlsBound = true;
      const loginBtn = document.getElementById('btn_login');
      if (loginBtn) loginBtn.onclick = submitLogin;
      const loginInput = document.getElementById('login_token');
      if (loginInput) {
        loginInput.onkeydown = function(e) {
          if (e.key === 'Enter') {
            submitLogin();
          }
        };
      }
    }

    function buildCards(cards) {
      const root = document.getElementById('cards');
      root.innerHTML = (cards || []).map(function(card) {
        return '<div class="card">' +
          '<div class="k">' + esc(card.label) + '</div>' +
          '<div class="v" id="card_' + esc(card.id) + '">0</div>' +
          '</div>';
      }).join('');
    }

    function updateCards() {
      const cards = (state.schema && state.schema.cards) || [];
      for (const card of cards) {
        const el = document.getElementById('card_' + card.id);
        if (!el) continue;
        const value = getPath(state.overview, card.path);
        el.innerText = formatValue(value, card.format);
      }
    }

    function buildSections(tables) {
      const root = document.getElementById('sections');
      root.innerHTML = (tables || []).map(function(table) {
        const head = (table.columns || []).map(function(col) {
          return '<th>' + esc(col.label) + '</th>';
        }).join('');
        return '<section class="section" id="section_' + esc(table.id) + '">' +
          '<h2>' + esc(table.title) + '</h2>' +
          '<div class="table-wrap"><table>' +
          '<thead><tr>' + head + '</tr></thead>' +
          '<tbody id="tbody_' + esc(table.id) + '"></tbody>' +
          '</table></div>' +
          '</section>';
      }).join('');
    }

    function buildMainNav(tables) {
      const root = document.getElementById('main_nav');
      const items = [{id: 'overview', title: 'Overview'}, {id: 'settings', title: 'Settings'}].concat((tables || []).map(function(t) {
        return {id: t.id, title: t.title};
      }));
      root.innerHTML = items.map(function(item, idx) {
        const target = item.id === 'overview' ? 'cards' : ('section_' + item.id);
        const cls = idx === 0 ? 'active' : '';
        return '<a href="#' + esc(target) + '" class="' + cls + '" data-nav-target="' + esc(target) + '">' + esc(item.title) + '</a>';
      }).join('');
    }

    function setActiveNav(targetID) {
      const nav = document.getElementById('main_nav');
      if (!nav) return;
      for (const a of nav.querySelectorAll('a[data-nav-target]')) {
        const active = a.getAttribute('data-nav-target') === targetID;
        a.classList.toggle('active', active);
      }
    }

    function filterAudits(items) {
      const keyword = state.filterKeyword.trim().toLowerCase();
      let out = items.slice();
      if (state.filterDecision !== 'ALL') {
        out = out.filter(function(x) {
          return String(x.decision || '').toUpperCase() === state.filterDecision;
        });
      }
      if (keyword) {
        out = out.filter(function(x) {
          return String(x.request_id || '').toLowerCase().includes(keyword) ||
            String(x.tool_name || '').toLowerCase().includes(keyword) ||
            String(x.reason || '').toLowerCase().includes(keyword);
        });
      }
      return out;
    }

    function decisionBadge(value) {
      const d = String(value || '').toUpperCase();
      const denySet = new Set(['DENY', 'DENIED', 'EXPIRED']);
      const allowSet = new Set(['ALLOW', 'APPROVED']);
      const cls = denySet.has(d) ? 'deny' : (allowSet.has(d) ? 'allow' : 'approve');
      return '<span class="badge ' + cls + '">' + esc(d || '-') + '</span>';
    }

    function renderCell(item, col, tableID) {
      const value = getPath(item, col.key);
      const kind = String(col.type || 'text');

      if (kind === 'decision_badge') {
        return decisionBadge(value);
      }
      if (kind === 'reason_short') {
        return '<span title="' + esc(value) + '">' + esc(shortReason(value)) + '</span>';
      }
      if (kind === 'approval_actions') {
        const requestID = String(item.request_id || '');
        const nonce = String(item.nonce || '');
        if (!requestID || !nonce) return '-';
        return '<div class="action-row">' +
          '<button class="btn-small allow" data-approval-request="' + encodeURIComponent(requestID) + '" data-approval-nonce="' + encodeURIComponent(nonce) + '" data-approval-decision="ALLOW">ALLOW</button>' +
          '<button class="btn-small deny" data-approval-request="' + encodeURIComponent(requestID) + '" data-approval-nonce="' + encodeURIComponent(nonce) + '" data-approval-decision="DENY">DENY</button>' +
          '</div>';
      }
      if (kind === 'json') {
        return esc(JSON.stringify(value));
      }
      if (tableID === 'semantic' && col.key === 'score') {
        return esc(String(value == null ? 0 : value));
      }
      return esc(value);
    }

    function renderTable(table) {
      const tbody = document.getElementById('tbody_' + table.id);
      if (!tbody) return;
      let items = getPath(state.overview, table.item_path);
      if (!Array.isArray(items)) items = [];
      if (table.id === 'audits') {
        items = filterAudits(items);
        items = items.slice().sort(function(a, b) {
          return new Date(b.timestamp || 0).getTime() - new Date(a.timestamp || 0).getTime();
        });
      }
      if (table.id === 'approvals') {
        items = items.slice().sort(function(a, b) {
          return new Date(b.created_at || 0).getTime() - new Date(a.created_at || 0).getTime();
        });
      }
      if (table.id === 'semantic') {
        items = items.slice().sort(function(a, b) {
          return new Date(b.timestamp || 0).getTime() - new Date(a.timestamp || 0).getTime();
        });
      }
      if (table.id === 'approvals_history') {
        items = items.slice().sort(function(a, b) {
          return new Date(b.updated_at || 0).getTime() - new Date(a.updated_at || 0).getTime();
        });
      }

      if (items.length === 0) {
        let msg = 'No data';
        if (table.id === 'approvals') {
          msg = 'No pending approvals. Trigger a shell_exec call without rm/drop/chmod to enter APPROVE flow.';
        } else if (table.id === 'semantic') {
          msg = 'No semantic alerts yet. Alerts appear only after drift threshold is exceeded.';
        } else if (table.id === 'approvals_history') {
          msg = 'No approval history yet.';
        }
        tbody.innerHTML = '<tr><td colspan="' + String((table.columns || []).length || 1) + '" style="color:#607186;">' + esc(msg) + '</td></tr>';
        return;
      }

      tbody.innerHTML = items.map(function(item) {
        const cols = (table.columns || []).map(function(col) {
          return '<td>' + renderCell(item, col, table.id) + '</td>';
        }).join('');
        return '<tr>' + cols + '</tr>';
      }).join('');
    }

    function renderTables() {
      const tables = (state.schema && state.schema.tables) || [];
      for (const table of tables) {
        renderTable(table);
      }
    }

    function renderFreshness() {
      const el = document.getElementById('freshness');
      if (!el) return;
      const items = getPath(state.overview, 'audits.items');
      if (!Array.isArray(items) || items.length === 0) {
        el.innerHTML = '<span class="warn">No audit events yet</span>';
        return;
      }
      const latest = items[items.length - 1];
      const ts = new Date(latest.timestamp || 0);
      if (Number.isNaN(ts.getTime())) {
        el.innerHTML = '<span class="warn">Audit timestamp unavailable</span>';
        return;
      }
      const ageSec = Math.max(0, Math.floor((Date.now() - ts.getTime()) / 1000));
      const cls = ageSec > 300 ? 'warn' : 'ok';
      el.innerHTML = '<span class="' + cls + '">Latest audit: ' + esc(ts.toLocaleString()) + ' (' + ageSec + 's ago)</span>';
    }

    function renderSettings() {
      const settings = state.settings || {};
      const channels = settings.channels || {};
      const chttps = channels.c_https || {};
      const lhttp = channels.l_http || {};
      const lipc = channels.l_ipc || {};

      const snapshot = document.getElementById('settings_snapshot');
      if (snapshot) {
        snapshot.innerHTML = [
          ['Mode', settings.mode || '-'],
          ['Fail', settings.fail_strategy || '-'],
          ['L-IPC', String(lipc.enabled)],
          ['L-HTTP', String(lhttp.enabled)],
          ['C-HTTPS', String(channels.c_https ? chttps.enabled : false)],
          ['MITM', String(chttps.mitm_enabled || false)]
        ].map(function(row) {
          return '<div class="settings-row"><span class="k">' + esc(row[0]) + '</span><span class="v">' + esc(row[1]) + '</span></div>';
        }).join('');
      }

      const detail = document.getElementById('settings_detail');
      if (!detail) return;
      detail.innerHTML = '<pre style="margin:0;white-space:pre-wrap;word-break:break-word;">' + esc(JSON.stringify(settings, null, 2)) + '</pre>';
    }

    async function resolveApproval(requestID, nonce, decision) {
      try {
        await fetchJSON(state.schema.endpoints.resolve_approval, {
          method: 'POST',
          headers: {'Content-Type': 'application/json'},
          body: JSON.stringify({request_id: requestID, nonce: nonce, decision: decision})
        });
        renderStatus('Approval ' + decision + ' applied');
        await refreshAll(true);
      } catch (err) {
        renderStatus('Approval failed: ' + (err && err.message ? err.message : err), 'warn');
      }
    }

    async function rotateToken() {
      try {
        const res = await fetchJSON(state.schema.endpoints.rotate_token, {method: 'POST'});
        renderStatus('Token rotated: ' + String(res.access_token || '').slice(0, 10) + '...');
      } catch (err) {
        renderStatus('Rotate token failed: ' + (err && err.message ? err.message : err), 'warn');
      }
    }

	    function exportAudits() {
	      window.location.href = state.schema.endpoints.export_audits;
	    }

	    function exportApprovalHistory() {
	      const endpoint = state.schema.endpoints.export_approvals_history || '/api/approvals/history/export?limit=50000';
	      const query = {};
	      if (state.approvalHistoryStatus && state.approvalHistoryStatus !== 'ALL') {
	        query.status = state.approvalHistoryStatus;
	      }
	      if (state.approvalHistoryWindow && state.approvalHistoryWindow !== 'all') {
	        query.window = state.approvalHistoryWindow;
	      }
	      window.location.href = buildURLWithQuery(endpoint, query);
	    }

    async function verifyChain() {
      try {
        const res = await fetchJSON(state.schema.endpoints.verify_chain);
        state.chainStatus = res;
        if (res.ok) {
          renderStatus('Audit chain verified: checked=' + res.checked + ', anchor=' + res.anchor_id);
        } else {
          renderStatus('Audit chain broken at id=' + res.broken_id, 'warn');
        }
      } catch (err) {
        renderStatus('Chain verify failed: ' + (err && err.message ? err.message : err), 'warn');
      }
    }

    function setRefreshInterval(ms) {
      state.autoRefreshMs = ms;
      if (state.timer) clearInterval(state.timer);
      state.timer = setInterval(function() { refreshAll(false); }, state.autoRefreshMs);
      renderStatus('Auto refresh set to ' + (state.autoRefreshMs / 1000) + 's');
    }

    function togglePause() {
      state.paused = !state.paused;
      const btn = document.getElementById('btn_pause');
      btn.innerText = state.paused ? 'Resume' : 'Pause';
      renderStatus(state.paused ? 'Auto refresh paused' : 'Auto refresh resumed');
    }

	    function bindControls() {
      if (state.controlsBound) return;
      state.controlsBound = true;
	      document.getElementById('btn_rotate').onclick = rotateToken;
	      document.getElementById('btn_export').onclick = exportAudits;
	      document.getElementById('btn_export_approvals').onclick = exportApprovalHistory;
	      document.getElementById('btn_verify').onclick = verifyChain;
	      document.getElementById('btn_pause').onclick = togglePause;
	      document.getElementById('btn_refresh').onclick = function() { refreshAll(true); };
	      document.getElementById('refresh_select').onchange = function(e) {
	        setRefreshInterval(Number(e.target.value));
      };
      document.getElementById('filter_decision').onchange = function(e) {
        state.filterDecision = e.target.value;
        renderTable({id: 'audits', item_path: 'audits.items', columns: ((state.schema.tables || []).find(function(x){ return x.id === 'audits'; }) || {}).columns || []});
      };
	      document.getElementById('filter_keyword').oninput = function(e) {
	        state.filterKeyword = e.target.value || '';
	        renderTable({id: 'audits', item_path: 'audits.items', columns: ((state.schema.tables || []).find(function(x){ return x.id === 'audits'; }) || {}).columns || []});
	      };
	      document.getElementById('history_status').onchange = function(e) {
	        state.approvalHistoryStatus = e.target.value || 'ALL';
	        refreshAll(true);
	      };
	      document.getElementById('history_window').onchange = function(e) {
	        state.approvalHistoryWindow = e.target.value || 'all';
	        refreshAll(true);
	      };
	      document.addEventListener('click', function(evt) {
	        const navLink = evt.target.closest('a[data-nav-target]');
        if (navLink) {
          const targetID = String(navLink.getAttribute('data-nav-target') || '');
          if (targetID) {
            setActiveNav(targetID);
            const el = document.getElementById(targetID);
            if (el) el.scrollIntoView({behavior: 'smooth', block: 'start'});
          }
        }
        const btn = evt.target.closest('button[data-approval-request]');
        if (!btn) return;
        const requestID = decodeURIComponent(btn.getAttribute('data-approval-request') || '');
        const nonce = decodeURIComponent(btn.getAttribute('data-approval-nonce') || '');
        const decision = String(btn.getAttribute('data-approval-decision') || 'DENY');
        if (!requestID || !nonce) return;
        resolveApproval(requestID, nonce, decision);
      });
    }

    function applySchema(schema) {
      document.getElementById('title').innerText = schema.title || 'indie dashboard';
      document.getElementById('subtitle').innerText = schema.subtitle || '';
      buildCards(schema.cards || []);
      buildMainNav(schema.tables || []);
      buildSections(schema.tables || []);

      const select = document.getElementById('refresh_select');
      const opts = Array.isArray(schema.refresh_options_ms) && schema.refresh_options_ms.length > 0 ? schema.refresh_options_ms : [1000, 2000, 5000, 10000];
      select.innerHTML = opts.map(function(ms) {
        const sec = Number(ms) / 1000;
        return '<option value="' + esc(ms) + '">' + esc(sec) + 's refresh</option>';
      }).join('');
	      state.autoRefreshMs = Number(opts[0]) || 1000;
	      select.value = String(state.autoRefreshMs);
	      const historyStatus = document.getElementById('history_status');
	      if (historyStatus) historyStatus.value = state.approvalHistoryStatus;
	      const historyWindow = document.getElementById('history_window');
	      if (historyWindow) historyWindow.value = state.approvalHistoryWindow;
	    }

	    async function refreshAll(force) {
	      if ((!force && state.paused) || !state.schema) return;
	      try {
	        const overviewQuery = {};
	        if (state.approvalHistoryStatus && state.approvalHistoryStatus !== 'ALL') {
	          overviewQuery.approvals_history_status = state.approvalHistoryStatus;
	        }
	        if (state.approvalHistoryWindow && state.approvalHistoryWindow !== 'all') {
	          overviewQuery.approvals_history_window = state.approvalHistoryWindow;
	        }
	        const overviewURL = buildURLWithQuery(state.schema.endpoints.overview, overviewQuery);
	        const [overview, settings] = await Promise.all([
	          fetchJSON(overviewURL),
	          fetchJSON(state.schema.endpoints.settings || '/api/settings')
	        ]);
	        state.overview = overview || {};
	        state.settings = settings || {};
	        updateCards();
	        renderTables();
        renderSettings();
        renderFreshness();
        renderStatus('Live data updated');
      } catch (err) {
        if (err && Number(err.status) === 401) {
          showLogin('Session expired. Please login again.');
          return;
        }
        renderStatus('Refresh failed: ' + (err && err.message ? err.message : err), 'warn');
      }
    }

    async function boot() {
      try {
        state.schema = await fetchJSON('/api/ui/schema');
      } catch (err) {
        if (err && Number(err.status) === 401) {
          showLogin('Dashboard token required');
          return;
        }
        renderStatus('Schema load failed: ' + (err && err.message ? err.message : err), 'warn');
        return;
      }
      hideLogin();
      applySchema(state.schema);
      bindControls();
      setRefreshInterval(state.autoRefreshMs);
      try {
        await fetchJSON(state.schema.endpoints.readyz);
      } catch (_) {}
      await refreshAll(true);
    }

    window.onload = function() {
      bindLoginControls();
      boot();
    };
  </script>
</head>
<body>
  <div class="wrap">
    <section class="hero">
      <div class="title-row">
        <h1 class="title" id="title">indie dashboard</h1>
        <div class="meta" id="subtitle">P0 Console / Local Zero-Trust / Extensible UI</div>
      </div>
	      <div class="toolbar">
	        <button id="btn_rotate" class="danger">Rotate Access Token</button>
	        <button id="btn_verify">Verify Audit Chain</button>
	        <button id="btn_export">Export Audits</button>
	        <button id="btn_export_approvals">Export Approval History</button>
	        <button id="btn_refresh" class="ok">Refresh Now</button>
	        <button id="btn_pause">Pause</button>
	        <select id="refresh_select"></select>
	        <select id="filter_decision">
	          <option value="ALL" selected>Decision: ALL</option>
	          <option value="ALLOW">ALLOW</option>
	          <option value="DENY">DENY</option>
	          <option value="APPROVE">APPROVE</option>
	        </select>
	        <select id="history_status">
	          <option value="ALL" selected>History: ALL</option>
	          <option value="APPROVED">APPROVED</option>
	          <option value="DENIED">DENIED</option>
	          <option value="EXPIRED">EXPIRED</option>
	        </select>
	        <select id="history_window">
	          <option value="all">Window: ALL</option>
	          <option value="1h">Window: 1h</option>
	          <option value="24h" selected>Window: 24h</option>
	          <option value="7d">Window: 7d</option>
	        </select>
	        <input id="filter_keyword" placeholder="Search request/tool/reason..." />
	      </div>
      <div class="meta-row">
        <div id="status" class="status">Initializing dashboard...</div>
        <div id="freshness" class="status"></div>
      </div>
    </section>
    <div class="layout">
      <aside class="sidebar">
        <h3>Navigation</h3>
        <nav id="main_nav" class="main-nav"></nav>
        <h3>Runtime Snapshot</h3>
        <div id="settings_snapshot" class="settings-box"></div>
      </aside>
      <main class="content">
        <section class="cards" id="cards"></section>
        <section class="section" id="section_settings">
          <h2>Settings</h2>
          <div id="settings_detail" class="table-wrap"></div>
        </section>
        <div id="sections"></div>
      </main>
    </div>
  </div>
  <div id="login_gate" class="login-gate">
    <div class="login-card">
      <h3>Dashboard Login</h3>
      <div>Input access token to continue.</div>
      <div class="login-row">
        <input id="login_token" type="password" placeholder="Access token" autocomplete="off" />
        <button id="btn_login">Login</button>
      </div>
      <div id="login_message" class="login-msg"></div>
    </div>
  </div>
</body>
</html>`

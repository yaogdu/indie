package dashboard

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"indie/internal/approval"
	"indie/internal/audit"
	"indie/internal/auth"
	"indie/internal/cost"
	"indie/internal/metrics"
	"indie/internal/model"
	"indie/internal/semantic"
	"indie/internal/ulog"
)

const authCookieName = "indie_dashboard_token"

type Server struct {
	addr string

	tokenMu     sync.RWMutex
	accessToken string
	rotateHook  func(string)

	metric    *metrics.Engine
	audit     *audit.Logger
	approvals *approval.Store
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
	approvals *approval.Store,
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

func (s *Server) Start(ctx context.Context) error {
	mux := http.NewServeMux()
	mux.HandleFunc("/livez", s.handleLive)
	mux.HandleFunc("/readyz", s.handleReady)
	mux.HandleFunc("/healthz", s.handleReady)
	mux.HandleFunc("/metrics", s.withAuth(s.handlePromMetrics))
	mux.HandleFunc("/api/metrics", s.withAuth(s.handleMetrics))
	mux.HandleFunc("/api/ui/schema", s.withAuth(s.handleUISchema))
	mux.HandleFunc("/api/overview", s.withAuth(s.handleOverview))
	mux.HandleFunc("/api/audits", s.withAuth(s.handleAudits))
	mux.HandleFunc("/api/audits/export", s.withAuth(s.handleAuditsExport))
	mux.HandleFunc("/api/audits/verify", s.withAuth(s.handleAuditsVerify))
	mux.HandleFunc("/api/approvals", s.withAuth(s.handleApprovals))
	mux.HandleFunc("/api/approvals/history", s.withAuth(s.handleApprovalHistory))
	mux.HandleFunc("/api/approvals/history/export", s.withAuth(s.handleApprovalHistoryExport))
	mux.HandleFunc("/api/approvals/resolve", s.withAuth(s.handleApprovalResolve))
	mux.HandleFunc("/api/cost", s.withAuth(s.handleCost))
	mux.HandleFunc("/api/semantic/alerts", s.withAuth(s.handleSemanticAlerts))
	mux.HandleFunc("/api/token/rotate", s.withAuth(s.handleTokenRotate))
	mux.HandleFunc("/", s.withAuth(s.handleIndex))

	server := &http.Server{
		Addr:              s.addr,
		Handler:           s.withRequestLog(mux),
		ReadHeaderTimeout: 2 * time.Second,
	}

	go func() {
		<-ctx.Done()
		_ = server.Shutdown(context.Background())
	}()

	err := server.ListenAndServe()
	if err == http.ErrServerClosed {
		return nil
	}
	return err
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
		if tokenExpected == "" {
			next(w, r)
			return
		}

		// Root page supports one-time query token bootstrap, then switches to cookie auth.
		if r.URL.Path == "/" {
			if queryToken := strings.TrimSpace(r.URL.Query().Get("token")); queryToken != "" {
				if queryToken == tokenExpected {
					s.setAuthCookie(w, r, queryToken)
					if r.URL.RawQuery != "" {
						http.Redirect(w, r, "/", http.StatusFound)
						return
					}
				} else {
					writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
					return
				}
			}
		}

		token := s.extractAuthToken(r)
		if token != tokenExpected {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
			return
		}
		next(w, r)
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

	metricsSnapshot := metrics.Snapshot{}
	if s.metric != nil {
		metricsSnapshot = s.metric.Snapshot()
	}

	var costSnapshot any = map[string]any{"enabled": false}
	if s.cost != nil {
		costSnapshot = s.cost.Snapshot()
	}

	semanticPayload := map[string]any{
		"snapshot": map[string]any{"enabled": false},
		"items":    []any{},
	}
	if s.semantic != nil {
		semanticPayload = map[string]any{
			"snapshot": s.semantic.Snapshot(),
			"items":    s.semantic.ListAlerts(semanticLimit),
		}
	}

	audits := []model.AuditEvent{}
	if s.audit != nil {
		items, err := s.audit.ListRecent(auditsLimit)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		audits = items
	}

	approvals := []approval.Pending{}
	if s.approvals != nil {
		approvals = s.approvals.ListPending(approvalsLimit)
	}
	approvalsHistory := []approval.Pending{}
	if s.approvals != nil {
		approvalsHistory = s.approvals.QueryHistory(approvalsHistoryFilter)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"metrics":           metricsSnapshot,
		"cost":              costSnapshot,
		"semantic":          semanticPayload,
		"audits":            map[string]any{"items": audits},
		"approvals":         map[string]any{"items": approvals},
		"approvals_history": map[string]any{"items": approvalsHistory},
	})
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

	_, _ = fmt.Fprintf(w, "# HELP indie_cost_blocked_sessions Sessions blocked by cost breaker.\n")
	_, _ = fmt.Fprintf(w, "# TYPE indie_cost_blocked_sessions gauge\n")
	_, _ = fmt.Fprintf(w, "indie_cost_blocked_sessions %d\n", costBlocked)

	_, _ = fmt.Fprintf(w, "# HELP indie_semantic_blocked_sessions Sessions blocked by semantic drift.\n")
	_, _ = fmt.Fprintf(w, "# TYPE indie_semantic_blocked_sessions gauge\n")
	_, _ = fmt.Fprintf(w, "indie_semantic_blocked_sessions %d\n", semanticBlocked)
}

func (s *Server) handleCost(w http.ResponseWriter, _ *http.Request) {
	if s.cost == nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"enabled": false,
		})
		return
	}
	writeJSON(w, http.StatusOK, s.cost.Snapshot())
}

func (s *Server) handleAudits(w http.ResponseWriter, r *http.Request) {
	limit := 100
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil {
			limit = n
		}
	}
	items, err := s.audit.ListRecent(limit)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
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
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) handleSemanticAlerts(w http.ResponseWriter, r *http.Request) {
	if s.semantic == nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"snapshot": map[string]any{"enabled": false},
			"items":    []any{},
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
		"snapshot": s.semantic.Snapshot(),
		"items":    s.semantic.ListAlerts(limit),
	})
}

func (s *Server) handleIndex(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(indexHTML))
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
			"approvals_history":        "/api/approvals/history",
			"export_approvals_history": "/api/approvals/history/export?limit=50000",
			"resolve_approval":         "/api/approvals/resolve",
			"rotate_token":             "/api/token/rotate",
			"export_audits":            "/api/audits/export?limit=50000",
			"verify_chain":             "/api/audits/verify?limit=50000",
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
					{Key: "tool_name", Label: "Tool", Type: "text"},
					{Key: "decision", Label: "Decision", Type: "decision_badge"},
					{Key: "reason", Label: "Reason", Type: "reason_short"},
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

const indexHTML = `<!doctype html>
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
    @media (max-width: 1200px) { .cards { grid-template-columns: repeat(3, minmax(120px, 1fr)); } }
    @media (max-width: 760px) {
      .wrap { width: 94vw; margin-top: 12px; }
      .cards { grid-template-columns: repeat(2, minmax(120px, 1fr)); }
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
	      approvalHistoryWindow: '24h'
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
        throw new Error(msg);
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
      const items = [{id: 'overview', title: 'Overview'}].concat((tables || []).map(function(t) {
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
	        const overview = await fetchJSON(overviewURL);
	        state.overview = overview || {};
	        updateCards();
	        renderTables();
        renderFreshness();
        renderStatus('Live data updated');
      } catch (err) {
        renderStatus('Refresh failed: ' + (err && err.message ? err.message : err), 'warn');
      }
    }

    async function boot() {
      try {
        state.schema = await fetchJSON('/api/ui/schema');
      } catch (err) {
        renderStatus('Schema load failed: ' + (err && err.message ? err.message : err), 'warn');
        return;
      }
      applySchema(state.schema);
      bindControls();
      setRefreshInterval(state.autoRefreshMs);
      try {
        await fetchJSON(state.schema.endpoints.readyz);
      } catch (_) {}
      await refreshAll(true);
    }

    window.onload = boot;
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
      <nav id="main_nav" class="main-nav"></nav>
      <div class="meta-row">
        <div id="status" class="status">Initializing dashboard...</div>
        <div id="freshness" class="status"></div>
      </div>
    </section>

    <section class="cards" id="cards"></section>
    <div id="sections"></div>
  </div>
</body>
</html>`

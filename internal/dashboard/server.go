package dashboard

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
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
)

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
	mux.HandleFunc("/healthz", s.handleHealth)
	mux.HandleFunc("/api/metrics", s.withAuth(s.handleMetrics))
	mux.HandleFunc("/api/audits", s.withAuth(s.handleAudits))
	mux.HandleFunc("/api/approvals", s.withAuth(s.handleApprovals))
	mux.HandleFunc("/api/approvals/resolve", s.withAuth(s.handleApprovalResolve))
	mux.HandleFunc("/api/cost", s.withAuth(s.handleCost))
	mux.HandleFunc("/api/semantic/alerts", s.withAuth(s.handleSemanticAlerts))
	mux.HandleFunc("/api/token/rotate", s.withAuth(s.handleTokenRotate))
	mux.HandleFunc("/", s.withAuth(s.handleIndex))

	server := &http.Server{
		Addr:              s.addr,
		Handler:           mux,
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

func (s *Server) withAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tokenExpected := s.AccessToken()
		if tokenExpected == "" {
			next(w, r)
			return
		}
		token := r.Header.Get("X-Access-Token")
		if token == "" {
			token = strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
			token = strings.TrimSpace(token)
		}
		if token == "" {
			token = r.URL.Query().Get("token")
		}
		if token != tokenExpected {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
			return
		}
		next(w, r)
	}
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

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"ok":true}`))
}

func (s *Server) handleMetrics(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.metric.Snapshot())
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

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	token := ""
	if s.AccessToken() != "" {
		token = r.URL.Query().Get("token")
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	page := strings.ReplaceAll(indexHTML, "__TOKEN__", token)
	_, _ = w.Write([]byte(page))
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

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

const indexHTML = `<!doctype html>
<html>
<head>
  <meta charset="utf-8"/>
  <title>indie dashboard</title>
  <style>
    body { font-family: Menlo, monospace; margin: 24px; background: #f5f7fa; color: #1f2937; }
    h1 { margin: 0 0 12px 0; }
    .grid { display: grid; grid-template-columns: repeat(6, minmax(120px, 1fr)); gap: 12px; margin-bottom: 16px; }
    .card { background: #fff; border: 1px solid #d1d5db; border-radius: 8px; padding: 12px; }
    .value { font-size: 24px; font-weight: 700; margin-top: 8px; }
    table { width: 100%; background: #fff; border-collapse: collapse; border: 1px solid #d1d5db; margin-top: 12px; }
    th, td { border-bottom: 1px solid #e5e7eb; text-align: left; padding: 8px; font-size: 12px; }
    button { font-family: Menlo, monospace; padding: 4px 8px; margin-right: 6px; }
  </style>
  <script>
    const token = "__TOKEN__";
    function withToken(url) {
      if (!token) return url;
      const sep = url.includes('?') ? '&' : '?';
      return url + sep + 'token=' + encodeURIComponent(token);
    }
    async function refresh() {
      const m = await fetch(withToken('/api/metrics')).then(r => r.json());
      document.getElementById('qps').innerText = m.qps.toFixed(2);
      document.getElementById('deny').innerText = m.deny_rate.toFixed(2) + '%';
      document.getElementById('pending').innerText = m.pending;
      document.getElementById('mtta').innerText = m.mtta_seconds.toFixed(2) + 's';

      const cost = await fetch(withToken('/api/cost')).then(r => r.json());
      document.getElementById('cost-blocked').innerText = (cost.blocked_sessions || 0);

      const semantic = await fetch(withToken('/api/semantic/alerts?limit=20')).then(r => r.json());
      const driftBlocked = (semantic.snapshot && semantic.snapshot.blocked_sessions) || 0;
      document.getElementById('drift-blocked').innerText = driftBlocked;

      const audits = await fetch(withToken('/api/audits?limit=20')).then(r => r.json());
      const body = document.getElementById('audit-body');
      body.innerHTML = '';
      for (const item of audits.items || []) {
        const tr = document.createElement('tr');
        tr.innerHTML = '<td>' + item.timestamp + '</td>' +
          '<td>' + item.request_id + '</td>' +
          '<td>' + item.tool_name + '</td>' +
          '<td>' + item.decision + '</td>' +
          '<td>' + item.reason + '</td>';
        body.appendChild(tr);
      }

      const approvals = await fetch(withToken('/api/approvals?limit=20')).then(r => r.json());
      const aBody = document.getElementById('approval-body');
      aBody.innerHTML = '';
      for (const item of approvals.items || []) {
        const tr = document.createElement('tr');
        tr.innerHTML = '<td>' + item.created_at + '</td>' +
          '<td>' + item.request_id + '</td>' +
          '<td>' + item.tool_name + '</td>' +
          '<td>' + item.reason + '</td>' +
          '<td><button onclick="resolve(\'' + item.request_id + '\', \'' + item.nonce + '\', \'ALLOW\')">ALLOW</button>' +
          '<button onclick="resolve(\'' + item.request_id + '\', \'' + item.nonce + '\', \'DENY\')">DENY</button></td>';
        aBody.appendChild(tr);
      }

      const sBody = document.getElementById('semantic-body');
      sBody.innerHTML = '';
      for (const item of semantic.items || []) {
        const tr = document.createElement('tr');
        tr.innerHTML = '<td>' + item.timestamp + '</td>' +
          '<td>' + item.session_id + '</td>' +
          '<td>' + item.tool_name + '</td>' +
          '<td>' + item.score + '</td>' +
          '<td>' + item.reason + '</td>';
        sBody.appendChild(tr);
      }
    }
    async function resolve(requestID, nonce, decision) {
      await fetch(withToken('/api/approvals/resolve'), {
        method: 'POST',
        headers: {'Content-Type': 'application/json'},
        body: JSON.stringify({request_id: requestID, nonce: nonce, decision: decision}),
      });
      await refresh();
    }
    async function rotateToken() {
      const res = await fetch(withToken('/api/token/rotate'), {method: 'POST'}).then(r => r.json());
      if (res.access_token) {
        alert('new token: ' + res.access_token);
      }
    }
    setInterval(refresh, 1000);
    window.onload = refresh;
  </script>
</head>
<body>
  <h1>indie dashboard</h1>
  <button onclick="rotateToken()">Rotate Access Token</button>
  <div class="grid">
    <div class="card"><div>Tool Calls QPS</div><div class="value" id="qps">0</div></div>
    <div class="card"><div>Deny Rate (60s)</div><div class="value" id="deny">0%</div></div>
    <div class="card"><div>Pending Queue</div><div class="value" id="pending">0</div></div>
    <div class="card"><div>MTTA (15m)</div><div class="value" id="mtta">0s</div></div>
    <div class="card"><div>Cost Blocked Sessions</div><div class="value" id="cost-blocked">0</div></div>
    <div class="card"><div>Drift Blocked Sessions</div><div class="value" id="drift-blocked">0</div></div>
  </div>
  <table>
    <thead><tr><th>Timestamp</th><th>Request ID</th><th>Tool</th><th>Decision</th><th>Reason</th></tr></thead>
    <tbody id="audit-body"></tbody>
  </table>
  <table>
    <thead><tr><th>Created</th><th>Request ID</th><th>Tool</th><th>Reason</th><th>Action</th></tr></thead>
    <tbody id="approval-body"></tbody>
  </table>
  <table>
    <thead><tr><th>Timestamp</th><th>Session</th><th>Tool</th><th>Score</th><th>Reason</th></tr></thead>
    <tbody id="semantic-body"></tbody>
  </table>
</body>
</html>`

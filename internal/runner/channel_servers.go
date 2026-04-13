package runner

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"indie/internal/approval"
	"indie/internal/audit"
	"indie/internal/channel"
	"indie/internal/cost"
	"indie/internal/egress"
	"indie/internal/metrics"
	"indie/internal/model"
	"indie/internal/obfuscator"
	"indie/internal/risk"
	"indie/internal/semantic"
	"indie/internal/session"
	"indie/internal/ulog"
)

var (
	mitmSecretTokenPattern = regexp.MustCompile(`(?i)\b(sk-[a-z0-9]{20,}|AKIA[0-9A-Z]{16})\b`)
)

func startChannelIngressServers(
	ctx context.Context,
	state *runtimeState,
	ss *session.Store,
	metric *metrics.Engine,
	auditLogger *audit.Logger,
	approvals *approval.Store,
	costEngine *cost.Engine,
	semanticEngine *semantic.Engine,
	adapterRegistry *channel.Registry,
	approvalCache *approval.Cache,
	repoRoot string,
	caManager *obfuscator.CAManager,
	obfuscationEngine *obfuscator.Engine,
	egressStore *egress.Store,
	terminateChild func(),
) (func(), error) {
	cfg := state.Config()
	servers := make([]*http.Server, 0, 2)

	if cfg.ChannelEnabled(model.ChannelLHTTP) {
		srv, err := newLHTTPServer(
			cfg.Channels.LHTTP.Listen,
			state,
			ss,
			metric,
			auditLogger,
			approvals,
			costEngine,
			semanticEngine,
			adapterRegistry,
			approvalCache,
			repoRoot,
			terminateChild,
		)
		if err != nil {
			return nil, err
		}
		servers = append(servers, srv)
	}

	if cfg.ChannelEnabled(model.ChannelCHTTPS) {
		srv, err := newCHTTPSServer(
			cfg.Channels.CHTTPS.Listen,
			state,
			ss,
			metric,
			auditLogger,
			approvals,
			costEngine,
			semanticEngine,
			adapterRegistry,
			approvalCache,
			repoRoot,
			caManager,
			obfuscationEngine,
			egressStore,
			terminateChild,
		)
		if err != nil {
			return nil, err
		}
		servers = append(servers, srv)
	}

	for _, srv := range servers {
		srv := srv
		go func() {
			if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				ulog.Error("channel_server_error", "listen", srv.Addr, "error", err.Error())
			}
		}()
	}

	go func() {
		<-ctx.Done()
		for _, srv := range servers {
			shutdownCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			_ = srv.Shutdown(shutdownCtx)
			cancel()
		}
	}()

	return func() {
		for _, srv := range servers {
			shutdownCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			_ = srv.Shutdown(shutdownCtx)
			cancel()
		}
	}, nil
}

func newLHTTPServer(
	listen string,
	state *runtimeState,
	ss *session.Store,
	metric *metrics.Engine,
	auditLogger *audit.Logger,
	approvals *approval.Store,
	costEngine *cost.Engine,
	semanticEngine *semantic.Engine,
	adapterRegistry *channel.Registry,
	approvalCache *approval.Cache,
	repoRoot string,
	terminateChild func(),
) (*http.Server, error) {
	listen = strings.TrimSpace(listen)
	if listen == "" {
		return nil, errors.New("channels.l_http.listen is required")
	}

	mux := http.NewServeMux()
	handler := func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeChannelJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
			return
		}
		cfg := state.Config()
		limit := cfg.Channels.LHTTP.MaxBodyBytes
		if limit <= 0 {
			limit = 2 << 20
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
		if err != nil {
			writeChannelJSON(w, http.StatusBadRequest, map[string]any{"error": "read request body failed"})
			return
		}
		call, err := parseLHTTPToolCall(cfg.Protocol, body)
		if err != nil {
			if cfg.ChannelFailStrategy(model.ChannelLHTTP) == model.FailOpen {
				writeChannelJSON(w, http.StatusAccepted, map[string]any{
					"decision": model.Allow,
					"reason":   "LHTTP_DECODE_FAIL_OPEN",
				})
				return
			}
			writeChannelJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid tool call payload"})
			return
		}
		call.Channel = model.ChannelLHTTP
		call.Direction = model.DirectionRequest

		decision, reason, evalErr := evaluateChannelCall(
			r.Context(),
			state,
			ss,
			metric,
			auditLogger,
			approvals,
			costEngine,
			semanticEngine,
			adapterRegistry,
			approvalCache,
			repoRoot,
			terminateChild,
			call,
			body,
		)
		if evalErr != nil {
			writeChannelJSON(w, http.StatusInternalServerError, map[string]any{"error": evalErr.Error()})
			return
		}

		status := http.StatusOK
		if decision != model.Allow {
			status = http.StatusForbidden
		}
		writeChannelJSON(w, status, map[string]any{
			"decision":   decision,
			"reason":     reason,
			"request_id": call.RequestID,
			"session_id": call.SessionID,
			"channel":    call.Channel,
		})
	}
	mux.HandleFunc("/rpc", handler)
	mux.HandleFunc("/v1/tools/call", handler)
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeChannelJSON(w, http.StatusOK, map[string]any{"ok": true})
	})

	return &http.Server{
		Addr:              listen,
		Handler:           mux,
		ReadHeaderTimeout: 2 * time.Second,
	}, nil
}

func newCHTTPSServer(
	listen string,
	state *runtimeState,
	ss *session.Store,
	metric *metrics.Engine,
	auditLogger *audit.Logger,
	approvals *approval.Store,
	costEngine *cost.Engine,
	semanticEngine *semantic.Engine,
	adapterRegistry *channel.Registry,
	approvalCache *approval.Cache,
	repoRoot string,
	caManager *obfuscator.CAManager,
	obfuscationEngine *obfuscator.Engine,
	egressStore *egress.Store,
	terminateChild func(),
) (*http.Server, error) {
	listen = strings.TrimSpace(listen)
	if listen == "" {
		return nil, errors.New("channels.c_https.listen is required")
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodConnect {
			writeChannelJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "CONNECT required"})
			return
		}
		target := strings.TrimSpace(r.Host)
		host, port := splitTarget(target)
		if host == "" {
			writeChannelJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid CONNECT target"})
			return
		}
		call := &model.ToolCall{
			RequestID: requestIDFromHTTP(r),
			SessionID: sessionIDFromHTTP(r),
			Method:    "https/connect",
			ToolName:  "https_connect",
			Resource:  host,
			Received:  time.Now(),
			Channel:   model.ChannelCHTTPS,
			Direction: model.DirectionRequest,
		}

		cfg := state.Config()
		verdict := egress.Verdict{
			Unknown: true,
			Reason:  "DOMAIN_NOT_ALLOWLISTED",
			Source:  egress.TrustNone,
		}
		if egressStore != nil {
			verdict = egressStore.Check(host, port)
		} else if allowedConnectTarget(host, port, cfg.Channels.CHTTPS.Allowlist) {
			verdict = egress.Verdict{
				Unknown: false,
				Reason:  "ALLOWLIST_MATCH",
				Source:  egress.TrustStatic,
			}
		}
		if verdict.Unknown {
			metric.ObserveChannelCall(call.Channel)
			metric.ObserveChannelDenied(call.Channel)
			if auditLogger != nil {
				auditLogger.Log(model.AuditEvent{
					Timestamp: time.Now(),
					RequestID: call.RequestID,
					SessionID: call.SessionID,
					Method:    call.Method,
					ToolName:  call.ToolName,
					Channel:   call.Channel,
					Direction: call.Direction,
					Decision:  model.Deny,
					Reason:    "C_HTTPS_UNKNOWN_EGRESS:" + verdict.Reason,
				})
			}
			writeChannelJSON(w, http.StatusForbidden, map[string]any{
				"decision": model.Deny,
				"reason":   "C_HTTPS_UNKNOWN_EGRESS:" + verdict.Reason,
				"trust":    verdict.Source,
				"target":   target,
			})
			return
		}
		call.Params = json.RawMessage(fmt.Sprintf(`{"target":%q,"host":%q,"port":%q,"trust_source":%q}`, target, host, port, verdict.Source))
		call.Arguments = call.Params
		if caManager != nil {
			if _, err := caManager.LeafForHost(host); err != nil {
				writeChannelJSON(w, http.StatusBadGateway, map[string]any{
					"decision": model.Deny,
					"reason":   "C_HTTPS_CA_LEAF_ERROR",
					"target":   target,
				})
				return
			}
		}

		decision, reason, err := evaluateChannelCall(
			r.Context(),
			state,
			ss,
			metric,
			auditLogger,
			approvals,
			costEngine,
			semanticEngine,
			adapterRegistry,
			approvalCache,
			repoRoot,
			terminateChild,
			call,
			call.Params,
		)
		if err != nil {
			writeChannelJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		if decision != model.Allow {
			writeChannelJSON(w, http.StatusForbidden, map[string]any{
				"decision": decision,
				"reason":   reason,
				"trust":    verdict.Source,
				"target":   target,
			})
			return
		}
		if cfg.Channels.CHTTPS.MITMEnabled && caManager != nil {
			if err := mitmConnect(
				r.Context(),
				w,
				host,
				port,
				cfg.Channels.CHTTPS.UpstreamInsecureSkipVerify,
				cfg.Channels.CHTTPS.MaxBodyBytes,
				caManager,
				obfuscationEngine,
				state,
				ss,
				metric,
				auditLogger,
				approvals,
				costEngine,
				semanticEngine,
				adapterRegistry,
				approvalCache,
				repoRoot,
				terminateChild,
			); err != nil {
				ulog.Warn("c_https_mitm_error", "target", target, "error", err.Error())
			}
			return
		}
		if err := tunnelConnect(w, target); err != nil {
			writeChannelJSON(w, http.StatusBadGateway, map[string]any{
				"decision": model.Deny,
				"reason":   "CONNECT_TUNNEL_ERROR",
				"error":    err.Error(),
				"trust":    verdict.Source,
			})
			return
		}
	})
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeChannelJSON(w, http.StatusOK, map[string]any{"ok": true})
	})

	return &http.Server{
		Addr:              listen,
		Handler:           mux,
		ReadHeaderTimeout: 2 * time.Second,
	}, nil
}

func parseLHTTPToolCall(protocol string, payload []byte) (*model.ToolCall, error) {
	inReq, err := parseInboundRequest(protocol, payload)
	if err != nil {
		return nil, err
	}
	if inReq != nil && inReq.Call != nil && strings.TrimSpace(inReq.Call.ToolName) != "" {
		return inReq.Call, nil
	}

	var raw map[string]any
	if err := json.Unmarshal(payload, &raw); err != nil {
		return nil, err
	}
	reqID := pickMapString(raw, "request_id", "requestId", "id")
	sessionID := pickMapString(raw, "session_id", "sessionId", "session")
	toolName := pickMapString(raw, "tool_name", "toolName", "name", "tool")
	method := pickMapString(raw, "method")
	if method == "" {
		method = "http/tool_call"
	}
	if sessionID == "" {
		sessionID = reqID
	}
	if sessionID == "" {
		sessionID = "default"
	}
	args := pickAnyRaw(raw, "arguments", "input", "params")
	if len(args) == 0 {
		if obj, ok := raw["arguments"]; ok {
			if b, err := json.Marshal(obj); err == nil {
				args = b
			}
		}
	}
	if toolName == "" {
		return nil, errors.New("missing tool name")
	}
	return &model.ToolCall{
		RequestID: reqID,
		SessionID: sessionID,
		Method:    method,
		ToolName:  toolName,
		Resource:  toolName,
		Params:    json.RawMessage(payload),
		Arguments: args,
		Received:  time.Now(),
	}, nil
}

func evaluateChannelCall(
	ctx context.Context,
	state *runtimeState,
	ss *session.Store,
	metric *metrics.Engine,
	auditLogger *audit.Logger,
	approvals *approval.Store,
	costEngine *cost.Engine,
	semanticEngine *semantic.Engine,
	adapterRegistry *channel.Registry,
	approvalCache *approval.Cache,
	repoRoot string,
	terminateChild func(),
	call *model.ToolCall,
	payload []byte,
) (model.Decision, string, error) {
	if call == nil {
		return model.Deny, "SEC-ENGINE-000", errors.New("nil tool call")
	}

	cfg, pe := state.Snapshot()
	if subject, identity := state.EnterpriseIdentity(); subject != "" || len(identity) > 0 {
		call.Subject = subject
		call.Identity = identity
	}
	if call.Direction == "" {
		call.Direction = model.DirectionRequest
	}
	if call.RiskSignature == "" {
		call.RiskSignature = risk.BuildRiskSignature(call, "")
	}
	if adapterRegistry != nil {
		nreq, normalizeErr := adapterRegistry.Normalize(call)
		if normalizeErr != nil {
			if cfg.ChannelFailStrategy(call.Channel) == model.FailClosed {
				return model.Deny, "SEC-NORMALIZE-FAIL-CLOSED", normalizeErr
			}
			ulog.Warn("channel_normalize_failed",
				"request_id", call.RequestID,
				"session_id", call.SessionID,
				"channel", call.Channel,
				"error", normalizeErr.Error(),
			)
		} else {
			call.Channel = nreq.Channel
			call.Direction = nreq.Direction
			call.Resource = nreq.Resource
			if nreq.RiskSignature != "" {
				call.RiskSignature = nreq.RiskSignature
			}
		}
	}

	sensitive := sensitivePattern.Match(payload)
	sctx := ss.Record(call.SessionID, call.ToolName, call.Resource, sensitive, time.Now())
	metric.ObserveChannelCall(call.Channel)
	observationMode := strings.EqualFold(cfg.Mode, "observation")

	logDeny := func(reason string, latency time.Duration) (model.Decision, string) {
		metric.ObserveChannelDenied(call.Channel)
		if auditLogger != nil {
			auditLogger.Log(model.AuditEvent{
				Timestamp: time.Now(),
				RequestID: call.RequestID,
				SessionID: call.SessionID,
				Subject:   call.Subject,
				Identity:  call.Identity,
				Method:    call.Method,
				ToolName:  call.ToolName,
				Channel:   call.Channel,
				Direction: call.Direction,
				Decision:  model.Deny,
				Reason:    reason,
				LatencyMs: latency.Milliseconds(),
			})
		}
		return model.Deny, reason
	}
	logAllow := func(reason string, latency time.Duration) (model.Decision, string) {
		if costEngine != nil {
			costResult := costEngine.Observe(call)
			if costResult.OverBudget && !observationMode {
				if cfg.EnterpriseEnabled() {
					state.SetInterceptMode(true, "BUDGET_HARD_THRESHOLD", time.Now(), time.Time{})
					if deny, modeReason, action, target := interceptOnlyDecision(call); deny {
						return logDeny(fmt.Sprintf("%s:%s:%s", modeReason, action, target), latency)
					}
					reason = "INTERCEPT_ONLY_ALLOW"
				} else {
					costReason := "COST_BUDGET_EXCEEDED"
					if cfg.Cost.TerminateOnExceed && terminateChild != nil {
						costReason = "COST_BUDGET_EXCEEDED_TERMINATED"
						go terminateChild()
					}
					return logDeny(costReason, latency)
				}
			}
		}
		if semanticEngine != nil {
			semanticEngine.Submit(call, sctx)
		}
		if auditLogger != nil {
			auditLogger.Log(model.AuditEvent{
				Timestamp: time.Now(),
				RequestID: call.RequestID,
				SessionID: call.SessionID,
				Subject:   call.Subject,
				Identity:  call.Identity,
				Method:    call.Method,
				ToolName:  call.ToolName,
				Channel:   call.Channel,
				Direction: call.Direction,
				Decision:  model.Allow,
				Reason:    reason,
				LatencyMs: latency.Milliseconds(),
			})
		}
		return model.Allow, reason
	}

	if !observationMode {
		if guard := state.PreflightCircuit(); guard != nil && shouldRunPreflight(call) {
			now := time.Now()
			circuitState := guard.OnTick(now)
			if circuitState.Escalated {
				d, rs := logDeny("PREFLIGHT_CIRCUIT_FAIL_CLOSED", 0)
				return d, rs, nil
			}
			scanCtx, cancelScan := context.WithTimeout(ctx, 2*time.Second)
			scanErr := runPreflightScanner(scanCtx, call)
			cancelScan()
			if scanErr != nil {
				if errors.Is(scanErr, context.DeadlineExceeded) || errors.Is(scanErr, context.Canceled) {
					timeoutState := guard.OnTimeout(now)
					if timeoutState.EscalatedNow && auditLogger != nil {
						auditLogger.Log(model.AuditEvent{
							Timestamp: now,
							RequestID: call.RequestID,
							SessionID: call.SessionID,
							Method:    call.Method,
							ToolName:  call.ToolName,
							Decision:  model.Deny,
							Reason:    "PREFLIGHT_CIRCUIT_ESCALATED",
						})
					}
					if timeoutState.Escalated {
						d, rs := logDeny("PREFLIGHT_TIMEOUT_FAIL_CLOSED", 0)
						return d, rs, nil
					}
					if auditLogger != nil {
						auditLogger.Log(model.AuditEvent{
							Timestamp: now,
							RequestID: call.RequestID,
							SessionID: call.SessionID,
							Method:    call.Method,
							ToolName:  call.ToolName,
							Decision:  model.Allow,
							Reason:    "PREFLIGHT_TIMEOUT_FAIL_OPEN",
						})
					}
				} else {
					guard.OnSuccess(now)
					d, rs := logDeny("PREFLIGHT_BLOCKED", 0)
					return d, rs, nil
				}
			} else {
				guard.OnSuccess(now)
			}
		}

		if enabled, modeReason, _ := state.InterceptMode(time.Now()); enabled {
			if deny, reason, action, target := interceptOnlyDecision(call); deny {
				d, rs := logDeny(fmt.Sprintf("%s:%s:%s:%s", reason, action, target, strings.TrimSpace(modeReason)), 0)
				return d, rs, nil
			}
		}
		if semanticEngine != nil {
			if blocked, reason := semanticEngine.IsBlocked(call.SessionID); blocked {
				if reason == "" {
					reason = "SEMANTIC_DRIFT_BLOCKED"
				}
				d, rs := logDeny("SEMANTIC_DRIFT_BLOCKED: "+reason, 0)
				return d, rs, nil
			}
		}
		if costEngine != nil {
			if blocked, _ := costEngine.IsBlocked(call.SessionID); blocked {
				if cfg.EnterpriseEnabled() {
					state.SetInterceptMode(true, "BUDGET_HARD_THRESHOLD", time.Now(), time.Time{})
				} else {
					d, rs := logDeny("COST_BUDGET_EXCEEDED", 0)
					return d, rs, nil
				}
			}
		}
	}

	start := time.Now()
	decision, reason, evalErr := model.Deny, "SEC-POLICY-000", error(nil)
	if pe == nil {
		evalErr = errors.New("nil policy engine")
	} else {
		decision, reason, evalErr = pe.Evaluate(ctx, call, sctx)
	}
	latency := time.Since(start)

	if evalErr != nil {
		if cfg.ChannelFailStrategy(call.Channel) == model.FailOpen {
			decision = model.Allow
			reason = "SEC-FAIL-OPEN"
		} else {
			decision = model.Deny
			reason = "SEC-FAIL-CLOSED"
		}
	}

	if observationMode {
		if costEngine != nil {
			_ = costEngine.Observe(call)
		}
		if semanticEngine != nil {
			semanticEngine.Submit(call, sctx)
		}
		if auditLogger != nil {
			auditLogger.Log(model.AuditEvent{
				Timestamp: time.Now(),
				RequestID: call.RequestID,
				SessionID: call.SessionID,
				Subject:   call.Subject,
				Identity:  call.Identity,
				Method:    call.Method,
				ToolName:  call.ToolName,
				Channel:   call.Channel,
				Direction: call.Direction,
				Decision:  decision,
				Reason:    "OBSERVE:" + reason,
				LatencyMs: latency.Milliseconds(),
			})
		}
		return model.Allow, "OBSERVE:" + reason, nil
	}

	if decision == model.Allow {
		d, rs := logAllow(reason, latency)
		return d, rs, nil
	}

	if decision == model.Approve {
		cacheKey := ""
		if approvalCache != nil {
			targetClass := approval.TargetClass(call)
			cacheKey = approval.BuildRiskCacheKey(repoRoot, call.ToolName, targetClass, call.RiskSignature)
			if approvalCache.Allow(call.SessionID, cacheKey, time.Now()) {
				d, rs := logAllow("HITL_CACHE_HIT", latency)
				return d, rs, nil
			}
		}
		pending, err := approvals.Create(call, reason, cfg.ApprovalTimeout())
		if err != nil {
			decision = model.Deny
			reason = "SEC-HITL-ERR"
		} else {
			metric.Observe(metrics.EventPendingInc)
			waitDecision, finalState, waitErr := approvals.Wait(pending.RequestID, cfg.ApprovalTimeout())
			metric.Observe(metrics.EventPendingDec)
			if waitErr == nil && waitDecision == model.Allow {
				metric.ObserveApprovalLatency(finalState.UpdatedAt.Sub(finalState.CreatedAt))
				if approvalCache != nil && cacheKey != "" {
					approvalCache.Grant(call.SessionID, cacheKey, finalState.UpdatedAt)
				}
				d, rs := logAllow("HITL_APPROVED", latency)
				return d, rs, nil
			}
			decision = model.Deny
			switch {
			case errors.Is(waitErr, approval.ErrTimeout):
				reason = "HITL_TIMEOUT"
			case waitErr == nil:
				reason = "HITL_DENIED"
			default:
				reason = "HITL_ERROR"
			}
		}
	}

	if decision == model.Deny && approvalCache != nil && isR4Reason(reason) {
		approvalCache.RevokeSession(call.SessionID)
	}
	d, rs := logDeny(reason, latency)
	return d, rs, nil
}

func allowedConnectTarget(host, port string, allowlist []string) bool {
	host = strings.TrimSpace(strings.ToLower(host))
	port = strings.TrimSpace(port)
	if host == "" {
		return false
	}
	if host == "localhost" || host == "127.0.0.1" || host == "::1" {
		return true
	}
	if port != "" && port != "80" && port != "443" {
		return false
	}
	allowed := make(map[string]struct{}, len(allowlist))
	for _, h := range allowlist {
		h = strings.TrimSpace(strings.ToLower(h))
		h = strings.Trim(h, ".")
		if h != "" {
			allowed[h] = struct{}{}
		}
	}
	_, ok := allowed[host]
	return ok
}

func splitTarget(target string) (string, string) {
	target = strings.TrimSpace(target)
	if target == "" {
		return "", ""
	}
	if host, port, err := net.SplitHostPort(target); err == nil {
		return host, port
	}
	if strings.Count(target, ":") == 0 {
		return target, "443"
	}
	return "", ""
}

func mitmConnect(
	ctx context.Context,
	w http.ResponseWriter,
	host, port string,
	insecureSkipVerify bool,
	maxBodyBytes int64,
	caManager *obfuscator.CAManager,
	obfuscationEngine *obfuscator.Engine,
	state *runtimeState,
	ss *session.Store,
	metric *metrics.Engine,
	auditLogger *audit.Logger,
	approvals *approval.Store,
	costEngine *cost.Engine,
	semanticEngine *semantic.Engine,
	adapterRegistry *channel.Registry,
	approvalCache *approval.Cache,
	repoRoot string,
	terminateChild func(),
) error {
	if caManager == nil {
		return errors.New("mitm requires ca manager")
	}
	if host == "" {
		return errors.New("mitm requires non-empty host")
	}
	if maxBodyBytes <= 0 {
		maxBodyBytes = 2 << 20
	}
	if port == "" {
		port = "443"
	}
	targetAddr := net.JoinHostPort(host, port)

	leaf, err := caManager.LeafForHost(host)
	if err != nil {
		return err
	}

	hijacker, ok := w.(http.Hijacker)
	if !ok {
		return errors.New("hijack not supported")
	}
	clientConn, rw, err := hijacker.Hijack()
	if err != nil {
		return err
	}
	if _, err := io.WriteString(clientConn, "HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil {
		_ = clientConn.Close()
		return err
	}
	if rw != nil && rw.Reader.Buffered() > 0 {
		_, _ = io.Copy(io.Discard, rw.Reader)
	}

	clientTLS := tls.Server(clientConn, &tls.Config{
		Certificates: []tls.Certificate{leaf},
		MinVersion:   tls.VersionTLS12,
	})
	if err := clientTLS.Handshake(); err != nil {
		_ = clientConn.Close()
		return err
	}

	upstreamTLS, err := tls.Dial("tcp", targetAddr, &tls.Config{
		ServerName:         host,
		MinVersion:         tls.VersionTLS12,
		InsecureSkipVerify: insecureSkipVerify,
	})
	if err != nil {
		_ = clientTLS.Close()
		return err
	}
	defer upstreamTLS.Close()
	defer clientTLS.Close()

	clientReader := bufio.NewReader(clientTLS)
	upstreamReader := bufio.NewReader(upstreamTLS)
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		req, err := http.ReadRequest(clientReader)
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}

		reqBody, err := readHTTPBody(req.Body, maxBodyBytes)
		if err != nil {
			_ = writeMITMJSONResponse(clientTLS, http.StatusRequestEntityTooLarge, "MITM_MAX_BODY_EXCEEDED")
			return nil
		}
		scopeID := req.Method + ":" + req.URL.Path
		sessionID := sessionIDFromHeaders(req.Header)
		requestID := requestIDFromHeaders(req.Header)
		symbols := extractSensitiveSymbols(reqBody)
		maskedPayload := reqBody
		mappingRefs := []string(nil)
		maskStatus := "SKIPPED"
		if obfuscationEngine != nil {
			masked := obfuscationEngine.MaskPayload(sessionID, scopeID, reqBody, symbols)
			maskedPayload = masked.Payload
			mappingRefs = masked.ReferenceID
			if masked.MaskedCount > 0 {
				maskStatus = "MASKED"
			}
		}

		callPayload, _ := json.Marshal(map[string]any{
			"host":   host,
			"port":   port,
			"method": req.Method,
			"path":   req.URL.Path,
			"query":  req.URL.RawQuery,
			"body":   truncateUTF8(string(reqBody), 4096),
		})
		call := &model.ToolCall{
			RequestID: requestID,
			SessionID: sessionID,
			Method:    "https/mitm_request",
			ToolName:  "https_request",
			Resource:  host + req.URL.Path,
			Params:    callPayload,
			Arguments: callPayload,
			Received:  time.Now(),
			Channel:   model.ChannelCHTTPS,
			Direction: model.DirectionRequest,
		}
		decision, reason, evalErr := evaluateChannelCall(
			ctx,
			state,
			ss,
			metric,
			auditLogger,
			approvals,
			costEngine,
			semanticEngine,
			adapterRegistry,
			approvalCache,
			repoRoot,
			terminateChild,
			call,
			reqBody,
		)
		if evalErr != nil {
			_ = writeMITMJSONResponse(clientTLS, http.StatusInternalServerError, "MITM_EVAL_ERROR")
			return evalErr
		}
		if decision != model.Allow {
			_ = writeMITMJSONResponse(clientTLS, http.StatusForbidden, "indie blocked request: "+reason)
			if req.Close {
				return nil
			}
			continue
		}

		outReq := req.Clone(ctx)
		outReq.URL = &url.URL{
			Scheme:   "https",
			Host:     targetAddr,
			Path:     req.URL.Path,
			RawPath:  req.URL.RawPath,
			RawQuery: req.URL.RawQuery,
		}
		outReq.RequestURI = ""
		outReq.Host = host
		outReq.Header = cloneHeader(req.Header)
		outReq.Header.Del("Proxy-Connection")
		outReq.Header.Del("Connection")
		outReq.Header.Del("Accept-Encoding")
		outReq.Body = io.NopCloser(bytes.NewReader(maskedPayload))
		outReq.ContentLength = int64(len(maskedPayload))
		if len(maskedPayload) == 0 {
			outReq.Header.Del("Content-Length")
		} else {
			outReq.Header.Set("Content-Length", strconv.Itoa(len(maskedPayload)))
		}
		if err := outReq.Write(upstreamTLS); err != nil {
			return err
		}

		resp, err := http.ReadResponse(upstreamReader, outReq)
		if err != nil {
			return err
		}
		respBody, err := readHTTPBody(resp.Body, maxBodyBytes)
		if err != nil {
			_ = writeMITMJSONResponse(clientTLS, http.StatusBadGateway, "UPSTREAM_MAX_BODY_EXCEEDED")
			return nil
		}
		unmaskedPayload := respBody
		unmaskStatus := "SKIPPED"
		if obfuscationEngine != nil {
			unmasked := obfuscationEngine.UnmaskPayload(sessionID, scopeID, respBody)
			unmaskedPayload = unmasked.Payload
			if unmasked.RestoredCount > 0 {
				unmaskStatus = "RESTORED"
			}
		}

		resp.Header = cloneHeader(resp.Header)
		resp.Header.Del("Transfer-Encoding")
		resp.Header.Del("Content-Length")
		resp.TransferEncoding = nil
		resp.Body = io.NopCloser(bytes.NewReader(unmaskedPayload))
		resp.ContentLength = int64(len(unmaskedPayload))
		if len(unmaskedPayload) > 0 {
			resp.Header.Set("Content-Length", strconv.Itoa(len(unmaskedPayload)))
		}
		if err := resp.Write(clientTLS); err != nil {
			return err
		}

		if auditLogger != nil {
			auditLogger.Log(model.AuditEvent{
				Timestamp:    time.Now(),
				RequestID:    requestID,
				SessionID:    sessionID,
				Method:       "https/mitm_response",
				ToolName:     "https_response",
				Channel:      model.ChannelCHTTPS,
				Direction:    model.DirectionResponse,
				Decision:     model.Allow,
				Reason:       "C_HTTPS_MITM_ALLOW",
				LatencyMs:    0,
				MaskStatus:   maskStatus,
				UnmaskStatus: unmaskStatus,
				MappingRefs:  mappingRefs,
			})
		}
		if req.Close || resp.Close {
			return nil
		}
	}
}

func readHTTPBody(body io.ReadCloser, maxBodyBytes int64) ([]byte, error) {
	if body == nil {
		return nil, nil
	}
	defer body.Close()
	limited := io.LimitReader(body, maxBodyBytes+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBodyBytes {
		return nil, errors.New("max body exceeded")
	}
	return data, nil
}

func writeMITMJSONResponse(w io.Writer, status int, msg string) error {
	body, _ := json.Marshal(map[string]any{
		"error":   msg,
		"status":  status,
		"channel": model.ChannelCHTTPS,
	})
	_, err := fmt.Fprintf(
		w,
		"HTTP/1.1 %d %s\r\nContent-Type: application/json\r\nContent-Length: %d\r\nConnection: keep-alive\r\n\r\n%s",
		status,
		http.StatusText(status),
		len(body),
		string(body),
	)
	return err
}

func requestIDFromHeaders(h http.Header) string {
	for _, key := range []string{"X-Request-ID", "X-Req-Id", "X-Trace-ID"} {
		v := strings.TrimSpace(h.Get(key))
		if v != "" {
			return v
		}
	}
	return strconv.FormatInt(time.Now().UnixNano(), 10)
}

func sessionIDFromHeaders(h http.Header) string {
	for _, key := range []string{"X-Session-ID", "X-Session", "X-Trace-ID"} {
		v := strings.TrimSpace(h.Get(key))
		if v != "" {
			return v
		}
	}
	return "https-mitm-session"
}

func extractSensitiveSymbols(body []byte) []string {
	if len(body) == 0 {
		return nil
	}
	matches := mitmSecretTokenPattern.FindAll(body, -1)
	if len(matches) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(matches))
	out := make([]string, 0, len(matches))
	for _, m := range matches {
		token := string(m)
		if _, ok := seen[token]; ok {
			continue
		}
		seen[token] = struct{}{}
		out = append(out, token)
	}
	return out
}

func cloneHeader(src http.Header) http.Header {
	out := make(http.Header, len(src))
	for k, values := range src {
		dst := make([]string, len(values))
		copy(dst, values)
		out[k] = dst
	}
	return out
}

func truncateUTF8(raw string, max int) string {
	if max <= 0 || len(raw) <= max {
		return raw
	}
	return raw[:max]
}

func tunnelConnect(w http.ResponseWriter, target string) error {
	hijacker, ok := w.(http.Hijacker)
	if !ok {
		return errors.New("hijack not supported")
	}
	clientConn, rw, err := hijacker.Hijack()
	if err != nil {
		return err
	}
	upstreamConn, err := net.DialTimeout("tcp", target, 5*time.Second)
	if err != nil {
		_ = clientConn.Close()
		return err
	}
	if _, err := io.WriteString(clientConn, "HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil {
		_ = clientConn.Close()
		_ = upstreamConn.Close()
		return err
	}
	if rw.Reader.Buffered() > 0 {
		_, _ = io.Copy(upstreamConn, rw)
	}
	go func() {
		defer upstreamConn.Close()
		defer clientConn.Close()
		_, _ = io.Copy(upstreamConn, clientConn)
	}()
	go func() {
		defer upstreamConn.Close()
		defer clientConn.Close()
		_, _ = io.Copy(clientConn, upstreamConn)
	}()
	return nil
}

func requestIDFromHTTP(r *http.Request) string {
	for _, key := range []string{"X-Request-ID", "X-Req-Id", "X-Trace-ID"} {
		v := strings.TrimSpace(r.Header.Get(key))
		if v != "" {
			return v
		}
	}
	return strconv.FormatInt(time.Now().UnixNano(), 10)
}

func sessionIDFromHTTP(r *http.Request) string {
	for _, key := range []string{"X-Session-ID", "X-Session", "X-Trace-ID"} {
		v := strings.TrimSpace(r.Header.Get(key))
		if v != "" {
			return v
		}
	}
	return "http-session"
}

func writeChannelJSON(w http.ResponseWriter, code int, body map[string]any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(body)
}

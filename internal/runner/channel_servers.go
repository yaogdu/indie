package runner

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"indie/internal/approval"
	"indie/internal/audit"
	"indie/internal/channel"
	"indie/internal/clusterstate"
	"indie/internal/config"
	"indie/internal/cost"
	"indie/internal/egress"
	"indie/internal/hostguard"
	"indie/internal/metrics"
	"indie/internal/model"
	"indie/internal/netutil"
	"indie/internal/obfuscator"
	"indie/internal/risk"
	"indie/internal/semantic"
	"indie/internal/session"
	"indie/internal/ulog"
)

var (
	mitmSecretTokenPattern = regexp.MustCompile(`(?i)\b(sk-[a-z0-9]{20,}|AKIA[0-9A-Z]{16})\b`)
)

const (
	channelServerShutdownTimeout   = 15 * time.Second
	defaultLHTTPMaxBodyBytes       = 8 << 20
	defaultSingleEntryMaxBodyBytes = 8 << 20
	defaultMITMMaxBodyBytes        = 2 << 20
	singleEntryRepoPathPrefix      = "/__indie/repo/"
)

type ingressServer interface {
	Serve(net.Listener) error
	Shutdown(context.Context) error
}

func startChannelIngressServers(
	ctx context.Context,
	state *runtimeState,
	ss *session.Store,
	metric *metrics.Engine,
	auditLogger *audit.Logger,
	approvals approval.RuntimeStore,
	costEngine *cost.Engine,
	semanticEngine *semantic.Engine,
	adapterRegistry *channel.Registry,
	approvalCache *approval.Cache,
	repoRoot string,
	caManager *obfuscator.CAManager,
	obfuscationEngine *obfuscator.Engine,
	egressStore *egress.Store,
	terminateChild func(),
	gatewayReadyCheck func() (bool, string),
	hostGuardStatus *hostGuardStatusTracker,
	channelStatus *channelStatusTracker,
) (func(), error) {
	cfg := state.Config()
	type channelServer struct {
		channel  model.TrafficChannel
		addr     string
		server   ingressServer
		listener net.Listener
	}
	servers := make([]channelServer, 0, 3)

	addServer := func(channelName model.TrafficChannel, addr string, srv ingressServer) error {
		ln, err := netutil.ListenTCP(strings.TrimSpace(addr))
		if err != nil {
			return err
		}
		channelStatus.MarkReady(channelName, true)
		servers = append(servers, channelServer{channel: channelName, addr: strings.TrimSpace(addr), server: srv, listener: ln})
		return nil
	}

	if strings.TrimSpace(cfg.Channels.LHTTP.Listen) != "" {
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
			gatewayReadyCheck,
			channelStatus,
		)
		if err != nil {
			return nil, err
		}
		if err := addServer(model.ChannelLHTTP, srv.Addr, srv); err != nil {
			return nil, err
		}
	}

	if strings.TrimSpace(cfg.Channels.CHTTPS.Listen) != "" {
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
			gatewayReadyCheck,
			channelStatus,
		)
		if err != nil {
			return nil, err
		}
		if err := addServer(model.ChannelCHTTPS, srv.Addr, srv); err != nil {
			return nil, err
		}
	}

	if strings.TrimSpace(cfg.HostGuard.Listen) != "" {
		supported := hostguard.IsSupportedRuntime()
		if cfg.HostGuard.Enabled && !supported {
			if hostGuardStatus != nil {
				hostGuardStatus.SetLastError("host_guard unsupported on this platform")
			}
			channelStatus.SetLastError(model.ChannelHostGuard, "host_guard unsupported on this platform")
		} else if supported {
			srv, err := newHostGuardServer(
				cfg.HostGuard.Listen,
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
				hostGuardStatus,
				channelStatus,
			)
			if err != nil {
				return nil, err
			}
			if err := addServer(model.ChannelHostGuard, srv.Addr, srv); err != nil {
				return nil, err
			}
		}
	}

	for _, item := range servers {
		item := item
		go func() {
			if err := item.server.Serve(item.listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
				ulog.Error("channel_server_error", "listen", item.addr, "error", err.Error())
				channelStatus.SetLastError(item.channel, err.Error())
			}
		}()
	}

	var cleanupOnce sync.Once
	cleanup := func() {
		cleanupOnce.Do(func() {
			for _, item := range servers {
				_ = item.listener.Close()
				shutdownCtx, cancel := context.WithTimeout(context.Background(), channelServerShutdownTimeout)
				_ = item.server.Shutdown(shutdownCtx)
				cancel()
			}
		})
	}

	go func() {
		<-ctx.Done()
		cleanup()
	}()

	return cleanup, nil
}

func writeGatewayReadyStatus(w http.ResponseWriter, readyCheck func() (bool, string)) {
	if readyCheck == nil {
		writeChannelJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}
	ready, state := readyCheck()
	if ready {
		writeChannelJSON(w, http.StatusOK, map[string]any{"ok": true, "ready": true, "state": state})
		return
	}
	writeChannelJSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false, "ready": false, "state": normalizeGatewayReadyState(state)})
}

func rejectGatewayTrafficIfNotReady(w http.ResponseWriter, channel model.TrafficChannel, readyCheck func() (bool, string), channelStatus *channelStatusTracker) bool {
	if readyCheck == nil {
		return false
	}
	ready, state := readyCheck()
	if ready {
		return false
	}
	state = normalizeGatewayReadyState(state)
	reason := "NODE_NOT_READY:" + state
	if channelStatus != nil {
		channelStatus.SetLastError(channel, reason)
	}
	writeChannelJSON(w, http.StatusServiceUnavailable, map[string]any{
		"decision": model.Deny,
		"reason":   reason,
		"channel":  channel,
		"ready":    false,
		"state":    state,
	})
	return true
}

func normalizeGatewayReadyState(state string) string {
	state = strings.TrimSpace(state)
	if state == "" {
		return string(clusterstate.NodeStateStarting)
	}
	return state
}

func newLHTTPServer(
	listen string,
	state *runtimeState,
	ss *session.Store,
	metric *metrics.Engine,
	auditLogger *audit.Logger,
	approvals approval.RuntimeStore,
	costEngine *cost.Engine,
	semanticEngine *semantic.Engine,
	adapterRegistry *channel.Registry,
	approvalCache *approval.Cache,
	repoRoot string,
	terminateChild func(),
	gatewayReadyCheck func() (bool, string),
	channelStatus *channelStatusTracker,
) (*http.Server, error) {
	listen = strings.TrimSpace(listen)
	if listen == "" {
		return nil, errors.New("channels.l_http.listen is required")
	}

	mux := http.NewServeMux()
	handler := func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeChannelJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
			channelStatus.SetLastError(model.ChannelLHTTP, "method not allowed")
			return
		}
		if rejectGatewayTrafficIfNotReady(w, model.ChannelLHTTP, gatewayReadyCheck, channelStatus) {
			return
		}
		if !state.ChannelEnabled(model.ChannelLHTTP) {
			writeChannelJSON(w, http.StatusOK, map[string]any{
				"decision": model.Allow,
				"reason":   "CHANNEL_DISABLED:L-HTTP",
				"channel":  model.ChannelLHTTP,
			})
			return
		}
		cfg := state.Config()
		limit := cfg.Channels.LHTTP.MaxBodyBytes
		if limit <= 0 {
			limit = defaultLHTTPMaxBodyBytes
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
		if err != nil {
			writeChannelJSON(w, http.StatusBadRequest, map[string]any{"error": "read request body failed"})
			channelStatus.SetLastError(model.ChannelLHTTP, err.Error())
			return
		}
		call, err := parseLHTTPToolCall(cfg.Protocol, body)
		if err != nil {
			if cfg.ChannelFailStrategy(model.ChannelLHTTP) == model.FailOpen {
				writeChannelJSON(w, http.StatusAccepted, map[string]any{
					"decision": model.Allow,
					"reason":   "LHTTP_DECODE_FAIL_OPEN",
				})
				channelStatus.MarkEvent(model.ChannelLHTTP, time.Now())
				channelStatus.ClearLastError(model.ChannelLHTTP)
				return
			}
			writeChannelJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid tool call payload"})
			channelStatus.SetLastError(model.ChannelLHTTP, err.Error())
			return
		}
		call.Channel = model.ChannelLHTTP
		call.Direction = model.DirectionRequest
		attachProviderAndAPIKey(call, r.Header, "")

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
			channelStatus,
		)
		if evalErr != nil {
			writeChannelJSON(w, http.StatusInternalServerError, map[string]any{"error": evalErr.Error()})
			channelStatus.SetLastError(model.ChannelLHTTP, evalErr.Error())
			return
		}
		channelStatus.MarkEvent(model.ChannelLHTTP, time.Now())
		channelStatus.ClearLastError(model.ChannelLHTTP)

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
	singleEntryHandler := func(w http.ResponseWriter, r *http.Request) {
		cfg := state.Config()
		if rejectGatewayTrafficIfNotReady(w, model.ChannelLHTTP, gatewayReadyCheck, channelStatus) {
			return
		}
		if !cfg.Channels.SingleEntry.Enabled {
			writeChannelJSON(w, http.StatusNotFound, map[string]any{"error": "single entry route disabled"})
			return
		}
		if !state.ChannelEnabled(model.ChannelLHTTP) {
			writeChannelJSON(w, http.StatusServiceUnavailable, map[string]any{
				"decision": model.Deny,
				"reason":   "CHANNEL_DISABLED:L-HTTP",
				"channel":  model.ChannelLHTTP,
			})
			return
		}
		if err := handleSingleEntryProxyRequest(
			w,
			r,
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
			channelStatus,
		); err != nil {
			channelStatus.SetLastError(model.ChannelLHTTP, err.Error())
			var maxBytesErr *http.MaxBytesError
			if errors.As(err, &maxBytesErr) {
				writeChannelJSON(w, http.StatusRequestEntityTooLarge, map[string]any{
					"decision":  model.Deny,
					"reason":    "SINGLE_ENTRY_REQUEST_BODY_TOO_LARGE",
					"error":     err.Error(),
					"max_bytes": maxBytesErr.Limit,
					"channel":   model.ChannelLHTTP,
				})
				return
			}
			writeChannelJSON(w, http.StatusBadGateway, map[string]any{
				"decision": model.Deny,
				"reason":   "SINGLE_ENTRY_PROXY_ERROR",
				"error":    err.Error(),
				"channel":  model.ChannelLHTTP,
			})
			return
		}
		channelStatus.MarkEvent(model.ChannelLHTTP, time.Now())
		channelStatus.ClearLastError(model.ChannelLHTTP)
	}
	mux.HandleFunc("/rpc", handler)
	mux.HandleFunc("/v1/tools/call", handler)
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeGatewayReadyStatus(w, gatewayReadyCheck)
	})
	mux.HandleFunc("/", singleEntryHandler)

	return &http.Server{
		Addr:              listen,
		Handler:           mux,
		ReadHeaderTimeout: 2 * time.Second,
	}, nil
}

type bufferedPeekConn struct {
	net.Conn
	reader *bufio.Reader
}

func newBufferedPeekConn(conn net.Conn) *bufferedPeekConn {
	return &bufferedPeekConn{Conn: conn, reader: bufio.NewReader(conn)}
}

func (c *bufferedPeekConn) Read(p []byte) (int, error) {
	return c.reader.Read(p)
}

func (c *bufferedPeekConn) Peek(n int) ([]byte, error) {
	return c.reader.Peek(n)
}

type injectedConnListener struct {
	addr   net.Addr
	ch     chan net.Conn
	closed chan struct{}
	once   sync.Once
}

func newInjectedConnListener(addr net.Addr) *injectedConnListener {
	return &injectedConnListener{
		addr:   addr,
		ch:     make(chan net.Conn, 64),
		closed: make(chan struct{}),
	}
}

func (l *injectedConnListener) Accept() (net.Conn, error) {
	select {
	case <-l.closed:
		return nil, net.ErrClosed
	case conn, ok := <-l.ch:
		if !ok {
			return nil, net.ErrClosed
		}
		return conn, nil
	}
}

func (l *injectedConnListener) Close() error {
	l.once.Do(func() {
		close(l.closed)
		close(l.ch)
	})
	return nil
}

func (l *injectedConnListener) Addr() net.Addr {
	return l.addr
}

func (l *injectedConnListener) Inject(conn net.Conn) bool {
	select {
	case <-l.closed:
		return false
	case l.ch <- conn:
		return true
	}
}

type cHTTPSHybridServer struct {
	Addr               string
	Handler            http.Handler
	httpServer         *http.Server
	dispatchListener   *injectedConnListener
	transparentHandler func(net.Conn) error
}

func (s *cHTTPSHybridServer) Serve(listener net.Listener) error {
	if listener == nil {
		return errors.New("c_https listener is required")
	}
	if s.httpServer == nil {
		return errors.New("c_https http server is required")
	}
	if s.transparentHandler == nil {
		return errors.New("c_https transparent handler is required")
	}
	dispatch := newInjectedConnListener(listener.Addr())
	s.dispatchListener = dispatch

	errCh := make(chan error, 1)
	go func() {
		err := s.httpServer.Serve(dispatch)
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	for {
		conn, err := listener.Accept()
		if err != nil {
			_ = dispatch.Close()
			if errors.Is(err, net.ErrClosed) {
				if serveErr, ok := <-errCh; ok && serveErr != nil {
					return serveErr
				}
				return http.ErrServerClosed
			}
			if serveErr, ok := <-errCh; ok && serveErr != nil {
				return serveErr
			}
			return err
		}

		peekConn := newBufferedPeekConn(conn)
		isTLS, detectErr := detectTransparentTLSConn(peekConn)
		if detectErr != nil {
			_ = peekConn.Close()
			continue
		}
		if isTLS {
			go func() {
				if err := s.transparentHandler(peekConn); err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, net.ErrClosed) {
					ulog.Warn("c_https_transparent_error", "error", err.Error())
				}
			}()
			continue
		}
		if !dispatch.Inject(peekConn) {
			_ = peekConn.Close()
			return http.ErrServerClosed
		}
	}
}

func (s *cHTTPSHybridServer) Shutdown(ctx context.Context) error {
	if s.dispatchListener != nil {
		_ = s.dispatchListener.Close()
	}
	if s.httpServer != nil {
		return s.httpServer.Shutdown(ctx)
	}
	return nil
}

func detectTransparentTLSConn(conn *bufferedPeekConn) (bool, error) {
	if conn == nil {
		return false, errors.New("nil connection")
	}
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	head, err := conn.Peek(1)
	_ = conn.SetReadDeadline(time.Time{})
	if err != nil {
		return false, err
	}
	if len(head) == 0 {
		return false, io.EOF
	}
	return head[0] == 0x16, nil
}

func newCHTTPSServer(
	listen string,
	state *runtimeState,
	ss *session.Store,
	metric *metrics.Engine,
	auditLogger *audit.Logger,
	approvals approval.RuntimeStore,
	costEngine *cost.Engine,
	semanticEngine *semantic.Engine,
	adapterRegistry *channel.Registry,
	approvalCache *approval.Cache,
	repoRoot string,
	caManager *obfuscator.CAManager,
	obfuscationEngine *obfuscator.Engine,
	egressStore *egress.Store,
	terminateChild func(),
	gatewayReadyCheck func() (bool, string),
	channelStatus *channelStatusTracker,
) (*cHTTPSHybridServer, error) {
	listen = strings.TrimSpace(listen)
	if listen == "" {
		return nil, errors.New("channels.c_https.listen is required")
	}

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Avoid ServeMux canonical redirects on CONNECT authority-form targets.
		// Keep a direct handler so CONNECT requests are evaluated by indie rather than 301-redirected.
		if r.Method == http.MethodGet && r.URL.Path == "/healthz" {
			writeGatewayReadyStatus(w, gatewayReadyCheck)
			return
		}
		if rejectGatewayTrafficIfNotReady(w, model.ChannelCHTTPS, gatewayReadyCheck, channelStatus) {
			return
		}
		if r.Method != http.MethodConnect {
			channelStatus.SetLastError(model.ChannelCHTTPS, "CONNECT required")
			writeChannelJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "CONNECT required"})
			return
		}
		target := strings.TrimSpace(r.Host)
		host, port := splitTarget(target)
		if host == "" {
			channelStatus.SetLastError(model.ChannelCHTTPS, "invalid CONNECT target")
			writeChannelJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid CONNECT target"})
			return
		}
		if !state.ChannelEnabled(model.ChannelCHTTPS) {
			if err := tunnelConnect(w, target); err != nil {
				channelStatus.SetLastError(model.ChannelCHTTPS, err.Error())
				writeChannelJSON(w, http.StatusBadGateway, map[string]any{
					"decision": model.Deny,
					"reason":   "CONNECT_TUNNEL_ERROR",
					"error":    err.Error(),
				})
				return
			}
			channelStatus.MarkEvent(model.ChannelCHTTPS, time.Now())
			channelStatus.ClearLastError(model.ChannelCHTTPS)
			return
		}
		call := &model.ToolCall{
			RequestID: requestIDFromHTTP(r),
			SessionID: sessionIDFromHTTP(r, host),
			Method:    "https/connect",
			ToolName:  "https_connect",
			Resource:  host,
			Received:  time.Now(),
			Channel:   model.ChannelCHTTPS,
			Direction: model.DirectionRequest,
		}
		attachProviderAndAPIKey(call, r.Header, host)
		if subject, identity := state.EnterpriseIdentity(); subject != "" || len(identity) > 0 {
			call.Subject = subject
			call.Identity = identity
		}
		if call.Identity == nil {
			call.Identity = make(map[string]string, 6)
		}
		call.Identity["connect_target"] = target
		call.Identity["connect_host"] = host
		call.Identity["connect_port"] = port
		call.Identity["ingress_mode"] = "explicit_proxy"
		ensureRepoIdentity(call, repoRoot)

		cfg := state.Config()
		ulog.Info("c_https_connect_received",
			"request_id", call.RequestID,
			"session_id", call.SessionID,
			"target", target,
			"host", host,
			"port", port,
			"user_agent", strings.TrimSpace(r.UserAgent()),
			"url_path", strings.TrimSpace(r.URL.Path),
			"url_raw", strings.TrimSpace(r.URL.String()),
			"authorization_present", strings.TrimSpace(r.Header.Get("Authorization")) != "",
			"proxy_authorization_present", strings.TrimSpace(r.Header.Get("Proxy-Authorization")) != "",
			"header_keys", strings.Join(headerKeys(r.Header), ","),
		)
		verdict := interceptionVerdict(cfg, egressStore, host, port)
		if verdict.Unknown {
			metric.ObserveChannelCall(call.Channel)
			metric.ObserveChannelDenied(call.Channel)
			if auditLogger != nil {
				auditLogger.Log(auditEventFromCall(cfg, call, model.Deny, "C_HTTPS_UNKNOWN_EGRESS:"+verdict.Reason+":"+host, 0))
			}
			writeChannelJSON(w, http.StatusForbidden, map[string]any{
				"decision": model.Deny,
				"reason":   "C_HTTPS_UNKNOWN_EGRESS:" + verdict.Reason + ":" + host,
				"trust":    verdict.Source,
				"target":   target,
			})
			channelStatus.MarkEvent(model.ChannelCHTTPS, time.Now())
			channelStatus.ClearLastError(model.ChannelCHTTPS)
			return
		}
		call.Params = json.RawMessage(fmt.Sprintf(`{"target":%q,"host":%q,"port":%q,"trust_source":%q}`, target, host, port, verdict.Source))
		call.Arguments = call.Params
		if caManager != nil {
			if _, err := caManager.LeafForHost(host); err != nil {
				channelStatus.SetLastError(model.ChannelCHTTPS, err.Error())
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
			channelStatus,
		)
		if err != nil {
			channelStatus.SetLastError(model.ChannelCHTTPS, err.Error())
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
			channelStatus.MarkEvent(model.ChannelCHTTPS, time.Now())
			channelStatus.ClearLastError(model.ChannelCHTTPS)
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
				channelStatus,
			); err != nil {
				ulog.Warn("c_https_mitm_error", "target", target, "error", err.Error())
				channelStatus.SetLastError(model.ChannelCHTTPS, err.Error())
			}
			channelStatus.MarkEvent(model.ChannelCHTTPS, time.Now())
			return
		}
		if err := tunnelConnect(w, target); err != nil {
			channelStatus.SetLastError(model.ChannelCHTTPS, err.Error())
			writeChannelJSON(w, http.StatusBadGateway, map[string]any{
				"decision": model.Deny,
				"reason":   "CONNECT_TUNNEL_ERROR",
				"error":    err.Error(),
				"trust":    verdict.Source,
			})
			return
		}
		channelStatus.MarkEvent(model.ChannelCHTTPS, time.Now())
		channelStatus.ClearLastError(model.ChannelCHTTPS)
	})

	httpSrv := &http.Server{
		Addr:              listen,
		Handler:           handler,
		ReadHeaderTimeout: 2 * time.Second,
	}
	server := &cHTTPSHybridServer{
		Addr:       listen,
		Handler:    handler,
		httpServer: httpSrv,
	}
	server.transparentHandler = func(conn net.Conn) error {
		cfg := state.Config()
		return serveTransparentInterceptConn(
			context.Background(),
			conn,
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
			egressStore,
			terminateChild,
			channelStatus,
		)
	}
	return server, nil
}

func interceptionVerdict(cfg config.Config, store *egress.Store, host, port string) egress.Verdict {
	verdict := egress.Verdict{Unknown: true, Reason: "DOMAIN_NOT_ALLOWLISTED", Source: egress.TrustNone}
	if store != nil {
		return store.Check(host, port)
	}
	if allowedConnectTarget(host, port, cfg.Channels.CHTTPS.Allowlist) {
		return egress.Verdict{Unknown: false, Reason: "ALLOWLIST_MATCH", Source: egress.TrustStatic}
	}
	return verdict
}

func transparentTargetEnabled(snapshot transparentInterceptionRuntimeSnapshot, host string) bool {
	host = strings.ToLower(strings.TrimSpace(host))
	if host == "" {
		return false
	}
	for _, item := range snapshot.TargetHosts {
		candidate := strings.ToLower(strings.TrimSpace(item))
		if candidate == "" {
			continue
		}
		if candidate == host {
			return true
		}
		if strings.HasPrefix(candidate, "*.") && strings.HasSuffix(host, strings.TrimPrefix(candidate, "*")) {
			return true
		}
	}
	return false
}

func serveTransparentInterceptConn(
	ctx context.Context,
	conn net.Conn,
	insecureSkipVerify bool,
	maxBodyBytes int64,
	caManager *obfuscator.CAManager,
	obfuscationEngine *obfuscator.Engine,
	state *runtimeState,
	ss *session.Store,
	metric *metrics.Engine,
	auditLogger *audit.Logger,
	approvals approval.RuntimeStore,
	costEngine *cost.Engine,
	semanticEngine *semantic.Engine,
	adapterRegistry *channel.Registry,
	approvalCache *approval.Cache,
	repoRoot string,
	egressStore *egress.Store,
	terminateChild func(),
	channelStatus *channelStatusTracker,
) error {
	if conn == nil {
		return errors.New("transparent connection is required")
	}
	if caManager == nil {
		_ = conn.Close()
		return errors.New("transparent interception requires ca manager")
	}
	snapshot := state.TransparentInterceptionSnapshot()
	if !snapshot.Enabled {
		_ = conn.Close()
		return errors.New("transparent interception is disabled")
	}
	if maxBodyBytes <= 0 {
		maxBodyBytes = defaultMITMMaxBodyBytes
	}
	var targetHost string
	clientTLS := tls.Server(conn, &tls.Config{
		GetCertificate: func(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
			host := strings.ToLower(strings.TrimSpace(hello.ServerName))
			if host == "" {
				return nil, errors.New("transparent interception requires SNI")
			}
			targetHost = host
			leaf, err := caManager.LeafForHost(host)
			if err != nil {
				return nil, err
			}
			return &leaf, nil
		},
		MinVersion: tls.VersionTLS12,
	})
	if err := clientTLS.Handshake(); err != nil {
		_ = conn.Close()
		return err
	}
	defer clientTLS.Close()
	if targetHost == "" {
		targetHost = strings.ToLower(strings.TrimSpace(clientTLS.ConnectionState().ServerName))
	}
	if targetHost == "" {
		return errors.New("transparent interception missing target host")
	}
	if !transparentTargetEnabled(snapshot, targetHost) {
		_ = writeMITMJSONResponse(clientTLS, http.StatusForbidden, "TRANSPARENT_TARGET_NOT_ENABLED")
		return nil
	}
	port := "443"
	cfg := state.Config()
	verdict := interceptionVerdict(cfg, egressStore, targetHost, port)
	if verdict.Unknown {
		call := &model.ToolCall{
			RequestID: strconv.FormatInt(time.Now().UnixNano(), 10),
			SessionID: stableSessionID("transparent", targetHost, normalizeClientAddr(conn.RemoteAddr().String())),
			Method:    "https/transparent_connect",
			ToolName:  "https_connect",
			Resource:  targetHost,
			Received:  time.Now(),
			Channel:   model.ChannelCHTTPS,
			Direction: model.DirectionRequest,
			Identity: map[string]string{
				"connect_target": targetHost + ":" + port,
				"connect_host":   targetHost,
				"connect_port":   port,
				"ingress_mode":   "transparent_interception",
			},
		}
		metric.ObserveChannelCall(model.ChannelCHTTPS)
		metric.ObserveChannelDenied(model.ChannelCHTTPS)
		if auditLogger != nil {
			auditLogger.Log(auditEventFromCall(cfg, call, model.Deny, "C_HTTPS_UNKNOWN_EGRESS:"+verdict.Reason+":"+targetHost, 0))
		}
		_ = writeMITMJSONResponse(clientTLS, http.StatusForbidden, "C_HTTPS_UNKNOWN_EGRESS:"+verdict.Reason+":"+targetHost)
		return nil
	}
	channelStatus.MarkEvent(model.ChannelCHTTPS, time.Now())
	channelStatus.ClearLastError(model.ChannelCHTTPS)
	return mitmTLSRequestLoop(
		ctx,
		clientTLS,
		targetHost,
		port,
		"transparent_interception",
		insecureSkipVerify,
		maxBodyBytes,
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
		channelStatus,
	)
}

func newHostGuardServer(
	listen string,
	state *runtimeState,
	ss *session.Store,
	metric *metrics.Engine,
	auditLogger *audit.Logger,
	approvals approval.RuntimeStore,
	costEngine *cost.Engine,
	semanticEngine *semantic.Engine,
	adapterRegistry *channel.Registry,
	approvalCache *approval.Cache,
	repoRoot string,
	terminateChild func(),
	hostStatus *hostGuardStatusTracker,
	channelStatus *channelStatusTracker,
) (*http.Server, error) {
	listen = strings.TrimSpace(listen)
	if listen == "" {
		return nil, errors.New("host_guard.listen is required")
	}

	mux := http.NewServeMux()
	handler := func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeChannelJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
			channelStatus.SetLastError(model.ChannelHostGuard, "method not allowed")
			return
		}
		if !state.ChannelEnabled(model.ChannelHostGuard) {
			writeChannelJSON(w, http.StatusOK, map[string]any{
				"decision": model.Allow,
				"reason":   "CHANNEL_DISABLED:HOST-GUARD",
				"channel":  model.ChannelHostGuard,
			})
			channelStatus.MarkEvent(model.ChannelHostGuard, time.Now())
			channelStatus.ClearLastError(model.ChannelHostGuard)
			return
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
		if err != nil {
			writeChannelJSON(w, http.StatusBadRequest, map[string]any{"error": "read request body failed"})
			channelStatus.SetLastError(model.ChannelHostGuard, err.Error())
			return
		}
		ev, err := hostguard.ParseEvent(body)
		if err != nil {
			writeChannelJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid host-guard event payload"})
			if hostStatus != nil {
				hostStatus.SetLastError(err.Error())
			}
			channelStatus.SetLastError(model.ChannelHostGuard, err.Error())
			return
		}
		call := hostguard.BuildToolCall(ev)
		if call == nil {
			writeChannelJSON(w, http.StatusBadRequest, map[string]any{"error": "empty host-guard event"})
			channelStatus.SetLastError(model.ChannelHostGuard, "empty host-guard event")
			return
		}
		if subject, identity := state.EnterpriseIdentity(); subject != "" || len(identity) > 0 {
			if strings.TrimSpace(call.Subject) == "" {
				call.Subject = subject
			}
			if call.Identity == nil {
				call.Identity = map[string]string{}
			}
			for k, v := range identity {
				key := strings.TrimSpace(k)
				if key == "" {
					continue
				}
				if strings.TrimSpace(call.Identity[key]) == "" {
					call.Identity[key] = strings.TrimSpace(v)
				}
			}
		}
		ensureRepoIdentity(call, repoRoot)
		enrichHostGuardIdentity(call, hostStatus)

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
			channelStatus,
		)
		if evalErr != nil {
			writeChannelJSON(w, http.StatusInternalServerError, map[string]any{"error": evalErr.Error()})
			if hostStatus != nil {
				hostStatus.SetLastError(evalErr.Error())
			}
			channelStatus.SetLastError(model.ChannelHostGuard, evalErr.Error())
			return
		}
		if hostStatus != nil {
			hostStatus.MarkEvent(time.Now())
			hostStatus.ClearLastError()
		}
		channelStatus.MarkEvent(model.ChannelHostGuard, time.Now())
		channelStatus.ClearLastError(model.ChannelHostGuard)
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

	mux.HandleFunc("/v1/host-guard/event", handler)
	mux.HandleFunc("/v1/host-guard/events", handler)
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeChannelJSON(w, http.StatusOK, map[string]any{"ok": true})
	})
	return &http.Server{
		Addr:              listen,
		Handler:           mux,
		ReadHeaderTimeout: 2 * time.Second,
	}, nil
}

func enrichHostGuardIdentity(call *model.ToolCall, hostStatus *hostGuardStatusTracker) {
	if call == nil || hostStatus == nil {
		return
	}
	snap := hostStatus.Snapshot()
	if len(snap) == 0 {
		return
	}
	if call.Identity == nil {
		call.Identity = make(map[string]string, 8)
	}
	setIdentityFromSnapshot(call.Identity, "host_guard_coverage", snap["coverage"])
	setIdentityFromSnapshot(call.Identity, "host_guard_mode", snap["mode"])
	setIdentityFromSnapshot(call.Identity, "host_guard_tier", snap["tier"])
	setIdentityFromSnapshot(call.Identity, "host_guard_runtime_status", snap["runtime_status"])
	setIdentityFromSnapshot(call.Identity, "host_guard_supported", snap["supported"])
	setIdentityFromSnapshot(call.Identity, "host_guard_privileged", snap["privileged"])
}

func setIdentityFromSnapshot(identity map[string]string, key string, value any) {
	if identity == nil || strings.TrimSpace(key) == "" || value == nil {
		return
	}
	if strings.TrimSpace(identity[key]) != "" {
		return
	}
	switch x := value.(type) {
	case string:
		if strings.TrimSpace(x) != "" {
			identity[key] = strings.TrimSpace(x)
		}
	case bool:
		if x {
			identity[key] = "true"
		} else {
			identity[key] = "false"
		}
	default:
		raw := strings.TrimSpace(fmt.Sprint(value))
		if raw != "" {
			identity[key] = raw
		}
	}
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

type singleEntryClassification struct {
	Protocol string
	Provider string
	Model    string
	Source   string
}

func handleSingleEntryProxyRequest(
	w http.ResponseWriter,
	r *http.Request,
	state *runtimeState,
	ss *session.Store,
	metric *metrics.Engine,
	auditLogger *audit.Logger,
	approvals approval.RuntimeStore,
	costEngine *cost.Engine,
	semanticEngine *semantic.Engine,
	adapterRegistry *channel.Registry,
	approvalCache *approval.Cache,
	repoRoot string,
	terminateChild func(),
	channelStatus *channelStatusTracker,
) error {
	cfg := state.Config()
	limit := cfg.Channels.SingleEntry.MaxBodyBytes
	if limit <= 0 {
		limit = cfg.Channels.LHTTP.MaxBodyBytes
	}
	if limit <= 0 {
		limit = defaultSingleEntryMaxBodyBytes
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	if err != nil {
		return fmt.Errorf("read single-entry request body: %w", err)
	}

	repoHint := strings.TrimSpace(repoRoot)
	if pathRepo := rewriteSingleEntryRepoHintPath(r); pathRepo != "" {
		repoHint = pathRepo
	}
	classification := classifySingleEntryRequest(cfg, r, body)
	reqID := requestIDFromHTTP(r)
	sessionID := sessionIDFromSingleEntryRequest(r, body, "", repoHint)
	if sessionID == "" {
		sessionID = "default"
	}
	call := buildSingleEntryToolCall(reqID, sessionID, r, body, classification)
	if key, value := repoIdentityHintFromSingleEntryRequest(r, body); key != "" && strings.TrimSpace(value) != "" {
		if call.Identity == nil {
			call.Identity = make(map[string]string, 8)
		}
		if strings.TrimSpace(call.Identity[key]) == "" {
			call.Identity[key] = strings.TrimSpace(value)
		}
	}
	ensureRepoIdentity(call, repoHint)
	attachProviderAndAPIKey(call, r.Header, "")
	if call.Provider == "" {
		call.Provider = classification.Provider
	}
	credential, credErr := enforceIngressCredentialAdmission(state, call, r.Header, call.Provider)
	if credErr != nil {
		reason := "INGRESS_CREDENTIAL_DENIED:" + strings.TrimSpace(credErr.Error())
		metric.ObserveChannelCall(model.ChannelLHTTP)
		metric.ObserveChannelDenied(model.ChannelLHTTP)
		if auditLogger != nil {
			auditLogger.Log(auditEventFromCall(cfg, call, model.Deny, reason, 0))
		}
		writeChannelJSON(w, http.StatusForbidden, map[string]any{
			"decision":   model.Deny,
			"reason":     reason,
			"request_id": call.RequestID,
			"session_id": call.SessionID,
			"channel":    call.Channel,
		})
		return nil
	}

	if classification.Protocol == "" {
		reason := "AUTO_PROTOCOL_UNCLASSIFIED"
		metric.ObserveChannelCall(model.ChannelLHTTP)
		metric.ObserveChannelDenied(model.ChannelLHTTP)
		if auditLogger != nil {
			auditLogger.Log(auditEventFromCall(cfg, call, model.Deny, reason, 0))
		}
		writeChannelJSON(w, http.StatusForbidden, map[string]any{
			"decision":   model.Deny,
			"reason":     reason,
			"request_id": call.RequestID,
			"session_id": call.SessionID,
			"channel":    call.Channel,
		})
		return nil
	}

	selection, hasCredentialSelection, selErr := upstreamRouteSelection{}, false, error(nil)
	if boundSelection, ok, err := resolveCredentialBoundUpstream(cfg, credential); err != nil {
		selErr = err
	} else if ok {
		selection = boundSelection
		hasCredentialSelection = true
	} else {
		selection, selErr = resolveGovernedSingleEntryUpstream(cfg, call.APIKey, classification.Model)
	}
	var upstreamBase *url.URL
	if selErr == nil {
		upstreamBase = selection.BaseURL
		applyUpstreamRouteSelection(call, selection)
	} else if selErr != errUpstreamGovernanceDisabled || hasCredentialSelection {
		reason := "UPSTREAM_GOVERNANCE_ROUTE_NOT_FOUND:" + strings.TrimSpace(selErr.Error())
		metric.ObserveChannelCall(model.ChannelLHTTP)
		metric.ObserveChannelDenied(model.ChannelLHTTP)
		if auditLogger != nil {
			auditLogger.Log(auditEventFromCall(cfg, call, model.Deny, reason, 0))
		}
		writeChannelJSON(w, http.StatusForbidden, map[string]any{
			"decision":   model.Deny,
			"reason":     reason,
			"request_id": call.RequestID,
			"session_id": call.SessionID,
			"channel":    call.Channel,
		})
		return nil
	} else {
		var routeKey string
		upstreamBase, routeKey, err = resolveSingleEntryUpstream(cfg, classification.Protocol)
		if err != nil {
			reason := "AUTO_PROTOCOL_ROUTE_NOT_CONFIGURED:" + routeKey
			metric.ObserveChannelCall(model.ChannelLHTTP)
			metric.ObserveChannelDenied(model.ChannelLHTTP)
			if auditLogger != nil {
				auditLogger.Log(auditEventFromCall(cfg, call, model.Deny, reason, 0))
			}
			writeChannelJSON(w, http.StatusForbidden, map[string]any{
				"decision":   model.Deny,
				"reason":     reason,
				"request_id": call.RequestID,
				"session_id": call.SessionID,
				"channel":    call.Channel,
			})
			return nil
		}
		if call.Identity == nil {
			call.Identity = make(map[string]string, 8)
		}
		call.Identity["route_source"] = "protocol_route:" + strings.TrimSpace(routeKey)
	}
	upstreamURL := resolveSingleEntryRequestURL(upstreamBase, r.URL.Path, r.URL.RawQuery)
	if call.Identity == nil {
		call.Identity = make(map[string]string, 8)
	}
	call.Identity["target_host"] = strings.TrimSpace(upstreamURL.Hostname())
	call.Identity["target_path"] = strings.TrimSpace(upstreamURL.Path)
	call.Identity["target_query"] = strings.TrimSpace(upstreamURL.RawQuery)
	call.Identity["target_url"] = strings.TrimSpace(upstreamURL.String())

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
		channelStatus,
	)
	if evalErr != nil {
		return evalErr
	}
	if decision != model.Allow {
		writeChannelJSON(w, http.StatusForbidden, map[string]any{
			"decision":   decision,
			"reason":     reason,
			"request_id": call.RequestID,
			"session_id": call.SessionID,
			"channel":    call.Channel,
		})
		return nil
	}

	return proxySingleEntryRequest(r.Context(), w, r, body, upstreamURL)
}

func buildSingleEntryToolCall(
	requestID, sessionID string,
	r *http.Request,
	body []byte,
	classification singleEntryClassification,
) *model.ToolCall {
	if requestID == "" {
		requestID = strconv.FormatInt(time.Now().UnixNano(), 10)
	}
	if sessionID == "" {
		sessionID = "default"
	}
	path := strings.TrimSpace(r.URL.Path)
	if path == "" {
		path = "/"
	}
	identity := map[string]string{
		"classification_source": strings.TrimSpace(classification.Source),
		"protocol":              strings.TrimSpace(classification.Protocol),
		"provider":              strings.TrimSpace(classification.Provider),
		"model":                 strings.TrimSpace(classification.Model),
		"ingress_mode":          "base_url",
		"target_path":           path,
		"target_query":          strings.TrimSpace(r.URL.RawQuery),
		"request_preview":       previewPayload(body, 512),
	}
	params, _ := json.Marshal(map[string]any{
		"path":       path,
		"query":      r.URL.RawQuery,
		"method":     r.Method,
		"protocol":   classification.Protocol,
		"provider":   classification.Provider,
		"model":      classification.Model,
		"body":       truncateUTF8(string(body), 4096),
		"user_agent": strings.TrimSpace(r.UserAgent()),
	})
	method := "single_entry/" + strings.TrimSpace(classification.Protocol)
	if strings.TrimSpace(classification.Protocol) == "" {
		method = "single_entry/unclassified"
	}
	return &model.ToolCall{
		RequestID: requestID,
		SessionID: sessionID,
		Method:    method,
		ToolName:  "single_entry_proxy",
		Resource:  path,
		Params:    params,
		Arguments: params,
		Received:  time.Now(),
		Channel:   model.ChannelLHTTP,
		Direction: model.DirectionRequest,
		Provider:  strings.TrimSpace(classification.Provider),
		Identity:  identity,
	}
}

func classifySingleEntryRequest(cfg config.Config, r *http.Request, body []byte) singleEntryClassification {
	result := singleEntryClassification{}
	path := strings.ToLower(strings.TrimSpace(r.URL.Path))

	// 1) Explicit hints: headers + well-known path prefixes.
	if p := providerFromExplicitHeader(r.Header); p != "" {
		p = applySingleEntryProviderAlias(cfg.Channels.SingleEntry.ProviderAliases, p)
		if p != "" {
			result.Provider = p
			result.Protocol = protocolFromProvider(p)
			result.Source = "explicit_header"
		}
	}
	if result.Protocol == "" {
		if p := providerFromSignalHeaders(r.Header); p != "" {
			p = applySingleEntryProviderAlias(cfg.Channels.SingleEntry.ProviderAliases, p)
			if p != "" {
				result.Provider = p
				result.Protocol = protocolFromProvider(p)
				result.Source = "explicit_signal_header"
			}
		}
	}
	if result.Protocol == "" {
		switch {
		case strings.Contains(path, "/v1/messages"):
			result.Provider = "claude"
			result.Protocol = "claude_code"
			result.Source = "explicit_path"
		case strings.Contains(path, "/responses"), strings.Contains(path, "/chat/completions"), strings.Contains(path, "/completions"):
			result.Provider = "openai"
			result.Protocol = "openai_compatible"
			result.Source = "explicit_path"
		}
	}

	// 2) Payload shape and model hints.
	model, providerFromPayload, protocolFromPayload := classifySingleEntryPayload(path, body)
	if result.Model == "" {
		result.Model = model
	}
	if result.Protocol == "" && protocolFromPayload != "" {
		result.Protocol = protocolFromPayload
		result.Provider = providerFromPayload
		result.Source = "payload"
	}
	if result.Provider == "" && providerFromPayload != "" {
		result.Provider = providerFromPayload
		if result.Protocol == "" {
			result.Protocol = protocolFromProvider(result.Provider)
		}
		if result.Source == "" {
			result.Source = "payload"
		}
	}

	// 3) Alias fallback.
	if result.Provider == "" && result.Model != "" {
		if p := providerFromModelAlias(cfg.Channels.SingleEntry.ModelAliases, result.Model); p != "" {
			result.Provider = p
			if result.Protocol == "" {
				result.Protocol = protocolFromProvider(p)
			}
			result.Source = "model_alias"
		}
	}
	if result.Provider == "" {
		if p := providerFromAPIKey(apiKeyFromHeader(r.Header)); p != "" {
			p = applySingleEntryProviderAlias(cfg.Channels.SingleEntry.ProviderAliases, p)
			if p != "" {
				result.Provider = p
				if result.Protocol == "" {
					result.Protocol = protocolFromProvider(p)
				}
				result.Source = "api_key_alias"
			}
		}
	}
	if result.Provider == "" && result.Protocol != "" {
		switch result.Protocol {
		case "claude_code":
			result.Provider = "claude"
		case "openai_compatible":
			result.Provider = "openai"
		}
	}
	if result.Protocol == "" && result.Provider != "" {
		result.Protocol = protocolFromProvider(result.Provider)
	}
	result.Provider = strings.TrimSpace(strings.ToLower(result.Provider))
	result.Protocol = strings.TrimSpace(strings.ToLower(result.Protocol))
	result.Model = strings.TrimSpace(strings.ToLower(result.Model))
	result.Source = strings.TrimSpace(result.Source)
	return result
}

func classifySingleEntryPayload(path string, body []byte) (modelName, provider, protocol string) {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return "", "", ""
	}
	var root map[string]any
	if err := json.Unmarshal(trimmed, &root); err != nil {
		return "", "", ""
	}
	modelName = strings.ToLower(strings.TrimSpace(pickMapString(root, "model", "model_name")))
	if p := providerFromModelName(modelName); p != "" {
		provider = p
		protocol = protocolFromProvider(p)
	}
	if protocol == "" {
		if _, ok := root["anthropic_version"]; ok {
			return modelName, "claude", "claude_code"
		}
		if _, ok := root["input"]; ok {
			return modelName, "openai", "openai_compatible"
		}
		if _, ok := root["messages"]; ok {
			if strings.Contains(path, "/v1/messages") {
				return modelName, "claude", "claude_code"
			}
			return modelName, "openai", "openai_compatible"
		}
	}
	return modelName, provider, protocol
}

func resolveSingleEntryUpstream(cfg config.Config, protocol string) (*url.URL, string, error) {
	routes := cfg.Channels.SingleEntry.ProtocolRoutes
	if routes == nil {
		return nil, protocol, errors.New("single-entry protocol routes not configured")
	}
	key := strings.TrimSpace(strings.ToLower(protocol))
	target := strings.TrimSpace(routes[key])
	if target == "" {
		key = "default"
		target = strings.TrimSpace(routes[key])
	}
	if target == "" {
		return nil, key, errors.New("single-entry upstream route is empty")
	}
	parsed, err := url.Parse(target)
	if err != nil || parsed == nil || strings.TrimSpace(parsed.Scheme) == "" || strings.TrimSpace(parsed.Host) == "" {
		return nil, key, errors.New("single-entry upstream route invalid")
	}
	return parsed, key, nil
}

func resolveSingleEntryRequestURL(base *url.URL, reqPath, reqQuery string) *url.URL {
	path := strings.TrimSpace(reqPath)
	if path == "" {
		path = "/"
	}
	b := *base
	basePath := strings.TrimSuffix(strings.TrimSpace(base.Path), "/")
	if basePath == "" {
		b.Path = path
	} else if strings.HasPrefix(path, "/") {
		b.Path = basePath + path
	} else {
		b.Path = basePath + "/" + path
	}
	b.RawQuery = strings.TrimSpace(reqQuery)
	return &b
}

func proxySingleEntryRequest(ctx context.Context, w http.ResponseWriter, in *http.Request, body []byte, upstream *url.URL) error {
	outReq, err := http.NewRequestWithContext(ctx, in.Method, upstream.String(), bytes.NewReader(body))
	if err != nil {
		return err
	}
	outReq.Header = cloneHeader(in.Header)
	outReq.Header.Del("Proxy-Connection")
	outReq.Header.Del("Proxy-Authorization")
	outReq.Header.Del("Connection")
	outReq.Header.Del("Keep-Alive")
	outReq.Header.Del("Transfer-Encoding")
	outReq.Header.Del("Upgrade")
	outReq.ContentLength = int64(len(body))
	outReq.Host = upstream.Host

	client := &http.Client{Timeout: 120 * time.Second}
	resp, err := client.Do(outReq)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	for key, values := range resp.Header {
		switch strings.ToLower(strings.TrimSpace(key)) {
		case "connection", "keep-alive", "proxy-authenticate", "proxy-authorization", "te", "trailers", "transfer-encoding", "upgrade":
			continue
		default:
			for _, value := range values {
				w.Header().Add(key, value)
			}
		}
	}
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
	return nil
}

func applySingleEntryProviderAlias(aliases map[string]string, provider string) string {
	provider = strings.ToLower(strings.TrimSpace(provider))
	if provider == "" {
		return ""
	}
	if aliases != nil {
		if mapped, ok := aliases[provider]; ok {
			if norm := normalizeProviderHint(mapped); norm != "" {
				return norm
			}
		}
	}
	return normalizeProviderHint(provider)
}

func providerFromModelAlias(aliases map[string]string, modelName string) string {
	if len(aliases) == 0 {
		return ""
	}
	model := strings.ToLower(strings.TrimSpace(modelName))
	if model == "" {
		return ""
	}
	if mapped, ok := aliases[model]; ok {
		return normalizeProviderHint(mapped)
	}
	longest := ""
	provider := ""
	for alias, target := range aliases {
		key := strings.ToLower(strings.TrimSpace(alias))
		if key == "" {
			continue
		}
		if strings.HasPrefix(model, key) && len(key) > len(longest) {
			norm := normalizeProviderHint(target)
			if norm == "" {
				continue
			}
			longest = key
			provider = norm
		}
	}
	return provider
}

func protocolFromProvider(provider string) string {
	switch strings.ToLower(strings.TrimSpace(provider)) {
	case "claude":
		return "claude_code"
	case "openai", "openrouter", "google", "deepseek", "qwen", "xai", "cohere":
		return "openai_compatible"
	default:
		return ""
	}
}

func providerFromModelName(modelName string) string {
	model := strings.ToLower(strings.TrimSpace(modelName))
	switch {
	case model == "":
		return ""
	case strings.HasPrefix(model, "claude"):
		return "claude"
	case strings.HasPrefix(model, "gpt"),
		strings.HasPrefix(model, "o1"),
		strings.HasPrefix(model, "o3"),
		strings.HasPrefix(model, "o4"),
		strings.HasPrefix(model, "text-embedding"),
		strings.HasPrefix(model, "omni"),
		strings.HasPrefix(model, "codex"):
		return "openai"
	case strings.HasPrefix(model, "gemini"):
		return "google"
	case strings.HasPrefix(model, "deepseek"):
		return "deepseek"
	case strings.HasPrefix(model, "qwen"):
		return "qwen"
	case strings.HasPrefix(model, "grok"):
		return "xai"
	default:
		return ""
	}
}

func evaluateChannelCall(
	ctx context.Context,
	state *runtimeState,
	ss *session.Store,
	metric *metrics.Engine,
	auditLogger *audit.Logger,
	approvals approval.RuntimeStore,
	costEngine *cost.Engine,
	semanticEngine *semantic.Engine,
	adapterRegistry *channel.Registry,
	approvalCache *approval.Cache,
	repoRoot string,
	terminateChild func(),
	call *model.ToolCall,
	payload []byte,
	channelStatus *channelStatusTracker,
) (model.Decision, string, error) {
	if call == nil {
		return model.Deny, "SEC-ENGINE-000", errors.New("nil tool call")
	}

	cfg, pe := state.Snapshot()
	if subject, identity := state.EnterpriseIdentity(); subject != "" || len(identity) > 0 {
		if strings.TrimSpace(call.Subject) == "" {
			call.Subject = subject
		}
		if len(identity) > 0 {
			if call.Identity == nil {
				call.Identity = make(map[string]string, len(identity))
			}
			for k, v := range identity {
				key := strings.TrimSpace(k)
				if key == "" {
					continue
				}
				if strings.TrimSpace(call.Identity[key]) == "" {
					call.Identity[key] = strings.TrimSpace(v)
				}
			}
		}
	}
	ensureRepoIdentity(call, repoRoot)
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
		channelStatus.MarkEvent(call.Channel, time.Now())
		channelStatus.ClearLastError(call.Channel)
		metric.ObserveChannelDenied(call.Channel)
		if auditLogger != nil {
			auditLogger.Log(auditEventFromCall(cfg, call, model.Deny, reason, latency))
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
			auditLogger.Log(auditEventFromCall(cfg, call, model.Allow, reason, latency))
		}
		channelStatus.MarkEvent(call.Channel, time.Now())
		channelStatus.ClearLastError(call.Channel)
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
						auditLogger.Log(auditEventFromCall(cfg, call, model.Deny, "PREFLIGHT_CIRCUIT_ESCALATED", 0))
					}
					if timeoutState.Escalated {
						d, rs := logDeny("PREFLIGHT_TIMEOUT_FAIL_CLOSED", 0)
						return d, rs, nil
					}
					if auditLogger != nil {
						auditLogger.Log(auditEventFromCall(cfg, call, model.Allow, "PREFLIGHT_TIMEOUT_FAIL_OPEN", 0))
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
		channelStatus.SetLastError(call.Channel, evalErr.Error())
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
			auditLogger.Log(auditEventFromCall(cfg, call, decision, "OBSERVE:"+reason, latency))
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
			notifyApprovalWebhook(cfg, pending, call)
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
	approvals approval.RuntimeStore,
	costEngine *cost.Engine,
	semanticEngine *semantic.Engine,
	adapterRegistry *channel.Registry,
	approvalCache *approval.Cache,
	repoRoot string,
	terminateChild func(),
	channelStatus *channelStatusTracker,
) error {
	if caManager == nil {
		return errors.New("mitm requires ca manager")
	}
	if host == "" {
		return errors.New("mitm requires non-empty host")
	}
	if maxBodyBytes <= 0 {
		maxBodyBytes = defaultMITMMaxBodyBytes
	}
	if port == "" {
		port = "443"
	}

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
	defer clientTLS.Close()

	return mitmTLSRequestLoop(
		ctx,
		clientTLS,
		host,
		port,
		"explicit_proxy",
		insecureSkipVerify,
		maxBodyBytes,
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
		channelStatus,
	)
}

func mitmTLSRequestMethod(ingressMode string) string {
	if ingressMode == "transparent_interception" {
		return "https/transparent_request"
	}
	return "https/mitm_request"
}

func mitmTLSResponseMethod(ingressMode string) string {
	if ingressMode == "transparent_interception" {
		return "https/transparent_response"
	}
	return "https/mitm_response"
}

func mitmTLSAllowReason(ingressMode string) string {
	if ingressMode == "transparent_interception" {
		return "C_HTTPS_TRANSPARENT_ALLOW"
	}
	return "C_HTTPS_MITM_ALLOW"
}

func mitmTLSRequestLoop(
	ctx context.Context,
	clientTLS *tls.Conn,
	host, port string,
	ingressMode string,
	insecureSkipVerify bool,
	maxBodyBytes int64,
	obfuscationEngine *obfuscator.Engine,
	state *runtimeState,
	ss *session.Store,
	metric *metrics.Engine,
	auditLogger *audit.Logger,
	approvals approval.RuntimeStore,
	costEngine *cost.Engine,
	semanticEngine *semantic.Engine,
	adapterRegistry *channel.Registry,
	approvalCache *approval.Cache,
	repoRoot string,
	terminateChild func(),
	channelStatus *channelStatusTracker,
) error {
	if clientTLS == nil {
		return errors.New("client tls connection is required")
	}
	if host == "" {
		return errors.New("mitm loop requires non-empty host")
	}
	if maxBodyBytes <= 0 {
		maxBodyBytes = defaultMITMMaxBodyBytes
	}
	if port == "" {
		port = "443"
	}
	targetAddr := net.JoinHostPort(host, port)
	clientReader := bufio.NewReader(clientTLS)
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
		sessionID := sessionIDFromHeaders(req.Header, host, clientTLS.RemoteAddr().String())
		if hint := strings.TrimSpace(sessionHintFromPayload(reqBody)); hint != "" {
			sessionID = stableSessionID("https", host, hint)
		}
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
			Method:    mitmTLSRequestMethod(ingressMode),
			ToolName:  "https_request",
			Resource:  host + req.URL.Path,
			Params:    callPayload,
			Arguments: callPayload,
			Received:  time.Now(),
			Channel:   model.ChannelCHTTPS,
			Direction: model.DirectionRequest,
		}
		call.Identity = map[string]string{
			"connect_target":  targetAddr,
			"connect_host":    host,
			"connect_port":    port,
			"ingress_mode":    ingressMode,
			"target_host":     host,
			"target_path":     req.URL.Path,
			"target_query":    req.URL.RawQuery,
			"request_preview": previewPayload(reqBody, 512),
		}
		attachProviderAndAPIKey(call, req.Header, host)
		credential, credErr := enforceIngressCredentialAdmission(state, call, req.Header, call.Provider)
		if credErr != nil {
			reason := "INGRESS_CREDENTIAL_DENIED:" + strings.TrimSpace(credErr.Error())
			metric.ObserveChannelCall(model.ChannelCHTTPS)
			metric.ObserveChannelDenied(model.ChannelCHTTPS)
			if auditLogger != nil {
				auditLogger.Log(auditEventFromCall(state.Config(), call, model.Deny, reason, 0))
			}
			_ = writeMITMJSONResponse(clientTLS, http.StatusForbidden, "indie blocked request: "+reason)
			if req.Close {
				return nil
			}
			continue
		}
		if boundSelection, ok, err := resolveCredentialBoundUpstream(state.Config(), credential); err == nil && ok {
			call.Identity["upstream_profile_id"] = strings.TrimSpace(boundSelection.ProfileID)
			call.Identity["route_source"] = strings.TrimSpace(boundSelection.Source)
			call.Identity["route_id"] = strings.TrimSpace(boundSelection.RouteID)
		}
		modelName, _, _ := classifySingleEntryPayload(req.URL.Path, reqBody)
		call.Identity["original_target_host"] = host
		call.Identity["original_target_port"] = port
		call.Identity["original_target_path"] = req.URL.Path
		call.Identity["original_target_query"] = req.URL.RawQuery
		if strings.TrimSpace(modelName) != "" {
			call.Identity["model"] = strings.TrimSpace(modelName)
		}
		upstreamTarget, routeErr := resolveMITMUpstreamTargetWithCredential(state.Config(), credential, host, port, call.APIKey, modelName, req.URL.Path, req.URL.RawQuery)
		if routeErr != nil {
			reason := "UPSTREAM_GOVERNANCE_ROUTE_NOT_FOUND:" + strings.TrimSpace(routeErr.Error())
			metric.ObserveChannelCall(model.ChannelCHTTPS)
			metric.ObserveChannelDenied(model.ChannelCHTTPS)
			if auditLogger != nil {
				auditLogger.Log(auditEventFromCall(state.Config(), call, model.Deny, reason, 0))
			}
			_ = writeMITMJSONResponse(clientTLS, http.StatusForbidden, "indie blocked request: "+reason)
			if req.Close {
				return nil
			}
			continue
		}
		call.Identity["target_host"] = strings.TrimSpace(upstreamTarget.URL.Hostname())
		call.Identity["target_path"] = strings.TrimSpace(upstreamTarget.URL.Path)
		call.Identity["target_query"] = strings.TrimSpace(upstreamTarget.URL.RawQuery)
		call.Identity["target_url"] = strings.TrimSpace(upstreamTarget.URL.String())
		call.Identity["route_source"] = strings.TrimSpace(upstreamTarget.Source)
		if strings.TrimSpace(upstreamTarget.ProfileID) != "" {
			call.Identity["upstream_profile_id"] = strings.TrimSpace(upstreamTarget.ProfileID)
		}
		if strings.TrimSpace(upstreamTarget.RouteID) != "" {
			call.Identity["route_id"] = strings.TrimSpace(upstreamTarget.RouteID)
		}
		if strings.TrimSpace(upstreamTarget.Provider) != "" {
			call.Provider = strings.TrimSpace(upstreamTarget.Provider)
			call.Identity["provider"] = call.Provider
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
			channelStatus,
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

		dialer := &net.Dialer{Timeout: 30 * time.Second}
		upstreamTLS, err := tls.DialWithDialer(dialer, "tcp", upstreamTarget.Addr, &tls.Config{
			ServerName:         upstreamTarget.ServerName,
			InsecureSkipVerify: insecureSkipVerify,
			MinVersion:         tls.VersionTLS12,
		})
		if err != nil {
			_ = writeMITMJSONResponse(clientTLS, http.StatusBadGateway, "UPSTREAM_CONNECT_ERROR")
			if req.Close {
				return nil
			}
			continue
		}
		upstreamReader := bufio.NewReader(upstreamTLS)

		outReq := req.Clone(ctx)
		outReq.URL = upstreamTarget.URL
		outReq.RequestURI = ""
		outReq.Host = upstreamTarget.URL.Host
		outReq.Close = true
		outReq.Header = cloneHeader(req.Header)
		outReq.Header.Del("Proxy-Connection")
		outReq.Header.Del("Proxy-Authorization")
		outReq.Header.Del("Connection")
		outReq.Header.Del("Accept-Encoding")
		outReq.Header.Set("Connection", "close")
		outReq.Body = io.NopCloser(bytes.NewReader(maskedPayload))
		outReq.ContentLength = int64(len(maskedPayload))
		if len(maskedPayload) == 0 {
			outReq.Header.Del("Content-Length")
		} else {
			outReq.Header.Set("Content-Length", strconv.Itoa(len(maskedPayload)))
		}
		if err := outReq.Write(upstreamTLS); err != nil {
			_ = upstreamTLS.Close()
			return err
		}

		resp, err := http.ReadResponse(upstreamReader, outReq)
		if err != nil {
			_ = upstreamTLS.Close()
			return err
		}
		respBody, err := readHTTPBody(resp.Body, maxBodyBytes)
		_ = upstreamTLS.Close()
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
		resp.Header.Del("Connection")
		resp.TransferEncoding = nil
		resp.Close = req.Close
		resp.Body = io.NopCloser(bytes.NewReader(unmaskedPayload))
		resp.ContentLength = int64(len(unmaskedPayload))
		if len(unmaskedPayload) > 0 {
			resp.Header.Set("Content-Length", strconv.Itoa(len(unmaskedPayload)))
		}
		if req.Close {
			resp.Header.Set("Connection", "close")
		}
		if err := resp.Write(clientTLS); err != nil {
			return err
		}

		if auditLogger != nil {
			cfg := state.Config()
			respCall := &model.ToolCall{
				RequestID: requestID,
				SessionID: sessionID,
				Method:    mitmTLSResponseMethod(ingressMode),
				ToolName:  "https_response",
				Resource:  host + req.URL.Path,
				Received:  time.Now(),
				Channel:   model.ChannelCHTTPS,
				Direction: model.DirectionResponse,
				Subject:   call.Subject,
				Provider:  call.Provider,
				APIKey:    call.APIKey,
				Identity:  cloneIdentity(call.Identity),
			}
			if respCall.Identity == nil {
				respCall.Identity = make(map[string]string, 1)
			}
			respCall.Identity["response_preview"] = previewPayload(unmaskedPayload, 512)
			event := auditEventFromCall(cfg, respCall, model.Allow, mitmTLSAllowReason(ingressMode), 0)
			event.MaskStatus = maskStatus
			event.UnmaskStatus = unmaskStatus
			event.MappingRefs = mappingRefs
			auditLogger.Log(event)
		}
		if req.Close {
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

func sessionIDFromHeaders(h http.Header, hostHint, remoteHint string) string {
	for _, key := range []string{"X-Session-ID", "X-Session"} {
		v := strings.TrimSpace(h.Get(key))
		if v != "" {
			return v
		}
	}
	userAgent := strings.TrimSpace(h.Get("User-Agent"))
	remoteKey := normalizeClientAddr(remoteHint)
	if remoteKey != "" || userAgent != "" || strings.TrimSpace(hostHint) != "" {
		return stableSessionID("https", remoteKey, hostHint, userAgent)
	}
	return stableSessionID("https", hostHint, strconv.FormatInt(time.Now().UnixNano(), 10))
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

func previewPayload(body []byte, max int) string {
	if len(body) == 0 {
		return ""
	}
	text := string(body)
	text = strings.ReplaceAll(text, "\r", " ")
	text = strings.ReplaceAll(text, "\n", " ")
	text = strings.TrimSpace(text)
	if text == "" {
		return ""
	}
	// Redact token-like strings in preview output.
	text = mitmSecretTokenPattern.ReplaceAllString(text, "[REDACTED]")
	return truncateUTF8(text, max)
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

func sessionIDFromHTTP(r *http.Request, hostHint string) string {
	return sessionIDFromHTTPWithHints(r, hostHint)
}

func sessionIDFromHTTPWithHints(r *http.Request, hostHint string, extraHints ...string) string {
	for _, key := range []string{"X-Session-ID", "X-Session"} {
		v := strings.TrimSpace(r.Header.Get(key))
		if v != "" {
			return v
		}
	}
	parts := make([]string, 0, len(extraHints)+3)
	for _, hint := range extraHints {
		if v := strings.TrimSpace(hint); v != "" {
			parts = append(parts, v)
		}
	}
	if remote := normalizeClientAddr(strings.TrimSpace(r.RemoteAddr)); remote != "" {
		parts = append(parts, remote)
	}
	if host := strings.TrimSpace(hostHint); host != "" {
		parts = append(parts, host)
	}
	if userAgent := strings.TrimSpace(r.UserAgent()); userAgent != "" {
		parts = append(parts, userAgent)
	}
	if len(parts) > 0 {
		return stableSessionID("http", parts...)
	}
	return stableSessionID("http", strconv.FormatInt(time.Now().UnixNano(), 10))
}

func stableSessionID(prefix string, parts ...string) string {
	buf := make([]string, 0, len(parts))
	for _, p := range parts {
		v := strings.TrimSpace(p)
		if v == "" {
			continue
		}
		buf = append(buf, v)
	}
	if len(buf) == 0 {
		buf = append(buf, strconv.FormatInt(time.Now().UnixNano(), 10))
	}
	sum := sha256.Sum256([]byte(strings.Join(buf, "|")))
	return prefix + "-" + hex.EncodeToString(sum[:6])
}

func normalizeClientAddr(remote string) string {
	remote = strings.TrimSpace(remote)
	if remote == "" {
		return ""
	}
	if host, _, err := net.SplitHostPort(remote); err == nil {
		return strings.TrimSpace(host)
	}
	if strings.HasPrefix(remote, "[") && strings.Contains(remote, "]") {
		if idx := strings.Index(remote, "]"); idx > 1 {
			return strings.TrimSpace(remote[1:idx])
		}
	}
	if strings.Count(remote, ":") == 1 {
		if host, _, ok := strings.Cut(remote, ":"); ok {
			return strings.TrimSpace(host)
		}
	}
	return remote
}

func sessionHintFromPayload(body []byte) string {
	root, ok := parseJSONHintRoot(body)
	if !ok {
		return ""
	}
	keys := map[string]struct{}{
		"session_id":           {},
		"sessionid":            {},
		"conversation_id":      {},
		"conversationid":       {},
		"thread_id":            {},
		"threadid":             {},
		"previous_response_id": {},
		"previousresponseid":   {},
		"parent_response_id":   {},
		"parentresponseid":     {},
		"run_id":               {},
		"runid":                {},
	}
	return findSessionHintAny(root, keys, 0)
}

func repoIdentityHintFromSingleEntryRequest(r *http.Request, body []byte) (string, string) {
	if key, value := repoIdentityHintFromHeaders(r.Header); key != "" && strings.TrimSpace(value) != "" {
		return key, strings.TrimSpace(value)
	}
	return repoIdentityHintFromPayload(body)
}

func rewriteSingleEntryRepoHintPath(r *http.Request) string {
	if r == nil || r.URL == nil {
		return ""
	}
	rawPath := strings.TrimSpace(r.URL.Path)
	if !strings.HasPrefix(rawPath, singleEntryRepoPathPrefix) {
		return ""
	}
	rest := strings.TrimPrefix(rawPath, singleEntryRepoPathPrefix)
	encoded, suffix, ok := strings.Cut(rest, "/")
	if !ok || strings.TrimSpace(encoded) == "" {
		return ""
	}
	decoded, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(encoded))
	if err != nil {
		return ""
	}
	repoPath := strings.TrimSpace(string(decoded))
	if repoPath == "" {
		return ""
	}
	rewritten := "/" + strings.TrimLeft(suffix, "/")
	if rewritten == "/" {
		return ""
	}
	r.URL.Path = rewritten
	r.URL.RawPath = rewritten
	return repoPath
}

func repoIdentityHintFromHeaders(header http.Header) (string, string) {
	for _, item := range []struct {
		header string
		key    string
	}{
		{header: "X-Repo-Path", key: "repo_path"},
		{header: "X-Repo-Root", key: "repo_root"},
		{header: "X-Workspace-Root", key: "repo_root"},
		{header: "X-Repo-Remote", key: "repo_remote"},
	} {
		if value := strings.TrimSpace(header.Get(item.header)); value != "" {
			return item.key, value
		}
	}
	return "", ""
}

func repoIdentityHintFromPayload(body []byte) (string, string) {
	root, ok := parseJSONHintRoot(body)
	if !ok {
		return "", ""
	}
	keys := map[string]string{
		"repo_path":      "repo_path",
		"repopath":       "repo_path",
		"repo_root":      "repo_root",
		"reporoot":       "repo_root",
		"workspace_root": "repo_root",
		"workspaceroot":  "repo_root",
		"cwd":            "repo_root",
		"repo_remote":    "repo_remote",
		"reporemote":     "repo_remote",
	}
	return findIdentityHintAny(root, keys, 0)
}

func parseJSONHintRoot(body []byte) (any, bool) {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 || (trimmed[0] != '{' && trimmed[0] != '[') {
		return nil, false
	}
	var root any
	if err := json.Unmarshal(trimmed, &root); err != nil {
		return nil, false
	}
	return root, true
}

func findSessionHintAny(v any, keys map[string]struct{}, depth int) string {
	if depth > 8 {
		return ""
	}
	switch x := v.(type) {
	case map[string]any:
		for k, val := range x {
			lk := strings.ToLower(strings.TrimSpace(strings.ReplaceAll(k, "-", "")))
			lk = strings.ReplaceAll(lk, "_", "")
			if _, ok := keys[lk]; ok {
				if s := strings.TrimSpace(fmt.Sprint(val)); s != "" && s != "<nil>" {
					return s
				}
			}
		}
		for _, val := range x {
			if s := findSessionHintAny(val, keys, depth+1); s != "" {
				return s
			}
		}
	case []any:
		for _, val := range x {
			if s := findSessionHintAny(val, keys, depth+1); s != "" {
				return s
			}
		}
	}
	return ""
}

func findIdentityHintAny(v any, keys map[string]string, depth int) (string, string) {
	if depth > 8 {
		return "", ""
	}
	switch x := v.(type) {
	case map[string]any:
		for k, val := range x {
			lk := strings.ToLower(strings.TrimSpace(strings.ReplaceAll(k, "-", "")))
			lk = strings.ReplaceAll(lk, "_", "")
			if key, ok := keys[lk]; ok {
				if s := strings.TrimSpace(fmt.Sprint(val)); s != "" && s != "<nil>" {
					return key, s
				}
			}
		}
		for _, val := range x {
			if key, s := findIdentityHintAny(val, keys, depth+1); key != "" && s != "" {
				return key, s
			}
		}
	case []any:
		for _, val := range x {
			if key, s := findIdentityHintAny(val, keys, depth+1); key != "" && s != "" {
				return key, s
			}
		}
	}
	return "", ""
}

func sessionIDFromSingleEntryRequest(r *http.Request, body []byte, hostHint, repoHint string) string {
	for _, key := range []string{"X-Session-ID", "X-Session"} {
		v := strings.TrimSpace(r.Header.Get(key))
		if v != "" {
			return v
		}
	}
	if hint := strings.TrimSpace(sessionHintFromPayload(body)); hint != "" {
		return stableSessionID("http", hostHint, hint)
	}
	return sessionIDFromHTTPWithHints(r, hostHint, repoHint)
}

func attachProviderAndAPIKey(call *model.ToolCall, header http.Header, hostHint string) {
	if call == nil {
		return
	}
	provider, key := providerAndAPIKey(header, hostHint)
	if provider != "" {
		call.Provider = provider
	}
	if key != "" {
		call.APIKey = key
	}
}

func providerAndAPIKey(header http.Header, hostHint string) (provider string, key string) {
	key = apiKeyFromHeader(header)
	provider = providerFromExplicitHeader(header)
	if provider == "" {
		provider = providerFromHost(hostHint)
	}

	if provider == "" {
		provider = providerFromSignalHeaders(header)
	}

	if provider == "" {
		provider = providerFromAPIKey(key)
	}
	return strings.TrimSpace(strings.ToLower(provider)), strings.TrimSpace(key)
}

func providerFromExplicitHeader(header http.Header) string {
	for _, k := range []string{
		"X-Provider",
		"X-LLM-Provider",
		"X-Model-Provider",
		"X-AI-Provider",
	} {
		if v := normalizeProviderHint(header.Get(k)); v != "" {
			return v
		}
	}
	return ""
}

func providerFromSignalHeaders(header http.Header) string {
	switch {
	case strings.TrimSpace(header.Get("Anthropic-Version")) != "",
		strings.TrimSpace(header.Get("X-Anthropic-Version")) != "",
		strings.TrimSpace(header.Get("Anthropic-Beta")) != "":
		return "claude"
	case strings.TrimSpace(header.Get("OpenAI-Organization")) != "",
		strings.TrimSpace(header.Get("X-OpenAI-Client-User-Agent")) != "":
		return "openai"
	default:
		return ""
	}
}

func providerFromAPIKey(key string) string {
	lower := strings.ToLower(strings.TrimSpace(key))
	switch {
	case strings.HasPrefix(lower, "sk-ant-"):
		return "claude"
	case strings.HasPrefix(lower, "sk-or-"):
		return "openrouter"
	case strings.HasPrefix(lower, "sk-"):
		return "openai"
	default:
		return ""
	}
}

func normalizeProviderHint(raw string) string {
	p := strings.ToLower(strings.TrimSpace(raw))
	switch p {
	case "":
		return ""
	case "anthropic", "claude", "claude_code":
		return "claude"
	case "openai", "openai_compatible", "codex":
		return "openai"
	case "openrouter":
		return "openrouter"
	case "google", "gemini":
		return "google"
	case "deepseek":
		return "deepseek"
	case "xai", "grok":
		return "xai"
	case "cohere":
		return "cohere"
	case "qwen", "dashscope":
		return "qwen"
	default:
		return p
	}
}

func apiKeyFromHeader(header http.Header) string {
	for _, k := range []string{
		"X-API-Key",
		"Api-Key",
		"Authorization",
		"Proxy-Authorization",
		"Anthropic-Api-Key",
		"X-Anthropic-Api-Key",
		"OpenAI-Api-Key",
	} {
		v := strings.TrimSpace(header.Get(k))
		if v == "" {
			continue
		}
		if strings.EqualFold(k, "Authorization") || strings.EqualFold(k, "Proxy-Authorization") {
			lv := strings.ToLower(v)
			if strings.HasPrefix(lv, "bearer ") {
				return strings.TrimSpace(v[len("Bearer "):])
			}
			return v
		}
		return v
	}
	return ""
}

func providerFromHost(host string) string {
	host = strings.ToLower(strings.TrimSpace(host))
	host = strings.TrimSuffix(host, ".")
	if host == "" {
		return ""
	}
	switch {
	case strings.Contains(host, "anthropic.com"):
		return "claude"
	case strings.Contains(host, "openai.com"), strings.Contains(host, "openai.azure.com"), strings.Contains(host, "azure.com/openai"):
		return "openai"
	case strings.Contains(host, "openrouter.ai"):
		return "openrouter"
	case strings.Contains(host, "googleapis.com"), strings.Contains(host, "generativelanguage"), strings.Contains(host, "gemini"):
		return "google"
	case strings.Contains(host, "deepseek.com"):
		return "deepseek"
	case strings.Contains(host, "x.ai"):
		return "xai"
	case strings.Contains(host, "groq.com"):
		return "groq"
	case strings.Contains(host, "cohere.ai"):
		return "cohere"
	case strings.Contains(host, "dashscope"), strings.Contains(host, "qwen"):
		return "qwen"
	default:
		return ""
	}
}

func headerKeys(header http.Header) []string {
	if len(header) == 0 {
		return nil
	}
	keys := make([]string, 0, len(header))
	for k := range header {
		key := strings.TrimSpace(k)
		if key == "" {
			continue
		}
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func cloneIdentity(src map[string]string) map[string]string {
	if len(src) == 0 {
		return nil
	}
	out := make(map[string]string, len(src))
	for k, v := range src {
		key := strings.TrimSpace(k)
		if key == "" {
			continue
		}
		out[key] = strings.TrimSpace(v)
	}
	return out
}

func writeChannelJSON(w http.ResponseWriter, code int, body map[string]any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(body)
}

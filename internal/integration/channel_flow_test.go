package integration

import (
	"bufio"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type channelConfigOptions struct {
	mode            string
	policyPath      string
	pricingPath     string
	auditPath       string
	approvalTimeout int

	lhttpEnabled bool
	lhttpListen  string
	lhttpFail    string

	chttpsEnabled            bool
	chttpsListen             string
	chttpsFail               string
	chttpsMITM               bool
	chttpsInsecureSkipVerify bool
	allowlist                []string
	caCertPath               string
	caKeyPath                string
	leafTTL                  int

	singleEntryEnabled         bool
	singleEntryMaxBodyBytes    int64
	singleEntryOpenAIUpstream  string
	singleEntryClaudeUpstream  string
	singleEntryDefaultUpstream string

	hostGuardEnabled bool
	hostGuardListen  string

	costEnabled   bool
	costBudgetUSD float64
}

func TestLIPCEndToEndFlow(t *testing.T) {
	root := repoRoot(t)
	cfg := buildChannelConfigYAML(channelConfigOptions{
		mode:            "strict",
		policyPath:      filepath.Join(root, "policy.default.yaml"),
		pricingPath:     filepath.Join(root, "pricing.json"),
		auditPath:       filepath.Join(t.TempDir(), "lipc-audit.db"),
		approvalTimeout: 1,
	})
	proc := startSidecar(t, cfg)
	defer proc.Close(t)

	resp := proc.callTool(t, "lipc-allow-1", "lipc-s1", "read_file", map[string]any{"path": "./README.md"})
	if msg := rpcErrorMessage(resp); msg != "" {
		t.Fatalf("expected L-IPC pass-through allow, got error: %s", msg)
	}
}

func TestLHTTPEndToEndInterceptionFlow(t *testing.T) {
	root := repoRoot(t)
	lhttpAddr := reserveLocalAddr(t)
	tmp := t.TempDir()

	cfg := buildChannelConfigYAML(channelConfigOptions{
		mode:            "strict",
		policyPath:      filepath.Join(root, "policy.default.yaml"),
		pricingPath:     filepath.Join(root, "pricing.json"),
		auditPath:       filepath.Join(tmp, "lhttp-audit.db"),
		approvalTimeout: 1,
		lhttpEnabled:    true,
		lhttpListen:     lhttpAddr,
	})
	proc := startSidecar(t, cfg)
	defer proc.Close(t)

	waitHTTPReady(t, "http://"+lhttpAddr+"/healthz")

	allowStatus, allowResp := postJSON(t, "http://"+lhttpAddr+"/v1/tools/call", map[string]any{
		"request_id": "lhttp-allow-1",
		"session_id": "lhttp-s1",
		"tool_name":  "read_file",
		"method":     "tools/call",
		"arguments":  map[string]any{"path": "./README.md"},
	})
	if allowStatus != http.StatusOK {
		t.Fatalf("expected allow status 200, got %d: %+v", allowStatus, allowResp)
	}
	if got := strings.ToUpper(fmt.Sprint(allowResp["decision"])); got != "ALLOW" {
		t.Fatalf("expected ALLOW decision, got %s", got)
	}
	if got := fmt.Sprint(allowResp["channel"]); got != "L-HTTP" {
		t.Fatalf("expected L-HTTP channel, got %s", got)
	}

	denyStatus, denyResp := postJSON(t, "http://"+lhttpAddr+"/v1/tools/call", map[string]any{
		"request_id": "lhttp-deny-1",
		"session_id": "lhttp-s1",
		"tool_name":  "shell_exec",
		"method":     "tools/call",
		"arguments":  map[string]any{"cmd": "rm -rf /tmp/indie-lhttp-test"},
	})
	if denyStatus != http.StatusForbidden {
		t.Fatalf("expected deny status 403, got %d: %+v", denyStatus, denyResp)
	}
	if got := strings.ToUpper(fmt.Sprint(denyResp["decision"])); got != "DENY" {
		t.Fatalf("expected DENY decision, got %s", got)
	}
	reason := fmt.Sprint(denyResp["reason"])
	if !strings.Contains(reason, "SEC-P0-RM-RF") && !strings.Contains(reason, "SEC-001") {
		t.Fatalf("expected deny reason to contain SEC-P0-RM-RF or SEC-001, got %s", reason)
	}
}

func TestSingleEntryOpenAIRouting(t *testing.T) {
	root := repoRoot(t)
	lhttpAddr := reserveLocalAddr(t)
	tmp := t.TempDir()

	var seen atomic.Int64
	var seenPath atomic.Value
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen.Add(1)
		seenPath.Store(r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"provider":"openai"}`))
	}))
	defer upstream.Close()

	cfg := buildChannelConfigYAML(channelConfigOptions{
		mode:                      "strict",
		policyPath:                filepath.Join(root, "policy.default.yaml"),
		pricingPath:               filepath.Join(root, "pricing.json"),
		auditPath:                 filepath.Join(tmp, "single-entry-openai-audit.db"),
		approvalTimeout:           1,
		lhttpEnabled:              true,
		lhttpListen:               lhttpAddr,
		singleEntryEnabled:        true,
		singleEntryOpenAIUpstream: upstream.URL,
	})
	proc := startSidecar(t, cfg)
	defer proc.Close(t)

	waitHTTPReady(t, "http://"+lhttpAddr+"/healthz")
	status, body := postRawJSON(t, "http://"+lhttpAddr+"/v1/responses", `{"model":"gpt-5.3-codex","input":"hello"}`)
	if status != http.StatusOK {
		t.Fatalf("expected 200 from upstream, got %d body=%s", status, body)
	}
	if seen.Load() != 1 {
		t.Fatalf("expected one upstream hit, got %d", seen.Load())
	}
	if gotPath, _ := seenPath.Load().(string); gotPath != "/v1/responses" {
		t.Fatalf("expected forwarded path /v1/responses, got %q", gotPath)
	}
}

func TestSingleEntryClaudeRouting(t *testing.T) {
	root := repoRoot(t)
	lhttpAddr := reserveLocalAddr(t)
	tmp := t.TempDir()

	var seen atomic.Int64
	var seenPath atomic.Value
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen.Add(1)
		seenPath.Store(r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"provider":"claude"}`))
	}))
	defer upstream.Close()

	cfg := buildChannelConfigYAML(channelConfigOptions{
		mode:                      "strict",
		policyPath:                filepath.Join(root, "policy.default.yaml"),
		pricingPath:               filepath.Join(root, "pricing.json"),
		auditPath:                 filepath.Join(tmp, "single-entry-claude-audit.db"),
		approvalTimeout:           1,
		lhttpEnabled:              true,
		lhttpListen:               lhttpAddr,
		singleEntryEnabled:        true,
		singleEntryClaudeUpstream: upstream.URL,
	})
	proc := startSidecar(t, cfg)
	defer proc.Close(t)

	waitHTTPReady(t, "http://"+lhttpAddr+"/healthz")
	headers := map[string]string{"Anthropic-Version": "2023-06-01"}
	status, body := postRawJSONWithHeaders(t, "http://"+lhttpAddr+"/v1/messages", `{"model":"claude-4.6","messages":[{"role":"user","content":"hi"}],"max_tokens":64}`, headers)
	if status != http.StatusOK {
		t.Fatalf("expected 200 from claude upstream, got %d body=%s", status, body)
	}
	if seen.Load() != 1 {
		t.Fatalf("expected one upstream hit, got %d", seen.Load())
	}
	if gotPath, _ := seenPath.Load().(string); gotPath != "/v1/messages" {
		t.Fatalf("expected forwarded path /v1/messages, got %q", gotPath)
	}
}

func TestSingleEntryBodyTooLargeReturns413(t *testing.T) {
	root := repoRoot(t)
	lhttpAddr := reserveLocalAddr(t)
	tmp := t.TempDir()

	var seen atomic.Int64
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer upstream.Close()

	cfg := buildChannelConfigYAML(channelConfigOptions{
		mode:                      "strict",
		policyPath:                filepath.Join(root, "policy.default.yaml"),
		pricingPath:               filepath.Join(root, "pricing.json"),
		auditPath:                 filepath.Join(tmp, "single-entry-too-large-audit.db"),
		approvalTimeout:           1,
		lhttpEnabled:              true,
		lhttpListen:               lhttpAddr,
		singleEntryEnabled:        true,
		singleEntryMaxBodyBytes:   256,
		singleEntryOpenAIUpstream: upstream.URL,
	})
	proc := startSidecar(t, cfg)
	defer proc.Close(t)

	waitHTTPReady(t, "http://"+lhttpAddr+"/healthz")
	largeInput := strings.Repeat("x", 2048)
	status, body := postRawJSON(t, "http://"+lhttpAddr+"/v1/responses", fmt.Sprintf(`{"model":"gpt-5.3-codex","input":%q}`, largeInput))
	if status != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413 for oversized single-entry request, got %d body=%s", status, body)
	}
	if !strings.Contains(body, "SINGLE_ENTRY_REQUEST_BODY_TOO_LARGE") {
		t.Fatalf("expected SINGLE_ENTRY_REQUEST_BODY_TOO_LARGE reason, got %s", body)
	}
	if seen.Load() != 0 {
		t.Fatalf("expected upstream not to be called for oversized body, got %d", seen.Load())
	}
}

func TestSingleEntryGovernanceCostBlockBeforeUpstream(t *testing.T) {
	root := repoRoot(t)
	lhttpAddr := reserveLocalAddr(t)
	tmp := t.TempDir()

	var seen atomic.Int64
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer upstream.Close()

	cfg := buildChannelConfigYAML(channelConfigOptions{
		mode:                      "strict",
		policyPath:                filepath.Join(root, "policy.default.yaml"),
		pricingPath:               filepath.Join(root, "pricing.json"),
		auditPath:                 filepath.Join(tmp, "single-entry-governance-audit.db"),
		approvalTimeout:           1,
		lhttpEnabled:              true,
		lhttpListen:               lhttpAddr,
		singleEntryEnabled:        true,
		singleEntryOpenAIUpstream: upstream.URL,
		costEnabled:               true,
		costBudgetUSD:             0.000001,
	})
	proc := startSidecar(t, cfg)
	defer proc.Close(t)

	waitHTTPReady(t, "http://"+lhttpAddr+"/healthz")
	status, body := postRawJSON(t, "http://"+lhttpAddr+"/v1/responses", `{"model":"gpt-5.3-codex","input":"budget test payload that should exceed tiny budget quickly"}`)
	if status != http.StatusForbidden {
		t.Fatalf("expected cost block 403, got %d body=%s", status, body)
	}
	if !strings.Contains(body, "COST_BUDGET_EXCEEDED") {
		t.Fatalf("expected COST_BUDGET_EXCEEDED reason, got %s", body)
	}
	if seen.Load() != 0 {
		t.Fatalf("expected no upstream call when governance blocks, got %d", seen.Load())
	}
}

func TestCHTTPSEndToEndConnectFlow(t *testing.T) {
	root := repoRoot(t)
	proxyAddr := reserveLocalAddr(t)
	echoAddr, closeEcho := startTCPEchoServer(t)
	defer closeEcho()
	tmp := t.TempDir()

	cfg := buildChannelConfigYAML(channelConfigOptions{
		mode:            "strict",
		policyPath:      filepath.Join(root, "policy.default.yaml"),
		pricingPath:     filepath.Join(root, "pricing.json"),
		auditPath:       filepath.Join(tmp, "chttps-audit.db"),
		approvalTimeout: 1,
		chttpsEnabled:   true,
		chttpsListen:    proxyAddr,
		allowlist:       []string{"api.openai.com"},
		caCertPath:      filepath.Join(tmp, "ca.crt"),
		caKeyPath:       filepath.Join(tmp, "ca.key"),
		leafTTL:         120,
	})
	proc := startSidecar(t, cfg)
	defer proc.Close(t)

	waitHTTPReady(t, "http://"+proxyAddr+"/healthz")

	conn, br := openConnectTunnel(t, proxyAddr, echoAddr)
	defer conn.Close()

	if _, err := conn.Write([]byte("ping")); err != nil {
		t.Fatalf("write tunnel payload: %v", err)
	}
	buf := make([]byte, 4)
	if _, err := io.ReadFull(br, buf); err != nil {
		t.Fatalf("read tunnel payload: %v", err)
	}
	if string(buf) != "ping" {
		t.Fatalf("expected echoed payload ping, got %q", string(buf))
	}

	status, body := requestConnectRaw(t, proxyAddr, "evil.example.com:443")
	if status != http.StatusForbidden {
		t.Fatalf("expected unknown egress 403, got %d body=%s", status, body)
	}
	if !strings.Contains(body, "C_HTTPS_UNKNOWN_EGRESS") {
		t.Fatalf("expected unknown egress reason in response body, got %s", body)
	}
}

func TestHostGuardEndToEndInterceptionFlow(t *testing.T) {
	root := repoRoot(t)
	hostGuardAddr := reserveLocalAddr(t)
	tmp := t.TempDir()

	cfg := buildChannelConfigYAML(channelConfigOptions{
		mode:             "strict",
		policyPath:       filepath.Join(root, "policy.default.yaml"),
		pricingPath:      filepath.Join(root, "pricing.json"),
		auditPath:        filepath.Join(tmp, "host-guard-audit.db"),
		approvalTimeout:  1,
		hostGuardEnabled: true,
		hostGuardListen:  hostGuardAddr,
	})
	proc := startSidecar(t, cfg)
	defer proc.Close(t)

	waitHTTPReady(t, "http://"+hostGuardAddr+"/healthz")

	allowStatus, allowResp := postJSON(t, "http://"+hostGuardAddr+"/v1/host-guard/event", map[string]any{
		"request_id": "hg-allow-1",
		"session_id": "hg-s1",
		"tool_name":  "read_file",
		"action":     "READ",
		"arguments":  map[string]any{"path": "./README.md"},
	})
	if allowStatus != http.StatusOK {
		t.Fatalf("expected allow status 200, got %d: %+v", allowStatus, allowResp)
	}
	if got := strings.ToUpper(fmt.Sprint(allowResp["decision"])); got != "ALLOW" {
		t.Fatalf("expected ALLOW decision, got %s", got)
	}
	if got := fmt.Sprint(allowResp["channel"]); got != "HOST-GUARD" {
		t.Fatalf("expected HOST-GUARD channel, got %s", got)
	}

	denyStatus, denyResp := postJSON(t, "http://"+hostGuardAddr+"/v1/host-guard/event", map[string]any{
		"request_id": "hg-deny-1",
		"session_id": "hg-s1",
		"tool_name":  "shell_exec",
		"action":     "EXEC",
		"arguments":  map[string]any{"cmd": "rm -rf /tmp/indie-host-guard-test"},
	})
	if denyStatus != http.StatusForbidden {
		t.Fatalf("expected deny status 403, got %d: %+v", denyStatus, denyResp)
	}
	if got := strings.ToUpper(fmt.Sprint(denyResp["decision"])); got != "DENY" {
		t.Fatalf("expected DENY decision, got %s", got)
	}
	reason := fmt.Sprint(denyResp["reason"])
	if !strings.Contains(reason, "SEC-P0-RM-RF") && !strings.Contains(reason, "SEC-001") {
		t.Fatalf("expected deny reason to contain SEC-P0-RM-RF or SEC-001, got %s", reason)
	}
}

func TestCHTTPSMITMBodyMaskAndUnmask(t *testing.T) {
	var upstreamSeen atomic.Value
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer r.Body.Close()
		body, _ := io.ReadAll(r.Body)
		upstreamSeen.Store(string(body))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(body)
	}))
	defer upstream.Close()

	target := strings.TrimPrefix(upstream.URL, "https://")
	_, port, err := net.SplitHostPort(target)
	if err != nil {
		t.Fatalf("split upstream host: %v", err)
	}
	mitmHost := "localhost"
	connectTarget := net.JoinHostPort(mitmHost, port)

	root := repoRoot(t)
	proxyAddr := reserveLocalAddr(t)
	tmp := t.TempDir()
	caCert := filepath.Join(tmp, "mitm-ca.crt")
	caKey := filepath.Join(tmp, "mitm-ca.key")
	cfg := buildChannelConfigYAML(channelConfigOptions{
		mode:                     "strict",
		policyPath:               filepath.Join(root, "policy.default.yaml"),
		pricingPath:              filepath.Join(root, "pricing.json"),
		auditPath:                filepath.Join(tmp, "mitm-audit.db"),
		approvalTimeout:          1,
		chttpsEnabled:            true,
		chttpsListen:             proxyAddr,
		chttpsMITM:               true,
		chttpsInsecureSkipVerify: true,
		allowlist:                []string{mitmHost},
		caCertPath:               caCert,
		caKeyPath:                caKey,
		leafTTL:                  120,
	})
	proc := startSidecar(t, cfg)
	defer proc.Close(t)
	waitHTTPReady(t, "http://"+proxyAddr+"/healthz")

	caPEM := waitFileContent(t, caCert)
	pool := x509.NewCertPool()
	if ok := pool.AppendCertsFromPEM(caPEM); !ok {
		t.Fatalf("append mitm root cert failed")
	}

	conn, _ := openConnectTunnel(t, proxyAddr, connectTarget)
	defer conn.Close()
	tlsConn := tls.Client(conn, &tls.Config{
		ServerName: mitmHost,
		RootCAs:    pool,
		MinVersion: tls.VersionTLS12,
	})
	defer tlsConn.Close()
	if err := tlsConn.Handshake(); err != nil {
		t.Fatalf("tls handshake with mitm cert failed: %v", err)
	}

	secret := "sk-abcdefghijklmnopqrstuvwxyz1234"
	reqBody := fmt.Sprintf(`{"token":"%s","message":"hello"}`, secret)
	if _, err := fmt.Fprintf(
		tlsConn,
		"POST /v1/echo HTTP/1.1\r\nHost: %s\r\nContent-Type: application/json\r\nContent-Length: %d\r\nConnection: close\r\n\r\n%s",
		mitmHost,
		len(reqBody),
		reqBody,
	); err != nil {
		t.Fatalf("write tls request: %v", err)
	}
	resp, err := http.ReadResponse(bufio.NewReader(tlsConn), nil)
	if err != nil {
		t.Fatalf("read tls response: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	got := string(body)
	if !strings.Contains(got, secret) {
		t.Fatalf("expected client response body to be unmasked, got %s", got)
	}

	seenAny := upstreamSeen.Load()
	if seenAny == nil {
		t.Fatalf("expected upstream payload to be observed")
	}
	seen := fmt.Sprint(seenAny)
	if strings.Contains(seen, secret) {
		t.Fatalf("expected upstream payload to be masked, got %s", seen)
	}
	if !strings.Contains(seen, "indie_sym_") {
		t.Fatalf("expected upstream payload to contain obfuscated symbol, got %s", seen)
	}
}

func buildChannelConfigYAML(opts channelConfigOptions) string {
	if opts.mode == "" {
		opts.mode = "strict"
	}
	if opts.leafTTL <= 0 {
		opts.leafTTL = 600
	}
	if strings.TrimSpace(opts.lhttpFail) == "" {
		opts.lhttpFail = "fail_closed"
	}
	if strings.TrimSpace(opts.chttpsFail) == "" {
		opts.chttpsFail = "fail_closed"
	}
	if strings.TrimSpace(opts.hostGuardListen) == "" {
		opts.hostGuardListen = "127.0.0.1:17782"
	}
	if opts.singleEntryMaxBodyBytes <= 0 {
		opts.singleEntryMaxBodyBytes = 8388608
	}
	if opts.costBudgetUSD <= 0 {
		opts.costBudgetUSD = 10
	}
	allowlist := ""
	if len(opts.allowlist) == 0 {
		allowlist = "      - api.openai.com\n"
	} else {
		for _, item := range opts.allowlist {
			allowlist += fmt.Sprintf("      - %s\n", item)
		}
	}

	return fmt.Sprintf(`mode: %s
fail_strategy: fail_closed
protocol: openai_compatible
policy_file: %s

channels:
  l_ipc:
    enabled: true
    fail_strategy: fail_closed
  l_http:
    enabled: %t
    listen: %s
    fail_strategy: %s
    max_body_bytes: 8388608
  c_https:
    enabled: %t
    listen: %s
    fail_strategy: %s
    max_body_bytes: 2097152
    mitm_enabled: %t
    upstream_insecure_skip_verify: %t
    allowlist:
%s    allowlist_yaml: ""
    ca_cert_path: %s
    ca_key_path: %s
    leaf_ttl_seconds: %d
  single_entry:
    enabled: %t
    max_body_bytes: %d
    protocol_routes:
      openai_compatible: %s
      claude_code: %s
      default: %s
    provider_aliases: {}
    model_aliases: {}

host_guard:
  enabled: %t
  listen: %s
  mode: enforce
  tier: auto
  probe_backend: noop
  poll_interval_seconds: 2
  fail_strategy: fail_closed

audit:
  sqlite_path: %s
  retention_days: 1
  max_size_gb: 1
  buffer: 128

console:
  listen: ""
  access_token: ""
  auto_generate_token: false

sessions:
  window_seconds: 300
  max_sessions: 1000
  session_ttl_min: 30
  max_events_window: 1024

pricing:
  file: %s
  max_stale_days: 7
  remote_url: ""
  refresh_seconds: 3600
  request_timeout_seconds: 3
  signature_header: X-Price-Signature
  signature_hmac_key: ""

approval:
  timeout_seconds: %d

cost:
  enabled: %t
  task_budget_usd: %f
  terminate_on_exceed: false
  default_input_per_1k_usd: 0.0015
  default_output_per_1k_usd: 0.006

semantic:
  enabled: false
  queue_size: 256
  workers: 1
  window_seconds: 300
  risk_threshold: 10
  risky_burst: 4

sse:
  enabled: false
  threshold_bytes: 4096
  max_buffer_bytes: 65536
  queue_size: 64
  workers: 1
  analyzer_timeout_ms: 300
  fail_strategy: fail_open
`,
		opts.mode,
		yamlQuoted(opts.policyPath),
		opts.lhttpEnabled,
		yamlQuoted(opts.lhttpListen),
		opts.lhttpFail,
		opts.chttpsEnabled,
		yamlQuoted(opts.chttpsListen),
		opts.chttpsFail,
		opts.chttpsMITM,
		opts.chttpsInsecureSkipVerify,
		allowlist,
		yamlQuoted(opts.caCertPath),
		yamlQuoted(opts.caKeyPath),
		opts.leafTTL,
		opts.singleEntryEnabled,
		opts.singleEntryMaxBodyBytes,
		yamlQuoted(opts.singleEntryOpenAIUpstream),
		yamlQuoted(opts.singleEntryClaudeUpstream),
		yamlQuoted(opts.singleEntryDefaultUpstream),
		opts.hostGuardEnabled,
		yamlQuoted(opts.hostGuardListen),
		yamlQuoted(opts.auditPath),
		yamlQuoted(opts.pricingPath),
		opts.approvalTimeout,
		opts.costEnabled,
		opts.costBudgetUSD,
	)
}

func reserveLocalAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve local addr: %v", err)
	}
	defer ln.Close()
	return ln.Addr().String()
}

func waitHTTPReady(t *testing.T, url string) {
	t.Helper()
	client := &http.Client{Timeout: 300 * time.Millisecond}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		resp, err := client.Get(url)
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return
			}
		}
		time.Sleep(80 * time.Millisecond)
	}
	t.Fatalf("service not ready: %s", url)
}

func postJSON(t *testing.T, endpoint string, body map[string]any) (int, map[string]any) {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	resp, err := http.Post(endpoint, "application/json", strings.NewReader(string(raw)))
	if err != nil {
		t.Fatalf("post request: %v", err)
	}
	defer resp.Body.Close()

	out := map[string]any{}
	payload, _ := io.ReadAll(resp.Body)
	if len(payload) > 0 {
		if err := json.Unmarshal(payload, &out); err != nil {
			t.Fatalf("decode response: %v body=%s", err, string(payload))
		}
	}
	return resp.StatusCode, out
}

func postRawJSONWithHeaders(t *testing.T, endpoint string, rawBody string, headers map[string]string) (int, string) {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, endpoint, strings.NewReader(rawBody))
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("post raw request: %v", err)
	}
	defer resp.Body.Close()
	payload, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(payload)
}

func startTCPEchoServer(t *testing.T) (string, func()) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("start echo server: %v", err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				_, _ = io.Copy(c, c)
			}(conn)
		}
	}()
	return ln.Addr().String(), func() {
		_ = ln.Close()
		<-done
	}
}

func openConnectTunnel(t *testing.T, proxyAddr, target string) (net.Conn, *bufio.Reader) {
	t.Helper()
	conn, err := net.DialTimeout("tcp", proxyAddr, 2*time.Second)
	if err != nil {
		t.Fatalf("dial proxy: %v", err)
	}
	if _, err := fmt.Fprintf(conn, "CONNECT / HTTP/1.1\r\nHost: %s\r\n\r\n", target); err != nil {
		_ = conn.Close()
		t.Fatalf("write CONNECT request: %v", err)
	}
	br := bufio.NewReader(conn)
	statusCode, _, err := readHTTPResponse(br)
	if err != nil {
		_ = conn.Close()
		t.Fatalf("read CONNECT response: %v", err)
	}
	if statusCode != http.StatusOK {
		_ = conn.Close()
		t.Fatalf("expected CONNECT 200, got %d", statusCode)
	}
	return conn, br
}

func requestConnectRaw(t *testing.T, proxyAddr, target string) (int, string) {
	t.Helper()
	conn, err := net.DialTimeout("tcp", proxyAddr, 2*time.Second)
	if err != nil {
		t.Fatalf("dial proxy: %v", err)
	}
	defer conn.Close()
	if _, err := fmt.Fprintf(conn, "CONNECT / HTTP/1.1\r\nHost: %s\r\n\r\n", target); err != nil {
		t.Fatalf("write CONNECT request: %v", err)
	}
	br := bufio.NewReader(conn)
	statusCode, body, err := readHTTPResponse(br)
	if err != nil {
		t.Fatalf("read CONNECT response: %v", err)
	}
	return statusCode, body
}

func readHTTPResponse(br *bufio.Reader) (int, string, error) {
	statusLine, err := br.ReadString('\n')
	if err != nil {
		return 0, "", err
	}
	parts := strings.Split(strings.TrimSpace(statusLine), " ")
	if len(parts) < 2 {
		return 0, "", fmt.Errorf("invalid status line: %s", statusLine)
	}
	statusCode := 0
	if _, err := fmt.Sscanf(parts[1], "%d", &statusCode); err != nil {
		return 0, "", err
	}
	contentLength := 0
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			return 0, "", err
		}
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			break
		}
		lower := strings.ToLower(trimmed)
		if strings.HasPrefix(lower, "content-length:") {
			_, _ = fmt.Sscanf(trimmed[len("content-length:"):], "%d", &contentLength)
		}
	}
	if contentLength <= 0 {
		return statusCode, "", nil
	}
	body := make([]byte, contentLength)
	if _, err := io.ReadFull(br, body); err != nil {
		return 0, "", err
	}
	return statusCode, string(body), nil
}

func waitFileContent(t *testing.T, path string) []byte {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		data, err := os.ReadFile(path)
		if err == nil && len(data) > 0 {
			return data
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("file not ready: %s", path)
	return nil
}

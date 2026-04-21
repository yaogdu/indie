package integration

import (
	"bufio"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"indie/internal/runtimeconfig"

	_ "modernc.org/sqlite"
)

type transparentHarness struct {
	proxyAddr string
	auditPath string
	caCert    string
	caPool    *x509.CertPool
	proc      *sidecarProc
}

type transparentHarnessOptions struct {
	governanceDoc  map[string]any
	transparentDoc map[string]any
	allowlist      []string
}

func TestTransparentInterceptionGovernedMITMFlow(t *testing.T) {
	var seen atomic.Int64
	var seenPath atomic.Value
	var seenBody atomic.Value
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen.Add(1)
		seenPath.Store(r.URL.Path)
		body, _ := io.ReadAll(r.Body)
		seenBody.Store(string(body))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"mode":"transparent"}`))
	}))
	defer upstream.Close()

	h := newTransparentHarness(t, transparentHarnessOptions{
		governanceDoc: map[string]any{
			"enabled":         true,
			"default_profile": "openai-lab",
			"profiles": []map[string]any{{
				"id":       "openai-lab",
				"base_url": upstream.URL,
				"provider": "openai",
				"enabled":  true,
			}},
		},
		transparentDoc: map[string]any{
			"enabled":          true,
			"platform_mode":    "auto",
			"fail_open_policy": "bypass",
			"target_hosts":     []string{"api.openai.com"},
		},
		allowlist: []string{"api.openai.com"},
	})

	tlsConn, reader := h.dial(t, "api.openai.com")
	defer tlsConn.Close()

	reqBody := `{"model":"gpt-5.4","input":"hello transparent"}`
	writeTransparentRequest(t, tlsConn, transparentRequest{
		host:       "api.openai.com",
		path:       "/v1/responses",
		body:       reqBody,
		connection: "close",
	})
	resp, body := readTransparentResponse(t, reader)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected transparent status 200, got %d body=%s", resp.StatusCode, body)
	}
	if !strings.Contains(body, `"mode":"transparent"`) {
		t.Fatalf("expected transparent upstream response, got %s", body)
	}
	if seen.Load() != 1 {
		t.Fatalf("expected one upstream hit, got %d", seen.Load())
	}
	if gotPath, _ := seenPath.Load().(string); gotPath != "/v1/responses" {
		t.Fatalf("expected upstream path /v1/responses, got %q", gotPath)
	}
	if gotBody, _ := seenBody.Load().(string); !strings.Contains(gotBody, "hello transparent") {
		t.Fatalf("expected upstream request body to reach governed target, got %q", gotBody)
	}

	identity := waitLatestTransparentAuditIdentity(t, h.auditPath, "https/transparent_request")
	if got := identity["ingress_mode"]; got != "transparent_interception" {
		t.Fatalf("expected ingress_mode transparent_interception, got %#v", got)
	}
	if got := identity["original_target_host"]; got != "api.openai.com" {
		t.Fatalf("expected original_target_host api.openai.com, got %#v", got)
	}
	if got := identity["original_target_port"]; got != "443" {
		t.Fatalf("expected original_target_port 443, got %#v", got)
	}
	if got := identity["route_source"]; got != "global_default_profile" {
		t.Fatalf("expected route_source global_default_profile, got %#v", got)
	}
	if got := identity["upstream_profile_id"]; got != "openai-lab" {
		t.Fatalf("expected upstream_profile_id openai-lab, got %#v", got)
	}
}

func TestTransparentInterceptionRejectsGovernanceRouteMissWithoutGlobalFallback(t *testing.T) {
	var seen atomic.Int64
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer upstream.Close()

	h := newTransparentHarness(t, transparentHarnessOptions{
		governanceDoc: map[string]any{
			"enabled":         true,
			"default_profile": "global-default",
			"profiles": []map[string]any{
				{
					"id":       "global-default",
					"base_url": upstream.URL,
					"provider": "openai",
					"enabled":  true,
				},
				{
					"id":       "team-b-gpt5",
					"base_url": upstream.URL,
					"provider": "openai",
					"enabled":  true,
				},
			},
			"routes": []map[string]any{{
				"id":         "team-b-gpt5",
				"api_key":    "sk-team-b",
				"model":      "gpt-5",
				"profile_id": "team-b-gpt5",
			}},
		},
		transparentDoc: map[string]any{
			"enabled":          true,
			"platform_mode":    "auto",
			"fail_open_policy": "bypass",
			"target_hosts":     []string{"api.openai.com"},
		},
		allowlist: []string{"api.openai.com"},
	})

	tlsConn, reader := h.dial(t, "api.openai.com")
	defer tlsConn.Close()

	writeTransparentRequest(t, tlsConn, transparentRequest{
		host:       "api.openai.com",
		path:       "/v1/responses",
		body:       `{"model":"gpt-5","input":"route miss"}`,
		connection: "close",
		headers: map[string]string{
			"Authorization": "Bearer sk-team-a",
		},
	})
	resp, body := readTransparentResponse(t, reader)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected transparent route miss 403, got %d body=%s", resp.StatusCode, body)
	}
	if !strings.Contains(body, "UPSTREAM_GOVERNANCE_ROUTE_NOT_FOUND") {
		t.Fatalf("expected governance route miss reason, got %s", body)
	}
	if seen.Load() != 0 {
		t.Fatalf("expected governed upstream not to be hit on route miss, got %d", seen.Load())
	}
}

func TestTransparentInterceptionSupportsMultipleRequestsOnSingleTLSConnection(t *testing.T) {
	var seen atomic.Int64
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seq := seen.Add(1)
		body, _ := io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"ok":true,"seq":%d,"echo":%q}`, seq, string(body))
	}))
	defer upstream.Close()

	h := newTransparentHarness(t, transparentHarnessOptions{
		governanceDoc: map[string]any{
			"enabled":         true,
			"default_profile": "openai-lab",
			"profiles": []map[string]any{{
				"id":       "openai-lab",
				"base_url": upstream.URL,
				"provider": "openai",
				"enabled":  true,
			}},
		},
		transparentDoc: map[string]any{
			"enabled":          true,
			"platform_mode":    "auto",
			"fail_open_policy": "bypass",
			"target_hosts":     []string{"api.openai.com"},
		},
		allowlist: []string{"api.openai.com"},
	})

	tlsConn, reader := h.dial(t, "api.openai.com")
	defer tlsConn.Close()

	writeTransparentRequest(t, tlsConn, transparentRequest{
		host:       "api.openai.com",
		path:       "/v1/responses",
		body:       `{"model":"gpt-5.4","input":"first"}`,
		connection: "keep-alive",
	})
	resp1, body1 := readTransparentResponse(t, reader)
	if resp1.StatusCode != http.StatusOK {
		t.Fatalf("expected first transparent status 200, got %d body=%s", resp1.StatusCode, body1)
	}
	if !strings.Contains(body1, `"seq":1`) || !strings.Contains(body1, `first`) {
		t.Fatalf("expected first response payload, got %s", body1)
	}
	if got := strings.ToLower(strings.TrimSpace(resp1.Header.Get("Connection"))); got == "close" {
		t.Fatalf("expected first response to keep client connection reusable, got Connection=%q", got)
	}

	writeTransparentRequest(t, tlsConn, transparentRequest{
		host:       "api.openai.com",
		path:       "/v1/responses",
		body:       `{"model":"gpt-5.4","input":"second"}`,
		connection: "close",
	})
	resp2, body2 := readTransparentResponse(t, reader)
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("expected second transparent status 200, got %d body=%s", resp2.StatusCode, body2)
	}
	if !strings.Contains(body2, `"seq":2`) || !strings.Contains(body2, `second`) {
		t.Fatalf("expected second response payload, got %s", body2)
	}
	if seen.Load() != 2 {
		t.Fatalf("expected two upstream hits on one client TLS session, got %d", seen.Load())
	}
	waitTransparentAuditCount(t, h.auditPath, "https/transparent_request", 2)
}

func newTransparentHarness(t *testing.T, opts transparentHarnessOptions) *transparentHarness {
	t.Helper()
	root := repoRoot(t)
	proxyAddr := reserveLocalAddr(t)
	tmp := t.TempDir()
	auditPath := filepath.Join(tmp, "transparent-audit.db")
	caCert := filepath.Join(tmp, "transparent-ca.crt")
	caKey := filepath.Join(tmp, "transparent-ca.key")
	seedTransparentRuntimeDocs(t, auditPath, proxyAddr, opts.governanceDoc, opts.transparentDoc)
	allowlist := opts.allowlist
	if len(allowlist) == 0 {
		allowlist = []string{"api.openai.com"}
	}
	cfg := buildChannelConfigYAML(channelConfigOptions{
		mode:                     "strict",
		policyPath:               filepath.Join(root, "policy.default.yaml"),
		pricingPath:              filepath.Join(root, "pricing.json"),
		auditPath:                auditPath,
		approvalTimeout:          1,
		chttpsEnabled:            true,
		chttpsListen:             proxyAddr,
		chttpsMITM:               true,
		chttpsInsecureSkipVerify: true,
		allowlist:                allowlist,
		caCertPath:               caCert,
		caKeyPath:                caKey,
		leafTTL:                  120,
	})
	proc := startSidecar(t, cfg)
	waitHTTPReady(t, "http://"+proxyAddr+"/healthz")
	caPEM := waitFileContent(t, caCert)
	pool := x509.NewCertPool()
	if ok := pool.AppendCertsFromPEM(caPEM); !ok {
		proc.Close(t)
		t.Fatalf("append transparent mitm root cert failed")
	}
	h := &transparentHarness{
		proxyAddr: proxyAddr,
		auditPath: auditPath,
		caCert:    caCert,
		caPool:    pool,
		proc:      proc,
	}
	t.Cleanup(func() {
		h.proc.Close(t)
	})
	return h
}

func seedTransparentRuntimeDocs(t *testing.T, sqlitePath, listener string, governanceDoc, transparentDoc map[string]any) {
	t.Helper()
	store, err := runtimeconfig.NewStore(sqlitePath)
	if err != nil {
		t.Fatalf("open runtime store: %v", err)
	}
	defer store.Close()
	if governanceDoc != nil {
		payload, err := json.Marshal(governanceDoc)
		if err != nil {
			t.Fatalf("marshal governance doc: %v", err)
		}
		if _, err := store.PutDocument("routing.upstream_governance", string(payload)); err != nil {
			t.Fatalf("put governance doc: %v", err)
		}
	}
	if transparentDoc != nil {
		if _, ok := transparentDoc["listener"]; !ok && strings.TrimSpace(listener) != "" {
			transparentDoc = cloneTransparentDoc(transparentDoc)
			transparentDoc["listener"] = listener
		}
		payload, err := json.Marshal(transparentDoc)
		if err != nil {
			t.Fatalf("marshal transparent doc: %v", err)
		}
		if _, err := store.PutDocument("onboarding.transparent_interception", string(payload)); err != nil {
			t.Fatalf("put transparent doc: %v", err)
		}
	}
}

func cloneTransparentDoc(in map[string]any) map[string]any {
	out := make(map[string]any, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func (h *transparentHarness) dial(t *testing.T, serverName string) (*tls.Conn, *bufio.Reader) {
	t.Helper()
	client := &tls.Config{
		ServerName: serverName,
		RootCAs:    h.caPool,
		MinVersion: tls.VersionTLS12,
	}
	rawConn, err := tls.Dial("tcp", h.proxyAddr, client)
	if err != nil {
		t.Fatalf("dial transparent listener: %v", err)
	}
	return rawConn, bufio.NewReader(rawConn)
}

type transparentRequest struct {
	host       string
	path       string
	body       string
	connection string
	headers    map[string]string
}

func writeTransparentRequest(t *testing.T, conn io.Writer, req transparentRequest) {
	t.Helper()
	if req.host == "" {
		req.host = "api.openai.com"
	}
	if req.path == "" {
		req.path = "/v1/responses"
	}
	if req.connection == "" {
		req.connection = "close"
	}
	builder := &strings.Builder{}
	fmt.Fprintf(builder, "POST %s HTTP/1.1\r\n", req.path)
	fmt.Fprintf(builder, "Host: %s\r\n", req.host)
	builder.WriteString("Content-Type: application/json\r\n")
	fmt.Fprintf(builder, "Content-Length: %d\r\n", len(req.body))
	fmt.Fprintf(builder, "Connection: %s\r\n", req.connection)
	for k, v := range req.headers {
		fmt.Fprintf(builder, "%s: %s\r\n", k, v)
	}
	builder.WriteString("\r\n")
	builder.WriteString(req.body)
	if _, err := io.WriteString(conn, builder.String()); err != nil {
		t.Fatalf("write transparent tls request: %v", err)
	}
}

func readTransparentResponse(t *testing.T, reader *bufio.Reader) (*http.Response, string) {
	t.Helper()
	resp, err := http.ReadResponse(reader, nil)
	if err != nil {
		t.Fatalf("read transparent tls response: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp, string(body)
}

func waitTransparentAuditCount(t *testing.T, auditPath, method string, minCount int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		db, err := sql.Open("sqlite", auditPath)
		if err == nil {
			var count int
			queryErr := db.QueryRow(`SELECT COUNT(1) FROM audit_events WHERE method = ?`, method).Scan(&count)
			_ = db.Close()
			if queryErr == nil && count >= minCount {
				return
			}
		}
		time.Sleep(80 * time.Millisecond)
	}
	t.Fatalf("transparent audit count not ready: %s method=%s min=%d", auditPath, method, minCount)
}

func waitLatestTransparentAuditIdentity(t *testing.T, auditPath, method string) map[string]string {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		db, err := sql.Open("sqlite", auditPath)
		if err == nil {
			var raw string
			queryErr := db.QueryRow(`SELECT identity_json FROM audit_events WHERE method = ? ORDER BY id DESC LIMIT 1`, method).Scan(&raw)
			_ = db.Close()
			if queryErr == nil && strings.TrimSpace(raw) != "" {
				var identity map[string]string
				if err := json.Unmarshal([]byte(raw), &identity); err != nil {
					t.Fatalf("decode transparent audit identity: %v", err)
				}
				return identity
			}
		}
		time.Sleep(80 * time.Millisecond)
	}
	t.Fatalf("transparent audit identity not ready: %s method=%s", auditPath, method)
	return nil
}

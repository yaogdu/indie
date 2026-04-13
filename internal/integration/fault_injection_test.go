package integration

import (
	"context"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"indie/internal/audit"
)

func TestLHTTPDecodeFailureRespectsFailStrategy(t *testing.T) {
	root := repoRoot(t)
	tmp := t.TempDir()
	addrOpen := reserveLocalAddr(t)
	cfgOpen := buildChannelConfigYAML(channelConfigOptions{
		mode:            "strict",
		policyPath:      filepath.Join(root, "policy.default.yaml"),
		pricingPath:     filepath.Join(root, "pricing.json"),
		auditPath:       filepath.Join(tmp, "fail-open.db"),
		approvalTimeout: 1,
		lhttpEnabled:    true,
		lhttpListen:     addrOpen,
		lhttpFail:       "fail_open",
	})
	procOpen := startSidecar(t, cfgOpen)
	defer procOpen.Close(t)
	waitHTTPReady(t, "http://"+addrOpen+"/healthz")

	status, body := postRawJSON(t, "http://"+addrOpen+"/v1/tools/call", "{not-json")
	if status != http.StatusAccepted {
		t.Fatalf("expected fail-open 202, got %d body=%s", status, body)
	}
	if !strings.Contains(body, "LHTTP_DECODE_FAIL_OPEN") {
		t.Fatalf("expected fail-open reason, got %s", body)
	}

	addrClosed := reserveLocalAddr(t)
	cfgClosed := buildChannelConfigYAML(channelConfigOptions{
		mode:            "strict",
		policyPath:      filepath.Join(root, "policy.default.yaml"),
		pricingPath:     filepath.Join(root, "pricing.json"),
		auditPath:       filepath.Join(tmp, "fail-closed.db"),
		approvalTimeout: 1,
		lhttpEnabled:    true,
		lhttpListen:     addrClosed,
		lhttpFail:       "fail_closed",
	})
	procClosed := startSidecar(t, cfgClosed)
	defer procClosed.Close(t)
	waitHTTPReady(t, "http://"+addrClosed+"/healthz")

	status, body = postRawJSON(t, "http://"+addrClosed+"/v1/tools/call", "{not-json")
	if status != http.StatusBadRequest {
		t.Fatalf("expected fail-closed 400, got %d body=%s", status, body)
	}
}

func TestCHTTPSCertFailureBlocksStartup(t *testing.T) {
	root := repoRoot(t)
	tmp := t.TempDir()
	cfg := buildChannelConfigYAML(channelConfigOptions{
		mode:            "strict",
		policyPath:      filepath.Join(root, "policy.default.yaml"),
		pricingPath:     filepath.Join(root, "pricing.json"),
		auditPath:       filepath.Join(tmp, "cert-failure.db"),
		approvalTimeout: 1,
		chttpsEnabled:   true,
		chttpsListen:    reserveLocalAddr(t),
		allowlist:       []string{"api.openai.com"},
		caCertPath:      filepath.Join(tmp, "bad-ca.crt"),
		caKeyPath:       filepath.Join(tmp, "bad-ca.key"),
		leafTTL:         60,
	})
	if err := os.WriteFile(filepath.Join(tmp, "bad-ca.crt"), []byte("bad-cert"), 0o600); err != nil {
		t.Fatalf("write bad cert: %v", err)
	}
	if err := os.WriteFile(filepath.Join(tmp, "bad-ca.key"), []byte("bad-key"), 0o600); err != nil {
		t.Fatalf("write bad key: %v", err)
	}
	cfgPath, err := writeTempConfig(cfg)
	if err != nil {
		t.Fatalf("write config: %v", err)
	}
	defer os.Remove(cfgPath)

	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, indieBinary(), "exec", "--config", cfgPath, "--", "cat")
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("expected startup failure with malformed cert files")
	}
	if !strings.Contains(string(out), "channels.c_https.ca preflight failed") {
		t.Fatalf("expected CA preflight failure output, got: %s", string(out))
	}
}

func TestRestartRecoveryKeepsAuditChainWritable(t *testing.T) {
	root := repoRoot(t)
	tmp := t.TempDir()
	auditPath := filepath.Join(tmp, "restart-recovery.db")
	cfg := buildChannelConfigYAML(channelConfigOptions{
		mode:            "strict",
		policyPath:      filepath.Join(root, "policy.default.yaml"),
		pricingPath:     filepath.Join(root, "pricing.json"),
		auditPath:       auditPath,
		approvalTimeout: 1,
	})

	proc1 := startSidecar(t, cfg)
	_ = proc1.callTool(t, "restart-1", "restart-s1", "read_file", map[string]any{"path": "./README.md"})
	proc1.Close(t)

	proc2 := startSidecar(t, cfg)
	_ = proc2.callTool(t, "restart-2", "restart-s1", "read_file", map[string]any{"path": "./README.md"})
	proc2.Close(t)

	logger, err := audit.NewLogger(auditPath, 64, 1, 1)
	if err != nil {
		t.Fatalf("reopen audit logger: %v", err)
	}
	defer func() { _ = logger.Close(context.Background()) }()

	verify, err := logger.VerifyChain(200)
	if err != nil {
		t.Fatalf("verify chain: %v", err)
	}
	if !verify.OK {
		t.Fatalf("expected audit chain to remain valid after restart, got %+v", verify)
	}
	if verify.Checked < 2 {
		t.Fatalf("expected >=2 verified records after restart, got %d", verify.Checked)
	}
}

func postRawJSON(t *testing.T, endpoint, raw string) (int, string) {
	t.Helper()
	resp, err := http.Post(endpoint, "application/json", strings.NewReader(raw))
	if err != nil {
		t.Fatalf("post raw request: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(body)
}

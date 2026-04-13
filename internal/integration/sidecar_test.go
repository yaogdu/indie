package integration

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"indie/internal/protocol/frame"
)

var (
	binOnce sync.Once
	binPath string
	binErr  error
)

type sidecarProc struct {
	cmd        *exec.Cmd
	stdin      io.WriteCloser
	reader     *bufio.Reader
	writer     *bufio.Writer
	stderrBuf  bytes.Buffer
	configPath string
	cancelFunc context.CancelFunc
}

func TestStrictModeBlocksDangerousCommand(t *testing.T) {
	root := repoRoot(t)
	cfg := buildConfigYAML(configOptions{
		mode:            "strict",
		policyPath:      filepath.Join(root, "policy.default.yaml"),
		pricingPath:     filepath.Join(root, "pricing.json"),
		approvalTimeout: 1,
		costEnabled:     false,
		semanticEnabled: false,
	})
	proc := startSidecar(t, cfg)
	defer proc.Close(t)

	resp := proc.callTool(t, "strict-1", "strict-s1", "shell_exec", map[string]any{
		"cmd": "rm -rf /tmp/test",
	})
	msg := rpcErrorMessage(resp)
	if msg == "" {
		t.Fatalf("expected error response, got %#v", resp)
	}
	if !strings.Contains(msg, "SEC-001") && !strings.Contains(msg, "SEC-P0-RM-RF") {
		t.Fatalf("expected SEC-001 or SEC-P0-RM-RF in error message, got: %s", msg)
	}
}

func TestObservationModePassesThrough(t *testing.T) {
	root := repoRoot(t)
	cfg := buildConfigYAML(configOptions{
		mode:            "observation",
		policyPath:      filepath.Join(root, "policy.default.yaml"),
		pricingPath:     filepath.Join(root, "pricing.json"),
		approvalTimeout: 1,
		costEnabled:     false,
		semanticEnabled: false,
	})
	proc := startSidecar(t, cfg)
	defer proc.Close(t)

	resp := proc.callTool(t, "obs-1", "obs-s1", "shell_exec", map[string]any{
		"cmd": "rm -rf /tmp/test",
	})
	if msg := rpcErrorMessage(resp); msg != "" {
		t.Fatalf("observation mode should pass through request, got error: %s", msg)
	}
	method, _ := resp["method"].(string)
	if method != "tools/call" {
		t.Fatalf("expected echoed tools/call request, got %#v", resp)
	}
}

func TestLIPCDisabledPassesThroughWithoutInterception(t *testing.T) {
	root := repoRoot(t)
	cfg := buildConfigYAML(configOptions{
		mode:            "strict",
		policyPath:      filepath.Join(root, "policy.default.yaml"),
		pricingPath:     filepath.Join(root, "pricing.json"),
		approvalTimeout: 1,
		costEnabled:     false,
		semanticEnabled: false,
	}) + `
channels:
  l_ipc:
    enabled: false
    fail_strategy: fail_closed
`
	proc := startSidecar(t, cfg)
	defer proc.Close(t)

	resp := proc.callTool(t, "lipc-off-1", "lipc-off-s1", "shell_exec", map[string]any{
		"cmd": "rm -rf /tmp/should-not-be-intercepted",
	})
	if msg := rpcErrorMessage(resp); msg != "" {
		t.Fatalf("expected passthrough when l_ipc is disabled, got error: %s", msg)
	}
	method, _ := resp["method"].(string)
	if method != "tools/call" {
		t.Fatalf("expected echoed tools/call request, got %#v", resp)
	}
}

func TestHitlTimeoutDefaultDeny(t *testing.T) {
	root := repoRoot(t)
	cfg := buildConfigYAML(configOptions{
		mode:            "strict",
		policyPath:      filepath.Join(root, "policy.default.yaml"),
		pricingPath:     filepath.Join(root, "pricing.json"),
		approvalTimeout: 1,
		costEnabled:     false,
		semanticEnabled: false,
	})
	proc := startSidecar(t, cfg)
	defer proc.Close(t)

	start := time.Now()
	resp := proc.callTool(t, "hitl-1", "hitl-s1", "shell_exec", map[string]any{
		"cmd": "echo hello",
	})
	msg := rpcErrorMessage(resp)
	if !strings.Contains(msg, "HITL_TIMEOUT") {
		t.Fatalf("expected HITL_TIMEOUT, got: %s", msg)
	}
	if time.Since(start) < 900*time.Millisecond {
		t.Fatalf("approval timeout fired too quickly")
	}
}

func BenchmarkSidecarPassThrough(b *testing.B) {
	root := repoRoot(b)
	cfg := buildConfigYAML(configOptions{
		mode:            "strict",
		policyPath:      filepath.Join(root, "policy.default.yaml"),
		pricingPath:     filepath.Join(root, "pricing.json"),
		approvalTimeout: 1,
		costEnabled:     false,
		semanticEnabled: false,
	})
	proc := startSidecarBench(b, cfg)
	defer proc.CloseBench(b)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		resp := proc.callToolBench(b, fmt.Sprintf("bench-%d", i), "bench-s1", "read_file", map[string]any{
			"path": "/tmp/x",
		})
		if msg := rpcErrorMessage(resp); msg != "" {
			b.Fatalf("unexpected error in benchmark: %s", msg)
		}
	}
}

type configOptions struct {
	mode            string
	policyPath      string
	pricingPath     string
	approvalTimeout int
	costEnabled     bool
	semanticEnabled bool
}

func buildConfigYAML(opts configOptions) string {
	return fmt.Sprintf(`mode: %s
fail_strategy: fail_closed
policy_file: %s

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
  task_budget_usd: 10
  terminate_on_exceed: false
  default_input_per_1k_usd: 0.0015
  default_output_per_1k_usd: 0.006

semantic:
  enabled: %t
  queue_size: 256
  workers: 1
  window_seconds: 300
  risk_threshold: 10
  risky_burst: 4
`,
		opts.mode,
		yamlQuoted(opts.policyPath),
		yamlQuoted(filepath.Join(os.TempDir(), "indie-integration-audit.db")),
		yamlQuoted(opts.pricingPath),
		opts.approvalTimeout,
		opts.costEnabled,
		opts.semanticEnabled,
	)
}

func startSidecar(t *testing.T, cfgYAML string) *sidecarProc {
	t.Helper()
	proc, err := startSidecarCommon(cfgYAML)
	if err != nil {
		t.Fatalf("start sidecar: %v", err)
	}
	return proc
}

func startSidecarBench(b *testing.B, cfgYAML string) *sidecarProc {
	b.Helper()
	proc, err := startSidecarCommon(cfgYAML)
	if err != nil {
		b.Fatalf("start sidecar: %v", err)
	}
	return proc
}

func startSidecarCommon(cfgYAML string) (*sidecarProc, error) {
	root := repoRootNoTB()
	cfgPath, err := writeTempConfig(cfgYAML)
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, indieBinary(), "exec", "--config", cfgPath, "--", "cat")
	cmd.Dir = root

	stdin, err := cmd.StdinPipe()
	if err != nil {
		cancel()
		return nil, fmt.Errorf("stdin pipe: %w", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return nil, fmt.Errorf("stdout pipe: %w", err)
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		cancel()
		return nil, fmt.Errorf("stderr pipe: %w", err)
	}
	if err := cmd.Start(); err != nil {
		cancel()
		return nil, fmt.Errorf("start command: %w", err)
	}

	p := &sidecarProc{
		cmd:        cmd,
		stdin:      stdin,
		reader:     bufio.NewReader(stdout),
		writer:     bufio.NewWriter(stdin),
		configPath: cfgPath,
		cancelFunc: cancel,
	}
	go func() {
		_, _ = io.Copy(&p.stderrBuf, stderr)
	}()
	return p, nil
}

func (p *sidecarProc) Close(t *testing.T) {
	t.Helper()
	if p == nil {
		return
	}
	_ = p.stdin.Close()
	waitCh := make(chan error, 1)
	go func() {
		waitCh <- p.cmd.Wait()
	}()
	select {
	case <-time.After(3 * time.Second):
		p.cancelFunc()
		_ = p.cmd.Process.Kill()
		_ = p.cmd.Wait()
	case <-waitCh:
	}
	if p.configPath != "" {
		_ = os.Remove(p.configPath)
	}
}

func (p *sidecarProc) CloseBench(b *testing.B) {
	b.Helper()
	if p == nil {
		return
	}
	_ = p.stdin.Close()
	waitCh := make(chan error, 1)
	go func() {
		waitCh <- p.cmd.Wait()
	}()
	select {
	case <-time.After(3 * time.Second):
		p.cancelFunc()
		_ = p.cmd.Process.Kill()
		_ = p.cmd.Wait()
	case <-waitCh:
	}
	if p.configPath != "" {
		_ = os.Remove(p.configPath)
	}
}

func (p *sidecarProc) callTool(t *testing.T, id, sessionID, tool string, arguments map[string]any) map[string]any {
	t.Helper()
	resp, err := p.call(id, sessionID, tool, arguments)
	if err != nil {
		t.Fatalf("call tool failed: %v (stderr: %s)", err, p.stderrBuf.String())
	}
	return resp
}

func (p *sidecarProc) callToolBench(b *testing.B, id, sessionID, tool string, arguments map[string]any) map[string]any {
	b.Helper()
	resp, err := p.call(id, sessionID, tool, arguments)
	if err != nil {
		b.Fatalf("call tool failed: %v (stderr: %s)", err, p.stderrBuf.String())
	}
	return resp
}

func (p *sidecarProc) call(id, sessionID, tool string, arguments map[string]any) (map[string]any, error) {
	env := map[string]any{
		"jsonrpc": "2.0",
		"id":      id,
		"method":  "tools/call",
		"params": map[string]any{
			"session_id": sessionID,
			"name":       tool,
			"arguments":  arguments,
		},
	}
	raw, err := json.Marshal(env)
	if err != nil {
		return nil, err
	}
	if err := frame.WritePayload(p.writer, raw); err != nil {
		return nil, err
	}
	if err := p.writer.Flush(); err != nil {
		return nil, err
	}

	type readRes struct {
		payload []byte
		err     error
	}
	ch := make(chan readRes, 1)
	go func() {
		payload, err := frame.ReadPayload(p.reader)
		ch <- readRes{payload: payload, err: err}
	}()

	select {
	case <-time.After(5 * time.Second):
		return nil, fmt.Errorf("read response timeout")
	case res := <-ch:
		if res.err != nil {
			return nil, res.err
		}
		var out map[string]any
		if err := json.Unmarshal(res.payload, &out); err != nil {
			return nil, err
		}
		return out, nil
	}
}

func rpcErrorMessage(resp map[string]any) string {
	errObj, ok := resp["error"].(map[string]any)
	if !ok {
		return ""
	}
	msg, _ := errObj["message"].(string)
	return msg
}

func writeTempConfig(cfg string) (string, error) {
	file, err := os.CreateTemp("", "indie-integration-*.yaml")
	if err != nil {
		return "", err
	}
	defer file.Close()
	if _, err := file.WriteString(cfg); err != nil {
		return "", err
	}
	return file.Name(), nil
}

func yamlQuoted(v string) string {
	return "'" + strings.ReplaceAll(v, "'", "''") + "'"
}

func indieBinary() string {
	binOnce.Do(func() {
		root := repoRootNoTB()
		dir, err := os.MkdirTemp("", "indie-bin-*")
		if err != nil {
			binErr = err
			return
		}
		name := "indie"
		if runtime.GOOS == "windows" {
			name += ".exe"
		}
		binPath = filepath.Join(dir, name)

		cmd := exec.Command("go", "build", "-o", binPath, "./cmd/indie")
		cmd.Dir = root
		out, err := cmd.CombinedOutput()
		if err != nil {
			binErr = fmt.Errorf("build indie binary failed: %w (%s)", err, string(out))
			return
		}
	})
	return binPath
}

func repoRoot(t testing.TB) string {
	t.Helper()
	return repoRootNoTB()
}

func repoRootNoTB() string {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return "."
	}
	// internal/integration/sidecar_test.go -> repo root
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
}

package integration

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestDashboardRestartReplacesWorkerAndPreservesToken(t *testing.T) {
	root := repoRoot(t)
	tmp := t.TempDir()
	dashboardAddr := reserveLocalAddr(t)
	token := "restart-token"

	cfg := buildConfigYAML(configOptions{
		mode:            "strict",
		policyPath:      filepath.Join(root, "policy.default.yaml"),
		pricingPath:     filepath.Join(root, "pricing.json"),
		approvalTimeout: 1,
		costEnabled:     false,
		semanticEnabled: false,
	})
	cfg = strings.Replace(cfg, "console:\n  listen: \"\"\n  access_token: \"\"\n  auto_generate_token: false\n", fmt.Sprintf("console:\n  listen: %s\n  access_token: %s\n  auto_generate_token: false\n", yamlQuoted(dashboardAddr), yamlQuoted(token)), 1)
	cfg = strings.Replace(cfg, "audit:\n  sqlite_path: ./audit.db\n", fmt.Sprintf("audit:\n  sqlite_path: %s\n", yamlQuoted(filepath.Join(tmp, "audit.db"))), 1)

	proc := startSidecar(t, cfg)
	pidPath := managedPIDFilePathForTest(proc.configPath)
	oldPID := proc.cmd.Process.Pid
	defer func() {
		killProcessIfAliveFromPIDFile(t, pidPath)
		_ = proc.stdin.Close()
		if proc.cancelFunc != nil {
			proc.cancelFunc()
		}
		if proc.configPath != "" {
			_ = os.Remove(proc.configPath)
		}
		_ = os.Remove(pidPath)
	}()

	if err := waitDashboardReady(dashboardAddr, token, 20*time.Second); err != nil {
		t.Fatalf("dashboard not ready before restart: %v (stderr=%s)", err, proc.stderrBuf.String())
	}
	before := proc.callTool(t, "restart-before", "restart-flow-s1", "read_file", map[string]any{"path": "./README.md"})
	if msg := rpcErrorMessage(before); msg != "" {
		t.Fatalf("expected pre-restart tool call to pass, got %s", msg)
	}

	postDashboardJSON(t, dashboardAddr, token, "/api/restart", map[string]any{"reason": "integration_restart"})

	var newPID int
	waitForCondition(t, 20*time.Second, func() bool {
		pid, err := readPIDFileForTest(pidPath)
		if err != nil || pid <= 0 || pid == oldPID {
			return false
		}
		newPID = pid
		return pidAliveForTest(newPID)
	})
	waitForCondition(t, 20*time.Second, func() bool {
		return processExitedOrZombie(oldPID)
	})
	if err := waitDashboardReady(dashboardAddr, token, 20*time.Second); err != nil {
		t.Fatalf("dashboard not ready after restart: %v (new_pid=%d alive=%v stderr=%s)", err, newPID, pidAliveForTest(newPID), proc.stderrBuf.String())
	}

	system := fetchDashboardJSON(t, dashboardAddr, token, "/api/system")
	processInfo, ok := system["process"].(map[string]any)
	if !ok {
		t.Fatalf("expected process snapshot in /api/system, got %#v", system)
	}
	if got := intFromAny(processInfo["worker_pid"]); got != newPID {
		t.Fatalf("expected worker_pid=%d, got %#v", newPID, processInfo["worker_pid"])
	}
	if got := intFromAny(processInfo["previous_worker_pid"]); got != oldPID {
		t.Fatalf("expected previous_worker_pid=%d, got %#v", oldPID, processInfo["previous_worker_pid"])
	}
	if got := strings.TrimSpace(stringFromAny(processInfo["handoff_status"])); got != "replacement_active" {
		t.Fatalf("expected handoff_status=replacement_active, got %#v", processInfo["handoff_status"])
	}

	after := proc.callTool(t, "restart-after", "restart-flow-s1", "read_file", map[string]any{"path": "./README.md"})
	if msg := rpcErrorMessage(after); msg != "" {
		t.Fatalf("expected post-restart tool call to pass, got %s", msg)
	}
}

func waitDashboardReady(addr, token string, timeout time.Duration) error {
	client := &http.Client{Timeout: 2 * time.Second}
	url := "http://" + addr + "/readyz"
	deadline := time.Now().Add(timeout)
	last := "no response"
	for time.Now().Before(deadline) {
		req, err := http.NewRequest(http.MethodGet, url, nil)
		if err != nil {
			last = err.Error()
			time.Sleep(150 * time.Millisecond)
			continue
		}
		req.Header.Set("X-Access-Token", token)
		resp, err := client.Do(req)
		if err != nil {
			last = err.Error()
			time.Sleep(150 * time.Millisecond)
			continue
		}
		_ = resp.Body.Close()
		if resp.StatusCode == http.StatusOK {
			return nil
		}
		last = fmt.Sprintf("status=%d", resp.StatusCode)
		time.Sleep(150 * time.Millisecond)
	}
	return fmt.Errorf("timed out waiting for %s (%s)", url, last)
}

func waitForCondition(t *testing.T, timeout time.Duration, fn func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if fn() {
			return
		}
		time.Sleep(150 * time.Millisecond)
	}
	t.Fatalf("condition not satisfied within %s", timeout)
}

func postDashboardJSON(t *testing.T, addr, token, path string, payload map[string]any) {
	t.Helper()
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal dashboard payload: %v", err)
	}
	client := &http.Client{Timeout: 3 * time.Second}
	req, err := http.NewRequest(http.MethodPost, "http://"+addr+path, strings.NewReader(string(body)))
	if err != nil {
		t.Fatalf("new dashboard request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Access-Token", token)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("post dashboard request: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(resp.Body)
		t.Fatalf("expected 200 from restart API, got %d body=%s", resp.StatusCode, string(raw))
	}
}

func fetchDashboardJSON(t *testing.T, addr, token, path string) map[string]any {
	t.Helper()
	client := &http.Client{Timeout: 3 * time.Second}
	req, err := http.NewRequest(http.MethodGet, "http://"+addr+path, nil)
	if err != nil {
		t.Fatalf("new dashboard request: %v", err)
	}
	req.Header.Set("X-Access-Token", token)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("fetch dashboard json: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(resp.Body)
		t.Fatalf("expected 200 from %s, got %d body=%s", path, resp.StatusCode, string(raw))
	}
	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode dashboard body: %v", err)
	}
	return body
}

func managedPIDFilePathForTest(configPath string) string {
	absPath, err := filepath.Abs(configPath)
	if err != nil {
		absPath = configPath
	}
	sum := sha256.Sum256([]byte(absPath))
	return filepath.Join(os.TempDir(), fmt.Sprintf("indie-managed-%x.pid", sum[:6]))
}

func readPIDFileForTest(path string) (int, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(strings.TrimSpace(string(raw)))
}

func pidAliveForTest(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, syscall.Signal(0))
	return err == nil
}

func processExitedOrZombie(pid int) bool {
	if pid <= 0 {
		return true
	}
	cmd := exec.Command("ps", "-o", "state=", "-p", strconv.Itoa(pid))
	out, err := cmd.Output()
	if err != nil {
		return true
	}
	state := strings.TrimSpace(string(out))
	if state == "" {
		return true
	}
	return strings.HasPrefix(state, "Z")
}

func killProcessIfAliveFromPIDFile(t *testing.T, path string) {
	t.Helper()
	pid, err := readPIDFileForTest(path)
	if err != nil || pid <= 0 {
		return
	}
	if !pidAliveForTest(pid) {
		return
	}
	proc, err := os.FindProcess(pid)
	if err != nil {
		return
	}
	_ = proc.Kill()
	waitForCondition(t, 5*time.Second, func() bool { return !pidAliveForTest(pid) })
}

func intFromAny(value any) int {
	switch v := value.(type) {
	case float64:
		return int(v)
	case int:
		return v
	case int64:
		return int(v)
	case json.Number:
		n, _ := v.Int64()
		return int(n)
	default:
		return 0
	}
}

func stringFromAny(value any) string {
	s, _ := value.(string)
	return s
}

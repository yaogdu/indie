package runner

import (
	"bufio"
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"indie/internal/ulog"
)

const (
	restartNotifyFDEnv    = "INDIE_RESTART_NOTIFY_FD"
	managedPIDFileEnv     = "INDIE_PID_FILE"
	allowMultiWorkersEnv  = "INDIE_ALLOW_MULTI"
	restartReasonEnv      = "INDIE_RESTART_REASON"
	restartParentPIDEnv   = "INDIE_RESTART_PARENT_PID"
	restartRequestedAtEnv = "INDIE_RESTART_REQUESTED_AT"
	restartAccessTokenEnv = "INDIE_RESTART_ACCESS_TOKEN"
)

type managedPIDGuardOptions struct {
	Path          string
	SelfPID       int
	CheckInterval time.Duration
	IsPIDAlive    func(int) bool
}

type managedPIDOwnershipEvent struct {
	Path     string
	OwnerPID int
}

func managedPIDFilePath(configPath string) string {
	if path := strings.TrimSpace(os.Getenv(managedPIDFileEnv)); path != "" {
		return path
	}
	configPath = strings.TrimSpace(configPath)
	if configPath == "" {
		return ""
	}
	absPath, err := filepath.Abs(configPath)
	if err != nil {
		absPath = configPath
	}
	sum := sha256.Sum256([]byte(absPath))
	return filepath.Join(os.TempDir(), fmt.Sprintf("indie-managed-%x.pid", sum[:6]))
}

func allowMultiWorkersFromEnv() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(allowMultiWorkersEnv))) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

func writeManagedPIDFile(configPath string, pid int) error {
	path := managedPIDFilePath(configPath)
	return writeManagedPIDFilePath(path, pid)
}

func writeManagedPIDFilePath(path string, pid int) error {
	path = strings.TrimSpace(path)
	if path == "" || pid <= 0 {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(strconv.Itoa(pid)+"\n"), 0o644)
}

func writeManagedPIDFileFromEnv(pid int) error {
	return writeManagedPIDFile("", pid)
}

func readManagedPIDFile(path string) (int, error) {
	raw, err := os.ReadFile(strings.TrimSpace(path))
	if err != nil {
		return 0, err
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil {
		return 0, err
	}
	return pid, nil
}

func reconcileManagedPIDOwnership(path string, selfPID int, isPIDAlive func(int) bool) (managedPIDOwnershipEvent, bool, error) {
	path = strings.TrimSpace(path)
	if path == "" || selfPID <= 0 {
		return managedPIDOwnershipEvent{}, false, nil
	}
	if isPIDAlive == nil {
		isPIDAlive = pidAlive
	}
	ownerPID, err := readManagedPIDFile(path)
	if err != nil {
		if writeErr := writeManagedPIDFilePath(path, selfPID); writeErr != nil {
			return managedPIDOwnershipEvent{}, false, writeErr
		}
		return managedPIDOwnershipEvent{}, false, nil
	}
	if ownerPID == selfPID {
		return managedPIDOwnershipEvent{}, false, nil
	}
	if ownerPID <= 0 || !isPIDAlive(ownerPID) {
		if writeErr := writeManagedPIDFilePath(path, selfPID); writeErr != nil {
			return managedPIDOwnershipEvent{}, false, writeErr
		}
		return managedPIDOwnershipEvent{}, false, nil
	}
	return managedPIDOwnershipEvent{Path: path, OwnerPID: ownerPID}, true, nil
}

func watchManagedPIDOwnership(ctx context.Context, opts managedPIDGuardOptions) <-chan managedPIDOwnershipEvent {
	ch := make(chan managedPIDOwnershipEvent, 1)
	if allowMultiWorkersFromEnv() || strings.TrimSpace(opts.Path) == "" || opts.SelfPID <= 0 {
		close(ch)
		return ch
	}
	if opts.CheckInterval <= 0 {
		opts.CheckInterval = 750 * time.Millisecond
	}
	if opts.IsPIDAlive == nil {
		opts.IsPIDAlive = pidAlive
	}
	check := func() (managedPIDOwnershipEvent, bool) {
		event, lost, err := reconcileManagedPIDOwnership(opts.Path, opts.SelfPID, opts.IsPIDAlive)
		if err != nil {
			ulog.Warn("managed_pid_guard_error", "path", opts.Path, "error", err.Error())
			return managedPIDOwnershipEvent{}, false
		}
		return event, lost
	}
	go func() {
		defer close(ch)
		if event, lost := check(); lost {
			ch <- event
			return
		}
		ticker := time.NewTicker(opts.CheckInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if event, lost := check(); lost {
					ch <- event
					return
				}
			}
		}
	}()
	return ch
}

func signalGracefulRestartReadyFromEnv(pid int) error {
	fdText := strings.TrimSpace(os.Getenv(restartNotifyFDEnv))
	if fdText == "" || pid <= 0 {
		return nil
	}
	defer os.Unsetenv(restartNotifyFDEnv)
	fd, err := strconv.Atoi(fdText)
	if err != nil {
		return fmt.Errorf("parse restart notify fd: %w", err)
	}
	file := os.NewFile(uintptr(fd), "indie-restart-notify")
	if file == nil {
		return fmt.Errorf("restart notify pipe unavailable")
	}
	defer file.Close()
	_, err = fmt.Fprintf(file, "READY %d\n", pid)
	return err
}

func restartAccessTokenFallbackFromEnv() string {
	value := strings.TrimSpace(os.Getenv(restartAccessTokenEnv))
	_ = os.Unsetenv(restartAccessTokenEnv)
	return value
}

func restartMetadataFromEnv() (parentPID int, reason string, requestedAt time.Time) {
	reason = strings.TrimSpace(os.Getenv(restartReasonEnv))
	_ = os.Unsetenv(restartReasonEnv)
	if raw := strings.TrimSpace(os.Getenv(restartParentPIDEnv)); raw != "" {
		if pid, err := strconv.Atoi(raw); err == nil && pid > 0 {
			parentPID = pid
		}
	}
	_ = os.Unsetenv(restartParentPIDEnv)
	if raw := strings.TrimSpace(os.Getenv(restartRequestedAtEnv)); raw != "" {
		if ts, err := time.Parse(time.RFC3339Nano, raw); err == nil {
			requestedAt = ts.UTC()
		}
	}
	_ = os.Unsetenv(restartRequestedAtEnv)
	return parentPID, reason, requestedAt
}

func spawnGracefulRestart(reason, accessToken string, timeout time.Duration) (int, error) {
	execPath, err := os.Executable()
	if err != nil {
		return 0, fmt.Errorf("resolve executable: %w", err)
	}
	reader, writer, err := os.Pipe()
	if err != nil {
		return 0, fmt.Errorf("create restart pipe: %w", err)
	}
	cmd := exec.Command(execPath, os.Args[1:]...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.ExtraFiles = []*os.File{writer}
	env := append(os.Environ(),
		fmt.Sprintf("%s=%d", restartNotifyFDEnv, 3),
		fmt.Sprintf("%s=%s", restartReasonEnv, strings.TrimSpace(reason)),
		fmt.Sprintf("%s=%d", restartParentPIDEnv, os.Getpid()),
		fmt.Sprintf("%s=%s", restartRequestedAtEnv, time.Now().UTC().Format(time.RFC3339Nano)),
	)
	if token := strings.TrimSpace(accessToken); token != "" {
		env = append(env, fmt.Sprintf("%s=%s", restartAccessTokenEnv, token))
	}
	cmd.Env = env
	if err := cmd.Start(); err != nil {
		_ = reader.Close()
		_ = writer.Close()
		return 0, fmt.Errorf("start replacement worker: %w", err)
	}
	_ = writer.Close()
	go func() {
		_ = cmd.Wait()
	}()
	pid, err := waitForRestartReady(reader, timeout)
	if err != nil {
		_ = cmd.Process.Kill()
		return 0, err
	}
	return pid, nil
}

func waitForRestartReady(reader *os.File, timeout time.Duration) (int, error) {
	defer reader.Close()
	type result struct {
		pid int
		err error
	}
	resultCh := make(chan result, 1)
	go func() {
		scanner := bufio.NewScanner(reader)
		if !scanner.Scan() {
			if err := scanner.Err(); err != nil {
				resultCh <- result{err: fmt.Errorf("read restart ack: %w", err)}
				return
			}
			resultCh <- result{err: fmt.Errorf("replacement worker exited before ready")}
			return
		}
		line := strings.TrimSpace(scanner.Text())
		parts := strings.Fields(line)
		if len(parts) != 2 || parts[0] != "READY" {
			resultCh <- result{err: fmt.Errorf("unexpected restart ack: %q", line)}
			return
		}
		pid, err := strconv.Atoi(parts[1])
		if err != nil {
			resultCh <- result{err: fmt.Errorf("parse replacement pid: %w", err)}
			return
		}
		resultCh <- result{pid: pid}
	}()

	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	select {
	case res := <-resultCh:
		return res.pid, res.err
	case <-time.After(timeout):
		return 0, fmt.Errorf("replacement worker did not become ready within %s", timeout)
	}
}

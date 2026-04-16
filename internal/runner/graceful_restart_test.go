package runner

import (
	"bufio"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestWriteManagedPIDFileFromEnv(t *testing.T) {
	pidPath := filepath.Join(t.TempDir(), "indie.pid")
	t.Setenv(managedPIDFileEnv, pidPath)
	if err := writeManagedPIDFileFromEnv(43210); err != nil {
		t.Fatalf("write managed pid file: %v", err)
	}
	raw, err := os.ReadFile(pidPath)
	if err != nil {
		t.Fatalf("read pid file: %v", err)
	}
	if got := strings.TrimSpace(string(raw)); got != "43210" {
		t.Fatalf("expected pid 43210, got %q", got)
	}
}

func TestSignalGracefulRestartReadyFromEnv(t *testing.T) {
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}
	defer reader.Close()
	t.Cleanup(func() { _ = writer.Close() })

	t.Setenv(restartNotifyFDEnv, strconv.Itoa(int(writer.Fd())))
	if err := signalGracefulRestartReadyFromEnv(24680); err != nil {
		t.Fatalf("signal restart ready: %v", err)
	}
	line, err := bufio.NewReader(reader).ReadString('\n')
	if err != nil {
		t.Fatalf("read restart ack: %v", err)
	}
	if got := strings.TrimSpace(line); got != "READY 24680" {
		t.Fatalf("unexpected restart ack %q", got)
	}
}

func TestRestartAccessTokenFallbackFromEnv(t *testing.T) {
	t.Setenv(restartAccessTokenEnv, "restart-token")
	if got := restartAccessTokenFallbackFromEnv(); got != "restart-token" {
		t.Fatalf("expected restart-token, got %q", got)
	}
	if got := os.Getenv(restartAccessTokenEnv); got != "" {
		t.Fatalf("expected env to be cleared, got %q", got)
	}
}

func TestRestartMetadataFromEnv(t *testing.T) {
	ts := time.Now().UTC().Truncate(time.Second)
	t.Setenv(restartReasonEnv, "dashboard_manual_restart")
	t.Setenv(restartParentPIDEnv, "34567")
	t.Setenv(restartRequestedAtEnv, ts.Format(time.RFC3339Nano))
	pid, reason, requestedAt := restartMetadataFromEnv()
	if pid != 34567 {
		t.Fatalf("expected pid 34567, got %d", pid)
	}
	if reason != "dashboard_manual_restart" {
		t.Fatalf("unexpected reason %q", reason)
	}
	if !requestedAt.Equal(ts) {
		t.Fatalf("unexpected requestedAt %s", requestedAt)
	}
}

func TestLifecycleSnapshotIncludesRestartState(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	tracker := newLifecycleTracker(now)
	tracker.SetWorkerStart(111, now)
	tracker.MarkRestartRequested("manual", now.Add(1*time.Second))
	tracker.MarkRestartDraining("manual", 222, now.Add(2*time.Second))
	snap := tracker.Snapshot()
	if got := snap["worker_pid"]; got != 111 {
		t.Fatalf("expected worker_pid=111, got %#v", got)
	}
	if got := snap["handoff_status"]; got != "draining_old" {
		t.Fatalf("expected handoff_status=draining_old, got %#v", got)
	}
	if got := snap["replacement_worker_pid"]; got != 222 {
		t.Fatalf("expected replacement_worker_pid=222, got %#v", got)
	}
	events, ok := snap["handoff_events"].([]handoffEvent)
	if !ok {
		t.Fatalf("expected handoff_events slice, got %#v", snap["handoff_events"])
	}
	if len(events) != 2 {
		t.Fatalf("expected 2 handoff events, got %d", len(events))
	}
}

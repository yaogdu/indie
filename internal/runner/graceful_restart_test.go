package runner

import (
	"bufio"
	"context"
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

func TestManagedPIDFilePathFallsBackToTempWhenEnvMissing(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "indie.yaml")
	got := managedPIDFilePath(configPath)
	wantPrefix := filepath.Clean(os.TempDir()) + string(os.PathSeparator)
	if !strings.HasPrefix(filepath.Clean(got), wantPrefix) {
		t.Fatalf("expected temp-dir pid path, got %q", got)
	}
	if !strings.HasSuffix(got, ".pid") {
		t.Fatalf("expected .pid suffix, got %q", got)
	}
}

func TestReconcileManagedPIDOwnershipReclaimsStaleOwner(t *testing.T) {
	pidPath := filepath.Join(t.TempDir(), "indie.pid")
	if err := os.WriteFile(pidPath, []byte("222\n"), 0o644); err != nil {
		t.Fatalf("seed pid file: %v", err)
	}
	event, lost, err := reconcileManagedPIDOwnership(pidPath, 111, func(int) bool { return false })
	if err != nil {
		t.Fatalf("reconcile ownership: %v", err)
	}
	if lost {
		t.Fatalf("expected stale owner to be reclaimed, got lost event %+v", event)
	}
	raw, err := os.ReadFile(pidPath)
	if err != nil {
		t.Fatalf("read pid file: %v", err)
	}
	if got := strings.TrimSpace(string(raw)); got != "111" {
		t.Fatalf("expected pid file to be reclaimed by 111, got %q", got)
	}
}

func TestReconcileManagedPIDOwnershipDetectsLiveOwner(t *testing.T) {
	pidPath := filepath.Join(t.TempDir(), "indie.pid")
	if err := os.WriteFile(pidPath, []byte("222\n"), 0o644); err != nil {
		t.Fatalf("seed pid file: %v", err)
	}
	event, lost, err := reconcileManagedPIDOwnership(pidPath, 111, func(pid int) bool { return pid == 222 })
	if err != nil {
		t.Fatalf("reconcile ownership: %v", err)
	}
	if !lost {
		t.Fatalf("expected live owner to supersede current worker")
	}
	if event.OwnerPID != 222 {
		t.Fatalf("expected owner pid 222, got %+v", event)
	}
}

func TestWatchManagedPIDOwnershipEmitsSupersededEvent(t *testing.T) {
	pidPath := filepath.Join(t.TempDir(), "indie.pid")
	if err := os.WriteFile(pidPath, []byte("222\n"), 0o644); err != nil {
		t.Fatalf("seed pid file: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ch := watchManagedPIDOwnership(ctx, managedPIDGuardOptions{
		Path:          pidPath,
		SelfPID:       111,
		CheckInterval: 5 * time.Millisecond,
		IsPIDAlive:    func(pid int) bool { return pid == 222 },
	})
	select {
	case event, ok := <-ch:
		if !ok {
			t.Fatalf("expected superseded event, channel closed")
		}
		if event.OwnerPID != 222 {
			t.Fatalf("expected owner pid 222, got %+v", event)
		}
	case <-time.After(250 * time.Millisecond):
		t.Fatal("timed out waiting for managed pid guard event")
	}
}

func TestWatchManagedPIDOwnershipSkipsWhenAllowMulti(t *testing.T) {
	t.Setenv(allowMultiWorkersEnv, "1")
	pidPath := filepath.Join(t.TempDir(), "indie.pid")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ch := watchManagedPIDOwnership(ctx, managedPIDGuardOptions{
		Path:          pidPath,
		SelfPID:       111,
		CheckInterval: 5 * time.Millisecond,
		IsPIDAlive:    func(int) bool { return true },
	})
	select {
	case _, ok := <-ch:
		if ok {
			t.Fatal("expected watcher to close immediately when allow-multi is enabled")
		}
	case <-time.After(50 * time.Millisecond):
		t.Fatal("expected watcher to close immediately")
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

package approval

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"indie/internal/model"
)

func TestCreateNoTimeoutKeepsPending(t *testing.T) {
	s := NewStore()
	defer s.Close()

	call := &model.ToolCall{
		RequestID: "req-no-timeout",
		SessionID: "s1",
		ToolName:  "shell_exec",
	}
	p, err := s.Create(call, "SEC-004", 0)
	if err != nil {
		t.Fatalf("create pending: %v", err)
	}
	if !p.ExpiresAt.IsZero() {
		t.Fatalf("expected zero expires_at for no-timeout mode")
	}

	items := s.ListPending(10)
	if len(items) != 1 {
		t.Fatalf("expected 1 pending item, got %d", len(items))
	}
	if items[0].RequestID != p.RequestID {
		t.Fatalf("unexpected pending request id: %s", items[0].RequestID)
	}
}

func TestWaitNoTimeoutResolvedManually(t *testing.T) {
	s := NewStore()
	defer s.Close()

	call := &model.ToolCall{
		RequestID: "req-manual",
		SessionID: "s2",
		ToolName:  "shell_exec",
	}
	p, err := s.Create(call, "SEC-004", 0)
	if err != nil {
		t.Fatalf("create pending: %v", err)
	}

	type waitResult struct {
		d   model.Decision
		err error
	}
	ch := make(chan waitResult, 1)
	go func() {
		d, _, err := s.Wait(p.RequestID, 0)
		ch <- waitResult{d: d, err: err}
	}()

	time.Sleep(30 * time.Millisecond)
	if _, err := s.Resolve(p.RequestID, p.Nonce, model.Allow); err != nil {
		t.Fatalf("resolve pending: %v", err)
	}

	select {
	case got := <-ch:
		if got.err != nil {
			t.Fatalf("wait returned error: %v", got.err)
		}
		if got.d != model.Allow {
			t.Fatalf("unexpected decision: %s", got.d)
		}
	case <-time.After(1 * time.Second):
		t.Fatalf("wait did not unblock after manual resolve")
	}
}

func TestPersistentStoreRestoresPendingAndHistory(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "approval.db")

	s1, err := NewStoreWithSQLite(dbPath)
	if err != nil {
		t.Fatalf("new persistent store: %v", err)
	}

	pendingCall := &model.ToolCall{
		RequestID: "req-pending",
		SessionID: "s-pending",
		ToolName:  "shell_exec",
	}
	p, err := s1.Create(pendingCall, "SEC-004", 0)
	if err != nil {
		t.Fatalf("create pending: %v", err)
	}

	historyCall := &model.ToolCall{
		RequestID: "req-history",
		SessionID: "s-history",
		ToolName:  "shell_exec",
	}
	h, err := s1.Create(historyCall, "SEC-004", 0)
	if err != nil {
		t.Fatalf("create history request: %v", err)
	}
	if _, err := s1.Resolve(h.RequestID, h.Nonce, model.Allow); err != nil {
		t.Fatalf("resolve history request: %v", err)
	}
	s1.Close()

	if _, err := os.Stat(dbPath); err != nil {
		t.Fatalf("expected sqlite file to exist: %v", err)
	}

	s2, err := NewStoreWithSQLite(dbPath)
	if err != nil {
		t.Fatalf("reopen persistent store: %v", err)
	}
	defer s2.Close()

	pendingItems := s2.ListPending(10)
	if len(pendingItems) != 1 {
		t.Fatalf("expected 1 restored pending item, got %d", len(pendingItems))
	}
	if pendingItems[0].RequestID != p.RequestID {
		t.Fatalf("unexpected restored pending request id: %s", pendingItems[0].RequestID)
	}

	historyItems := s2.ListHistory(10)
	if len(historyItems) == 0 {
		t.Fatalf("expected non-empty approval history")
	}
	foundHistory := false
	for _, item := range historyItems {
		if item.RequestID == h.RequestID && item.Status == StatusApproved {
			foundHistory = true
			break
		}
	}
	if !foundHistory {
		t.Fatalf("expected restored history item for %s", h.RequestID)
	}
}

func TestQueryHistoryFilters(t *testing.T) {
	s := NewStore()
	defer s.Close()

	makeResolved := func(reqID string, decision model.Decision) Pending {
		t.Helper()
		call := &model.ToolCall{
			RequestID: reqID,
			SessionID: "s-" + reqID,
			ToolName:  "shell_exec",
		}
		p, err := s.Create(call, "SEC-004", 0)
		if err != nil {
			t.Fatalf("create %s: %v", reqID, err)
		}
		resolved, err := s.Resolve(p.RequestID, p.Nonce, decision)
		if err != nil {
			t.Fatalf("resolve %s: %v", reqID, err)
		}
		return resolved
	}

	approved := makeResolved("req-approved", model.Allow)
	time.Sleep(20 * time.Millisecond)
	denied := makeResolved("req-denied", model.Deny)
	_, _ = s.Create(&model.ToolCall{
		RequestID: "req-pending",
		SessionID: "s-pending",
		ToolName:  "shell_exec",
	}, "SEC-004", 0)

	approvedOnly := s.QueryHistory(HistoryFilter{
		Limit:    10,
		Statuses: []Status{StatusApproved},
	})
	if len(approvedOnly) != 1 {
		t.Fatalf("expected exactly one approved item, got %d", len(approvedOnly))
	}
	if approvedOnly[0].RequestID != approved.RequestID {
		t.Fatalf("unexpected approved request id: %s", approvedOnly[0].RequestID)
	}

	windowItems := s.QueryHistory(HistoryFilter{
		Limit:       10,
		UpdatedFrom: denied.UpdatedAt.Add(-5 * time.Millisecond),
		UpdatedTo:   denied.UpdatedAt.Add(5 * time.Millisecond),
	})
	if len(windowItems) != 1 {
		t.Fatalf("expected one item in time window, got %d", len(windowItems))
	}
	if windowItems[0].RequestID != denied.RequestID {
		t.Fatalf("unexpected request in time window: %s", windowItems[0].RequestID)
	}

	invalidRange := s.QueryHistory(HistoryFilter{
		Limit:       10,
		UpdatedFrom: denied.UpdatedAt,
		UpdatedTo:   denied.UpdatedAt.Add(-1 * time.Second),
	})
	if len(invalidRange) != 0 {
		t.Fatalf("expected empty result for invalid range, got %d", len(invalidRange))
	}
}

func TestPersistentStoreCreatesParentDirectory(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "nested", "state", "approval.db")

	s, err := NewStoreWithSQLite(dbPath)
	if err != nil {
		t.Fatalf("new persistent store with nested path: %v", err)
	}
	defer s.Close()

	if _, err := os.Stat(dbPath); err != nil {
		t.Fatalf("expected sqlite file to exist at nested path: %v", err)
	}
}

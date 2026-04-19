package audit

import (
	"context"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"indie/internal/model"
)

func BenchmarkAuditWriteLatency(b *testing.B) {
	logger, err := NewLogger(filepath.Join(b.TempDir(), "audit.db"), 128, 1, 1)
	if err != nil {
		b.Fatalf("new logger: %v", err)
	}
	defer func() { _ = logger.Close(context.Background()) }()

	event := model.AuditEvent{
		Timestamp: time.Now().UTC(),
		RequestID: "bench-audit",
		SessionID: "bench-session",
		Method:    "tools/call",
		ToolName:  "read_file",
		Decision:  model.Allow,
		Reason:    "SEC-ALLOW-000",
		Channel:   model.ChannelLIPC,
		Direction: model.DirectionRequest,
		Repo:      "/workspace/repo",
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		event.RequestID = "bench-audit-" + strconv.Itoa(i)
		event.Timestamp = time.Now().UTC()
		if err := logger.insert(event); err != nil {
			b.Fatalf("insert audit event: %v", err)
		}
	}
}

package session

import (
	"fmt"
	"sync/atomic"
	"testing"
	"time"
)

const benchmarkSessionSetSize = 256

func BenchmarkConcurrentSessionRecord(b *testing.B) {
	store := NewStore(Options{
		Window:          5 * time.Minute,
		TTL:             30 * time.Minute,
		MaxSessions:     2048,
		MaxEventsWindow: 1024,
	})
	defer store.Close()

	var seq atomic.Uint64
	b.ReportAllocs()
	b.SetParallelism(8)
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			n := seq.Add(1)
			sessionID := fmt.Sprintf("bench-s-%03d", int(n)%benchmarkSessionSetSize)
			ctx := store.Record(sessionID, "read_file", fmt.Sprintf("/workspace/file-%d", n%32), n%7 == 0, time.Now())
			if ctx == nil || ctx.SessionID == "" {
				b.Fatalf("expected session context for %s", sessionID)
			}
		}
	})
	b.StopTimer()
	b.ReportMetric(float64(benchmarkSessionSetSize), "active_sessions")
}

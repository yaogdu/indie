package metrics

import (
	"sync/atomic"
	"time"
)

type EventType int

const (
	EventToolCall EventType = iota
	EventDenied
	EventPendingInc
	EventPendingDec
)

type Snapshot struct {
	Timestamp    time.Time `json:"timestamp"`
	QPS          float64   `json:"qps"`
	DenyRate     float64   `json:"deny_rate"`
	Pending      int64     `json:"pending"`
	MTTA         float64   `json:"mtta_seconds"`
	Processed24h int64     `json:"processed_24h"`
}

type Engine struct {
	qps10      *slidingCounter
	total60    *slidingCounter
	total24h   *slidingCounter
	denied60   *slidingCounter
	approveCnt *slidingCounter
	approveMs  *slidingCounter
	pending    atomic.Int64
}

func NewEngine() *Engine {
	return &Engine{
		qps10:      newSlidingCounter(10),
		total60:    newSlidingCounter(60),
		total24h:   newSlidingCounter(24 * 60 * 60),
		denied60:   newSlidingCounter(60),
		approveCnt: newSlidingCounter(900), // 15m
		approveMs:  newSlidingCounter(900),
	}
}

func (e *Engine) Observe(event EventType) {
	now := time.Now()
	switch event {
	case EventToolCall:
		e.qps10.Add(now, 1)
		e.total60.Add(now, 1)
		e.total24h.Add(now, 1)
	case EventDenied:
		e.denied60.Add(now, 1)
	case EventPendingInc:
		e.pending.Add(1)
	case EventPendingDec:
		e.pending.Add(-1)
	}
}

func (e *Engine) ObserveApprovalLatency(d time.Duration) {
	ms := d.Milliseconds()
	if ms < 0 {
		ms = 0
	}
	now := time.Now()
	e.approveCnt.Add(now, 1)
	e.approveMs.Add(now, ms)
}

func (e *Engine) Snapshot() Snapshot {
	now := time.Now()
	total10 := e.qps10.Sum(now)
	total60 := e.total60.Sum(now)
	total24h := e.total24h.Sum(now)
	deny60 := e.denied60.Sum(now)
	apCnt := e.approveCnt.Sum(now)
	apMs := e.approveMs.Sum(now)

	var denyRate float64
	if total60 > 0 {
		denyRate = float64(deny60) / float64(total60) * 100
	}

	var mtta float64
	if apCnt > 0 {
		mtta = float64(apMs) / float64(apCnt) / 1000
	}

	return Snapshot{
		Timestamp:    now,
		QPS:          float64(total10) / 10.0,
		DenyRate:     denyRate,
		Pending:      e.pending.Load(),
		MTTA:         mtta,
		Processed24h: total24h,
	}
}

type slidingCounter struct {
	window int64
	stamps []int64
	counts []int64
}

func newSlidingCounter(windowSec int64) *slidingCounter {
	return &slidingCounter{
		window: windowSec,
		stamps: make([]int64, windowSec),
		counts: make([]int64, windowSec),
	}
}

func (s *slidingCounter) Add(t time.Time, n int64) {
	sec := t.Unix()
	idx := sec % s.window

	for {
		i := int(idx)
		stamp := atomic.LoadInt64(&s.stamps[i])
		if stamp == sec {
			atomic.AddInt64(&s.counts[i], n)
			return
		}
		if atomic.CompareAndSwapInt64(&s.stamps[i], stamp, sec) {
			atomic.StoreInt64(&s.counts[i], 0)
			atomic.AddInt64(&s.counts[i], n)
			return
		}
	}
}

func (s *slidingCounter) Sum(t time.Time) int64 {
	now := t.Unix()
	minStamp := now - s.window + 1
	var total int64
	for i := int64(0); i < s.window; i++ {
		stamp := atomic.LoadInt64(&s.stamps[i])
		if stamp < minStamp || stamp > now {
			continue
		}
		total += atomic.LoadInt64(&s.counts[i])
	}
	return total
}

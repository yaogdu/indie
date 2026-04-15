package metrics

import (
	"sync/atomic"
	"time"

	"indie/internal/model"
)

type EventType int

const (
	EventToolCall EventType = iota
	EventDenied
	EventPendingInc
	EventPendingDec
)

type Snapshot struct {
	Timestamp    time.Time                   `json:"timestamp"`
	QPS          float64                     `json:"qps"`
	DenyRate     float64                     `json:"deny_rate"`
	Pending      int64                       `json:"pending"`
	MTTA         float64                     `json:"mtta_seconds"`
	Processed24h int64                       `json:"processed_24h"`
	Channels     map[string]ChannelSnapshot  `json:"channels,omitempty"`
}

type ChannelSnapshot struct {
	QPS          float64 `json:"qps"`
	DenyRate     float64 `json:"deny_rate"`
	Processed24h int64   `json:"processed_24h"`
	Denied60     int64   `json:"denied_60"`
	Total60      int64   `json:"total_60"`
}

type Engine struct {
	qps10      *slidingCounter
	total60    *slidingCounter
	total24h   *slidingCounter
	denied60   *slidingCounter
	approveCnt *slidingCounter
	approveMs  *slidingCounter
	pending    atomic.Int64
	channels   map[model.TrafficChannel]*channelCounters
}

type channelCounters struct {
	qps10    *slidingCounter
	total60  *slidingCounter
	total24h *slidingCounter
	denied60 *slidingCounter
}

func NewEngine() *Engine {
	return &Engine{
		qps10:      newSlidingCounter(10),
		total60:    newSlidingCounter(60),
		total24h:   newSlidingCounter(24 * 60 * 60),
		denied60:   newSlidingCounter(60),
		approveCnt: newSlidingCounter(900), // 15m
		approveMs:  newSlidingCounter(900),
		channels: map[model.TrafficChannel]*channelCounters{
			model.ChannelLIPC:      newChannelCounters(),
			model.ChannelLHTTP:     newChannelCounters(),
			model.ChannelCHTTPS:    newChannelCounters(),
			model.ChannelHostGuard: newChannelCounters(),
		},
	}
}

func newChannelCounters() *channelCounters {
	return &channelCounters{
		qps10:    newSlidingCounter(10),
		total60:  newSlidingCounter(60),
		total24h: newSlidingCounter(24 * 60 * 60),
		denied60: newSlidingCounter(60),
	}
}

func (e *Engine) Observe(event EventType) {
	now := time.Now()
	switch event {
	case EventToolCall:
		e.observeToolCallGlobal(now)
	case EventDenied:
		e.denied60.Add(now, 1)
	case EventPendingInc:
		e.pending.Add(1)
	case EventPendingDec:
		e.pending.Add(-1)
	}
}

func (e *Engine) ObserveChannelCall(channel model.TrafficChannel) {
	now := time.Now()
	e.observeToolCallGlobal(now)
	if c := e.channelCounters(channel); c != nil {
		c.qps10.Add(now, 1)
		c.total60.Add(now, 1)
		c.total24h.Add(now, 1)
	}
}

func (e *Engine) ObserveChannelDenied(channel model.TrafficChannel) {
	now := time.Now()
	e.denied60.Add(now, 1)
	if c := e.channelCounters(channel); c != nil {
		c.denied60.Add(now, 1)
	}
}

func (e *Engine) observeToolCallGlobal(now time.Time) {
	e.qps10.Add(now, 1)
	e.total60.Add(now, 1)
	e.total24h.Add(now, 1)
}

func (e *Engine) channelCounters(channel model.TrafficChannel) *channelCounters {
	if c, ok := e.channels[channel]; ok {
		return c
	}
	return nil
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

	channels := make(map[string]ChannelSnapshot, len(e.channels))
	for channel, counters := range e.channels {
		if counters == nil {
			continue
		}
		total60Channel := counters.total60.Sum(now)
		deny60Channel := counters.denied60.Sum(now)
		processed24h := counters.total24h.Sum(now)
		var denyRateChannel float64
		if total60Channel > 0 {
			denyRateChannel = float64(deny60Channel) / float64(total60Channel) * 100
		}
		channels[string(channel)] = ChannelSnapshot{
			QPS:          float64(counters.qps10.Sum(now)) / 10.0,
			DenyRate:     denyRateChannel,
			Processed24h: processed24h,
			Denied60:     deny60Channel,
			Total60:      total60Channel,
		}
	}

	return Snapshot{
		Timestamp:    now,
		QPS:          float64(total10) / 10.0,
		DenyRate:     denyRate,
		Pending:      e.pending.Load(),
		MTTA:         mtta,
		Processed24h: total24h,
		Channels:     channels,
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

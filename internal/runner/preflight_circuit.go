package runner

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"

	"indie/internal/model"
)

type preflightCircuit struct {
	mu sync.Mutex

	timeoutStreak  int
	windowStart    time.Time
	escalatedUntil time.Time
}

func newPreflightCircuit() *preflightCircuit {
	return &preflightCircuit{}
}

type preflightState struct {
	TimeoutStreak  int
	Escalated      bool
	EscalatedUntil time.Time
	Recovered      bool
	EscalatedNow   bool
}

func (p *preflightCircuit) OnTick(now time.Time) preflightState {
	p.mu.Lock()
	defer p.mu.Unlock()
	state := preflightState{
		TimeoutStreak:  p.timeoutStreak,
		Escalated:      !p.escalatedUntil.IsZero() && now.Before(p.escalatedUntil),
		EscalatedUntil: p.escalatedUntil,
	}
	if !p.escalatedUntil.IsZero() && now.After(p.escalatedUntil) {
		p.escalatedUntil = time.Time{}
		p.timeoutStreak = 0
		p.windowStart = time.Time{}
		state.Recovered = true
		state.Escalated = false
		state.TimeoutStreak = 0
		state.EscalatedUntil = time.Time{}
	}
	return state
}

func (p *preflightCircuit) OnTimeout(now time.Time) preflightState {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.windowStart.IsZero() || now.Sub(p.windowStart) > 10*time.Minute {
		p.windowStart = now
		p.timeoutStreak = 0
	}
	p.timeoutStreak++
	state := preflightState{
		TimeoutStreak:  p.timeoutStreak,
		EscalatedUntil: p.escalatedUntil,
	}
	if p.timeoutStreak >= 5 {
		p.escalatedUntil = now.Add(300 * time.Second)
		state.EscalatedNow = true
	}
	state.Escalated = !p.escalatedUntil.IsZero() && now.Before(p.escalatedUntil)
	state.EscalatedUntil = p.escalatedUntil
	return state
}

func (p *preflightCircuit) OnSuccess(now time.Time) preflightState {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.timeoutStreak = 0
	p.windowStart = time.Time{}
	state := preflightState{
		Escalated:      !p.escalatedUntil.IsZero() && now.Before(p.escalatedUntil),
		EscalatedUntil: p.escalatedUntil,
	}
	return state
}

func shouldRunPreflight(call *model.ToolCall) bool {
	action := classifyInterceptAction(call)
	return action == interceptActionWrite
}

func runPreflightScanner(ctx context.Context, call *model.ToolCall) error {
	if call == nil {
		return nil
	}
	// Test/fault hook: callers can supply preflight_sleep_ms to simulate scanner latency.
	delay := extractPreflightSleep(call)
	if delay > 0 {
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
		}
	}
	payload := strings.ToLower(call.Resource + " " + string(call.Arguments) + " " + string(call.Params))
	if strings.Contains(payload, "sk-") || strings.Contains(payload, "akia") {
		return errors.New("PREFLIGHT_SECRET_DETECTED")
	}
	return nil
}

func extractPreflightSleep(call *model.ToolCall) time.Duration {
	for _, raw := range []json.RawMessage{call.Arguments, call.Params} {
		var obj map[string]any
		if len(raw) == 0 || json.Unmarshal(raw, &obj) != nil {
			continue
		}
		if v, ok := obj["preflight_sleep_ms"]; ok {
			switch n := v.(type) {
			case float64:
				if n > 0 {
					return time.Duration(n) * time.Millisecond
				}
			case int:
				if n > 0 {
					return time.Duration(n) * time.Millisecond
				}
			}
		}
	}
	return 0
}

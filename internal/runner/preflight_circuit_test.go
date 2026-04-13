package runner

import (
	"testing"
	"time"
)

func TestPreflightCircuitEscalationAndRecovery(t *testing.T) {
	c := newPreflightCircuit()
	now := time.Now().UTC()
	for i := 0; i < 4; i++ {
		st := c.OnTimeout(now.Add(time.Duration(i) * time.Second))
		if st.Escalated {
			t.Fatalf("unexpected escalation before threshold at i=%d", i)
		}
	}
	st := c.OnTimeout(now.Add(5 * time.Second))
	if !st.Escalated || !st.EscalatedNow {
		t.Fatalf("expected escalation on 5th timeout, got %+v", st)
	}
	if st.EscalatedUntil.IsZero() {
		t.Fatalf("expected escalation deadline")
	}
	tick := c.OnTick(st.EscalatedUntil.Add(1 * time.Second))
	if !tick.Recovered || tick.Escalated {
		t.Fatalf("expected recovered state after cooldown, got %+v", tick)
	}
}

func TestPreflightCircuitSuccessResetsStreak(t *testing.T) {
	c := newPreflightCircuit()
	now := time.Now()
	_ = c.OnTimeout(now)
	_ = c.OnTimeout(now.Add(1 * time.Second))
	st := c.OnSuccess(now.Add(2 * time.Second))
	if st.TimeoutStreak != 0 {
		t.Fatalf("expected streak reset to 0")
	}
}

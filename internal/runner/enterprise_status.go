package runner

import (
	"sync"
	"time"
)

type enterpriseStatusTracker struct {
	mu sync.RWMutex

	enabled bool

	controlLink controlLinkStatus
	policy      policyPackageStatus
	outbox      outboxStatus
	intercept   interceptOnlyStatus
	preflight   preflightCircuitStatus
}

type controlLinkStatus struct {
	Enabled       bool   `json:"enabled"`
	Connected     bool   `json:"connected"`
	Endpoint      string `json:"endpoint,omitempty"`
	LastConnectAt string `json:"last_connect_at,omitempty"`
	LastError     string `json:"last_error,omitempty"`
	LastHeartbeat string `json:"last_heartbeat,omitempty"`
}

type policyPackageStatus struct {
	ActiveVersion string `json:"active_version,omitempty"`
	LastJTI       string `json:"last_jti,omitempty"`
	LastAppliedAt string `json:"last_applied_at,omitempty"`
	LastRejected  string `json:"last_rejected,omitempty"`
	LastClockSkew string `json:"last_clock_skew_warn_at,omitempty"`
}

type outboxStatus struct {
	Depth         int    `json:"depth"`
	PendingBytes  int64  `json:"pending_bytes"`
	RetryCount    int64  `json:"retry_count"`
	OverflowCount int64  `json:"overflow_count"`
	LastAckAt     string `json:"last_ack_at,omitempty"`
}

type interceptOnlyStatus struct {
	Enabled       bool   `json:"enabled"`
	Reason        string `json:"reason,omitempty"`
	Since         string `json:"since,omitempty"`
	AutoRecoverAt string `json:"auto_recover_at,omitempty"`
}

type preflightCircuitStatus struct {
	TimeoutStreak  int    `json:"timeout_streak"`
	Escalated      bool   `json:"escalated"`
	EscalatedUntil string `json:"escalated_until,omitempty"`
	LastTransition string `json:"last_transition,omitempty"`
}

func newEnterpriseStatusTracker(enabled bool) *enterpriseStatusTracker {
	return &enterpriseStatusTracker{
		enabled: enabled,
		controlLink: controlLinkStatus{
			Enabled: enabled,
		},
		intercept: interceptOnlyStatus{},
	}
}

func (t *enterpriseStatusTracker) Snapshot() map[string]any {
	if t == nil {
		return map[string]any{"enabled": false}
	}
	t.mu.RLock()
	defer t.mu.RUnlock()
	return map[string]any{
		"enabled":      t.enabled,
		"control_link": t.controlLink,
		"policy":       t.policy,
		"outbox":       t.outbox,
		"intercept":    t.intercept,
		"preflight":    t.preflight,
	}
}

func (t *enterpriseStatusTracker) SetControlConnected(endpoint string, now time.Time) {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.controlLink.Enabled = t.enabled
	t.controlLink.Connected = true
	t.controlLink.Endpoint = endpoint
	t.controlLink.LastConnectAt = now.UTC().Format(time.RFC3339)
	t.controlLink.LastError = ""
}

func (t *enterpriseStatusTracker) SetControlDisconnected(err error, now time.Time) {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.controlLink.Connected = false
	if err != nil {
		t.controlLink.LastError = err.Error()
	}
	t.controlLink.LastHeartbeat = now.UTC().Format(time.RFC3339)
}

func (t *enterpriseStatusTracker) SetControlHeartbeat(now time.Time) {
	if t == nil {
		return
	}
	t.mu.Lock()
	t.controlLink.LastHeartbeat = now.UTC().Format(time.RFC3339)
	t.mu.Unlock()
}

func (t *enterpriseStatusTracker) SetPolicyApplied(version, jti string, now time.Time) {
	if t == nil {
		return
	}
	t.mu.Lock()
	t.policy.ActiveVersion = version
	t.policy.LastJTI = jti
	t.policy.LastAppliedAt = now.UTC().Format(time.RFC3339)
	t.policy.LastRejected = ""
	t.mu.Unlock()
}

func (t *enterpriseStatusTracker) SetPolicyRejected(reason string, now time.Time) {
	if t == nil {
		return
	}
	t.mu.Lock()
	t.policy.LastRejected = reason
	t.policy.LastClockSkew = now.UTC().Format(time.RFC3339)
	t.mu.Unlock()
}

func (t *enterpriseStatusTracker) SetOutbox(depth int, pendingBytes int64, retries int64, overflow int64, ackAt time.Time) {
	if t == nil {
		return
	}
	t.mu.Lock()
	t.outbox.Depth = depth
	t.outbox.PendingBytes = pendingBytes
	t.outbox.RetryCount = retries
	t.outbox.OverflowCount = overflow
	if !ackAt.IsZero() {
		t.outbox.LastAckAt = ackAt.UTC().Format(time.RFC3339)
	}
	t.mu.Unlock()
}

func (t *enterpriseStatusTracker) SetIntercept(enabled bool, reason string, now time.Time, autoRecoverAt time.Time) {
	if t == nil {
		return
	}
	t.mu.Lock()
	t.intercept.Enabled = enabled
	t.intercept.Reason = reason
	if enabled {
		t.intercept.Since = now.UTC().Format(time.RFC3339)
		if !autoRecoverAt.IsZero() {
			t.intercept.AutoRecoverAt = autoRecoverAt.UTC().Format(time.RFC3339)
		}
	} else {
		t.intercept.Since = ""
		t.intercept.AutoRecoverAt = ""
	}
	t.mu.Unlock()
}

func (t *enterpriseStatusTracker) SetPreflight(timeoutStreak int, escalated bool, escalatedUntil time.Time, transition string, now time.Time) {
	if t == nil {
		return
	}
	t.mu.Lock()
	t.preflight.TimeoutStreak = timeoutStreak
	t.preflight.Escalated = escalated
	if escalated && !escalatedUntil.IsZero() {
		t.preflight.EscalatedUntil = escalatedUntil.UTC().Format(time.RFC3339)
	} else {
		t.preflight.EscalatedUntil = ""
	}
	if transition != "" {
		t.preflight.LastTransition = now.UTC().Format(time.RFC3339) + ":" + transition
	}
	t.mu.Unlock()
}

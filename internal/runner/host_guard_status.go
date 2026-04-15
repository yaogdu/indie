package runner

import (
	"strings"
	"sync"
	"time"

	"indie/internal/config"
	"indie/internal/hostguard"
)

type hostGuardStatusTracker struct {
	mu sync.RWMutex

	enabled    bool
	supported  bool
	platform   string
	tier       string
	mode       string
	coverage   string
	privileged bool
	lastError  string
	lastEvent  time.Time
}

func newHostGuardStatusTracker(enabled bool, supported bool, platform, tier, mode, coverage string, privileged bool) *hostGuardStatusTracker {
	return &hostGuardStatusTracker{
		enabled:    enabled,
		supported:  supported,
		platform:   strings.TrimSpace(platform),
		tier:       strings.TrimSpace(tier),
		mode:       strings.TrimSpace(mode),
		coverage:   strings.TrimSpace(coverage),
		privileged: privileged,
	}
}

func (t *hostGuardStatusTracker) SetLastError(err string) {
	if t == nil {
		return
	}
	t.mu.Lock()
	t.lastError = strings.TrimSpace(err)
	t.mu.Unlock()
}

func (t *hostGuardStatusTracker) ClearLastError() {
	if t == nil {
		return
	}
	t.mu.Lock()
	t.lastError = ""
	t.mu.Unlock()
}

func (t *hostGuardStatusTracker) MarkEvent(at time.Time) {
	if t == nil {
		return
	}
	if at.IsZero() {
		at = time.Now()
	}
	t.mu.Lock()
	t.lastEvent = at.UTC()
	t.mu.Unlock()
}

func (t *hostGuardStatusTracker) ApplyRuntimeConfig(cfg config.HostGuardConfig, supported, privileged bool, platform string) {
	if t == nil {
		return
	}
	platform = strings.TrimSpace(platform)
	if platform == "" {
		platform = t.platform
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.enabled = cfg.Enabled
	t.supported = supported
	t.platform = platform
	t.tier = hostguard.NormalizeTier(cfg.Tier)
	t.mode = hostguard.NormalizeMode(cfg.Mode)
	t.privileged = privileged
	t.coverage = hostguard.CoverageMode(t.tier, t.mode, supported, privileged)
	if t.enabled && !t.supported && strings.TrimSpace(t.lastError) == "" {
		t.lastError = "host_guard unsupported on this platform"
	}
	if !t.enabled {
		t.lastError = ""
	}
}

func (t *hostGuardStatusTracker) Snapshot() map[string]any {
	if t == nil {
		return map[string]any{
			"enabled": false,
		}
	}
	t.mu.RLock()
	defer t.mu.RUnlock()
	lastEvent := ""
	if !t.lastEvent.IsZero() {
		lastEvent = t.lastEvent.Format(time.RFC3339)
	}
	return map[string]any{
		"enabled":        t.enabled,
		"supported":      t.supported,
		"platform":       t.platform,
		"tier":           t.tier,
		"mode":           t.mode,
		"coverage":       t.coverage,
		"privileged":     t.privileged,
		"last_error":     t.lastError,
		"last_event_at":  lastEvent,
		"runtime_status": t.coverage,
	}
}

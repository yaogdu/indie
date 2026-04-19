package runner

import (
	"strings"
	"sync"
	"time"

	"indie/internal/config"
	"indie/internal/model"
)

type channelRuntimeStatus struct {
	enabled     bool
	listen      string
	supported   bool
	ready       bool
	scope       string
	lastError   string
	lastErrorAt time.Time
	lastEvent   time.Time
}

type channelStatusTracker struct {
	mu    sync.RWMutex
	items map[model.TrafficChannel]channelRuntimeStatus
}

func newChannelStatusTracker(cfg config.Config, hostSupported bool) *channelStatusTracker {
	t := &channelStatusTracker{
		items: make(map[model.TrafficChannel]channelRuntimeStatus, 4),
	}
	t.applyConfigLocked(cfg, hostSupported)
	return t
}

func (t *channelStatusTracker) ApplyConfig(cfg config.Config, hostSupported bool) {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.applyConfigLocked(cfg, hostSupported)
}

func (t *channelStatusTracker) applyConfigLocked(cfg config.Config, hostSupported bool) {
	now := time.Now().UTC()
	current := map[model.TrafficChannel]channelRuntimeStatus{
		model.ChannelLIPC: {
			enabled:   cfg.Channels.LIPC.Enabled,
			listen:    "",
			supported: true,
			ready:     true,
			scope:     "node-local",
		},
		model.ChannelLHTTP: {
			enabled:   cfg.Channels.LHTTP.Enabled,
			listen:    strings.TrimSpace(cfg.Channels.LHTTP.Listen),
			supported: true,
			ready:     strings.TrimSpace(cfg.Channels.LHTTP.Listen) != "",
			scope:     "gateway-ingress",
		},
		model.ChannelCHTTPS: {
			enabled:   cfg.Channels.CHTTPS.Enabled,
			listen:    strings.TrimSpace(cfg.Channels.CHTTPS.Listen),
			supported: true,
			ready:     strings.TrimSpace(cfg.Channels.CHTTPS.Listen) != "",
			scope:     "gateway-ingress",
		},
		model.ChannelHostGuard: {
			enabled:   cfg.HostGuard.Enabled,
			listen:    strings.TrimSpace(cfg.HostGuard.Listen),
			supported: hostSupported,
			ready:     hostSupported && strings.TrimSpace(cfg.HostGuard.Listen) != "",
			scope:     "node-local",
		},
	}
	for ch, st := range current {
		prev, ok := t.items[ch]
		if ok {
			st.lastError = prev.lastError
			st.lastErrorAt = prev.lastErrorAt
			st.lastEvent = prev.lastEvent
		}
		if !st.enabled {
			st.lastError = ""
			st.lastErrorAt = time.Time{}
		}
		if ch == model.ChannelHostGuard && st.enabled && !st.supported && strings.TrimSpace(st.lastError) == "" {
			st.lastError = "host_guard unsupported on this platform"
			st.lastErrorAt = now
		}
		t.items[ch] = st
	}
}

func (t *channelStatusTracker) MarkReady(channel model.TrafficChannel, ready bool) {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	item := t.items[channel]
	item.ready = ready
	t.items[channel] = item
}

func (t *channelStatusTracker) MarkEvent(channel model.TrafficChannel, at time.Time) {
	if t == nil {
		return
	}
	if at.IsZero() {
		at = time.Now()
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	item := t.items[channel]
	item.lastEvent = at.UTC()
	t.items[channel] = item
}

func (t *channelStatusTracker) SetLastError(channel model.TrafficChannel, err string) {
	if t == nil {
		return
	}
	msg := strings.TrimSpace(err)
	if msg == "" {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	item := t.items[channel]
	item.lastError = msg
	item.lastErrorAt = time.Now().UTC()
	item.ready = false
	t.items[channel] = item
}

func (t *channelStatusTracker) ClearLastError(channel model.TrafficChannel) {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	item := t.items[channel]
	item.lastError = ""
	item.lastErrorAt = time.Time{}
	t.items[channel] = item
}

func (t *channelStatusTracker) Snapshot() map[string]any {
	if t == nil {
		return map[string]any{}
	}
	t.mu.RLock()
	defer t.mu.RUnlock()
	out := map[string]any{
		"l_ipc":      t.snapshotOne(model.ChannelLIPC),
		"l_http":     t.snapshotOne(model.ChannelLHTTP),
		"c_https":    t.snapshotOne(model.ChannelCHTTPS),
		"host_guard": t.snapshotOne(model.ChannelHostGuard),
	}
	return out
}

func (t *channelStatusTracker) snapshotOne(channel model.TrafficChannel) map[string]any {
	item := t.items[channel]
	lastEvent := ""
	if !item.lastEvent.IsZero() {
		lastEvent = item.lastEvent.Format(time.RFC3339)
	}
	lastErrorAt := ""
	if !item.lastErrorAt.IsZero() {
		lastErrorAt = item.lastErrorAt.Format(time.RFC3339)
	}
	status := "ready"
	switch {
	case !item.enabled:
		status = "disabled"
	case !item.supported:
		status = "unsupported"
	case strings.TrimSpace(item.lastError) != "":
		status = "error"
	case !item.ready:
		status = "starting"
	}
	return map[string]any{
		"enabled":        item.enabled,
		"listen":         item.listen,
		"supported":      item.supported,
		"ready":          item.ready,
		"runtime_status": status,
		"scope":          item.scope,
		"last_error":     item.lastError,
		"last_error_at":  lastErrorAt,
		"last_event_at":  lastEvent,
	}
}

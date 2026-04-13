package enterprise

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

type AssetCacheConfig struct {
	StatePath string
	TTL       time.Duration
}

type AssetCache struct {
	mu sync.RWMutex

	cfg   AssetCacheConfig
	state assetCacheState
}

type assetCacheState struct {
	Version    int64    `json:"version"`
	Allowlist  []string `json:"allowlist"`
	UpdatedAt  int64    `json:"updated_at"`
	ExpiresAt  int64    `json:"expires_at"`
	Source     string   `json:"source,omitempty"`
	Degraded   bool     `json:"degraded"`
	LastReason string   `json:"last_reason,omitempty"`
}

type AssetCacheSnapshot struct {
	Version   int64
	Allowlist []string
	UpdatedAt time.Time
	ExpiresAt time.Time
	Source    string
	Degraded  bool
	Reason    string
}

func NewAssetCache(cfg AssetCacheConfig) (*AssetCache, error) {
	if cfg.TTL <= 0 {
		cfg.TTL = 12 * time.Hour
	}
	ac := &AssetCache{cfg: cfg}
	if err := ac.load(); err != nil {
		return nil, err
	}
	return ac, nil
}

func (a *AssetCache) load() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.state.Allowlist = make([]string, 0, 32)
	if strings.TrimSpace(a.cfg.StatePath) == "" {
		return nil
	}
	raw, err := os.ReadFile(a.cfg.StatePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("read asset cache state: %w", err)
	}
	var st assetCacheState
	if err := json.Unmarshal(raw, &st); err != nil {
		return fmt.Errorf("parse asset cache state: %w", err)
	}
	st.Allowlist = normalizeAllowlist(st.Allowlist)
	a.state = st
	return nil
}

func (a *AssetCache) saveLocked() error {
	if strings.TrimSpace(a.cfg.StatePath) == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(a.cfg.StatePath), 0o700); err != nil {
		return fmt.Errorf("create asset cache dir: %w", err)
	}
	raw, err := json.MarshalIndent(a.state, "", "  ")
	if err != nil {
		return err
	}
	tmp := a.cfg.StatePath + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return fmt.Errorf("write asset cache temp: %w", err)
	}
	if err := os.Rename(tmp, a.cfg.StatePath); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("replace asset cache state: %w", err)
	}
	if err := os.Chmod(a.cfg.StatePath, 0o600); err != nil {
		return fmt.Errorf("chmod asset cache state: %w", err)
	}
	return nil
}

func (a *AssetCache) Snapshot(now time.Time) AssetCacheSnapshot {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.refreshDegradedLocked(now)
	out := AssetCacheSnapshot{
		Version:   a.state.Version,
		Allowlist: append([]string(nil), a.state.Allowlist...),
		Source:    a.state.Source,
		Degraded:  a.state.Degraded,
		Reason:    a.state.LastReason,
	}
	if a.state.UpdatedAt > 0 {
		out.UpdatedAt = time.Unix(a.state.UpdatedAt, 0)
	}
	if a.state.ExpiresAt > 0 {
		out.ExpiresAt = time.Unix(a.state.ExpiresAt, 0)
	}
	return out
}

func (a *AssetCache) Apply(snapshot AssetSnapshot, now time.Time) (oldVersion, newVersion int64, changed bool, err error) {
	allowlist, err := extractAllowlist(snapshot.Data)
	if err != nil {
		return 0, 0, false, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	oldVersion = a.state.Version
	a.state.Version = snapshot.Version
	a.state.Allowlist = normalizeAllowlist(allowlist)
	a.state.UpdatedAt = now.Unix()
	a.state.ExpiresAt = now.Add(a.cfg.TTL).Unix()
	a.state.Source = strings.TrimSpace(snapshot.Source)
	a.state.Degraded = false
	a.state.LastReason = ""
	if err := a.saveLocked(); err != nil {
		return oldVersion, snapshot.Version, false, err
	}
	return oldVersion, snapshot.Version, oldVersion != snapshot.Version, nil
}

func (a *AssetCache) MarkDegraded(reason string, now time.Time) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.refreshDegradedLocked(now)
	a.state.Degraded = true
	a.state.LastReason = strings.TrimSpace(reason)
	_ = a.saveLocked()
}

func (a *AssetCache) refreshDegradedLocked(now time.Time) {
	if a.state.ExpiresAt > 0 && now.Unix() > a.state.ExpiresAt {
		a.state.Degraded = true
		if a.state.LastReason == "" {
			a.state.LastReason = "ASSET_CACHE_TTL_EXPIRED"
		}
	}
}

func normalizeAllowlist(in []string) []string {
	set := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, raw := range in {
		h := strings.TrimSpace(strings.ToLower(raw))
		h = strings.TrimPrefix(h, "*.")
		h = strings.Trim(h, ".")
		if h == "" {
			continue
		}
		if _, ok := set[h]; ok {
			continue
		}
		set[h] = struct{}{}
		out = append(out, h)
	}
	sort.Strings(out)
	return out
}

func extractAllowlist(raw json.RawMessage) ([]string, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var payload struct {
		Allowlist []string `json:"allowlist"`
		Domains   []string `json:"domains"`
		Hosts     []string `json:"hosts"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, err
	}
	allowlist := make([]string, 0, len(payload.Allowlist)+len(payload.Domains)+len(payload.Hosts))
	allowlist = append(allowlist, payload.Allowlist...)
	allowlist = append(allowlist, payload.Domains...)
	allowlist = append(allowlist, payload.Hosts...)
	return normalizeAllowlist(allowlist), nil
}

func DefaultAssetStatePath(policyStatePath string) string {
	policyStatePath = strings.TrimSpace(policyStatePath)
	if policyStatePath == "" {
		return ""
	}
	base := filepath.Dir(policyStatePath)
	return filepath.Join(base, "enterprise_assets_state.json")
}

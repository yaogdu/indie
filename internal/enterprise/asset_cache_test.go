package enterprise

import (
	"encoding/json"
	"path/filepath"
	"testing"
	"time"
)

func TestAssetCacheApplyPersistAndReload(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "assets_state.json")
	cache, err := NewAssetCache(AssetCacheConfig{StatePath: statePath, TTL: 12 * time.Hour})
	if err != nil {
		t.Fatalf("NewAssetCache: %v", err)
	}
	payload, _ := json.Marshal(map[string]any{"allowlist": []string{"api.openai.com", "api.anthropic.com"}})
	oldV, newV, changed, err := cache.Apply(AssetSnapshot{Version: 3, Source: "cp", Data: payload}, time.Now())
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if oldV != 0 || newV != 3 || !changed {
		t.Fatalf("unexpected version transition old=%d new=%d changed=%v", oldV, newV, changed)
	}

	reloaded, err := NewAssetCache(AssetCacheConfig{StatePath: statePath, TTL: 12 * time.Hour})
	if err != nil {
		t.Fatalf("reload cache: %v", err)
	}
	snap := reloaded.Snapshot(time.Now())
	if snap.Version != 3 {
		t.Fatalf("expected version 3, got %d", snap.Version)
	}
	if len(snap.Allowlist) != 2 {
		t.Fatalf("expected 2 allowlist entries, got %d", len(snap.Allowlist))
	}
}

func TestAssetCacheTTLDegraded(t *testing.T) {
	cache, err := NewAssetCache(AssetCacheConfig{StatePath: filepath.Join(t.TempDir(), "assets_state.json"), TTL: 1 * time.Second})
	if err != nil {
		t.Fatalf("NewAssetCache: %v", err)
	}
	payload, _ := json.Marshal(map[string]any{"domains": []string{"corp.example.com"}})
	if _, _, _, err := cache.Apply(AssetSnapshot{Version: 1, Data: payload}, time.Now()); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	snap := cache.Snapshot(time.Now().Add(2 * time.Second))
	if !snap.Degraded {
		t.Fatalf("expected degraded snapshot after ttl expiration")
	}
	if snap.Reason == "" {
		t.Fatalf("expected degraded reason")
	}
}

func TestDefaultAssetStatePath(t *testing.T) {
	got := DefaultAssetStatePath("/tmp/enterprise_policy_state.json")
	if got != "/tmp/enterprise_assets_state.json" {
		t.Fatalf("unexpected asset state path: %s", got)
	}
}

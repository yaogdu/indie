package approval

import (
	"testing"
	"time"
)

func TestCacheRiskSignatureDrift(t *testing.T) {
	c := NewCache(CacheOptions{
		TTL:        5 * time.Minute,
		MaxEntries: 128,
	})
	now := time.Now()

	keyStable := BuildRiskCacheKey("/repo", "shell_exec", "SOURCE_CODE", "sig-a")
	keyDrift := BuildRiskCacheKey("/repo", "shell_exec", "SOURCE_CODE", "sig-b")
	c.Grant("session-1", keyStable, now)

	if !c.Allow("session-1", keyStable, now.Add(10*time.Second)) {
		t.Fatalf("expected stable signature to hit cache")
	}
	if c.Allow("session-1", keyDrift, now.Add(10*time.Second)) {
		t.Fatalf("expected drifted signature to miss cache")
	}
}

func TestCacheSessionRevocation(t *testing.T) {
	c := NewCache(CacheOptions{
		TTL:        5 * time.Minute,
		MaxEntries: 128,
	})
	now := time.Now()

	k1 := BuildRiskCacheKey("/repo", "read_file", "SOURCE_CODE", "sig-1")
	k2 := BuildRiskCacheKey("/repo", "read_file", "SOURCE_CODE", "sig-2")
	kOther := BuildRiskCacheKey("/repo", "read_file", "SOURCE_CODE", "sig-3")
	c.Grant("session-a", k1, now)
	c.Grant("session-a", k2, now)
	c.Grant("session-b", kOther, now)

	c.RevokeSession("session-a")
	if c.Allow("session-a", k1, now.Add(time.Second)) {
		t.Fatalf("expected session-a key1 revoked")
	}
	if c.Allow("session-a", k2, now.Add(time.Second)) {
		t.Fatalf("expected session-a key2 revoked")
	}
	if !c.Allow("session-b", kOther, now.Add(time.Second)) {
		t.Fatalf("expected session-b key preserved")
	}
}

func TestCacheTTLExpiry(t *testing.T) {
	c := NewCache(CacheOptions{
		TTL:        50 * time.Millisecond,
		MaxEntries: 128,
	})
	now := time.Now()
	key := BuildRiskCacheKey("/repo", "read_file", "SOURCE_CODE", "sig-1")
	c.Grant("session-1", key, now)
	if !c.Allow("session-1", key, now.Add(10*time.Millisecond)) {
		t.Fatalf("expected cache hit before ttl expiry")
	}
	if c.Allow("session-1", key, now.Add(80*time.Millisecond)) {
		t.Fatalf("expected cache miss after ttl expiry")
	}
}

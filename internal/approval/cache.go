package approval

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"sync"
	"time"

	"indie/internal/model"
)

type CacheOptions struct {
	TTL        time.Duration
	MaxEntries int
}

type Cache struct {
	mu       sync.RWMutex
	opts     CacheOptions
	items    map[string]cacheEntry
	sessions map[string]map[string]struct{}
}

type cacheEntry struct {
	SessionID string
	Key       string
	ExpiresAt time.Time
}

func NewCache(opts CacheOptions) *Cache {
	if opts.TTL <= 0 {
		opts.TTL = 5 * time.Minute
	}
	if opts.MaxEntries <= 0 {
		opts.MaxEntries = 10000
	}
	return &Cache{
		opts:     opts,
		items:    make(map[string]cacheEntry, opts.MaxEntries),
		sessions: make(map[string]map[string]struct{}, 1024),
	}
}

func BuildRiskCacheKey(repoPath, toolName, targetClass, riskSignature string) string {
	repoPath = strings.TrimSpace(strings.ToLower(repoPath))
	toolName = strings.TrimSpace(strings.ToLower(toolName))
	targetClass = strings.TrimSpace(strings.ToLower(targetClass))
	riskSignature = strings.TrimSpace(strings.ToLower(riskSignature))
	raw := repoPath + "|" + toolName + "|" + targetClass + "|" + riskSignature
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func TargetClass(call *model.ToolCall) string {
	if call == nil {
		return "GENERIC"
	}
	payload := strings.ToLower(call.Resource + " " + string(call.Arguments) + " " + string(call.Params))
	switch {
	case strings.Contains(payload, ".env"), strings.Contains(payload, ".ssh"), strings.Contains(payload, "id_rsa"), strings.Contains(payload, "apikey"), strings.Contains(payload, "token"):
		return "CREDENTIAL_FILE"
	case strings.Contains(payload, "/src/"), strings.Contains(payload, ".go"), strings.Contains(payload, ".ts"), strings.Contains(payload, ".js"), strings.Contains(payload, ".py"), strings.Contains(payload, "read_file"), strings.Contains(payload, "write_file"):
		return "SOURCE_CODE"
	case strings.Contains(payload, "http://"), strings.Contains(payload, "https://"), strings.Contains(payload, "host"), strings.Contains(payload, "endpoint"), strings.Contains(payload, "curl"), strings.Contains(payload, "wget"):
		return "NETWORK_DEST"
	default:
		return "GENERIC"
	}
}

func (c *Cache) Allow(sessionID, key string, now time.Time) bool {
	sessionID = normalizeSessionID(sessionID)
	key = strings.TrimSpace(key)
	if key == "" {
		return false
	}
	c.mu.RLock()
	entry, ok := c.items[c.cacheMapKey(sessionID, key)]
	c.mu.RUnlock()
	if !ok {
		return false
	}
	if now.After(entry.ExpiresAt) {
		c.RevokeByKey(sessionID, key)
		return false
	}
	return true
}

func (c *Cache) Grant(sessionID, key string, now time.Time) {
	sessionID = normalizeSessionID(sessionID)
	key = strings.TrimSpace(key)
	if key == "" {
		return
	}
	mapKey := c.cacheMapKey(sessionID, key)
	expiresAt := now.Add(c.opts.TTL)

	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.items) >= c.opts.MaxEntries {
		c.evictOldestLocked()
	}
	c.items[mapKey] = cacheEntry{
		SessionID: sessionID,
		Key:       key,
		ExpiresAt: expiresAt,
	}
	bucket, ok := c.sessions[sessionID]
	if !ok {
		bucket = make(map[string]struct{}, 16)
		c.sessions[sessionID] = bucket
	}
	bucket[key] = struct{}{}
}

func (c *Cache) RevokeSession(sessionID string) {
	sessionID = normalizeSessionID(sessionID)
	c.mu.Lock()
	defer c.mu.Unlock()
	keys, ok := c.sessions[sessionID]
	if !ok {
		return
	}
	for key := range keys {
		delete(c.items, c.cacheMapKey(sessionID, key))
	}
	delete(c.sessions, sessionID)
}

func (c *Cache) RevokeByKey(sessionID, key string) {
	sessionID = normalizeSessionID(sessionID)
	key = strings.TrimSpace(key)
	if key == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.items, c.cacheMapKey(sessionID, key))
	if bucket, ok := c.sessions[sessionID]; ok {
		delete(bucket, key)
		if len(bucket) == 0 {
			delete(c.sessions, sessionID)
		}
	}
}

func (c *Cache) Cleanup(now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for mapKey, entry := range c.items {
		if now.After(entry.ExpiresAt) {
			delete(c.items, mapKey)
			if bucket, ok := c.sessions[entry.SessionID]; ok {
				delete(bucket, entry.Key)
				if len(bucket) == 0 {
					delete(c.sessions, entry.SessionID)
				}
			}
		}
	}
}

func (c *Cache) cacheMapKey(sessionID, key string) string {
	return sessionID + "|" + key
}

func normalizeSessionID(sessionID string) string {
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return "default"
	}
	return sessionID
}

func (c *Cache) evictOldestLocked() {
	var (
		oldestKey string
		oldestTS  time.Time
	)
	for mapKey, entry := range c.items {
		if oldestKey == "" || entry.ExpiresAt.Before(oldestTS) {
			oldestKey = mapKey
			oldestTS = entry.ExpiresAt
		}
	}
	if oldestKey == "" {
		return
	}
	entry := c.items[oldestKey]
	delete(c.items, oldestKey)
	if bucket, ok := c.sessions[entry.SessionID]; ok {
		delete(bucket, entry.Key)
		if len(bucket) == 0 {
			delete(c.sessions, entry.SessionID)
		}
	}
}

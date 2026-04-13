package obfuscator

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strings"
	"sync"
	"time"
)

type Mapping struct {
	SessionID  string    `json:"session_id"`
	ScopeID    string    `json:"scope_id"`
	RawSymbol  string    `json:"raw_symbol"`
	Obfuscated string    `json:"obfuscated"`
	CreatedAt  time.Time `json:"created_at"`
}

type EngineOptions struct {
	Retention  time.Duration
	MaxEntries int
}

type Engine struct {
	mu sync.RWMutex

	retention  time.Duration
	maxEntries int

	byRaw    map[string]Mapping
	byObf    map[string]Mapping
	byScope  map[string][]Mapping
	inserted []string
}

type Snapshot struct {
	RetentionHours int `json:"retention_hours"`
	MaxEntries     int `json:"max_entries"`
	EntryCount     int `json:"entry_count"`
	ScopeCount     int `json:"scope_count"`
}

type MaskResult struct {
	Payload     []byte   `json:"payload"`
	MaskedCount int      `json:"masked_count"`
	ReferenceID []string `json:"reference_id"`
}

type UnmaskResult struct {
	Payload       []byte `json:"payload"`
	RestoredCount int    `json:"restored_count"`
}

func NewEngine(opts EngineOptions) *Engine {
	retention := opts.Retention
	if retention <= 0 {
		retention = 30 * 24 * time.Hour
	}
	maxEntries := opts.MaxEntries
	if maxEntries <= 0 {
		maxEntries = 100000
	}
	return &Engine{
		retention:  retention,
		maxEntries: maxEntries,
		byRaw:      make(map[string]Mapping, 4096),
		byObf:      make(map[string]Mapping, 4096),
		byScope:    make(map[string][]Mapping, 1024),
		inserted:   make([]string, 0, 4096),
	}
}

func (e *Engine) MaskPayload(sessionID, scopeID string, payload []byte, symbols []string) MaskResult {
	sessionID = normalizeSessionID(sessionID)
	scopeID = normalizeScopeID(scopeID)
	base := string(payload)
	if len(symbols) == 0 || base == "" {
		return MaskResult{Payload: payload}
	}

	ordered := normalizeSymbols(symbols)
	out := base
	masked := 0
	refs := make([]string, 0, len(ordered))
	for _, raw := range ordered {
		if !strings.Contains(out, raw) {
			continue
		}
		mapping := e.getOrCreate(sessionID, scopeID, raw)
		out = strings.ReplaceAll(out, raw, mapping.Obfuscated)
		masked++
		refs = append(refs, mappingRefID(mapping))
	}
	return MaskResult{
		Payload:     []byte(out),
		MaskedCount: masked,
		ReferenceID: refs,
	}
}

func (e *Engine) UnmaskPayload(sessionID, scopeID string, payload []byte) UnmaskResult {
	sessionID = normalizeSessionID(sessionID)
	scopeID = normalizeScopeID(scopeID)
	text := string(payload)
	if text == "" {
		return UnmaskResult{Payload: payload}
	}

	mappings := e.scopeMappings(sessionID, scopeID)
	if len(mappings) == 0 {
		return UnmaskResult{Payload: payload}
	}
	sort.Slice(mappings, func(i, j int) bool {
		return len(mappings[i].Obfuscated) > len(mappings[j].Obfuscated)
	})

	restored := 0
	out := text
	for _, item := range mappings {
		if strings.Contains(out, item.Obfuscated) {
			out = strings.ReplaceAll(out, item.Obfuscated, item.RawSymbol)
			restored++
		}
	}
	return UnmaskResult{
		Payload:       []byte(out),
		RestoredCount: restored,
	}
}

func (e *Engine) getOrCreate(sessionID, scopeID, raw string) Mapping {
	now := time.Now()
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return Mapping{}
	}
	rawKey := makeRawKey(sessionID, scopeID, raw)

	e.mu.Lock()
	defer e.mu.Unlock()
	if item, ok := e.byRaw[rawKey]; ok {
		return item
	}

	base := buildObfuscatedSymbol(sessionID, scopeID, raw)
	obf := base
	for idx := 1; ; idx++ {
		obfKey := makeObfKey(sessionID, scopeID, obf)
		if existing, ok := e.byObf[obfKey]; ok && existing.RawSymbol != raw {
			obf = base + "_" + strings.ToLower(strconvItoa(idx))
			continue
		}
		break
	}

	item := Mapping{
		SessionID:  sessionID,
		ScopeID:    scopeID,
		RawSymbol:  raw,
		Obfuscated: obf,
		CreatedAt:  now,
	}
	e.byRaw[rawKey] = item
	e.byObf[makeObfKey(sessionID, scopeID, obf)] = item
	scopeKey := makeScopeKey(sessionID, scopeID)
	e.byScope[scopeKey] = append(e.byScope[scopeKey], item)
	e.inserted = append(e.inserted, rawKey)
	e.enforceLimitsLocked(now)
	return item
}

func (e *Engine) scopeMappings(sessionID, scopeID string) []Mapping {
	e.mu.RLock()
	defer e.mu.RUnlock()
	scopeKey := makeScopeKey(sessionID, scopeID)
	items := e.byScope[scopeKey]
	out := make([]Mapping, 0, len(items))
	now := time.Now()
	cutoff := now.Add(-e.retention)
	for _, item := range items {
		if item.CreatedAt.Before(cutoff) {
			continue
		}
		out = append(out, item)
	}
	return out
}

func (e *Engine) Cleanup(now time.Time) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.enforceLimitsLocked(now)
}

func (e *Engine) Snapshot() Snapshot {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return Snapshot{
		RetentionHours: int(e.retention.Hours()),
		MaxEntries:     e.maxEntries,
		EntryCount:     len(e.byRaw),
		ScopeCount:     len(e.byScope),
	}
}

func (e *Engine) enforceLimitsLocked(now time.Time) {
	cutoff := now.Add(-e.retention)
	for key, item := range e.byRaw {
		if item.CreatedAt.Before(cutoff) {
			delete(e.byRaw, key)
			delete(e.byObf, makeObfKey(item.SessionID, item.ScopeID, item.Obfuscated))
		}
	}
	for scopeKey, items := range e.byScope {
		filtered := items[:0]
		for _, item := range items {
			if _, ok := e.byRaw[makeRawKey(item.SessionID, item.ScopeID, item.RawSymbol)]; ok {
				filtered = append(filtered, item)
			}
		}
		if len(filtered) == 0 {
			delete(e.byScope, scopeKey)
			continue
		}
		e.byScope[scopeKey] = append([]Mapping(nil), filtered...)
	}

	for len(e.byRaw) > e.maxEntries && len(e.inserted) > 0 {
		oldest := e.inserted[0]
		e.inserted = e.inserted[1:]
		item, ok := e.byRaw[oldest]
		if !ok {
			continue
		}
		delete(e.byRaw, oldest)
		delete(e.byObf, makeObfKey(item.SessionID, item.ScopeID, item.Obfuscated))
		scopeKey := makeScopeKey(item.SessionID, item.ScopeID)
		items := e.byScope[scopeKey]
		filtered := items[:0]
		for _, m := range items {
			if makeRawKey(m.SessionID, m.ScopeID, m.RawSymbol) != oldest {
				filtered = append(filtered, m)
			}
		}
		if len(filtered) == 0 {
			delete(e.byScope, scopeKey)
		} else {
			e.byScope[scopeKey] = append([]Mapping(nil), filtered...)
		}
	}
}

func normalizeSymbols(symbols []string) []string {
	seen := make(map[string]struct{}, len(symbols))
	out := make([]string, 0, len(symbols))
	for _, symbol := range symbols {
		symbol = strings.TrimSpace(symbol)
		if symbol == "" {
			continue
		}
		if _, ok := seen[symbol]; ok {
			continue
		}
		seen[symbol] = struct{}{}
		out = append(out, symbol)
	}
	sort.Slice(out, func(i, j int) bool {
		return len(out[i]) > len(out[j])
	})
	return out
}

func mappingRefID(item Mapping) string {
	sum := sha256.Sum256([]byte(makeRawKey(item.SessionID, item.ScopeID, item.RawSymbol)))
	return hex.EncodeToString(sum[:8])
}

func buildObfuscatedSymbol(sessionID, scopeID, raw string) string {
	sum := sha256.Sum256([]byte(sessionID + "|" + scopeID + "|" + raw))
	token := hex.EncodeToString(sum[:])[:12]
	return "indie_sym_" + token
}

func makeRawKey(sessionID, scopeID, raw string) string {
	return sessionID + "|" + scopeID + "|" + raw
}

func makeObfKey(sessionID, scopeID, obf string) string {
	return sessionID + "|" + scopeID + "|" + obf
}

func makeScopeKey(sessionID, scopeID string) string {
	return sessionID + "|" + scopeID
}

func normalizeSessionID(sessionID string) string {
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return "default"
	}
	return sessionID
}

func normalizeScopeID(scopeID string) string {
	scopeID = strings.TrimSpace(scopeID)
	if scopeID == "" {
		return "default"
	}
	return scopeID
}

func strconvItoa(v int) string {
	if v == 0 {
		return "0"
	}
	sign := ""
	if v < 0 {
		sign = "-"
		v = -v
	}
	buf := [20]byte{}
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	return sign + string(buf[i:])
}

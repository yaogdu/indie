package egress

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
	"gopkg.in/yaml.v3"
)

type TrustSource string

const (
	TrustNone       TrustSource = "none"
	TrustStatic     TrustSource = "static"
	TrustPersistent TrustSource = "persistent"
	TrustTemporary  TrustSource = "temporary"
	TrustLocalhost  TrustSource = "localhost"
)

type Config struct {
	Allowlist     []string
	AllowlistYAML string
	DefaultTTL    time.Duration
}

type Verdict struct {
	Unknown bool
	Reason  string
	Source  TrustSource
}

type TemporaryEntry struct {
	Host            string    `json:"host"`
	ExpiresAt       time.Time `json:"expires_at"`
	TTLRemainingSec int64     `json:"ttl_remaining_sec"`
}

type Snapshot struct {
	AllowlistYAML    string           `json:"allowlist_yaml"`
	DefaultTTLSec    int64            `json:"default_ttl_sec"`
	StaticCount      int              `json:"static_count"`
	PersistentCount  int              `json:"persistent_count"`
	TemporaryCount   int              `json:"temporary_count"`
	LastReloadAt     time.Time        `json:"last_reload_at,omitempty"`
	TemporaryEntries []TemporaryEntry `json:"temporary_entries,omitempty"`
}

type Store struct {
	mu sync.RWMutex

	staticEntries     []string
	persistentEntries []string
	temporary         map[string]time.Time
	lastReloadAt      time.Time

	allowlistYAML string
	defaultTTL    time.Duration

	watcher *fsnotify.Watcher
	stopCh  chan struct{}
	wg      sync.WaitGroup
}

var multiLabelPublicSuffixes = map[string]struct{}{
	"co.uk":  {},
	"org.uk": {},
	"gov.uk": {},
	"ac.uk":  {},
	"com.au": {},
	"net.au": {},
	"org.au": {},
	"co.jp":  {},
	"ne.jp":  {},
	"or.jp":  {},
	"com.cn": {},
	"net.cn": {},
	"org.cn": {},
}

func NewStore(cfg Config) (*Store, error) {
	ttl := cfg.DefaultTTL
	if ttl <= 0 {
		ttl = 60 * time.Minute
	}
	s := &Store{
		staticEntries: normalizeEntries(cfg.Allowlist),
		temporary:     make(map[string]time.Time, 128),
		allowlistYAML: strings.TrimSpace(cfg.AllowlistYAML),
		defaultTTL:    ttl,
		stopCh:        make(chan struct{}),
	}
	if s.allowlistYAML != "" {
		entries, err := loadAllowlistYAML(s.allowlistYAML)
		if err != nil {
			return nil, err
		}
		s.persistentEntries = normalizeEntries(entries)
		s.lastReloadAt = time.Now()

		watcher, err := fsnotify.NewWatcher()
		if err != nil {
			return nil, err
		}
		s.watcher = watcher
		dir := filepath.Dir(s.allowlistYAML)
		if err := watcher.Add(dir); err != nil {
			_ = watcher.Close()
			return nil, err
		}
		s.wg.Add(1)
		go s.watchLoop()
	}
	return s, nil
}

func (s *Store) Close() {
	close(s.stopCh)
	s.wg.Wait()
	if s.watcher != nil {
		_ = s.watcher.Close()
	}
}

func (s *Store) watchLoop() {
	defer s.wg.Done()
	for {
		select {
		case <-s.stopCh:
			return
		case ev, ok := <-s.watcher.Events:
			if !ok {
				return
			}
			if ev.Op&(fsnotify.Write|fsnotify.Create|fsnotify.Rename) == 0 {
				continue
			}
			if !samePath(ev.Name, s.allowlistYAML) {
				continue
			}
			entries, err := loadAllowlistYAML(s.allowlistYAML)
			if err != nil {
				continue
			}
			s.mu.Lock()
			s.persistentEntries = normalizeEntries(entries)
			s.lastReloadAt = time.Now()
			s.mu.Unlock()
		case <-s.watcher.Errors:
			// Best effort hot-reload; keep previous in-memory snapshot.
		}
	}
}

func (s *Store) Check(host, port string) Verdict {
	host = canonicalHost(host)
	port = strings.TrimSpace(port)
	if host == "" {
		return Verdict{Unknown: true, Reason: "EMPTY_HOST", Source: TrustNone}
	}
	if isLocalhost(host) {
		return Verdict{Unknown: false, Reason: "LOCALHOST_EXCEPTION", Source: TrustLocalhost}
	}
	if port != "" && port != "80" && port != "443" {
		return Verdict{Unknown: true, Reason: "NON_STANDARD_PORT", Source: TrustNone}
	}
	if allowed, source := s.allowedByHost(host, time.Now()); allowed {
		return Verdict{Unknown: false, Reason: "ALLOWLIST_MATCH", Source: source}
	}
	return Verdict{Unknown: true, Reason: "DOMAIN_NOT_ALLOWLISTED", Source: TrustNone}
}

func (s *Store) AddTemporary(host string, ttl time.Duration) {
	host = canonicalHost(host)
	if host == "" {
		return
	}
	if ttl <= 0 {
		ttl = s.defaultTTL
	}
	expires := time.Now().Add(ttl)
	s.mu.Lock()
	s.temporary[host] = expires
	s.mu.Unlock()
}

func (s *Store) AddPersistent(host string) error {
	if strings.TrimSpace(s.allowlistYAML) == "" {
		return errors.New("allowlist_yaml is not configured")
	}
	host = canonicalHost(host)
	if host == "" {
		return errors.New("empty host")
	}
	if err := validateAllowlistPath(s.allowlistYAML); err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	entries := make([]string, 0, len(s.persistentEntries)+1)
	entries = append(entries, s.persistentEntries...)
	if !containsEntry(entries, host) {
		entries = append(entries, host)
	}
	entries = normalizeEntries(entries)
	if err := writeAllowlistYAMLAtomic(s.allowlistYAML, entries); err != nil {
		return err
	}
	s.persistentEntries = entries
	s.lastReloadAt = time.Now()
	return nil
}

func (s *Store) Snapshot(limit int) Snapshot {
	if limit <= 0 {
		limit = 10
	}
	now := time.Now()
	s.mu.Lock()
	for h, expires := range s.temporary {
		if now.After(expires) {
			delete(s.temporary, h)
		}
	}
	temps := make([]TemporaryEntry, 0, len(s.temporary))
	for host, expires := range s.temporary {
		remain := int64(expires.Sub(now).Seconds())
		if remain < 0 {
			remain = 0
		}
		temps = append(temps, TemporaryEntry{
			Host:            host,
			ExpiresAt:       expires,
			TTLRemainingSec: remain,
		})
	}
	snap := Snapshot{
		AllowlistYAML:   s.allowlistYAML,
		DefaultTTLSec:   int64(s.defaultTTL.Seconds()),
		StaticCount:     len(s.staticEntries),
		PersistentCount: len(s.persistentEntries),
		TemporaryCount:  len(s.temporary),
		LastReloadAt:    s.lastReloadAt,
	}
	s.mu.Unlock()

	sort.Slice(temps, func(i, j int) bool {
		if temps[i].ExpiresAt.Equal(temps[j].ExpiresAt) {
			return temps[i].Host < temps[j].Host
		}
		return temps[i].ExpiresAt.Before(temps[j].ExpiresAt)
	})
	if len(temps) > limit {
		temps = temps[:limit]
	}
	snap.TemporaryEntries = temps
	return snap
}

func (s *Store) allowedByHost(host string, now time.Time) (bool, TrustSource) {
	s.mu.Lock()
	for h, expires := range s.temporary {
		if now.After(expires) {
			delete(s.temporary, h)
		}
	}
	if expires, ok := s.temporary[host]; ok && now.Before(expires) {
		s.mu.Unlock()
		return true, TrustTemporary
	}
	persistent := append([]string(nil), s.persistentEntries...)
	staticEntries := append([]string(nil), s.staticEntries...)
	s.mu.Unlock()

	if matchesAny(host, staticEntries) {
		return true, TrustStatic
	}
	if matchesAny(host, persistent) {
		return true, TrustPersistent
	}
	return false, TrustNone
}

func matchesAny(host string, entries []string) bool {
	for _, entry := range entries {
		if matchDomainPolicy(host, entry) {
			return true
		}
	}
	return false
}

func matchDomainPolicy(host, entry string) bool {
	host = canonicalHost(host)
	entry = canonicalHost(entry)
	if host == "" || entry == "" {
		return false
	}
	if strings.HasPrefix(entry, "*.") {
		base := strings.TrimPrefix(entry, "*.")
		// Explicit policy only: wildcard expansion is constrained to the same eTLD+1.
		if etldPlusOne(base) == "" || etldPlusOne(host) == "" || etldPlusOne(base) != etldPlusOne(host) {
			return false
		}
		return strings.HasSuffix(host, "."+base) && host != base
	}
	return host == entry
}

func normalizeEntries(entries []string) []string {
	seen := make(map[string]struct{}, len(entries))
	out := make([]string, 0, len(entries))
	for _, entry := range entries {
		entry = canonicalHost(entry)
		if entry == "" {
			continue
		}
		if _, ok := seen[entry]; ok {
			continue
		}
		seen[entry] = struct{}{}
		out = append(out, entry)
	}
	sort.Strings(out)
	return out
}

func containsEntry(entries []string, host string) bool {
	for _, entry := range entries {
		if entry == host {
			return true
		}
	}
	return false
}

func loadAllowlistYAML(path string) ([]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("read allowlist yaml: %w", err)
	}

	type allowlistFile struct {
		Allowlist []string `yaml:"allowlist"`
	}
	var wrapped allowlistFile
	if err := yaml.Unmarshal(data, &wrapped); err == nil && len(wrapped.Allowlist) > 0 {
		return wrapped.Allowlist, nil
	}

	var plain []string
	if err := yaml.Unmarshal(data, &plain); err == nil {
		return plain, nil
	}
	return nil, errors.New("invalid allowlist yaml format")
}

func writeAllowlistYAMLAtomic(path string, entries []string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	body, err := yaml.Marshal(map[string]any{
		"allowlist": entries,
	})
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".allowlist-*.yaml")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		_ = tmp.Close()
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if err := tmp.Chmod(0o600); err != nil {
		return err
	}
	if _, err := tmp.Write(body); err != nil {
		return err
	}
	if err := tmp.Sync(); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func validateAllowlistPath(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	if info.Mode().Perm()&0o022 != 0 {
		return errors.New("allowlist yaml must not be group/other writable")
	}
	if !ownedByCurrentUser(info) {
		return errors.New("allowlist yaml owner mismatch")
	}
	return nil
}

func canonicalHost(host string) string {
	host = strings.TrimSpace(strings.ToLower(host))
	if strings.Contains(host, "://") {
		if u, err := url.Parse(host); err == nil {
			host = strings.ToLower(strings.TrimSpace(u.Host))
		}
	}
	if h, p, err := net.SplitHostPort(host); err == nil && h != "" && p != "" {
		host = h
	}
	host = strings.Trim(host, ".")
	if host == "" {
		return ""
	}
	if strings.HasPrefix(host, "*.") {
		base := strings.TrimPrefix(host, "*.")
		base = strings.Trim(base, ".")
		if base == "" {
			return ""
		}
		return "*." + base
	}
	return host
}

func etldPlusOne(host string) string {
	host = canonicalHost(host)
	if host == "" {
		return ""
	}
	if isLocalhost(host) || net.ParseIP(host) != nil {
		return host
	}
	labels := strings.Split(host, ".")
	if len(labels) < 2 {
		return host
	}
	lastTwo := strings.Join(labels[len(labels)-2:], ".")
	if _, ok := multiLabelPublicSuffixes[lastTwo]; ok {
		if len(labels) >= 3 {
			return strings.Join(labels[len(labels)-3:], ".")
		}
		return ""
	}
	return lastTwo
}

func isLocalhost(host string) bool {
	return host == "localhost" || host == "127.0.0.1" || host == "::1"
}

func ownedByCurrentUser(info os.FileInfo) bool {
	if info == nil {
		return true
	}
	sys := info.Sys()
	if sys == nil {
		return true
	}
	uid, ok := extractUID(sys)
	if !ok {
		return true
	}
	euid := os.Geteuid()
	if euid < 0 {
		return true
	}
	return uid == uint64(euid)
}

func extractUID(sys any) (uint64, bool) {
	v := reflect.ValueOf(sys)
	if !v.IsValid() {
		return 0, false
	}
	if v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return 0, false
		}
		v = v.Elem()
	}
	if v.Kind() != reflect.Struct {
		return 0, false
	}
	f := v.FieldByName("Uid")
	if !f.IsValid() {
		return 0, false
	}
	switch f.Kind() {
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return f.Uint(), true
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		n := f.Int()
		if n < 0 {
			return 0, false
		}
		return uint64(n), true
	default:
		return 0, false
	}
}

func samePath(a, b string) bool {
	absA, errA := filepath.Abs(a)
	absB, errB := filepath.Abs(b)
	if errA != nil || errB != nil {
		return filepath.Clean(a) == filepath.Clean(b)
	}
	return filepath.Clean(absA) == filepath.Clean(absB)
}

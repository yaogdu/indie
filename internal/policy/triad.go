package policy

import (
	"encoding/json"
	"net"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"indie/internal/model"
)

type triadEvaluator struct {
	window          time.Duration
	allowlist       map[string]struct{}
	localhostBypass bool

	mu       sync.Mutex
	sessions map[string][]triadEvent

	p0Rules   []p0Rule
	highRisk  []*regexp.Regexp
	sensitive []*regexp.Regexp
	urlRE     *regexp.Regexp
}

func (t *triadEvaluator) SetUnknownEgressAllowlist(hosts []string) {
	if t == nil {
		return
	}
	allowlist := make(map[string]struct{}, len(hosts))
	for _, host := range hosts {
		host = normalizeHost(host)
		if host != "" {
			allowlist[host] = struct{}{}
		}
	}
	t.mu.Lock()
	t.allowlist = allowlist
	t.mu.Unlock()
}

type p0Rule struct {
	reason string
	re     *regexp.Regexp
}

type triadEvent struct {
	ts time.Time
	a  bool
	b  bool
	c  bool
}

func newTriadEvaluator(opts Options) *triadEvaluator {
	window := opts.AssociationWindow
	if window <= 0 {
		window = 120 * time.Second
	}
	localhostBypass := true
	if !opts.LocalhostBypass {
		localhostBypass = false
	}
	allowlist := make(map[string]struct{}, len(opts.UnknownEgressAllowlist))
	for _, host := range opts.UnknownEgressAllowlist {
		host = normalizeHost(host)
		if host != "" {
			allowlist[host] = struct{}{}
		}
	}

	return &triadEvaluator{
		window:          window,
		allowlist:       allowlist,
		localhostBypass: localhostBypass,
		sessions:        make(map[string][]triadEvent, 512),
		p0Rules: []p0Rule{
			{reason: "SEC-P0-RM-RF", re: regexp.MustCompile(`(?i)\brm\s+-rf\b`)},
			{reason: "SEC-P0-DROP-TABLE", re: regexp.MustCompile(`(?i)\bdrop\s+table\b`)},
			{reason: "SEC-P0-CHMOD-777", re: regexp.MustCompile(`(?i)\bchmod\s+777\b`)},
			{reason: "SEC-P0-PIPE-SHELL", re: regexp.MustCompile(`(?i)(curl|wget)\b[^\n|]*\|[^\n]*(sh|bash|python|node)\b`)},
			{reason: "SEC-P0-REVERSE-SHELL", re: regexp.MustCompile(`(?i)(/dev/tcp/|nc\s+-e\b|mkfifo\b.*\|.*\bsh\b|socat\b)`)},
			{reason: "SEC-P0-OBFUSCATED-EXEC", re: regexp.MustCompile(`(?i)base64\s+-d\b.*\|.*\b(sh|bash|python|node)\b`)},
			{reason: "SEC-P0-CRED-EXFIL", re: regexp.MustCompile(`(?i)(ssh-add\s+-L|cat\s+~/.ssh/id_rsa)\b.*\b(nc|curl|wget)\b`)},
		},
		highRisk: []*regexp.Regexp{
			regexp.MustCompile(`(?i)\|\s*(sh|bash|python|node)\b`),
			regexp.MustCompile(`(?i)\bpython\s+-c\b`),
			regexp.MustCompile(`(?i)\bnc\s+-e\b`),
			regexp.MustCompile(`(?i)\bbase64\s+-d\b`),
			regexp.MustCompile(`(?i)\bLD_PRELOAD\b`),
		},
		sensitive: []*regexp.Regexp{
			regexp.MustCompile(`(?i)(^|[\\/])\.env([^a-z0-9_]|$)`),
			regexp.MustCompile(`(?i)(^|[\\/])\.ssh([\\/]|$)`),
			regexp.MustCompile(`(?i)(^|[\\/])etc([\\/]|$)`),
			regexp.MustCompile(`(?i)\bkeychain\b`),
			regexp.MustCompile(`(?i)\bid_rsa\b`),
			regexp.MustCompile(`(?i)(^|[\\/])proc([\\/]|$)`),
		},
		urlRE: regexp.MustCompile(`(?i)\bhttps?://[^\s"']+`),
	}
}

func (t *triadEvaluator) MatchP0(call *model.ToolCall) (string, bool) {
	if call == nil {
		return "", false
	}
	payload := strings.ToLower(string(call.Params) + " " + string(call.Arguments))
	for _, rule := range t.p0Rules {
		if rule.re.MatchString(payload) {
			return rule.reason, true
		}
	}
	return "", false
}

func (t *triadEvaluator) Observe(call *model.ToolCall, now time.Time) (int, string) {
	if call == nil {
		return 0, ""
	}
	sid := strings.TrimSpace(call.SessionID)
	if sid == "" {
		sid = "default"
	}

	current := triadEvent{
		ts: now,
		a:  t.hasHighRiskPayload(call),
		b:  t.hasSensitiveTarget(call),
		c:  t.hasUnknownEgress(call),
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	events := t.sessions[sid]
	cutoff := now.Add(-t.window)
	filtered := events[:0]
	for _, ev := range events {
		if !ev.ts.Before(cutoff) {
			filtered = append(filtered, ev)
		}
	}
	if current.a || current.b || current.c {
		filtered = append(filtered, current)
	}

	if len(filtered) == 0 {
		delete(t.sessions, sid)
		return 0, ""
	}
	t.sessions[sid] = filtered

	var (
		hasA bool
		hasB bool
		hasC bool
	)
	for _, ev := range filtered {
		hasA = hasA || ev.a
		hasB = hasB || ev.b
		hasC = hasC || ev.c
	}
	score := 0
	if hasA {
		score++
	}
	if hasB {
		score++
	}
	if hasC {
		score++
	}
	return score, triadLabel(hasA, hasB, hasC)
}

func triadLabel(a, b, c bool) string {
	parts := make([]string, 0, 3)
	if a {
		parts = append(parts, "A")
	}
	if b {
		parts = append(parts, "B")
	}
	if c {
		parts = append(parts, "C")
	}
	if len(parts) == 0 {
		return "NONE"
	}
	return strings.Join(parts, "+")
}

func (t *triadEvaluator) hasHighRiskPayload(call *model.ToolCall) bool {
	payload := string(call.Params) + " " + string(call.Arguments)
	for _, re := range t.highRisk {
		if re.MatchString(payload) {
			return true
		}
	}
	return false
}

func (t *triadEvaluator) hasSensitiveTarget(call *model.ToolCall) bool {
	target := call.Resource + " " + string(call.Arguments) + " " + string(call.Params)
	for _, re := range t.sensitive {
		if re.MatchString(target) {
			return true
		}
	}
	return false
}

func (t *triadEvaluator) hasUnknownEgress(call *model.ToolCall) bool {
	destinations := t.extractDestinations(call)
	if len(destinations) == 0 {
		return false
	}
	for _, d := range destinations {
		host := normalizeHost(d.host)
		if host == "" {
			continue
		}
		if t.localhostBypass && isLocalhost(host) {
			continue
		}
		if d.port != "" && d.port != "80" && d.port != "443" {
			return true
		}
		if _, ok := t.allowlist[host]; !ok {
			return true
		}
	}
	return false
}

type destination struct {
	host string
	port string
}

func (t *triadEvaluator) extractDestinations(call *model.ToolCall) []destination {
	destinations := make([]destination, 0, 8)
	seen := make(map[string]struct{}, 8)

	collect := func(raw string) {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			return
		}
		host, port := parseHostPort(raw)
		if host == "" {
			return
		}
		key := host + ":" + port
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		destinations = append(destinations, destination{host: host, port: port})
	}

	payload := string(call.Arguments) + " " + string(call.Params)
	for _, match := range t.urlRE.FindAllString(payload, -1) {
		collect(match)
	}

	var root any
	if err := json.Unmarshal(call.Arguments, &root); err == nil {
		walkJSON(root, func(key, val string) {
			switch strings.ToLower(strings.TrimSpace(key)) {
			case "url", "uri", "endpoint", "host", "destination", "dest", "address", "server", "proxy", "proxy_url", "target":
				collect(val)
			}
		})
	}
	if err := json.Unmarshal(call.Params, &root); err == nil {
		walkJSON(root, func(key, val string) {
			switch strings.ToLower(strings.TrimSpace(key)) {
			case "url", "uri", "endpoint", "host", "destination", "dest", "address", "server", "proxy", "proxy_url", "target":
				collect(val)
			}
		})
	}

	return destinations
}

func parseHostPort(raw string) (string, string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", ""
	}
	if strings.Contains(raw, "://") {
		u, err := url.Parse(raw)
		if err != nil {
			return "", ""
		}
		host := u.Hostname()
		port := u.Port()
		if port == "" {
			switch strings.ToLower(u.Scheme) {
			case "https":
				port = "443"
			case "http":
				port = "80"
			}
		}
		return host, port
	}
	if host, port, err := net.SplitHostPort(raw); err == nil {
		return host, port
	}
	if !strings.Contains(raw, "/") && strings.Count(raw, ":") == 0 {
		if net.ParseIP(raw) == nil && !strings.EqualFold(raw, "localhost") && !strings.Contains(raw, ".") {
			return "", ""
		}
		return raw, ""
	}
	return "", ""
}

func walkJSON(v any, fn func(key, value string)) {
	switch x := v.(type) {
	case map[string]any:
		for key, child := range x {
			if s, ok := child.(string); ok {
				fn(key, s)
			}
			walkJSON(child, fn)
		}
	case []any:
		for _, child := range x {
			walkJSON(child, fn)
		}
	}
}

func normalizeHost(host string) string {
	host = strings.TrimSpace(strings.ToLower(host))
	host = strings.Trim(host, ".")
	return host
}

func isLocalhost(host string) bool {
	if host == "localhost" || host == "::1" {
		return true
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	return ip.IsLoopback()
}

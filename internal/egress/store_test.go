package egress

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCheckLocalhostException(t *testing.T) {
	s, err := NewStore(Config{})
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	defer s.Close()

	v := s.Check("localhost", "9000")
	if v.Unknown {
		t.Fatalf("expected localhost exception")
	}
	if v.Source != TrustLocalhost {
		t.Fatalf("expected localhost trust source, got %s", v.Source)
	}
}

func TestCheckNonStandardPortUnknown(t *testing.T) {
	s, err := NewStore(Config{
		Allowlist: []string{"api.openai.com"},
	})
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	defer s.Close()

	v := s.Check("api.openai.com", "8443")
	if !v.Unknown || v.Reason != "NON_STANDARD_PORT" {
		t.Fatalf("expected non-standard port unknown, got %+v", v)
	}
}

func TestNoBlindSubdomainMerge(t *testing.T) {
	s, err := NewStore(Config{
		Allowlist: []string{"api.openai.com"},
	})
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	defer s.Close()

	v := s.Check("v1.api.openai.com", "443")
	if !v.Unknown {
		t.Fatalf("expected subdomain to remain untrusted without explicit policy")
	}
}

func TestExplicitWildcardPolicy(t *testing.T) {
	s, err := NewStore(Config{
		Allowlist: []string{"*.api.openai.com"},
	})
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	defer s.Close()

	v := s.Check("v1.api.openai.com", "443")
	if v.Unknown {
		t.Fatalf("expected wildcard policy to trust explicit subdomain")
	}
}

func TestTemporaryTrustTTL(t *testing.T) {
	s, err := NewStore(Config{
		Allowlist:  []string{},
		DefaultTTL: 20 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	defer s.Close()

	s.AddTemporary("temp.example.com", 20*time.Millisecond)
	if v := s.Check("temp.example.com", "443"); v.Unknown {
		t.Fatalf("expected temporary trust to allow host")
	}
	time.Sleep(40 * time.Millisecond)
	if v := s.Check("temp.example.com", "443"); !v.Unknown {
		t.Fatalf("expected temporary trust expiry to revoke host")
	}
}

func TestTrustSourceTagging(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "allowlist.yaml")
	if err := os.WriteFile(path, []byte("allowlist:\n  - persisted.example.com\n"), 0o600); err != nil {
		t.Fatalf("write allowlist: %v", err)
	}

	s, err := NewStore(Config{
		Allowlist:     []string{"static.example.com"},
		AllowlistYAML: path,
		DefaultTTL:    100 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	defer s.Close()

	s.AddTemporary("temp.example.com", 100*time.Millisecond)

	if v := s.Check("static.example.com", "443"); v.Source != TrustStatic || v.Unknown {
		t.Fatalf("expected static trust source, got %+v", v)
	}
	if v := s.Check("persisted.example.com", "443"); v.Source != TrustPersistent || v.Unknown {
		t.Fatalf("expected persistent trust source, got %+v", v)
	}
	if v := s.Check("temp.example.com", "443"); v.Source != TrustTemporary || v.Unknown {
		t.Fatalf("expected temporary trust source, got %+v", v)
	}
}

func TestPersistentTrustRejectsInsecurePermission(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "allowlist.yaml")
	if err := os.WriteFile(path, []byte("allowlist:\n  - api.openai.com\n"), 0o600); err != nil {
		t.Fatalf("write allowlist: %v", err)
	}
	if err := os.Chmod(path, 0o666); err != nil {
		t.Fatalf("chmod allowlist: %v", err)
	}

	s, err := NewStore(Config{
		AllowlistYAML: path,
	})
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	defer s.Close()

	if err := s.AddPersistent("foo.example.com"); err == nil {
		t.Fatalf("expected AddPersistent to reject insecure permission")
	}
}

func TestPersistentTrustAtomicWriteAndHotReload(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "allowlist.yaml")
	if err := os.WriteFile(path, []byte("allowlist:\n  - api.openai.com\n"), 0o600); err != nil {
		t.Fatalf("write allowlist: %v", err)
	}

	s, err := NewStore(Config{
		AllowlistYAML: path,
	})
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	defer s.Close()

	if v := s.Check("foo.example.com", "443"); !v.Unknown {
		t.Fatalf("expected host unknown before update")
	}
	if err := s.AddPersistent("foo.example.com"); err != nil {
		t.Fatalf("add persistent: %v", err)
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if v := s.Check("foo.example.com", "443"); !v.Unknown {
			data, _ := os.ReadFile(path)
			if !strings.Contains(string(data), "foo.example.com") {
				t.Fatalf("expected file content to include persisted host")
			}
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("expected hot reload to expose persisted host")
}

func TestETLDPlusOneExplicitPolicyConstraints(t *testing.T) {
	s, err := NewStore(Config{
		Allowlist: []string{"*.openai.com", "*.co.uk"},
	})
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	defer s.Close()

	if v := s.Check("v1.openai.com", "443"); v.Unknown {
		t.Fatalf("expected wildcard openai.com to allow explicit subdomain")
	}
	// Public suffix wildcard must never match.
	if v := s.Check("foo.co.uk", "443"); !v.Unknown {
		t.Fatalf("expected public-suffix wildcard to stay untrusted")
	}
	if got := etldPlusOne("a.b.example.co.uk"); got != "example.co.uk" {
		t.Fatalf("unexpected eTLD+1: %s", got)
	}
	if got := canonicalHost("https://API.OpenAI.com:443/v1/chat"); got != "api.openai.com" {
		t.Fatalf("unexpected canonical host: %s", got)
	}
}

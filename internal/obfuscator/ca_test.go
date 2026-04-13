package obfuscator

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCAManagerBootstrapsAndCachesLeafCert(t *testing.T) {
	dir := t.TempDir()
	certPath := filepath.Join(dir, "ca.crt")
	keyPath := filepath.Join(dir, "ca.key")

	manager, err := NewCAManager(certPath, keyPath, 2*time.Minute)
	if err != nil {
		t.Fatalf("new ca manager: %v", err)
	}
	if _, err := os.Stat(certPath); err != nil {
		t.Fatalf("expected ca cert file: %v", err)
	}
	if _, err := os.Stat(keyPath); err != nil {
		t.Fatalf("expected ca key file: %v", err)
	}

	first, err := manager.LeafForHost("api.openai.com")
	if err != nil {
		t.Fatalf("leaf cert first: %v", err)
	}
	second, err := manager.LeafForHost("api.openai.com")
	if err != nil {
		t.Fatalf("leaf cert second: %v", err)
	}
	if len(first.Certificate) == 0 || len(second.Certificate) == 0 {
		t.Fatalf("expected non-empty certificate chains")
	}
	if string(first.Certificate[0]) != string(second.Certificate[0]) {
		t.Fatalf("expected cached leaf certificate for same host and ttl")
	}
}

func TestCAManagerRefreshesLeafAfterTTL(t *testing.T) {
	dir := t.TempDir()
	certPath := filepath.Join(dir, "ca.crt")
	keyPath := filepath.Join(dir, "ca.key")

	manager, err := NewCAManager(certPath, keyPath, 30*time.Millisecond)
	if err != nil {
		t.Fatalf("new ca manager: %v", err)
	}

	first, err := manager.LeafForHost("api.anthropic.com")
	if err != nil {
		t.Fatalf("leaf cert first: %v", err)
	}
	time.Sleep(50 * time.Millisecond)
	second, err := manager.LeafForHost("api.anthropic.com")
	if err != nil {
		t.Fatalf("leaf cert second: %v", err)
	}
	if len(first.Certificate) == 0 || len(second.Certificate) == 0 {
		t.Fatalf("expected non-empty certificate chains")
	}
	if string(first.Certificate[0]) == string(second.Certificate[0]) {
		t.Fatalf("expected refreshed leaf certificate after ttl expiry")
	}
}

func TestCAManagerRejectsMalformedExistingPEM(t *testing.T) {
	dir := t.TempDir()
	certPath := filepath.Join(dir, "ca.crt")
	keyPath := filepath.Join(dir, "ca.key")
	if err := os.WriteFile(certPath, []byte("bad-cert"), 0o600); err != nil {
		t.Fatalf("write cert: %v", err)
	}
	if err := os.WriteFile(keyPath, []byte("bad-key"), 0o600); err != nil {
		t.Fatalf("write key: %v", err)
	}

	_, err := NewCAManager(certPath, keyPath, 2*time.Minute)
	if err == nil {
		t.Fatalf("expected malformed PEM to fail")
	}
	if !strings.Contains(err.Error(), "parse ca") && !strings.Contains(err.Error(), "invalid ca") {
		t.Fatalf("unexpected malformed PEM error: %v", err)
	}
}

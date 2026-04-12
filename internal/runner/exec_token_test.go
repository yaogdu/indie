package runner

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTokenFingerprint(t *testing.T) {
	got := tokenFingerprint("abc")
	want := "ba7816bf8f01cfea"
	if got != want {
		t.Fatalf("unexpected fingerprint: got %q, want %q", got, want)
	}
}

func TestWriteGeneratedTokenFile(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "indie.yaml")
	if err := os.WriteFile(configPath, []byte("mode: strict\n"), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	tokenPath, err := writeGeneratedTokenFile(configPath, "secret-token")
	if err != nil {
		t.Fatalf("writeGeneratedTokenFile failed: %v", err)
	}
	if tokenPath == "" {
		t.Fatalf("expected non-empty token path")
	}

	raw, err := os.ReadFile(tokenPath)
	if err != nil {
		t.Fatalf("read token file: %v", err)
	}
	if string(raw) != "secret-token\n" {
		t.Fatalf("unexpected token file content: %q", string(raw))
	}

	info, err := os.Stat(tokenPath)
	if err != nil {
		t.Fatalf("stat token file: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("expected mode 0600, got %o", info.Mode().Perm())
	}
}

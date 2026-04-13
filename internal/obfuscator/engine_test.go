package obfuscator

import (
	"strings"
	"testing"
	"time"
)

func TestMaskAndUnmaskPayload(t *testing.T) {
	e := NewEngine(EngineOptions{
		Retention:  time.Hour,
		MaxEntries: 128,
	})

	raw := []byte(`{"token":"sk-live-abc","path":"/workspace/secrets.txt","note":"sk-live-abc appears twice sk-live-abc"}`)
	masked := e.MaskPayload("session-1", "scope-a", raw, []string{"sk-live-abc", "/workspace/secrets.txt"})
	if masked.MaskedCount != 2 {
		t.Fatalf("expected 2 masked symbols, got %d", masked.MaskedCount)
	}
	if strings.Contains(string(masked.Payload), "sk-live-abc") {
		t.Fatalf("expected token to be masked")
	}
	if strings.Contains(string(masked.Payload), "/workspace/secrets.txt") {
		t.Fatalf("expected path to be masked")
	}

	unmasked := e.UnmaskPayload("session-1", "scope-a", masked.Payload)
	if unmasked.RestoredCount == 0 {
		t.Fatalf("expected restored symbols")
	}
	if string(unmasked.Payload) != string(raw) {
		t.Fatalf("expected exact payload recovery, got %s", string(unmasked.Payload))
	}
}

func TestScopeIsolationGeneratesDifferentSymbols(t *testing.T) {
	e := NewEngine(EngineOptions{
		Retention:  time.Hour,
		MaxEntries: 128,
	})

	raw := []byte(`{"secret":"TOKEN-123"}`)
	maskedA := e.MaskPayload("session-1", "scope-a", raw, []string{"TOKEN-123"})
	maskedB := e.MaskPayload("session-1", "scope-b", raw, []string{"TOKEN-123"})
	if string(maskedA.Payload) == string(maskedB.Payload) {
		t.Fatalf("expected scope isolation to produce different obfuscated symbols")
	}
}

func TestRetentionCleanupRemovesExpiredMappings(t *testing.T) {
	e := NewEngine(EngineOptions{
		Retention:  20 * time.Millisecond,
		MaxEntries: 128,
	})

	raw := []byte(`{"secret":"TOKEN-123"}`)
	masked := e.MaskPayload("session-1", "scope-a", raw, []string{"TOKEN-123"})
	if strings.Contains(string(masked.Payload), "TOKEN-123") {
		t.Fatalf("expected symbol masked before cleanup")
	}
	time.Sleep(40 * time.Millisecond)
	e.Cleanup(time.Now())

	unmasked := e.UnmaskPayload("session-1", "scope-a", masked.Payload)
	if string(unmasked.Payload) != string(masked.Payload) {
		t.Fatalf("expected expired mappings not to be restored")
	}
}

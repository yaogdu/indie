package enterprise

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPolicyVerifierValidateAndReplay(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	keysPath := filepath.Join(t.TempDir(), "keys.json")
	statePath := filepath.Join(t.TempDir(), "state.json")
	keys := keyFile{Keys: []trustedKey{{
		KID:       "k1",
		Alg:       "ed25519",
		PublicKey: base64.StdEncoding.EncodeToString(pub),
	}}}
	keysRaw, _ := json.Marshal(keys)
	if err := os.WriteFile(keysPath, keysRaw, 0o600); err != nil {
		t.Fatalf("write keys: %v", err)
	}

	v, err := NewPolicyVerifier(PolicyVerifierConfig{
		PublicKeysPath: keysPath,
		StatePath:      statePath,
		MaxClockSkew:   30 * time.Second,
	})
	if err != nil {
		t.Fatalf("NewPolicyVerifier: %v", err)
	}

	now := time.Now().UTC()
	env := PolicyEnvelope{
		Alg:          "ed25519",
		Kid:          "k1",
		Version:      2,
		IssuedAtUnix: now.Unix(),
		ExpireAtUnix: now.Add(30 * time.Minute).Unix(),
		JTI:          "jti-1",
		Payload:      []byte(`{"policy_yaml":"version: 1\nrules:\n  - id: allow\n    action: ALLOW\n    match:\n      field: payload\n      regex: '.*'\n"}`),
	}
	sig, err := SignPolicyEnvelope(env, priv)
	if err != nil {
		t.Fatalf("SignPolicyEnvelope: %v", err)
	}
	env.Signature = sig
	if err := v.ValidateAndTrack(env, now); err != nil {
		t.Fatalf("ValidateAndTrack failed: %v", err)
	}
	if err := v.ValidateAndTrack(env, now.Add(1*time.Second)); err != ErrPolicyReplay {
		t.Fatalf("expected replay error, got: %v", err)
	}
}

func TestPolicyVerifierVersionAndRollback(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	dir := t.TempDir()
	keysPath := filepath.Join(dir, "keys.json")
	statePath := filepath.Join(dir, "state.json")
	keys := keyFile{Keys: []trustedKey{{
		KID:       "k1",
		Alg:       "ed25519",
		PublicKey: base64.StdEncoding.EncodeToString(pub),
	}}}
	keysRaw, _ := json.Marshal(keys)
	if err := os.WriteFile(keysPath, keysRaw, 0o600); err != nil {
		t.Fatalf("write keys: %v", err)
	}
	v, err := NewPolicyVerifier(PolicyVerifierConfig{PublicKeysPath: keysPath, StatePath: statePath, MaxClockSkew: 30 * time.Second})
	if err != nil {
		t.Fatalf("NewPolicyVerifier: %v", err)
	}
	now := time.Now().UTC()
	mk := func(version int64, jti string, rollback bool) PolicyEnvelope {
		env := PolicyEnvelope{
			Alg:               "ed25519",
			Kid:               "k1",
			Version:           version,
			IssuedAtUnix:      now.Unix(),
			ExpireAtUnix:      now.Add(20 * time.Minute).Unix(),
			JTI:               jti,
			Payload:           []byte(`{"policy_yaml":"version: 1\nrules:\n  - id: allow\n    action: ALLOW\n    match:\n      field: payload\n      regex: '.*'\n"}`),
			RollbackDirective: rollback,
		}
		sig, err := SignPolicyEnvelope(env, priv)
		if err != nil {
			t.Fatalf("sign envelope: %v", err)
		}
		env.Signature = sig
		return env
	}
	if err := v.ValidateAndTrack(mk(3, "a", false), now); err != nil {
		t.Fatalf("validate version 3: %v", err)
	}
	if err := v.ValidateAndTrack(mk(2, "b", false), now.Add(1*time.Second)); err != ErrPolicyVersion {
		t.Fatalf("expected version error, got %v", err)
	}
	if err := v.ValidateAndTrack(mk(2, "c", true), now.Add(2*time.Second)); err != nil {
		t.Fatalf("expected signed rollback to pass, got %v", err)
	}
}

func TestPolicyVerifierClockSkew(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	dir := t.TempDir()
	keysPath := filepath.Join(dir, "keys.json")
	statePath := filepath.Join(dir, "state.json")
	keys := keyFile{Keys: []trustedKey{{
		KID:       "k1",
		Alg:       "ed25519",
		PublicKey: base64.StdEncoding.EncodeToString(pub),
	}}}
	keysRaw, _ := json.Marshal(keys)
	if err := os.WriteFile(keysPath, keysRaw, 0o600); err != nil {
		t.Fatalf("write keys: %v", err)
	}
	v, err := NewPolicyVerifier(PolicyVerifierConfig{PublicKeysPath: keysPath, StatePath: statePath, MaxClockSkew: 30 * time.Second})
	if err != nil {
		t.Fatalf("NewPolicyVerifier: %v", err)
	}
	now := time.Now().UTC()
	env := PolicyEnvelope{
		Alg:          "ed25519",
		Kid:          "k1",
		Version:      1,
		IssuedAtUnix: now.Add(2 * time.Minute).Unix(),
		ExpireAtUnix: now.Add(20 * time.Minute).Unix(),
		JTI:          "future",
		Payload:      []byte(`{"policy_yaml":"version: 1\nrules:\n  - id: allow\n    action: ALLOW\n    match:\n      field: payload\n      regex: '.*'\n"}`),
	}
	sig, err := SignPolicyEnvelope(env, priv)
	if err != nil {
		t.Fatalf("sign envelope: %v", err)
	}
	env.Signature = sig
	if err := v.ValidateAndTrack(env, now); err != ErrPolicyClockSkew {
		t.Fatalf("expected clock skew error, got %v", err)
	}
}

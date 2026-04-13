package enterprise

import (
	"crypto"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

var (
	ErrPolicyReplay      = errors.New("enterprise policy replay detected")
	ErrPolicyVersion     = errors.New("enterprise policy version is not monotonic")
	ErrPolicyClockSkew   = errors.New("enterprise policy clock skew exceeded")
	ErrPolicyExpired     = errors.New("enterprise policy envelope expired")
	ErrPolicyBadSig      = errors.New("enterprise policy signature verification failed")
	ErrPolicyUnknownKey  = errors.New("enterprise policy key id not trusted")
	ErrPolicyRollbackReq = errors.New("enterprise policy rollback directive is required")
)

type PolicyVerifierConfig struct {
	PublicKeysPath string
	StatePath      string
	MaxClockSkew   time.Duration
}

type PolicyVerifier struct {
	mu    sync.Mutex
	cfg   PolicyVerifierConfig
	state policyState
}

type policyState struct {
	Version int64            `json:"version"`
	JTISeen map[string]int64 `json:"jti_seen"`
}

type keyFile struct {
	Keys []trustedKey `json:"keys"`
}

type trustedKey struct {
	KID       string `json:"kid"`
	Alg       string `json:"alg"`
	PublicKey string `json:"public_key"`
}

type envelopeSigningPayload struct {
	Alg               string          `json:"alg"`
	Kid               string          `json:"kid"`
	Version           int64           `json:"version"`
	IssuedAtUnix      int64           `json:"issued_at"`
	ExpireAtUnix      int64           `json:"expire_at"`
	JTI               string          `json:"jti"`
	Payload           json.RawMessage `json:"payload"`
	RollbackDirective bool            `json:"rollback_directive,omitempty"`
}

func NewPolicyVerifier(cfg PolicyVerifierConfig) (*PolicyVerifier, error) {
	if cfg.MaxClockSkew <= 0 {
		cfg.MaxClockSkew = 30 * time.Second
	}
	v := &PolicyVerifier{cfg: cfg}
	if err := v.loadState(); err != nil {
		return nil, err
	}
	return v, nil
}

func (v *PolicyVerifier) ValidateAndTrack(env PolicyEnvelope, now time.Time) error {
	v.mu.Lock()
	defer v.mu.Unlock()

	if strings.TrimSpace(env.Alg) == "" || strings.TrimSpace(env.Kid) == "" || strings.TrimSpace(env.JTI) == "" {
		return errors.New("enterprise policy envelope missing required metadata")
	}
	if env.Version <= 0 {
		return errors.New("enterprise policy version must be > 0")
	}
	if env.IssuedAtUnix <= 0 || env.ExpireAtUnix <= 0 {
		return errors.New("enterprise policy issued_at/expire_at must be set")
	}
	issuedAt := time.Unix(env.IssuedAtUnix, 0)
	expireAt := time.Unix(env.ExpireAtUnix, 0)
	if now.Add(v.cfg.MaxClockSkew).Before(issuedAt) {
		return ErrPolicyClockSkew
	}
	if now.Add(-v.cfg.MaxClockSkew).After(expireAt) {
		return ErrPolicyExpired
	}
	if expireAt.Before(issuedAt) {
		return errors.New("enterprise policy expire_at is before issued_at")
	}

	if seen, ok := v.state.JTISeen[env.JTI]; ok {
		if now.Unix() <= seen {
			return ErrPolicyReplay
		}
	}

	if env.Version <= v.state.Version {
		if !env.RollbackDirective {
			return ErrPolicyVersion
		}
		if env.Version == v.state.Version {
			return ErrPolicyVersion
		}
	}

	if err := v.verifySignature(env); err != nil {
		return err
	}

	v.state.Version = env.Version
	if v.state.JTISeen == nil {
		v.state.JTISeen = make(map[string]int64, 128)
	}
	v.state.JTISeen[env.JTI] = expireAt.Unix()
	v.pruneExpiredJTIs(now.Unix())
	return v.saveState()
}

func (v *PolicyVerifier) verifySignature(env PolicyEnvelope) error {
	keys, err := loadTrustedKeys(v.cfg.PublicKeysPath)
	if err != nil {
		return err
	}
	var key *trustedKey
	for i := range keys {
		if strings.EqualFold(keys[i].KID, env.Kid) {
			key = &keys[i]
			break
		}
	}
	if key == nil {
		return ErrPolicyUnknownKey
	}
	if !strings.EqualFold(key.Alg, env.Alg) {
		return fmt.Errorf("policy key algorithm mismatch: envelope=%s key=%s", env.Alg, key.Alg)
	}

	sig, err := decodeBase64(env.Signature)
	if err != nil {
		return fmt.Errorf("decode envelope signature: %w", err)
	}
	payload := envelopeSigningPayload{
		Alg:               env.Alg,
		Kid:               env.Kid,
		Version:           env.Version,
		IssuedAtUnix:      env.IssuedAtUnix,
		ExpireAtUnix:      env.ExpireAtUnix,
		JTI:               env.JTI,
		Payload:           env.Payload,
		RollbackDirective: env.RollbackDirective,
	}
	signingBody, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	switch strings.ToLower(strings.TrimSpace(env.Alg)) {
	case "ed25519":
		pubRaw, err := decodeBase64(key.PublicKey)
		if err != nil {
			return fmt.Errorf("decode ed25519 key: %w", err)
		}
		if len(pubRaw) != ed25519.PublicKeySize {
			return errors.New("invalid ed25519 public key size")
		}
		if !ed25519.Verify(ed25519.PublicKey(pubRaw), signingBody, sig) {
			return ErrPolicyBadSig
		}
		return nil
	case "rs256":
		pub, err := parseRSAPublicKey(key.PublicKey)
		if err != nil {
			return err
		}
		h := sha256.Sum256(signingBody)
		if err := rsa.VerifyPKCS1v15(pub, crypto.SHA256, h[:], sig); err != nil {
			return ErrPolicyBadSig
		}
		return nil
	default:
		return fmt.Errorf("unsupported enterprise policy alg %q", env.Alg)
	}
}

func (v *PolicyVerifier) pruneExpiredJTIs(nowUnix int64) {
	for jti, expiry := range v.state.JTISeen {
		if expiry < nowUnix {
			delete(v.state.JTISeen, jti)
		}
	}
}

func decodeBase64(v string) ([]byte, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return nil, errors.New("empty base64 value")
	}
	if raw, err := base64.StdEncoding.DecodeString(v); err == nil {
		return raw, nil
	}
	return base64.RawURLEncoding.DecodeString(v)
}

func parseRSAPublicKey(input string) (*rsa.PublicKey, error) {
	input = strings.TrimSpace(input)
	if input == "" {
		return nil, errors.New("empty rsa public key")
	}
	if raw, err := decodeBase64(input); err == nil {
		if parsed, err := x509.ParsePKIXPublicKey(raw); err == nil {
			if pub, ok := parsed.(*rsa.PublicKey); ok {
				return pub, nil
			}
		}
		if parsed, err := x509.ParsePKCS1PublicKey(raw); err == nil {
			return parsed, nil
		}
	}
	block, _ := pem.Decode([]byte(input))
	if block == nil {
		return nil, errors.New("invalid rsa public key encoding")
	}
	if parsed, err := x509.ParsePKIXPublicKey(block.Bytes); err == nil {
		if pub, ok := parsed.(*rsa.PublicKey); ok {
			return pub, nil
		}
	}
	if parsed, err := x509.ParsePKCS1PublicKey(block.Bytes); err == nil {
		return parsed, nil
	}
	return nil, errors.New("failed to parse rsa public key")
}

func loadTrustedKeys(path string) ([]trustedKey, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil, errors.New("enterprise.policy.public_keys_path is empty")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read trusted keys: %w", err)
	}
	var parsed keyFile
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, fmt.Errorf("parse trusted keys: %w", err)
	}
	if len(parsed.Keys) == 0 {
		return nil, errors.New("trusted keys file has no keys")
	}
	return parsed.Keys, nil
}

func (v *PolicyVerifier) loadState() error {
	if strings.TrimSpace(v.cfg.StatePath) == "" {
		v.state = policyState{JTISeen: make(map[string]int64, 128)}
		return nil
	}
	raw, err := os.ReadFile(v.cfg.StatePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			v.state = policyState{JTISeen: make(map[string]int64, 128)}
			return nil
		}
		return fmt.Errorf("read enterprise policy state: %w", err)
	}
	var parsed policyState
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return fmt.Errorf("parse enterprise policy state: %w", err)
	}
	if parsed.JTISeen == nil {
		parsed.JTISeen = make(map[string]int64, 128)
	}
	v.state = parsed
	return nil
}

func (v *PolicyVerifier) saveState() error {
	if strings.TrimSpace(v.cfg.StatePath) == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(v.cfg.StatePath), 0o700); err != nil {
		return fmt.Errorf("create enterprise policy state directory: %w", err)
	}
	raw, err := json.MarshalIndent(v.state, "", "  ")
	if err != nil {
		return err
	}
	tmp := v.cfg.StatePath + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return fmt.Errorf("write enterprise policy state temp: %w", err)
	}
	if err := os.Rename(tmp, v.cfg.StatePath); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("replace enterprise policy state: %w", err)
	}
	if err := os.Chmod(v.cfg.StatePath, 0o600); err != nil {
		return fmt.Errorf("chmod enterprise policy state: %w", err)
	}
	return nil
}

func SignPolicyEnvelope(env PolicyEnvelope, privateKey ed25519.PrivateKey) (string, error) {
	payload := envelopeSigningPayload{
		Alg:               env.Alg,
		Kid:               env.Kid,
		Version:           env.Version,
		IssuedAtUnix:      env.IssuedAtUnix,
		ExpireAtUnix:      env.ExpireAtUnix,
		JTI:               env.JTI,
		Payload:           env.Payload,
		RollbackDirective: env.RollbackDirective,
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	if len(privateKey) == 0 {
		_, key, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			return "", err
		}
		privateKey = key
	}
	sig := ed25519.Sign(privateKey, raw)
	return base64.StdEncoding.EncodeToString(sig), nil
}

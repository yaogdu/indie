package cp

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type signingKeyFile struct {
	KID        string `json:"kid"`
	Alg        string `json:"alg"`
	PrivateKey string `json:"private_key"`
}

type trustedKeyFile struct {
	Keys []trustedPolicyKey `json:"keys"`
}

type trustedPolicyKey struct {
	KID       string `json:"kid"`
	Alg       string `json:"alg"`
	PublicKey string `json:"public_key"`
}

func ensurePolicySigningKey(privateKeyPath, publicKeysPath, defaultKID string) (string, ed25519.PrivateKey, error) {
	privateKeyPath = strings.TrimSpace(privateKeyPath)
	publicKeysPath = strings.TrimSpace(publicKeysPath)
	if privateKeyPath == "" {
		return "", nil, errors.New("control-plane policy signing private key path is required")
	}
	kid := strings.TrimSpace(defaultKID)
	if kid == "" {
		kid = "cp-local"
	}
	if err := os.MkdirAll(filepath.Dir(privateKeyPath), 0o755); err != nil {
		return "", nil, fmt.Errorf("create policy signing key dir: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(publicKeysPath), 0o755); err != nil {
		return "", nil, fmt.Errorf("create policy public key dir: %w", err)
	}
	if raw, err := os.ReadFile(privateKeyPath); err == nil {
		parsed, priv, parseErr := parseSigningPrivateKey(raw)
		if parseErr != nil {
			return "", nil, parseErr
		}
		if strings.TrimSpace(parsed.KID) != "" {
			kid = strings.TrimSpace(parsed.KID)
		}
		if err := upsertPublicKey(publicKeysPath, kid, priv.Public().(ed25519.PublicKey)); err != nil {
			return "", nil, err
		}
		return kid, priv, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", nil, fmt.Errorf("read policy signing key: %w", err)
	}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return "", nil, fmt.Errorf("generate policy signing key: %w", err)
	}
	keyFile := signingKeyFile{
		KID:        kid,
		Alg:        "ed25519",
		PrivateKey: base64.StdEncoding.EncodeToString(priv),
	}
	raw, _ := json.MarshalIndent(keyFile, "", "  ")
	if err := os.WriteFile(privateKeyPath, raw, 0o600); err != nil {
		return "", nil, fmt.Errorf("write policy signing key: %w", err)
	}
	if err := upsertPublicKey(publicKeysPath, kid, pub); err != nil {
		return "", nil, err
	}
	return kid, priv, nil
}

func parseSigningPrivateKey(raw []byte) (signingKeyFile, ed25519.PrivateKey, error) {
	trimmed := strings.TrimSpace(string(raw))
	var file signingKeyFile
	if strings.HasPrefix(trimmed, "{") {
		if err := json.Unmarshal([]byte(trimmed), &file); err != nil {
			return signingKeyFile{}, nil, fmt.Errorf("parse policy signing key file: %w", err)
		}
	} else {
		file = signingKeyFile{Alg: "ed25519", PrivateKey: trimmed}
	}
	if alg := strings.ToLower(strings.TrimSpace(file.Alg)); alg != "" && alg != "ed25519" {
		return signingKeyFile{}, nil, fmt.Errorf("unsupported policy signing algorithm %q", file.Alg)
	}
	decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(file.PrivateKey))
	if err != nil {
		return signingKeyFile{}, nil, fmt.Errorf("decode policy signing private key: %w", err)
	}
	if len(decoded) != ed25519.PrivateKeySize {
		return signingKeyFile{}, nil, errors.New("policy signing private key must be an ed25519 private key")
	}
	return file, ed25519.PrivateKey(decoded), nil
}

func upsertPublicKey(path, kid string, pub ed25519.PublicKey) error {
	if strings.TrimSpace(path) == "" {
		return errors.New("control-plane public key path is required")
	}
	var keys trustedKeyFile
	if raw, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(raw, &keys); err != nil {
			return fmt.Errorf("parse control-plane public keys: %w", err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("read control-plane public keys: %w", err)
	}
	encoded := base64.StdEncoding.EncodeToString(pub)
	updated := false
	for i := range keys.Keys {
		if strings.TrimSpace(keys.Keys[i].KID) != kid {
			continue
		}
		keys.Keys[i].Alg = "ed25519"
		keys.Keys[i].PublicKey = encoded
		updated = true
		break
	}
	if !updated {
		keys.Keys = append(keys.Keys, trustedPolicyKey{KID: kid, Alg: "ed25519", PublicKey: encoded})
	}
	raw, _ := json.MarshalIndent(keys, "", "  ")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		return fmt.Errorf("write control-plane public keys: %w", err)
	}
	return nil
}

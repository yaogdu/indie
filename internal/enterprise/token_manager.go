package enterprise

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

var (
	ErrRefreshTokenMissing   = errors.New("enterprise refresh token missing")
	ErrRefreshEndpointNotSet = errors.New("enterprise refresh endpoint is not configured")
)

type TokenManagerConfig struct {
	AccessToken      string
	AccessTTL        time.Duration
	RefreshBefore    time.Duration
	RefreshEndpoint  string
	RefreshTokenPath string
	RequestTimeout   time.Duration
	HTTPClient       *http.Client
}

type TokenManager struct {
	mu  sync.RWMutex
	cfg TokenManagerConfig

	httpClient *http.Client
	access     string
	expiresAt  time.Time
}

type refreshRequest struct {
	RefreshToken string `json:"refresh_token"`
}

type refreshResponse struct {
	AccessToken    string `json:"access_token"`
	ExpiresInSec   int64  `json:"expires_in_sec"`
	RefreshToken   string `json:"refresh_token"`
	RefreshTokenID string `json:"refresh_token_id"`
}

func NewTokenManager(cfg TokenManagerConfig) *TokenManager {
	if cfg.AccessTTL <= 0 {
		cfg.AccessTTL = 24 * time.Hour
	}
	if cfg.RefreshBefore <= 0 {
		cfg.RefreshBefore = 10 * time.Minute
	}
	if cfg.RequestTimeout <= 0 {
		cfg.RequestTimeout = 5 * time.Second
	}
	m := &TokenManager{
		cfg:    cfg,
		access: strings.TrimSpace(cfg.AccessToken),
	}
	if cfg.HTTPClient != nil {
		m.httpClient = cfg.HTTPClient
	} else {
		m.httpClient = &http.Client{Timeout: cfg.RequestTimeout}
	}
	if m.access != "" {
		m.expiresAt = time.Now().Add(cfg.AccessTTL)
	}
	return m
}

func (m *TokenManager) AccessToken(ctx context.Context) (string, error) {
	m.mu.RLock()
	token := m.access
	expires := m.expiresAt
	cfg := m.cfg
	m.mu.RUnlock()

	now := time.Now()
	if token != "" {
		if expires.IsZero() || now.Before(expires.Add(-cfg.RefreshBefore)) {
			return token, nil
		}
	}
	if err := m.Refresh(ctx); err != nil {
		if token != "" {
			return token, nil
		}
		return "", err
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.access == "" {
		return "", errors.New("enterprise access token is empty")
	}
	return m.access, nil
}

func (m *TokenManager) Refresh(ctx context.Context) error {
	refreshToken, err := loadRefreshToken(m.cfg.RefreshTokenPath)
	if err != nil {
		return err
	}
	if strings.TrimSpace(m.cfg.RefreshEndpoint) == "" {
		return ErrRefreshEndpointNotSet
	}
	body, err := json.Marshal(refreshRequest{RefreshToken: refreshToken})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, m.cfg.RefreshEndpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := m.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
		return fmt.Errorf("refresh token request failed: status=%d body=%s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}

	var parsed refreshResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&parsed); err != nil {
		return fmt.Errorf("parse refresh response: %w", err)
	}
	parsed.AccessToken = strings.TrimSpace(parsed.AccessToken)
	if parsed.AccessToken == "" {
		return errors.New("refresh response missing access_token")
	}

	ttl := m.cfg.AccessTTL
	if parsed.ExpiresInSec > 0 {
		ttl = time.Duration(parsed.ExpiresInSec) * time.Second
	}

	m.mu.Lock()
	m.access = parsed.AccessToken
	m.expiresAt = time.Now().Add(ttl)
	m.mu.Unlock()

	if strings.TrimSpace(parsed.RefreshToken) != "" && parsed.RefreshToken != refreshToken {
		if err := saveRefreshToken(m.cfg.RefreshTokenPath, parsed.RefreshToken); err != nil {
			return err
		}
	}
	return nil
}

func (m *TokenManager) ExpiresAt() time.Time {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.expiresAt
}

func loadRefreshToken(path string) (string, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return "", ErrRefreshTokenMissing
	}
	info, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", ErrRefreshTokenMissing
		}
		return "", err
	}
	if info.IsDir() {
		return "", fmt.Errorf("refresh token path is a directory: %s", path)
	}
	if runtime.GOOS != "windows" {
		if info.Mode().Perm()&0o077 != 0 {
			return "", fmt.Errorf("refresh token file permissions must be 0600 (got %o)", info.Mode().Perm())
		}
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	token := strings.TrimSpace(string(raw))
	if token == "" {
		return "", ErrRefreshTokenMissing
	}
	return token, nil
}

func saveRefreshToken(path, token string) error {
	path = strings.TrimSpace(path)
	if path == "" {
		return errors.New("empty refresh token path")
	}
	token = strings.TrimSpace(token)
	if token == "" {
		return errors.New("empty refresh token")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("create refresh token directory: %w", err)
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(token+"\n"), 0o600); err != nil {
		return fmt.Errorf("write refresh token temp file: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("replace refresh token file: %w", err)
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(path, 0o600); err != nil {
			return fmt.Errorf("chmod refresh token file: %w", err)
		}
	}
	return nil
}

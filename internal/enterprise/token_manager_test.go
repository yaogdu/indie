package enterprise

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLoadRefreshTokenPermissionGuard(t *testing.T) {
	path := filepath.Join(t.TempDir(), "refresh.token")
	if err := os.WriteFile(path, []byte("rt-demo\n"), 0o644); err != nil {
		t.Fatalf("write refresh token: %v", err)
	}
	_, err := loadRefreshToken(path)
	if err == nil {
		t.Fatalf("expected insecure permission error")
	}
	if !strings.Contains(err.Error(), "0600") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestTokenManagerRefreshFlow(t *testing.T) {
	var gotRefresh string
	fakeHTTP := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			if req.Method != http.MethodPost {
				t.Fatalf("unexpected method: %s", req.Method)
			}
			var body refreshRequest
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				t.Fatalf("decode request: %v", err)
			}
			gotRefresh = body.RefreshToken
			respRaw, _ := json.Marshal(refreshResponse{
				AccessToken:  "at-new",
				ExpiresInSec: 3600,
				RefreshToken: "rt-next",
			})
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     make(http.Header),
				Body:       io.NopCloser(bytes.NewReader(respRaw)),
			}, nil
		}),
	}

	path := filepath.Join(t.TempDir(), "refresh.token")
	if err := os.WriteFile(path, []byte("rt-initial\n"), 0o600); err != nil {
		t.Fatalf("write refresh token: %v", err)
	}

	m := NewTokenManager(TokenManagerConfig{
		AccessToken:      "",
		AccessTTL:        1 * time.Hour,
		RefreshBefore:    10 * time.Minute,
		RefreshEndpoint:  "https://control.local/token/refresh",
		RefreshTokenPath: path,
		RequestTimeout:   2 * time.Second,
		HTTPClient:       fakeHTTP,
	})
	token, err := m.AccessToken(context.Background())
	if err != nil {
		t.Fatalf("AccessToken failed: %v", err)
	}
	if token != "at-new" {
		t.Fatalf("unexpected access token: %s", token)
	}
	if gotRefresh != "rt-initial" {
		t.Fatalf("refresh token not propagated: %s", gotRefresh)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read refresh token path: %v", err)
	}
	if strings.TrimSpace(string(raw)) != "rt-next" {
		t.Fatalf("expected refreshed token persisted, got %q", strings.TrimSpace(string(raw)))
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (fn roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return fn(req)
}

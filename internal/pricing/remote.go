package pricing

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

type RemoteConfig struct {
	URL             string
	Timeout         time.Duration
	SignatureKey    string
	SignatureHeader string
	PersistFile     string
}

type RemoteSyncOptions struct {
	Config   RemoteConfig
	Interval time.Duration
	MaxAge   time.Duration
	Fallback ModelRate
	OnUpdate func(Rates)
	OnWarn   func(string)
}

func StartRemoteSync(ctx context.Context, opts RemoteSyncOptions) (func(), error) {
	cfg := opts.Config
	if strings.TrimSpace(cfg.URL) == "" {
		return func() {}, nil
	}
	if opts.Interval <= 0 {
		return nil, fmt.Errorf("pricing remote interval must be > 0")
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 3 * time.Second
	}
	if strings.TrimSpace(cfg.SignatureHeader) == "" {
		cfg.SignatureHeader = "X-Price-Signature"
	}
	if strings.TrimSpace(cfg.SignatureKey) == "" {
		return nil, fmt.Errorf("pricing remote signature key is required")
	}

	stopCh := make(chan struct{})
	var once sync.Once
	doneCh := make(chan struct{})

	notifyWarn := func(msg string) {
		if msg == "" || opts.OnWarn == nil {
			return
		}
		opts.OnWarn(msg)
	}

	go func() {
		defer close(doneCh)
		ticker := time.NewTicker(opts.Interval)
		defer ticker.Stop()

		runOnce := func() {
			rates, table, warning, err := FetchRemoteRates(ctx, cfg, opts.MaxAge, opts.Fallback)
			if err != nil {
				notifyWarn(fmt.Sprintf("pricing remote fetch failed: %v", err))
				return
			}
			if warning != "" {
				notifyWarn(warning)
			}
			if cfg.PersistFile != "" {
				if err := PersistRatesFile(cfg.PersistFile, table); err != nil {
					notifyWarn(fmt.Sprintf("persist pricing file failed: %v", err))
				}
			}
			if opts.OnUpdate != nil {
				opts.OnUpdate(rates)
			}
		}

		// Initial background pull on startup.
		runOnce()

		for {
			select {
			case <-ctx.Done():
				return
			case <-stopCh:
				return
			case <-ticker.C:
				runOnce()
			}
		}
	}()

	stop := func() {
		once.Do(func() {
			close(stopCh)
			<-doneCh
		})
	}
	return stop, nil
}

func FetchRemoteRates(ctx context.Context, cfg RemoteConfig, maxAge time.Duration, fallback ModelRate) (Rates, Table, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, cfg.URL, nil)
	if err != nil {
		return Rates{}, Table{}, "", err
	}

	client := &http.Client{
		Timeout: cfg.Timeout,
	}
	resp, err := client.Do(req)
	if err != nil {
		return Rates{}, Table{}, "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return Rates{}, Table{}, "", fmt.Errorf("unexpected status %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return Rates{}, Table{}, "", err
	}

	signature := strings.TrimSpace(resp.Header.Get(cfg.SignatureHeader))
	if signature == "" {
		return Rates{}, Table{}, "", fmt.Errorf("missing signature header %q", cfg.SignatureHeader)
	}
	if !verifySignature(body, signature, cfg.SignatureKey) {
		return Rates{}, Table{}, "", fmt.Errorf("invalid pricing signature")
	}

	var table Table
	if err := json.Unmarshal(body, &table); err != nil {
		return Rates{}, Table{}, "", fmt.Errorf("decode remote pricing: %w", err)
	}

	rates, warning, err := LoadRatesFromBytes(body, cfg.URL, maxAge, fallback)
	if err != nil {
		return Rates{}, Table{}, "", err
	}
	return rates, table, warning, nil
}

func verifySignature(payload []byte, signatureHex, key string) bool {
	sig, err := hex.DecodeString(strings.TrimSpace(signatureHex))
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, []byte(key))
	_, _ = mac.Write(payload)
	expected := mac.Sum(nil)
	return hmac.Equal(sig, expected)
}

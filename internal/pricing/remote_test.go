package pricing

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestFetchRemoteRatesWithValidSignature(t *testing.T) {
	key := "test-secret"
	table := Table{
		LastUpdated: time.Now().UTC().Format(time.RFC3339),
		Default: ModelRate{
			InputPer1KUSD:  0.003,
			OutputPer1KUSD: 0.009,
		},
		Models: map[string]ModelRate{
			"gpt-test": {
				InputPer1KUSD:  0.004,
				OutputPer1KUSD: 0.01,
			},
		},
	}
	body := mustMarshal(table)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-Price-Signature", sign(body, key))
		_, _ = w.Write(body)
	}))
	defer server.Close()

	rates, _, _, err := FetchRemoteRates(context.Background(), RemoteConfig{
		URL:             server.URL,
		Timeout:         2 * time.Second,
		SignatureKey:    key,
		SignatureHeader: "X-Price-Signature",
	}, 24*time.Hour, BuiltinDefaultRate())
	if err != nil {
		t.Fatalf("fetch remote rates failed: %v", err)
	}

	rt := rates.RateForModel("gpt-test")
	if rt.InputPer1KUSD != 0.004 || rt.OutputPer1KUSD != 0.01 {
		t.Fatalf("unexpected model rate: %+v", rt)
	}
}

func TestFetchRemoteRatesWithInvalidSignature(t *testing.T) {
	key := "test-secret"
	table := Table{
		LastUpdated: time.Now().UTC().Format(time.RFC3339),
		Default: ModelRate{
			InputPer1KUSD:  0.002,
			OutputPer1KUSD: 0.008,
		},
	}
	body := mustMarshal(table)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-Price-Signature", "deadbeef")
		_, _ = w.Write(body)
	}))
	defer server.Close()

	_, _, _, err := FetchRemoteRates(context.Background(), RemoteConfig{
		URL:             server.URL,
		Timeout:         2 * time.Second,
		SignatureKey:    key,
		SignatureHeader: "X-Price-Signature",
	}, 24*time.Hour, BuiltinDefaultRate())
	if err == nil {
		t.Fatalf("expected signature verification error")
	}
}

func sign(payload []byte, key string) string {
	mac := hmac.New(sha256.New, []byte(key))
	_, _ = mac.Write(payload)
	return hex.EncodeToString(mac.Sum(nil))
}

func mustMarshal(v any) []byte {
	raw, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return raw
}

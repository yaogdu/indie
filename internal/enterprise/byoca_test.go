package enterprise

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestValidateBYOCAConfigRejectsLocalPrivateKeyPersistence(t *testing.T) {
	chainPath := filepath.Join(t.TempDir(), "chain.pem")
	if err := os.WriteFile(chainPath, buildTrustChainPEM(t), 0o600); err != nil {
		t.Fatalf("write chain: %v", err)
	}
	err := ValidateBYOCAConfig(BYOCAConfig{
		Enabled:               true,
		TrustChainPath:        chainPath,
		PrivateKeyMode:        BYOCAKeyModeKMS,
		KMSSignEndpoint:       "https://kms.local/sign",
		AllowLocalPrivateKeys: true,
	})
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "forbidden") {
		t.Fatalf("expected forbidden local key error, got %v", err)
	}
}

func TestEphemeralSignerSignAndTeardown(t *testing.T) {
	signer, err := NewEphemeralSigner()
	if err != nil {
		t.Fatalf("NewEphemeralSigner: %v", err)
	}
	csrPEM := mustCSR(t)
	certPEM, err := signer.SignCSR(context.Background(), csrPEM, 5*time.Minute)
	if err != nil {
		t.Fatalf("SignCSR: %v", err)
	}
	if !strings.Contains(string(certPEM), "BEGIN CERTIFICATE") {
		t.Fatalf("expected certificate pem output")
	}
	if err := signer.Close(); err != nil {
		t.Fatalf("close signer: %v", err)
	}
	if _, err := signer.SignCSR(context.Background(), csrPEM, 5*time.Minute); err == nil {
		t.Fatalf("expected sign failure after close")
	}
}

func mustCSR(t *testing.T) []byte {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	req := &x509.CertificateRequest{Subject: pkix.Name{CommonName: "example.internal"}, DNSNames: []string{"example.internal"}}
	csrDER, err := x509.CreateCertificateRequest(rand.Reader, req, key)
	if err != nil {
		t.Fatalf("create csr: %v", err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: csrDER})
}

func buildTrustChainPEM(t *testing.T) []byte {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate chain key: %v", err)
	}
	now := time.Now()
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "byoca-test-root"},
		NotBefore:             now.Add(-1 * time.Minute),
		NotAfter:              now.Add(24 * time.Hour),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
		IsCA:                  true,
		BasicConstraintsValid: true,
		MaxPathLen:            0,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("create chain cert: %v", err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
}

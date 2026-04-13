package enterprise

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

const (
	BYOCAKeyModeKMS       = "kms"
	BYOCAKeyModeHSM       = "hsm"
	BYOCAKeyModeEphemeral = "ephemeral"
)

type BYOCAConfig struct {
	Enabled               bool
	TrustChainPath        string
	PrivateKeyMode        string
	KMSSignEndpoint       string
	LocalPrivateKeyPath   string
	AllowLocalPrivateKeys bool
}

func ValidateBYOCAConfig(cfg BYOCAConfig) error {
	if !cfg.Enabled {
		return nil
	}
	if strings.TrimSpace(cfg.TrustChainPath) == "" {
		return errors.New("enterprise.byoca.trust_chain_path is required")
	}
	if _, err := LoadTrustChain(cfg.TrustChainPath); err != nil {
		return err
	}
	mode := strings.ToLower(strings.TrimSpace(cfg.PrivateKeyMode))
	switch mode {
	case BYOCAKeyModeKMS, BYOCAKeyModeHSM, BYOCAKeyModeEphemeral:
	default:
		return fmt.Errorf("enterprise.byoca.private_key_mode must be one of kms/hsm/ephemeral")
	}
	if cfg.AllowLocalPrivateKeys {
		return errors.New("enterprise byoca key-boundary violation: local recoverable private keys are forbidden")
	}
	if strings.TrimSpace(cfg.LocalPrivateKeyPath) != "" {
		return errors.New("enterprise byoca key-boundary violation: local_private_key_path is not allowed")
	}
	if (mode == BYOCAKeyModeKMS || mode == BYOCAKeyModeHSM) && strings.TrimSpace(cfg.KMSSignEndpoint) == "" {
		return errors.New("enterprise.byoca.kms_sign_endpoint is required for kms/hsm mode")
	}
	return nil
}

func LoadTrustChain(path string) ([]*x509.Certificate, error) {
	raw, err := os.ReadFile(strings.TrimSpace(path))
	if err != nil {
		return nil, fmt.Errorf("read byo-ca trust chain: %w", err)
	}
	certs := make([]*x509.Certificate, 0, 4)
	for len(raw) > 0 {
		block, rest := pem.Decode(raw)
		if block == nil {
			break
		}
		raw = rest
		if block.Type != "CERTIFICATE" {
			continue
		}
		cert, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			return nil, fmt.Errorf("parse byo-ca certificate: %w", err)
		}
		certs = append(certs, cert)
	}
	if len(certs) == 0 {
		return nil, errors.New("byo-ca trust chain has no certificates")
	}
	for i := 0; i < len(certs)-1; i++ {
		if err := certs[i].CheckSignatureFrom(certs[i+1]); err != nil {
			return nil, fmt.Errorf("invalid byo-ca chain order at index %d: %w", i, err)
		}
	}
	return certs, nil
}

type CertificateSigner interface {
	SignCSR(ctx context.Context, csrPEM []byte, ttl time.Duration) ([]byte, error)
	Close() error
}

type KMSSigner struct {
	endpoint string
	client   *http.Client
}

type kmsSignRequest struct {
	CSRPEM     string `json:"csr_pem"`
	TTLSeconds int64  `json:"ttl_seconds"`
}

type kmsSignResponse struct {
	CertPEM string `json:"cert_pem"`
}

func NewKMSSigner(endpoint string, client *http.Client) (*KMSSigner, error) {
	endpoint = strings.TrimSpace(endpoint)
	if endpoint == "" {
		return nil, errors.New("kms signer endpoint is required")
	}
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Second}
	}
	return &KMSSigner{endpoint: endpoint, client: client}, nil
}

func (s *KMSSigner) SignCSR(ctx context.Context, csrPEM []byte, ttl time.Duration) ([]byte, error) {
	if s == nil {
		return nil, errors.New("kms signer is nil")
	}
	if ttl <= 0 {
		ttl = 10 * time.Minute
	}
	reqBody, _ := json.Marshal(kmsSignRequest{CSRPEM: string(csrPEM), TTLSeconds: int64(ttl.Seconds())})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.endpoint, bytes.NewReader(reqBody))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
		return nil, fmt.Errorf("kms signer request failed: status=%d body=%s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var parsed kmsSignResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&parsed); err != nil {
		return nil, err
	}
	if strings.TrimSpace(parsed.CertPEM) == "" {
		return nil, errors.New("kms signer response missing cert_pem")
	}
	return []byte(parsed.CertPEM), nil
}

func (s *KMSSigner) Close() error {
	return nil
}

type EphemeralSigner struct {
	mu sync.Mutex

	caCert *x509.Certificate
	caKey  *ecdsa.PrivateKey
}

func NewEphemeralSigner() (*EphemeralSigner, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	tmpl := &x509.Certificate{
		SerialNumber:          serialNumber(),
		Subject:               pkix.Name{CommonName: "indie ephemeral signer"},
		NotBefore:             now.Add(-2 * time.Minute),
		NotAfter:              now.Add(24 * time.Hour),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
		IsCA:                  true,
		BasicConstraintsValid: true,
		MaxPathLen:            0,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return nil, err
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, err
	}
	return &EphemeralSigner{caCert: cert, caKey: key}, nil
}

func (s *EphemeralSigner) SignCSR(_ context.Context, csrPEM []byte, ttl time.Duration) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.caCert == nil || s.caKey == nil {
		return nil, errors.New("ephemeral signer closed")
	}
	if ttl <= 0 {
		ttl = 10 * time.Minute
	}
	block, _ := pem.Decode(csrPEM)
	if block == nil || block.Type != "CERTIFICATE REQUEST" {
		return nil, errors.New("invalid csr pem")
	}
	csr, err := x509.ParseCertificateRequest(block.Bytes)
	if err != nil {
		return nil, err
	}
	if err := csr.CheckSignature(); err != nil {
		return nil, err
	}
	now := time.Now()
	tmpl := &x509.Certificate{
		SerialNumber: serialNumber(),
		Subject:      csr.Subject,
		DNSNames:     csr.DNSNames,
		NotBefore:    now.Add(-1 * time.Minute),
		NotAfter:     now.Add(ttl),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, s.caCert, csr.PublicKey, s.caKey)
	if err != nil {
		return nil, err
	}
	leaf := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	ca := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: s.caCert.Raw})
	return append(leaf, ca...), nil
}

func (s *EphemeralSigner) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.caCert = nil
	s.caKey = nil
	return nil
}

func serialNumber() *big.Int {
	max := new(big.Int).Lsh(big.NewInt(1), 62)
	n, err := rand.Int(rand.Reader, max)
	if err != nil {
		return big.NewInt(time.Now().UnixNano())
	}
	return n
}

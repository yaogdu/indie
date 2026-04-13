package obfuscator

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type CAManager struct {
	mu sync.Mutex

	caCert   *x509.Certificate
	caKey    *ecdsa.PrivateKey
	certPath string
	keyPath  string
	leafTTL  time.Duration

	leafCache map[string]leafCert
}

type leafCert struct {
	cert      tls.Certificate
	expiresAt time.Time
}

func NewCAManager(certPath, keyPath string, leafTTL time.Duration) (*CAManager, error) {
	certPath = strings.TrimSpace(certPath)
	keyPath = strings.TrimSpace(keyPath)
	if certPath == "" || keyPath == "" {
		return nil, fmt.Errorf("ca cert/key path is required")
	}
	if leafTTL <= 0 {
		leafTTL = 10 * time.Minute
	}
	if err := os.MkdirAll(filepath.Dir(certPath), 0o755); err != nil {
		return nil, fmt.Errorf("create ca cert dir: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(keyPath), 0o755); err != nil {
		return nil, fmt.Errorf("create ca key dir: %w", err)
	}

	caCert, caKey, err := ensureLocalCA(certPath, keyPath)
	if err != nil {
		return nil, err
	}
	return &CAManager{
		caCert:    caCert,
		caKey:     caKey,
		certPath:  certPath,
		keyPath:   keyPath,
		leafTTL:   leafTTL,
		leafCache: make(map[string]leafCert, 256),
	}, nil
}

func (m *CAManager) CACertPath() string {
	return m.certPath
}

func (m *CAManager) CAKeyPath() string {
	return m.keyPath
}

func (m *CAManager) LeafTTL() time.Duration {
	return m.leafTTL
}

func (m *CAManager) LeafForHost(host string) (tls.Certificate, error) {
	host = canonicalHost(host)
	if host == "" {
		return tls.Certificate{}, fmt.Errorf("empty host")
	}

	now := time.Now()
	m.mu.Lock()
	defer m.mu.Unlock()
	if cached, ok := m.leafCache[host]; ok && now.Before(cached.expiresAt) {
		return cached.cert, nil
	}

	leaf, expiresAt, err := signLeafCertificate(m.caCert, m.caKey, host, now, m.leafTTL)
	if err != nil {
		return tls.Certificate{}, err
	}
	m.leafCache[host] = leafCert{
		cert:      leaf,
		expiresAt: expiresAt,
	}
	return leaf, nil
}

func ensureLocalCA(certPath, keyPath string) (*x509.Certificate, *ecdsa.PrivateKey, error) {
	certPEM, certErr := os.ReadFile(certPath)
	keyPEM, keyErr := os.ReadFile(keyPath)
	if certErr == nil && keyErr == nil {
		cert, key, err := parseCAPEM(certPEM, keyPEM)
		if err == nil {
			return cert, key, nil
		}
		return nil, nil, fmt.Errorf("parse existing ca material: %w", err)
	}
	if certErr == nil && errors.Is(keyErr, os.ErrNotExist) {
		return nil, nil, fmt.Errorf("ca key file missing while cert exists: %s", keyPath)
	}
	if keyErr == nil && errors.Is(certErr, os.ErrNotExist) {
		return nil, nil, fmt.Errorf("ca cert file missing while key exists: %s", certPath)
	}
	if certErr != nil && !errors.Is(certErr, os.ErrNotExist) {
		return nil, nil, fmt.Errorf("read ca cert: %w", certErr)
	}
	if keyErr != nil && !errors.Is(keyErr, os.ErrNotExist) {
		return nil, nil, fmt.Errorf("read ca key: %w", keyErr)
	}

	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, fmt.Errorf("generate ca key: %w", err)
	}
	now := time.Now()
	template := &x509.Certificate{
		SerialNumber:          mustSerial(),
		Subject:               pkix.Name{CommonName: "indie local root CA"},
		NotBefore:             now.Add(-5 * time.Minute),
		NotAfter:              now.Add(10 * 365 * 24 * time.Hour),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign | x509.KeyUsageDigitalSignature,
		IsCA:                  true,
		BasicConstraintsValid: true,
		MaxPathLen:            1,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &priv.PublicKey, priv)
	if err != nil {
		return nil, nil, fmt.Errorf("create ca cert: %w", err)
	}
	certPEM = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyDER, err := x509.MarshalECPrivateKey(priv)
	if err != nil {
		return nil, nil, fmt.Errorf("marshal ca key: %w", err)
	}
	keyPEM = pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})

	if err := writeFileAtomic(certPath, certPEM, 0o600); err != nil {
		return nil, nil, fmt.Errorf("write ca cert: %w", err)
	}
	if err := writeFileAtomic(keyPath, keyPEM, 0o600); err != nil {
		return nil, nil, fmt.Errorf("write ca key: %w", err)
	}

	cert, key, err := parseCAPEM(certPEM, keyPEM)
	if err != nil {
		return nil, nil, err
	}
	return cert, key, nil
}

func parseCAPEM(certPEM, keyPEM []byte) (*x509.Certificate, *ecdsa.PrivateKey, error) {
	certBlock, _ := pem.Decode(certPEM)
	if certBlock == nil || certBlock.Type != "CERTIFICATE" {
		return nil, nil, fmt.Errorf("invalid ca certificate pem")
	}
	cert, err := x509.ParseCertificate(certBlock.Bytes)
	if err != nil {
		return nil, nil, fmt.Errorf("parse ca certificate: %w", err)
	}

	keyBlock, _ := pem.Decode(keyPEM)
	if keyBlock == nil {
		return nil, nil, fmt.Errorf("invalid ca key pem")
	}
	key, err := x509.ParseECPrivateKey(keyBlock.Bytes)
	if err != nil {
		return nil, nil, fmt.Errorf("parse ca key: %w", err)
	}
	return cert, key, nil
}

func signLeafCertificate(
	caCert *x509.Certificate,
	caKey *ecdsa.PrivateKey,
	host string,
	now time.Time,
	ttl time.Duration,
) (tls.Certificate, time.Time, error) {
	leafKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, time.Time{}, fmt.Errorf("generate leaf key: %w", err)
	}
	notAfter := now.Add(ttl)
	template := &x509.Certificate{
		SerialNumber: mustSerial(),
		Subject:      pkix.Name{CommonName: host},
		DNSNames:     []string{host},
		NotBefore:    now.Add(-2 * time.Minute),
		NotAfter:     notAfter,
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, caCert, &leafKey.PublicKey, caKey)
	if err != nil {
		return tls.Certificate{}, time.Time{}, fmt.Errorf("create leaf certificate: %w", err)
	}
	leafPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	caPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: caCert.Raw})
	keyDER, err := x509.MarshalECPrivateKey(leafKey)
	if err != nil {
		return tls.Certificate{}, time.Time{}, fmt.Errorf("marshal leaf key: %w", err)
	}
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})

	cert, err := tls.X509KeyPair(append(leafPEM, caPEM...), keyPEM)
	if err != nil {
		return tls.Certificate{}, time.Time{}, fmt.Errorf("build tls key pair: %w", err)
	}
	return cert, notAfter, nil
}

func mustSerial() *big.Int {
	limit := new(big.Int).Lsh(big.NewInt(1), 62)
	n, err := rand.Int(rand.Reader, limit)
	if err != nil {
		return big.NewInt(time.Now().UnixNano())
	}
	return n
}

func canonicalHost(host string) string {
	host = strings.TrimSpace(strings.ToLower(host))
	host = strings.Trim(host, ".")
	return host
}

func writeFileAtomic(path string, body []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".indie-ca-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		_ = tmp.Close()
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if err := tmp.Chmod(perm); err != nil {
		return err
	}
	if _, err := tmp.Write(body); err != nil {
		return err
	}
	if err := tmp.Sync(); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

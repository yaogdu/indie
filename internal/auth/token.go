package auth

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
)

func GenerateToken(numBytes int) (string, error) {
	if numBytes <= 0 {
		numBytes = 32
	}
	buf := make([]byte, numBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate random token bytes: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

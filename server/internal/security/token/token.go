package token

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
)

// Generate returns sizeBytes of cryptographically secure random material as a
// hexadecimal token for organization invitations.
func Generate(sizeBytes int) (string, error) {
	if sizeBytes <= 0 {
		return "", fmt.Errorf("token size must be positive")
	}

	value := make([]byte, sizeBytes)
	if _, err := rand.Read(value); err != nil {
		return "", fmt.Errorf("generate token: %w", err)
	}

	return hex.EncodeToString(value), nil
}

// Hash returns the SHA-256 hex digest used for persisted lookup values. A fast
// hash is appropriate for high-entropy generated tokens and one-time codes.
func Hash(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

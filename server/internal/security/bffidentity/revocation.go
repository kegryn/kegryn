package bffidentity

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
)

const (
	revocationAudience = "kegryn-session-revocation"
	revocationLifetime = 30 * time.Second
	revocationClockSkew = 30 * time.Second
)

type RevocationClaims struct {
	Issuer    string `json:"iss"`
	Audience  string `json:"aud"`
	SessionID string `json:"sid"`
	IssuedAt  int64  `json:"iat"`
	ExpiresAt int64  `json:"exp"`
	TokenID   string `json:"jti"`
}

type RevocationVerifier struct {
	issuer string
	keys   map[string]ed25519.PublicKey
	now    func() time.Time
}

func NewRevocationVerifier(issuer, encodedKeys string) (*RevocationVerifier, error) {
	issuer = strings.TrimRight(strings.TrimSpace(issuer), "/")
	if issuer == "" {
		return nil, fmt.Errorf("%w: issuer is required", ErrInvalidAssertion)
	}

	keys := make(map[string]ed25519.PublicKey)
	for _, entry := range strings.Split(encodedKeys, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}

		keyID, encodedKey, ok := strings.Cut(entry, "=")
		if !ok || strings.TrimSpace(keyID) == "" {
			return nil, fmt.Errorf("%w: malformed public key entry", ErrInvalidAssertion)
		}

		decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(encodedKey))
		if err != nil {
			decoded, err = base64.RawStdEncoding.DecodeString(strings.TrimSpace(encodedKey))
		}
		if err != nil || len(decoded) != ed25519.PublicKeySize {
			return nil, fmt.Errorf("%w: invalid Ed25519 public key for kid %q", ErrInvalidAssertion, keyID)
		}

		keyID = strings.TrimSpace(keyID)
		if _, exists := keys[keyID]; exists {
			return nil, fmt.Errorf("%w: duplicate key ID %q", ErrInvalidAssertion, keyID)
		}
		keys[keyID] = ed25519.PublicKey(decoded)
	}
	if len(keys) == 0 {
		return nil, fmt.Errorf("%w: at least one public key is required", ErrInvalidAssertion)
	}

	return &RevocationVerifier{
		issuer: issuer,
		keys:   keys,
		now:    time.Now,
	}, nil
}

func (v *RevocationVerifier) Verify(token string) (RevocationClaims, error) {
	if v == nil || token == "" || len(token) > maxTokenSize {
		return RevocationClaims{}, ErrInvalidAssertion
	}

	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return RevocationClaims{}, ErrInvalidAssertion
	}

	headerBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return RevocationClaims{}, ErrInvalidAssertion
	}
	var header jwtHeader
	if err := decodeStrict(headerBytes, &header); err != nil {
		return RevocationClaims{}, ErrInvalidAssertion
	}
	if header.Algorithm != "EdDSA" || header.Type != "JWT" || header.KeyID == "" {
		return RevocationClaims{}, ErrInvalidAssertion
	}

	publicKey, ok := v.keys[header.KeyID]
	if !ok {
		return RevocationClaims{}, ErrInvalidAssertion
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || len(signature) != ed25519.SignatureSize {
		return RevocationClaims{}, ErrInvalidAssertion
	}
	if !ed25519.Verify(publicKey, []byte(parts[0]+"."+parts[1]), signature) {
		return RevocationClaims{}, ErrInvalidAssertion
	}

	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return RevocationClaims{}, ErrInvalidAssertion
	}
	var claims RevocationClaims
	if err := decodeStrict(payload, &claims); err != nil {
		return RevocationClaims{}, ErrInvalidAssertion
	}

	now := v.now()
	issuedAt := time.Unix(claims.IssuedAt, 0)
	expiresAt := time.Unix(claims.ExpiresAt, 0)
	if claims.Issuer != v.issuer ||
		claims.Audience != revocationAudience ||
		strings.TrimSpace(claims.SessionID) == "" ||
		strings.TrimSpace(claims.TokenID) == "" ||
		claims.IssuedAt <= 0 ||
		claims.ExpiresAt <= claims.IssuedAt ||
		expiresAt.Sub(issuedAt) > revocationLifetime ||
		issuedAt.After(now.Add(revocationClockSkew)) ||
		!expiresAt.After(now) {
		return RevocationClaims{}, ErrInvalidAssertion
	}

	return claims, nil
}

var _ = errors.Is
var _ = io.EOF
var _ = json.Valid

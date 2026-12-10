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

var ErrInvalidAssertion = errors.New("invalid BFF identity assertion")

const (
	expectedAudience = "kegryn-api"
	maxAssertionAge  = 10 * time.Second
	clockSkew        = 30 * time.Second
	maxTokenSize     = 8192
)

type Claims struct {
	Issuer    string `json:"iss"`
	Audience  string `json:"aud"`
	Subject   string `json:"sub"`
	SessionID string `json:"sid"`
	Email     string `json:"email"`
	Name      string `json:"name"`
	IssuedAt  int64  `json:"iat"`
	ExpiresAt int64  `json:"exp"`
	TokenID   string `json:"jti"`
}

type Verifier struct {
	issuer string
	keys   map[string]ed25519.PublicKey
	now    func() time.Time
}

type jwtHeader struct {
	Algorithm string `json:"alg"`
	Type      string `json:"typ"`
	KeyID     string `json:"kid"`
}

func NewVerifier(issuer, encodedKeys string) (*Verifier, error) {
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

	return &Verifier{
		issuer: issuer,
		keys:   keys,
		now:    time.Now,
	}, nil
}

func (v *Verifier) Verify(token string) (Claims, error) {
	if v == nil || token == "" || len(token) > maxTokenSize {
		return Claims{}, ErrInvalidAssertion
	}

	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return Claims{}, ErrInvalidAssertion
	}

	headerBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return Claims{}, ErrInvalidAssertion
	}
	var header jwtHeader
	if err := decodeStrictHeader(headerBytes, &header); err != nil {
		return Claims{}, ErrInvalidAssertion
	}
	if header.Algorithm != "EdDSA" || header.Type != "JWT" || header.KeyID == "" {
		return Claims{}, ErrInvalidAssertion
	}

	publicKey, ok := v.keys[header.KeyID]
	if !ok {
		return Claims{}, ErrInvalidAssertion
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || len(signature) != ed25519.SignatureSize {
		return Claims{}, ErrInvalidAssertion
	}
	signingInput := parts[0] + "." + parts[1]
	if !ed25519.Verify(publicKey, []byte(signingInput), signature) {
		return Claims{}, ErrInvalidAssertion
	}

	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return Claims{}, ErrInvalidAssertion
	}
	var claims Claims
	if err := decodeStrictClaims(payload, &claims); err != nil {
		return Claims{}, ErrInvalidAssertion
	}

	now := v.now()
	issuedAt := time.Unix(claims.IssuedAt, 0)
	expiresAt := time.Unix(claims.ExpiresAt, 0)
	if claims.Issuer != v.issuer ||
		claims.Audience != expectedAudience ||
		strings.TrimSpace(claims.Subject) == "" ||
		strings.TrimSpace(claims.SessionID) == "" ||
		strings.TrimSpace(claims.TokenID) == "" ||
		strings.TrimSpace(claims.Email) == "" ||
		claims.IssuedAt <= 0 ||
		claims.ExpiresAt <= claims.IssuedAt ||
		expiresAt.Sub(issuedAt) > maxAssertionAge ||
		issuedAt.After(now.Add(clockSkew)) ||
		!expiresAt.After(now) {
		return Claims{}, ErrInvalidAssertion
	}

	return claims, nil
}

func decodeStrictHeader(data []byte, destination *jwtHeader) error {
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		return err
	}
	var trailing json.RawMessage
	if err := decoder.Decode(&trailing); err != io.EOF {
		return ErrInvalidAssertion
	}
	return nil
}

func decodeStrictClaims(data []byte, destination *Claims) error {
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		return err
	}
	var trailing json.RawMessage
	if err := decoder.Decode(&trailing); err != io.EOF {
		return ErrInvalidAssertion
	}
	return nil
}

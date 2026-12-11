package bffidentity

import (
	"crypto/ed25519"
	"crypto/mldsa"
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
	issuer        string
	keys          map[string]ed25519.PublicKey
	mlKeys        map[string]*mldsa.PublicKey
	requireHybrid bool
	now           func() time.Time
}

type HybridConfig struct {
	PublicKeys string
	Require    bool
}

type jwtHeader struct {
	Algorithm string `json:"alg"`
	Type      string `json:"typ"`
	KeyID     string `json:"kid"`
}

func NewVerifier(issuer, encodedKeys string, hybrid HybridConfig) (*Verifier, error) {
	issuer = strings.TrimRight(strings.TrimSpace(issuer), "/")
	if issuer == "" {
		return nil, fmt.Errorf("%w: issuer is required", ErrInvalidAssertion)
	}

	keys, err := parsePublicKeys(encodedKeys, func(encoded []byte) (ed25519.PublicKey, error) {
		if len(encoded) != ed25519.PublicKeySize {
			return nil, ErrInvalidAssertion
		}
		return ed25519.PublicKey(encoded), nil
	})
	if err != nil {
		return nil, fmt.Errorf("Ed25519 public keys: %w", err)
	}
	if len(keys) == 0 {
		return nil, fmt.Errorf("%w: at least one public key is required", ErrInvalidAssertion)
	}

	mlKeys, err := parsePublicKeys(hybrid.PublicKeys, parseMLDSA65Key)
	if err != nil {
		return nil, fmt.Errorf("ML-DSA-65 public keys: %w", err)
	}
	for kid := range mlKeys {
		if _, exists := keys[kid]; !exists {
			return nil, fmt.Errorf("%w: ML-DSA-65 key %q has no Ed25519 partner", ErrInvalidAssertion, kid)
		}
	}
	if hybrid.Require && len(mlKeys) == 0 {
		return nil, fmt.Errorf("%w: hybrid mode requires a key pair", ErrInvalidAssertion)
	}

	return &Verifier{
		mlKeys:        mlKeys,
		requireHybrid: hybrid.Require,
		issuer:        issuer,
		keys:          keys,
		now:           time.Now,
	}, nil
}

func (v *Verifier) Verify(token string) (Claims, error) {
	if v == nil || token == "" || len(token) > maxTokenSize {
		return Claims{}, ErrInvalidAssertion
	}

	var encodedPayload string
	var err error
	if envelope, ok := strings.CutPrefix(token, hybridPrefix); ok {
		encodedPayload, err = v.verifyHybrid(envelope)
	} else if !v.requireHybrid {
		encodedPayload, err = v.verifyLegacy(token)
	} else {
		return Claims{}, ErrInvalidAssertion
	}
	if err != nil {
		return Claims{}, ErrInvalidAssertion
	}

	payload, err := base64.RawURLEncoding.DecodeString(encodedPayload)
	if err != nil {
		return Claims{}, ErrInvalidAssertion
	}
	var claims Claims
	if err := decodeStrict(payload, &claims); err != nil {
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

// IsAssertion classifies a bearer credential before verification.
func IsAssertion(token string) bool {
	return strings.HasPrefix(token, hybridPrefix) || strings.Count(token, ".") == 2
}

func (v *Verifier) verifyLegacy(token string) (string, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return "", ErrInvalidAssertion
	}

	headerBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return "", ErrInvalidAssertion
	}
	var header jwtHeader
	if err := decodeStrict(headerBytes, &header); err != nil {
		return "", ErrInvalidAssertion
	}
	if header.Algorithm != "EdDSA" || header.Type != "JWT" || header.KeyID == "" {
		return "", ErrInvalidAssertion
	}

	publicKey, ok := v.keys[header.KeyID]
	if !ok {
		return "", ErrInvalidAssertion
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || len(signature) != ed25519.SignatureSize {
		return "", ErrInvalidAssertion
	}
	signingInput := parts[0] + "." + parts[1]
	if !ed25519.Verify(publicKey, []byte(signingInput), signature) {
		return "", ErrInvalidAssertion
	}

	return parts[1], nil
}

func parsePublicKeys[T any](entries string, parse func([]byte) (T, error)) (map[string]T, error) {
	keys := make(map[string]T)
	for entry := range strings.SplitSeq(entries, ",") {
		if strings.TrimSpace(entry) == "" {
			continue
		}

		kid, encoded, ok := strings.Cut(entry, "=")
		kid = strings.TrimSpace(kid)
		if !ok || kid == "" {
			return nil, fmt.Errorf("%w: malformed public key entry", ErrInvalidAssertion)
		}
		if _, exists := keys[kid]; exists {
			return nil, fmt.Errorf("%w: duplicate key ID %q", ErrInvalidAssertion, kid)
		}

		encoded = strings.TrimSpace(encoded)
		decoded, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil {
			decoded, err = base64.RawStdEncoding.DecodeString(encoded)
		}
		if err != nil {
			return nil, fmt.Errorf("%w: invalid base64 for kid %q", ErrInvalidAssertion, kid)
		}
		key, err := parse(decoded)
		if err != nil {
			return nil, fmt.Errorf("%w: invalid public key for kid %q", ErrInvalidAssertion, kid)
		}
		keys[kid] = key
	}
	return keys, nil
}

func decodeStrict(data []byte, destination any) error {
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		return err
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return ErrInvalidAssertion
	}
	return nil
}

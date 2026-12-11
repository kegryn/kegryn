package bffidentity

import (
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestVerifierRejectsOtherSigningKeys(t *testing.T) {
	legacyKey, _, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	otherKey, err := mldsa.GenerateKey(mldsa.MLDSA44())
	if err != nil {
		t.Fatal(err)
	}
	otherDER, err := x509.MarshalPKIXPublicKey(otherKey.Public())
	if err != nil {
		t.Fatal(err)
	}

	for name, key := range map[string][]byte{"legacy Ed25519": legacyKey, "ML-DSA-44": otherDER} {
		t.Run(name, func(t *testing.T) {
			encoded := "console=" + base64.StdEncoding.EncodeToString(key)
			if _, err := NewVerifier("https://console.kegryn.com", encoded); err == nil {
				t.Fatal("verifier accepted an unsupported signing key")
			}
		})
	}
}

func TestVerifierVerify(t *testing.T) {
	privateKey, err := mldsa.GenerateKey(mldsa.MLDSA65())
	if err != nil {
		t.Fatal(err)
	}

	publicKey, err := x509.MarshalPKIXPublicKey(privateKey.Public())
	if err != nil {
		t.Fatal(err)
	}

	now := time.Unix(1_800_000_000, 0)
	verifier, err := NewVerifier(
		"https://console.kegryn.com",
		"console-2026="+base64.StdEncoding.EncodeToString(publicKey),
	)
	if err != nil {
		t.Fatal(err)
	}
	verifier.now = func() time.Time { return now }

	claims := Claims{
		Issuer:    "https://console.kegryn.com",
		Audience:  expectedAudience,
		Subject:   "better-auth-user-123",
		SessionID: "better-auth-session-456",
		Email:     "person@example.com",
		Name:      "Example User",
		IssuedAt:  now.Unix(),
		ExpiresAt: now.Add(10 * time.Second).Unix(),
		TokenID:   "assertion-789",
	}

	got, err := verifier.Verify(signTestAssertion(t, privateKey, claims))
	if err != nil {
		t.Fatalf("Verify() error = %v", err)
	}
	if got.Subject != claims.Subject || got.SessionID != claims.SessionID || got.Email != claims.Email {
		t.Fatalf("Verify() claims = %#v", got)
	}
}

func TestVerifierRejectsInvalidAssertions(t *testing.T) {
	privateKey, err := mldsa.GenerateKey(mldsa.MLDSA65())
	if err != nil {
		t.Fatal(err)
	}

	publicKey, err := x509.MarshalPKIXPublicKey(privateKey.Public())
	if err != nil {
		t.Fatal(err)
	}

	now := time.Unix(1_800_000_000, 0)
	verifier, err := NewVerifier(
		"https://console.kegryn.com",
		"console-2026="+base64.StdEncoding.EncodeToString(publicKey),
	)
	if err != nil {
		t.Fatal(err)
	}
	verifier.now = func() time.Time { return now }

	validClaims := Claims{
		Issuer:    "https://console.kegryn.com",
		Audience:  expectedAudience,
		Subject:   "better-auth-user-123",
		SessionID: "better-auth-session-456",
		Email:     "person@example.com",
		IssuedAt:  now.Unix(),
		ExpiresAt: now.Add(10 * time.Second).Unix(),
		TokenID:   "assertion-789",
	}

	tests := []struct {
		name   string
		mutate func(*Claims)
	}{
		{name: "wrong issuer", mutate: func(c *Claims) { c.Issuer = "https://attacker.example" }},
		{name: "wrong audience", mutate: func(c *Claims) { c.Audience = "another-api" }},
		{name: "missing session", mutate: func(c *Claims) { c.SessionID = "" }},
		{name: "missing email", mutate: func(c *Claims) { c.Email = "" }},
		{name: "expired", mutate: func(c *Claims) { c.ExpiresAt = now.Add(-time.Second).Unix() }},
		{name: "excessive lifetime", mutate: func(c *Claims) { c.ExpiresAt = now.Add(11 * time.Second).Unix() }},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			claims := validClaims
			test.mutate(&claims)
			if _, err := verifier.Verify(signTestAssertion(t, privateKey, claims)); err == nil {
				t.Fatal("Verify() succeeded for invalid claims")
			}
		})
	}

	validToken := signTestAssertion(t, privateKey, validClaims)
	parts := strings.Split(validToken, ".")
	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		t.Fatal(err)
	}
	signature[0] ^= 1
	parts[2] = base64.RawURLEncoding.EncodeToString(signature)
	if _, err := verifier.Verify(strings.Join(parts, ".")); err == nil {
		t.Fatal("Verify() succeeded for an invalid signature")
	}
}

func signTestAssertion(t *testing.T, privateKey *mldsa.PrivateKey, claims Claims) string {
	t.Helper()

	header, err := json.Marshal(jwtHeader{Algorithm: "ML-DSA-65", Type: "JWT", KeyID: "console-2026"})
	if err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(claims)
	if err != nil {
		t.Fatal(err)
	}

	encodedHeader := base64.RawURLEncoding.EncodeToString(header)
	encodedPayload := base64.RawURLEncoding.EncodeToString(payload)
	signingInput := encodedHeader + "." + encodedPayload
	signature, err := privateKey.Sign(nil, []byte(signingInput), nil)
	if err != nil {
		t.Fatal(err)
	}
	return signingInput + "." + base64.RawURLEncoding.EncodeToString(signature)
}

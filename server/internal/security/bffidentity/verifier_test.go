package bffidentity

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestVerifierVerify(t *testing.T) {
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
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
		Issuer:        "https://console.kegryn.com",
		Audience:      expectedAudience,
		Subject:       "better-auth-user-123",
		SessionID:     "better-auth-session-456",
		Email:         "person@example.com",
		EmailVerified: true,
		Name:          "Example User",
		IssuedAt:      now.Unix(),
		ExpiresAt:     now.Add(10 * time.Second).Unix(),
		TokenID:       "assertion-789",
	}

	token := signTestAssertion(t, privateKey, claims)
	got, err := verifier.Verify(token)
	if err != nil {
		t.Fatalf("Verify() error = %v", err)
	}
	if got.Subject != claims.Subject || got.SessionID != claims.SessionID || got.Email != claims.Email {
		t.Fatalf("Verify() claims = %#v", got)
	}
}

func TestVerifierRejectsInvalidAssertions(t *testing.T) {
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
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
		Issuer:        "https://console.kegryn.com",
		Audience:      expectedAudience,
		Subject:       "better-auth-user-123",
		SessionID:     "better-auth-session-456",
		Email:         "person@example.com",
		EmailVerified: true,
		IssuedAt:      now.Unix(),
		ExpiresAt:     now.Add(10 * time.Second).Unix(),
		TokenID:       "assertion-789",
	}

	tests := []struct {
		name   string
		mutate func(*Claims)
	}{
		{
			name: "wrong issuer",
			mutate: func(claims *Claims) {
				claims.Issuer = "https://attacker.example"
			},
		},
		{
			name: "wrong audience",
			mutate: func(claims *Claims) {
				claims.Audience = "another-api"
			},
		},
		{
			name: "unverified email",
			mutate: func(claims *Claims) {
				claims.EmailVerified = false
			},
		},
		{
			name: "missing session",
			mutate: func(claims *Claims) {
				claims.SessionID = ""
			},
		},
		{
			name: "expired",
			mutate: func(claims *Claims) {
				claims.ExpiresAt = now.Add(-time.Second).Unix()
			},
		},
		{
			name: "excessive lifetime",
			mutate: func(claims *Claims) {
				claims.ExpiresAt = now.Add(11 * time.Second).Unix()
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			claims := validClaims
			test.mutate(&claims)
			token := signTestAssertion(t, privateKey, claims)
			if _, err := verifier.Verify(token); err == nil {
				t.Fatal("Verify() succeeded for invalid claims")
			}
		})
	}

	validToken := signTestAssertion(t, privateKey, validClaims)
	parts := strings.Split(validToken, ".")
	parts[2] = base64.RawURLEncoding.EncodeToString([]byte("invalid signature"))
	if _, err := verifier.Verify(strings.Join(parts, ".")); err == nil {
		t.Fatal("Verify() succeeded for an invalid signature")
	}
}

func signTestAssertion(t *testing.T, privateKey ed25519.PrivateKey, claims Claims) string {
	t.Helper()

	header, err := json.Marshal(jwtHeader{
		Algorithm: "EdDSA",
		Type:      "JWT",
		KeyID:     "console-2026",
	})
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
	signature := ed25519.Sign(privateKey, []byte(signingInput))

	return signingInput + "." + base64.RawURLEncoding.EncodeToString(signature)
}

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

func TestRevocationVerifierVerify(t *testing.T) {
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	now := time.Unix(1_800_000_000, 0)
	verifier, err := NewRevocationVerifier(
		"https://console.kegryn.com",
		"console-2026="+base64.StdEncoding.EncodeToString(publicKey),
	)
	if err != nil {
		t.Fatal(err)
	}
	verifier.now = func() time.Time { return now }

	claims := RevocationClaims{
		Issuer:    "https://console.kegryn.com",
		Audience:  revocationAudience,
		SessionID: "better-auth-session-456",
		IssuedAt:  now.Unix(),
		ExpiresAt: now.Add(revocationLifetime).Unix(),
		TokenID:   "revocation-789",
	}

	token := signTestRevocation(t, privateKey, claims)
	got, err := verifier.Verify(token)
	if err != nil {
		t.Fatalf("Verify() error = %v", err)
	}
	if got.SessionID != claims.SessionID || got.Issuer != claims.Issuer {
		t.Fatalf("Verify() claims = %#v", got)
	}
}

func TestRevocationVerifierRejectsInvalidAssertions(t *testing.T) {
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	now := time.Unix(1_800_000_000, 0)
	verifier, err := NewRevocationVerifier(
		"https://console.kegryn.com",
		"console-2026="+base64.StdEncoding.EncodeToString(publicKey),
	)
	if err != nil {
		t.Fatal(err)
	}
	verifier.now = func() time.Time { return now }

	validClaims := RevocationClaims{
		Issuer:    "https://console.kegryn.com",
		Audience:  revocationAudience,
		SessionID: "better-auth-session-456",
		IssuedAt:  now.Unix(),
		ExpiresAt: now.Add(revocationLifetime).Unix(),
		TokenID:   "revocation-789",
	}

	tests := []struct {
		name   string
		mutate func(*RevocationClaims)
	}{
		{
			name: "wrong issuer",
			mutate: func(claims *RevocationClaims) {
				claims.Issuer = "https://attacker.example"
			},
		},
		{
			name: "wrong audience",
			mutate: func(claims *RevocationClaims) {
				claims.Audience = "kegryn-api"
			},
		},
		{
			name: "missing session",
			mutate: func(claims *RevocationClaims) {
				claims.SessionID = ""
			},
		},
		{
			name: "expired",
			mutate: func(claims *RevocationClaims) {
				claims.ExpiresAt = now.Add(-time.Second).Unix()
			},
		},
		{
			name: "excessive lifetime",
			mutate: func(claims *RevocationClaims) {
				claims.ExpiresAt = now.Add(revocationLifetime + time.Second).Unix()
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			claims := validClaims
			test.mutate(&claims)
			token := signTestRevocation(t, privateKey, claims)
			if _, err := verifier.Verify(token); err == nil {
				t.Fatal("Verify() succeeded for invalid claims")
			}
		})
	}

	validToken := signTestRevocation(t, privateKey, validClaims)
	parts := strings.Split(validToken, ".")
	parts[2] = base64.RawURLEncoding.EncodeToString([]byte("invalid signature"))
	if _, err := verifier.Verify(strings.Join(parts, ".")); err == nil {
		t.Fatal("Verify() succeeded for an invalid signature")
	}
}

func signTestRevocation(t *testing.T, privateKey ed25519.PrivateKey, claims RevocationClaims) string {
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

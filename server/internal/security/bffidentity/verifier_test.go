package bffidentity

import (
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"testing"
	"time"
)

const testKeyID = "console-2026"
const testIssuer = "https://console.kegryn.com"

type testKeyPair struct {
	edPrivate ed25519.PrivateKey
	mlPrivate *mldsa.PrivateKey
	edConfig  string
	mlConfig  string
}

func newTestKeyPair(t *testing.T) testKeyPair {
	t.Helper()
	edPublic, edPrivate, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	mlPrivate, err := mldsa.GenerateKey(mldsa.MLDSA65())
	if err != nil {
		t.Fatal(err)
	}
	mlPublic, err := x509.MarshalPKIXPublicKey(mlPrivate.Public())
	if err != nil {
		t.Fatal(err)
	}
	return testKeyPair{
		edPrivate: edPrivate,
		mlPrivate: mlPrivate,
		edConfig:  testKeyID + "=" + base64.StdEncoding.EncodeToString(edPublic),
		mlConfig:  testKeyID + "=" + base64.StdEncoding.EncodeToString(mlPublic),
	}
}

func (keys testKeyPair) verifier(t *testing.T, now time.Time) *Verifier {
	t.Helper()
	v, err := NewVerifier(testIssuer, keys.edConfig, keys.mlConfig)
	if err != nil {
		t.Fatal(err)
	}
	v.now = func() time.Time { return now }
	return v
}

func encodeTestJSON(t *testing.T, value any) string {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return base64.RawURLEncoding.EncodeToString(data)
}

func (keys testKeyPair) signAssertion(t *testing.T, claims Claims) generalJWS {
	t.Helper()
	payload := encodeTestJSON(t, claims)
	edHeader := encodeTestJSON(t, jwtHeader{Algorithm: "Ed25519", Type: hybridType, KeyID: testKeyID})
	mlHeader := encodeTestJSON(t, jwtHeader{Algorithm: "ML-DSA-65", Type: hybridType, KeyID: testKeyID})
	mlSignature, err := keys.mlPrivate.Sign(nil, []byte(mlHeader+"."+payload), nil)
	if err != nil {
		t.Fatal(err)
	}
	edSignature := ed25519.Sign(keys.edPrivate, []byte(edHeader+"."+payload))
	return generalJWS{Payload: payload, Signatures: []jwsSignature{
		{Protected: edHeader, Signature: base64.RawURLEncoding.EncodeToString(edSignature)},
		{Protected: mlHeader, Signature: base64.RawURLEncoding.EncodeToString(mlSignature)},
	}}
}

func testClaims(now time.Time) Claims {
	return Claims{
		Issuer: testIssuer, Audience: expectedAudience,
		Subject: "user", SessionID: "session", Email: "person@example.test", TokenID: "token",
		IssuedAt: now.Unix(), ExpiresAt: now.Add(10 * time.Second).Unix(),
	}
}

func TestVerifierRejectsInvalidClaims(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	keys := newTestKeyPair(t)
	v := keys.verifier(t, now)
	tests := []struct {
		name   string
		mutate func(*Claims)
	}{
		{name: "wrong issuer", mutate: func(c *Claims) { c.Issuer = "https://other.example" }},
		{name: "wrong audience", mutate: func(c *Claims) { c.Audience = "another-api" }},
		{name: "missing session", mutate: func(c *Claims) { c.SessionID = "" }},
		{name: "missing email", mutate: func(c *Claims) { c.Email = "" }},
		{name: "expired", mutate: func(c *Claims) { c.ExpiresAt = now.Add(-time.Second).Unix() }},
		{name: "excessive lifetime", mutate: func(c *Claims) { c.ExpiresAt = now.Add(11 * time.Second).Unix() }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			claims := testClaims(now)
			test.mutate(&claims)
			token := hybridPrefix + encodeTestJSON(t, keys.signAssertion(t, claims))
			if _, err := v.Verify(token); err == nil {
				t.Fatal("Verify succeeded for invalid claims")
			}
		})
	}
}

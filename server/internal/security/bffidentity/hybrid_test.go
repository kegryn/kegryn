package bffidentity

import (
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"testing"
	"time"
)

func TestHybridVerifier(t *testing.T) {
	edPublic, edPrivate, err := ed25519.GenerateKey(rand.Reader)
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
	const kid = "console-2026"
	const issuer = "https://console.kegryn.com"
	now := time.Unix(1_800_000_000, 0)
	claims := Claims{
		Issuer: issuer, Audience: expectedAudience,
		Subject: "user", SessionID: "session", Email: "person@example.test", TokenID: "token",
		IssuedAt: now.Unix(), ExpiresAt: now.Add(10 * time.Second).Unix(),
	}
	edKeys := kid + "=" + base64.StdEncoding.EncodeToString(edPublic)
	cfg := HybridConfig{PublicKeys: kid + "=" + base64.StdEncoding.EncodeToString(mlPublic), Require: true}
	v, err := NewVerifier(issuer, edKeys, cfg)
	if err != nil {
		t.Fatal(err)
	}
	v.now = func() time.Time { return now }

	encode := func(value any) string {
		t.Helper()
		data, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		return base64.RawURLEncoding.EncodeToString(data)
	}
	payload := encode(claims)
	edHeader := encode(jwtHeader{Algorithm: "Ed25519", Type: hybridType, KeyID: kid})
	mlHeader := encode(jwtHeader{Algorithm: "ML-DSA-65", Type: hybridType, KeyID: kid})
	mlSignature, err := mlPrivate.Sign(nil, []byte(mlHeader+"."+payload), nil)
	if err != nil {
		t.Fatal(err)
	}
	edEntry := jwsSignature{
		Protected: edHeader,
		Signature: base64.RawURLEncoding.EncodeToString(ed25519.Sign(edPrivate, []byte(edHeader+"."+payload))),
	}
	mlEntry := jwsSignature{Protected: mlHeader, Signature: base64.RawURLEncoding.EncodeToString(mlSignature)}
	token := func(payload string, entries ...jwsSignature) string {
		return hybridPrefix + encode(generalJWS{Payload: payload, Signatures: entries})
	}

	valid := token(payload, edEntry, mlEntry)
	if !IsAssertion(valid) {
		t.Fatal("hybrid bearer was not classified as a BFF assertion")
	}
	if got, err := v.Verify(valid); err != nil || got != claims {
		t.Fatalf("valid hybrid assertion: got %#v, err %v", got, err)
	}

	badEd := edEntry
	badEd.Signature = mlEntry.Signature
	badML := mlEntry
	badML.Signature = edEntry.Signature
	legacy := signTestAssertion(t, edPrivate, claims)
	for name, invalid := range map[string]string{
		"legacy in required mode": legacy,
		"stripped compact form":   edEntry.Protected + "." + payload + "." + edEntry.Signature,
		"missing signature":       token(payload, edEntry),
		"duplicate signature":     token(payload, edEntry, edEntry),
		"invalid Ed25519":         token(payload, badEd, mlEntry),
		"invalid ML-DSA":          token(payload, edEntry, badML),
		"changed payload":         token(encode(Claims{}), edEntry, mlEntry),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := v.Verify(invalid); err == nil {
				t.Fatal("invalid assertion was accepted")
			}
		})
	}

	cfg.Require = false
	transition, err := NewVerifier(issuer, edKeys, cfg)
	if err != nil {
		t.Fatal(err)
	}
	transition.now = v.now
	for _, assertion := range []string{valid, legacy} {
		if _, err := transition.Verify(assertion); err != nil {
			t.Fatalf("transition verification failed: %v", err)
		}
	}
	if _, err := transition.Verify(edEntry.Protected + "." + payload + "." + edEntry.Signature); err == nil {
		t.Fatal("hybrid signature was accepted as a compact legacy assertion")
	}
}

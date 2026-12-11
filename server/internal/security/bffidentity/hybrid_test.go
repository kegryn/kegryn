package bffidentity

import (
	"crypto/ed25519"
	"encoding/base64"
	"strings"
	"testing"
	"time"
)

func TestHybridVerifier(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	keys := newTestKeyPair(t)
	v := keys.verifier(t, now)
	claims := testClaims(now)
	signed := keys.signAssertion(t, claims)
	valid := hybridPrefix + encodeTestJSON(t, signed)
	if !IsAssertion(valid) {
		t.Fatal("hybrid bearer was not classified as a BFF assertion")
	}
	if got, err := v.Verify(valid); err != nil || got != claims {
		t.Fatalf("valid hybrid assertion: got %#v, err %v", got, err)
	}

	edEntry, mlEntry := signed.Signatures[0], signed.Signatures[1]
	badEd := edEntry
	badEd.Signature = mlEntry.Signature
	badML := mlEntry
	badML.Signature = edEntry.Signature
	legacyHeader := encodeTestJSON(t, jwtHeader{Algorithm: "EdDSA", Type: "JWT", KeyID: testKeyID})
	legacyInput := legacyHeader + "." + signed.Payload
	legacy := legacyInput + "." + base64.RawURLEncoding.EncodeToString(ed25519.Sign(keys.edPrivate, []byte(legacyInput)))
	token := func(payload string, entries ...jwsSignature) string {
		return hybridPrefix + encodeTestJSON(t, generalJWS{Payload: payload, Signatures: entries})
	}

	for name, invalid := range map[string]string{
		"legacy compact assertion": legacy,
		"stripped compact form":    edEntry.Protected + "." + signed.Payload + "." + edEntry.Signature,
		"missing Ed25519":          token(signed.Payload, mlEntry),
		"missing ML-DSA":           token(signed.Payload, edEntry),
		"duplicate signature":      token(signed.Payload, edEntry, edEntry),
		"invalid Ed25519":          token(signed.Payload, badEd, mlEntry),
		"invalid ML-DSA":           token(signed.Payload, edEntry, badML),
		"changed payload":          token(encodeTestJSON(t, Claims{}), edEntry, mlEntry),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := v.Verify(invalid); err == nil {
				t.Fatal("invalid assertion was accepted")
			}
		})
	}
}

func TestVerifierRequiresMatchingKeyPairs(t *testing.T) {
	keys := newTestKeyPair(t)
	for name, config := range map[string][2]string{
		"missing Ed25519 keys": {"", keys.mlConfig},
		"missing ML-DSA keys":  {keys.edConfig, ""},
		"different key IDs":    {keys.edConfig, strings.Replace(keys.mlConfig, testKeyID, "other", 1)},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := NewVerifier(testIssuer, config[0], config[1]); err == nil {
				t.Fatal("incomplete key pairs were accepted")
			}
		})
	}
}

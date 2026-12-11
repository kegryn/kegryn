package bffidentity

import (
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/x509"
	"encoding/base64"
)

const (
	hybridPrefix = "hybrid."
	hybridType   = "kegryn-bff+jwt"
)

type jwsSignature struct {
	Protected string `json:"protected"`
	Signature string `json:"signature"`
}

type generalJWS struct {
	Payload    string         `json:"payload"`
	Signatures []jwsSignature `json:"signatures"`
}

func parseMLDSA65Key(der []byte) (*mldsa.PublicKey, error) {
	decoded, err := x509.ParsePKIXPublicKey(der)
	if err != nil {
		return nil, err
	}
	key, ok := decoded.(*mldsa.PublicKey)
	if !ok || key.Parameters() != mldsa.MLDSA65() {
		return nil, ErrInvalidAssertion
	}
	return key, nil
}

func (v *Verifier) verifyHybrid(encoded string) (string, error) {
	raw, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return "", ErrInvalidAssertion
	}
	var envelope generalJWS
	if err := decodeStrict(raw, &envelope); err != nil || len(envelope.Signatures) != 2 {
		return "", ErrInvalidAssertion
	}

	kid := ""
	verified := make(map[string]bool, 2)
	for _, entry := range envelope.Signatures {
		headerBytes, err := base64.RawURLEncoding.DecodeString(entry.Protected)
		if err != nil {
			return "", ErrInvalidAssertion
		}
		var header jwtHeader
		if err := decodeStrict(headerBytes, &header); err != nil ||
			header.Type != hybridType || header.KeyID == "" ||
			(kid != "" && kid != header.KeyID) || verified[header.Algorithm] {
			return "", ErrInvalidAssertion
		}
		kid = header.KeyID

		signature, err := base64.RawURLEncoding.DecodeString(entry.Signature)
		if err != nil {
			return "", ErrInvalidAssertion
		}
		input := []byte(entry.Protected + "." + envelope.Payload)
		switch header.Algorithm {
		case "Ed25519":
			key, ok := v.keys[kid]
			if !ok || !ed25519.Verify(key, input, signature) {
				return "", ErrInvalidAssertion
			}
		case "ML-DSA-65":
			key := v.mlKeys[kid]
			if key == nil || mldsa.Verify(key, input, signature, nil) != nil {
				return "", ErrInvalidAssertion
			}
		default:
			return "", ErrInvalidAssertion
		}
		verified[header.Algorithm] = true
	}
	return envelope.Payload, nil
}

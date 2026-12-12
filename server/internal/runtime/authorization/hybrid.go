package authorization

import (
	"context"
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
)

// Keys live only for this server process. Restart invalidates outstanding grants.
type Keys struct {
	ed ed25519.PrivateKey
	pq *mldsa.PrivateKey
}

func NewKeys() (*Keys, error) {
	_, ed, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	pq, err := mldsa.GenerateKey(mldsa.MLDSA65())
	if err != nil {
		return nil, err
	}
	return &Keys{ed, pq}, nil
}

func (k *Keys) Sign(ctx context.Context, c Claims) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	body, err := json.Marshal(c)
	if err != nil {
		return "", err
	}
	sig, err := k.pq.Sign(nil, body, &mldsa.Options{Context: Audience})
	if err != nil {
		return "", err
	}
	signed := append(ed25519.Sign(k.ed, body), sig...)
	return base64.RawURLEncoding.EncodeToString(append(signed, body...)), nil
}

func (k *Keys) Verify(ctx context.Context, token string) (Claims, error) {
	invalid := errors.New("invalid hybrid signature")
	if len(token) > 8192 || ctx.Err() != nil {
		return Claims{}, invalid
	}
	data, err := base64.RawURLEncoding.Strict().DecodeString(token)
	const split = ed25519.SignatureSize
	end := split + mldsa.MLDSA65().SignatureSize()
	if err != nil || len(data) <= end {
		return Claims{}, invalid
	}
	body := data[end:]
	if !ed25519.Verify(k.ed.Public().(ed25519.PublicKey), body, data[:split]) ||
		mldsa.Verify(k.pq.PublicKey(), body, data[split:end], &mldsa.Options{Context: Audience}) != nil {
		return Claims{}, invalid
	}
	var claims Claims
	if json.Unmarshal(body, &claims) != nil {
		return Claims{}, invalid
	}
	return claims, nil
}

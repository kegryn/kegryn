package authorization

import (
	"context"
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"

	"github.com/kegryn/kegryn/server/internal/observability"
	"go.opentelemetry.io/otel/trace"
)

// Signer must implement the configured hybrid signature policy.
// No unsigned or single-signature fallback is permitted.
type Signer interface {
	Sign(context.Context, Claims) (string, error)
}

type Verifier interface {
	Verify(context.Context, string) (Claims, error)
}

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
	return &Keys{ed: ed, pq: pq}, nil
}

func (k *Keys) Sign(ctx context.Context, c Claims) (_ string, resultErr error) {
	ctx, finish := observability.Begin(ctx, "authorization", "tool_sign", trace.SpanKindInternal)
	defer func() { finish(resultErr) }()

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

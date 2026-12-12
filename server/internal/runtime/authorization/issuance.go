package authorization

import "context"

// Signer must implement the configured hybrid signature policy.
// No unsigned or single-signature fallback is permitted.
type Signer interface {
	Sign(context.Context, Claims) (string, error)
}

type Verifier interface {
	Verify(context.Context, string) (Claims, error)
}

package authentication

import "context"

// Repository persists unauthenticated flows using a digest of their opaque
// browser token. The raw token must never be persisted or logged.
type Repository interface {
	Create(ctx context.Context, tokenDigest string, flow Flow) error
	Get(ctx context.Context, tokenDigest string) (Flow, error)
	// Replace must atomically compare the stored version and unexpired state,
	// then persist next. A stale version must return ErrConflict; a missing or
	// expired flow must fail closed. It must never upsert a missing flow.
	Replace(ctx context.Context, tokenDigest string, expectedVersion int64, next Flow) error
}

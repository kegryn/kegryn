package recovery

import (
	"context"

	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/identity/credentials"
	"github.com/kegryn/kegryn/server/internal/identity/sessions"
)

// Reset uses the caller's transaction and locked user and flow.
func Reset(ctx context.Context, q *sqlc.Queries, f sqlc.AuthFlow, password string) error {
	if f.State != "recovery" || !f.VerifiedAt.Valid || f.UserID == nil {
		return ErrProofRequired
	}
	if err := credentials.Set(ctx, q, *f.UserID, password); err != nil {
		return err
	}
	return sessions.RevokeAll(ctx, q, *f.UserID)
}

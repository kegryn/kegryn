package recovery

import (
	"context"
	"errors"

	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/identity/credentials"
	"github.com/kegryn/kegryn/server/internal/identity/sessions"
)

// Reset uses the caller's transaction and locked user and flow.
func Reset(ctx context.Context, q *sqlc.Queries, f sqlc.AuthFlow, password string) error {
	if f.State != "recovery" || !f.VerifiedAt.Valid || f.UserID == nil {
		return errors.New("recovery proof required")
	}
	if e := credentials.Set(ctx, q, *f.UserID, password); e != nil {
		return e
	}
	return (sessions.Service{Q: q}).RevokeAll(ctx, *f.UserID)
}

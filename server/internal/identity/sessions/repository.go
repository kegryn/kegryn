package sessions

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

type Repository struct {
	DB *pgxpool.Pool
}

type Account struct {
	User    sqlc.User
	Session sqlc.ResolveUserSessionRow
}

// WithCurrent serializes account changes with password resets and global logout.
// Recheck the session after acquiring the user lock in case it was revoked.
func (repo Repository) WithCurrent(
	ctx context.Context,
	current Current,
	fn func(pgx.Tx, Account) error,
) error {
	return pgx.BeginFunc(ctx, repo.DB, func(tx pgx.Tx) error {
		q := sqlc.New(tx)
		user, err := q.LockActiveIdentityUser(ctx, sqlc.LockActiveIdentityUserParams{ID: current.UserID})
		if err != nil {
			return err
		}
		session, err := q.ResolveUserSession(
			ctx,
			sqlc.ResolveUserSessionParams{TokenHash: Digest(current.Token)},
		)
		if err != nil {
			return err
		}
		if session.ID != current.SessionID || session.UserID != user.ID {
			return ErrInvalidSession
		}
		return fn(tx, Account{
			User:    user,
			Session: session,
		})
	})
}

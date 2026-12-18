package users

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/identity/sessions"
)

type Service struct {
	Repository sessions.Repository
}

func Register(ctx context.Context, q *sqlc.Queries, f sqlc.AuthFlow, value string) (sqlc.User, error) {
	if f.State != "registration" || !f.VerifiedAt.Valid || f.Identifier == nil || f.UserID != nil {
		return sqlc.User{}, ErrVerificationRequired
	}
	n, err := name(value)
	if err != nil {
		return sqlc.User{}, err
	}
	return (Repository{Q: q}).createVerified(ctx, *f.Identifier, n)
}

func rename(ctx context.Context, q *sqlc.Queries, id uuid.UUID, value string) (sqlc.User, error) {
	n, err := name(value)
	if err != nil {
		return sqlc.User{}, err
	}
	return q.UpdateIdentityUserName(ctx, sqlc.UpdateIdentityUserNameParams{ID: id, Name: n})
}

func (s Service) Profile(
	ctx context.Context,
	current sessions.Current,
	input ProfileInput,
) (sqlc.User, error) {
	var profile sqlc.User
	err := s.Repository.WithCurrent(ctx, current, func(tx pgx.Tx, account sessions.Account) error {
		q := sqlc.New(tx)
		profile = account.User
		if input.Name == nil {
			return nil
		}
		var err error
		profile, err = rename(ctx, q, account.User.ID, *input.Name)
		if err != nil {
			return err
		}
		return q.AuditIdentity(ctx, sqlc.AuditIdentityParams{UserID: account.User.ID, Action: "identity.profile"})
	})
	return profile, err
}

package users

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/identity/sessions"
)

type Repository struct{ Q *sqlc.Queries }

func (s Repository) ByEmail(ctx context.Context, email string) (sqlc.User, error) {
	address, err := Normalize(email)
	if err != nil {
		return sqlc.User{}, err
	}
	return s.Q.GetActiveIdentityUserByEmail(ctx, sqlc.GetActiveIdentityUserByEmailParams{Email: address})
}

func (s Repository) ByID(ctx context.Context, id uuid.UUID) (sqlc.User, error) {
	return s.Q.GetUserByID(ctx, sqlc.GetUserByIDParams{ID: id})
}

func (repo Repository) createVerified(ctx context.Context, email string, name *string) (sqlc.User, error) {
	user, err := repo.Q.CreateVerifiedIdentityUser(ctx, sqlc.CreateVerifiedIdentityUserParams{
		Email: email,
		Name:  name,
	})
	var conflict *pgconn.PgError
	if errors.As(err, &conflict) && conflict.Code == "23505" && conflict.ConstraintName == "users_email_key" {
		return sqlc.User{}, ErrAlreadyRegistered
	}
	return user, err
}

func lockChange(ctx context.Context, q *sqlc.Queries, current sessions.Current) (sqlc.AuthFlow, error) {
	flow, err := q.LockEmailChange(ctx, sqlc.LockEmailChangeParams{UserID: &current.UserID, ChangeSessionID: &current.SessionID})
	if errors.Is(err, pgx.ErrNoRows) {
		return flow, ErrChange
	}
	return flow, err
}

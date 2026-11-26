package auth

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

type Repository struct {
	queries *sqlc.Queries
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	if pool == nil {
		return nil
	}
	return &Repository{queries: sqlc.New(pool)}
}

func (r *Repository) Provision(ctx context.Context, issuer, subject string) (User, error) {
	if r == nil || r.queries == nil {
		return User{}, ErrUnavailable
	}

	row, err := r.queries.UpsertUserByIdentity(ctx, sqlc.UpsertUserByIdentityParams{
		IdentityIssuer:  issuer,
		IdentitySubject: subject,
	})
	if err != nil {
		return User{}, fmt.Errorf("auth: provision identity: %w", err)
	}

	return User{ID: row.ID}, nil
}

func (r *Repository) Get(ctx context.Context, issuer, subject string) (User, error) {
	if r == nil || r.queries == nil {
		return User{}, ErrUnavailable
	}

	row, err := r.queries.GetUserByIdentity(ctx, sqlc.GetUserByIdentityParams{
		IdentityIssuer:  issuer,
		IdentitySubject: subject,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrIdentityNotFound
	}
	if err != nil {
		return User{}, fmt.Errorf("auth: get identity: %w", err)
	}

	return User{ID: row.ID}, nil
}

package users

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

type Repository struct {
	queries *sqlc.Queries
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	if pool == nil {
		return &Repository{}
	}
	return &Repository{queries: sqlc.New(pool)}
}

func (r *Repository) UpsertByIdentity(ctx context.Context, issuer, subject string, profile Profile) (User, error) {
	if r == nil || r.queries == nil {
		return User{}, ErrUnavailable
	}

	row, err := r.queries.UpsertUserByIdentity(ctx, sqlc.UpsertUserByIdentityParams{
		IdentityIssuer:  issuer,
		IdentitySubject: subject,
		Email:           profile.Email,
		EmailVerified:   profile.EmailVerified,
		FullName:        profile.FullName,
		AvatarUrl:       profile.AvatarURL,
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "uq_users_email" {
			return User{}, ErrEmailConflict
		}
		return User{}, fmt.Errorf("users: upsert user: %w", err)
	}
	return fromDatabase(row), nil
}

func (r *Repository) GetByIdentity(ctx context.Context, issuer, subject string) (User, error) {
	if r == nil || r.queries == nil {
		return User{}, ErrUnavailable
	}

	row, err := r.queries.GetUserByIdentity(ctx, sqlc.GetUserByIdentityParams{
		IdentityIssuer:  issuer,
		IdentitySubject: subject,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return User{}, ErrNotFound
		}
		return User{}, fmt.Errorf("users: get user by identity: %w", err)
	}
	return fromDatabase(row), nil
}

func fromDatabase(row sqlc.User) User {
	user := User{
		ID:            row.ID,
		Email:         row.Email,
		EmailVerified: row.EmailVerified,
		FullName:      row.FullName,
		AvatarURL:     row.AvatarUrl,
	}
	if row.LastLoginAt.Valid {
		value := row.LastLoginAt.Time
		user.LastLoginAt = &value
	}
	if row.CreatedAt.Valid {
		user.CreatedAt = row.CreatedAt.Time
	}
	if row.UpdatedAt.Valid {
		user.UpdatedAt = row.UpdatedAt.Time
	}
	return user
}

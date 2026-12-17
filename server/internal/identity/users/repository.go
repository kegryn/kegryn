package users

import (
	"context"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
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

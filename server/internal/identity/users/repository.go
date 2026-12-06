package users

import (
	"context"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

type Repository struct {
	queries *sqlc.Queries
}

func NewRepository(queries *sqlc.Queries) *Repository {
	return &Repository{queries: queries}
}

func (r *Repository) ResolveBFFIdentity(ctx context.Context, issuer, subject, email string, name *string) (sqlc.User, error) {
	return r.queries.ResolveBFFIdentityUser(ctx, sqlc.ResolveBFFIdentityUserParams{
		IdentityIssuer:  issuer,
		IdentitySubject: subject,
		Email:           email,
		Name:            name,
	})
}

func (r *Repository) GetByID(ctx context.Context, id uuid.UUID) (sqlc.User, error) {
	return r.queries.GetUserByID(ctx, id)
}

func (r *Repository) Disable(ctx context.Context, id uuid.UUID) error {
	return r.queries.DisableUser(ctx, id)
}

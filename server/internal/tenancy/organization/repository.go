package organization

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

type Repository struct {
	pool    *pgxpool.Pool
	queries *sqlc.Queries
}

func NewRepository(pool *pgxpool.Pool, queries *sqlc.Queries) *Repository {
	return &Repository{pool: pool, queries: queries}
}

func (r *Repository) CreateWithOwner(
	ctx context.Context,
	name string,
	address *string,
	userID uuid.UUID,
) (sqlc.Organization, error) {
	row, err := r.queries.CreateOrganizationWithOwner(ctx, sqlc.CreateOrganizationWithOwnerParams{
		Name:   name,
		Email:  address,
		UserID: userID,
	})
	if err != nil {
		return sqlc.Organization{}, err
	}
	return sqlc.Organization(row), nil
}

func (r *Repository) GetByID(ctx context.Context, id uuid.UUID) (sqlc.Organization, error) {
	return r.queries.GetOrganizationByID(ctx, sqlc.GetOrganizationByIDParams{ID: id})
}

func (r *Repository) GetMember(
	ctx context.Context,
	arg sqlc.GetOrganizationMemberParams,
) (sqlc.OrganizationMember, error) {
	return r.queries.GetOrganizationMember(ctx, arg)
}

func (r *Repository) ListByUserID(ctx context.Context, userID uuid.UUID) ([]sqlc.ListOrganizationsByUserIDRow, error) {
	return r.queries.ListOrganizationsByUserID(ctx, sqlc.ListOrganizationsByUserIDParams{UserID: userID})
}

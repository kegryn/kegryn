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
	return &Repository{
		pool:    pool,
		queries: queries,
	}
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

func (r *Repository) GetForMember(
	ctx context.Context,
	orgID, userID uuid.UUID,
) (sqlc.GetOrganizationForMemberRow, error) {
	return r.queries.GetOrganizationForMember(
		ctx,
		sqlc.GetOrganizationForMemberParams{
			OrganizationID: orgID,
			UserID:         userID,
		},
	)
}

func (r *Repository) ListByUserID(
	ctx context.Context,
	userID uuid.UUID,
) ([]sqlc.ListOrganizationsByUserIDRow, error) {
	return r.queries.ListOrganizationsByUserID(ctx, sqlc.ListOrganizationsByUserIDParams{UserID: userID})
}

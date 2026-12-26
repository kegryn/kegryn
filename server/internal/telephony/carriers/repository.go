package carriers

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

func (r *Repository) Create(
	ctx context.Context,
	organizationID uuid.UUID,
	name string,
) (sqlc.Carrier, error) {
	return r.queries.CreateCarrier(ctx, sqlc.CreateCarrierParams{OrganizationID: organizationID, Name: name})
}

func (r *Repository) Get(ctx context.Context, organizationID, id uuid.UUID) (sqlc.Carrier, error) {
	return r.queries.GetCarrier(ctx, sqlc.GetCarrierParams{OrganizationID: organizationID, ID: id})
}

func (r *Repository) Update(
	ctx context.Context,
	organizationID, id uuid.UUID,
	name string,
) (sqlc.Carrier, error) {
	return r.queries.UpdateCarrier(
		ctx,
		sqlc.UpdateCarrierParams{OrganizationID: organizationID, ID: id, Name: name},
	)
}

func (r *Repository) Delete(ctx context.Context, organizationID, id uuid.UUID) error {
	_, err := r.queries.DeleteCarrier(ctx, sqlc.DeleteCarrierParams{OrganizationID: organizationID, ID: id})
	return err
}

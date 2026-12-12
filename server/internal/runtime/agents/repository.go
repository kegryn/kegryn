package agents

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

func (r *Repository) GetVersion(ctx context.Context, organizationID, id uuid.UUID) (sqlc.AgentVersion, error) {
	return r.queries.GetAgentVersion(ctx, sqlc.GetAgentVersionParams{
		OrganizationID: organizationID,
		ID:             id,
	})
}

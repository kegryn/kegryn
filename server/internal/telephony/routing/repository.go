package routing

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

type Repository struct {
	queries *sqlc.Queries
}

func NewRepository(queries *sqlc.Queries) *Repository {
	return &Repository{queries: queries}
}

func (r *Repository) ResolveBYOCOutbound(
	ctx context.Context,
	organizationID, trunkID uuid.UUID,
) (OutboundRoute, error) {
	trunk, err := r.queries.GetActiveOutboundTrunk(ctx, sqlc.GetActiveOutboundTrunkParams{
		TrunkID:        trunkID,
		OrganizationID: organizationID,
	})
	if err != nil {
		return OutboundRoute{}, err
	}
	if trunk.Port < 1 || trunk.Port > 65535 {
		return OutboundRoute{}, fmt.Errorf("invalid trunk port: %d", trunk.Port)
	}
	return OutboundRoute{
		TrunkID:   trunkID,
		Host:      trunk.Host,
		Port:      uint16(trunk.Port),
		Transport: trunk.Transport,
	}, nil
}

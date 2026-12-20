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
	endpoint, err := r.queries.GetActiveOutboundTrunkEndpoint(ctx, sqlc.GetActiveOutboundTrunkEndpointParams{
		TrunkID:        trunkID,
		OrganizationID: organizationID,
	})
	if err != nil {
		return OutboundRoute{}, err
	}
	if endpoint.Port < 1 || endpoint.Port > 65535 {
		return OutboundRoute{}, fmt.Errorf("invalid trunk endpoint port: %d", endpoint.Port)
	}
	return OutboundRoute{
		TrunkID:         trunkID,
		TrunkEndpointID: endpoint.ID,
		Host:            endpoint.Host,
		Port:            uint16(endpoint.Port),
		Transport:       endpoint.Transport,
	}, nil
}

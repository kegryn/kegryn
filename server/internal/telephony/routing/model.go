package routing

import "github.com/google/uuid"

type OutboundRequest struct {
	FallbackTrunkIDs []uuid.UUID
	OrganizationID   uuid.UUID
	TrunkID          *uuid.UUID
	Destination      string
}

type OutboundRoute struct {
	TrunkID         uuid.UUID
	TrunkEndpointID uuid.UUID
	Host            string
	Port            uint16
	Transport       string
}

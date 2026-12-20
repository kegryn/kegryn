package routing

import (
	"strings"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/pkg/apperror"
)

func validateOutboundRequest(req OutboundRequest) error {
	if req.OrganizationID == uuid.Nil {
		return apperror.NewBadRequest("organization_id is required")
	}
	if req.TrunkID != nil && *req.TrunkID == uuid.Nil {
		return apperror.NewBadRequest("trunk_id is invalid")
	}
	if strings.TrimSpace(req.Destination) == "" {
		return apperror.NewBadRequest("destination is required")
	}
	return nil
}

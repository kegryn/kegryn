package calls

import (
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/pkg/apperror"
	"github.com/kegryn/kegryn/server/pkg/listquery"
)

func validateOrganizationID(id uuid.UUID) error {
	if id == uuid.Nil {
		return apperror.NewBadRequest("organization_id is required")
	}
	return nil
}

func validateCallID(id uuid.UUID) error {
	if id == uuid.Nil {
		return apperror.NewBadRequest("call id is required")
	}
	return nil
}

func validateIDs(organizationID, callID uuid.UUID) error {
	if err := validateOrganizationID(organizationID); err != nil {
		return err
	}
	return validateCallID(callID)
}

func normalizeCreateRequest(req CreateRequest) (CreateRequest, error) {
	req.Direction = DirectionOutbound
	req.FromURI = strings.TrimSpace(req.FromURI)
	req.ToURI = strings.TrimSpace(req.ToURI)
	req.DTMFMode = strings.ToLower(strings.TrimSpace(req.DTMFMode))
	req.MediaEncryption = strings.ToLower(strings.TrimSpace(req.MediaEncryption))

	if len(req.FallbackTrunkIDs) > 0 {
		if req.TrunkID == nil || len(req.FallbackTrunkIDs) > 8 {
			return CreateRequest{}, apperror.NewBadRequest(
				"fallback requires a primary trunk and at most eight alternatives",
			)
		}
		seen := map[uuid.UUID]bool{*req.TrunkID: true}
		for _, id := range req.FallbackTrunkIDs {
			if id == uuid.Nil || seen[id] {
				return CreateRequest{}, apperror.NewBadRequest("trunk IDs must be distinct and nonzero")
			}
			seen[id] = true
		}
	}
	if req.FromURI == "" {
		return CreateRequest{}, apperror.NewBadRequest("from_uri is required")
	}
	if req.ToURI == "" {
		return CreateRequest{}, apperror.NewBadRequest("to_uri is required")
	}
	if req.TrunkID != nil && *req.TrunkID == uuid.Nil {
		return CreateRequest{}, apperror.NewBadRequest("trunk_id is invalid")
	}
	switch req.DTMFMode {
	case "", "rfc2833", "info", "none":
	default:
		return CreateRequest{}, apperror.NewBadRequest("dtmf_mode is invalid")
	}
	switch req.MediaEncryption {
	case "", "none", "sdes_srtp":
	default:
		return CreateRequest{}, apperror.NewBadRequest("media_encryption is invalid")
	}
	return req, nil
}

func validateListRequest(req ListRequest) error {
	if err := validateFilters(req); err != nil {
		return err
	}
	if req.Offset < 0 {
		return apperror.NewBadRequest("offset must not be negative")
	}
	if req.Limit < 1 || req.Limit > 100 {
		return apperror.NewBadRequest("limit must be between 1 and 100")
	}
	if req.State == nil {
		return nil
	}
	state := State(strings.TrimSpace(*req.State))
	switch state {
	case StateInitiating,
		StateRinging,
		StateAnswered,
		StateActive,
		StateCompleted,
		StateFailed,
		StateCancelled:
		return nil
	default:
		return apperror.NewBadRequest("invalid call state")
	}
}

func normalizeOptionalReason(reason *string) *string {
	if reason == nil {
		return nil
	}
	value := strings.TrimSpace(*reason)
	if value == "" {
		return nil
	}
	return &value
}

func validateFilters(req ListRequest) error {
	if err := listquery.Enum("direction", req.Direction, "inbound", "outbound"); err != nil {
		return err
	}
	if err := listquery.ID("trunk_id", req.TrunkID); err != nil {
		return err
	}
	return listquery.Range(req.From, req.To)
}

func parseFilters(r *http.Request) (ListRequest, error) {
	p := listquery.Parser{Values: r.URL.Query()}
	page, err := listquery.ParsePage(
		p.Values,
		[]string{"created_at", "started_at", "state"},
		"state",
		"direction",
		"trunk_id",
	)
	if err != nil {
		return ListRequest{}, err
	}
	req := ListRequest{
		Page:      page,
		State:     p.Text("state"),
		Direction: p.Text("direction"),
		TrunkID:   p.UUID("trunk_id"),
	}
	return req, p.Err
}

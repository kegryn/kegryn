package numbers

import (
	"time"

	"github.com/kegryn/kegryn/server/pkg/listquery"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/database/pgconv"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

type CreateRequest struct {
	Number       string     `json:"number"`
	CountryCode  string     `json:"country_code"`
	TrunkID      *uuid.UUID `json:"trunk_id,omitempty"`
	VoiceEnabled *bool      `json:"voice_enabled,omitempty"`
}

type UpdateRequest struct {
	VoiceEnabled *bool `json:"voice_enabled,omitempty"`
}

type SetTrunkRequest struct {
	TrunkID uuid.UUID `json:"trunk_id"`
}

type Response struct {
	ID             uuid.UUID  `json:"id"`
	OrganizationID uuid.UUID  `json:"organization_id"`
	Number         string     `json:"number"`
	CountryCode    string     `json:"country_code"`
	TrunkID        *uuid.UUID `json:"trunk_id,omitempty"`
	VoiceEnabled   bool       `json:"voice_enabled"`
	Status         string     `json:"status"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

func response(row sqlc.PhoneNumber) Response {
	return Response{
		ID:             row.ID,
		OrganizationID: row.OrganizationID,
		Number:         row.Number,
		CountryCode:    row.CountryCode,
		TrunkID:        row.TrunkID,
		VoiceEnabled:   row.VoiceEnabled,
		Status:         row.Status,
		CreatedAt:      pgconv.TimestamptzToTime(row.CreatedAt),
		UpdatedAt:      pgconv.TimestamptzToTime(row.UpdatedAt),
	}
}

type ListRequest struct {
	listquery.Page
	Status       *string
	CountryCode  *string
	TrunkID      *uuid.UUID
	VoiceEnabled *bool
}

type SetAgentRequest struct {
	AgentID uuid.UUID `json:"agent_id"`
}

package auditlog

import (
	"encoding/json"
	"time"

	"github.com/kegryn/kegryn/server/pkg/listquery"

	"github.com/google/uuid"
)

type Event struct {
	ID             uuid.UUID       `json:"id"              format:"uuid"`
	OrganizationID uuid.UUID       `json:"organization_id" format:"uuid"`
	ActorType      string          `json:"actor_type"`
	ActorID        uuid.UUID       `json:"actor_id"        format:"uuid"`
	Action         string          `json:"action"`
	TargetType     string          `json:"target_type"`
	TargetID       uuid.UUID       `json:"target_id"       format:"uuid"`
	Metadata       json.RawMessage `json:"metadata"`
	OccurredAt     time.Time       `json:"occurred_at"`
}

type ListRequest struct {
	listquery.Page
	Action     *string
	ActorType  *string
	ActorID    *uuid.UUID
	TargetType *string
	TargetID   *uuid.UUID
}

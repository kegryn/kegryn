package auditlog

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type Event struct {
	ID             uuid.UUID       `json:"id"`
	OrganizationID uuid.UUID       `json:"organization_id"`
	ActorType      string          `json:"actor_type"`
	ActorID        uuid.UUID       `json:"actor_id"`
	Action         string          `json:"action"`
	TargetType     string          `json:"target_type"`
	TargetID       uuid.UUID       `json:"target_id"`
	Metadata       json.RawMessage `json:"metadata"`
	OccurredAt     time.Time       `json:"occurred_at"`
}

type ListRequest struct {
	Action         *string
	ActorType      *string
	ActorID        *uuid.UUID
	TargetType     *string
	TargetID       *uuid.UUID
	OccurredFrom   *time.Time
	OccurredBefore *time.Time
	Offset         int32
	Limit          int32
}

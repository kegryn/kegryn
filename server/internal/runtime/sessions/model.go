package sessions

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

type StopRuntimeSession struct {
	Generation int64 `json:"generation" minimum:"1"`
}

type RuntimeSession struct {
	ID                uuid.UUID  `json:"id"                  format:"uuid"`
	OrganizationID    uuid.UUID  `json:"organization_id"     format:"uuid"`
	CallID            uuid.UUID  `json:"call_id"             format:"uuid"`
	AgentID           uuid.UUID  `json:"agent_id"            format:"uuid"`
	RuntimeInstanceID *uuid.UUID `json:"runtime_instance_id" format:"uuid" nullable:"true"`
	State             string     `json:"state"`
	Generation        int64      `json:"generation"                                        minimum:"1"`
	StartedAt         *time.Time `json:"started_at"                        nullable:"true"`
	EndedAt           *time.Time `json:"ended_at"                          nullable:"true"`
	CreatedAt         time.Time  `json:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at"`
}

var ErrActivating = errors.New("activation pending")

var ErrConflict = errors.New("session state or generation conflict")

type Session struct {
	Instructions         string
	ModelConfiguration   []byte
	AllowCallStatus      bool
	AllowKnowledgeSearch bool
	ID                   string
	OrganizationID       string
	CallID               string
	AgentID              string
	RuntimeInstanceID    string
	Generation           int64
	State                string
}

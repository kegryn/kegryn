package retention

import (
	"time"

	"github.com/google/uuid"
)

const (
	ResourceRecordings    = "recordings"
	ResourceConversations = "conversations"
	ResourceAuditEvents   = "audit_events"
)

type Policy struct {
	OrganizationID uuid.UUID `json:"organization_id" format:"uuid"`
	Resource       string    `json:"resource"`
	RetentionDays  int32     `json:"retention_days"                minimum:"1" maximum:"3650"`
	Enabled        bool      `json:"enabled"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type UpsertRequest struct {
	RetentionDays int32 `json:"retention_days" minimum:"1" maximum:"3650"`
	Enabled       bool  `json:"enabled"`
}

type EffectiveRecordingRetention struct {
	OrganizationID uuid.UUID
	RetentionDays  int32
}

type RetentionList struct {
	Policies []Policy `json:"retention_policies" nullable:"false"`
}

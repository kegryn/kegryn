package tools

import "github.com/google/uuid"

const CallStatus = "call_status"

const (
	maxSchemaBytes = 16 << 10
	maxSchemaDepth = 4
	maxSchemaProperties = 64
	maxSchemaEnum = 64
)

type Permission struct {
	Name            string `json:"name"                        enum:"call_status"`
	Operation       string `json:"operation"                   enum:"read"`
	TokenTTLSeconds *int32 `json:"token_ttl_seconds,omitempty"                    minimum:"1" maximum:"9"`
	Enabled         bool   `json:"enabled"`
}

type SetPermissionRequest struct {
	TokenTTLSeconds *int32 `json:"token_ttl_seconds,omitempty" minimum:"1" maximum:"9"`
	Enabled         *bool  `json:"enabled"                                             nullable:"false"`
}

type Execution struct {
	InstanceID uuid.UUID
	SessionID  uuid.UUID
	TaskID     string
	Token      string
	Arguments  []byte
}

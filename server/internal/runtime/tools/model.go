package tools

import "github.com/google/uuid"

const CallStatus = "call_status"

type Permission struct {
	Name            string `json:"name"`
	Operation       string `json:"operation"`
	TokenTTLSeconds *int32 `json:"token_ttl_seconds,omitempty"`
	Enabled         bool   `json:"enabled"`
}

type SetPermissionRequest struct {
	TokenTTLSeconds *int32 `json:"token_ttl_seconds,omitempty"`
	Enabled         *bool  `json:"enabled"`
}

type Execution struct {
	InstanceID uuid.UUID
	SessionID  uuid.UUID
	TaskID     string
	Token      string
	Arguments  []byte
}

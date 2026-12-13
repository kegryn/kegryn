package tools

import "github.com/google/uuid"

const CallStatus = "call_status"

type Permission struct {
	Name      string `json:"name"`
	Operation string `json:"operation"`
	Enabled   bool   `json:"enabled"`
}

type SetPermissionRequest struct {
	Enabled *bool `json:"enabled"`
}

type Execution struct {
	InstanceID uuid.UUID
	SessionID  uuid.UUID
	TaskID     string
	Token      string
	Arguments  []byte
}

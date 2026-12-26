package tools

import (
	"errors"

	"github.com/google/uuid"
)

const CallStatus = "call_status"

const (
	maxSchemaBytes      = 16 << 10
	maxSchemaDepth      = 4
	maxSchemaProperties = 64
	maxSchemaEnum       = 64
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

// Stable validation errors. Registration may wrap ErrInvalidSchema with
// diagnostics; invocation-facing validation returns only the sentinel errors.
var (
	ErrInvalidSchema    = errors.New("tool_schema_invalid")
	ErrInvalidArguments = errors.New("tool_arguments_invalid")
)

// CompiledSchema is immutable after construction and safe for concurrent
// validation. Its zero value is invalid.
type CompiledSchema struct {
	root *schemaNode
}

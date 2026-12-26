package authorization

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

// Claims binds a capability to one persisted invocation.
type Claims struct {
	ToolName        string    `json:"tool_name"`
	ToolVersion     int32     `json:"tool_version"`
	CallID          uuid.UUID `json:"call_id"`
	AgentID         uuid.UUID `json:"agent_id"`
	InstanceID      uuid.UUID `json:"instance_id"`
	InvocationID    uuid.UUID `json:"invocation_id"`
	OrganizationID  uuid.UUID `json:"organization_id"`
	SessionID       uuid.UUID `json:"session_id"`
	Generation      int64     `json:"generation"`
	ArgumentsDigest []byte    `json:"arguments_digest"`
	ExpiresAt       time.Time `json:"expires_at"`
	Audience        string    `json:"audience"`
}

const Audience = "kegryn-tool-gateway"

// Request identifies a single invocation against an active session.
type Request struct {
	OrganizationID  uuid.UUID
	InstanceID      uuid.UUID
	SessionID       uuid.UUID
	CallID          uuid.UUID
	AgentID         uuid.UUID
	Generation      uint64
	ToolName        string
	Operation       string
	TaskID          string
	ArgumentsDigest []byte
}

type Grant struct {
	Token     string
	ExpiresAt time.Time
}

var ErrDenied = errors.New("tool authorization denied")

var errInvalidSignature = errors.New("invalid hybrid signature")

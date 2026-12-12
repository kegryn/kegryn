package authorization

import (
	"time"

	"github.com/google/uuid"
)

// Claims binds a capability to one persisted invocation.
type Claims struct {
	InvocationID    uuid.UUID `json:"invocation_id"`
	OrganizationID  uuid.UUID `json:"organization_id"`
	SessionID       uuid.UUID `json:"session_id"`
	Generation      int64     `json:"generation"`
	ArgumentsDigest []byte    `json:"arguments_digest"`
	ExpiresAt       time.Time `json:"expires_at"`
	Audience        string    `json:"audience"`
}

const Audience = "kegryn-tool-gateway"

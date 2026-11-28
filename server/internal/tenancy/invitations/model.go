package invitations

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

type Status string

const (
	StatusPending  Status = "pending"
	StatusAccepted Status = "accepted"
	StatusRevoked  Status = "revoked"
	StatusExpired  Status = "expired"

	invitationLifetime = 7 * 24 * time.Hour

)

type Role string

const (
	RoleOwner  Role = "owner"
	RoleAdmin  Role = "admin"
	RoleMember Role = "member"
)

var (
	ErrNotFound       = errors.New("invitation: not found")
	ErrInvalidInput   = errors.New("invitation: invalid input")
	ErrInvalidEmail   = errors.New("invitation: invalid email")
	ErrInvalidRole    = errors.New("invitation: invalid role")
	ErrForbidden      = errors.New("invitation: forbidden")
	ErrAlreadyPending = errors.New("invitation: pending invitation already exists")
	ErrNotPending     = errors.New("invitation: invitation is not pending")
	ErrExpired        = errors.New("invitation: invitation has expired")
	ErrEmailMismatch  = errors.New("invitation: authenticated email does not match")
	ErrAlreadyMember  = errors.New("invitation: user is already a tenant member")
	ErrUnavailable    = errors.New("invitation: service unavailable")
)

type Invitation struct {
	ID         uuid.UUID  `json:"id"`
	TenantID   uuid.UUID  `json:"tenant_id"`
	InvitedBy  uuid.UUID  `json:"invited_by"`
	Email      string     `json:"email"`
	Role       Role       `json:"role"`
	Status     Status     `json:"status"`
	ExpiresAt  time.Time  `json:"expires_at"`
	AcceptedAt *time.Time `json:"accepted_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

type CreateInput struct {
	Email string `json:"email"`
	Role  Role   `json:"role"`
}

type CreateResult struct {
	Invitation Invitation `json:"invitation"`
	Token      string     `json:"token"`
}

type AcceptInput struct {
	Token string `json:"token"`
}

type Actor struct {
	UserID uuid.UUID
	Role   Role
	Email  string
}

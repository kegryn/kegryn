package invitations

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

type Status string

const (
	StatusPending Status = "pending"
	StatusAccepted Status = "accepted"
	StatusRevoked Status = "revoked"
	StatusExpired Status = "expired"
)

type Role string

const (
	RoleAdmin Role = "admin"
	RoleMember Role = "member"
)

var (
	ErrNotFound = errors.New("invitation: not found")
	ErrInvalidInput = errors.New("invitation: invalid input")
	ErrInvalidEmail = errors.New("invitation: invalid email")
	ErrInvalidRole = errors.New("invitation: invalid role")
	ErrForbidden = errors.New("invitation: forbidden")
	ErrAlreadyPending = errors.New("invitation: pending invitation already exists")
	ErrNotPending = errors.New("invitation: invitation is not pending")
	ErrExpired = errors.New("invitation: invitation has expired")
	ErrEmailMismatch = errors.New("invitation: authenticated email does not match")
	ErrAlreadyMember = errors.New("invitation: user is already a tenant member")
	ErrUnavailable = errors.New("invitation: service unavailable")
)

type Invitation struct {
	ID uuid.UUID
	TenantID uuid.UUID
	InvitedBy uuid.UUID
	Email string
	Role Role
	Status Status
	ExpiresAt time.Time
	AcceptedAt *time.Time
	CreatedAt time.Time
	UpdatedAt time.Time
}

type CreateInput struct {
	Email string
	Role Role
}

type AcceptInput struct {
	Token string
}

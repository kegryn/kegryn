package members

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

type Role string

const (
	RoleOwner  Role = "owner"
	RoleAdmin  Role = "admin"
	RoleMember Role = "member"
)

var (
	ErrNotFound      = errors.New("member: not found")
	ErrInvalidInput  = errors.New("member: invalid input")
	ErrInvalidRole   = errors.New("member: invalid role")
	ErrUnavailable   = errors.New("member: service unavailable")
)

type Member struct {
	TenantID  uuid.UUID `json:"tenant_id"`
	UserID    uuid.UUID `json:"user_id"`
	Role      Role      `json:"role"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type UpdateRoleInput struct {
	Role Role `json:"role"`
}

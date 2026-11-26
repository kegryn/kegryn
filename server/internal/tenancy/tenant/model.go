package tenant

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

type Status string

const (
	StatusActive   Status = "active"
	StatusDisabled Status = "disabled"
)

var (
	ErrNotFound          = errors.New("tenant: not found")
	ErrForbidden         = errors.New("tenant: forbidden")
	ErrInvalidInput      = errors.New("tenant: invalid input")
	ErrUserNotProvisioned = errors.New("tenant: authenticated user is not provisioned")
	ErrNameRequired      = errors.New("tenant: name is required")
	ErrEmailRequired     = errors.New("tenant: email is required")
	ErrInvalidEmail      = errors.New("tenant: invalid email")
	ErrInvalidName       = errors.New("tenant: invalid name")
	ErrUnavailable       = errors.New("tenant: service unavailable")
)

type Tenant struct {
	ID         uuid.UUID `json:"id"`
	Name       string    `json:"name"`
	Email      string    `json:"email"`
	Status     Status    `json:"status"`
	CustomerID *string   `json:"customer_id,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

type CreateInput struct {
	Name       string  `json:"name"`
	Email      string  `json:"email"`
	CustomerID *string `json:"customer_id,omitempty"`
}

type UpdateInput struct {
	Name  *string `json:"name,omitempty"`
	Email *string `json:"email,omitempty"`
}

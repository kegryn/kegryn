package api_keys

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

var (
	ErrNotFound      = errors.New("api key: not found")
	ErrInvalidInput  = errors.New("api key: invalid input")
	ErrInvalidName   = errors.New("api key: invalid name")
	ErrInvalidExpiry = errors.New("api key: invalid expiry")
	ErrUnavailable   = errors.New("api key: service unavailable")
)

type APIKey struct {
	ID         uuid.UUID  `json:"id"`
	TenantID   uuid.UUID  `json:"tenant_id"`
	Name       string     `json:"name"`
	KeyPrefix  string     `json:"key_prefix"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
	ExpiresAt  *time.Time `json:"expires_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

type CreateInput struct {
	Name      string     `json:"name"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
}

type CreateResult struct {
	APIKey
	Key string `json:"key"`
}

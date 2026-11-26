package users

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

const IdentityIssuerStytch = "stytch"

var (
	ErrNotFound                    = errors.New("users: user not found")
	ErrEmailConflict               = errors.New("users: email already belongs to another identity")
	ErrIdentityProviderUnavailable = errors.New("users: identity provider unavailable")
	ErrInvalidProfile              = errors.New("users: identity provider returned an incomplete profile")
	ErrUnavailable                 = errors.New("users: service unavailable")
)

// User is the application-facing Kegryn user profile.
type User struct {
	ID            uuid.UUID  `json:"id"`
	Email         string     `json:"email"`
	EmailVerified bool       `json:"email_verified"`
	FullName      *string    `json:"full_name,omitempty"`
	AvatarURL     *string    `json:"avatar_url,omitempty"`
	LastLoginAt   *time.Time `json:"last_login_at,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

// Profile contains trusted profile data retrieved from Stytch.
type Profile struct {
	Email         string
	EmailVerified bool
	FullName      *string
	AvatarURL     *string
}

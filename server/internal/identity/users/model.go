package users

import (
	"errors"
	"time"
)

type ProfileInput struct {
	Name *string `json:"name" nullable:"false"`
}

var (
	ErrAlreadyRegistered    = errors.New("registration conflict")
	ErrInvalidEmail         = errors.New("invalid email")
	ErrInvalidName          = errors.New("invalid name")
	ErrVerificationRequired = errors.New("verification required")
)

type EmailInput struct {
	Email string `json:"email"`
}

type VerificationInput struct {
	Code string `json:"code" writeOnly:"true"`
}

var (
	ErrRecentProof = errors.New("recent authentication required")
	ErrOwner       = errors.New("transfer or delete owned organizations first")
	ErrChange      = errors.New("email change unavailable")
	ErrLimited     = errors.New("email change rate exceeded")
	ErrCode        = errors.New("invalid email change proof")
)

type UserProfile struct {
	ID              string     `json:"id"                format:"uuid"`
	Email           string     `json:"email"`
	Name            *string    `json:"name"`
	EmailVerifiedAt *time.Time `json:"email_verified_at"`
	DisabledAt      *time.Time `json:"disabled_at"`
	DeletedAt       *time.Time `json:"deleted_at"`
	AuthValidAfter  *time.Time `json:"auth_valid_after"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

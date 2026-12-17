package users

import "errors"

type ProfileInput struct {
	Name *string `json:"name"`
}

var (
	ErrInvalidEmail         = errors.New("invalid email")
	ErrInvalidName          = errors.New("invalid name")
	ErrVerificationRequired = errors.New("verification required")
)

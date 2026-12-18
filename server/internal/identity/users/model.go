package users

import "errors"

type ProfileInput struct {
	Name *string `json:"name"`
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
	Code string `json:"code"`
}

var (
	ErrRecentProof = errors.New("recent authentication required")
	ErrOwner       = errors.New("transfer or delete owned organizations first")
	ErrChange      = errors.New("email change unavailable")
	ErrLimited     = errors.New("email change rate exceeded")
	ErrCode        = errors.New("invalid email change proof")
)

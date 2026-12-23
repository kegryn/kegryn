package credentials

import "errors"

var (
	ErrPasswordLength      = errors.New("invalid password length")
	ErrInvalidCredentials  = errors.New("invalid credentials")
	ErrRecentProofRequired = errors.New("recent verification required")
	ErrConflict            = errors.New("credential state changed")
	ErrLimited             = errors.New("too many password attempts")
)

type PasswordInput struct {
	CurrentPassword string `json:"current_password" writeOnly:"true"`
	Password        string `json:"password"         writeOnly:"true"`
}

type Methods struct {
	EmailOTP bool `json:"email_otp"`
	Password bool `json:"password"`
}

type CreatePassword struct {
	Password string `json:"password" writeOnly:"true"`
}

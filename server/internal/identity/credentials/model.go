package credentials

import "errors"

var (
	ErrPasswordLength     = errors.New("invalid password length")
	ErrInvalidCredentials = errors.New("invalid credentials")
)

package auth

import "errors"

var (
	ErrUnauthenticated = errors.New("auth: unauthenticated")
	ErrUnavailable     = errors.New("auth: authentication service unavailable")
)

// Principal is the authenticated identity attached to a request.
type Principal struct {
	UserID    string `json:"user_id"`
	SessionID string `json:"session_id"`
}

// IsValid reports whether the principal contains a complete identity.
func (p Principal) IsValid() bool {
	return p.UserID != "" && p.SessionID != ""
}

package auth

// Principal represents an authenticated Kegryn user request.
type Principal struct {
	// UserID is the stable Stytch Consumer user identifier.
	UserID string
	// SessionID identifies the Stytch session used for this request.
	SessionID string
}

// IsValid reports whether the principal contains a complete verified identity.
func (p Principal) IsValid() bool {
	return p.UserID != "" && p.SessionID != ""
}

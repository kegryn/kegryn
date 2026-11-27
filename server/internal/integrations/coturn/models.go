package coturn

import "time"

// CredentialRequest describes the identity and lifetime for a TURN
// REST API credential.
type CredentialRequest struct {
	UserID string
	TTL    time.Duration
}

// Credential contains the username and password expected by Coturn's
// TURN REST API, together with the credential's expiration time.
type Credential struct {
	Username  string
	Password  string
	ExpiresAt time.Time
}

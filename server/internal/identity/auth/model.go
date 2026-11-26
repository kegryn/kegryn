package auth

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

const IdentityIssuerStytch = "stytch"

var (
	ErrUnauthenticated = errors.New("auth: unauthenticated")
	ErrUnavailable     = errors.New("auth: service unavailable")
	ErrIdentityNotFound = errors.New("auth: identity not provisioned")
)

// Principal is the verified external identity attached to a request.
type Principal struct {
	Issuer  string
	Subject string
}

// Identity is the authenticated external identity.
type Identity struct {
	Issuer         string `json:"issuer"`
	Subject        string `json:"subject"`
	Authenticated  bool   `json:"authenticated"`
}

// User is Kegryn's minimal persisted identity record.
type User struct {
	ID        uuid.UUID `json:"id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Me is the combined authentication and Kegryn identity response.
type Me struct {
	Identity Identity `json:"identity"`
	User     *User    `json:"user"`
}

// IsValid reports whether the principal contains a complete identity.
func (p Principal) IsValid() bool {
	return p.Issuer != "" && p.Subject != ""
}

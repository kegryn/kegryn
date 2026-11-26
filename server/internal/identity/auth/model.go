package auth

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

const IdentityIssuerStytch = "stytch"

var (
	ErrUnauthenticated  = errors.New("auth: unauthenticated")
	ErrUnavailable      = errors.New("auth: service unavailable")
	ErrIdentityNotFound = errors.New("auth: identity not provisioned")
	ErrEmailUnavailable = errors.New("auth: no verified email available")
	ErrEmailConflict    = errors.New("auth: email already belongs to another identity")
)

// Principal is the verified external identity attached to a request.
type Principal struct {
	Issuer  string
	Subject string
}

// Identity is the authenticated external identity.
type Identity struct {
	Issuer        string `json:"issuer"`
	Subject       string `json:"subject"`
	Authenticated bool   `json:"authenticated"`
}

// User is Kegryn's persisted identity record.
type User struct {
	ID        uuid.UUID `json:"id"`
	Email     string    `json:"email"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Me is the authenticated identity and its Kegryn user record.
type Me struct {
	Identity Identity `json:"identity"`
	User     *User    `json:"user"`
}

func (p Principal) IsValid() bool {
	return p.Issuer == IdentityIssuerStytch && p.Subject != ""
}

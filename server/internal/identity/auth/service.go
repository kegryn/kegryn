package auth

import (
	"context"
	"errors"
	"strings"

	"github.com/kegryn/kegryn/server/internal/integrations/stytch"
)

// SessionVerifier verifies a Stytch Consumer session JWT.
type SessionVerifier interface {
	AuthenticateSession(ctx context.Context, sessionJWT string) (stytch.Session, error)
}

// IdentityRepository persists Kegryn's mapping to an external identity.
type IdentityRepository interface {
	Provision(ctx context.Context, issuer, subject string) (User, error)
	Get(ctx context.Context, issuer, subject string) (User, error)
}

// Service handles session authentication and Kegryn identity provisioning.
type Service struct {
	verifier   SessionVerifier
	identities IdentityRepository
}

func NewService(verifier SessionVerifier, identities IdentityRepository) *Service {
	return &Service{verifier: verifier, identities: identities}
}

// Authenticate verifies a session JWT and returns its trusted external identity.
func (s *Service) Authenticate(ctx context.Context, sessionJWT string) (Principal, error) {
	if s == nil || s.verifier == nil {
		return Principal{}, ErrUnavailable
	}
	if strings.TrimSpace(sessionJWT) == "" {
		return Principal{}, ErrUnauthenticated
	}

	session, err := s.verifier.AuthenticateSession(ctx, strings.TrimSpace(sessionJWT))
	if err != nil {
		if errors.Is(err, stytch.ErrInvalidSession) {
			return Principal{}, ErrUnauthenticated
		}
		if ctx.Err() != nil {
			return Principal{}, ctx.Err()
		}
		return Principal{}, ErrUnavailable
	}

	principal := Principal{Issuer: IdentityIssuerStytch, Subject: session.UserID}
	if !principal.IsValid() || strings.TrimSpace(session.SessionID) == "" {
		return Principal{}, ErrUnauthenticated
	}
	return principal, nil
}

// Provision ensures a Kegryn identity exists for the authenticated principal.
func (s *Service) Provision(ctx context.Context, principal Principal) (User, error) {
	if s == nil || s.identities == nil || !principal.IsValid() {
		return User{}, ErrUnavailable
	}
	return s.identities.Provision(ctx, principal.Issuer, principal.Subject)
}

// Me returns the authenticated identity and its Kegryn record, if provisioned.
func (s *Service) Me(ctx context.Context, principal Principal) (Me, error) {
	if s == nil || s.identities == nil || !principal.IsValid() {
		return Me{}, ErrUnavailable
	}

	response := Me{
		Identity: Identity{
			Issuer:        principal.Issuer,
			Subject:       principal.Subject,
			Authenticated: true,
		},
	}
	user, err := s.identities.Get(ctx, principal.Issuer, principal.Subject)
	if err != nil {
		if errors.Is(err, ErrIdentityNotFound) {
			return response, nil
		}
		return Me{}, err
	}
	response.User = &user
	return response, nil
}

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

// Service implements the authentication application logic.
type Service struct {
	verifier SessionVerifier
}

// NewService creates an authentication service.
func NewService(verifier SessionVerifier) *Service {
	return &Service{verifier: verifier}
}

// Authenticate verifies a session JWT and returns its Kegryn principal.
func (s *Service) Authenticate(ctx context.Context, sessionJWT string) (Principal, error) {
	if s == nil || s.verifier == nil {
		return Principal{}, ErrUnavailable
	}
	if ctx == nil || strings.TrimSpace(sessionJWT) == "" {
		return Principal{}, ErrUnauthenticated
	}

	session, err := s.verifier.AuthenticateSession(ctx, strings.TrimSpace(sessionJWT))
	if err != nil {
		if errors.Is(err, stytch.ErrInvalidSession) {
			return Principal{}, ErrUnauthenticated
		}
		if errors.Is(err, stytch.ErrUnavailable) {
			return Principal{}, ErrUnavailable
		}
		if ctx.Err() != nil {
			return Principal{}, ctx.Err()
		}
		return Principal{}, ErrUnavailable
	}

	principal := Principal{UserID: session.UserID, SessionID: session.SessionID}
	if !principal.IsValid() {
		return Principal{}, ErrUnauthenticated
	}
	return principal, nil
}

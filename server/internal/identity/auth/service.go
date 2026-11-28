package auth

import (
    "context"
    "errors"
    "strings"

    "github.com/kegryn/kegryn/server/internal/integrations/stytch"
)

// Service handles session authentication and identity provisioning.
type Service struct {
    stytch     *stytch.Client
    identities *Repository
}

func NewService(stytchClient *stytch.Client, identities *Repository) *Service {
    return &Service{
        stytch:     stytchClient,
        identities: identities,
    }
}

func (s *Service) Authenticate(ctx context.Context, sessionJWT string) (Principal, error) {
    if s == nil || s.stytch == nil {
        return Principal{}, ErrUnavailable
    }

    sessionJWT = strings.TrimSpace(sessionJWT)
    if sessionJWT == "" {
        return Principal{}, ErrUnauthenticated
    }

    session, err := s.stytch.AuthenticateSession(ctx, sessionJWT)
    if err != nil {
        if errors.Is(err, stytch.ErrInvalidSession) {
            return Principal{}, ErrUnauthenticated
        }
        if ctx.Err() != nil {
            return Principal{}, ctx.Err()
        }
        return Principal{}, ErrUnavailable
    }

    principal := Principal{
        Issuer:  IdentityIssuerStytch,
        Subject: strings.TrimSpace(session.UserID),
    }
    if !principal.IsValid() || strings.TrimSpace(session.SessionID) == "" {
        return Principal{}, ErrUnauthenticated
    }

    return principal, nil
}

func (s *Service) Provision(ctx context.Context, principal Principal) (Me, error) {
    if s == nil || s.stytch == nil || s.identities == nil || !principal.IsValid() {
        return Me{}, ErrUnavailable
    }

    email, err := s.stytch.GetVerifiedEmail(ctx, principal.Subject)
    if errors.Is(err, stytch.ErrVerifiedEmailNotFound) {
        return Me{}, ErrVerifiedEmailRequired
    }
    if err != nil {
        if ctx.Err() != nil {
            return Me{}, ctx.Err()
        }
        return Me{}, ErrUnavailable
    }

    user, err := s.identities.Provision(ctx, principal.Issuer, principal.Subject, email)
    if err != nil {
        return Me{}, err
    }

    return Me{
        Identity: identityFromPrincipal(principal),
        User:     &user,
    }, nil
}

func (s *Service) Me(ctx context.Context, principal Principal) (Me, error) {
    if s == nil || s.identities == nil || !principal.IsValid() {
        return Me{}, ErrUnavailable
    }

    response := Me{Identity: identityFromPrincipal(principal)}
    user, err := s.identities.Get(ctx, principal.Issuer, principal.Subject)
    if errors.Is(err, ErrIdentityNotFound) {
        return response, nil
    }
    if err != nil {
        return Me{}, err
    }

    response.User = &user
    return response, nil
}

func identityFromPrincipal(principal Principal) Identity {
    return Identity{
        Issuer:        principal.Issuer,
        Subject:       principal.Subject,
        Authenticated: true,
    }
}

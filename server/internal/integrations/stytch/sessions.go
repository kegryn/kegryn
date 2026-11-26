package stytch

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/stytchauth/stytch-go/v16/stytch/stytcherror"
)

const maxSessionJWTTokenAge = 5 * time.Minute

var (
	ErrInvalidSession = errors.New("stytch: invalid session")
	ErrUnavailable    = errors.New("stytch: session verification unavailable")
)

// Session contains the verified identity associated with a Consumer session.
type Session struct {
	UserID    string
	SessionID string
}

// AuthenticateSession verifies the supplied JWT using Stytch's Consumer JWKS
// and returns its associated identity. Session JWTs are short-lived, so the
// BFF must refresh them before forwarding requests. Local verification avoids
// an outbound Stytch API call on every authenticated request.
func (c *Client) AuthenticateSession(ctx context.Context, sessionJWT string) (Session, error) {
	if c == nil || c.api == nil || c.api.Sessions == nil {
		return Session{}, ErrUnavailable
	}
	if ctx == nil || strings.TrimSpace(sessionJWT) == "" {
		return Session{}, ErrInvalidSession
	}
	if err := ctx.Err(); err != nil {
		return Session{}, err
	}

	verified, err := c.api.Sessions.AuthenticateJWTLocal(
		strings.TrimSpace(sessionJWT),
		maxSessionJWTTokenAge,
	)
	if err != nil {
		if errors.Is(err, stytcherror.ErrJWKSNotInitialized) {
			return Session{}, ErrUnavailable
		}
		return Session{}, ErrInvalidSession
	}
	if verified == nil ||
		strings.TrimSpace(verified.UserID) == "" ||
		strings.TrimSpace(verified.SessionID) == "" {
		return Session{}, ErrInvalidSession
	}

	return Session{
		UserID:    verified.UserID,
		SessionID: verified.SessionID,
	}, nil
}

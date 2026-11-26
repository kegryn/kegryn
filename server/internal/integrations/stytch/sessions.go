package stytch

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/stytchauth/stytch-go/v16/stytch/consumer/sessions"
	"github.com/stytchauth/stytch-go/v16/stytch/stytcherror"
)

var (
	ErrInvalidSession = errors.New("stytch: invalid session")
	ErrUnavailable    = errors.New("stytch: session service unavailable")
)

// Session contains the verified identity associated with a Consumer session.
type Session struct {
	UserID    string
	SessionID string
}

// AuthenticateSession verifies the supplied JWT against Stytch's Consumer
// Sessions API and returns its associated identity. It deliberately omits
// session_duration_minutes so ordinary API requests do not extend sessions.
func (c *Client) AuthenticateSession(ctx context.Context, sessionJWT string) (Session, error) {
	if c == nil || c.api == nil || c.api.Sessions == nil {
		return Session{}, ErrUnavailable
	}
	if ctx == nil || strings.TrimSpace(sessionJWT) == "" {
		return Session{}, ErrInvalidSession
	}

	response, err := c.api.Sessions.Authenticate(ctx, &sessions.AuthenticateParams{
		SessionJWT: strings.TrimSpace(sessionJWT),
	})
	if err != nil {
		var providerErr stytcherror.Error
		if errors.As(err, &providerErr) {
			switch {
			case providerErr.StatusCode == 429 || providerErr.StatusCode >= 500:
				return Session{}, fmt.Errorf("%w: %v", ErrUnavailable, err)
			case providerErr.StatusCode >= 400 && providerErr.StatusCode < 500:
				return Session{}, fmt.Errorf("%w: %s", ErrInvalidSession, providerErr.ErrorType)
			}
		}
		return Session{}, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	if response == nil ||
		strings.TrimSpace(response.Session.UserID) == "" ||
		strings.TrimSpace(response.Session.SessionID) == "" {
		return Session{}, ErrInvalidSession
	}

	return Session{
		UserID:    response.Session.UserID,
		SessionID: response.Session.SessionID,
	}, nil
}

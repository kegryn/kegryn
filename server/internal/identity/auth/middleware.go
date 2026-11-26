package auth

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/kegryn/kegryn/server/internal/integrations/stytch"
)

// SessionAuthenticator verifies a Stytch session JWT and returns its identity.
type SessionAuthenticator interface {
	AuthenticateSession(ctx context.Context, sessionJWT string) (stytch.Session, error)
}

// RequireSession authenticates requests carrying a Stytch session JWT in the
// Bearer authorization header. It is intended for requests forwarded by the
// trusted Next.js BFF, not direct browser authentication.
func RequireSession(authenticator SessionAuthenticator) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if authenticator == nil {
				http.Error(w, http.StatusText(http.StatusServiceUnavailable), http.StatusServiceUnavailable)
				return
			}

			parts := strings.Fields(r.Header.Get("Authorization"))
			if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
				w.Header().Set("WWW-Authenticate", "Bearer")
				http.Error(w, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
				return
			}

			session, err := authenticator.AuthenticateSession(r.Context(), parts[1])
			if err != nil {
				if errors.Is(err, stytch.ErrInvalidSession) {
					w.Header().Set("WWW-Authenticate", "Bearer")
					http.Error(w, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
					return
				}
				http.Error(w, http.StatusText(http.StatusServiceUnavailable), http.StatusServiceUnavailable)
				return
			}

			principal := Principal{UserID: session.UserID, SessionID: session.SessionID}
			if !principal.IsValid() {
				w.Header().Set("WWW-Authenticate", "Bearer")
				http.Error(w, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
				return
			}

			next.ServeHTTP(w, r.WithContext(WithPrincipal(r.Context(), principal)))
		})
	}
}

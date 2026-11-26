package auth

import (
	"errors"
	"net/http"
	"strings"
)

// RequireSession authenticates requests carrying a Stytch session JWT in the
// Bearer authorization header. It is intended for requests forwarded by the
// trusted Next.js BFF.
func RequireSession(service *Service) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			parts := strings.Fields(r.Header.Get("Authorization"))
			if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
				writeUnauthenticated(w)
				return
			}

			principal, err := service.Authenticate(r.Context(), parts[1])
			if err != nil {
				if errors.Is(err, ErrUnauthenticated) {
					writeUnauthenticated(w)
					return
				}
				http.Error(w, http.StatusText(http.StatusServiceUnavailable), http.StatusServiceUnavailable)
				return
			}

			next.ServeHTTP(w, r.WithContext(WithPrincipal(r.Context(), principal)))
		})
	}
}

func writeUnauthenticated(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", "Bearer")
	http.Error(w, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
}

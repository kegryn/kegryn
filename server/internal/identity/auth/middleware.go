package auth

import (
	"errors"
	"net/http"
	"strings"

	"github.com/kegryn/kegryn/server/pkg/response"
)

// RequireSession verifies the Stytch session JWT forwarded by the Console BFF.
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
				response.ErrorCode(w, http.StatusServiceUnavailable, "service_unavailable")
				return
			}

			ctx := WithPrincipal(r.Context(), principal)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

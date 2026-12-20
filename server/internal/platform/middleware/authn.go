package middleware

import (
	"errors"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/identity/sessions"
	"github.com/kegryn/kegryn/server/internal/security/authn"
	"github.com/kegryn/kegryn/server/pkg/apperror"
	"github.com/kegryn/kegryn/server/pkg/httputil"
)

type AuthnMiddleware struct {
	resolver *authn.Resolver
}

func NewAuthnMiddleware(resolver *authn.Resolver) *AuthnMiddleware {
	return &AuthnMiddleware{resolver: resolver}
}

func (m *AuthnMiddleware) RequireAuthenticated(next http.Handler) http.Handler {
	return m.requireCredential(next, "", "authentication required")
}

func (m *AuthnMiddleware) RequireUser(next http.Handler) http.Handler {
	return m.requireCredential(next, authn.CredentialSession, "authenticated user required")
}

func (m *AuthnMiddleware) requireCredential(
	next http.Handler,
	required authn.CredentialType,
	message string,
) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, ok := bearerToken(r)
		credentialType := authn.CredentialOrganizationToken
		if !ok {
			cookie, e := r.Cookie(sessions.Cookie)
			if e != nil || r.Header.Get("Authorization") != "" {
				httputil.Error(w, apperror.NewUnauthorized(message))
				return
			}
			token = cookie.Value
			credentialType = authn.CredentialSession
		}
		if required != "" && required != credentialType {
			httputil.Error(w, apperror.NewUnauthorized(message))
			return
		}

		principal, err := m.resolver.Resolve(r.Context(), credentialType, token)
		if err != nil {
			if credentialType == authn.CredentialSession && !errors.Is(err, pgx.ErrNoRows) &&
				!errors.Is(err, authn.ErrInvalidCredential) &&
				!errors.Is(err, sessions.ErrInvalidSession) {
				httputil.Error(w, apperror.NewInternal("session lookup failed", err))
				return
			}
			httputil.Error(w, apperror.NewUnauthorized(message))
			return
		}

		ctx := authn.WithPrincipal(r.Context(), principal)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func bearerToken(r *http.Request) (string, bool) {
	header := strings.TrimSpace(r.Header.Get("Authorization"))
	if header == "" {
		return "", false
	}

	scheme, token, ok := strings.Cut(header, " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return "", false
	}

	token = strings.TrimSpace(token)
	return token, token != ""
}

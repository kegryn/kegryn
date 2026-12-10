package middleware

import (
	"net/http"
	"strings"

	"github.com/kegryn/kegryn/server/internal/security/authn"
	"github.com/kegryn/kegryn/server/internal/security/authnresolver"
	"github.com/kegryn/kegryn/server/pkg/apperror"
	"github.com/kegryn/kegryn/server/pkg/httputil"
)

type AuthnMiddleware struct {
	resolver *authnresolver.Resolver
}

func NewAuthnMiddleware(resolver *authnresolver.Resolver) *AuthnMiddleware {
	return &AuthnMiddleware{resolver: resolver}
}

func (m *AuthnMiddleware) RequireAuthenticated(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, ok := bearerToken(r)
		if !ok {
			httputil.Error(w, apperror.NewUnauthorized("authentication required"))
			return
		}

		credentialType := authn.CredentialOrganizationToken
		if strings.Count(token, ".") == 2 {
			credentialType = authn.CredentialBFFAssertion
		}

		principal, err := m.resolver.Resolve(r.Context(), authn.CredentialInput{
			Type:  credentialType,
			Value: token,
		})
		if err != nil {
			httputil.Error(w, apperror.NewUnauthorized("authentication required"))
			return
		}

		ctx := authn.WithPrincipal(r.Context(), principal)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (m *AuthnMiddleware) RequireOrganizationToken(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, ok := bearerToken(r)
		if !ok || strings.Count(token, ".") == 2 {
			httputil.Error(w, apperror.NewUnauthorized("organization token required"))
			return
		}

		principal, err := m.resolver.Resolve(r.Context(), authn.CredentialInput{
			Type:  authn.CredentialOrganizationToken,
			Value: token,
		})
		if err != nil {
			httputil.Error(w, apperror.NewUnauthorized("organization token required"))
			return
		}

		ctx := authn.WithPrincipal(r.Context(), principal)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (m *AuthnMiddleware) RequireUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, ok := bearerToken(r)
		if !ok || strings.Count(token, ".") != 2 {
			httputil.Error(w, apperror.NewUnauthorized("authenticated user required"))
			return
		}

		principal, err := m.resolver.Resolve(r.Context(), authn.CredentialInput{
			Type:  authn.CredentialBFFAssertion,
			Value: token,
		})
		if err != nil {
			httputil.Error(w, apperror.NewUnauthorized("authenticated user required"))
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

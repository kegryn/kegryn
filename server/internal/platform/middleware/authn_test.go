package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/security/authn"
)

type testOrganizationTokens struct{}

func (testOrganizationTokens) ResolveOrganizationToken(context.Context, string) (authn.OrganizationToken, error) {
	return authn.OrganizationToken{ID: uuid.New(), OrganizationID: uuid.New()}, nil
}

type testSessions struct{}

func (testSessions) Resolve(_ context.Context, t string) (uuid.UUID, uuid.UUID, error) {
	if t != "session.valid" {
		return uuid.Nil, uuid.Nil, authn.ErrInvalidCredential
	}
	return uuid.New(), uuid.New(), nil
}
func TestAuthnMiddlewareCredentialBoundaries(t *testing.T) {
	m := NewAuthnMiddleware(authn.NewResolver(testSessions{}, testOrganizationTokens{}))
	tests := []struct {
		name     string
		token    string
		userOnly bool
		want     authn.CredentialType
	}{
		{name: "authenticated user", token: "session.valid", userOnly: true, want: authn.CredentialSession},
		{name: "organization credential", token: "organization-token", want: authn.CredentialOrganizationToken},
		{name: "user route rejects organization credentials", token: "organization-token", userOnly: true},
		{name: "invalid session cannot fall back", token: "session.invalid"},
		{name: "missing bearer token"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				principal, ok := authn.PrincipalFromContext(r.Context())
				if !ok || principal.Credential.Type != tc.want {
					t.Errorf("unexpected principal credential: %q", principal.Credential.Type)
				}
				w.WriteHeader(http.StatusNoContent)
			})
			require := m.RequireAuthenticated
			if tc.userOnly {
				require = m.RequireUser
			}
			request := httptest.NewRequest(http.MethodGet, "/", nil)
			if tc.token == "session.valid" || tc.token == "session.invalid" {
				request.AddCookie(&http.Cookie{Name: "__Host-kegryn", Value: tc.token})
			} else if tc.token != "" {
				request.Header.Set("Authorization", "Bearer "+tc.token)
			}
			response := httptest.NewRecorder()
			require(next).ServeHTTP(response, request)

			wantStatus := http.StatusUnauthorized
			if tc.want != "" {
				wantStatus = http.StatusNoContent
			}
			if response.Code != wantStatus {
				t.Errorf("status = %d, want %d", response.Code, wantStatus)
			}
		})
	}
}

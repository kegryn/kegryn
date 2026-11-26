package auth

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/kegryn/kegryn/server/internal/integrations/stytch"
)

type fakeSessionAuthenticator struct {
	session stytch.Session
	err     error
}

func (f fakeSessionAuthenticator) AuthenticateSession(context.Context, string) (stytch.Session, error) {
	return f.session, f.err
}

func TestRequireSession(t *testing.T) {
	tests := []struct {
		name       string
		header     string
		auth       SessionAuthenticator
		wantStatus int
		wantUserID string
	}{
		{name: "missing bearer token", wantStatus: http.StatusUnauthorized},
		{
			name: "invalid session", header: "Bearer invalid",
			auth: fakeSessionAuthenticator{err: stytch.ErrInvalidSession},
			wantStatus: http.StatusUnauthorized,
		},
		{
			name: "provider unavailable", header: "Bearer valid",
			auth: fakeSessionAuthenticator{err: errors.New("network error")},
			wantStatus: http.StatusServiceUnavailable,
		},
		{
			name: "valid session", header: "Bearer valid",
			auth: fakeSessionAuthenticator{session: stytch.Session{UserID: "user-test-123", SessionID: "session-test-123"}},
			wantStatus: http.StatusNoContent, wantUserID: "user-test-123",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler := RequireSession(tt.auth)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				principal, ok := PrincipalFromContext(r.Context())
				if tt.wantUserID == "" {
					if ok {
						t.Fatalf("unexpected principal: %+v", principal)
					}
				} else if !ok || principal.UserID != tt.wantUserID {
					t.Fatalf("expected principal user %q, got %+v (ok=%t)", tt.wantUserID, principal, ok)
				}
				w.WriteHeader(http.StatusNoContent)
			}))

			request := httptest.NewRequest(http.MethodGet, "/", nil)
			if tt.header != "" {
				request.Header.Set("Authorization", tt.header)
			}
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)

			if response.Code != tt.wantStatus {
				t.Fatalf("expected status %d, got %d", tt.wantStatus, response.Code)
			}
		})
	}
}

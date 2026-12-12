package runtime

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/platform/middleware"
	"github.com/kegryn/kegryn/server/internal/security/authn"
	"github.com/kegryn/kegryn/server/internal/telephony/numbers"
)

func TestRuntimeRoutesRejectUnscopedWrites(t *testing.T) {
	orgs := middleware.NewOrganizationMiddleware()
	access := func(resource string) func(http.Handler) http.Handler {
		return func(next http.Handler) http.Handler {
			return orgs.Require(orgs.RequireAccess(resource)(next))
		}
	}

	router := chi.NewRouter()
	RegisterRoutes(router, New(nil, nil, nil, nil), access, access)
	numbers.RegisterRoutes(
		router,
		numbers.NewHandler(nil),
		access("numbers"),
		func(next http.Handler) http.Handler { return next },
	)
	principal := authn.Principal{
		Subject:        authn.Subject{ID: uuid.New(), Type: authn.SubjectOrganizationToken},
		Credential:     authn.Credential{Type: authn.CredentialOrganizationToken},
		OrganizationID: uuid.New(),
		Scopes:         []string{"voice-agents:read", "numbers:read", "calls:read", "credentials:read"},
	}

	for _, tc := range []struct{ method, path string }{
		{"POST", "/agents"},
		{"POST", "/agents/" + uuid.NewString() + "/versions"},
		{"PUT", "/numbers/" + uuid.NewString() + "/agent"},
		{"POST", "/sessions/" + uuid.NewString() + "/stop"},
		{"POST", "/provider-credentials"},
		{"DELETE", "/provider-credentials/" + uuid.NewString()},
	} {
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader("{}"))
		req.Header.Set("X-Organization-ID", uuid.NewString())
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req.WithContext(authn.WithPrincipal(req.Context(), principal)))
		if w.Code != http.StatusForbidden {
			t.Errorf("%s %s got %d", tc.method, tc.path, w.Code)
		}
	}
}

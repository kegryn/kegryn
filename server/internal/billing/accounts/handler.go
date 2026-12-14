package accounts

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/platform/middleware"
)

// OrganizationID uses the verified membership. Legacy scoped routes also
// carry the organization path parameter checked by organization middleware.
func OrganizationID(r *http.Request) (uuid.UUID, error) {
	if id, ok := middleware.OrganizationIDFromContext(r.Context()); ok {
		return id, nil
	}
	return uuid.Parse(chi.URLParam(r, "organization_id"))
}

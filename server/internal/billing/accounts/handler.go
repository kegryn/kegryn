package accounts

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/platform/middleware"
)

// WithOrganization runs after membership and access checks. Legacy routes
// also carry the organization ID validated by organization middleware.
func WithOrganization(next func(http.ResponseWriter, *http.Request, uuid.UUID)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		org, ok := middleware.OrganizationIDFromContext(r.Context())
		if !ok {
			var err error
			org, err = uuid.Parse(chi.URLParam(r, "organization_id"))
			if err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
		}
		next(w, r, org)
	}
}

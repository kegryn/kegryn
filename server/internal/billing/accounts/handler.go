package accounts

import (
	"net/http"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/platform/middleware"
)

func WithOrganization(next func(http.ResponseWriter, *http.Request, uuid.UUID)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		org, ok := middleware.OrganizationIDFromContext(r.Context())
		if !ok {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		next(w, r, org)
	}
}

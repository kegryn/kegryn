package checkout

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func RegisterRoutes(r chi.Router, h *Handler, access func(http.Handler) http.Handler) {
	r.With(access).Post("/organizations/{organization_id}/billing/checkout", h.ServeHTTP)
}

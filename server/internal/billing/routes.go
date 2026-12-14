package billing

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

// RegisterRoutes keeps signed Paddle deliveries outside browser authentication.
func RegisterRoutes(root, api chi.Router, m *Module, userAccess func(string) func(http.Handler) http.Handler) {
	api.With(userAccess("billing")).Post("/organizations/{organization_id}/billing/top-up", m.checkout.TopUp)
	root.Post("/v1/webhooks/paddle", m.webhooks.ServeHTTP)
	api.With(userAccess("billing")).Post("/organizations/{organization_id}/billing/checkout", m.checkout.ServeHTTP)
}

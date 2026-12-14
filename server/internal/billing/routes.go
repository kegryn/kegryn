package billing

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

// RegisterRoutes keeps signed Paddle deliveries outside browser authentication.
func RegisterRoutes(root, api chi.Router, m *Module, userAccess func(string) func(http.Handler) http.Handler) {
	root.Post("/v1/webhooks/paddle", m.webhooks.ServeHTTP)
	api.With(userAccess("billing")).Route("/organizations/{organization_id}/billing", func(r chi.Router) {
		r.Get("/entitlements", m.Entitlements.ServeHTTP)
		r.Get("/wallet", m.Automation.ServeHTTP)
		r.Put("/wallet", m.Automation.ServeHTTP)
		r.Post("/checkout", m.checkout.ServeHTTP)
		r.Post("/top-up", m.checkout.TopUp)
		r.Post("/subscription", m.subscriptions.Change)
		r.Post("/portal", m.subscriptions.Portal)
	})
}

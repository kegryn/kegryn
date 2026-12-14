package billing

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

// RegisterRoutes keeps signed Paddle deliveries outside browser authentication.
func RegisterRoutes(root, api chi.Router, m *Module, userAccess func(string) func(http.Handler) http.Handler) {
	root.Post("/v1/webhooks/paddle", m.webhooks.ServeHTTP)
	register := func(r chi.Router) {
		r.Use(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Cache-Control", "no-store")
				next.ServeHTTP(w, r)
			})
		})
		r.Get("/", m.overview)
		r.Get("/plans", listPlans)
		r.Get("/entitlements", m.Entitlements.ServeHTTP)
		r.Get("/wallet", m.Automation.ServeHTTP)
		r.Get("/usage", m.usageHistory)
		r.Get("/ledger", m.ledger)
		r.Get("/subscription", m.subscription)

		r.Post("/checkout", m.checkout.ServeHTTP)
		r.Post("/top-up", m.checkout.TopUp)
		r.Post("/portal", m.subscriptions.Portal)
		r.Post("/subscription/change", m.subscriptions.ChangePlan)
		r.Post("/subscription/cancel", m.subscriptions.Cancel)
		r.Put("/auto-recharge", m.Automation.ServeHTTP)
	}
	secured := api.With(userAccess("billing"))
	secured.Route("/billing", register)
	secured.Route("/organizations/{organization_id}/billing", func(r chi.Router) {
		register(r)
		r.Put("/wallet", m.Automation.ServeHTTP)
		r.Post("/subscription", m.subscriptions.Change)
	})
}

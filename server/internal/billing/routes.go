package billing

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/kegryn/kegryn/server/internal/billing/checkout"
	"github.com/kegryn/kegryn/server/internal/billing/webhooks"
)

// RegisterRoutes keeps signed Paddle deliveries outside browser authentication.
func RegisterRoutes(root, api chi.Router, m *Module, userAccess func(string) func(http.Handler) http.Handler) {
	webhooks.RegisterRoutes(root, m.webhooks)
	checkout.RegisterRoutes(api, m.checkout, userAccess("billing"))
}

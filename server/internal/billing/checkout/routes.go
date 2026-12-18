package checkout

import (
	"github.com/go-chi/chi/v5"

	"github.com/kegryn/kegryn/server/internal/billing/accounts"
)

func RegisterRoutes(r chi.Router, h *Handler) {
	r.Post("/billing/checkout", accounts.WithOrganization(h.Checkout))
	r.Post("/billing/top-up", accounts.WithOrganization(h.TopUp))
}

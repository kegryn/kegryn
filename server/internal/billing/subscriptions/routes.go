package subscriptions

import (
	"github.com/go-chi/chi/v5"
	"github.com/kegryn/kegryn/server/internal/billing/accounts"
)

func RegisterRoutes(r chi.Router, h *Handler) {
	r.Get("/subscription", accounts.WithOrganization(h.Get))
	r.Post("/portal", accounts.WithOrganization(h.Portal))
	r.Post("/subscription/change", accounts.WithOrganization(h.ChangePlan))
	r.Post("/subscription/cancel", accounts.WithOrganization(h.Cancel))
	r.Post("/subscription/pause", accounts.WithOrganization(h.Pause))
	r.Post("/subscription/resume", accounts.WithOrganization(h.Resume))
}

package subscriptions

import (
	"github.com/go-chi/chi/v5"

	"github.com/kegryn/kegryn/server/internal/billing/accounts"
)

func RegisterRoutes(r chi.Router, h *Handler) {
	r.Get("/billing/subscription", accounts.WithOrganization(h.Get))
	r.Post("/billing/portal", accounts.WithOrganization(h.Portal))
	r.Put("/billing/subscription/concurrency", accounts.WithOrganization(h.SetConcurrency))
	r.Post("/billing/subscription/change", accounts.WithOrganization(h.ChangePlan))
	r.Post("/billing/subscription/cancel", accounts.WithOrganization(h.Cancel))
	r.Post("/billing/subscription/pause", accounts.WithOrganization(h.Pause))
	r.Post("/billing/subscription/resume", accounts.WithOrganization(h.Resume))
}

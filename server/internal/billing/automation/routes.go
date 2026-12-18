package automation

import (
	"github.com/go-chi/chi/v5"

	"github.com/kegryn/kegryn/server/internal/billing/accounts"
)

func RegisterRoutes(r chi.Router, s *Service) {
	r.Get("/billing/limits", accounts.WithOrganization(s.GetLimits))
	r.Patch("/billing/limits", accounts.WithOrganization(s.PatchLimits))
	r.Get("/billing/auto-recharge", accounts.WithOrganization(s.GetRecharge))
	r.Put("/billing/auto-recharge", accounts.WithOrganization(s.Update))
}

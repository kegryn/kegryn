package automation

import (
	"github.com/go-chi/chi/v5"
	"github.com/kegryn/kegryn/server/internal/billing/accounts"
)

func RegisterRoutes(r chi.Router, s *Service) {
	r.Get("/limits", accounts.WithOrganization(s.GetLimits))
	r.Patch("/limits", accounts.WithOrganization(s.PatchLimits))
	r.Get("/auto-recharge", accounts.WithOrganization(s.GetRecharge))
	r.Put("/auto-recharge", accounts.WithOrganization(s.Update))
}

func RegisterLegacyRoutes(r chi.Router, s *Service) {
	r.Put("/wallet", accounts.WithOrganization(s.UpdateLegacy))
}

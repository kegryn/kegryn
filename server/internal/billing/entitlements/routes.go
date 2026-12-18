package entitlements

import (
	"github.com/go-chi/chi/v5"

	"github.com/kegryn/kegryn/server/internal/billing/accounts"
)

func RegisterRoutes(r chi.Router, s *Service) {
	r.Get("/billing/entitlements", accounts.WithOrganization(s.Get))
}

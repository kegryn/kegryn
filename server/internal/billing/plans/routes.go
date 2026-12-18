package plans

import (
	"github.com/go-chi/chi/v5"

	"github.com/kegryn/kegryn/server/internal/billing/accounts"
)

func RegisterRoutes(r chi.Router) {
	r.Get("/billing/plans", accounts.WithOrganization(List))
}

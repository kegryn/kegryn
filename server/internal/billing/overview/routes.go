package overview

import (
	"github.com/go-chi/chi/v5"

	"github.com/kegryn/kegryn/server/internal/billing/accounts"
)

func RegisterRoutes(r chi.Router, h Handler) {
	get := accounts.WithOrganization(h.Get)
	r.Get("/billing", get)
	r.Get("/billing/", get)
}

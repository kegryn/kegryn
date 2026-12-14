package overview

import (
	"github.com/go-chi/chi/v5"
	"github.com/kegryn/kegryn/server/internal/billing/accounts"
)

func RegisterRoutes(r chi.Router, h Handler) {
	r.Get("/", accounts.WithOrganization(h.Get))
}

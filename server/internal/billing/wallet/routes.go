package wallet

import (
	"github.com/go-chi/chi/v5"

	"github.com/kegryn/kegryn/server/internal/billing/accounts"
)

func RegisterRoutes(r chi.Router, reader *Reader) {
	r.Get("/billing/wallet", accounts.WithOrganization(reader.Get))
	r.Get("/billing/ledger", accounts.WithOrganization(reader.Ledger))
}

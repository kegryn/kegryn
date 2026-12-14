package usage

import (
	"net/http"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/billing/internal/history"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

type Handler struct{ queries *sqlc.Queries }

func NewHandler(q *sqlc.Queries) *Handler { return &Handler{queries: q} }

func (h *Handler) List(w http.ResponseWriter, r *http.Request, org uuid.UUID) {
	history.Serve(w, r, org, "usage", h.queries.ListBillingUsage)
}

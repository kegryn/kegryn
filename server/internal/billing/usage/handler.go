package usage

import (
	"net/http"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/pkg/httputil"
	"github.com/kegryn/kegryn/server/pkg/listquery"
)

type Handler struct {
	queries *sqlc.Queries
}

func NewHandler(queries *sqlc.Queries) *Handler {
	return &Handler{queries: queries}
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request, org uuid.UUID) {
	params, err := usageParams(r.URL.Query(), org)
	if err != nil {
		httputil.Error(w, err)
		return
	}
	rows, err := h.queries.ListBillingUsage(r.Context(), params)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	httputil.JSON(w, http.StatusOK, listquery.Collection(rows, params.PageSize-1, params.PageOffset))
}

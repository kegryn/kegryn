package history

import (
	"context"
	"net/http"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/pkg/httputil"
)

// Both history queries use the same tenant, date bounds and pagination.
func Serve[P sqlc.ListBillingUsageParams | sqlc.ListBillingLedgerParams, T any](
	w http.ResponseWriter, r *http.Request, org uuid.UUID,
	key string, list func(context.Context, P) ([]T, error),
) {
	page, err := historyPage(r, org)
	if err != nil {
		httputil.Error(w, err)
		return
	}
	rows, err := list(r.Context(), P(page))
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	limit := int(page.PageSize) - 1
	httputil.OK(w, map[string]any{
		key:        rows[:min(len(rows), limit)],
		"limit":    limit,
		"offset":   page.PageOffset,
		"has_more": len(rows) > limit,
	})
}

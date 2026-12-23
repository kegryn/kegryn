package wallet

import (
	"net/http"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/pkg/httputil"
	"github.com/kegryn/kegryn/server/pkg/listquery"
)

func (s *Reader) Get(w http.ResponseWriter, r *http.Request, org uuid.UUID) {
	state, err := s.Read(r.Context(), org)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	httputil.OK(w, state)
}

func (s *Reader) Ledger(w http.ResponseWriter, r *http.Request, org uuid.UUID) {
	params, err := ledgerParams(r.URL.Query(), org)
	if err != nil {
		httputil.Error(w, err)
		return
	}
	rows, err := sqlc.New(s.db).ListBillingLedger(r.Context(), params)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	entries := make([]LedgerEntry, len(rows))
	for i, row := range rows {
		entries[i] = LedgerEntry{
			ID:           row.ID,
			Bucket:       row.Bucket,
			Kind:         row.Kind,
			AmountMicros: row.AmountMicros,
			CreatedAt:    row.CreatedAt.Time,
		}
	}
	httputil.JSON(w, http.StatusOK, listquery.Collection(entries, params.PageSize-1, params.PageOffset))
}

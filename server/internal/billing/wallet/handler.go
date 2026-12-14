package wallet

import (
	"net/http"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/billing/internal/history"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/pkg/httputil"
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
	history.Serve(w, r, org, "ledger", sqlc.New(s.db).ListBillingLedger)
}

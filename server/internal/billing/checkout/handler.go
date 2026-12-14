package checkout

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/billing/accounts"
	"github.com/kegryn/kegryn/server/pkg/helper"
	"github.com/kegryn/kegryn/server/pkg/httputil"
)

func (s Service) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	org, err := uuid.Parse(chi.URLParam(r, "organization_id"))
	if err != nil {
		w.WriteHeader(400)
		return
	}
	req, err := helper.DecodeJSON[Request](r)
	if err != nil {
		httputil.Error(w, err)
		return
	}
	if _, err = s.Catalog.Mapping(req.Plan); err != nil {
		w.WriteHeader(400)
		return
	}
	link, err := s.Create(r.Context(), org, req)
	if errors.Is(err, accounts.ErrConflict) {
		w.WriteHeader(409)
		return
	}
	if err != nil {
		w.WriteHeader(502)
		return
	}
	httputil.Created(w, map[string]string{"url": link})
}

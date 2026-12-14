package automation

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/pkg/helper"
	"github.com/kegryn/kegryn/server/pkg/httputil"
)

func (s *Service) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	org, err := uuid.Parse(chi.URLParam(r, "organization_id"))
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if r.Method == http.MethodPut {
		req, err := helper.DecodeJSON[Settings](r)
		if err != nil {
			httputil.Error(w, err)
			return
		}
		err = s.Configure(r.Context(), org, req)
		switch {
		case errors.Is(err, ErrSettings):
			w.WriteHeader(http.StatusBadRequest)
		case errors.Is(err, ErrSubscription):
			w.WriteHeader(http.StatusConflict)
		case err != nil:
			w.WriteHeader(http.StatusInternalServerError)
		default:
			w.WriteHeader(http.StatusNoContent)
		}
		return
	}
	state, err := s.Read(r.Context(), org)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	httputil.OK(w, state)
}

package automation

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/pkg/httputil"
)

func (s *Service) Wallet(w http.ResponseWriter, r *http.Request, org uuid.UUID) {
	if r.Method == http.MethodPut {
		// Omission preserves the independent spending cap. Explicit zero removes it.
		var req *struct {
			Settings
			Limit *int64 `json:"usage_limit_micros"`
		}
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
		decoder.DisallowUnknownFields()
		if decoder.Decode(&req) != nil || req == nil || decoder.Decode(new(any)) != io.EOF {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		err := s.configure(r.Context(), org, req.Settings, req.Limit)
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

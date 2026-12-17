package users

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/kegryn/kegryn/server/internal/identity/sessions"
)

type Handler struct {
	Service Service
}

func (h *Handler) Profile(w http.ResponseWriter, r *http.Request) {
	current, err := sessions.FromRequest(r)
	if err != nil {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	var input ProfileInput
	if r.Method == http.MethodPatch {
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
		decoder.DisallowUnknownFields()
		if decoder.Decode(&input) != nil || decoder.Decode(new(any)) != io.EOF || input.Name == nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
	}
	user, err := h.Service.Profile(r.Context(), current, input)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(user)
}

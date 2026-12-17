package credentials

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/kegryn/kegryn/server/internal/identity/session"
)

type Handler struct {
	Service Service
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	current, err := session.FromRequest(r)
	if err != nil {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	methods, err := h.Service.List(r.Context(), current)
	if err != nil {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(methods)
}

func (h *Handler) SetPassword(w http.ResponseWriter, r *http.Request) {
	current, err := session.FromRequest(r)
	if err != nil {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	var input PasswordInput
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&input) != nil || decoder.Decode(new(any)) != io.EOF {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	create := r.Method == http.MethodPost
	token, err := h.Service.SetPassword(r.Context(), current, input, create)
	switch {
	case errors.Is(err, ErrPasswordLength):
		w.WriteHeader(http.StatusBadRequest)
	case errors.Is(err, ErrLimited):
		w.WriteHeader(http.StatusTooManyRequests)
	case errors.Is(err, ErrConflict):
		w.WriteHeader(http.StatusConflict)
	case errors.Is(err, ErrInvalidCredentials), errors.Is(err, session.ErrInvalidSession):
		w.WriteHeader(http.StatusForbidden)
	case err != nil:
		w.WriteHeader(http.StatusInternalServerError)
	default:
		session.SetCookie(w, session.Cookie, token, session.Lifetime)
		w.WriteHeader(http.StatusNoContent)
	}
}
